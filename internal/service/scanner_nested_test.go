package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func writeScanFixtures(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, name := range paths {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScannerNestedBooksBehindCoverImages(t *testing.T) {
	setupScannerTestDB(t)
	if err := store.RunMigrations(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	lib := &model.Library{ID: "nested", Name: "Nested", Type: "comic", RootPath: root, Enabled: true, ScanEnabled: true}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	writeScanFixtures(t, root, "分类/cover.jpg", "分类/back.png", "分类/漫画/01.jpg", "分类/漫画/02.jpg", "分类/漫画/附录/03.jpg")
	var books []string
	for _, ext := range []string{"ZIP", "cbZ", "CBR", "rar", "7z", "CB7", "Pdf", "TXT", "epub", "mobi", "AZW3", "HTML", "htm"} {
		books = append(books, "分类/作者/作品/"+ext+"."+ext)
	}
	writeScanFixtures(t, root, books...)
	want := len(books) + 1
	if added, removed := quickSync(); added != want || removed != 0 {
		t.Errorf("quick sync added=%d removed=%d, want %d, 0", added, removed, want)
	}
	t.Setenv("NOWEN_INCREMENTAL_DIR_SCAN", "1")
	for i := 0; i < 2; i++ {
		if added, removed, err := SyncLibraryByID(lib.ID); err != nil || added != 0 || removed != 0 {
			t.Fatalf("rescan %d: added=%d removed=%d err=%v", i, added, removed, err)
		}
	}
	snaps, err := store.LoadLibraryDirSnapshots(lib.ID)
	if err != nil || !snaps["分类"].HasSubdirs {
		t.Errorf("category was cached as a leaf: %+v err=%v", snaps, err)
	}
	var size int
	if err := store.DB().QueryRow(`SELECT "fileSize" FROM "Comic" WHERE "filename"='分类/漫画/'`).Scan(&size); err != nil || size != 12 {
		t.Errorf("image-only subtree should stay a single recursive comic: size=%d err=%v", size, err)
	}
	writeScanFixtures(t, root, "分类/作者/作品/新书.epub")
	if added, removed, err := SyncLibraryByID(lib.ID); err != nil || added != 1 || removed != 0 {
		t.Fatalf("incremental added=%d removed=%d err=%v", added, removed, err)
	}
}

func TestScannerComicShelfAndIndividualFiles(t *testing.T) {
	setupScannerTestDB(t)
	if err := store.RunMigrations(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	lib := &model.Library{ID: "shelf", Name: "Shelf", Type: "comic", RootPath: root, Enabled: true, ScanEnabled: true}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	writeScanFixtures(t, root, "漫画/甲/01.cbz", "漫画/乙/02.PDF", "漫画/丙/03.zip")
	if added, removed, err := SyncLibraryByID(lib.ID); err != nil || added != 3 || removed != 0 {
		t.Fatalf("added=%d removed=%d err=%v", added, removed, err)
	}
	if err := RebuildAllComicSeries(); err != nil {
		t.Fatal(err)
	}
	opts := store.ComicListOptions{SeriesView: true, Page: 1, PageSize: 24, FilterLibraryIDs: true, LibraryIDs: []string{lib.ID}}
	grouped, err := store.GetAllComics(opts)
	if err != nil || grouped.Total != 1 || len(grouped.Comics) != 1 {
		t.Fatalf("grouped shelf=%+v err=%v", grouped, err)
	}
	opts.SeriesView = false
	files, err := store.GetAllComics(opts)
	if err != nil || files.Total != 3 || len(files.Comics) != 3 {
		t.Fatalf("individual files=%+v err=%v", files, err)
	}
}

func TestQuickSyncStillIndexesAccessibleRoot(t *testing.T) {
	setupScannerTestDB(t)
	root := t.TempDir()
	lib := &model.Library{ID: "partial", Name: "Partial", Type: "novel", RootPath: root, RootPaths: []string{root, filepath.Join(t.TempDir(), "unmounted")}, Enabled: true, ScanEnabled: true}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	writeScanFixtures(t, root, "旧书.txt")
	if added, _, err := SyncLibraryByID(lib.ID); err != nil || added != 1 {
		t.Fatalf("added=%d err=%v", added, err)
	}
	if err := os.Remove(filepath.Join(root, "旧书.txt")); err != nil {
		t.Fatal(err)
	}
	writeScanFixtures(t, root, "新书.epub")
	if added, removed := quickSync(); added != 1 || removed != 0 {
		t.Fatalf("incomplete library should allow additions and suppress removals: added=%d removed=%d", added, removed)
	}
}

func TestScannerReplacesOldImageFolderOnlyAfterCompleteScan(t *testing.T) {
	setupScannerTestDB(t)
	if err := store.RunMigrations(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	lib := &model.Library{ID: "legacy", Name: "Legacy", Type: "comic", RootPath: root, Enabled: true, ScanEnabled: true}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	writeScanFixtures(t, root, "旧分类/front.jpg", "旧分类/back.jpg")
	if added, removed := quickSync(); added != 1 || removed != 0 {
		t.Fatalf("initial scan added=%d removed=%d", added, removed)
	}
	if err := os.Rename(root, root+"-offline"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Rename(root+"-offline", root) })
	ForceSyncComicsToDatabase()
	if ids, err := store.GetComicIDsByLibraryID(lib.ID); err != nil || len(ids) != 1 {
		t.Fatalf("lost folder while offline: ids=%v err=%v", ids, err)
	}
	if err := os.Rename(root+"-offline", root); err != nil {
		t.Fatal(err)
	}
	writeScanFixtures(t, root, "旧分类/作品/01.cbz", "旧分类/作品/02.cbz")
	if added, removed := quickSync(); added != 2 || removed != 1 {
		t.Fatalf("folder repair added=%d removed=%d", added, removed)
	}
	if _, err := os.Stat(filepath.Join(root, "旧分类/front.jpg")); err != nil {
		t.Fatal(err)
	}
}
