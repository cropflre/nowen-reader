package service

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

// Uncompressed PalmDOC text, a MOBI header and optional image records.
func writeScanMobi(t *testing.T, path, body string, images int) {
	t.Helper()
	header := make([]byte, 16+232)
	binary.BigEndian.PutUint16(header, 1)
	binary.BigEndian.PutUint32(header[4:], uint32(len(body)))
	binary.BigEndian.PutUint16(header[8:], 1)
	binary.BigEndian.PutUint16(header[10:], 4096)
	copy(header[16:], "MOBI")
	binary.BigEndian.PutUint32(header[20:], 232)
	binary.BigEndian.PutUint32(header[24:], 2)
	binary.BigEndian.PutUint32(header[28:], 65001)
	binary.BigEndian.PutUint32(header[36:], 6)
	binary.BigEndian.PutUint32(header[124:], 2)
	records := [][]byte{header, []byte(body)}
	for i := 0; i < images; i++ {
		records = append(records, []byte{0xff, 0xd8, 0xff, 0xe0, byte(i), 0xff, 0xd9})
	}
	data := make([]byte, 78+8*len(records)+2)
	copy(data[60:], "BOOKMOBI")
	binary.BigEndian.PutUint16(data[76:], uint16(len(records)))
	for i, record := range records {
		binary.BigEndian.PutUint32(data[78+8*i:], uint32(len(data)))
		data = append(data, record...)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func setupScanEbooks(t *testing.T, libType, mode string) *model.Library {
	t.Helper()
	t.Setenv("DATA_DIR", t.TempDir())
	old := config.GetSiteConfig()
	t.Cleanup(func() {
		_ = config.SaveSiteConfig(&old)
		InvalidateAllCaches()
	})
	if err := config.SaveSiteConfig(&config.SiteConfig{ScannerConfig: &config.ScannerConfig{EbookTypeAutoDetect: mode}}); err != nil {
		t.Fatal(err)
	}
	setupScannerTestDB(t)
	if err := store.RunMigrations(); err != nil {
		t.Fatal(err)
	}
	lib := &model.Library{ID: "ebooks", Name: "Books", Type: libType, RootPath: t.TempDir(), Enabled: true, ScanEnabled: true}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(lib.RootPath, "books")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	writeZipArchive(t, filepath.Join(dir, "Atlas.EPUB"), map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"content.opf":            `<package><manifest><item id="a" href="a.xhtml" media-type="application/xhtml+xml"/><item id="b" href="b.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/><itemref idref="b"/></spine></package>`,
		"a.xhtml":                `<html><body><p>First</p></body></html>`,
		"b.xhtml":                `<html><body><p>Second</p></body></html>`,
	})
	writeScanMobi(t, filepath.Join(dir, "Story.MoBi"), "<p>First</p><mbp:pagebreak/><p>Second</p>", 1)
	writeScanMobi(t, filepath.Join(dir, "Manga.mobi"), "<p>Pictures</p>"+strings.Repeat("<img recindex='1'/>", 5), 5)
	return lib
}

func TestScannerEbookRecognition(t *testing.T) {
	lib := setupScanEbooks(t, "comic", "comics")
	if added, _, err := SyncLibraryByID(lib.ID); err != nil || added != 3 {
		t.Fatalf("added=%d err=%v", added, err)
	}
	check := func() {
		t.Helper()
		for _, name := range []string{"Atlas.EPUB", "Story.MoBi", "Manga.mobi"} {
			id := store.PathToID(lib.ID, "books/"+name)
			book, err := store.GetComicByID(id)
			if err != nil || book == nil {
				t.Fatalf("missing %s: %v", name, err)
			}
			pages, err := GetComicPagesEx(id)
			if err != nil {
				t.Fatal(err)
			}
			if name == "Manga.mobi" {
				if book.ComicType != "comic" || pages.IsNovel || len(pages.Entries) != 5 {
					t.Errorf("manga: %s %+v", book.ComicType, pages)
				}
				continue
			}
			if book.ComicType != "novel" || book.PageCount != 2 || !pages.IsNovel || len(pages.Entries) != 2 {
				t.Errorf("%s: %s count=%d pages=%+v", name, book.ComicType, book.PageCount, pages)
			}
			ch, err := GetChapterContent(id, 1)
			if err != nil || !strings.Contains(ch.Content, "Second") {
				t.Errorf("%s chapter: %+v %v", name, ch, err)
			}
		}
		if err := EnsureComicSeriesFresh(); err != nil {
			t.Fatal(err)
		}
		shelf, err := store.GetAllComicsShelfSafe(store.ComicListOptions{SeriesView: true, Page: 1, PageSize: 24})
		if err != nil {
			t.Fatal(err)
		}
		if shelf.Total != 3 || len(shelf.Comics) != 3 {
			t.Errorf("shelf total=%d results=%d", shelf.Total, len(shelf.Comics))
		}
	}
	check()
	quickSync()
	check()
	if _, err := store.DB().Exec(`UPDATE "Comic" SET "type"='comic', "pageCount"=-1`); err != nil {
		t.Fatal(err)
	}
	RedetectEbookTypes()
	check()
}

func TestScannerEbookMode(t *testing.T) {
	for _, tc := range []struct {
		lib, mode string
		novel     bool
	}{{"novel", "comics", true}, {"novel", "all", false}, {"comic", "off", false}} {
		t.Run(tc.lib+"-"+tc.mode, func(t *testing.T) {
			lib := setupScanEbooks(t, tc.lib, tc.mode)
			if _, _, err := SyncLibraryByID(lib.ID); err != nil {
				t.Fatal(err)
			}
			name := "Manga.mobi"
			if tc.mode == "off" {
				name = "Story.MoBi"
			}
			id := store.PathToID(lib.ID, "books/"+name)
			pages, err := GetComicPagesEx(id)
			if err != nil || pages.IsNovel != tc.novel || len(pages.Entries) == 0 {
				t.Fatalf("pages=%+v err=%v", pages, err)
			}
			if tc.novel {
				result, err := SearchNovelContent(context.Background(), id, "Pictures", 5)
				if err != nil || result.TotalMatches != 1 {
					t.Fatalf("search=%+v err=%v", result, err)
				}
				ch, err := GetChapterContent(id, 0)
				if err != nil || !strings.Contains(ch.Content, "Pictures") {
					t.Fatalf("chapter=%+v err=%v", ch, err)
				}
			}
		})
	}
}

func TestScannerEbookBackgroundAndReplacement(t *testing.T) {
	lib := setupScanEbooks(t, "comic", "comics")
	writeZipArchive(t, filepath.Join(lib.RootPath, "Album.epub"), map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		"content.opf":            `<package><manifest><item id="a" href="page%201.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/></spine></package>`,
		"page 1.xhtml":           `<html><body><img src="first.jpg"/><img src="last.jpg"/></body></html>`,
		"first.jpg":              "first", "last.jpg": "last",
	})
	writeScanFixtures(t, lib.RootPath, "Broken.epub")
	if added, removed := quickSync(); added != 5 || removed != 0 {
		t.Fatalf("added=%d removed=%d", added, removed)
	}
	fullSync()
	assertBook := func(name, kind string, count int) {
		t.Helper()
		book, err := store.GetComicByID(store.PathToID(lib.ID, name))
		if err != nil || book == nil || book.ComicType != kind || book.PageCount != count {
			t.Fatalf("%s: %+v err=%v", name, book, err)
		}
	}
	assertBook("Broken.epub", "novel", -1)
	assertBook("Album.epub", "comic", 2)
	assertBook("books/Atlas.EPUB", "novel", 2)
	assertBook("books/Manga.mobi", "comic", 5)
	assertBook("books/Story.MoBi", "novel", 2)
	id := store.PathToID(lib.ID, "books/Manga.mobi")
	if _, err := store.DB().Exec(`UPDATE "Comic" SET "lastReadPage"=1 WHERE "id"=?`, id); err != nil {
		t.Fatal(err)
	}
	writeScanMobi(t, filepath.Join(lib.RootPath, "books", "Manga.mobi"), "<p>Replacement</p><mbp:pagebreak/><p>Final</p>", 0)
	if added, removed := quickSync(); added != 0 || removed != 0 {
		t.Fatalf("replacement added=%d removed=%d", added, removed)
	}
	assertBook("books/Manga.mobi", "novel", 2)
	book, err := store.GetComicByID(id)
	if err != nil || book == nil || book.LastReadPage != 1 {
		t.Fatalf("lost progress: %+v err=%v", book, err)
	}
	if n := RedetectEbookTypes(); n != 0 {
		t.Fatalf("unexpected edits on repeat detection: %d", n)
	}
}
