package handler

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/middleware"
	"github.com/nowen-reader/nowen-reader/internal/service"
)

// ============================================================
// 神经 TTS API：/api/tts/*
// ============================================================

type TTSHandler struct{}

func NewTTSHandler() *TTSHandler { return &TTSHandler{} }

func ttsUserFlags(c *gin.Context) (isAdmin, aiEnabled bool) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		return false, false
	}
	return user.Role == "admin", user.AiEnabled
}

func writeTTSError(c *gin.Context, err error) {
	e := service.AsTTSError(err)
	if e.Status >= 500 {
		log.Printf("[tts] %s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	}
	c.JSON(e.Status, gin.H{"error": e.Message, "code": e.Code})
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// serveTTSAudio 输出音频（支持 Range / ETag）。immutable 仅用于带内容 key 的 URL。
func serveTTSAudio(c *gin.Context, res *service.TTSAudioResult, immutable bool) {
	reader, modTime, err := service.OpenTTSAudio(res)
	if err != nil {
		log.Printf("[tts] 打开音频失败 %s: %v", res.Key, err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "音频暂不可用，请重试", "code": "tts_retry"})
		return
	}
	defer reader.Close()

	h := c.Writer.Header()
	h.Set("Content-Type", res.MimeType)
	h.Set("ETag", `"`+res.Key+`"`)
	h.Set("X-TTS-Key", res.Key)
	h.Set("X-TTS-Provider", res.Provider)
	if res.Cached {
		h.Set("X-TTS-Cache", "hit")
	} else {
		h.Set("X-TTS-Cache", "miss")
	}
	if isPrintableASCII(res.Voice) {
		h.Set("X-TTS-Voice", res.Voice)
	}
	if immutable {
		h.Set("Cache-Control", "private, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "private, no-cache")
	}
	http.ServeContent(c.Writer, c.Request, "", modTime, reader)
}

type ttsConfigResponse struct {
	service.TTSConfig
	HasAPIKey bool                      `json:"hasApiKey"`
	Presets   []service.OpenAITTSPreset `json:"presets"`
}

func newTTSConfigResponse(cfg service.TTSConfig) ttsConfigResponse {
	return ttsConfigResponse{
		TTSConfig: service.MaskedTTSConfig(cfg),
		HasAPIKey: cfg.OpenAI.APIKey != "",
		Presets:   service.OpenAITTSPresets(),
	}
}

// Status GET /api/tts/status
func (h *TTSHandler) Status(c *gin.Context) {
	isAdmin, aiEnabled := ttsUserFlags(c)
	c.JSON(http.StatusOK, service.GetTTSStatus(isAdmin, aiEnabled))
}

// GetConfig GET /api/tts/config（管理员）
func (h *TTSHandler) GetConfig(c *gin.Context) {
	c.JSON(http.StatusOK, newTTSConfigResponse(service.LoadTTSConfig()))
}

// UpdateConfig PUT /api/tts/config（管理员，合并语义，apiKey 留空不覆盖）
func (h *TTSHandler) UpdateConfig(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "读取请求体失败", "code": "invalid_request"})
		return
	}
	cfg, err := service.ApplyTTSConfigUpdate(service.LoadTTSConfig(), body)
	if err != nil {
		writeTTSError(c, err)
		return
	}
	if err := service.SaveTTSConfig(cfg); err != nil {
		var ttsErr *service.TTSError
		if errors.As(err, &ttsErr) {
			writeTTSError(c, err)
			return
		}
		log.Printf("[tts] 保存配置失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存 TTS 配置失败", "code": "internal"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "config": newTTSConfigResponse(cfg)})
}

// Voices GET /api/tts/voices?provider=&refresh=1&locale=zh
func (h *TTSHandler) Voices(c *gin.Context) {
	refresh := c.Query("refresh") == "1" || strings.EqualFold(c.Query("refresh"), "true")
	list, err := service.ListTTSVoices(c.Request.Context(), c.Query("provider"), refresh, c.Query("locale"))
	if err != nil {
		writeTTSError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// Synthesize POST /api/tts/synthesize → 音频二进制
func (h *TTSHandler) Synthesize(c *gin.Context) {
	var req service.TTSSynthesizeParams
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误", "code": "invalid_request"})
		return
	}
	isAdmin, aiEnabled := ttsUserFlags(c)
	if err := service.CheckTTSAccess(service.LoadTTSConfig(), isAdmin, aiEnabled); err != nil {
		writeTTSError(c, err)
		return
	}
	res, err := service.SynthesizeTTS(c.Request.Context(), req)
	if err != nil {
		writeTTSError(c, err)
		return
	}
	serveTTSAudio(c, res, false)
}

// Test POST /api/tts/test（管理员）：可携带未保存的配置，不走缓存，返回 data URL 便于试听。
func (h *TTSHandler) Test(c *gin.Context) {
	var req struct {
		Config json.RawMessage `json:"config"`
		Text   string          `json:"text"`
		Voice  string          `json:"voice"`
	}
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "请求体格式错误", "code": "invalid_request"})
		return
	}
	cfg := service.LoadTTSConfig()
	if len(req.Config) > 0 && string(req.Config) != "null" {
		next, err := service.ApplyTTSConfigUpdate(cfg, req.Config)
		if err != nil {
			e := service.AsTTSError(err)
			c.JSON(e.Status, gin.H{"success": false, "error": e.Message, "code": e.Code})
			return
		}
		cfg = next
	}
	res, err := service.TestTTSConfig(c.Request.Context(), cfg, req.Text, req.Voice)
	if err != nil {
		e := service.AsTTSError(err)
		if e.Status >= 500 {
			log.Printf("[tts] 测试失败: %v", err)
		}
		c.JSON(e.Status, gin.H{"success": false, "error": e.Message, "code": e.Code})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":   true,
		"provider":  res.Provider,
		"voice":     res.Voice,
		"format":    res.Format,
		"mimeType":  res.MimeType,
		"bytes":     len(res.Audio),
		"latencyMs": res.LatencyMs,
		"audio":     "data:" + res.MimeType + ";base64," + base64.StdEncoding.EncodeToString(res.Audio),
	})
}

// CacheStats GET /api/tts/cache（管理员）
func (h *TTSHandler) CacheStats(c *gin.Context) {
	c.JSON(http.StatusOK, service.GetTTSCacheStats())
}

// ClearCache DELETE /api/tts/cache（管理员）
func (h *TTSHandler) ClearCache(c *gin.Context) {
	if err := service.ClearTTSCache(); err != nil {
		log.Printf("[tts] 清理缓存失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "清理 TTS 缓存失败", "code": "internal"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
