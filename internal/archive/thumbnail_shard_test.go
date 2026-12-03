package archive

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nowen-reader/nowen-reader/internal/config"
)

func TestThumbnailShardedPathsDeterministicAndBounded(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	thumbDir := config.GetThumbnailsDir()

	p1 := ThumbnailCachePath("comic-abc123")
	p2 := ThumbnailCachePath("comic-abc123")
	if p1 != p2 {
		t.Fatalf("expected deterministic path, got %q vs %q", p1, p2)
	}
	rel, err := filepath.Rel(thumbDir, p1)
	if err != nil {
		t.Fatalf("rel failed: %v", err)
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 3 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		t.Fatalf("expected 2-level hex shard <aa>/<bb>/<file>, got %q", rel)
	}

	gp := GroupCoverCachePath(42)
	gRel, _ := filepath.Rel(thumbDir, gp)
	gParts := strings.Split(filepath.ToSlash(gRel), "/")
	if len(gParts) != 3 || gParts[2] != GroupCoverCacheName(42) {
		t.Fatalf("unexpected group cover shard path: %q", gRel)
	}

	sp := SeriesCoverCachePath("series-xyz")
	sRel, _ := filepath.Rel(thumbDir, sp)
	sParts := strings.Split(filepath.ToSlash(sRel), "/")
	if len(sParts) != 3 || sParts[2] != SeriesCoverCacheName("series-xyz") {
		t.Fatalf("unexpected series cover shard path: %q", sRel)
	}
}

func TestThumbnailLegacyFallbackAndLazyMigration(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	thumbDir := config.GetThumbnailsDir()
	if err := os.MkdirAll(thumbDir, 0755); err != nil {
		t.Fatal(err)
	}

	comicID := "legacycomic01"
	cacheName := ThumbnailCacheName(comicID)
	legacyPath := filepath.Join(thumbDir, cacheName)
	payload := []byte("fake-webp-data")
	if err := os.WriteFile(legacyPath, payload, 0644); err != nil {
		t.Fatalf("write legacy thumbnail: %v", err)
	}

	// Read-only existence probe must detect legacy flat cache without migrating or creating shard dirs.
	if !HasThumbnailCache(comicID) {
		t.Fatal("expected HasThumbnailCache to detect legacy thumbnail")
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("expected HasThumbnailCache not to move legacy thumbnail: %v", err)
	}
	if _, err := os.Stat(ThumbnailShardDir(thumbDir, comicID)); !os.IsNotExist(err) {
		t.Fatalf("expected HasThumbnailCache not to create shard dir, stat err=%v", err)
	}

	resolved, info, ok := ResolveThumbnailCachePath(comicID)
	if !ok || info == nil {
		t.Fatal("expected legacy thumbnail to resolve")
	}
	expectedSharded := ThumbnailCachePath(comicID)
	if resolved != expectedSharded {
		t.Fatalf("expected lazy-migrated sharded path %q, got %q", expectedSharded, resolved)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy flat file to be moved, stat err=%v", err)
	}
	gotData, err := os.ReadFile(expectedSharded)
	if err != nil || string(gotData) != string(payload) {
		t.Fatalf("unexpected migrated content: err=%v data=%q", err, string(gotData))
	}
}

func TestThumbnailConcurrentLazyMigrationNoENOENT(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	thumbDir := config.GetThumbnailsDir()
	if err := os.MkdirAll(thumbDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Hammer multiple distinct legacy files concurrently with both ResolveThumbnailCachePath
	// and read-only StatThumbnailCache/HasThumbnailCache to catch any sharded/legacy TOCTOU window.
	const rounds = 20
	const workers = 16
	payload := []byte("concurrent-webp-payload")

	for round := 0; round < rounds; round++ {
		comicID := fmt.Sprintf("concurrent-legacy-thumb-%02d", round)
		legacyPath := filepath.Join(thumbDir, ThumbnailCacheName(comicID))
		if err := os.WriteFile(legacyPath, payload, 0644); err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		errCh := make(chan error, workers)
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-start
				if idx%4 == 0 {
					if !HasThumbnailCache(comicID) {
						errCh <- fmt.Errorf("round %d worker %d: HasThumbnailCache returned false during concurrent migration", round, idx)
						return
					}
				}
				resolved, info, ok := ResolveThumbnailCachePath(comicID)
				if !ok || info == nil {
					errCh <- fmt.Errorf("round %d worker %d: ResolveThumbnailCachePath failed", round, idx)
					return
				}
				data, err := os.ReadFile(resolved)
				if err != nil {
					errCh <- fmt.Errorf("round %d worker %d: ReadFile(%q) failed: %w", round, idx, resolved, err)
					return
				}
				if string(data) != string(payload) {
					errCh <- fmt.Errorf("round %d worker %d: unexpected payload %q", round, idx, string(data))
				}
			}(i)
		}
		close(start)
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatal(err)
		}
	}
}

func TestThumbnailSingleBucketClearAndMigrate(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	thumbDir := config.GetThumbnailsDir()
	if err := os.MkdirAll(thumbDir, 0755); err != nil {
		t.Fatal(err)
	}

	id1 := "comic-delete-me"
	id2 := "comic-keep-me"
	id3 := "comic-migrated"

	p1 := ThumbnailCachePath(id1)
	p2 := ThumbnailCachePath(id2)
	if err := EnsureThumbnailParentDir(p1); err != nil {
		t.Fatal(err)
	}
	if err := EnsureThumbnailParentDir(p2); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p1, []byte("one"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("two"), 0644); err != nil {
		t.Fatal(err)
	}
	// Also plant a legacy flat variant for id1
	legacy1 := filepath.Join(thumbDir, id1+".webp")
	if err := os.WriteFile(legacy1, []byte("legacy-one"), 0644); err != nil {
		t.Fatal(err)
	}

	ClearThumbnailCache(id1)
	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("expected sharded thumbnail for id1 to be removed")
	}
	if _, err := os.Stat(legacy1); !os.IsNotExist(err) {
		t.Fatalf("expected legacy thumbnail for id1 to be removed")
	}
	if _, err := os.Stat(p2); err != nil {
		t.Fatalf("expected sibling thumbnail id2 to remain untouched: %v", err)
	}

	// Migrate id2 -> id3
	MigrateThumbnailCache(id2, id3)
	if _, err := os.Stat(p2); !os.IsNotExist(err) {
		t.Fatalf("expected old id2 thumbnail to be moved")
	}
	p3 := ThumbnailCachePath(id3)
	data, err := os.ReadFile(p3)
	if err != nil || string(data) != "two" {
		t.Fatalf("expected migrated id3 thumbnail at %q, err=%v data=%q", p3, err, string(data))
	}

	// ClearThumbnailCacheCount should remove legacy flat cache without creating shard dirs.
	id4 := "comic-legacy-clear-count"
	legacy4 := filepath.Join(thumbDir, ThumbnailCacheName(id4))
	if err := os.WriteFile(legacy4, []byte("legacy-four"), 0644); err != nil {
		t.Fatal(err)
	}
	if removed := ClearThumbnailCacheCount(id4); removed != 1 {
		t.Fatalf("expected ClearThumbnailCacheCount to remove 1 file, got %d", removed)
	}
	if _, err := os.Stat(legacy4); !os.IsNotExist(err) {
		t.Fatalf("expected legacy4 to be removed, stat err=%v", err)
	}
	if _, err := os.Stat(ThumbnailShardDir(thumbDir, id4)); !os.IsNotExist(err) {
		t.Fatalf("expected ClearThumbnailCacheCount not to create shard dir, stat err=%v", err)
	}
}

func BenchmarkThumbnailShardResolveAndClear(b *testing.B) {
	// Compare legacy flat directory ReadDir scan vs 2-level sharded single-bucket scan on 5,000 files
	flatDir := b.TempDir()
	for i := 0; i < 5000; i++ {
		id := fmt.Sprintf("bench-comic-%06d", i)
		_ = os.WriteFile(filepath.Join(flatDir, id+"_400x560.webp"), []byte("x"), 0644)
	}

	b.Setenv("DATA_DIR", b.TempDir())
	for i := 0; i < 5000; i++ {
		id := fmt.Sprintf("bench-comic-%06d", i)
		p := ThumbnailCachePath(id)
		_ = EnsureThumbnailParentDir(p)
		_ = os.WriteFile(p, []byte("x"), 0644)
	}

	b.Run("Before_FlatDir_ReadDirClean_5k", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			prefix := fmt.Sprintf("bench-comic-%06d_", i%5000)
			entries, err := os.ReadDir(flatDir)
			if err != nil {
				b.Fatal(err)
			}
			for _, e := range entries {
				_ = strings.HasPrefix(e.Name(), prefix)
			}
		}
	})

	b.Run("After_ShardedBucket_Clean_5k", func(b *testing.B) {
		thumbDir := config.GetThumbnailsDir()
		for i := 0; i < b.N; i++ {
			id := fmt.Sprintf("bench-comic-%06d", i%5000)
			shardDir := ThumbnailShardDir(thumbDir, id)
			entries, err := os.ReadDir(shardDir)
			if err != nil {
				b.Fatal(err)
			}
			prefix := id + "_"
			for _, e := range entries {
				_ = strings.HasPrefix(e.Name(), prefix)
			}
		}
	})

	b.Run("After_Sharded_Resolve_5k", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			id := fmt.Sprintf("bench-comic-%06d", i%5000)
			if _, _, ok := ResolveThumbnailCachePath(id); !ok {
				b.Fatalf("expected hit for %s", id)
			}
		}
	})
}
