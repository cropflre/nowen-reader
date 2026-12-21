package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/middleware"
)

func registerComicRoutes(api *gin.RouterGroup) {
	// Comics CRUD (Phase 2)
	// ============================================================
	comic := NewComicHandler()
	catalog := NewCatalogHandler()
	chapterRules := NewNovelChapterRuleHandler()

	catalogRead := api.Group("/catalog")
	catalogRead.Use(middleware.AuthRequired())
	{
		catalogRead.GET("/items", reconcileOwnershipBeforeList(), catalog.ListItems)
	}

	// TXT novel chapter rules — readable by authenticated users so every client
	// can resolve the same per-book chapter structure. Global rule mutations are
	// instance-level configuration and remain admin-only.
	chapterRulesRead := api.Group("/novel/chapter-rules")
	chapterRulesRead.Use(middleware.AuthRequired())
	{
		chapterRulesRead.GET("", chapterRules.List)
		chapterRulesRead.POST("/preview", chapterRules.Preview)
	}
	chapterRulesWrite := api.Group("/novel/chapter-rules")
	chapterRulesWrite.Use(middleware.AdminRequired())
	{
		chapterRulesWrite.POST("", chapterRules.Create)
		chapterRulesWrite.PUT("/:ruleId", chapterRules.Update)
		chapterRulesWrite.DELETE("/:ruleId", chapterRules.Delete)
	}

	// Comics read operations — require auth
	comicsRead := api.Group("/comics")
	comicsRead.Use(middleware.AuthRequired())
	{
		comicsRead.GET("", reconcileOwnershipBeforeList(), comic.ListComicsShelfSafe)
		comicsRead.GET("/duplicates", comic.DetectDuplicates)
		comicsRead.POST("/batch", recordOnlyBatchDeleteGuard(), comic.BatchOperation)
	}

	// Comics write ops (require admin)
	comicsWrite := api.Group("/comics")
	comicsWrite.Use(middleware.AdminRequired())
	{
		comicsWrite.PUT("/reorder", comic.Reorder)
	}

	// Comics admin ops (require admin)
	comicsAdmin := api.Group("/comics")
	comicsAdmin.Use(middleware.AdminRequired())
	{
		comicsAdmin.POST("/cleanup", comic.CleanupInvalid)
		comicsAdmin.POST("/redetect-types", comic.RedetectTypes)
	}

	// Single comic read — require auth
	comicByID := api.Group("/comics/:id")
	comicByID.Use(middleware.AuthRequired())
	{
		comicByID.GET("", comic.GetComic)
		comicByID.GET("/download", comic.DownloadComic)
		comicByID.GET("/chapter-rule", chapterRules.GetComicRule)
		comicByID.GET("/search", comic.SearchNovel)
	}

	// Single comic write operations (require manage permission)
	comicByIDWrite := api.Group("/comics/:id")
	comicByIDWrite.Use(middleware.RequireComicManagePermission())
	{

		// Tags per comic
		comicByIDWrite.POST("/tags", comic.AddTags)
		comicByIDWrite.DELETE("/tags", comic.RemoveTag)
		comicByIDWrite.DELETE("/tags/clear-all", comic.ClearAllTags)

		// Categories per comic
		comicByIDWrite.POST("/categories", comic.AddCategories)
		comicByIDWrite.PUT("/categories", comic.SetCategories)
		comicByIDWrite.DELETE("/categories", comic.RemoveCategory)

		// Metadata editing
		comicByIDWrite.PUT("/metadata", comic.UpdateMetadata)
		comicByIDWrite.PUT("/chapter-rule", chapterRules.SetComicRule)
		comicByIDWrite.POST("/refresh-file", comic.RefreshFile)

		// Edition group binding & splitting
		comicByIDWrite.POST("/editions/bind", comic.BindEditions)
		comicByIDWrite.POST("/editions/split", comic.SplitEditions)

		// Delete comic
		comicByIDWrite.DELETE("", recordOnlySingleDeleteGuard(), comic.DeleteComic)
	}

	// 阅读进度和状态（所有登录用户可用）
	readerAssets := NewReaderAssetsHandler()
	comicByIDAuth := api.Group("/comics/:id")
	comicByIDAuth.Use(middleware.AuthRequired())
	{
		comicByIDAuth.PUT("/progress", comic.UpdateProgress)
		comicByIDAuth.PUT("/reading-status", comic.SetReadingStatus)
		comicByIDAuth.PUT("/favorite", comic.ToggleFavorite)
		comicByIDAuth.PUT("/rating", comic.UpdateRating)

		// 云端同步书签与划线批注（按用户 + 书库权限隔离）
		comicByIDAuth.GET("/bookmarks", readerAssets.ListBookmarks)
		comicByIDAuth.POST("/bookmarks", readerAssets.UpsertBookmark)
		comicByIDAuth.PUT("/bookmarks/:bookmarkId", readerAssets.UpdateBookmark)
		comicByIDAuth.DELETE("/bookmarks/:bookmarkId", readerAssets.DeleteBookmark)
		comicByIDAuth.POST("/bookmarks/import", readerAssets.ImportBookmarks)

		comicByIDAuth.GET("/highlights", readerAssets.ListHighlights)
		comicByIDAuth.POST("/highlights", readerAssets.UpsertHighlight)
		comicByIDAuth.PUT("/highlights/:highlightId", readerAssets.UpdateHighlight)
		comicByIDAuth.DELETE("/highlights/:highlightId", readerAssets.DeleteHighlight)
		comicByIDAuth.POST("/highlights/import", readerAssets.ImportHighlights)
		comicByIDAuth.GET("/highlights/export", readerAssets.ExportHighlights)
	}

	// ============================================================

	// Sync trigger — requires admin
	syncTrigger := api.Group("")
	syncTrigger.Use(middleware.AdminRequired())
	{
		syncTrigger.POST("/sync", reconcileOwnershipAfterScan(), rebuildSeriesAfterScan(), comic.TriggerSync)
	}

	// Image serving (Phase 3) — all require auth
	img := NewImageHandler()

	comicByID.GET("/pages", img.GetPagesConfigured)
	comicByID.GET("/thumbnail", img.GetThumbnail)
	comicByIDWrite.POST("/cover", img.UpdateCover)
	comicByIDWrite.GET("/directory-images", img.GetDirectoryImages)
	comicByIDWrite.GET("/directory-image", img.GetDirectoryImage)

	// Resource serving — require auth (registered on a dedicated group)
	imgRead := api.Group("/comics/:id")
	imgRead.Use(middleware.AuthRequired())
	{
		imgRead.GET("/page/:pageIndex", img.GetPageImage)
		imgRead.GET("/pdf", img.GetPdfFile)
		imgRead.GET("/pdf-range", img.GetPdfRangeFile)
		imgRead.GET("/chapter/:chapterIndex", img.GetChapterContentConfigured)
		imgRead.GET("/epub-resource/*resourcePath", img.GetEpubResource)
		imgRead.GET("/embedded-images", img.GetEmbeddedImages)
		imgRead.GET("/embedded-image/:index", img.GetEmbeddedImage)
		imgRead.POST("/warmup", img.WarmupPages)
		imgRead.POST("/warmup-done", img.WarmupDone)
	}

	// 听书 AI 增强（需要 AI 权限）
	audiobook := &AudiobookHandler{}
	audiobookGroup := api.Group("/comics/:id")
	audiobookGroup.Use(middleware.AIRequired())
	{
		audiobookGroup.POST("/chapter/:index/audiobook/prepare", audiobook.Prepare)
	}

	// 听书清单与逐段音频（登录 + 书库可见即可；不要求 AI 权限，清单默认不消耗 Token）。
	// GET 树上已有 /chapter/:chapterIndex，这里必须沿用同名参数。
	audiobookRead := api.Group("/comics/:id")
	audiobookRead.Use(middleware.AuthRequired())
	{
		audiobookRead.GET("/chapter/:chapterIndex/audiobook/manifest", audiobook.Manifest)
		audiobookRead.GET("/chapter/:chapterIndex/audiobook/audio/:segment", audiobook.SegmentAudio)
	}

	// Per-comic metadata translation (requires admin)
	tagTranslate := NewTagTranslateHandler()
	comicByIDWrite.POST("/translate-metadata", tagTranslate.TranslateMetadata)
}
