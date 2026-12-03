package service

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

// ============================================================
// Reader cache pool (LRU, prevents re-opening same archive)
// ============================================================

type cachedReader struct {
	reader    archive.Reader
	lastUsed  time.Time
	signature string
	refs      int
	evicted   bool
	closed    bool
}

var (
	readerPool              = make(map[string]*cachedReader)
	readerPoolMu            sync.Mutex
	readerPoolTTL           = 5 * time.Minute // Increased from 60s: TXT/EPUB readers are expensive to create
	readerPoolMax           = 8               // Increased from 5: allow more concurrent readers
	openPooledArchiveReader = archive.NewReader
)

func init() {
	// Periodic cleanup of expired readers
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			cleanExpiredReaders()
		}
	}()
}

// retireCachedReaderLocked marks a pooled reader as evicted and returns the
// underlying archive.Reader to close immediately if no callers hold a reference.
// Caller MUST hold readerPoolMu and call Close() on any returned reader after unlocking.
func retireCachedReaderLocked(cached *cachedReader) archive.Reader {
	if cached == nil {
		return nil
	}
	cached.evicted = true
	if cached.refs == 0 && !cached.closed {
		cached.closed = true
		return cached.reader
	}
	return nil
}

func makeReaderRelease(cached *cachedReader) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			var toClose archive.Reader
			readerPoolMu.Lock()
			if cached.refs > 0 {
				cached.refs--
			}
			if cached.evicted && cached.refs == 0 && !cached.closed {
				cached.closed = true
				toClose = cached.reader
			}
			readerPoolMu.Unlock()
			if toClose != nil {
				toClose.Close()
			}
		})
	}
}

func cleanExpiredReaders() {
	var toClose []archive.Reader

	readerPoolMu.Lock()
	now := time.Now()
	for fp, cached := range readerPool {
		if cached.refs == 0 && now.Sub(cached.lastUsed) > readerPoolTTL {
			if r := retireCachedReaderLocked(cached); r != nil {
				toClose = append(toClose, r)
			}
			delete(readerPool, fp)
		}
	}
	readerPoolMu.Unlock()

	for _, r := range toClose {
		r.Close()
	}
}

// acquirePooledReader returns a cached or new archive reader along with an
// idempotent release callback. Callers MUST invoke release() (typically via
// defer release()) and must NOT call Close() directly on the returned reader.
func acquirePooledReader(fp string) (archive.Reader, func(), error) {
	info, err := os.Stat(fp)
	if err != nil {
		return nil, nil, err
	}
	signature := fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())

	// Fast path: check if reader is already cached
	var staleToClose archive.Reader
	readerPoolMu.Lock()
	if cached, ok := readerPool[fp]; ok && cached.signature == signature {
		cached.lastUsed = time.Now()
		cached.refs++
		readerPoolMu.Unlock()
		return cached.reader, makeReaderRelease(cached), nil
	}
	if stale := readerPool[fp]; stale != nil {
		staleToClose = retireCachedReaderLocked(stale)
		delete(readerPool, fp)
	}
	readerPoolMu.Unlock()
	if staleToClose != nil {
		staleToClose.Close()
	}

	// Slow path: create reader WITHOUT holding the lock
	// (archive.NewReader can be very slow for large TXT/EPUB files)
	reader, err := openPooledArchiveReader(fp)
	if err != nil {
		return nil, nil, err
	}

	// Re-acquire lock to store in pool
	var toClose []archive.Reader
	readerPoolMu.Lock()

	// Double-check: another goroutine may have created the same reader
	if cached, ok := readerPool[fp]; ok && cached.signature == signature {
		cached.lastUsed = time.Now()
		cached.refs++
		readerPoolMu.Unlock()
		// Someone else created it; close ours and use theirs
		reader.Close()
		return cached.reader, makeReaderRelease(cached), nil
	}

	// Retire any entry replaced for the same fp while we were opening
	if existing, ok := readerPool[fp]; ok {
		if r := retireCachedReaderLocked(existing); r != nil {
			toClose = append(toClose, r)
		}
		delete(readerPool, fp)
	}

	// Evict LRU if pool is full
	for readerPoolMax > 0 && len(readerPool) >= readerPoolMax {
		var oldestKey string
		var oldestTime time.Time
		for k, v := range readerPool {
			if oldestKey == "" || v.lastUsed.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.lastUsed
			}
		}
		if oldestKey == "" {
			break
		}
		if r := retireCachedReaderLocked(readerPool[oldestKey]); r != nil {
			toClose = append(toClose, r)
		}
		delete(readerPool, oldestKey)
	}

	entry := &cachedReader{
		reader:    reader,
		lastUsed:  time.Now(),
		signature: signature,
		refs:      1,
	}
	readerPool[fp] = entry
	readerPoolMu.Unlock()

	for _, r := range toClose {
		r.Close()
	}

	return reader, makeReaderRelease(entry), nil
}

// InvalidateReaderPool marks all cached readers evicted and closes those not in use.
// Readers still referenced by active callers are closed when their last release() runs.
func InvalidateReaderPool() {
	var toClose []archive.Reader

	readerPoolMu.Lock()
	for _, cached := range readerPool {
		if r := retireCachedReaderLocked(cached); r != nil {
			toClose = append(toClose, r)
		}
	}
	readerPool = make(map[string]*cachedReader)
	readerPoolMu.Unlock()

	for _, r := range toClose {
		r.Close()
	}
}

// ============================================================
// Page list cache
// ============================================================

type pageListCacheEntry struct {
	entries       []string
	chapterTitles []string
	chapterInfos  []ChapterInfo
	isPdf         bool
	isNovel       bool
	fileSize      int64
	modTimeNano   int64
	ts            time.Time
}

var (
	pageListCache    = make(map[string]*pageListCacheEntry)
	pageListCacheMu  sync.RWMutex
	pageListCacheTTL = 5 * time.Minute
	pageListCacheMax = 512
)

func invalidatePageListCache() {
	pageListCacheMu.Lock()
	defer pageListCacheMu.Unlock()
	pageListCache = make(map[string]*pageListCacheEntry)
}

// InvalidateAllCaches clears all in-memory caches.
func InvalidateAllCaches() {
	invalidatePageIndexes()
	InvalidateReaderPool()
	invalidatePageListCache()
}

// ============================================================
// Find comic file on disk
// ============================================================

// FindComicFilePath finds the file path for a comic by looking up its filename in DB,
// then searching directories. 优先使用 comic.LibraryID 对应书库的 rootPaths 查找，
// 防止跨书库读取文件。
func FindComicFilePath(comicID string) (string, string, error) {
	resolved, err := GlobalFileResolver.ResolveContentPath(comicID)
	if err != nil {
		return "", "", err
	}
	return resolved.AbsolutePath, resolved.RelativePath, nil
}

// ============================================================
// Get comic pages (list of page entry names)
// ============================================================

// ChapterInfo carries optional hierarchy metadata for a flattened novel TOC.
type ChapterInfo struct {
	Title       string
	Level       int
	ParentIndex int
	HasChildren bool
}

// PagesResult holds page list data with optional chapter info for novels.
type PagesResult struct {
	Entries       []string
	ChapterTitles []string // non-nil only for novel formats
	ChapterInfos  []ChapterInfo
	IsNovel       bool
	IsPdf         bool
}

// GetComicPagesEx returns pages with extended info (chapter titles for novels).
func GetComicPagesEx(comicID string) (*PagesResult, error) {
	fp, _, err := FindComicFilePath(comicID)
	if err != nil {
		return nil, err
	}

	archiveType := archive.DetectType(fp)

	// 一次性获取 comic 信息，避免重复查询
	comic, dbErr := store.GetComicByID(comicID)

	// 优先使用数据库中的 type 字段判断是否为小说
	// 这样可以正确处理被标记为漫画的 epub 文件（图片为主的 epub）
	isNovel := archive.IsNovelType(archiveType)
	if archive.IsEbookType(archiveType) && dbErr == nil && comic != nil {
		if comic.ComicType == "comic" {
			isNovel = false // 数据库中标记为漫画，覆盖默认的小说判断
		} else if comic.ComicType == "novel" && (archiveType == archive.TypeMobi || archiveType == archive.TypeAzw3) {
			// MOBI/AZW3 文件默认被标记为 novel，但可能实际是图片为主的漫画
			// 在首次打开时进行实时检测，如果是图片为主则自动修正类型（纯 Go，无需 Calibre）
			if archive.IsMobiImageHeavy(fp) {
				log.Printf("[pages] Auto-detected image-heavy %s, reclassifying as comic: %s", archiveType, comic.Filename)
				_ = store.UpdateComicType(comicID, "comic")
				// Recalculate page count: novel mode counts chapters,
				// comic mode needs image count
				if imgCount, err := GetArchivePageCount(fp, true); err == nil && imgCount > 0 {
					_ = store.UpdateComicPageCount(comicID, imgCount)
				}
				isNovel = false
			}
		}
	}

	// Check cache for entries — key by comicID and validate against file size + modTime
	var fileSize, modTimeNano int64
	stat, statErr := os.Stat(fp)
	if statErr == nil {
		fileSize = stat.Size()
		modTimeNano = stat.ModTime().UnixNano()
	}
	pageListCacheMu.RLock()
	if cached, ok := pageListCache[comicID]; ok &&
		time.Since(cached.ts) < pageListCacheTTL &&
		cached.isNovel == isNovel &&
		statErr == nil && cached.fileSize == fileSize && cached.modTimeNano == modTimeNano {
		pageListCacheMu.RUnlock()
		result := &PagesResult{Entries: cached.entries, IsNovel: isNovel, IsPdf: cached.isPdf}
		if isNovel {
			result.ChapterTitles = cached.chapterTitles
			result.ChapterInfos = cached.chapterInfos
		}
		return result, nil
	}
	pageListCacheMu.RUnlock()

	var entries []string
	var chapterTitles []string
	var chapterInfos []ChapterInfo
	var isPdf bool

	switch {
	case archiveType == archive.TypePdf:
		count, err := archive.GetPdfPageCount(fp)
		if err != nil {
			return nil, err
		}
		entries = make([]string, count)
		for i := 0; i < count; i++ {
			entries[i] = fmt.Sprintf("page-%04d.png", i+1)
		}
		isPdf = true

	case isNovel:
		reader, release, err := acquirePooledReader(fp)
		if err != nil {
			return nil, err
		}
		defer release()
		// Set comic ID for EPUB image URL rewriting
		if archiveType == archive.TypeEpub || archiveType == archive.TypeMobi || archiveType == archive.TypeAzw3 {
			archive.SetEpubComicID(reader, comicID)
		}
		// For novels, list entries directly (they are virtual chapter files)
		for _, e := range reader.ListEntries() {
			if !e.IsDirectory {
				entries = append(entries, e.Name)
			}
		}
		chapterTitles = getChapterTitles(reader, archiveType)
		chapterInfos = getChapterInfos(reader, archiveType, chapterTitles)

	default:
		reader, release, err := acquirePooledReader(fp)
		if err != nil {
			return nil, err
		}
		defer release()
		// E-book archives in comic mode: treat embedded images as pages
		// (epub/mobi/azw3 readers return chapter entries, not image files)
		if archive.IsEbookType(archiveType) && !isNovel {
			switch archiveType {
			case archive.TypeMobi, archive.TypeAzw3:
				entries = archive.ListMobiEmbeddedImages(reader)
			default:
				entries = archive.ListEpubEmbeddedImages(reader)
			}
		} else {
			entries = archive.GetImageEntries(reader)
		}
	}

	// Update bounded cache keyed by comicID (evict oldest ts on overflow)
	if statErr == nil {
		now := time.Now()
		pageListCacheMu.Lock()
		if _, exists := pageListCache[comicID]; !exists && pageListCacheMax > 0 {
			for len(pageListCache) >= pageListCacheMax {
				var oldestKey string
				var oldestTS time.Time
				for k, v := range pageListCache {
					if oldestKey == "" || v.ts.Before(oldestTS) {
						oldestKey = k
						oldestTS = v.ts
					}
				}
				if oldestKey == "" {
					break
				}
				delete(pageListCache, oldestKey)
			}
		}
		pageListCache[comicID] = &pageListCacheEntry{
			entries:       entries,
			chapterTitles: chapterTitles,
			chapterInfos:  chapterInfos,
			isPdf:         isPdf,
			isNovel:       isNovel,
			fileSize:      fileSize,
			modTimeNano:   modTimeNano,
			ts:            now,
		}
		pageListCacheMu.Unlock()
	}

	// Invalidate disk cache if page order changed (e.g. zip→spine order fix)
	invalidatePageImageCacheIfNeeded(comicID, entries)

	return &PagesResult{
		Entries:       entries,
		ChapterTitles: chapterTitles,
		ChapterInfos:  chapterInfos,
		IsNovel:       isNovel,
		IsPdf:         isPdf,
	}, nil
}

// GetComicPages returns the sorted list of page entry names (backward compatible).
func GetComicPages(comicID string) ([]string, error) {
	result, err := GetComicPagesEx(comicID)
	if err != nil {
		return nil, err
	}
	return result.Entries, nil
}

// getChapterTitles extracts chapter titles from a novel reader.
func getChapterTitles(r archive.Reader, archiveType archive.ArchiveType) []string {
	switch archiveType {
	case archive.TypeTxt:
		return archive.GetTxtChapterTitles(r)
	case archive.TypeEpub:
		return archive.GetEpubChapterTitles(r)
	case archive.TypeMobi, archive.TypeAzw3:
		// 优先尝试 MOBI 原生解析器的章节标题
		if titles := archive.GetMobiChapterTitles(r); titles != nil {
			return titles
		}
		// 回退到 EPUB 解析器（Calibre 转换后的情况）
		return archive.GetEpubChapterTitles(r)
	case archive.TypeHtml:
		return archive.GetHtmlChapterTitles(r)
	}
	return nil
}

func getChapterInfos(r archive.Reader, archiveType archive.ArchiveType, titles []string) []ChapterInfo {
	if archiveType == archive.TypeEpub {
		epubInfos := archive.GetEpubChapterInfos(r)
		infos := make([]ChapterInfo, len(epubInfos))
		for i, info := range epubInfos {
			infos[i] = ChapterInfo{
				Title:       info.Title,
				Level:       info.Level,
				ParentIndex: info.ParentIndex,
				HasChildren: info.HasChildren,
			}
		}
		return infos
	}

	infos := make([]ChapterInfo, len(titles))
	for i, title := range titles {
		infos[i] = ChapterInfo{Title: title, ParentIndex: -1}
	}
	return infos
}

// ============================================================
// Get chapter content (text for novel formats)
// ============================================================

// ChapterContent holds the extracted chapter text.
type ChapterContent struct {
	Content  string `json:"content"`
	Title    string `json:"title"`
	MimeType string `json:"mimeType"`
}

// GetChapterContent extracts a single chapter's text content.
func GetChapterContent(comicID string, chapterIndex int) (*ChapterContent, error) {
	fp, _, err := FindComicFilePath(comicID)
	if err != nil {
		return nil, err
	}

	archiveType := archive.DetectType(fp)
	if !archive.IsNovelType(archiveType) {
		return nil, fmt.Errorf("not a novel format: %s", fp)
	}

	reader, release, err := acquirePooledReader(fp)
	if err != nil {
		return nil, err
	}
	defer release()

	// Set comic ID on EPUB reader for image URL rewriting
	if archiveType == archive.TypeEpub || archiveType == archive.TypeMobi || archiveType == archive.TypeAzw3 {
		archive.SetEpubComicID(reader, comicID)
	}

	allEntries := reader.ListEntries()
	var chapters []string
	for _, e := range allEntries {
		if !e.IsDirectory {
			chapters = append(chapters, e.Name)
		}
	}

	if chapterIndex < 0 || chapterIndex >= len(chapters) {
		return nil, fmt.Errorf("chapter index %d out of range (0-%d)", chapterIndex, len(chapters)-1)
	}

	entryName := chapters[chapterIndex]
	data, err := reader.ExtractEntry(entryName)
	if err != nil {
		return nil, fmt.Errorf("extract chapter %d: %w", chapterIndex, err)
	}

	// Get chapter title — prefer cache to avoid re-computing
	stat, statErr := os.Stat(fp)
	title := ""
	pageListCacheMu.RLock()
	if cached, ok := pageListCache[comicID]; ok &&
		time.Since(cached.ts) < pageListCacheTTL &&
		cached.chapterTitles != nil &&
		chapterIndex < len(cached.chapterTitles) &&
		statErr == nil && cached.fileSize == stat.Size() && cached.modTimeNano == stat.ModTime().UnixNano() {
		title = cached.chapterTitles[chapterIndex]
	}
	pageListCacheMu.RUnlock()
	if title == "" {
		titles := getChapterTitles(reader, archiveType)
		if titles != nil && chapterIndex < len(titles) {
			title = titles[chapterIndex]
		}
	}

	mimeType := "text/plain; charset=utf-8"
	if archiveType == archive.TypeEpub || archiveType == archive.TypeMobi || archiveType == archive.TypeAzw3 || archiveType == archive.TypeHtml {
		mimeType = "text/html; charset=utf-8" // EPUB/HTML returns sanitized HTML for rich rendering
	}

	return &ChapterContent{
		Content:  string(data),
		Title:    title,
		MimeType: mimeType,
	}, nil
}

// ============================================================
// Get EPUB resource (images, etc.)
// ============================================================

// EpubResource holds the extracted resource data from an EPUB.
type EpubResource struct {
	Data     []byte
	MimeType string
}

// GetEpubResource extracts a resource (image, etc.) from an EPUB file.
func GetEpubResource(comicID string, resourcePath string) (*EpubResource, error) {
	fp, _, err := FindComicFilePath(comicID)
	if err != nil {
		return nil, err
	}

	archiveType := archive.DetectType(fp)
	if archiveType != archive.TypeEpub && archiveType != archive.TypeMobi && archiveType != archive.TypeAzw3 {
		return nil, fmt.Errorf("not an EPUB file: %s", fp)
	}

	reader, release, err := acquirePooledReader(fp)
	if err != nil {
		return nil, err
	}
	defer release()

	data, mimeType, err := archive.GetEpubResourceData(reader, resourcePath)
	if err != nil {
		return nil, err
	}

	return &EpubResource{Data: data, MimeType: mimeType}, nil
}

// ============================================================
// Get page image (with disk cache)
// ============================================================

// PageImage holds the extracted page data.
type PageImage struct {
	Data     []byte
	MimeType string
}

// GetPageImage extracts a single page from the archive.
// Uses disk cache to avoid re-extracting.
func GetPageImage(comicID string, pageIndex int) (*PageImage, error) {
	file, err := GetPageFile(comicID, pageIndex)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file.Path)
	if err != nil {
		return nil, err
	}
	return &PageImage{Data: data, MimeType: file.MimeType}, nil
}

// GetPageImageData extracts raw image bytes for cover selection and converters.
func GetPageImageData(comicID string, pageIndex int) ([]byte, error) {
	img, err := GetPageImage(comicID, pageIndex)
	if err != nil {
		return nil, err
	}
	return img.Data, nil
}

// ============================================================
// Get comic thumbnail
// ============================================================

// GetComicThumbnail returns the thumbnail and cover aspect ratio for a comic.
func GetComicThumbnail(comicID string) ([]byte, string, float64, error) {
	comic, dbErr := store.GetComicByID(comicID)
	if dbErr == nil && comic != nil && strings.TrimSpace(comic.CoverImageURL) != "" {
		if resolvedPath, _, ok := archive.ResolveThumbnailCachePath(comicID); ok {
			if data, err := os.ReadFile(resolvedPath); err == nil && len(data) > 0 {
				return data, archive.ThumbnailMimeType(data), 0, nil
			}
		}
		if err := cacheCoverAsThumbnail(comicID, comic.CoverImageURL); err == nil {
			cachePath := archive.ThumbnailCachePath(comicID)
			if data, readErr := os.ReadFile(cachePath); readErr == nil && len(data) > 0 {
				return data, archive.ThumbnailMimeType(data), 0, nil
			}
		} else {
			log.Printf("[thumbnail] external cover failed for %s, falling back to archive cover: %v", comicID, err)
		}
	}

	fp, _, err := FindComicFilePath(comicID)
	if err != nil {
		return nil, "", 0, err
	}
	return archive.GenerateThumbnail(fp, comicID)
}

// ============================================================
// Get page count from archive (used by fullSync)
// ============================================================

// GetArchivePageCount opens an archive and counts image entries (or chapters for novels).
// When isComic is true for ebook formats, it counts embedded images instead of chapters.
func GetArchivePageCount(fp string, isComic ...bool) (int, error) {
	archiveType := archive.DetectType(fp)
	forceComic := len(isComic) > 0 && isComic[0]

	if archiveType == archive.TypePdf {
		return archive.GetPdfPageCount(fp)
	}

	// 图片文件夹漫画：直接使用 Reader 计算图片数量
	if archiveType == archive.TypeImageFolder {
		reader, err := archive.NewReader(fp)
		if err != nil {
			return 0, err
		}
		defer reader.Close()
		images := archive.GetImageEntries(reader)
		return len(images), nil
	}

	reader, err := archive.NewReader(fp)
	if err != nil {
		return 0, err
	}
	defer reader.Close()

	// For ebook archives marked as comic, count embedded images
	if archive.IsEbookType(archiveType) && forceComic {
		switch archiveType {
		case archive.TypeMobi, archive.TypeAzw3:
			return archive.CountMobiEmbeddedImages(reader), nil
		default:
			images := archive.ListEpubEmbeddedImages(reader)
			return len(images), nil
		}
	}

	// For novel formats, count chapters (non-directory entries)
	if archive.IsNovelType(archiveType) {
		count := 0
		for _, e := range reader.ListEntries() {
			if !e.IsDirectory {
				count++
			}
		}
		return count, nil
	}

	images := archive.GetImageEntries(reader)
	return len(images), nil
}

// invalidatePageImageCacheIfNeeded clears the disk-based page image cache
// for a comic when the page list order has changed (e.g., switching from
// zip-ordered to spine-ordered for manga EPUBs).
func invalidatePageImageCacheIfNeeded(comicID string, entries []string) {
	if len(entries) == 0 {
		return
	}

	cacheDir := filepath.Join(config.GetPagesCacheDir(), comicID)

	// Include both page order and source file identity so replacing a file at
	// the same path cannot leave stale extracted or OPDS-PSE pages behind.
	sourceFingerprint := ""
	currentReaderDir := ""
	if sourcePath, _, err := FindComicFilePath(comicID); err == nil {
		if info, statErr := os.Stat(sourcePath); statErr == nil {
			sourceFingerprint = fmt.Sprintf("%d|%d", info.Size(), info.ModTime().UnixNano())
			currentReaderDir = readerCacheDir(comicID, sourcePath, info)
		}
	}
	fingerprint := fmt.Sprintf("%s|%s|%s|%d|%s",
		entries[0],
		entries[len(entries)/2],
		entries[len(entries)-1],
		len(entries),
		sourceFingerprint)

	fpPath := filepath.Join(cacheDir, ".order-fp")
	existing, err := os.ReadFile(fpPath)
	if err == nil && string(existing) == fingerprint {
		return
	}

	entriesOnDisk, err := os.ReadDir(cacheDir)
	if err != nil {
		_ = os.MkdirAll(cacheDir, 0755)
		_ = os.WriteFile(fpPath, []byte(fingerprint), 0644)
		return
	}

	for _, e := range entriesOnDisk {
		if e.Name() == "reader" {
			// Retire older source versions without removing the current version,
			// which another request may already be publishing or serving.
			if currentReaderDir != "" {
				versions, _ := os.ReadDir(filepath.Join(cacheDir, "reader"))
				for _, version := range versions {
					oldDir := filepath.Join(cacheDir, "reader", version.Name())
					if oldDir != currentReaderDir {
						_ = os.RemoveAll(oldDir)
					}
				}
			}
			continue
		}
		if e.Name() == ".order-fp" {
			continue
		}
		_ = os.RemoveAll(filepath.Join(cacheDir, e.Name()))
	}

	_ = os.MkdirAll(cacheDir, 0755)
	_ = os.WriteFile(fpPath, []byte(fingerprint), 0644)

	log.Printf("[cache] Invalidated page image cache for %s (order changed)", comicID)
}
