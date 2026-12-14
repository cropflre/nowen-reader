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

// ComicFileRefreshResult summarizes an in-place re-parse of an existing book's
// disk content (for example when a serialized TXT novel appends new chapters).
type ComicFileRefreshResult struct {
	ComicID       string `json:"comicId"`
	PageCount     int    `json:"pageCount"`
	PrevPageCount int    `json:"prevPageCount"`
	FileSize      int64  `json:"fileSize"`
	PrevFileSize  int64  `json:"prevFileSize"`
	Changed       bool   `json:"changed"`
}

// ResolveAuthoritativePageCount calculates the real chapter/page count of a
// content file while respecting per-book TXT chapter rules and comic-mode
// ebook overrides.
func ResolveAuthoritativePageCount(comicID, fp, comicType string) (int, error) {
	archiveType := archive.DetectType(fp)
	if archiveType == archive.TypeTxt && strings.TrimSpace(comicID) != "" {
		pages, configured, err := GetConfiguredTxtPages(comicID)
		if err != nil {
			return 0, err
		}
		if configured {
			return len(pages.Entries), nil
		}
	}
	if archive.IsEbookType(archiveType) && comicType == "comic" {
		return GetArchivePageCount(fp, true)
	}
	return GetArchivePageCount(fp)
}

func currentContentDiskSize(fp string) (int64, bool, error) {
	info, err := os.Stat(fp)
	if err != nil {
		return 0, false, err
	}
	if info.IsDir() {
		return calcDirSize(fp), true, nil
	}
	return info.Size(), false, nil
}

// RefreshComicFileContent clears per-book caches, re-parses the disk file in
// place, and updates fileSize/pageCount on the existing Comic row without
// touching its ID, reading progress, bookmarks, tags, groups, or cover.
func RefreshComicFileContent(comicID string) (*ComicFileRefreshResult, error) {
	comic, err := store.GetComicByID(comicID)
	if err != nil || comic == nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("comic not found")
	}

	resolved, err := GlobalFileResolver.ResolveContentPath(comicID)
	if err != nil {
		return nil, err
	}
	fp := resolved.AbsolutePath

	newFileSize, _, err := currentContentDiskSize(fp)
	if err != nil {
		return nil, err
	}

	// Evict stale archive readers, page list cache, TXT chapter-rule cache, and
	// chapter-indexed AI summaries before recalculating.
	InvalidateContentFileCaches(comicID, fp)
	InvalidateConfiguredTxtCache(comicID)

	var newPageCount int
	var kind string
	if archive.IsEbookType(archive.DetectType(fp)) && resolved.LibraryType != "" {
		kind, newPageCount, err = inspectEbook(fp, resolved.LibraryType, config.GetSiteConfig().ScannerConfig.EbookAutoDetectMode())
	} else {
		newPageCount, err = ResolveAuthoritativePageCount(comicID, fp, comic.ComicType)
	}
	if err != nil {
		return nil, err
	}
	if newPageCount <= 0 {
		return nil, fmt.Errorf("failed to resolve valid chapter/page count for %s", comic.Filename)
	}

	sizeChanged := newFileSize > 0 && newFileSize != comic.FileSize
	countChanged := newPageCount != comic.PageCount
	changed := sizeChanged || countChanged || (kind != "" && kind != comic.ComicType)
	if changed {
		if err := store.UpdateComicFileStats(comicID, newFileSize, newPageCount, sizeChanged, kind); err != nil {
			return nil, err
		}
	}

	return &ComicFileRefreshResult{
		ComicID:       comicID,
		PageCount:     newPageCount,
		PrevPageCount: comic.PageCount,
		FileSize:      newFileSize,
		PrevFileSize:  comic.FileSize,
		Changed:       changed,
	}, nil
}

// SyncComicFileStatsAfterParse persists a newly resolved chapter/page count
// (and disk file size when changed) after GET /pages reads the live file.
// This ensures opening an updated TXT/EPUB/CBZ immediately syncs the cover
// badge without waiting for a library rescan.
func SyncComicFileStatsAfterParse(comicID string, currentPageCount int, currentFileSize int64, totalPages int) {
	if comicID == "" || totalPages <= 0 {
		return
	}

	var diskSize int64
	if fp, _, err := FindComicFilePath(comicID); err == nil {
		if info, statErr := os.Stat(fp); statErr == nil {
			if info.IsDir() {
				// Only walk image folder size when pageCount actually changed to keep
				// normal page-list loads O(1).
				if currentPageCount != totalPages {
					diskSize = calcDirSize(fp)
				}
			} else {
				diskSize = info.Size()
			}
		}
	}

	sizeChanged := diskSize > 0 && diskSize != currentFileSize
	countChanged := currentPageCount != totalPages
	if !sizeChanged && !countChanged {
		return
	}
	if err := store.UpdateComicFileStats(comicID, diskSize, totalPages, sizeChanged, ""); err != nil {
		log.Printf("[pages] Failed to sync updated stats for %s: %v", comicID, err)
	}
}

// refreshModifiedComics refreshes a list of existing comics whose disk file
// changed in place, using a bounded worker pool.
func refreshModifiedComics(ids []string) int {
	if len(ids) == 0 {
		return 0
	}

	seen := make(map[string]struct{}, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return 0
	}

	const maxWorkers = 4
	workers := maxWorkers
	if len(unique) < workers {
		workers = len(unique)
	}

	jobs := make(chan string, len(unique))
	var wg sync.WaitGroup
	var updated int
	var mu sync.Mutex

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				res, err := RefreshComicFileContent(id)
				if err != nil {
					log.Printf("[refresh-modified] Failed to refresh %s: %v", id, err)
					continue
				}
				if res.Changed {
					mu.Lock()
					updated++
					mu.Unlock()
					log.Printf("[refresh-modified] Updated %s: pageCount %d -> %d, fileSize %d -> %d",
						id, res.PrevPageCount, res.PageCount, res.PrevFileSize, res.FileSize)
				}
			}
		}()
	}

	for _, id := range unique {
		jobs <- id
	}
	close(jobs)
	wg.Wait()
	return updated
}

// RefreshComicByAbsolutePath resolves an absolute disk path to its owning
// library and existing Comic row, then refreshes its file stats in place.
func RefreshComicByAbsolutePath(absPath string) (*ComicFileRefreshResult, bool, error) {
	absPath = strings.TrimSpace(absPath)
	if absPath == "" {
		return nil, false, nil
	}
	ownership, err := LoadLibraryOwnership()
	if err != nil {
		return nil, false, err
	}
	owner, ok := ownership.OwnerForPath(absPath)
	if !ok {
		return nil, false, nil
	}

	relPath, err := filepath.Rel(owner.RootPath, absPath)
	if err != nil || strings.HasPrefix(relPath, "..") {
		if resolvedAbs, evalErr := filepath.EvalSymlinks(absPath); evalErr == nil && owner.Canonical != "" {
			if rel2, relErr := filepath.Rel(owner.Canonical, resolvedAbs); relErr == nil && !strings.HasPrefix(rel2, "..") {
				relPath = rel2
				err = nil
			}
		}
	}
	if err != nil || relPath == "." || strings.HasPrefix(relPath, "..") {
		return nil, false, nil
	}

	comicID, err := store.FindComicIDByLibraryPath(owner.LibraryID, filepath.ToSlash(relPath))
	if err != nil || comicID == "" {
		return nil, false, err
	}
	res, err := RefreshComicFileContent(comicID)
	return res, true, err
}

var (
	modifiedFileDebounceMu     sync.Mutex
	modifiedFileDebounceTimers = make(map[string]*time.Timer)
	modifiedFileDebounceDelay  = 2 * time.Second
)

// scheduleModifiedFileRefresh debounces fsnotify.Write events per file path so
// multi-chunk copies or in-place chapter appends finish writing before parsing.
func scheduleModifiedFileRefresh(absPath string) {
	cleanPath := filepath.Clean(absPath)
	if cleanPath == "" || cleanPath == "." {
		return
	}

	modifiedFileDebounceMu.Lock()
	defer modifiedFileDebounceMu.Unlock()

	if prev, ok := modifiedFileDebounceTimers[cleanPath]; ok {
		prev.Stop()
	}
	delay := modifiedFileDebounceDelay
	if delay <= 0 {
		delay = 2 * time.Second
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		modifiedFileDebounceMu.Lock()
		if current, ok := modifiedFileDebounceTimers[cleanPath]; ok && current == timer {
			delete(modifiedFileDebounceTimers, cleanPath)
		}
		modifiedFileDebounceMu.Unlock()

		res, found, err := RefreshComicByAbsolutePath(cleanPath)
		if err != nil {
			log.Printf("[fsnotify] Failed to refresh modified file %s: %v", cleanPath, err)
			return
		}
		if found && res != nil && res.Changed {
			log.Printf("[fsnotify] Refreshed modified file %s: pageCount %d -> %d (size %d -> %d)",
				cleanPath, res.PrevPageCount, res.PageCount, res.PrevFileSize, res.FileSize)
		}
	})
	modifiedFileDebounceTimers[cleanPath] = timer
}
