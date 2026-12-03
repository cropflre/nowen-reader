package service

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func TestSyncLibraryIncrementalDirSnapshotSkip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "inc-scan.db")
	if err := store.InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	if err := store.RunMigrations(); err != nil {
		t.Fatalf("RunMigrations failed: %v", err)
	}
	t.Cleanup(func() { store.CloseDB() })

	root := t.TempDir()
	dirA := filepath.Join(root, "SeriesA")
	dirB := filepath.Join(root, "SeriesB")
	if err := os.MkdirAll(dirA, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "ch01.cbz"), []byte("zip1"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "ch01.cbz"), []byte("zip2"), 0644); err != nil {
		t.Fatal(err)
	}

	lib := &model.Library{
		ID:            "lib-inc",
		Name:          "Incremental Lib",
		Type:          "comic",
		RootPath:      root,
		Enabled:       true,
		DefaultAccess: "public",
		ScanEnabled:   true,
	}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}

	t.Setenv("NOWEN_INCREMENTAL_DIR_SCAN", "1")

	// Scan 1: indexes both leaf directories and persists LibraryDirSnapshot rows.
	added, removed, err := SyncLibraryByID(lib.ID)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}
	if added != 2 || removed != 0 {
		t.Fatalf("first sync = (%d, %d), want (2, 0)", added, removed)
	}

	snaps, err := store.LoadLibraryDirSnapshots(lib.ID)
	if err != nil {
		t.Fatalf("LoadLibraryDirSnapshots failed: %v", err)
	}
	if len(snaps) < 3 {
		t.Fatalf("expected root + 2 leaf dir snapshots, got %+v", snaps)
	}
	if snaps["SeriesA"].HasSubdirs || snaps["SeriesB"].HasSubdirs {
		t.Fatalf("expected SeriesA and SeriesB to be recorded as leaf dirs: %+v", snaps)
	}

	// Scan 2 (no changes): both leaf dirs skipped cleanly; ZERO records mistakenly removed!
	added, removed, err = SyncLibraryByID(lib.ID)
	if err != nil {
		t.Fatalf("second sync failed: %v", err)
	}
	if added != 0 || removed != 0 {
		t.Fatalf("second sync = (%d, %d), want (0, 0)", added, removed)
	}

	// Add a file to SeriesB and explicitly bump its mtime so coarse-timestamp filesystems
	// always observe a changed directory mtime and re-walk SeriesB.
	if err := os.WriteFile(filepath.Join(dirB, "ch02.cbz"), []byte("zip3"), 0644); err != nil {
		t.Fatal(err)
	}
	bumped := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(dirB, bumped, bumped); err != nil {
		t.Fatal(err)
	}
	added, removed, err = SyncLibraryByID(lib.ID)
	if err != nil {
		t.Fatalf("third sync failed: %v", err)
	}
	if added != 1 || removed != 0 {
		t.Fatalf("third sync = (%d, %d), want (1, 0)", added, removed)
	}

	existing, err := store.GetComicIDsByLibraryID(lib.ID)
	if err != nil || len(existing) != 3 {
		t.Fatalf("expected 3 total comics preserved, err=%v count=%d", err, len(existing))
	}

	// Updating library settings or resetting scanner snapshots must clear LibraryDirSnapshot.
	if err := store.UpdateLibrary(lib); err != nil {
		t.Fatalf("UpdateLibrary failed: %v", err)
	}
	afterUpdate, err := store.LoadLibraryDirSnapshots(lib.ID)
	if err != nil || len(afterUpdate) != 0 {
		t.Fatalf("expected 0 snapshots after UpdateLibrary, err=%v len=%d", err, len(afterUpdate))
	}

	// Re-sync to repopulate snapshots, then verify ResetScannerDirectorySnapshot clears them.
	if _, _, err := SyncLibraryByID(lib.ID); err != nil {
		t.Fatalf("re-sync failed: %v", err)
	}
	ResetScannerDirectorySnapshot()
	afterReset, err := store.LoadLibraryDirSnapshots(lib.ID)
	if err != nil || len(afterReset) != 0 {
		t.Fatalf("expected 0 snapshots after ResetScannerDirectorySnapshot, err=%v len=%d", err, len(afterReset))
	}
}
