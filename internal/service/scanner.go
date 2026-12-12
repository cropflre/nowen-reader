package service

import (
	"crypto/md5"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

// GetArchivePageCount is imported from comic_parser.go in the same package.

// ============================================================
// Scanner state
// ============================================================

var (
	syncInProgress  bool
	initialSyncDone bool
	syncMu          sync.Mutex
	lastSyncTime    time.Time

	lastDirMtimes   = make(map[string]time.Time)
	lastDirMtimesMu sync.RWMutex

	bgSyncStarted bool
	bgSyncMu      sync.Mutex

	// Configurable batch sizes
	statBatchSize = 100
	dbBatchSize   = 500

	// fsnotify watcher
	fsWatcher   *fsnotify.Watcher
	fsWatcherMu sync.Mutex

	// 防抖：文件变更后延迟触发同步
	fsDebounceTicker *time.Timer
	fsDebounceMu     sync.Mutex
)

// 从配置文件读取可配置参数
func getScannerCooldown() time.Duration {
	cfg := config.GetSiteConfig()
	if cfg.ScannerConfig != nil && cfg.ScannerConfig.SyncCooldownSec > 0 {
		return time.Duration(cfg.ScannerConfig.SyncCooldownSec) * time.Second
	}
	return 30 * time.Second
}

func getFSDebounceDelay() time.Duration {
	cfg := config.GetSiteConfig()
	if cfg.ScannerConfig != nil && cfg.ScannerConfig.FSDebounceMs > 0 {
		return time.Duration(cfg.ScannerConfig.FSDebounceMs) * time.Millisecond
	}
	return 2 * time.Second
}

func getFullSyncBatchSize() int {
	cfg := config.GetSiteConfig()
	if cfg.ScannerConfig != nil && cfg.ScannerConfig.FullSyncBatchSize > 0 {
		return cfg.ScannerConfig.FullSyncBatchSize
	}
	return 50
}

func getQuickSyncInterval() time.Duration {
	cfg := config.GetSiteConfig()
	if cfg.ScannerConfig != nil && cfg.ScannerConfig.QuickSyncIntervalSec > 0 {
		return time.Duration(cfg.ScannerConfig.QuickSyncIntervalSec) * time.Second
	}
	return 60 * time.Second
}

func getFullSyncInterval() time.Duration {
	cfg := config.GetSiteConfig()
	if cfg.ScannerConfig != nil && cfg.ScannerConfig.FullSyncIntervalSec > 0 {
		return time.Duration(cfg.ScannerConfig.FullSyncIntervalSec) * time.Second
	}
	return 120 * time.Second
}

func getAllLibraryRootPaths() []string {
	libs, err := store.GetScannableLibraries()
	if err != nil {
		return nil
	}
	var dirs []string
	for _, lib := range libs {
		dirs = append(dirs, lib.RootPaths...)
	}
	return dirs
}

// ============================================================
// Directory change detection
// ============================================================

// directoriesChanged 递归检查所有扫描目录及其子目录的 mtime 变更。
// 这解决了在子目录中添加文件时，父目录 mtime 不变导致无法检测到变更的问题。
// 特别适用于 NAS/NFS/CIFS 等文件系统，这些系统上 fsnotify 可能不工作。
func directoriesChanged() bool {
	matcher, err := currentScanExclusion()
	if err != nil {
		log.Printf("[scan] Invalid exclusion rule: %v", err)
		return true
	}
	lastDirMtimesMu.RLock()
	defer lastDirMtimesMu.RUnlock()

	for _, dir := range getAllLibraryRootPaths() {
		changed := false
		filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // 跳过不可访问的目录
			}
			if !d.IsDir() {
				return nil // 只检查目录
			}
			if matcher.matchesAbsolute(dir, path) {
				return filepath.SkipDir
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			mtime := info.ModTime()
			lastMtime, ok := lastDirMtimes[path]
			if !ok || !lastMtime.Equal(mtime) {
				changed = true
				return filepath.SkipAll // 发现变更，立即停止遍历
			}
			return nil
		})
		if changed {
			return true
		}
	}
	return false
}

// updateDirMtimes 递归记录所有扫描目录及其子目录的 mtime。
func updateDirMtimes() {
	matcher, err := currentScanExclusion()
	if err != nil {
		log.Printf("[scan] Invalid exclusion rule: %v", err)
		return
	}
	lastDirMtimesMu.Lock()
	defer lastDirMtimesMu.Unlock()

	newMap := make(map[string]time.Time)
	for _, dir := range getAllLibraryRootPaths() {
		filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			if matcher.matchesAbsolute(dir, path) {
				return filepath.SkipDir
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			newMap[path] = info.ModTime()
			return nil
		})
	}
	lastDirMtimes = newMap
}

// ResetScannerDirectorySnapshot makes the next periodic scan inspect the new
// exclusion configuration even when no directory modification time changed.
func ResetScannerDirectorySnapshot() {
	lastDirMtimesMu.Lock()
	lastDirMtimes = make(map[string]time.Time)
	lastDirMtimesMu.Unlock()
	syncMu.Lock()
	lastSyncTime = time.Time{}
	syncMu.Unlock()
	_ = store.ClearLibraryDirSnapshots("")
}

// ============================================================
// 递归扫描目录
// ============================================================

type diskFile struct {
	ID        string
	Filename  string
	Title     string
	FileSize  int64
	Source    string // "comics" or "novels" — 来源目录类型
	LibraryID string // 书库ID
}

// fileBelongsToRootPaths 检查文件是否物理存在于某个根目录下。
// 用于防止重叠目录导致文件在书库间反复迁移。
func fileBelongsToRootPaths(filename string, rootPaths []string, rootPathSet map[string]bool) bool {
	// filename 是相对于某个根目录的相对路径，无法直接判断属于哪个根目录
	// 这里用简单的前缀匹配：如果文件名以根目录的 basename 开头，认为可能属于
	// 更准确的做法是检查文件是否真的存在于某个根目录下
	for _, rp := range rootPaths {
		fullPath := filepath.Join(rp, filename)
		if _, err := os.Stat(fullPath); err == nil {
			return true
		}
	}
	return false
}

// walkDirRecursive 递归遍历目录中的所有支持文件。
// 当 enableImageFolder=true 时，会识别"图片文件夹漫画"：如果某个子目录直接包含
// 多张图片，则将整个目录作为一个漫画入库。novels 目录应当传入 false，避免把
// "全是 .txt 但混入封面图"的小说目录折叠成单条漫画。
//
// 采用单趟 os.ReadDir 递归遍历，避免每个子目录重复调用 os.ReadDir 做图片文件夹判定。
func walkDirRecursive(libraryID string, root string, enableImageFolder bool, ownership *LibraryOwnership, matcher *ScanExclusionMatcher) ([]diskFile, bool) {
	return walkDirRecursiveWithIndex(libraryID, root, enableImageFolder, ownership, matcher, nil, nil)
}

func walkDirRecursiveWithIndex(
	libraryID string,
	root string,
	enableImageFolder bool,
	ownership *LibraryOwnership,
	matcher *ScanExclusionMatcher,
	pathIdx *store.PathIDIndex,
	dirSnapshots map[string]store.DirSnapshot,
) ([]diskFile, bool) {
	files, ok, _ := walkDirIncremental(libraryID, root, enableImageFolder, ownership, matcher, pathIdx, nil, dirSnapshots)
	return files, ok
}

func walkDirIncremental(
	libraryID string,
	root string,
	enableImageFolder bool,
	ownership *LibraryOwnership,
	matcher *ScanExclusionMatcher,
	pathIdx *store.PathIDIndex,
	prevSnapshots map[string]store.DirSnapshot,
	dirSnapshots map[string]store.DirSnapshot,
) ([]diskFile, bool, map[string]struct{}) {
	var files []diskFile
	scanComplete := true
	var skippedDirs map[string]struct{}
	if len(prevSnapshots) > 0 {
		skippedDirs = make(map[string]struct{})
	}
	canonicalRoot := canonicalPath(root)
	resolveID := func(relPath string) string {
		if pathIdx != nil {
			return pathIdx.ResolvePathToID(libraryID, relPath)
		}
		return store.PathToID(libraryID, relPath)
	}
	isOwnedPath := func(path string, entry os.DirEntry) bool {
		if ownership == nil {
			return true
		}
		// Do not follow directory symlinks. Resolve an individual file symlink
		// explicitly; ordinary files use the already-resolved root.
		if entry != nil && entry.Type()&os.ModeSymlink != 0 {
			return ownership.IsOwnedBy(libraryID, path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return false
		}
		return ownership.isCanonicalPathOwnedBy(libraryID, filepath.Join(canonicalRoot, rel))
	}

	var walk func(dirPath string, dirEntry os.DirEntry)
	walk = func(dirPath string, dirEntry os.DirEntry) {
		relDir := "."
		if dirPath != root {
			if r, relErr := filepath.Rel(root, dirPath); relErr == nil {
				relDir = filepath.ToSlash(r)
			}
		}

		// Opt-in incremental scan: skip os.ReadDir for unchanged leaf directories.
		// Adding/removing files or creating a new subdir updates the leaf dir mtime on POSIX.
		if len(prevSnapshots) > 0 && dirPath != root && dirEntry != nil {
			if prev, ok := prevSnapshots[relDir]; ok && !prev.HasSubdirs {
				if info, infoErr := dirEntry.Info(); infoErr == nil && info.ModTime().UnixNano() == prev.MtimeNano {
					skippedDirs[relDir] = struct{}{}
					if dirSnapshots != nil {
						dirSnapshots[relDir] = prev
					}
					return
				}
			}
		}

		entries, err := os.ReadDir(dirPath)
		if err != nil {
			scanComplete = false
			log.Printf("[scan] Cannot access %s: %v", dirPath, err)
			return
		}

		// 单趟同时完成图片文件夹判定与条目分类（省去 isImageFolderDirect 的二次 ReadDir）
		hasArchive := false
		hasNovel := false
		imageCount := 0
		var subdirs []os.DirEntry
		var directFiles []os.DirEntry

		for _, entry := range entries {
			if entry.IsDir() {
				subdirs = append(subdirs, entry)
				continue
			}
			directFiles = append(directFiles, entry)
			if enableImageFolder && dirPath != root {
				name := entry.Name()
				if strings.HasPrefix(name, ".") {
					continue
				}
				if config.IsSupportedArchive(name) {
					hasArchive = true
				} else if config.IsNovelFile(name) {
					hasNovel = true
				} else if config.IsImageFile(name) {
					imageCount++
				}
			}
		}

		isImageFolder := enableImageFolder && dirPath != root && !hasArchive && !hasNovel && imageCount >= 2

		if dirSnapshots != nil {
			var info os.FileInfo
			var statErr error
			if dirEntry != nil {
				info, statErr = dirEntry.Info()
			} else {
				info, statErr = os.Stat(dirPath)
			}
			if statErr == nil {
				dirSnapshots[relDir] = store.DirSnapshot{
					MtimeNano:  info.ModTime().UnixNano(),
					EntryCount: len(entries),
					HasSubdirs: len(subdirs) > 0 && !isImageFolder,
				}
			}
		}

		// 子目录被识别为"图片文件夹漫画"：整体作为一条漫画入库并跳过子树递归
		if isImageFolder {
			relPath, relErr := filepath.Rel(root, dirPath)
			if relErr != nil {
				if dirEntry != nil {
					relPath = dirEntry.Name()
				} else {
					relPath = filepath.Base(dirPath)
				}
			}
			relPath = filepath.ToSlash(relPath)
			folderFilename := relPath + "/"

			var folderSize int64
			for _, f := range directFiles {
				if info, infoErr := f.Info(); infoErr == nil {
					folderSize += info.Size()
				}
			}
			for _, sd := range subdirs {
				folderSize += calcDirSize(filepath.Join(dirPath, sd.Name()))
			}

			title := filepath.Base(dirPath)
			if dirEntry != nil {
				title = dirEntry.Name()
			}
			files = append(files, diskFile{
				ID:       resolveID(folderFilename),
				Filename: folderFilename,
				Title:    title,
				FileSize: folderSize,
			})
			return
		}

		for _, f := range directFiles {
			name := f.Name()
			fullPath := filepath.Join(dirPath, name)
			if matcher.matchesAbsolute(root, fullPath) {
				continue
			}
			if !config.IsSupportedFile(name) {
				continue
			}
			if !isOwnedPath(fullPath, f) {
				continue
			}
			info, infoErr := f.Info()
			if infoErr != nil {
				continue
			}
			relPath, relErr := filepath.Rel(root, fullPath)
			if relErr != nil {
				relPath = name
			}
			relPath = filepath.ToSlash(relPath)

			files = append(files, diskFile{
				ID:       resolveID(relPath),
				Filename: relPath,
				Title:    store.FilenameToSmartTitle(relPath),
				FileSize: info.Size(),
			})
		}

		for _, sd := range subdirs {
			subPath := filepath.Join(dirPath, sd.Name())
			if matcher.matchesAbsolute(root, subPath) {
				continue
			}
			if !isOwnedPath(subPath, sd) {
				continue
			}
			walk(subPath, sd)
		}
	}

	walk(root, nil)
	return files, scanComplete, skippedDirs
}

// isImageFolderDirect 检查目录是否直接包含图片文件（不递归子目录）。
// 条件：
//  1. 目录中没有任何归档文件（.zip/.cbz/.rar/.pdf/...）
//  2. 目录中没有任何小说文件（.txt/.epub/.mobi/.azw3/.html/...）—— 这些应被视为
//     独立小说，不应折叠成一个文件夹漫画
//  3. 目录中至少存在一个图片文件
//
// 注意：第 2 条非常重要——如果不加这个判定，一个全是 .txt 的小说文件夹只要混入
// 一张封面图，就会被错误折叠成"文件夹漫画"，导致里面的 .txt 全部消失。
func isImageFolderDirect(dirPath string) bool {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false
	}

	hasImage := false
	imageCount := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		// 跳过隐藏文件
		if strings.HasPrefix(name, ".") {
			continue
		}
		// 如果目录中有归档文件或小说文件，则不视为图片文件夹漫画
		if config.IsSupportedArchive(name) {
			return false
		}
		if config.IsNovelFile(name) {
			return false
		}
		if config.IsImageFile(name) {
			hasImage = true
			imageCount++
		}
	}
	// 至少要有 2 张图片才算漫画文件夹（避免单张封面图就吞掉一个普通目录）
	if imageCount < 2 {
		return false
	}
	return hasImage
}

// calcDirSize 计算目录中所有文件的总大小。
func calcDirSize(dirPath string) int64 {
	var total int64
	filepath.WalkDir(dirPath, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

// ============================================================
// Quick Sync: scan directories, add new comics, remove stale
// ============================================================

func quickSync() (added, removed int) {
	added, removed, _, _ = quickSyncDetailed()
	return added, removed
}

func quickSyncDetailed() (added, removed, updated int, addedIDs []string) {
	matcher, err := currentScanExclusion()
	if err != nil {
		log.Printf("[quick-sync] Invalid exclusion rule: %v", err)
		return 0, 0, 0, nil
	}
	libraries, err := store.GetScannableLibraries()
	if err != nil {
		log.Printf("[quick-sync] Failed to get libraries: %v", err)
		return 0, 0, 0, nil
	}
	ownership, err := LoadLibraryOwnership()
	if err != nil {
		log.Printf("[quick-sync] Failed to build library ownership: %v", err)
		return 0, 0, 0, nil
	}

	pathIdx, idxErr := store.LoadPathIDIndex()
	if idxErr != nil {
		log.Printf("[quick-sync] PathIDIndex preload failed, falling back to per-file lookup: %v", idxErr)
	}

	var filesOnDisk []diskFile
	completeLibraries := make(map[string]bool)
	libraryByID := make(map[string]model.Library, len(libraries))

	for _, lib := range libraries {
		libraryByID[lib.ID] = lib
		rootPaths := lib.RootPaths
		if len(rootPaths) == 0 {
			rootPaths = []string{lib.RootPath}
		}

		useFolderComics := lib.Type != "novel"
		source := "comics"
		if lib.Type == "novel" {
			source = "novels"
		} else if lib.Type == "mixed" {
			source = "mixed"
		}

		complete := true
		for _, rootPath := range rootPaths {
			if ownership.RootHasExactConflict(rootPath) || !ownership.IsOwnedBy(lib.ID, rootPath) {
				complete = false
				log.Printf("[quick-sync] Skipping conflicting root %s for library %s", rootPath, lib.ID)
				continue
			}
			info, err := os.Stat(rootPath)
			if err != nil || !info.IsDir() {
				complete = false
				continue
			}
			files, walkComplete := walkDirRecursiveWithIndex(lib.ID, rootPath, useFolderComics, ownership, matcher, pathIdx, nil)
			if !walkComplete {
				complete = false
			}
			for i := range files {
				files[i].Source = source
				files[i].LibraryID = lib.ID
			}
			filesOnDisk = append(filesOnDisk, files...)
		}
		if complete {
			completeLibraries[lib.ID] = true
		}
	}

	if len(completeLibraries) == 0 {
		return 0, 0, 0, nil
	}

	// ============================================================
	// 使用 SQLite 临时表做差异对比（替代内存中两个 map 对比）
	// 优势：万级记录时避免在 Go 中构建两个大 map（省约 20MB 内存）
	// ============================================================
	tx, err := store.DB().Begin()
	if err != nil {
		log.Printf("[quick-sync] Failed to begin transaction: %v", err)
		return 0, 0, 0, nil
	}
	defer tx.Rollback()

	// 创建临时表（仅在本连接/事务中存在），包含 source/libraryId/relativePath 用于归属修复
	if _, err := tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS "_DiskFiles" ("id" TEXT PRIMARY KEY, "filename" TEXT, "title" TEXT, "fileSize" INTEGER, "source" TEXT, "libraryId" TEXT, "relativePath" TEXT)`); err != nil {
		log.Printf("[quick-sync] Failed to create temp table: %v", err)
		return 0, 0, 0, nil
	}
	if _, err := tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS "_ScannedLibraries" ("id" TEXT PRIMARY KEY)`); err != nil {
		log.Printf("[quick-sync] Failed to create scanned-library table: %v", err)
		return 0, 0, 0, nil
	}
	// 清空临时表（防止上次残留）
	tx.Exec(`DELETE FROM "_DiskFiles"`)
	tx.Exec(`DELETE FROM "_ScannedLibraries"`)
	for libraryID := range completeLibraries {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO "_ScannedLibraries" ("id") VALUES (?)`, libraryID); err != nil {
			log.Printf("[quick-sync] Failed to mark scanned library %s: %v", libraryID, err)
		}
	}

	// 批量插入磁盘文件到临时表
	insertStmt, err := tx.Prepare(`INSERT OR IGNORE INTO "_DiskFiles" ("id", "filename", "title", "fileSize", "source", "libraryId", "relativePath") VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		log.Printf("[quick-sync] Failed to prepare insert: %v", err)
		return 0, 0, 0, nil
	}
	defer insertStmt.Close()

	for _, f := range filesOnDisk {
		relPath := f.Filename
		if _, err := insertStmt.Exec(f.ID, f.Filename, f.Title, f.FileSize, f.Source, f.LibraryID, relPath); err != nil {
			log.Printf("[quick-sync] Failed to insert temp file: %v", err)
		}
	}

	// SQL JOIN: 找出磁盘有但数据库没有的文件（新增）
	rows, err := tx.Query(`SELECT d."id", d."filename", d."title", d."fileSize" FROM "_DiskFiles" d LEFT JOIN "Comic" c ON d."id" = c."id" WHERE c."id" IS NULL`)
	if err != nil {
		log.Printf("[quick-sync] Failed to query new comics: %v", err)
		return 0, 0, 0, nil
	}
	var toAdd []struct {
		ID       string
		Filename string
		Title    string
		FileSize int64
	}
	for rows.Next() {
		var item struct {
			ID       string
			Filename string
			Title    string
			FileSize int64
		}
		if rows.Scan(&item.ID, &item.Filename, &item.Title, &item.FileSize) == nil {
			toAdd = append(toAdd, item)
		}
	}
	rows.Close()

	// SQL JOIN: 找出已入库但磁盘文件大小发生变化的记录（原地追加章节/更新文件）
	var toRefresh []string
	rowsModified, err := tx.Query(`
		SELECT d."id"
		FROM "_DiskFiles" d
		JOIN "Comic" c ON d."id" = c."id"
		WHERE d."fileSize" > 0 AND COALESCE(c."fileSize", 0) != d."fileSize"
	`)
	if err != nil {
		log.Printf("[quick-sync] Failed to query modified comics: %v", err)
	} else {
		for rowsModified.Next() {
			var id string
			if rowsModified.Scan(&id) == nil {
				toRefresh = append(toRefresh, id)
			}
		}
		rowsModified.Close()
	}

	// SQL JOIN: 找出数据库有但磁盘没有的文件（过期待删除）
	rows2, err := tx.Query(`
		SELECT c."id", c."libraryId", COALESCE(NULLIF(c."relativePath", ''), c."filename")
		FROM "Comic" c
		JOIN "_ScannedLibraries" s ON s."id" = c."libraryId"
		LEFT JOIN "_DiskFiles" d ON c."id" = d."id"
		WHERE d."id" IS NULL
	`)
	if err != nil {
		log.Printf("[quick-sync] Failed to query stale comics: %v", err)
		return 0, 0, 0, nil
	}
	var toRemove []string
	for rows2.Next() {
		var id, libraryID, relativePath string
		if rows2.Scan(&id, &libraryID, &relativePath) == nil {
			if matcher.Matches(relativePath) {
				continue
			}
			// A historical parent-library record may still point at a real file
			// now delegated to a child library. Keep it until the administrator
			// runs ownership reconciliation so reading state can be merged safely.
			if lib, ok := libraryByID[libraryID]; ok && recordDelegatedToAnotherLibrary(lib, relativePath, ownership) {
				continue
			}
			toRemove = append(toRemove, id)
		}
	}
	rows2.Close()

	// 清理临时表并提交事务
	tx.Exec(`DROP TABLE IF EXISTS "_DiskFiles"`)
	tx.Exec(`DROP TABLE IF EXISTS "_ScannedLibraries"`)
	tx.Commit()

	// Build disk metadata maps once (reused for both bulk insert and assignment repair)
	fileLibraryMap := make(map[string]string, len(filesOnDisk))
	fileSourceMap := make(map[string]string, len(filesOnDisk))
	fileRelPathMap := make(map[string]string, len(filesOnDisk))
	for _, f := range filesOnDisk {
		fileSourceMap[f.ID] = f.Source
		fileLibraryMap[f.ID] = f.LibraryID
		fileRelPathMap[f.ID] = f.Filename
	}

	// Batch insert new comics
	if len(toAdd) > 0 {
		for i := 0; i < len(toAdd); i += dbBatchSize {
			end := i + dbBatchSize
			if end > len(toAdd) {
				end = len(toAdd)
			}
			if err := store.BulkCreateComicsWithSource(toAdd[i:end], fileSourceMap, fileLibraryMap); err != nil {
			}
		}
	}

	// 修正已有记录的类型和归属：严格按来源目录决定类型和 libraryId
	// 漫画库目录的文件 → comic，电子书目录的文件 → novel
	store.FixComicTypesBySource(fileSourceMap)
	// 修正 libraryId 和 relativePath（文件移动后的归属修复）
	moved, typeFixed := store.FixComicLibraryAssignments(fileLibraryMap, fileSourceMap, fileRelPathMap)
	if moved > 0 || typeFixed > 0 {
		log.Printf("[quick-sync] Library assignment fixed: moved=%d, typeFixed=%d", moved, typeFixed)
	}

	// Batch delete stale comics
	if len(toRemove) > 0 {
		for i := 0; i < len(toRemove); i += dbBatchSize {
			end := i + dbBatchSize
			if end > len(toRemove) {
				end = len(toRemove)
			}
			if err := store.BulkDeleteComicsByIDs(toRemove[i:end]); err != nil {
				log.Printf("[quick-sync] Failed to bulk delete: %v", err)
			}
		}
	}

	if len(toRefresh) > 0 {
		updated = refreshModifiedComics(toRefresh)
	}

	if len(toAdd) > 0 || len(toRemove) > 0 || updated > 0 {
		log.Printf("[quick-sync] Added %d, removed %d, updated %d", len(toAdd), len(toRemove), updated)
	}

	if len(toAdd) > 0 {
		addedIDs = make([]string, len(toAdd))
		for i, item := range toAdd {
			addedIDs[i] = item.ID
		}
	}

	return len(toAdd), len(toRemove), updated, addedIDs
}

func recordDelegatedToAnotherLibrary(lib model.Library, relativePath string, ownership *LibraryOwnership) bool {
	cleanRelative := filepath.Clean(filepath.FromSlash(relativePath))
	if filepath.IsAbs(cleanRelative) || cleanRelative == "." || cleanRelative == ".." || strings.HasPrefix(cleanRelative, ".."+string(filepath.Separator)) {
		return false
	}
	for _, rootPath := range libraryRootPaths(lib) {
		path := filepath.Join(rootPath, cleanRelative)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		owner, ok := ownership.OwnerForPath(path)
		return !ok || owner.LibraryID != lib.ID
	}
	return false
}

// ============================================================
// Full Sync: process archives for actual page counts
// ============================================================

func fullSync() {
	comics, err := store.GetComicsNeedingPageCount(getFullSyncBatchSize())
	if err != nil || len(comics) == 0 {
		return
	}

	// 使用 worker pool 并发处理（默认 4 个并发 worker）
	const numWorkers = 4
	type workItem struct {
		ID       string
		Filename string
		Path     string
	}

	jobs := make(chan workItem, len(comics))
	var wg sync.WaitGroup
	var processed int64
	var mu sync.Mutex

	// 启动 worker
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.Printf("[full-sync] PANIC processing %s: %v", item.Filename, r)
							_ = store.UpdateComicPageCount(item.ID, -1)
						}
					}()
					// Resolve chapter/page count while respecting per-book TXT chapter rules
					// and comic-mode ebook overrides.
					archiveType := archive.DetectType(item.Path)
					comicType := ""
					if archive.IsEbookType(archiveType) {
						if comic, dbErr := store.GetComicByID(item.ID); dbErr == nil && comic != nil {
							comicType = comic.ComicType
						}
					}
					pageCount, countErr := ResolveAuthoritativePageCount(item.ID, item.Path, comicType)

					if countErr != nil || pageCount <= 0 {
						log.Printf("[full-sync] Failed to parse %s: %v", item.Filename, countErr)
						_ = store.UpdateComicPageCount(item.ID, -1)
						return
					}
					if err := store.UpdateComicPageCount(item.ID, pageCount); err != nil {
						log.Printf("[full-sync] Failed to update %s: %v", item.Filename, err)
						_ = store.UpdateComicPageCount(item.ID, -1)
					} else {
						mu.Lock()
						processed++
						mu.Unlock()
					}

					// 对 epub/mobi/azw3 文件检测内容类型：如果以图片为主则标记为漫画
					// 注意：默认仅对"漫画目录"中的电子书做该检测，避免图文混排教材
					// 被错误识别为漫画。可通过 ScannerConfig.EbookTypeAutoDetect 调整。
					if archive.IsEbookType(archiveType) && shouldAutoDetectEbookType(item.Path) {
						if archiveType == archive.TypeEpub {
							if archive.IsImageHeavyEpub(item.Path) {
								log.Printf("[full-sync] Detected image-heavy EPUB, marking as comic: %s", item.Filename)
								_ = store.UpdateComicType(item.ID, "comic")
								// Recalculate page count: ebook page count is chapters,
								// but comic mode needs image count
								if imgCount, err := GetArchivePageCount(item.Path, true); err == nil && imgCount > 0 {
									_ = store.UpdateComicPageCount(item.ID, imgCount)
								}
							}
						} else if archiveType == archive.TypeMobi || archiveType == archive.TypeAzw3 {
							// mobi/azw3 使用纯 Go 解析器直接检测内容类型（无需 Calibre）
							if archive.IsMobiImageHeavy(item.Path) {
								log.Printf("[full-sync] Detected image-heavy %s, marking as comic: %s", archiveType, item.Filename)
								_ = store.UpdateComicType(item.ID, "comic")
								// Recalculate page count: ebook page count is chapters,
								// but comic mode needs image count
								if imgCount, err := GetArchivePageCount(item.Path, true); err == nil && imgCount > 0 {
									_ = store.UpdateComicPageCount(item.ID, imgCount)
								}
							}
						}
					}
				}()
			}
		}()
	}

	// 分发任务
	for _, c := range comics {
		var foundPath string
		if resolved, err := GlobalFileResolver.ResolveContentPath(c.ID); err == nil {
			foundPath = resolved.AbsolutePath
		}
		if foundPath == "" {
			continue
		}
		jobs <- workItem{ID: c.ID, Filename: c.Filename, Path: foundPath}
	}
	close(jobs)
	wg.Wait()

	if processed > 0 {
		log.Printf("[full-sync] Processed %d/%d archives (workers: %d)", processed, len(comics), numWorkers)
	}
}

// ============================================================
// MD5 Sync: 为缺少 MD5 哈希的漫画计算文件 MD5
// ============================================================

func getMD5Workers() int {
	cfg := config.GetSiteConfig()
	if cfg.ScannerConfig != nil && cfg.ScannerConfig.MD5Workers > 0 {
		return cfg.ScannerConfig.MD5Workers
	}
	return 2 // 默认 2 个并发，对网盘映射更友好
}

func md5Sync() {
	// 有活跃阅读会话时跳过 MD5 计算，避免 IO 竞争
	if isReadingActive() {
		log.Println("[md5-sync] Skipped: active reading session")
		return
	}

	comics, err := store.GetComicsNeedingMD5(getFullSyncBatchSize())
	if err != nil || len(comics) == 0 {
		return
	}

	numWorkers := getMD5Workers()
	type workItem struct {
		ID       string
		Filename string
		Path     string
	}

	jobs := make(chan workItem, len(comics))
	var wg sync.WaitGroup
	var processed int64
	var mu sync.Mutex

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				func() {
					defer func() {
						if r := recover(); r != nil {
							log.Printf("[md5-sync] PANIC processing %s: %v", item.Filename, r)
						}
					}()
					// 如果阅读开始了，立即停止 MD5 计算
					if isReadingActive() {
						log.Println("[md5-sync] Paused: active reading session detected")
						return
					}
					f, err := os.Open(item.Path)
					if err != nil {
						log.Printf("[md5-sync] Failed to open %s: %v", item.Filename, err)
						return
					}
					h := md5.New()
					if _, err := io.Copy(h, f); err != nil {
						f.Close()
						log.Printf("[md5-sync] Failed to hash %s: %v", item.Filename, err)
						return
					}
					f.Close()
					hash := fmt.Sprintf("%x", h.Sum(nil))
					if err := store.UpdateComicMD5Hash(item.ID, hash); err != nil {
						log.Printf("[md5-sync] Failed to update %s: %v", item.Filename, err)
					} else {
						mu.Lock()
						processed++
						mu.Unlock()
					}
				}()
			}
		}()
	}

	for _, c := range comics {
		var foundPath string
		if resolved, err := GlobalFileResolver.ResolveContentPath(c.ID); err == nil {
			foundPath = resolved.AbsolutePath
		}
		if foundPath == "" {
			continue
		}
		// 图片文件夹不计算 MD5（文件夹没有单一文件哈希的意义）
		if strings.HasSuffix(c.Filename, "/") {
			// 标记为特殊值，表示不需要 MD5
			_ = store.UpdateComicMD5Hash(c.ID, "folder")
			continue
		}
		jobs <- workItem{ID: c.ID, Filename: c.Filename, Path: foundPath}
	}
	close(jobs)
	wg.Wait()

	if processed > 0 {
		log.Printf("[md5-sync] Computed MD5 for %d/%d files (workers: %d)", processed, len(comics), numWorkers)
	}
}

// ============================================================
// 重新检测 mobi/azw3 文件的内容类型
// ============================================================

// shouldAutoDetectEbookType 根据 ScannerConfig.EbookTypeAutoDetect 与文件实际所在目录，
// 决定是否对该电子书做"image-heavy → comic"的自动识别。
//
//	mode = "off"     永远不做（严格按目录决定类型）
//	mode = "comics"  仅对位于"漫画目录"中的文件做（默认；保护小说目录里的图文教材不被误判）
//	mode = "all"     对所有电子书都做（旧版行为，可能误把图文教材当漫画）
func shouldAutoDetectEbookType(absPath string) bool {
	mode := config.GetSiteConfig().ScannerConfig.EbookAutoDetectMode()
	switch mode {
	case "off":
		return false
	case "all":
		return true
	default: // "comics"
		return config.ClassifyPathSource(absPath) == "comics"
	}
}

// repairMisclassifiedFolderComics 修复历史上被错误折叠为"图片文件夹漫画"
// 的目录条目。判定为"误折叠"的条件（满足任一即删除该目录条目）：
//  1. 目录实际位于"电子书目录"中——这类目录下的 .txt/.epub 应作为独立小说入库
//  2. 目录在磁盘上不再存在
//  3. 目录里实际包含 novel 文件（.txt/.epub/.mobi/.azw3/.html）——
//     说明里面是小说而非图片漫画，被早期版本错误吞并
//
// 删除的只是数据库条目，不会触碰磁盘文件。删除后下次 quickSync 会把目录里的
// 小说文件重新加回来（每个 .txt 一条记录）。
func repairMisclassifiedFolderComics() {
	matcher, err := currentScanExclusion()
	if err != nil {
		log.Printf("[repair-folder] Invalid exclusion rule: %v", err)
		return
	}
	folders, err := store.GetFolderComics()
	if err != nil {
		log.Printf("[repair-folder] 查询文件夹漫画失败: %v", err)
		return
	}
	if len(folders) == 0 {
		return
	}

	deleted := 0

	for _, c := range folders {
		if matcher.Matches(c.Filename) {
			continue
		}
		// 还原磁盘路径：filename 形如 "TXT格式/1/"，需要拼接到某个根目录下
		var foundPath string
		if resolved, err := GlobalFileResolver.ResolveContentPath(c.ID); err == nil {
			foundPath = resolved.AbsolutePath
		}

		shouldDelete := false
		reason := ""
		if foundPath == "" {
			// 磁盘上找不到——可能用户已经移走或重命名，旧记录无意义
			shouldDelete = true
			reason = "directory not found on disk"
		} else if config.ClassifyPathSource(foundPath) == "novels" {
			// 位于电子书目录——绝不应该是"图片文件夹漫画"
			shouldDelete = true
			reason = "directory is in novels source"
		} else if dirContainsNovelFiles(foundPath) {
			// 目录里实际包含小说文件——之前被错误吞并
			shouldDelete = true
			reason = "directory contains novel files"
		}

		if shouldDelete {
			if err := store.DeleteComic(c.ID); err == nil {
				deleted++
				log.Printf("[repair-folder] 删除误折叠目录条目: %s (%s)", c.Filename, reason)
			}
		}
	}

	if deleted > 0 {
		log.Printf("[repair-folder] 共修复 %d 个误折叠的目录条目，下次同步将重新展开里面的小说文件", deleted)
	}
}

// dirContainsNovelFiles 检查目录顶层是否直接包含小说文件（.txt/.epub/.mobi/...）。
// 不递归子目录。
func dirContainsNovelFiles(dirPath string) bool {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if config.IsNovelFile(name) {
			return true
		}
	}
	return false
}

// RedetectEbookTypes 重新核对已入库的电子书（EPUB/MOBI/AZW3）类型：
//  1. 把"位于小说目录但被标记为 comic"的电子书回滚为 novel —— 解决历史上图文教材
//     被 image-heavy 检测误识别为漫画的问题（自愈）。
//  2. 在配置允许的范围内，对位于漫画目录的 mobi/azw3 重新做内容检测，
//     若图片占比高则升级为 comic。
//
// 返回总共修正的记录数。
func RedetectEbookTypes() int {
	return RedetectEbookTypesForIDs(nil)
}

// RedetectEbookTypesForIDs inspects either all ebook records (when onlyIDs is nil)
// or only the provided newly-added/changed IDs to keep incremental scans O(delta).
func RedetectEbookTypesForIDs(onlyIDs map[string]struct{}) int {
	var idList []string
	if onlyIDs != nil {
		if len(onlyIDs) == 0 {
			return 0
		}
		idList = make([]string, 0, len(onlyIDs))
		for id := range onlyIDs {
			idList = append(idList, id)
		}
	}

	mode := config.GetSiteConfig().ScannerConfig.EbookAutoDetectMode()
	fixed := 0

	// ---------------------------------------------------------
	// 阶段 1：回滚误判 —— 把"在小说目录里却被标为 comic"的电子书改回 novel
	// 该阶段在所有 mode 下都执行（包括 off / all），以"目录"作为最高权威修正历史脏数据。
	// ---------------------------------------------------------
	comicEbooks, err := store.GetEbookComicsByTypeAndIDs("comic", idList)
	if err != nil {
		log.Printf("[redetect] Error querying comic ebooks: %v", err)
	} else if len(comicEbooks) > 0 {
		for _, c := range comicEbooks {
			var foundPath string
			if resolved, err := GlobalFileResolver.ResolveContentPath(c.ID); err == nil {
				foundPath = resolved.AbsolutePath
			}
			if foundPath == "" {
				continue
			}
			if config.ClassifyPathSource(foundPath) == "novels" {
				log.Printf("[redetect] ↩ Reverting ebook in novels dir back to novel: %s", c.Filename)
				if err := store.UpdateComicType(c.ID, "novel"); err == nil {
					// Recalculate page count: reverting to novel mode, count chapters
					if novelCount, err := GetArchivePageCount(foundPath); err == nil && novelCount > 0 {
						_ = store.UpdateComicPageCount(c.ID, novelCount)
					}
					fixed++
				}
			}
		}
	}

	// ---------------------------------------------------------
	// 阶段 2：把"小说目录的电子书 type=novel，但 mode=all 时仍可升级"——
	// 仅在 mode != "off" 时进行，并且每个文件还要通过 shouldAutoDetectEbookType 二次校验。
	// ---------------------------------------------------------
	if mode == "off" {
		if fixed > 0 {
			log.Printf("[redetect] mode=off, only reverted %d misclassified ebook(s)", fixed)
		}
		return fixed
	}

	novelMobi, err := store.GetNovelsNeedingTypeRedetectByIDs(idList)
	if err != nil {
		log.Printf("[redetect] Error querying novels: %v", err)
		return fixed
	}
	if len(novelMobi) == 0 {
		return fixed
	}

	log.Printf("[redetect] Found %d mobi/azw3 files with type=novel, checking content (mode=%s)...", len(novelMobi), mode)

	reclassified := 0
	for _, c := range novelMobi {
		// 查找文件路径
		var foundPath string
		if resolved, err := GlobalFileResolver.ResolveContentPath(c.ID); err == nil {
			foundPath = resolved.AbsolutePath
		}
		if foundPath == "" {
			log.Printf("[redetect] File not found on disk: %s", c.Filename)
			continue
		}

		// 跟随用户配置：默认仅对漫画目录里的电子书升级为 comic
		if !shouldAutoDetectEbookType(foundPath) {
			continue
		}

		archiveType := archive.DetectType(foundPath)
		if archiveType != archive.TypeMobi && archiveType != archive.TypeAzw3 {
			log.Printf("[redetect] Skipping %s: detected as %s, not mobi/azw3", c.Filename, archiveType)
			continue
		}

		// 使用纯 Go 解析器直接检测内容类型（无需 Calibre）
		log.Printf("[redetect] Checking mobi/azw3 content type: %s", c.Filename)
		if archive.IsMobiImageHeavy(foundPath) {
			log.Printf("[redetect] ✓ Detected image-heavy %s, reclassifying as comic: %s", archiveType, c.Filename)
			_ = store.UpdateComicType(c.ID, "comic")
			// Recalculate page count: novel mode counts chapters,
			// comic mode needs image count
			if imgCount, err := GetArchivePageCount(foundPath, true); err == nil && imgCount > 0 {
				_ = store.UpdateComicPageCount(c.ID, imgCount)
			}
			reclassified++
		} else {
			log.Printf("[redetect] ✗ Not image-heavy, keeping as novel: %s", c.Filename)
		}
	}

	if reclassified > 0 {
		log.Printf("[redetect] Reclassified %d/%d mobi/azw3 files from novel to comic", reclassified, len(novelMobi))
	} else {
		log.Printf("[redetect] No files reclassified (checked %d files)", len(novelMobi))
	}

	// ---------------------------------------------------------
	// 阶段 3：修正 EPUB 漫画的页数 —— 已标为 comic 的 EPUB 文件可能
	// pageCount 仍然是章节数（在 fullSync 中被错误计数），需要用图片数覆盖。
	// 同时修正 MOBI/AZW3 漫画的页数（同理）。
	// ---------------------------------------------------------
	comicEbookPageFix, err := store.GetEbookComicsByTypeAndIDs("comic", idList)
	if err != nil {
		log.Printf("[redetect] Error querying comic ebooks for page fix: %v", err)
		return fixed + reclassified
	}
	if len(comicEbookPageFix) > 0 {
		log.Printf("[redetect] Checking %d ebook comic(s) for correct page count...", len(comicEbookPageFix))
	}
	pageFixed := 0
	for _, c := range comicEbookPageFix {
		var foundPath string
		resolved, err := GlobalFileResolver.ResolveContentPath(c.ID)
		if err == nil && resolved.AbsolutePath != "" {
			foundPath = resolved.AbsolutePath
		}
		if foundPath == "" {
			continue
		}
		imgCount, err := GetArchivePageCount(foundPath, true)
		if err != nil || imgCount <= 0 {
			continue
		}
		// Only update if the stored pageCount differs
		_ = store.UpdateComicPageCount(c.ID, imgCount)
		pageFixed++
	}
	if pageFixed > 0 {
		log.Printf("[redetect] Updated page count for %d ebook comic(s)", pageFixed)
	}

	return fixed + reclassified + pageFixed
}

// ============================================================
// Main sync orchestrator
// ============================================================

// SyncComicsToDatabase runs a quick sync if conditions are met.
func SyncComicsToDatabase() {
	syncMu.Lock()
	now := time.Now()

	// Cooldown check
	if now.Sub(lastSyncTime) < getScannerCooldown() {
		syncMu.Unlock()
		return
	}

	// Already running check
	if syncInProgress {
		syncMu.Unlock()
		return
	}

	// Directory change check (skip if no changes after first sync or forced cooldown reset).
	// Use dedicated initialSyncDone so fsnotify cooldown resets never re-trigger full-library RedetectEbookTypes.
	isStartupSync := !initialSyncDone
	cooldownReset := lastSyncTime.IsZero()
	if !cooldownReset && !directoriesChanged() {
		lastSyncTime = now
		syncMu.Unlock()
		return
	}

	syncInProgress = true
	initialSyncDone = true
	lastSyncTime = now
	syncMu.Unlock()

	defer func() {
		syncMu.Lock()
		syncInProgress = false
		syncMu.Unlock()
	}()

	// 修复历史脏数据：把被错误折叠为"图片文件夹漫画"的小说目录条目删除，
	// 让紧接着的 quickSync 重新把里面的 .txt/.epub 等小说文件作为独立条目加回来。
	repairMisclassifiedFolderComics()

	added, _, _, addedIDs := quickSyncDetailed()
	if err := EnsureComicSeriesFresh(); err != nil {
		log.Printf("[series] refresh after background scan failed: %v", err)
	}
	updateDirMtimes()

	// P3: 扫描新增文件后，自动按文件夹分组（仅在有新增且未关闭时执行）
	if added > 0 {
		if config.GetSiteConfig().ScannerConfig.ShouldAutoGroupNovelsByDir() {
			go func() {
				created, err := store.AutoGroupByDirectory()
				if err != nil {
					log.Printf("[auto-group] 自动分组失败: %v", err)
				} else if created > 0 {
					log.Printf("[auto-group] 自动创建了 %d 个系列", created)
				}
			}()
		}

		// 扫描期统一规则：当用户在 site-config.scanRules 启用了规则引擎，
		// 在新增文件后自动执行（AI 智能识别 + 虚拟归类）。默认关闭，故零侵入。
		RunScanRulesForNewlyAdded()
	}

	// 首次同步全量重检；后续增量扫描（含 fsnotify 触发）仅检查本次新增的电子书 ID，避免百万级全表扫盘
	if isStartupSync {
		go RedetectEbookTypes()
	} else if len(addedIDs) > 0 {
		idSet := make(map[string]struct{}, len(addedIDs))
		for _, id := range addedIDs {
			idSet[id] = struct{}{}
		}
		go RedetectEbookTypesForIDs(idSet)
	}
}

// SyncResult 保存同步结果的统计信息。
type SyncResult struct {
	Added        int  `json:"added"`
	Removed      int  `json:"removed"`
	Updated      int  `json:"updated"`   // 原地文件变更并刷新章节/页数的数量
	Moved        int  `json:"moved"`     // libraryId 修正数量
	TypeFixed    int  `json:"typeFixed"` // 类型修正数量
	CacheCleared bool `json:"cacheCleared"`
}

// ForceSyncComicsToDatabase 强制执行全量同步，跳过 cooldown 和 directoriesChanged 检查。
// 用于手动触发同步，确保数据库归属、类型、缓存全部修正。
func ForceSyncComicsToDatabase() SyncResult {
	syncMu.Lock()
	if syncInProgress {
		syncMu.Unlock()
		log.Println("[force-sync] Already in progress, skipping")
		return SyncResult{}
	}
	syncInProgress = true
	lastSyncTime = time.Now()
	syncMu.Unlock()

	defer func() {
		syncMu.Lock()
		syncInProgress = false
		syncMu.Unlock()
	}()

	log.Println("[force-sync] Starting forced sync (bypassing cooldown & directory check)")
	_ = store.ClearLibraryDirSnapshots("")

	// 修复历史脏数据
	repairMisclassifiedFolderComics()

	// 执行 quickSync（包含 libraryId 归属修复与原地文件大小变更刷新）
	added, removed, updated, _ := quickSyncDetailed()
	updateDirMtimes()

	// 清理服务端缓存
	InvalidateAllCaches()

	// P3: 扫描新增文件后，自动按文件夹分组
	if added > 0 {
		if config.GetSiteConfig().ScannerConfig.ShouldAutoGroupNovelsByDir() {
			go func() {
				created, err := store.AutoGroupByDirectory()
				if err != nil {
					log.Printf("[auto-group] 自动分组失败: %v", err)
				} else if created > 0 {
					log.Printf("[auto-group] 自动创建了 %d 个系列", created)
				}
			}()
		}
		RunScanRulesForNewlyAdded()
	}

	// 重新检测已入库的 mobi/azw3 文件的内容类型
	reclassified := RedetectEbookTypes()

	log.Printf("[force-sync] Complete: added=%d, removed=%d, updated=%d, reclassified=%d", added, removed, updated, reclassified)

	return SyncResult{
		Added:        added,
		Removed:      removed,
		Updated:      updated,
		CacheCleared: true,
	}
}

// ============================================================
// fsnotify 文件系统监控
// ============================================================

// triggerDebouncedSync 防抖触发同步，避免短时间内大量文件变更触发多次同步。
func triggerDebouncedSync() {
	fsDebounceMu.Lock()
	defer fsDebounceMu.Unlock()

	if fsDebounceTicker != nil {
		fsDebounceTicker.Stop()
	}
	fsDebounceTicker = time.AfterFunc(getFSDebounceDelay(), func() {
		log.Println("[fsnotify] File change detected, triggering sync...")
		// 重置冷却时间以允许立即同步
		syncMu.Lock()
		lastSyncTime = time.Time{}
		syncMu.Unlock()

		SyncComicsToDatabase()
	})
}

// watchDirectoriesRecursive 递归添加目录到 watcher。
func watchDirectoriesRecursive(watcher *fsnotify.Watcher, root, start string, matcher *ScanExclusionMatcher) {
	filepath.WalkDir(start, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if matcher.matchesAbsolute(root, path) {
				return filepath.SkipDir
			}
			if err := watcher.Add(path); err != nil {
				log.Printf("[fsnotify] Failed to watch %s: %v", path, err)
			}
		}
		return nil
	})
}

// startFSWatcher 初始化并启动文件系统监控。
func startFSWatcher() {
	fsWatcherMu.Lock()
	defer fsWatcherMu.Unlock()

	if fsWatcher != nil {
		return // 已启动
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("[fsnotify] Failed to create watcher: %v (falling back to polling)", err)
		return
	}
	fsWatcher = watcher
	matcher, err := currentScanExclusion()
	if err != nil {
		log.Printf("[fsnotify] Invalid exclusion rule: %v", err)
		_ = watcher.Close()
		fsWatcher = nil
		return
	}

	// 递归添加所有目录（漫画 + 电子书）
	roots := getAllLibraryRootPaths()
	for _, dir := range roots {
		if _, err := os.Stat(dir); err == nil {
			watchDirectoriesRecursive(watcher, dir, dir, matcher)
			log.Printf("[fsnotify] Watching directory: %s (recursive)", dir)
		}
	}

	// 事件处理协程
	go func() {
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}

				// 文件创建、删除和重命名事件触发目录同步；已有文件内容原地修改按单文件防抖刷新
				if event.Op&(fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0 {
					name := filepath.Base(event.Name)
					root := scannerPathRoot(event.Name, roots)
					if root == "" || matcher.matchesAbsolute(root, event.Name) {
						continue
					}

					// 新建子目录时也需要监控
					if event.Op&fsnotify.Create != 0 {
						if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
							watchDirectoriesRecursive(watcher, root, event.Name, matcher)
							log.Printf("[fsnotify] New subdirectory detected, watching: %s", event.Name)
						}
					}

					// 支持的文件类型变更触发同步
					if config.IsSupportedFile(name) || config.IsImageFile(name) {
						triggerDebouncedSync()
					}
				} else if event.Op&fsnotify.Write != 0 {
					name := filepath.Base(event.Name)
					if !config.IsSupportedFile(name) {
						continue
					}
					root := scannerPathRoot(event.Name, roots)
					if root == "" || matcher.matchesAbsolute(root, event.Name) {
						continue
					}
					scheduleModifiedFileRefresh(event.Name)
				}

			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Printf("[fsnotify] Watcher error: %v", err)
			}
		}
	}()

	log.Println("[fsnotify] File system watcher started ✅")
}

func RefreshScanWatcher() {
	fsWatcherMu.Lock()
	if fsWatcher == nil {
		fsWatcherMu.Unlock()
		return
	}
	_ = fsWatcher.Close()
	fsWatcher = nil
	fsWatcherMu.Unlock()
	startFSWatcher()
}

// ============================================================
// Background sync scheduler
// ============================================================

const (
	bgQuickSyncInterval_deprecated = 0 // 已不使用，改为从配置读取
	bgFullSyncInterval_deprecated  = 0
)

// StartBackgroundSync starts the background sync goroutines.
// Safe to call multiple times — only starts once.
func StartBackgroundSync() {
	bgSyncMu.Lock()
	defer bgSyncMu.Unlock()

	if bgSyncStarted {
		return
	}
	bgSyncStarted = true

	// Initial quick sync on startup
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[bg-sync] PANIC in initial sync: %v", r)
			}
		}()
		SyncComicsToDatabase()
	}()

	// 启动 fsnotify 文件监控（实时响应文件变更）
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[bg-sync] PANIC in fsnotify watcher: %v", r)
			}
		}()
		startFSWatcher()
	}()

	// Periodic quick sync (作为 fsnotify 的兜底保障)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[bg-sync] PANIC in periodic quick sync: %v", r)
			}
		}()
		ticker := time.NewTicker(getQuickSyncInterval())
		defer ticker.Stop()
		for range ticker.C {
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("[bg-sync] PANIC during quick sync tick: %v", r)
					}
				}()
				SyncComicsToDatabase()
			}()
		}
	}()

	// Periodic full sync (process page counts)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[bg-sync] PANIC in periodic full sync: %v", r)
			}
		}()
		// Wait a bit for initial quick sync to finish
		time.Sleep(5 * time.Second)

		ticker := time.NewTicker(getFullSyncInterval())
		defer ticker.Stop()
		for range ticker.C {
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("[bg-sync] PANIC during full sync tick: %v", r)
					}
				}()
				// 有活跃阅读会话时跳过 fullSync，避免 IO 竞争
				if isReadingActive() {
					log.Println("[bg-sync] Skipped full sync: active reading session")
					return
				}
				fullSync()
				md5Sync() // 在 full sync 之后计算 MD5
			}()
		}
	}()

	log.Println("[bg-sync] Background sync scheduler started (fsnotify + polling fallback)")
}

// ============================================================
// 清理无效漫画（文件已不存在的数据库记录）
// ============================================================

// CleanupInvalidComics 检查数据库中所有漫画记录，删除磁盘上文件已不存在的记录。
// 返回被删除的漫画数量。
// missingGracePeriod is how long a comic can be missing from disk before being deleted.
// This protects against NAS/NFS/CIFS temporary unmounts.
const missingGracePeriod = 24 * time.Hour

// SyncLibraryByID 仅扫描指定书库对应的根目录，并更新该书库的扫描状态。
func SyncLibraryByID(libraryID string) (added, removed int, err error) {
	syncMu.Lock()
	if syncInProgress {
		syncMu.Unlock()
		return 0, 0, fmt.Errorf("another library sync is already running")
	}
	syncInProgress = true
	syncMu.Unlock()
	defer func() {
		syncMu.Lock()
		syncInProgress = false
		syncMu.Unlock()
	}()
	matcher, err := currentScanExclusion()
	if err != nil {
		return 0, 0, err
	}

	lib, err := store.GetLibraryByID(libraryID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to fetch library: %w", err)
	}
	if lib == nil {
		return 0, 0, fmt.Errorf("library not found")
	}
	if !lib.Enabled {
		return 0, 0, fmt.Errorf("library is disabled")
	}
	ownership, err := LoadLibraryOwnership()
	if err != nil {
		return 0, 0, fmt.Errorf("failed to build library ownership: %w", err)
	}

	useFolderComics := lib.Type != "novel"

	// 在单书库扫描开始时，如果书库类型非 mixed，则强制同步当前书库下所有历史文件的 type
	if err := store.UpdateLibraryComicsType(libraryID, lib.Type); err != nil {
		log.Printf("[WARN] Failed to sync comic types for library %s: %v", libraryID, err)
	}

	// 收集所有根目录路径（RootPaths 已包含主路径和额外路径）
	rootPaths := lib.RootPaths
	if len(rootPaths) == 0 {
		rootPaths = []string{lib.RootPath}
	}

	// 预加载当前书库 ID 映射，避免百万文件逐条查询 SQLite
	pathIdx, idxErr := store.LoadPathIDIndex(libraryID)
	if idxErr != nil {
		log.Printf("[sync-library] PathIDIndex preload failed for %s: %v", libraryID, idxErr)
	}

	// 遍历所有根目录收集文件
	var allFiles []diskFile
	var missingPaths []string
	var prevSnapshots map[string]store.DirSnapshot
	var dirSnapshots map[string]store.DirSnapshot
	var skippedDirs map[string]struct{}
	if strings.TrimSpace(os.Getenv("NOWEN_INCREMENTAL_DIR_SCAN")) == "1" && len(rootPaths) == 1 {
		dirSnapshots = make(map[string]store.DirSnapshot)
		if loaded, loadErr := store.LoadLibraryDirSnapshots(libraryID); loadErr == nil && len(loaded) > 0 {
			prevSnapshots = loaded
		}
	}
	scanComplete := true
	for _, rootPath := range rootPaths {
		if ownership.RootHasExactConflict(rootPath) || !ownership.IsOwnedBy(libraryID, rootPath) {
			return 0, 0, fmt.Errorf("root path is assigned to more than one library: %s", rootPath)
		}
		// 检查路径是否存在
		info, err := os.Stat(rootPath)
		if err != nil || !info.IsDir() {
			missingPaths = append(missingPaths, rootPath)
			scanComplete = false
			continue
		}
		files, walkComplete, skipped := walkDirIncremental(libraryID, rootPath, useFolderComics, ownership, matcher, pathIdx, prevSnapshots, dirSnapshots)
		if !walkComplete {
			scanComplete = false
		}
		if len(skipped) > 0 {
			skippedDirs = skipped
		}
		allFiles = append(allFiles, files...)
	}
	// 如果有缺失的路径，记录警告但不中断扫描
	if len(missingPaths) > 0 {
		fmt.Printf("[WARN] Library %s: %d root path(s) not found or not a directory: %v\n", libraryID, len(missingPaths), missingPaths)
	}

	for i := range allFiles {
		if lib.Type == "novel" {
			allFiles[i].Source = "novels"
		} else if lib.Type == "mixed" {
			allFiles[i].Source = "mixed"
		} else {
			allFiles[i].Source = "comics"
		}
		allFiles[i].LibraryID = libraryID
	}

	existingSizes, err := store.GetComicFileSizesByLibraryID(libraryID)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to query existing comics: %w", err)
	}

	fileMap := make(map[string]diskFile, len(allFiles))
	for _, f := range allFiles {
		fileMap[f.ID] = f
	}

	var toRemove []string
	preservedInSkippedDirs := 0
	if scanComplete {
		existingIDs := make([]string, 0, len(existingSizes))
		for id := range existingSizes {
			if _, found := fileMap[id]; !found {
				existingIDs = append(existingIDs, id)
			}
		}
		identities, identityErr := store.GetComicSourceIdentities(existingIDs)
		if identityErr != nil {
			return 0, 0, fmt.Errorf("failed to inspect stale library records: %w", identityErr)
		}
		for _, identity := range identities {
			if len(skippedDirs) > 0 && isRelativePathInSkippedLeafDir(identity.RelativePath, skippedDirs) {
				preservedInSkippedDirs++
				continue
			}
			if matcher.Matches(identity.RelativePath) {
				continue
			}
			if recordDelegatedToAnotherLibrary(*lib, identity.RelativePath, ownership) {
				continue
			}
			toRemove = append(toRemove, identity.ID)
		}
	}

	// 只查询磁盘上发现的文件是否已存在于数据库（避免加载全库）
	diskIDs := make([]string, 0, len(fileMap))
	for id := range fileMap {
		if _, ok := existingSizes[id]; !ok {
			diskIDs = append(diskIDs, id)
		}
	}
	existingInOther, err := store.GetComicsLibraryIDsByIDs(diskIDs)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to query existing comics by IDs: %w", err)
	}

	// 构建根目录集合，用于判断文件是否真的属于当前书库
	rootPathSet := make(map[string]bool, len(rootPaths))
	for _, rp := range rootPaths {
		rootPathSet[filepath.Clean(rp)] = true
	}

	var toAdd []struct {
		ID       string
		Filename string
		Title    string
		FileSize int64
	}
	var toMove []string    // 已在其他书库中的文件ID，需要移动到当前书库
	var toRefresh []string // 已在当前书库中但磁盘大小发生变化的文件ID

	for id, f := range fileMap {
		if oldSize, ok := existingSizes[id]; ok {
			if f.FileSize > 0 && oldSize != f.FileSize {
				toRefresh = append(toRefresh, id)
			}
			continue
		}
		if otherLib, existsInOther := existingInOther[id]; existsInOther && otherLib != "" && otherLib != libraryID {
			// 只有当文件物理路径确实属于当前书库根目录时才移动，防止重叠目录导致反复迁移
			if fileBelongsToRootPaths(f.Filename, rootPaths, rootPathSet) {
				toMove = append(toMove, id)
			}
		} else {
			// 文件不存在，需要新增
			toAdd = append(toAdd, struct {
				ID       string
				Filename string
				Title    string
				FileSize int64
			}{ID: f.ID, Filename: f.Filename, Title: f.Title, FileSize: f.FileSize})
		}
	}

	if len(toAdd) > 0 {
		fileSourceMap := make(map[string]string, len(fileMap))
		fileLibraryMap := make(map[string]string, len(fileMap))
		for id, f := range fileMap {
			fileSourceMap[id] = f.Source
			fileLibraryMap[id] = f.LibraryID
		}
		for i := 0; i < len(toAdd); i += dbBatchSize {
			end := i + dbBatchSize
			if end > len(toAdd) {
				end = len(toAdd)
			}
			if err := store.BulkCreateComicsWithSource(toAdd[i:end], fileSourceMap, fileLibraryMap); err != nil {
				return 0, 0, fmt.Errorf("failed to insert comics: %w", err)
			}
		}
	}

	// 移动已在其他书库中的文件到当前书库
	if len(toMove) > 0 {
		comicType := "comic"
		if lib.Type == "novel" {
			comicType = "novel"
		}
		if err := store.BulkUpdateComicLibraryID(toMove, libraryID, comicType); err != nil {
			return 0, 0, fmt.Errorf("failed to move comics to library: %w", err)
		}
	}

	if len(toRemove) > 0 {
		if err := store.BulkDeleteComicsByIDs(toRemove); err != nil {
			return 0, 0, fmt.Errorf("failed to remove stale library records: %w", err)
		}
		log.Printf("[library-scan] Removed %d stale records from library %s", len(toRemove), libraryID)
	}

	updated := 0
	if len(toRefresh) > 0 {
		updated = refreshModifiedComics(toRefresh)
		if updated > 0 {
			log.Printf("[library-scan] Refreshed %d/%d modified files in library %s", updated, len(toRefresh), libraryID)
		}
	}

	// Persist incremental dir snapshots only AFTER all comic inserts/moves/deletes succeed,
	// so a failed DB write never causes unchanged directories to be permanently skipped on retry.
	if scanComplete && dirSnapshots != nil {
		if snapErr := store.SaveLibraryDirSnapshots(libraryID, dirSnapshots); snapErr != nil {
			log.Printf("[sync-library] Failed to persist dir snapshots for %s: %v", libraryID, snapErr)
		}
	}

	totalAdded := len(toAdd) + len(toMove)
	if err := store.UpdateLibraryScanStatus(libraryID, totalAdded, len(allFiles)+preservedInSkippedDirs); err != nil {
		return totalAdded, len(toRemove), fmt.Errorf("failed to update library scan status: %w", err)
	}

	// 单书库扫描完成后清理缓存
	if totalAdded > 0 || len(toRemove) > 0 {
		InvalidateAllCaches()
	}

	return totalAdded, len(toRemove), nil
}

// isRelativePathInSkippedLeafDir reports whether a Comic relativePath belongs directly
// to an unchanged leaf directory skipped during incremental scanning (either as a
// folder-comic "dir/" or a direct file "dir/file.cbz").
func isRelativePathInSkippedLeafDir(relPath string, skippedDirs map[string]struct{}) bool {
	if relPath == "" || len(skippedDirs) == 0 {
		return false
	}
	clean := filepath.ToSlash(relPath)
	if strings.HasSuffix(clean, "/") {
		dir := strings.TrimSuffix(clean, "/")
		_, ok := skippedDirs[dir]
		return ok
	}
	idx := strings.LastIndex(clean, "/")
	if idx <= 0 {
		return false
	}
	_, ok := skippedDirs[clean[:idx]]
	return ok
}

func CleanupInvalidComics() (int, error) {
	allComics, err := store.GetAllComicIDsAndFilenames()
	if err != nil {
		return 0, err
	}

	var nowMissingIDs []string
	var reappearedIDs []string

	for _, c := range allComics {
		found := false
		if resolved, err := GlobalFileResolver.ResolveContentPath(c.ID); err == nil && resolved.AbsolutePath != "" {
			found = true
		}
		if !found {
			nowMissingIDs = append(nowMissingIDs, c.ID)
		} else {
			reappearedIDs = append(reappearedIDs, c.ID)
		}
	}

	// Reappeared comics: clear missingSince
	if len(reappearedIDs) > 0 {
		if err := store.UnmarkComicsAsMissing(reappearedIDs); err != nil {
			log.Printf("[cleanup] Failed to unmark reappeared comics: %v", err)
		}
	}

	// Mark newly missing comics with a timestamp
	if len(nowMissingIDs) > 0 {
		if err := store.MarkComicsAsMissing(nowMissingIDs); err != nil {
			log.Printf("[cleanup] Failed to mark missing comics: %v", err)
			return 0, err
		}
		log.Printf("[cleanup] Marked %d comics as missing (grace period: %v)", len(nowMissingIDs), missingGracePeriod)
	}

	// Only delete comics that have been missing longer than the grace period
	expiredIDs, err := store.GetMissingComicIDsOlderThan(missingGracePeriod)
	if err != nil {
		log.Printf("[cleanup] Failed to query expired missing comics: %v", err)
		return 0, err
	}

	if len(expiredIDs) == 0 {
		return 0, nil
	}

	for i := 0; i < len(expiredIDs); i += dbBatchSize {
		end := i + dbBatchSize
		if end > len(expiredIDs) {
			end = len(expiredIDs)
		}
		if err := store.BulkDeleteComicsByIDs(expiredIDs[i:end]); err != nil {
			log.Printf("[cleanup] Failed to bulk delete expired comics: %v", err)
			return 0, err
		}
	}

	log.Printf("[cleanup] Removed %d expired comics (missing for > %v)", len(expiredIDs), missingGracePeriod)
	return len(expiredIDs), nil
}
