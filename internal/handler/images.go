package handler

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/service"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

// ImageHandler handles all image-serving API endpoints.
// checkComicAccess 验证当前用户是否有权访问指定漫画（canView）。
// 返回 nil 表示有权访问；否则已写入 401/403 响应。
func checkComicAccess(c *gin.Context, comicID string) error {
	uid := getUserID(c)
	if uid == "" {
		return nil // 单用户模式兼容
	}
	ok, err := store.UserCanViewComic(uid, comicID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check access"})
		return err
	}
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this comic"})
		return fmt.Errorf("access denied")
	}
	return nil
}

// checkComicDownloadAccess 验证当前用户是否有权下载指定漫画（canDownload）。
// 返回 nil 表示有权访问；否则已写入 401/403 响应。
func checkComicDownloadAccess(c *gin.Context, comicID string) error {
	uid := getUserID(c)
	if uid == "" {
		return nil // 单用户模式兼容
	}
	ok, err := store.UserCanDownloadComic(uid, comicID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check access"})
		return err
	}
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have download access to this comic"})
		return fmt.Errorf("download access denied")
	}
	return nil
}

// checkComicManageAccess 验证当前用户是否有权管理指定漫画（canManage）。
// 返回 nil 表示有权访问；否则已写入 401/403 响应。
func checkComicManageAccess(c *gin.Context, comicID string) error {
	uid := getUserID(c)
	if uid == "" {
		return nil // 单用户模式兼容
	}
	ok, err := store.UserCanManageComic(uid, comicID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check access"})
		return err
	}
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have manage access to this comic"})
		return fmt.Errorf("manage access denied")
	}
	return nil
}

// checkLibraryManageAccess 验证当前用户是否有权管理指定书库（canManage）。
// 返回 nil 表示有权访问；否则已写入 401/403 响应。
func checkLibraryManageAccess(c *gin.Context, libraryID string) error {
	uid := getUserID(c)
	if uid == "" {
		return nil // 单用户模式兼容
	}
	ok, err := store.UserCanManageLibrary(uid, libraryID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check access"})
		return err
	}
	if !ok {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have manage access to this library"})
		return fmt.Errorf("manage access denied")
	}
	return nil
}

type ImageHandler struct{}

const contextKeyPrivateImageCache = "private_image_cache"

// NewImageHandler creates a new ImageHandler.
func NewImageHandler() *ImageHandler {
	return &ImageHandler{}
}

// ============================================================
// GET /api/comics/:id/pages — Get page list
// ============================================================

func (h *ImageHandler) GetPages(c *gin.Context) {
	id := c.Param("id")

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}
	start := time.Now()
	result, err := service.GetComicPagesEx(id)
	if err != nil {
		log.Printf("[pages] GetComicPagesEx failed for %s (%s) after %v: %v", id, comic.Filename, time.Since(start), err)
		errMsg := err.Error()
		// 为用户提供更友好的错误提示
		if strings.Contains(errMsg, "parse MOBI") || strings.Contains(errMsg, "ebook-convert") {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "MOBI/AZW3 文件解析失败，该文件可能已损坏或使用了不支持的加密/压缩格式。"})
		} else if strings.Contains(errMsg, "PDF page count") {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "无法获取 PDF 总页数，该文件可能已加密或结构异常。请确认服务器已安装 mutool / pdfinfo / pdftoppm。"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": errMsg})
		}
		return
	}
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		log.Printf("[pages] Slow page list for %s (%s): %d pages in %v", id, comic.Filename, len(result.Entries), elapsed)
	}

	type pageInfo struct {
		Index       int    `json:"index"`
		Name        string `json:"name"`
		URL         string `json:"url"`
		Title       string `json:"title,omitempty"`
		Level       *int   `json:"level,omitempty"`
		ParentIndex *int   `json:"parentIndex,omitempty"`
		HasChildren bool   `json:"hasChildren,omitempty"`
	}
	pageList := make([]pageInfo, len(result.Entries))
	for i, name := range result.Entries {
		pi := pageInfo{
			Index: i,
			Name:  name,
		}
		if result.IsNovel {
			pi.URL = fmt.Sprintf("/api/comics/%s/chapter/%d", id, i)
			if result.ChapterTitles != nil && i < len(result.ChapterTitles) {
				pi.Title = result.ChapterTitles[i]
			}
			if i < len(result.ChapterInfos) {
				info := result.ChapterInfos[i]
				level := info.Level
				pi.Level = &level
				if info.ParentIndex >= 0 {
					parentIndex := info.ParentIndex
					pi.ParentIndex = &parentIndex
				}
				pi.HasChildren = info.HasChildren
			}
		} else {
			pi.URL = fmt.Sprintf("/api/comics/%s/page/%d", id, i)
		}
		pageList[i] = pi
	}

	// Sync pageCount & fileSize whenever live parsing sees a changed count or file size
	totalPages := len(result.Entries)
	if totalPages > 0 {
		service.SyncComicFileStatsAfterParse(id, comic.PageCount, comic.FileSize, totalPages)
	}

	c.JSON(http.StatusOK, gin.H{
		"comicId":    id,
		"title":      comic.Title,
		"totalPages": len(result.Entries),
		"pages":      pageList,
		"isNovel":    result.IsNovel,
		"isPdf":      result.IsPdf,
	})
}

// ============================================================
// GET /api/comics/:id/page/:pageIndex — Get page image
// ============================================================

func (h *ImageHandler) GetPageImage(c *gin.Context) {
	id := c.Param("id")
	pageIndexStr := c.Param("pageIndex")

	pageIndex, err := strconv.Atoi(pageIndexStr)
	if err != nil || pageIndex < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid page index"})
		return
	}

	// Verify comic exists
	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}
	result, err := service.GetPageFile(id, pageIndex)
	if err != nil {
		errMsg := err.Error()
		log.Printf("[page] GetPageImage failed for %s page %d: %v", id, pageIndex, err)
		// PDF渲染工具缺失 → 返回 500 + 友好提示
		if strings.Contains(errMsg, "no PDF renderer available") {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "PDF 阅读需要安装 PDF 渲染工具（mutool / pdftoppm / imagemagick），Docker 镜像已内置。如非 Docker 部署请手动安装。"})
		} else if strings.Contains(errMsg, "render PDF page") {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("PDF 页面渲染失败: %s", errMsg)})
		} else {
			c.JSON(http.StatusNotFound, gin.H{"error": "Page not found: " + errMsg})
		}
		return
	}
	if result == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Page not found"})
		return
	}

	file, err := os.Open(result.Path)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Page cache unavailable"})
		return
	}
	defer file.Close()
	c.Header("Content-Type", result.MimeType)
	c.Header("Cache-Control", "private, no-cache")
	c.Header("ETag", result.ETag)
	http.ServeContent(c.Writer, c.Request, filepath.Base(result.Path), result.ModTime, file)
}

// ============================================================
// GET /api/comics/:id/thumbnail — Get thumbnail
// ============================================================

func thumbnailETagFromStat(stat os.FileInfo) string {
	return fmt.Sprintf(`"%s-%s"`,
		strconv.FormatInt(stat.ModTime().UnixMilli(), 36),
		strconv.FormatInt(stat.Size(), 36),
	)
}

func setThumbnailCacheHeaders(c *gin.Context, etag string) {
	cacheControl := "public, max-age=300, must-revalidate"
	if c.GetBool(contextKeyPrivateImageCache) {
		cacheControl = "private, max-age=300, must-revalidate"
		c.Header("Vary", "Authorization, Cookie")
	}
	c.Header("Cache-Control", cacheControl)
	c.Header("ETag", etag)
}

func (h *ImageHandler) GetThumbnail(c *gin.Context) {
	id := c.Param("id")

	// 合集封面：ID 以 "group_" 前缀开头时，走合集封面缓存逻辑
	if strings.HasPrefix(id, "group_") {
		h.serveGroupCoverThumbnail(c, id)
		return
	}
	if strings.HasPrefix(id, "series_") {
		h.serveSeriesCoverThumbnail(c, strings.TrimPrefix(id, "series_"))
		return
	}

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}

	if ifNoneMatch := c.GetHeader("If-None-Match"); ifNoneMatch != "" && comic.CoverAspectRatio > 0 {
		if _, stat, ok := archive.ResolveThumbnailCachePath(id); ok && stat != nil {
			etag := thumbnailETagFromStat(stat)
			if ifNoneMatch == etag {
				setThumbnailCacheHeaders(c, etag)
				c.Status(http.StatusNotModified)
				return
			}
		}
	}

	thumbnail, mimeType, aspectRatio, err := service.GetComicThumbnail(id)
	if err != nil || thumbnail == nil {
		log.Printf("[thumbnail] Failed for %s (%s): %v", id, comic.Filename, err)
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("Thumbnail unavailable: %v", err)})
		return
	}

	// Store aspect ratio to DB if it was detected (non-zero) and comic doesn't have one yet
	if aspectRatio > 0 && comic.CoverAspectRatio == 0 {
		go func() {
			_ = store.UpdateComicFields(id, map[string]interface{}{"coverAspectRatio": aspectRatio})
		}()
	}

	// Generate ETag based on thumbnail file mtime + size
	etag := fmt.Sprintf(`"%d"`, len(thumbnail))
	if _, stat, ok := archive.ResolveThumbnailCachePath(id); ok && stat != nil {
		etag = thumbnailETagFromStat(stat)
	}
	setThumbnailCacheHeaders(c, etag)

	// Check If-None-Match for 304
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}

	c.Header("Content-Type", mimeType)
	c.Header("Content-Length", strconv.Itoa(len(thumbnail)))
	c.Data(http.StatusOK, mimeType, thumbnail)
}

// serveGroupCoverThumbnail 处理合集封面缩略图请求（通过 group_ 前缀识别）。
// 复用 /api/comics/:id/thumbnail 端点，ID 格式为 "group_{groupID}"。
func (h *ImageHandler) serveGroupCoverThumbnail(c *gin.Context, id string) {
	// 解析 groupID：从 "group_{groupID}" 中提取
	groupIDStr := strings.TrimPrefix(id, "group_")
	groupID, err := strconv.Atoi(groupIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的合集ID"})
		return
	}

	group, err := store.GetGroupByID(groupID)
	if err != nil || group == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "合集不存在"})
		return
	}

	// 尝试读取本地缓存（兼容二级分片与旧平铺路径）
	cachePath, stat, found := archive.ResolveGroupCoverCachePath(groupID)
	if found {
		if data, err := os.ReadFile(cachePath); err == nil && len(data) > 0 {
			etag := fmt.Sprintf(`"%d"`, len(data))
			if stat != nil {
				etag = fmt.Sprintf(`"%s-%s"`,
					strconv.FormatInt(stat.ModTime().UnixMilli(), 36),
					strconv.FormatInt(stat.Size(), 36),
				)
			}
			if c.GetHeader("If-None-Match") == etag {
				c.Header("ETag", etag)
				c.Status(http.StatusNotModified)
				return
			}
			c.Header("Content-Type", http.DetectContentType(data))
			c.Header("Cache-Control", "public, max-age=300, must-revalidate")
			c.Header("Content-Length", strconv.Itoa(len(data)))
			c.Header("ETag", etag)
			c.Data(http.StatusOK, c.Writer.Header().Get("Content-Type"), data)
			return
		}
	}

	// 本地缓存不存在：异步下载，临时重定向到外部 URL
	rawCoverURL, err := store.GetGroupStoredCoverURL(groupID)
	if err == nil && rawCoverURL != "" {
		switch {
		case strings.HasPrefix(rawCoverURL, "http://") || strings.HasPrefix(rawCoverURL, "https://"):
			go service.DownloadGroupCover(groupID, rawCoverURL)
			c.Redirect(http.StatusTemporaryRedirect, rawCoverURL)
			return
		case strings.HasPrefix(rawCoverURL, "data:image/"):
			if err := service.CacheGroupCoverDataURL(groupID, rawCoverURL); err == nil {
				if data, err := os.ReadFile(cachePath); err == nil && len(data) > 0 {
					c.Data(http.StatusOK, http.DetectContentType(data), data)
					return
				}
			}
		}
	}

	if group.CoverURL != "" && !strings.HasPrefix(group.CoverURL, "/api/comics/group_") {
		c.Redirect(http.StatusTemporaryRedirect, group.CoverURL)
		return
	}

	// Fallback: 重定向到第一本漫画的缩略图
	if len(group.Comics) > 0 {
		firstCover := group.Comics[0].CoverURL
		if firstCover != "" {
			c.Redirect(http.StatusTemporaryRedirect, firstCover)
			return
		}
	}

	c.JSON(http.StatusNotFound, gin.H{"error": "封面不可用"})
}

func (h *ImageHandler) serveSeriesCoverThumbnail(c *gin.Context, seriesID string) {
	detail, err := store.GetSeriesDetail(seriesID, getUserID(c))
	if err != nil || detail == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "目录作品不存在"})
		return
	}
	allowed, err := store.UserCanViewLibrary(getUserID(c), detail.Series.LibraryID)
	if err != nil || !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权访问该书库"})
		return
	}

	cachePath, stat, found := archive.ResolveSeriesCoverCachePath(seriesID)
	if found {
		if data, err := os.ReadFile(cachePath); err == nil && len(data) > 0 {
			etag := fmt.Sprintf(`"%d"`, len(data))
			if stat != nil {
				etag = fmt.Sprintf(`"%s-%s"`,
					strconv.FormatInt(stat.ModTime().UnixMilli(), 36),
					strconv.FormatInt(stat.Size(), 36),
				)
			}
			if c.GetHeader("If-None-Match") == etag {
				c.Header("ETag", etag)
				c.Status(http.StatusNotModified)
				return
			}
			c.Header("Content-Type", http.DetectContentType(data))
			c.Header("Cache-Control", "public, max-age=300, must-revalidate")
			c.Header("Content-Length", strconv.Itoa(len(data)))
			c.Header("ETag", etag)
			c.Data(http.StatusOK, c.Writer.Header().Get("Content-Type"), data)
			return
		}
	}

	rawCoverURL, err := store.GetSeriesStoredCoverURL(seriesID)
	if err == nil && (strings.HasPrefix(rawCoverURL, "http://") || strings.HasPrefix(rawCoverURL, "https://")) {
		go service.DownloadSeriesCover(seriesID, rawCoverURL)
		c.Redirect(http.StatusTemporaryRedirect, rawCoverURL)
		return
	}
	if detail.Series.CoverComicID != "" {
		c.Redirect(http.StatusTemporaryRedirect, store.BuildComicCoverURL(detail.Series.CoverComicID))
		return
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "目录作品封面不可用"})
}

// ============================================================
// POST /api/comics/:id/cover — Upload/fetch/reset cover
// ============================================================

func (h *ImageHandler) UpdateCover(c *gin.Context) {
	id := c.Param("id")

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	// Use canonical sharded cache path (consistent with GenerateThumbnail).
	// Do NOT clear existing covers until replacement input is validated & encoded,
	// so failed/invalid requests never destroy a comic's working cover.
	cachePath := archive.ThumbnailCachePath(id)
	saveCover := func(thumbnail []byte) error {
		archive.ClearThumbnailCache(id)
		if err := archive.EnsureThumbnailParentDir(cachePath); err != nil {
			return err
		}
		return os.WriteFile(cachePath, thumbnail, 0644)
	}

	contentType := c.GetHeader("Content-Type")

	// Case 1: FormData file upload
	if isMultipart(contentType) {
		file, _, err := c.Request.FormFile("file")
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "No file provided"})
			return
		}
		defer file.Close()

		imgData, err := io.ReadAll(file)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read file"})
			return
		}

		thumbnail, _, err := archive.ResizeImageToWebP(imgData,
			config.GetThumbnailWidth(), config.GetThumbnailHeight(), 85)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process image"})
			return
		}

		if err := saveCover(thumbnail); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save thumbnail"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "source": "upload"})
		return
	}

	// Case 2: JSON body
	var body struct {
		URL                string `json:"url"`
		Reset              bool   `json:"reset"`
		PageIndex          *int   `json:"pageIndex"`          // 从内页选择（漫画/PDF）
		EmbeddedImageIndex *int   `json:"embeddedImageIndex"` // 从小说内嵌图片选择
		DirectoryImage     string `json:"directoryImage"`     // 从当前目录选择图片文件
		UseFirstPage       bool   `json:"useFirstPage"`       // 一键"使用第一张图"
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	// Reset to default
	if body.Reset {
		archive.ClearThumbnailCache(id)
		c.JSON(http.StatusOK, gin.H{"success": true, "source": "reset"})
		return
	}

	// 一键"使用第一张图"作为封面：
	// - 漫画/图片夹/PDF/EPUB/MOBI/AZW3 都通过 GenerateThumbnail 自动选择最合适的来源
	if body.UseFirstPage {
		if err := generateAndSaveFirstPageCover(id, cachePath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "source": "first_page"})
		return
	}

	// 小说内嵌图片选择
	if body.EmbeddedImageIndex != nil {
		img, err := service.GetEmbeddedImageData(id, *body.EmbeddedImageIndex)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to extract embedded image: " + err.Error()})
			return
		}
		thumbnail, _, err := archive.ResizeImageToWebP(img.Data,
			config.GetThumbnailWidth(), config.GetThumbnailHeight(), 85)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process image"})
			return
		}
		if err := saveCover(thumbnail); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save thumbnail"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "source": "embedded", "embeddedImageIndex": *body.EmbeddedImageIndex})
		return
	}

	// 从同目录图片文件选择封面
	if body.DirectoryImage != "" {
		img, err := service.GetDirectoryImageData(id, body.DirectoryImage)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrInvalidDirectoryImage):
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid directory image filename"})
			case errors.Is(err, service.ErrDirectoryImageNotFound):
				c.JSON(http.StatusNotFound, gin.H{"error": "Directory image not found"})
			case errors.Is(err, service.ErrDirectoryImageTooLarge):
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Image too large (max 20MB)"})
			default:
				c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read directory image: " + err.Error()})
			}
			return
		}
		thumbnail, _, err := archive.ResizeImageToWebP(img.Data,
			config.GetThumbnailWidth(), config.GetThumbnailHeight(), 85)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process image"})
			return
		}
		if err := saveCover(thumbnail); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save thumbnail"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "source": "directory", "directoryImage": img.Name})
		return
	}

	// P4: Select cover from archive page
	if body.PageIndex != nil {
		imgData, err := service.GetPageImageData(id, *body.PageIndex)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to extract page: " + err.Error()})
			return
		}

		thumbnail, _, err := archive.ResizeImageToWebP(imgData,
			config.GetThumbnailWidth(), config.GetThumbnailHeight(), 85)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process image"})
			return
		}

		if err := saveCover(thumbnail); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save thumbnail"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "source": "archive", "pageIndex": *body.PageIndex})
		return
	}

	// Fetch from URL
	if body.URL != "" {
		imgData, status, err := service.FetchSafeExternalImage(body.URL, 15*time.Second)
		if err != nil {
			switch {
			case errors.Is(err, service.ErrInvalidExternalURL):
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid URL: only http/https schemes are allowed"})
			case errors.Is(err, service.ErrBlockedExternalURL):
				c.JSON(http.StatusBadRequest, gin.H{"error": "Blocked URL: private or local network addresses are not allowed"})
			case errors.Is(err, service.ErrExternalImageTooLarge):
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Image too large (max 20MB)"})
			default:
				c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Failed to fetch image: %d", status)})
			}
			return
		}

		thumbnail, _, err := archive.ResizeImageToWebP(imgData,
			config.GetThumbnailWidth(), config.GetThumbnailHeight(), 85)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to process image"})
			return
		}

		if err := saveCover(thumbnail); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save thumbnail"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "source": "url"})
		return
	}

	c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
}

// isMultipart checks if a Content-Type header indicates multipart form data.
func isMultipart(ct string) bool {
	return strings.HasPrefix(ct, "multipart/form-data")
}

// generateAndSaveFirstPageCover 通过通用的 GenerateThumbnail 流程生成封面，
// 内部按文件类型自动选择：PDF=渲染第一页；EPUB/MOBI/AZW3=取内嵌封面；漫画=取第一张图。
// 同时把结果按 cover 上传规格 (85% 质量) 重新落盘到 cachePath。
func generateAndSaveFirstPageCover(comicID, cachePath string) error {
	fp, _, err := service.FindComicFilePath(comicID)
	if err != nil {
		return fmt.Errorf("file not found: %w", err)
	}

	// 确认源文件存在后再清掉旧缓存（避免 GenerateThumbnail 直接命中旧缓存）
	archive.ClearThumbnailCache(comicID)

	// GenerateThumbnail 已经自动处理了所有格式的 "第一张图" 提取逻辑
	thumbnail, _, _, err := archive.GenerateThumbnail(fp, comicID)
	if err != nil {
		return fmt.Errorf("generate thumbnail: %w", err)
	}
	if len(thumbnail) == 0 {
		return fmt.Errorf("empty thumbnail generated")
	}

	if err := archive.EnsureThumbnailParentDir(cachePath); err != nil {
		return fmt.Errorf("create thumbnail dir: %w", err)
	}
	if err := os.WriteFile(cachePath, thumbnail, 0644); err != nil {
		return fmt.Errorf("save thumbnail: %w", err)
	}
	return nil
}

// ============================================================
// GET /api/comics/:id/pdf — Stream PDF file for frontend rendering
// ============================================================

func (h *ImageHandler) GetPdfFile(c *gin.Context) {
	id := c.Param("id")

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}
	fp, _, err := service.FindComicFilePath(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found: " + err.Error()})
		return
	}

	// 验证是 PDF 文件
	if archive.DetectType(fp) != archive.TypePdf {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Not a PDF file"})
		return
	}

	// 获取文件信息
	fileInfo, err := os.Stat(fp)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
		return
	}

	// 设置响应头
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Length", strconv.FormatInt(fileInfo.Size(), 10))
	c.Header("Content-Disposition", "inline") // 防止微信浏览器触发下载
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "public, max-age=86400")
	c.Header("Accept-Ranges", "bytes")

	// 支持 Range 请求（PDF.js 需要）
	c.File(fp)
}

// ============================================================
// GET /api/comics/:id/chapter/:chapterIndex — Get chapter text content
// ============================================================

func (h *ImageHandler) GetChapterContent(c *gin.Context) {
	id := c.Param("id")
	chapterIndexStr := c.Param("chapterIndex")

	chapterIndex, err := strconv.Atoi(chapterIndexStr)
	if err != nil || chapterIndex < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid chapter index"})
		return
	}

	// Verify comic exists
	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}
	start := time.Now()
	chapter, err := service.GetChapterContent(id, chapterIndex)
	if err != nil {
		log.Printf("[chapter] GetChapterContent failed for %s chapter %d after %v: %v", id, chapterIndex, time.Since(start), err)
		c.JSON(http.StatusNotFound, gin.H{"error": "Chapter not found: " + err.Error()})
		return
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		log.Printf("[chapter] Slow chapter load for %s chapter %d: %v", id, chapterIndex, elapsed)
	}

	c.JSON(http.StatusOK, gin.H{
		"content":  chapter.Content,
		"title":    chapter.Title,
		"mimeType": chapter.MimeType,
	})
}

// ============================================================
// GET /api/comics/:id/epub-resource/*resourcePath — Get EPUB resource (images, etc.)
// ============================================================

func (h *ImageHandler) GetEpubResource(c *gin.Context) {
	id := c.Param("id")
	resourcePath := c.Param("resourcePath")

	// Strip leading slash
	if len(resourcePath) > 0 && resourcePath[0] == '/' {
		resourcePath = resourcePath[1:]
	}

	if resourcePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No resource path provided"})
		return
	}

	// Verify comic exists
	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}
	result, err := service.GetEpubResource(id, resourcePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Resource not found: " + err.Error()})
		return
	}

	// Generate ETag
	etag := `"` + archive.ContentMD5(result.Data) + `"`
	if c.GetHeader("If-None-Match") == etag {
		c.Header("ETag", etag)
		c.Status(http.StatusNotModified)
		return
	}

	c.Header("Content-Type", result.MimeType)
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("Content-Length", strconv.Itoa(len(result.Data)))
	c.Header("ETag", etag)
	c.Data(http.StatusOK, result.MimeType, result.Data)
}

// ============================================================
// POST /api/comics/:id/warmup — 预热页面缓存（减少阅读时的冷启动延迟）
// ============================================================

func (h *ImageHandler) WarmupPages(c *gin.Context) {
	id := c.Param("id")

	// 权限校验：检查用户是否有权访问该漫画
	if err := checkComicAccess(c, id); err != nil {
		return
	}

	// Verify comic exists
	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	var body struct {
		StartPage int    `json:"startPage"` // 起始页码（0-based）
		Count     int    `json:"count"`     // 预热页数; -1 renews only the reading lease
		SessionID string `json:"sessionId"`
	}
	if err := c.ShouldBindJSON(&body); err != nil && err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid warmup request"})
		return
	}
	if body.StartPage < 0 || body.Count < -1 || len(body.SessionID) > 128 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid warmup request"})
		return
	}
	if body.Count == 0 {
		body.Count = 8
	}
	if body.Count > 30 {
		body.Count = 30 // 限制最大预热页数
	}

	active := service.TouchReadingSession(getUserID(c), id, body.SessionID)
	if active && body.Count > 0 {
		service.WarmupPages(id, body.StartPage, body.Count)
	}

	c.JSON(http.StatusOK, gin.H{
		"success":           true,
		"comicId":           id,
		"startPage":         body.StartPage,
		"count":             body.Count,
		"sessionActive":     active,
		"sessionTtlSeconds": int(service.ReadingSessionTTL.Seconds()),
		"message":           "Warmup started in background",
	})
}

// ============================================================
// POST /api/comics/:id/warmup-done — 阅读结束，释放阅读锁
// ============================================================

func (h *ImageHandler) WarmupDone(c *gin.Context) {
	id := c.Param("id")

	// 权限校验：检查用户是否有权访问该漫画
	if err := checkComicAccess(c, id); err != nil {
		return
	}

	var body struct {
		SessionID string `json:"sessionId"`
	}
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&body); err != nil || len(body.SessionID) > 128 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid reading session"})
			return
		}
	}
	service.EndReadingSession(getUserID(c), id, body.SessionID)
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// ============================================================
// GET /api/comics/:id/embedded-images — 列出小说类型内嵌图片
// ============================================================

func (h *ImageHandler) GetEmbeddedImages(c *gin.Context) {
	id := c.Param("id")

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}
	images, supported, err := service.ListEmbeddedImages(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error(), "supported": supported})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"comicId":   id,
		"supported": supported,
		"total":     len(images),
		"images":    images,
	})
}

// ============================================================
// GET /api/comics/:id/embedded-image/:index — 获取单张内嵌图片
// ============================================================

func (h *ImageHandler) GetEmbeddedImage(c *gin.Context) {
	id := c.Param("id")
	indexStr := c.Param("index")
	index, err := strconv.Atoi(indexStr)
	if err != nil || index < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid image index"})
		return
	}

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	if err := checkComicAccess(c, id); err != nil {
		return
	}
	img, err := service.GetEmbeddedImageData(id, index)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Embedded image not found: " + err.Error()})
		return
	}

	etag := `"` + archive.ContentMD5(img.Data) + `"`
	if c.GetHeader("If-None-Match") == etag {
		c.Header("ETag", etag)
		c.Status(http.StatusNotModified)
		return
	}

	c.Header("Content-Type", img.MimeType)
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("Content-Length", strconv.Itoa(len(img.Data)))
	c.Header("ETag", etag)
	c.Data(http.StatusOK, img.MimeType, img.Data)
}

// ============================================================
// GET /api/comics/:id/directory-images — 列出当前同目录图片文件
// ============================================================

func (h *ImageHandler) GetDirectoryImages(c *gin.Context) {
	id := c.Param("id")

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	images, relDir, err := service.ListDirectoryImages(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"comicId":   id,
		"directory": relDir,
		"total":     len(images),
		"images":    images,
	})
}

// ============================================================
// GET /api/comics/:id/directory-image?name=... — 预览当前同目录图片文件
// ============================================================

func (h *ImageHandler) GetDirectoryImage(c *gin.Context) {
	id := c.Param("id")
	name := c.Query("name")

	comic, err := store.GetComicByID(id)
	if err != nil || comic == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Comic not found"})
		return
	}

	img, err := service.GetDirectoryImageData(id, name)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidDirectoryImage):
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid directory image filename"})
		case errors.Is(err, service.ErrDirectoryImageNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "Directory image not found"})
		case errors.Is(err, service.ErrDirectoryImageTooLarge):
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Image too large (max 20MB)"})
		default:
			c.JSON(http.StatusNotFound, gin.H{"error": "Directory image not found: " + err.Error()})
		}
		return
	}

	etag := `"` + archive.ContentMD5(img.Data) + `"`
	if c.GetHeader("If-None-Match") == etag {
		c.Header("ETag", etag)
		c.Status(http.StatusNotModified)
		return
	}

	c.Header("Content-Type", img.MimeType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=300")
	c.Header("Content-Length", strconv.Itoa(len(img.Data)))
	c.Header("ETag", etag)
	c.Data(http.StatusOK, img.MimeType, img.Data)
}
