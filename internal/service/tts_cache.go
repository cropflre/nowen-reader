package service

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/config"
)

// ============================================================
// TTS 音频磁盘 LRU 缓存：DATA_DIR/tts/<key 前 2 位>/<key>.<ext>
//
// - key 为内容寻址（见 ttsSpec.key），跨接口、跨章节复用。
// - 原子写入（临时文件 + rename），读者永远看不到半截文件。
// - 访问时间保存在内存，并节流写回文件 mtime，重启后据此重建 LRU 顺序。
// - 超出上限时一次性淘汰到上限的 90%，避免每次写入都排序。
// ============================================================

var ttsCacheFilePattern = regexp.MustCompile(`^([0-9a-f]{32})\.([a-z0-9]{2,5})$`)

const ttsCacheTouchInterval = 10 * time.Minute

type ttsCacheItem struct {
	path       string
	size       int64
	lastAccess time.Time
	touchedAt  time.Time
}

type ttsDiskCache struct {
	dir      string
	maxBytes int64

	mu     sync.Mutex
	loaded bool
	items  map[string]*ttsCacheItem
	total  int64
}

// TTSCacheStats 缓存统计。
type TTSCacheStats struct {
	Entries  int   `json:"entries"`
	Bytes    int64 `json:"bytes"`
	MaxBytes int64 `json:"maxBytes"`
}

func newTTSDiskCache(dir string, maxBytes int64) *ttsDiskCache {
	return &ttsDiskCache{dir: dir, maxBytes: maxBytes, items: map[string]*ttsCacheItem{}}
}

var ttsCacheState struct {
	mu    sync.Mutex
	cache *ttsDiskCache
}

func ttsCacheDir() string { return filepath.Join(config.DataDir(), "tts") }

// getTTSCache 返回当前 DATA_DIR 对应的缓存实例，并同步配置中的容量上限。
func getTTSCache(maxBytes int64) *ttsDiskCache {
	dir := ttsCacheDir()
	ttsCacheState.mu.Lock()
	defer ttsCacheState.mu.Unlock()
	if ttsCacheState.cache == nil || ttsCacheState.cache.dir != dir {
		ttsCacheState.cache = newTTSDiskCache(dir, maxBytes)
	}
	c := ttsCacheState.cache
	c.setMaxBytes(maxBytes)
	return c
}

func (c *ttsDiskCache) pathFor(key, ext string) string {
	return filepath.Join(c.dir, key[:2], key+"."+ext)
}

func (c *ttsDiskCache) ensureLoadedLocked() {
	if c.loaded {
		return
	}
	c.loaded = true
	_ = filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != c.dir && filepath.Dir(path) != c.dir {
				return filepath.SkipDir
			}
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		name := d.Name()
		if filepath.Ext(name) == ".tmp" {
			if time.Since(info.ModTime()) > time.Hour {
				_ = os.Remove(path)
			}
			return nil
		}
		m := ttsCacheFilePattern.FindStringSubmatch(name)
		if m == nil || filepath.Base(filepath.Dir(path)) != m[1][:2] {
			return nil
		}
		c.items[m[1]] = &ttsCacheItem{path: path, size: info.Size(), lastAccess: info.ModTime(), touchedAt: info.ModTime()}
		c.total += info.Size()
		return nil
	})
	c.evictLocked("")
}

// Has 只判断是否存在，不更新访问时间（用于清单里的 cached 标记）。
func (c *ttsDiskCache) Has(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureLoadedLocked()
	_, ok := c.items[key]
	return ok
}

// Get 命中时返回文件路径与大小，并刷新 LRU 顺序。
func (c *ttsDiskCache) Get(key string) (string, int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureLoadedLocked()
	item, ok := c.items[key]
	if !ok {
		return "", 0, false
	}
	if _, err := os.Stat(item.path); err != nil {
		// 被外部删除：同步索引。
		c.total -= item.size
		delete(c.items, key)
		return "", 0, false
	}
	now := time.Now()
	item.lastAccess = now
	if now.Sub(item.touchedAt) > ttsCacheTouchInterval {
		item.touchedAt = now
		_ = os.Chtimes(item.path, now, now)
	}
	return item.path, item.size, true
}

// Put 原子写入音频并按需淘汰最久未访问的条目。
func (c *ttsDiskCache) Put(key, ext string, data []byte) (string, error) {
	path := c.pathFor(key, ext)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), key+"-*.tmp")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return "", err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureLoadedLocked()
	if old, ok := c.items[key]; ok {
		c.total -= old.size
		if old.path != path {
			_ = os.Remove(old.path)
		}
	}
	now := time.Now()
	c.items[key] = &ttsCacheItem{path: path, size: int64(len(data)), lastAccess: now, touchedAt: now}
	c.total += int64(len(data))
	c.evictLocked(key)
	return path, nil
}

func (c *ttsDiskCache) setMaxBytes(maxBytes int64) {
	if maxBytes <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.maxBytes == maxBytes {
		return
	}
	c.maxBytes = maxBytes
	if c.loaded {
		c.evictLocked("")
	}
}

// evictLocked 超过上限时按最久未访问淘汰到 90%，keep 为刚写入、不可淘汰的 key。
func (c *ttsDiskCache) evictLocked(keep string) {
	if c.maxBytes <= 0 || c.total <= c.maxBytes {
		return
	}
	type candidate struct {
		key  string
		item *ttsCacheItem
	}
	candidates := make([]candidate, 0, len(c.items))
	for k, item := range c.items {
		if k != keep {
			candidates = append(candidates, candidate{k, item})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].item.lastAccess.Before(candidates[j].item.lastAccess)
	})
	target := c.maxBytes * 9 / 10
	for _, cand := range candidates {
		if c.total <= target {
			break
		}
		_ = os.Remove(cand.item.path)
		c.total -= cand.item.size
		delete(c.items, cand.key)
	}
}

func (c *ttsDiskCache) Stats() TTSCacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensureLoadedLocked()
	return TTSCacheStats{Entries: len(c.items), Bytes: c.total, MaxBytes: c.maxBytes}
}

// Clear 删除全部缓存音频。
func (c *ttsDiskCache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = map[string]*ttsCacheItem{}
	c.total = 0
	c.loaded = true
	return os.RemoveAll(c.dir)
}
