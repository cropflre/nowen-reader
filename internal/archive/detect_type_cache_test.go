package archive

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func writeTestZipFiles(t *testing.T, fp string, files map[string]string) {
	t.Helper()
	f, err := os.Create(fp)
	if err != nil {
		t.Fatalf("create zip %s: %v", fp, err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
}

func TestDetectTypeZipEpubCacheHitAndInvalidation(t *testing.T) {
	clearEpubZipCache()

	var inspectCalls atomic.Int64
	origInspect := epubZipInspect
	epubZipInspect = func(fp string) (bool, bool) {
		inspectCalls.Add(1)
		return origInspect(fp)
	}
	t.Cleanup(func() {
		epubZipInspect = origInspect
		clearEpubZipCache()
	})

	dir := t.TempDir()
	fp := filepath.Join(dir, "sample.cbz")
	writeTestZipFiles(t, fp, map[string]string{
		"001.jpg": "fake-jpeg-content",
	})

	// 1. First call inspects ZIP; repeated calls (including uncleaned path) hit cache.
	if got := DetectType(fp); got != TypeZip {
		t.Fatalf("first DetectType: got %q, want %q", got, TypeZip)
	}
	if got := DetectType(fp); got != TypeZip {
		t.Fatalf("second DetectType: got %q, want %q", got, TypeZip)
	}
	uncleaned := filepath.Dir(fp) + string(filepath.Separator) + "." + string(filepath.Separator) + filepath.Base(fp)
	if got := DetectType(uncleaned); got != TypeZip {
		t.Fatalf("uncleaned path DetectType: got %q, want %q", got, TypeZip)
	}
	if calls := inspectCalls.Load(); calls != 1 {
		t.Fatalf("expected 1 ZIP inspection across 3 DetectType calls, got %d", calls)
	}

	// 2. Changing mtime (same size) invalidates cache and re-inspects.
	info, err := os.Stat(fp)
	if err != nil {
		t.Fatal(err)
	}
	bumped := info.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(fp, bumped, bumped); err != nil {
		t.Fatal(err)
	}
	if got := DetectType(fp); got != TypeZip {
		t.Fatalf("DetectType after mtime bump: got %q, want %q", got, TypeZip)
	}
	if calls := inspectCalls.Load(); calls != 2 {
		t.Fatalf("expected cache invalidation on mtime change (2 inspections), got %d", calls)
	}

	// 3. Replacing the .cbz with an EPUB-structured ZIP (size/content change) invalidates cache and detects TypeEpub.
	writeTestZipFiles(t, fp, map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container version="1.0"></container>`,
		"OEBPS/ch1.xhtml":        `<html><body>hello</body></html>`,
	})
	if got := DetectType(fp); got != TypeEpub {
		t.Fatalf("DetectType after replacing with EPUB .cbz: got %q, want %q", got, TypeEpub)
	}
	if got := DetectType(fp); got != TypeEpub {
		t.Fatalf("cached EPUB .cbz DetectType: got %q, want %q", got, TypeEpub)
	}
	if calls := inspectCalls.Load(); calls != 3 {
		t.Fatalf("expected 3 inspections total (EPUB cached on repeat), got %d", calls)
	}

	// 4. Replacing back with a plain comic ZIP invalidates cache and returns TypeZip.
	writeTestZipFiles(t, fp, map[string]string{
		"001.jpg": "another-plain-comic-page-payload-with-different-size",
	})
	if got := DetectType(fp); got != TypeZip {
		t.Fatalf("DetectType after replacing back with comic .cbz: got %q, want %q", got, TypeZip)
	}
	if calls := inspectCalls.Load(); calls != 4 {
		t.Fatalf("expected 4 inspections total, got %d", calls)
	}
}

func TestDetectTypeZipEpubCacheBoundedAndConcurrent(t *testing.T) {
	clearEpubZipCache()

	origMax := epubZipCacheMax
	epubZipCacheMax = 4
	t.Cleanup(func() {
		epubZipCacheMax = origMax
		clearEpubZipCache()
	})

	dir := t.TempDir()
	const count = 10
	paths := make([]string, count)
	for i := 0; i < count; i++ {
		fp := filepath.Join(dir, fmt.Sprintf("item-%02d.cbz", i))
		if i%2 == 0 {
			writeTestZipFiles(t, fp, map[string]string{"001.jpg": fmt.Sprintf("img-%d", i)})
		} else {
			writeTestZipFiles(t, fp, map[string]string{"mimetype": "application/epub+zip"})
		}
		paths[i] = fp
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for iter := 0; iter < 20; iter++ {
				idx := (id + iter) % count
				got := DetectType(paths[idx])
				want := TypeZip
				if idx%2 == 1 {
					want = TypeEpub
				}
				if got != want {
					select {
					case errCh <- fmt.Errorf("DetectType(%s) = %q, want %q", paths[idx], got, want):
					default:
					}
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	epubZipCacheMu.RLock()
	size := len(epubZipCache)
	epubZipCacheMu.RUnlock()
	if size > 4 {
		t.Fatalf("expected epubZipCache bounded to <= 4 entries, got %d", size)
	}
}
