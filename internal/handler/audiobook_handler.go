package handler

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/service"
)

// ============================================================
// 听书 API：AI 剧本准备、章节清单、逐段音频
// ============================================================

// AudiobookHandler 听书 handler
type AudiobookHandler struct{}

// audiobookChapterIndex 兼容两种参数名：GET 树上沿用已有的 :chapterIndex，
// POST prepare 路由沿用历史的 :index。
func audiobookChapterIndex(c *gin.Context) (int, bool) {
	raw := c.Param("chapterIndex")
	if raw == "" {
		raw = c.Param("index")
	}
	chapterIndex, err := strconv.Atoi(raw)
	if err != nil || chapterIndex < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的章节索引", "code": "invalid_request"})
		return 0, false
	}
	return chapterIndex, true
}

// Prepare 准备听书文本
// POST /api/comics/:id/chapter/:index/audiobook/prepare
func (h *AudiobookHandler) Prepare(c *gin.Context) {
	comicID := c.Param("id")
	chapterIndex, ok := audiobookChapterIndex(c)
	if !ok {
		return
	}
	if err := checkComicAccess(c, comicID); err != nil {
		return
	}

	// 解析请求参数
	var req struct {
		IncludeRecap bool `json:"includeRecap"`
		ForceRefresh bool `json:"forceRefresh"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		// 使用默认值
		req.IncludeRecap = true
		req.ForceRefresh = false
	}

	// 获取章节内容（尊重 TXT 单书自定义分章规则）
	chapterContent, err := service.GetResolvedChapterContent(comicID, chapterIndex)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取章节内容失败"})
		return
	}
	// EPUB/HTML 章节先转纯文本，避免把标签送进 LLM 或朗读出来。
	text := service.PlainTextFromChapter(chapterContent.Content, chapterContent.MimeType)

	result, err := service.PrepareAudiobook(
		comicID,
		chapterIndex,
		chapterContent.Title,
		text,
		req.IncludeRecap,
		req.ForceRefresh,
	)
	if err != nil {
		// AI 调用失败，返回规则分段的 fallback（错误信息脱敏）
		log.Printf("[audiobook] AI 准备失败: %v", err)
		segments := service.SplitSpeechText(text)
		if segments == nil {
			segments = []service.AudiobookSegment{}
		}
		c.JSON(http.StatusOK, gin.H{
			"chapterIndex": chapterIndex,
			"title":        chapterContent.Title,
			"recap":        "",
			"segments":     segments,
			"source":       "fallback",
			"model":        "",
			"cached":       false,
			"error":        "AI 处理失败，使用原始文本",
		})
		return
	}

	c.JSON(http.StatusOK, result)
}

func audiobookManifestOptions(c *gin.Context) (service.AudiobookManifestOptions, bool) {
	opts, err := service.ParseAudiobookManifestOptions(c.Request.URL.Query())
	if err != nil {
		writeTTSError(c, err)
		return opts, false
	}
	opts.UserIsAdmin, opts.UserAIEnabled = ttsUserFlags(c)
	return opts, true
}

// Manifest 章节听书清单
// GET /api/comics/:id/chapter/:chapterIndex/audiobook/manifest
func (h *AudiobookHandler) Manifest(c *gin.Context) {
	comicID := c.Param("id")
	chapterIndex, ok := audiobookChapterIndex(c)
	if !ok {
		return
	}
	if err := checkComicAccess(c, comicID); err != nil {
		return
	}
	opts, ok := audiobookManifestOptions(c)
	if !ok {
		return
	}
	// 只有具备 AI 权限的用户显式要求 source=ai 时才可能消耗 Token。
	opts.AllowAIGeneration = opts.UserIsAdmin || opts.UserAIEnabled

	chapter, err := service.GetResolvedChapterContent(comicID, chapterIndex)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "章节不存在", "code": "chapter_not_found"})
		return
	}
	manifest, err := service.BuildAudiobookManifest(comicID, chapterIndex, chapter, opts)
	if err != nil {
		writeTTSError(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-cache")
	c.JSON(http.StatusOK, manifest)
}

// SegmentAudio 清单中某一段的音频（命中缓存直接返回，否则现场合成）
// GET /api/comics/:id/chapter/:chapterIndex/audiobook/audio/:segment
func (h *AudiobookHandler) SegmentAudio(c *gin.Context) {
	comicID := c.Param("id")
	chapterIndex, ok := audiobookChapterIndex(c)
	if !ok {
		return
	}
	rawSegment := c.Param("segment")
	if dot := strings.IndexByte(rawSegment, '.'); dot >= 0 {
		rawSegment = rawSegment[:dot] // 兼容 /audio/3.mp3 写法
	}
	segment, err := strconv.Atoi(rawSegment)
	if err != nil || segment < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的分段序号", "code": "invalid_request"})
		return
	}
	if err := checkComicAccess(c, comicID); err != nil {
		return
	}
	opts, ok := audiobookManifestOptions(c)
	if !ok {
		return
	}
	if err := service.CheckTTSAccess(service.LoadTTSConfig(), opts.UserIsAdmin, opts.UserAIEnabled); err != nil {
		writeTTSError(c, err)
		return
	}
	opts.AllowAIGeneration = false // 音频接口绝不触发 LLM

	chapter, err := service.GetResolvedChapterContent(comicID, chapterIndex)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "章节不存在", "code": "chapter_not_found"})
		return
	}
	manifest, err := service.BuildAudiobookManifest(comicID, chapterIndex, chapter, opts)
	if err != nil {
		writeTTSError(c, err)
		return
	}

	expectedKey := c.Query("k")
	stale := func() {
		c.JSON(http.StatusConflict, gin.H{"error": "听书清单已过期，请重新获取", "code": "manifest_stale"})
	}
	if segment >= len(manifest.Segments) || manifest.Segments[segment].AudioKey == "" {
		if expectedKey != "" {
			stale()
		} else {
			c.JSON(http.StatusNotFound, gin.H{"error": "分段不存在", "code": "segment_not_found"})
		}
		return
	}
	if expectedKey != "" && expectedKey != manifest.Segments[segment].AudioKey {
		stale()
		return
	}

	res, err := service.SynthesizeAudiobookSegment(c.Request.Context(), manifest, segment)
	if err != nil {
		writeTTSError(c, err)
		return
	}
	serveTTSAudio(c, res, expectedKey != "")
}
