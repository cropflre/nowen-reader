package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

type trackingTestReader struct {
	name       string
	closed     atomic.Bool
	closeCount atomic.Int32
}

func (r *trackingTestReader) ListEntries() []archive.Entry {
	return []archive.Entry{{Name: "page1.txt"}}
}

func (r *trackingTestReader) ExtractEntry(entryName string) ([]byte, error) {
	if r.closed.Load() {
		return nil, fmt.Errorf("use after close on reader %s", r.name)
	}
	return []byte("ok:" + r.name + ":" + entryName), nil
}

func (r *trackingTestReader) Close() {
	r.closed.Store(true)
	r.closeCount.Add(1)
}

func TestAcquirePooledReaderDeferredCloseOnEvictionAndInvalidation(t *testing.T) {
	InvalidateReaderPool()

	origMax := readerPoolMax
	origOpen := openPooledArchiveReader
	readerPoolMax = 2
	t.Cleanup(func() {
		InvalidateReaderPool()
		readerPoolMax = origMax
		openPooledArchiveReader = origOpen
	})

	var mu sync.Mutex
	created := make(map[string][]*trackingTestReader)
	openPooledArchiveReader = func(fp string) (archive.Reader, error) {
		r := &trackingTestReader{name: filepath.Base(fp)}
		mu.Lock()
		created[fp] = append(created[fp], r)
		mu.Unlock()
		return r, nil
	}

	dir := t.TempDir()
	fpA := filepath.Join(dir, "a.cbz")
	fpB := filepath.Join(dir, "b.cbz")
	fpC := filepath.Join(dir, "c.cbz")
	for _, fp := range []string{fpA, fpB, fpC} {
		if err := os.WriteFile(fp, []byte("payload-"+filepath.Base(fp)), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Acquire A and hold it while opening B and C to force LRU eviction of A.
	rA, releaseA, err := acquirePooledReader(fpA)
	if err != nil {
		t.Fatalf("acquire A: %v", err)
	}
	time.Sleep(2 * time.Millisecond)

	_, releaseB, err := acquirePooledReader(fpB)
	if err != nil {
		t.Fatalf("acquire B: %v", err)
	}
	releaseB()
	time.Sleep(2 * time.Millisecond)

	_, releaseC, err := acquirePooledReader(fpC)
	if err != nil {
		t.Fatalf("acquire C: %v", err)
	}
	releaseC()

	trackA := rA.(*trackingTestReader)
	if trackA.closed.Load() {
		t.Fatal("evicted reader A was closed while caller still held a reference")
	}
	if _, err := rA.ExtractEntry("page1.txt"); err != nil {
		t.Fatalf("ExtractEntry on evicted-but-held reader A failed: %v", err)
	}

	// Double-release must be idempotent and close A exactly once.
	releaseA()
	releaseA()
	if !trackA.closed.Load() || trackA.closeCount.Load() != 1 {
		t.Fatalf("expected reader A closed once after release, got closed=%v count=%d", trackA.closed.Load(), trackA.closeCount.Load())
	}

	// Stale signature replacement while held must defer close until release.
	rC1, releaseC1, err := acquirePooledReader(fpC)
	if err != nil {
		t.Fatalf("acquire C1: %v", err)
	}
	infoC, err := os.Stat(fpC)
	if err != nil {
		t.Fatal(err)
	}
	newMod := infoC.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(fpC, newMod, newMod); err != nil {
		t.Fatal(err)
	}

	rC2, releaseC2, err := acquirePooledReader(fpC)
	if err != nil {
		t.Fatalf("acquire C2 after mtime change: %v", err)
	}
	if rC1 == rC2 {
		t.Fatal("expected new reader instance after mtime change")
	}
	trackC1 := rC1.(*trackingTestReader)
	if trackC1.closed.Load() {
		t.Fatal("stale reader C1 was closed before its caller released it")
	}
	releaseC1()
	if !trackC1.closed.Load() || trackC1.closeCount.Load() != 1 {
		t.Fatalf("expected stale reader C1 closed once after release, got count=%d", trackC1.closeCount.Load())
	}

	// InvalidateReaderPool while C2 is held must also defer close until releaseC2.
	InvalidateReaderPool()
	trackC2 := rC2.(*trackingTestReader)
	if trackC2.closed.Load() {
		t.Fatal("reader C2 was closed during InvalidateReaderPool while still held")
	}
	releaseC2()
	if !trackC2.closed.Load() || trackC2.closeCount.Load() != 1 {
		t.Fatalf("expected reader C2 closed once after release, got count=%d", trackC2.closeCount.Load())
	}
}

func TestAcquirePooledReaderConcurrentEvictionRace(t *testing.T) {
	InvalidateReaderPool()

	origMax := readerPoolMax
	readerPoolMax = 4
	t.Cleanup(func() {
		InvalidateReaderPool()
		readerPoolMax = origMax
	})

	dir := t.TempDir()
	const fileCount = 12
	files := make([]string, fileCount)
	for i := 0; i < fileCount; i++ {
		fp := filepath.Join(dir, fmt.Sprintf("book-%02d.cbz", i))
		writeZipArchive(t, fp, map[string]string{
			"001.jpg": fmt.Sprintf("image-bytes-%02d", i),
			"002.jpg": fmt.Sprintf("second-page-%02d", i),
		})
		files[i] = fp
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 64)
	stopInvalidator := make(chan struct{})

	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(3 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopInvalidator:
				return
			case <-ticker.C:
				InvalidateReaderPool()
				cleanExpiredReaders()
			}
		}
	}()

	const workers = 20
	const iterations = 25
	var workerWG sync.WaitGroup
	for w := 0; w < workers; w++ {
		workerWG.Add(1)
		go func(workerID int) {
			defer workerWG.Done()
			for iter := 0; iter < iterations; iter++ {
				idx := (workerID + iter) % fileCount
				fp := files[idx]
				reader, release, err := acquirePooledReader(fp)
				if err != nil {
					select {
					case errCh <- fmt.Errorf("worker %d acquire %s: %w", workerID, fp, err):
					default:
					}
					return
				}
				data, err := reader.ExtractEntry("001.jpg")
				release()
				if err != nil {
					select {
					case errCh <- fmt.Errorf("worker %d extract %s: %w", workerID, fp, err):
					default:
					}
					return
				}
				expected := fmt.Sprintf("image-bytes-%02d", idx)
				if string(data) != expected {
					select {
					case errCh <- fmt.Errorf("worker %d got %q, want %q", workerID, string(data), expected):
					default:
					}
					return
				}
			}
		}(w)
	}

	workerWG.Wait()
	close(stopInvalidator)
	wg.Wait()

	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func TestGetChapterContentCacheHitAndPageListCacheBound(t *testing.T) {
	dir := setupServiceTestDB(t)
	t.Setenv("DATA_DIR", filepath.Join(dir, "data"))

	libDir := filepath.Join(dir, "novels")
	if err := os.MkdirAll(libDir, 0755); err != nil {
		t.Fatal(err)
	}
	lib := &model.Library{
		ID:            "chapter-cache-lib",
		Name:          "Novels",
		Type:          "novel",
		RootPath:      libDir,
		Enabled:       true,
		DefaultAccess: "public",
		ScanEnabled:   false,
	}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}

	novelPath := filepath.Join(libDir, "cache-hit.txt")
	novelBody := strings.Join([]string{
		"第一章 初遇",
		"风起于青萍之末，故事由此展开。",
		"",
		"第二章 决战",
		"星河倒悬，长剑出鞘。",
	}, "\n")
	if err := os.WriteFile(novelPath, []byte(novelBody), 0644); err != nil {
		t.Fatal(err)
	}

	comicID := "novel-cache-hit-1"
	if _, err := store.DB().Exec(`
		INSERT INTO "Comic" ("id", "filename", "title", "type", "libraryId", "relativePath", "fileSize")
		VALUES (?, ?, ?, 'novel', ?, ?, ?)
	`, comicID, "cache-hit.txt", "Cache Hit Novel", lib.ID, "cache-hit.txt", int64(len(novelBody))); err != nil {
		t.Fatal(err)
	}

	pages, err := GetComicPagesEx(comicID)
	if err != nil {
		t.Fatalf("GetComicPagesEx failed: %v", err)
	}
	if !pages.IsNovel || len(pages.ChapterTitles) < 2 {
		t.Fatalf("expected novel with >=2 chapters, got isNovel=%v titles=%v", pages.IsNovel, pages.ChapterTitles)
	}

	stat, err := os.Stat(novelPath)
	if err != nil {
		t.Fatal(err)
	}

	// Verify entry is keyed directly by comicID with matching fileSize & modTimeNano,
	// then overwrite cached title with a sentinel to prove GetChapterContent hits cache.
	const sentinelTitle = "Cached Sentinel Chapter 1"
	pageListCacheMu.Lock()
	entry, ok := pageListCache[comicID]
	if !ok {
		pageListCacheMu.Unlock()
		t.Fatalf("expected pageListCache[%q] to be populated", comicID)
	}
	if entry.fileSize != stat.Size() || entry.modTimeNano != stat.ModTime().UnixNano() {
		pageListCacheMu.Unlock()
		t.Fatalf("cache stat mismatch: got (%d,%d), want (%d,%d)", entry.fileSize, entry.modTimeNano, stat.Size(), stat.ModTime().UnixNano())
	}
	entry.chapterTitles = append([]string(nil), entry.chapterTitles...)
	entry.chapterTitles[0] = sentinelTitle
	pageListCacheMu.Unlock()

	ch, err := GetChapterContent(comicID, 0)
	if err != nil {
		t.Fatalf("GetChapterContent failed: %v", err)
	}
	if ch.Title != sentinelTitle {
		t.Fatalf("expected GetChapterContent to hit pageListCache and return %q, got %q", sentinelTitle, ch.Title)
	}

	// Changing mtime must invalidate the cached title lookup so stale titles are not returned.
	bumped := stat.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(novelPath, bumped, bumped); err != nil {
		t.Fatal(err)
	}
	chFresh, err := GetChapterContent(comicID, 0)
	if err != nil {
		t.Fatalf("GetChapterContent after mtime change failed: %v", err)
	}
	if chFresh.Title == sentinelTitle {
		t.Fatalf("expected stale cache entry to be bypassed after mtime change, still got %q", chFresh.Title)
	}
	if !strings.Contains(chFresh.Title, "第一章") {
		t.Fatalf("expected fresh chapter title containing 第一章, got %q", chFresh.Title)
	}

	// Verify bounded pageListCache evicts oldest entry on overflow.
	origMax := pageListCacheMax
	pageListCacheMax = 3
	t.Cleanup(func() {
		pageListCacheMax = origMax
		invalidatePageListCache()
	})
	invalidatePageListCache()

	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("bound-novel-%d", i)
		fn := fmt.Sprintf("bound-%d.txt", i)
		fp := filepath.Join(libDir, fn)
		body := fmt.Sprintf("第一章 卷%d\n正文内容%d\n", i, i)
		if err := os.WriteFile(fp, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := store.DB().Exec(`
			INSERT INTO "Comic" ("id", "filename", "title", "type", "libraryId", "relativePath", "fileSize")
			VALUES (?, ?, ?, 'novel', ?, ?, ?)
		`, id, fn, id, lib.ID, fn, int64(len(body))); err != nil {
			t.Fatal(err)
		}
		if _, err := GetComicPagesEx(id); err != nil {
			t.Fatalf("GetComicPagesEx(%s): %v", id, err)
		}
		time.Sleep(2 * time.Millisecond)
	}

	pageListCacheMu.RLock()
	cacheLen := len(pageListCache)
	_, hasOldest := pageListCache["bound-novel-0"]
	_, hasNewest := pageListCache["bound-novel-4"]
	pageListCacheMu.RUnlock()

	if cacheLen != 3 {
		t.Fatalf("expected pageListCache len=3, got %d", cacheLen)
	}
	if hasOldest {
		t.Fatal("expected oldest entry bound-novel-0 to be evicted")
	}
	if !hasNewest {
		t.Fatal("expected newest entry bound-novel-4 to remain cached")
	}
}
