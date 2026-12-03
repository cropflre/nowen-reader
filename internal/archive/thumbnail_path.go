package archive

import (
	"crypto/md5"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nowen-reader/nowen-reader/internal/config"
)

// thumbnailShardLevels derives two hex bucket directories (256 x 256 = 65,536 buckets)
// from an owner key (comicID, "group_<id>", "series_<id>") so 1M+ cached covers stay
// evenly balanced at ~15 files per directory instead of flat-packing a single folder.
func thumbnailShardLevels(ownerKey string) (string, string) {
	sum := md5.Sum([]byte(ownerKey))
	return fmt.Sprintf("%02x", sum[0]), fmt.Sprintf("%02x", sum[1])
}

// ThumbnailShardDir returns the two-level sharded directory for an owner key.
func ThumbnailShardDir(thumbDir, ownerKey string) string {
	l1, l2 := thumbnailShardLevels(ownerKey)
	return filepath.Join(thumbDir, l1, l2)
}

// ThumbnailCachePath returns the canonical two-level sharded cache path for a comic thumbnail.
func ThumbnailCachePath(comicID string) string {
	thumbDir := config.GetThumbnailsDir()
	return filepath.Join(ThumbnailShardDir(thumbDir, comicID), ThumbnailCacheName(comicID))
}

// GroupCoverCachePath returns the canonical two-level sharded cache path for a group cover.
func GroupCoverCachePath(groupID int) string {
	thumbDir := config.GetThumbnailsDir()
	ownerKey := "group_" + strconv.Itoa(groupID)
	return filepath.Join(ThumbnailShardDir(thumbDir, ownerKey), GroupCoverCacheName(groupID))
}

// SeriesCoverCachePath returns the canonical two-level sharded cache path for a series cover.
func SeriesCoverCachePath(seriesID string) string {
	thumbDir := config.GetThumbnailsDir()
	ownerKey := "series_" + seriesID
	return filepath.Join(ThumbnailShardDir(thumbDir, ownerKey), SeriesCoverCacheName(seriesID))
}

// EnsureThumbnailParentDir creates the sharded parent directory for a thumbnail cache file.
func EnsureThumbnailParentDir(cachePath string) error {
	return os.MkdirAll(filepath.Dir(cachePath), 0755)
}

func resolveOrMigrateThumbnailPath(thumbDir, ownerKey, cacheName string) (string, os.FileInfo, bool) {
	shardedPath := filepath.Join(ThumbnailShardDir(thumbDir, ownerKey), cacheName)
	if info, err := os.Stat(shardedPath); err == nil && !info.IsDir() && info.Size() > 0 {
		return shardedPath, info, true
	}

	legacyPath := filepath.Join(thumbDir, cacheName)
	info, err := os.Stat(legacyPath)
	if err != nil || info.IsDir() || info.Size() == 0 {
		// Another goroutine may have atomically renamed legacyPath -> shardedPath
		// between our first os.Stat(shardedPath) and os.Stat(legacyPath).
		if migratedInfo, statErr := os.Stat(shardedPath); statErr == nil && !migratedInfo.IsDir() && migratedInfo.Size() > 0 {
			return shardedPath, migratedInfo, true
		}
		return shardedPath, nil, false
	}

	// Best-effort atomic lazy migration from legacy flat layout into the sharded bucket.
	if mkErr := os.MkdirAll(filepath.Dir(shardedPath), 0755); mkErr == nil {
		if renameErr := os.Rename(legacyPath, shardedPath); renameErr == nil {
			if migratedInfo, statErr := os.Stat(shardedPath); statErr == nil && !migratedInfo.IsDir() && migratedInfo.Size() > 0 {
				return shardedPath, migratedInfo, true
			}
			return shardedPath, info, true
		}
	}

	// Re-check shardedPath in case another goroutine finished migrating concurrently.
	if migratedInfo, statErr := os.Stat(shardedPath); statErr == nil && !migratedInfo.IsDir() && migratedInfo.Size() > 0 {
		return shardedPath, migratedInfo, true
	}
	if legacyInfo, statErr := os.Stat(legacyPath); statErr == nil && !legacyInfo.IsDir() && legacyInfo.Size() > 0 {
		return legacyPath, legacyInfo, true
	}
	return shardedPath, nil, false
}

func statThumbnailPath(thumbDir, ownerKey, cacheName string) (os.FileInfo, bool) {
	shardedPath := filepath.Join(ThumbnailShardDir(thumbDir, ownerKey), cacheName)
	if info, err := os.Stat(shardedPath); err == nil && !info.IsDir() && info.Size() > 0 {
		return info, true
	}
	legacyPath := filepath.Join(thumbDir, cacheName)
	if info, err := os.Stat(legacyPath); err == nil && !info.IsDir() && info.Size() > 0 {
		return info, true
	}
	// Re-check shardedPath in case a concurrent Resolve* call migrated legacyPath -> shardedPath
	// between the two stats above.
	if info, err := os.Stat(shardedPath); err == nil && !info.IsDir() && info.Size() > 0 {
		return info, true
	}
	return nil, false
}

// StatThumbnailCache checks whether a cached comic thumbnail exists in either the
// sharded directory or the legacy flat layout WITHOUT mutating the filesystem
// (safe for read-only listing/export/preview/stats paths).
func StatThumbnailCache(comicID string) (os.FileInfo, bool) {
	return statThumbnailPath(config.GetThumbnailsDir(), comicID, ThumbnailCacheName(comicID))
}

// StatGroupCoverCache checks whether a cached group cover exists WITHOUT mutating the filesystem.
func StatGroupCoverCache(groupID int) (os.FileInfo, bool) {
	ownerKey := "group_" + strconv.Itoa(groupID)
	return statThumbnailPath(config.GetThumbnailsDir(), ownerKey, GroupCoverCacheName(groupID))
}

// StatSeriesCoverCache checks whether a cached series cover exists WITHOUT mutating the filesystem.
func StatSeriesCoverCache(seriesID string) (os.FileInfo, bool) {
	ownerKey := "series_" + seriesID
	return statThumbnailPath(config.GetThumbnailsDir(), ownerKey, SeriesCoverCacheName(seriesID))
}

// HasThumbnailCache checks whether a cached comic thumbnail exists in either the
// sharded directory or the legacy flat layout WITHOUT mutating the filesystem
// (safe for read-only stats/preview endpoints and pre-deletion checks).
func HasThumbnailCache(comicID string) bool {
	_, ok := StatThumbnailCache(comicID)
	return ok
}

// ResolveThumbnailCachePath locates an existing cached comic thumbnail in either the
// sharded directory or the legacy flat layout (lazily migrating legacy files on hit).
func ResolveThumbnailCachePath(comicID string) (string, os.FileInfo, bool) {
	return resolveOrMigrateThumbnailPath(config.GetThumbnailsDir(), comicID, ThumbnailCacheName(comicID))
}

// ResolveGroupCoverCachePath locates an existing cached group cover (sharded or legacy flat).
func ResolveGroupCoverCachePath(groupID int) (string, os.FileInfo, bool) {
	ownerKey := "group_" + strconv.Itoa(groupID)
	return resolveOrMigrateThumbnailPath(config.GetThumbnailsDir(), ownerKey, GroupCoverCacheName(groupID))
}

// ResolveSeriesCoverCachePath locates an existing cached series cover (sharded or legacy flat).
func ResolveSeriesCoverCachePath(seriesID string) (string, os.FileInfo, bool) {
	ownerKey := "series_" + seriesID
	return resolveOrMigrateThumbnailPath(config.GetThumbnailsDir(), ownerKey, SeriesCoverCacheName(seriesID))
}

// deleteThumbnailVariants removes matching cached cover variants ONLY within the
// owner's single sharded bucket (~15 files even at 1M books) plus exact legacy flat
// filenames — never calling os.ReadDir on the root thumbnails directory.
func deleteThumbnailVariants(thumbDir, ownerKey, prefix, keepName, currentFlatName string, removeUnversionedFlat bool) int {
	removed := 0

	if removeUnversionedFlat && ownerKey != "" {
		if err := os.Remove(filepath.Join(thumbDir, ownerKey+".webp")); err == nil {
			removed++
		}
	}
	if currentFlatName != "" && currentFlatName != keepName {
		if err := os.Remove(filepath.Join(thumbDir, currentFlatName)); err == nil {
			removed++
		}
	}

	shardDir := ThumbnailShardDir(thumbDir, ownerKey)
	entries, err := os.ReadDir(shardDir)
	if err != nil {
		return removed
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == keepName {
			continue
		}
		if name == ownerKey+".webp" || strings.HasPrefix(name, prefix) {
			if os.Remove(filepath.Join(shardDir, name)) == nil {
				removed++
			}
		}
	}
	return removed
}

func moveSingleThumbnailFile(sourcePath, targetPath string) {
	if _, err := os.Stat(sourcePath); err != nil {
		return
	}
	if _, err := os.Stat(targetPath); err == nil {
		_ = os.Remove(sourcePath)
		return
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return
	}
	if err := os.Rename(sourcePath, targetPath); err != nil {
		if data, readErr := os.ReadFile(sourcePath); readErr == nil {
			if writeErr := os.WriteFile(targetPath, data, 0644); writeErr == nil {
				_ = os.Remove(sourcePath)
			}
		}
	}
}
