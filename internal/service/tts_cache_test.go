package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testCacheKey(name string) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:])[:32]
}

func TestTTSDiskCachePutGetHit(t *testing.T) {
	dir := t.TempDir()
	c := newTTSDiskCache(dir, 1<<20)
	key := testCacheKey("hello")

	if _, _, ok := c.Get(key); ok {
		t.Fatal("empty cache must miss")
	}
	path, err := c.Put(key, "mp3", []byte("ID3-audio"))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if want := filepath.Join(dir, key[:2], key+".mp3"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	got, size, ok := c.Get(key)
	if !ok || got != path || size != int64(len("ID3-audio")) {
		t.Fatalf("Get = %q %d %v", got, size, ok)
	}
	if data, _ := os.ReadFile(got); string(data) != "ID3-audio" {
		t.Fatalf("cached bytes = %q", data)
	}
	// 原子写入不留临时文件。
	if matches, _ := filepath.Glob(filepath.Join(dir, key[:2], "*.tmp")); len(matches) != 0 {
		t.Fatalf("leftover temp files: %v", matches)
	}
	// 覆盖写入同一 key 时统计不重复累加。
	if _, err := c.Put(key, "mp3", []byte("longer-audio-bytes")); err != nil {
		t.Fatal(err)
	}
	if st := c.Stats(); st.Entries != 1 || st.Bytes != int64(len("longer-audio-bytes")) {
		t.Fatalf("stats after overwrite = %+v", st)
	}
}

func TestTTSDiskCacheEvictsLeastRecentlyUsed(t *testing.T) {
	c := newTTSDiskCache(t.TempDir(), 1000)
	k1, k2, k3 := testCacheKey("one"), testCacheKey("two"), testCacheKey("three")
	payload := bytes.Repeat([]byte{'x'}, 400)
	for _, k := range []string{k1, k2} {
		if _, err := c.Put(k, "mp3", payload); err != nil {
			t.Fatal(err)
		}
	}
	// k1 较旧，但随后被访问，变为最近使用；k2 成为最久未用。
	c.mu.Lock()
	c.items[k1].lastAccess = time.Now().Add(-2 * time.Hour)
	c.items[k2].lastAccess = time.Now().Add(-1 * time.Hour)
	c.mu.Unlock()
	if _, _, ok := c.Get(k1); !ok {
		t.Fatal("k1 should hit")
	}
	k2Path := c.pathFor(k2, "mp3")

	if _, err := c.Put(k3, "mp3", payload); err != nil { // 1200 > 1000 → 淘汰到 900 以下
		t.Fatal(err)
	}
	if _, _, ok := c.Get(k2); ok {
		t.Fatal("least recently used entry should be evicted")
	}
	if _, err := os.Stat(k2Path); !os.IsNotExist(err) {
		t.Fatalf("evicted file should be deleted, stat err=%v", err)
	}
	for _, k := range []string{k1, k3} {
		if _, _, ok := c.Get(k); !ok {
			t.Fatalf("entry %s should survive", k[:6])
		}
	}
	if st := c.Stats(); st.Bytes != 800 || st.Entries != 2 {
		t.Fatalf("stats = %+v", st)
	}

	// 新写入的条目即使单个超过上限也不会被立刻淘汰。
	big := testCacheKey("big")
	if _, err := c.Put(big, "mp3", bytes.Repeat([]byte{'y'}, 1500)); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := c.Get(big); !ok {
		t.Fatal("the entry just written must be kept")
	}

	// 调低上限立即生效。
	c.setMaxBytes(100)
	if st := c.Stats(); st.Entries != 0 || st.Bytes != 0 {
		t.Fatalf("lowering the limit should evict down to it, got %+v", st)
	}
}

func TestTTSDiskCacheHasDoesNotTouchLRU(t *testing.T) {
	c := newTTSDiskCache(t.TempDir(), 1<<20)
	key := testCacheKey("has")
	if _, err := c.Put(key, "mp3", []byte("a")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-3 * time.Hour)
	c.mu.Lock()
	c.items[key].lastAccess = old
	c.mu.Unlock()

	if !c.Has(key) || c.Has(testCacheKey("missing")) {
		t.Fatal("Has reports wrong membership")
	}
	c.mu.Lock()
	touched := !c.items[key].lastAccess.Equal(old)
	c.mu.Unlock()
	if touched {
		t.Fatal("Has (used for manifest cached flags) must not refresh LRU order")
	}
	c.Get(key)
	c.mu.Lock()
	refreshed := c.items[key].lastAccess.After(old)
	c.mu.Unlock()
	if !refreshed {
		t.Fatal("Get must refresh LRU order")
	}
}

func TestTTSDiskCacheRebuildsIndexFromDisk(t *testing.T) {
	dir := t.TempDir()
	first := newTTSDiskCache(dir, 1<<20)
	kOld, kNew := testCacheKey("old"), testCacheKey("new")
	if _, err := first.Put(kOld, "mp3", []byte("old-audio")); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Put(kNew, "opus", []byte("new-audio")); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(first.pathFor(kOld, "mp3"), past, past); err != nil {
		t.Fatal(err)
	}

	// 噪声文件：错误目录、非法文件名、过期与新鲜的临时文件。
	strayDir := filepath.Join(dir, "zz")
	if err := os.MkdirAll(strayDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wrongBucket := filepath.Join(strayDir, kNew+".mp3")
	_ = os.WriteFile(wrongBucket, []byte("misplaced"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, kOld[:2], "notes.txt"), []byte("ignore me"), 0o644)
	staleTmp := filepath.Join(dir, kOld[:2], kOld+"-123.tmp")
	freshTmp := filepath.Join(dir, kOld[:2], kOld+"-456.tmp")
	_ = os.WriteFile(staleTmp, []byte("partial"), 0o644)
	_ = os.WriteFile(freshTmp, []byte("in-flight"), 0o644)
	if err := os.Chtimes(staleTmp, past, past); err != nil {
		t.Fatal(err)
	}

	// 模拟重启：新实例从磁盘重建索引。
	second := newTTSDiskCache(dir, 1<<20)
	if st := second.Stats(); st.Entries != 2 || st.Bytes != int64(len("old-audio")+len("new-audio")) {
		t.Fatalf("rebuilt stats = %+v", st)
	}
	if path, _, ok := second.Get(kNew); !ok || !strings.HasSuffix(path, kNew+".opus") {
		t.Fatalf("rebuilt Get = %q %v", path, ok)
	}
	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Fatal("stale temp files should be cleaned up on load")
	}
	if _, err := os.Stat(freshTmp); err != nil {
		t.Fatal("fresh temp files may belong to an in-flight write and must be kept")
	}

	// 重启后按文件 mtime 恢复 LRU：上限变小时先淘汰最旧的。
	third := newTTSDiskCache(dir, int64(len("new-audio")+2))
	if third.Has(kOld) || !third.Has(kNew) {
		t.Fatal("oldest entry (by mtime) should be evicted first after restart")
	}
}

func TestTTSDiskCacheExternalDeleteAndClear(t *testing.T) {
	dir := t.TempDir()
	c := newTTSDiskCache(dir, 1<<20)
	key := testCacheKey("gone")
	path, err := c.Put(key, "mp3", []byte("bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := c.Get(key); ok {
		t.Fatal("externally deleted file must be reported as a miss")
	}
	if st := c.Stats(); st.Entries != 0 || st.Bytes != 0 {
		t.Fatalf("index should drop the missing file, got %+v", st)
	}

	if _, err := c.Put(testCacheKey("a"), "mp3", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if st := c.Stats(); st.Entries != 0 {
		t.Fatalf("Clear left entries: %+v", st)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("Clear should remove the cache directory")
	}
	// 清空后仍可继续写入。
	if _, err := c.Put(testCacheKey("b"), "mp3", []byte("b")); err != nil {
		t.Fatalf("Put after Clear: %v", err)
	}
}

func TestGetTTSCacheFollowsDataDir(t *testing.T) {
	first := useTempDataDir(t)
	a := getTTSCache(1 << 20)
	if a.dir != filepath.Join(first, "tts") {
		t.Fatalf("cache dir = %q", a.dir)
	}
	if getTTSCache(2<<20) != a || a.maxBytes != 2<<20 {
		t.Fatal("same DATA_DIR should reuse the instance and update its limit")
	}
	second := t.TempDir()
	t.Setenv("DATA_DIR", second)
	if b := getTTSCache(1 << 20); b == a || b.dir != filepath.Join(second, "tts") {
		t.Fatal("a new DATA_DIR must get its own cache instance")
	}
}
