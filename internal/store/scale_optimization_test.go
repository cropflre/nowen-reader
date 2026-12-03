package store

import (
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/model"
)

func setupScaleTestDB(t testing.TB) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "scale-test.db")
	if err := InitDB(dbPath); err != nil {
		t.Fatalf("InitDB failed: %v", err)
	}
	if err := RunMigrations(); err != nil {
		t.Fatalf("RunMigrations failed: %v", err)
	}
	t.Cleanup(func() {
		CloseDB()
	})
}

func TestPathIDIndexParityWithPathToID(t *testing.T) {
	setupScaleTestDB(t)

	legacyRel := "sub/old-book.cbz"
	legacyRelHash := fmt.Sprintf("%x", md5.Sum([]byte(legacyRel)))[:12]

	legacyBase := "folder/base-match.cbz"
	legacyBaseHash := fmt.Sprintf("%x", md5.Sum([]byte("base-match.cbz")))[:12]

	otherLibRel := "shared/collide.cbz"
	otherLibHash := fmt.Sprintf("%x", md5.Sum([]byte(otherLibRel)))[:12]

	unassignedRel := "legacy/unassigned.epub"
	unassignedHash := fmt.Sprintf("%x", md5.Sum([]byte(unassignedRel)))[:12]

	// Seed rows matching different legacy states
	rows := []struct {
		id, libID, rel, title string
	}{
		{legacyRelHash, "lib-a", legacyRel, "Old Book"},
		{legacyBaseHash, "lib-a", "", "Base Match"},
		{otherLibHash, "lib-b", otherLibRel, "Other Lib"},
		{unassignedHash, "", unassignedRel, "Unassigned"},
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO "Comic" ("id", "filename", "title", "libraryId", "relativePath") VALUES (?, ?, ?, ?, ?)`,
			r.id, r.rel, r.title, r.libID, r.rel); err != nil {
			t.Fatalf("seed comic %s: %v", r.id, err)
		}
	}

	idxAll, err := LoadPathIDIndex()
	if err != nil {
		t.Fatalf("LoadPathIDIndex() failed: %v", err)
	}
	idxA, err := LoadPathIDIndex("lib-a")
	if err != nil {
		t.Fatalf("LoadPathIDIndex(lib-a) failed: %v", err)
	}

	cases := []struct {
		libID   string
		relPath string
		wantOld string
	}{
		{"lib-a", legacyRel, legacyRelHash},
		{"lib-a", legacyBase, legacyBaseHash},
		{"lib-a", otherLibRel, ""}, // belongs to lib-b, must NOT reuse lib-b's legacy ID
		{"lib-a", unassignedRel, unassignedHash},
		{"lib-a", "brand/new-file.cbz", ""},
		{"", "no-lib/file.cbz", ""},
	}

	for _, tc := range cases {
		want := PathToID(tc.libID, tc.relPath)
		gotAll := idxAll.ResolvePathToID(tc.libID, tc.relPath)
		if gotAll != want {
			t.Fatalf("idxAll.ResolvePathToID(%q, %q) = %q, want %q", tc.libID, tc.relPath, gotAll, want)
		}
		if tc.libID == "lib-a" {
			gotA := idxA.ResolvePathToID(tc.libID, tc.relPath)
			if gotA != want {
				t.Fatalf("idxA.ResolvePathToID(%q, %q) = %q, want %q", tc.libID, tc.relPath, gotA, want)
			}
		}
		if tc.wantOld != "" && want != tc.wantOld {
			t.Fatalf("expected legacy ID %q for (%q, %q), got %q", tc.wantOld, tc.libID, tc.relPath, want)
		}
	}
}

func TestLibraryCountCacheTriggersAndFreshness(t *testing.T) {
	setupScaleTestDB(t)

	lib := &model.Library{
		ID:            "lib-cache-1",
		Name:          "Cache Test Lib",
		Type:          "comic",
		RootPath:      t.TempDir(),
		Enabled:       true,
		DefaultAccess: "public",
		ScanEnabled:   false,
	}
	if err := CreateLibrary(lib); err != nil {
		t.Fatalf("CreateLibrary failed: %v", err)
	}

	assertMatchesLive := func(step string, wantComic, wantShelf int) {
		t.Helper()
		counts, err := GetAllLibraryCounts()
		if err != nil {
			t.Fatalf("%s: GetAllLibraryCounts failed: %v", step, err)
		}
		got := counts[lib.ID]
		if got.ComicCount != wantComic || got.ShelfCount != wantShelf {
			t.Fatalf("%s: cached counts = %+v, want comic=%d shelf=%d", step, got, wantComic, wantShelf)
		}
		var dirty int
		if err := db.QueryRow(`SELECT "dirty" FROM "LibraryCountCache" WHERE "libraryId" = ?`, lib.ID).Scan(&dirty); err != nil {
			t.Fatalf("%s: read cache dirty: %v", step, err)
		}
		if dirty != 0 {
			t.Fatalf("%s: expected dirty=0 after read, got %d", step, dirty)
		}
	}

	assertMatchesLive("empty", 0, 0)

	// Insert 3 comics + 1 novel directly via SQL (tests trigger invalidation)
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("cc-c%d", i)
		if _, err := db.Exec(`INSERT INTO "Comic" ("id", "filename", "title", "type", "libraryId", "relativePath", "pageCount") VALUES (?, ?, ?, 'comic', ?, ?, 20)`,
			id, fmt.Sprintf("dir/vol%d.cbz", i), fmt.Sprintf("Vol %d", i), lib.ID, fmt.Sprintf("dir/vol%d.cbz", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO "Comic" ("id", "filename", "title", "type", "libraryId", "relativePath", "pageCount") VALUES ('cc-n1', 'n1.epub', 'Novel 1', 'novel', ?, 'n1.epub', 10)`, lib.ID); err != nil {
		t.Fatal(err)
	}
	assertMatchesLive("after-insert", 4, 4)

	// Reading progress update must NOT dirty the count cache
	if err := UpdateReadingProgress("cc-c1", 5, 20); err != nil {
		t.Fatalf("UpdateReadingProgress failed: %v", err)
	}
	var dirtyAfterRead int
	if err := db.QueryRow(`SELECT "dirty" FROM "LibraryCountCache" WHERE "libraryId" = ?`, lib.ID).Scan(&dirtyAfterRead); err != nil {
		t.Fatal(err)
	}
	if dirtyAfterRead != 0 {
		t.Fatalf("reading progress update should not dirty LibraryCountCache, got dirty=%d", dirtyAfterRead)
	}

	// Collapse 3 comics into 1 ComicSeries -> shelfCount drops from 4 to 2 (1 series + 1 novel)
	if _, err := db.Exec(`INSERT INTO "ComicSeries" ("id", "libraryId", "rootRelativePath", "title", "sortTitle") VALUES ('ser-1', ?, 'dir', 'My Series', 'my series')`, lib.ID); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if _, err := db.Exec(`INSERT INTO "ComicSeriesItem" ("seriesId", "comicId", "sortIndex") VALUES ('ser-1', ?, ?)`, fmt.Sprintf("cc-c%d", i), i); err != nil {
			t.Fatal(err)
		}
	}
	assertMatchesLive("after-series", 4, 2)

	// Delete one comic -> 3 physical items, 2 shelf items (still 2-member series + 1 novel)
	if _, err := db.Exec(`DELETE FROM "Comic" WHERE "id" = 'cc-c3'`); err != nil {
		t.Fatal(err)
	}
	assertMatchesLive("after-delete", 3, 2)

	// Verify unfiltered shelf query matches cached count
	res, err := GetAllComicsShelfSafe(ComicListOptions{
		SeriesView:       true,
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
		Page:             1,
		PageSize:         10,
	})
	if err != nil {
		t.Fatalf("GetAllComicsShelfSafe failed: %v", err)
	}
	if res.Total != 2 || len(res.Comics) != 2 {
		t.Fatalf("expected shelf total=2 items=2, got total=%d len=%d", res.Total, len(res.Comics))
	}
}

func TestExplainQueryPlanUsesCompositeIndexes(t *testing.T) {
	setupScaleTestDB(t)

	// Seed enough rows so SQLite's planner definitely prefers indexes
	tx, err := beginImmediateTx()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO "Comic" ("id", "filename", "title", "titleSortKey", "type", "libraryId", "relativePath", "addedAt", "updatedAt") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 500; i++ {
		id := fmt.Sprintf("eqp-%05d", i)
		title := fmt.Sprintf("Book %05d", i)
		libID := fmt.Sprintf("lib-%d", i%4)
		typ := "comic"
		if i%2 == 1 {
			typ = "novel"
		}
		ts := base.Add(time.Duration(i) * time.Minute)
		if _, err := stmt.Exec(id, title+".cbz", title, BuildTitleSortKey(title), typ, libID, title+".cbz", ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(`ANALYZE`)

	queries := []struct {
		name           string
		sql            string
		args           []interface{}
		wantIdxSubstr  string
		forbidTempSort bool
	}{
		{
			name:           "single-lib-addedAt-desc",
			sql:            `SELECT c."id" FROM "Comic" c WHERE c."libraryId" = ? ORDER BY c."addedAt" DESC, c."title" DESC, c."id" ASC LIMIT 50`,
			args:           []interface{}{"lib-0"},
			wantIdxSubstr:  "Comic_lib_added_idx",
			forbidTempSort: true,
		},
		{
			name:           "single-lib-type-title-asc",
			sql:            `SELECT c."id" FROM "Comic" c WHERE c."libraryId" = ? AND c."type" = ? ORDER BY c."titleSortKey" ASC, c."title" ASC, c."id" ASC LIMIT 50`,
			args:           []interface{}{"lib-0", "comic"},
			wantIdxSubstr:  "Comic_lib_type_title_idx",
			forbidTempSort: true,
		},
		{
			name:           "single-lib-type-addedAt-desc",
			sql:            `SELECT c."id" FROM "Comic" c WHERE c."libraryId" = ? AND c."type" = ? ORDER BY c."addedAt" DESC, c."title" DESC, c."id" ASC LIMIT 50`,
			args:           []interface{}{"lib-0", "novel"},
			wantIdxSubstr:  "Comic_lib_type_added_idx",
			forbidTempSort: true,
		},
		{
			name:           "keyset-cursor-title-asc",
			sql:            `SELECT c."id" FROM "Comic" c WHERE c."libraryId" = ? AND (c."titleSortKey", c."title", c."id") > (?, ?, ?) ORDER BY c."titleSortKey" ASC, c."title" ASC, c."id" ASC LIMIT 50`,
			args:           []interface{}{"lib-0", "a", "Book 00100", "eqp-00100"},
			wantIdxSubstr:  "Comic_lib_title_idx",
			forbidTempSort: true,
		},
	}

	for _, tc := range queries {
		rows, err := db.Query("EXPLAIN QUERY PLAN "+tc.sql, tc.args...)
		if err != nil {
			t.Fatalf("%s: explain failed: %v", tc.name, err)
		}
		var details []string
		for rows.Next() {
			var id, parent, notused int
			var detail string
			if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			details = append(details, detail)
		}
		rows.Close()
		plan := strings.Join(details, " | ")
		if !strings.Contains(plan, tc.wantIdxSubstr) {
			t.Fatalf("%s: expected index %q in plan, got: %s", tc.name, tc.wantIdxSubstr, plan)
		}
		if tc.forbidTempSort && strings.Contains(strings.ToUpper(plan), "USE TEMP B-TREE FOR ORDER BY") {
			t.Fatalf("%s: unexpected temp B-tree sort in plan: %s", tc.name, plan)
		}
		if strings.Contains(strings.ToUpper(plan), "SCAN C\n") || strings.HasPrefix(strings.ToUpper(plan), "SCAN C ") {
			t.Fatalf("%s: unexpected full table scan in plan: %s", tc.name, plan)
		}
	}
}

func TestConcurrentWritesNoSQLiteBusySnapshot(t *testing.T) {
	setupScaleTestDB(t)

	lib := &model.Library{
		ID:            "lib-conc",
		Name:          "Concurrency Lib",
		Type:          "comic",
		RootPath:      t.TempDir(),
		Enabled:       true,
		DefaultAccess: "public",
	}
	if err := CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO "User" ("id", "username", "password", "role") VALUES ('u-conc', 'conc', 'hash', 'user')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO "Comic" ("id", "filename", "title", "pageCount", "libraryId", "relativePath") VALUES ('conc-base', 'base.cbz', 'Base', 100, ?, 'base.cbz')`, lib.ID); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 64)

	// 4 concurrent writers: reading heartbeats, progress updates, bulk inserts, favorites
	wg.Add(4)
	go func() {
		defer wg.Done()
		for i := 1; i <= 25; i++ {
			if err := RecordReadingActivityWithPosition("conc-base", "u-conc", "sess-1", i, 100, nil, i*5, i, false, true); err != nil {
				errCh <- fmt.Errorf("heartbeat %d: %w", i, err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 1; i <= 25; i++ {
			if err := UpdateReadingProgressWithPosition("conc-base", i, 100, nil, "u-conc"); err != nil {
				errCh <- fmt.Errorf("progress %d: %w", i, err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for batch := 0; batch < 10; batch++ {
			items := make([]struct {
				ID       string
				Filename string
				Title    string
				FileSize int64
			}, 10)
			srcMap := make(map[string]string, 10)
			libMap := make(map[string]string, 10)
			for j := 0; j < 10; j++ {
				id := fmt.Sprintf("conc-b%d-%d", batch, j)
				items[j] = struct {
					ID       string
					Filename string
					Title    string
					FileSize int64
				}{ID: id, Filename: id + ".cbz", Title: id, FileSize: 1024}
				srcMap[id] = "comics"
				libMap[id] = lib.ID
			}
			if err := BulkCreateComicsWithSource(items, srcMap, libMap); err != nil {
				errCh <- fmt.Errorf("bulk create %d: %w", batch, err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			if _, err := BatchSetFavorite("u-conc", []string{"conc-base"}, i%2 == 0); err != nil {
				errCh <- fmt.Errorf("batch fav %d: %w", i, err)
				return
			}
		}
	}()

	// 2 concurrent readers running shelf & count queries while writers hammer SQLite
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			if _, err := GetAllLibraryCounts(); err != nil {
				errCh <- fmt.Errorf("counts %d: %w", i, err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			if _, err := GetAllComicsShelfSafe(ComicListOptions{
				SeriesView:       true,
				FilterLibraryIDs: true,
				LibraryIDs:       []string{lib.ID},
				UserID:           "u-conc",
				SortBy:           "addedAt",
				SortOrder:        "desc",
				Page:             1,
				PageSize:         20,
			}); err != nil {
				errCh <- fmt.Errorf("shelf %d: %w", i, err)
				return
			}
		}
	}()

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent DB error: %v", err)
	}
}

func TestCursorPaginationParityAllSortModes(t *testing.T) {
	setupScaleTestDB(t)

	lib := &model.Library{
		ID:            "lib-cur",
		Name:          "Cursor Lib",
		Type:          "comic",
		RootPath:      t.TempDir(),
		Enabled:       true,
		DefaultAccess: "public",
	}
	if err := CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}

	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	// Include ties in title, addedAt, sortOrder, pageCount, and mix of NULL & non-NULL lastReadAt/rating
	for i := 0; i < 17; i++ {
		id := fmt.Sprintf("cur-%02d", i)
		title := fmt.Sprintf("Title %02d", i/2) // intentional duplicate titles for tiebreak testing
		addedAt := base.Add(time.Duration(i/3) * time.Minute)
		var lastReadAt interface{}
		if i%3 != 0 {
			lastReadAt = base.Add(time.Duration(i) * time.Hour)
		}
		var rating interface{}
		if i%4 != 0 {
			rating = (i % 5) + 1
		}
		if _, err := db.Exec(`
			INSERT INTO "Comic" ("id", "filename", "title", "titleSortKey", "pageCount", "fileSize", "sortOrder", "addedAt", "updatedAt", "lastReadAt", "rating", "type", "libraryId", "relativePath")
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'comic', ?, ?)
		`, id, id+".cbz", title, BuildTitleSortKey(title), (i%4)*10+5, int64((i%5)*1000+500), i%4, addedAt, addedAt, lastReadAt, rating, lib.ID, id+".cbz"); err != nil {
			t.Fatal(err)
		}
	}

	modes := []struct {
		sortBy    string
		sortOrder string
	}{
		{"title", "asc"},
		{"title", "desc"},
		{"addedAt", "desc"},
		{"addedAt", "asc"},
		{"lastReadAt", "desc"},
		{"lastReadAt", "asc"},
		{"rating", "desc"},
		{"rating", "asc"},
		{"custom", "asc"},
		{"custom", "desc"},
		{"pageCount", "desc"},
		{"pageCount", "asc"},
		{"fileSize", "desc"},
	}

	for _, m := range modes {
		full, err := GetAllComics(ComicListOptions{
			SortBy:           m.sortBy,
			SortOrder:        m.sortOrder,
			FilterLibraryIDs: true,
			LibraryIDs:       []string{lib.ID},
			Page:             1,
			PageSize:         0,
		})
		if err != nil {
			t.Fatalf("full (%s %s): %v", m.sortBy, m.sortOrder, err)
		}
		var wantIDs []string
		for _, c := range full.Comics {
			wantIDs = append(wantIDs, c.ID)
		}

		var gotIDs []string
		cursor := ""
		for guard := 0; guard < 20; guard++ {
			res, err := GetAllComics(ComicListOptions{
				SortBy:           m.sortBy,
				SortOrder:        m.sortOrder,
				FilterLibraryIDs: true,
				LibraryIDs:       []string{lib.ID},
				Page:             1,
				PageSize:         4,
				Cursor:           cursor,
			})
			if err != nil {
				t.Fatalf("cursor (%s %s) step %d: %v", m.sortBy, m.sortOrder, guard, err)
			}
			for _, c := range res.Comics {
				gotIDs = append(gotIDs, c.ID)
			}
			if !res.HasMore {
				if res.NextCursor != "" {
					t.Fatalf("(%s %s): expected empty nextCursor when hasMore=false", m.sortBy, m.sortOrder)
				}
				break
			}
			if res.NextCursor == "" {
				t.Fatalf("(%s %s): expected non-empty nextCursor when hasMore=true", m.sortBy, m.sortOrder)
			}
			cursor = res.NextCursor
		}

		if strings.Join(gotIDs, ",") != strings.Join(wantIDs, ",") {
			t.Fatalf("cursor parity mismatch for (%s %s):\n got: %v\nwant: %v", m.sortBy, m.sortOrder, gotIDs, wantIDs)
		}
	}

	// Invalid & mismatched cursors must fail cleanly with ErrInvalidCursor
	if _, err := GetAllComics(ComicListOptions{SortBy: "title", SortOrder: "asc", PageSize: 4, Cursor: "not-valid-base64!!!"}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("expected ErrInvalidCursor for garbage cursor, got %v", err)
	}
	firstPage, err := GetAllComics(ComicListOptions{SortBy: "title", SortOrder: "asc", FilterLibraryIDs: true, LibraryIDs: []string{lib.ID}, PageSize: 4})
	if err != nil || firstPage.NextCursor == "" {
		t.Fatalf("expected firstPage nextCursor, err=%v", err)
	}
	if _, err := GetAllComics(ComicListOptions{SortBy: "addedAt", SortOrder: "desc", PageSize: 4, Cursor: firstPage.NextCursor}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("expected ErrInvalidCursor on sortBy mismatch, got %v", err)
	}
	// Seamless transition: keyset cursor emitted by GetAllComics carries FallbackOffset > 0
	// so transitioning into getAllComicsSeriesPage mid-pagination continues cleanly at page 2.
	seriesPage2, err := getAllComicsSeriesPage(ComicListOptions{
		SeriesView:       true,
		SortBy:           "title",
		SortOrder:        "asc",
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
		PageSize:         4,
		Cursor:           firstPage.NextCursor,
	})
	if err != nil {
		t.Fatalf("expected seamless keyset->series transition, got %v", err)
	}
	if len(seriesPage2.Comics) != 4 || !seriesPage2.HasMore || seriesPage2.NextCursor == "" {
		t.Fatalf("unexpected seriesPage2 transition result: len=%d hasMore=%v next=%q", len(seriesPage2.Comics), seriesPage2.HasMore, seriesPage2.NextCursor)
	}
	// Fabricated keyset cursor without FallbackOffset must still be rejected by getAllComicsSeriesPage.
	noFallbackCursor := encodeComicCursor(comicListCursor{SortBy: "title", SortOrder: "asc", Val: "a", Title: "Title 00", ID: "cur-00"})
	if _, err := getAllComicsSeriesPage(ComicListOptions{SeriesView: true, SortBy: "title", SortOrder: "asc", FilterLibraryIDs: true, LibraryIDs: []string{lib.ID}, PageSize: 4, Cursor: noFallbackCursor}); !errors.Is(err, ErrInvalidCursor) {
		t.Fatalf("expected ErrInvalidCursor for keyset cursor without FallbackOffset, got %v", err)
	}
	// Offset cursor with PageSize=0 must still honor Offset rather than returning from row 0.
	tailFromOffset, err := GetAllComics(ComicListOptions{SortBy: "title", SortOrder: "asc", FilterLibraryIDs: true, LibraryIDs: []string{lib.ID}, PageSize: 0, Cursor: buildOffsetCursor("title", "asc", 10)})
	if err != nil || len(tailFromOffset.Comics) != 7 {
		t.Fatalf("expected 7 remaining rows from offset 10 with pageSize=0, err=%v len=%d", err, len(tailFromOffset.Comics))
	}
	// Unknown and whitespace-padded sortBy/sortOrder must normalize identically across GetAllComics
	// and getAllComicsSeriesPage so mid-pagination SeriesView transitions never return ErrInvalidCursor.
	unknownP1, err := GetAllComics(ComicListOptions{SortBy: " unknown_sort ", SortOrder: " desc ", FilterLibraryIDs: true, LibraryIDs: []string{lib.ID}, PageSize: 4})
	if err != nil || unknownP1.NextCursor == "" {
		t.Fatalf("expected unknown/padded sort first page to succeed, err=%v", err)
	}
	unknownP2Series, err := getAllComicsSeriesPage(ComicListOptions{
		SeriesView:       true,
		SortBy:           " unknown_sort ",
		SortOrder:        " desc ",
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
		PageSize:         4,
		Cursor:           unknownP1.NextCursor,
	})
	if err != nil || len(unknownP2Series.Comics) != 4 {
		t.Fatalf("expected seamless unknown/padded sort transition to series page, err=%v len=%d", err, len(unknownP2Series.Comics))
	}
	paddedAddedSeries, err := getAllComicsSeriesPage(ComicListOptions{
		SeriesView:       true,
		SortBy:           " addedAt ",
		SortOrder:        " desc ",
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
		PageSize:         4,
	})
	if err != nil || len(paddedAddedSeries.Comics) != 4 {
		t.Fatalf("expected padded addedAt desc series page, err=%v len=%d", err, len(paddedAddedSeries.Comics))
	}
	canonicalAddedSeries, err := getAllComicsSeriesPage(ComicListOptions{
		SeriesView:       true,
		SortBy:           "addedAt",
		SortOrder:        "desc",
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
		PageSize:         4,
	})
	if err != nil || len(canonicalAddedSeries.Comics) != 4 {
		t.Fatalf("expected canonical addedAt desc series page, err=%v", err)
	}
	for i := range paddedAddedSeries.Comics {
		if paddedAddedSeries.Comics[i].ID != canonicalAddedSeries.Comics[i].ID {
			t.Fatalf("padded sortBy/sortOrder mismatch at %d: got %s want %s", i, paddedAddedSeries.Comics[i].ID, canonicalAddedSeries.Comics[i].ID)
		}
	}
}

func TestBuildComicCoverURLReadOnlyNoMigration(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	thumbDir := config.GetThumbnailsDir()
	if err := os.MkdirAll(thumbDir, 0755); err != nil {
		t.Fatal(err)
	}

	comicID := "readonly-cover-url-comic"
	legacyPath := filepath.Join(thumbDir, archive.ThumbnailCacheName(comicID))
	if err := os.WriteFile(legacyPath, []byte("legacy-webp-bytes"), 0644); err != nil {
		t.Fatal(err)
	}

	url := BuildComicCoverURL(comicID)
	if !strings.Contains(url, "?v=") {
		t.Fatalf("expected BuildComicCoverURL to include ?v= for legacy thumbnail, got %q", url)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("expected BuildComicCoverURL not to move legacy thumbnail: %v", err)
	}
	if _, err := os.Stat(archive.ThumbnailShardDir(thumbDir, comicID)); !os.IsNotExist(err) {
		t.Fatalf("expected BuildComicCoverURL not to create shard dir, stat err=%v", err)
	}
}

func TestScopedEbookRedetectDeduplicatesAcrossBatches(t *testing.T) {
	setupScaleTestDB(t)
	lib := &model.Library{ID: "lib-dedup-eb", Name: "Dedup Ebook", Type: "novel", RootPath: t.TempDir(), Enabled: true, DefaultAccess: "public"}
	if err := CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO "Comic" ("id", "filename", "title", "type", "libraryId", "relativePath") VALUES ('dup-mobi-1', 'book.mobi', 'Book', 'novel', ?, 'book.mobi')`, lib.ID); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, 520)
	ids = append(ids, "dup-mobi-1", "")
	for i := 0; i < 510; i++ {
		ids = append(ids, fmt.Sprintf("missing-%04d", i))
	}
	ids = append(ids, "dup-mobi-1") // same ID in second 500-item batch

	novels, err := GetNovelsNeedingTypeRedetectByIDs(ids)
	if err != nil {
		t.Fatalf("GetNovelsNeedingTypeRedetectByIDs failed: %v", err)
	}
	if len(novels) != 1 || novels[0].ID != "dup-mobi-1" {
		t.Fatalf("expected exactly 1 deduplicated novel row, got %+v", novels)
	}
	ebooks, err := GetEbookComicsByTypeAndIDs("novel", ids)
	if err != nil {
		t.Fatalf("GetEbookComicsByTypeAndIDs failed: %v", err)
	}
	if len(ebooks) != 1 || ebooks[0].ID != "dup-mobi-1" {
		t.Fatalf("expected exactly 1 deduplicated ebook row, got %+v", ebooks)
	}
}

func TestGetComicSourceIdentitiesLargeBatch(t *testing.T) {
	setupScaleTestDB(t)
	lib := &model.Library{ID: "lib-batch-id", Name: "Batch IDs", Type: "comic", RootPath: t.TempDir(), Enabled: true, DefaultAccess: "public"}
	if err := CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	n := 1200
	if testing.Short() {
		n = 600 // still crosses the 500-item SQLite chunk boundary under CI -short -race
	}
	ids := make([]string, n)
	tx, err := beginImmediateTx()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO "Comic" ("id", "filename", "title", "libraryId", "relativePath") VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("cid-%05d", i)
		ids[i] = id
		if _, err := stmt.Exec(id, id+".cbz", id, lib.ID, id+".cbz"); err != nil {
			t.Fatal(err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	got, err := GetComicSourceIdentities(ids)
	if err != nil {
		t.Fatalf("GetComicSourceIdentities(%d ids) failed: %v", n, err)
	}
	if len(got) != n {
		t.Fatalf("expected %d identities, got %d", n, len(got))
	}
}

func TestDetectDuplicatesSQLAndQGram(t *testing.T) {
	setupScaleTestDB(t)

	lib := &model.Library{
		ID:            "lib-dup",
		Name:          "Dup Lib",
		Type:          "comic",
		RootPath:      t.TempDir(),
		Enabled:       true,
		DefaultAccess: "public",
	}
	if err := CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}

	// Seed 240 unique comics so Pass 4 exercises the q-gram inverted index path (>200 candidates),
	// plus 1 MD5 duplicate pair, 1 size+page duplicate pair, 1 normalized-title pair, and 1 fuzzy pair.
	tx, err := beginImmediateTx()
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO "Comic" ("id", "filename", "title", "titleSortKey", "fileSize", "pageCount", "md5Hash", "author", "libraryId", "relativePath") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 240; i++ {
		id := fmt.Sprintf("uniq-%04d", i)
		title := fmt.Sprintf("Unique Chronicle Alpha %04d Series", i)
		if _, err := stmt.Exec(id, id+".cbz", title, BuildTitleSortKey(title), int64(50000+i*17), 20+i%50, fmt.Sprintf("md5-%04d", i), "", lib.ID, id+".cbz"); err != nil {
			t.Fatal(err)
		}
	}
	pairs := []struct {
		id, title, md5, author string
		size                   int64
		pages                  int
	}{
		{"dup-md5-1", "Alpha One", "deadbeef1234", "", 1111, 10},
		{"dup-md5-2", "Completely Different Name", "deadbeef1234", "", 2222, 12},
		{"dup-sz-1", "Beta Size A", "", "", 999999, 44},
		{"dup-sz-2", "Gamma Size B", "", "", 999999, 44},
		{"dup-nm-1", "Dragon Quest - Adventure 01", "", "Toriyama", 3001, 18},
		{"dup-nm-2", "Dragon_Quest_Adventure 02", "", "Toriyama", 3002, 19},
		{"dup-fz-1", "Fullmetal Alchemist Brotherhood", "", "Arakawa", 4001, 21},
		{"dup-fz-2", "Fullmetal Alchemist Brotherhoo", "", "Arakawa", 4002, 22},
		// Length 5 vs Length 6 boundary (sim = 5/6 = 83.3% >= 80%) tests 2-gram/3-gram bridge
		{"dup-fz56-1", "Zelda", "", "", 4101, 23},
		{"dup-fz56-2", "Zeldas", "", "", 4102, 24},
		// Image-folder sentinel md5Hash="folder" must NEVER trigger false-positive sameFile duplicates
		{"folder-1", "Distinct Folder Alpha", "folder", "", 7001, 30},
		{"folder-2", "Distinct Folder Beta", "folder", "", 7002, 31},
		// Unparsed pageCount=0 rows with identical fileSize must NOT trigger false-positive sameSize duplicates
		{"unparsed-1", "Fresh Unparsed One", "", "", 88888, 0},
		{"unparsed-2", "Fresh Unparsed Two", "", "", 88888, 0},
	}
	for _, p := range pairs {
		if _, err := stmt.Exec(p.id, p.id+".cbz", p.title, BuildTitleSortKey(p.title), p.size, p.pages, p.md5, p.author, lib.ID, p.id+".cbz"); err != nil {
			t.Fatal(err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	groups, err := DetectDuplicates("", []string{lib.ID}, true)
	if err != nil {
		t.Fatalf("DetectDuplicates failed: %v", err)
	}

	reasons := make(map[string]bool)
	foundLen56Fuzzy := false
	for _, g := range groups {
		reasons[g.Reason] = true
		for _, c := range g.Comics {
			if c.ID == "folder-1" || c.ID == "folder-2" {
				t.Fatalf("folder sentinel md5Hash='folder' falsely flagged in group %+v", g)
			}
			if (c.ID == "unparsed-1" || c.ID == "unparsed-2") && g.Reason == "sameSize" {
				t.Fatalf("unparsed pageCount=0 comic falsely flagged as sameSize in group %+v", g)
			}
		}
		if g.Reason == "fuzzyName" {
			has1, has2 := false, false
			for _, c := range g.Comics {
				if c.ID == "dup-fz56-1" {
					has1 = true
				}
				if c.ID == "dup-fz56-2" {
					has2 = true
				}
			}
			if has1 && has2 {
				foundLen56Fuzzy = true
			}
		}
	}
	for _, want := range []string{"sameFile", "sameSize", "sameName", "fuzzyName"} {
		if !reasons[want] {
			t.Fatalf("expected duplicate group with reason %q, got groups=%+v", want, groups)
		}
	}
	if !foundLen56Fuzzy {
		t.Fatalf("expected 5-rune vs 6-rune fuzzy pair (dup-fz56-1/dup-fz56-2) to be detected across q-gram boundary, got groups=%+v", groups)
	}
}

func TestStreamComicsForExportParity(t *testing.T) {
	setupScaleTestDB(t)

	lib := &model.Library{
		ID:            "lib-exp",
		Name:          "Export Lib",
		Type:          "comic",
		RootPath:      t.TempDir(),
		Enabled:       true,
		DefaultAccess: "public",
	}
	if err := CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 25; i++ {
		id := fmt.Sprintf("exp-%02d", i)
		title := fmt.Sprintf("Export Book %02d", i/2) // duplicate titles test tiebreak
		if _, err := db.Exec(`INSERT INTO "Comic" ("id", "filename", "title", "titleSortKey", "pageCount", "fileSize", "libraryId", "relativePath") VALUES (?, ?, ?, ?, 10, 2048, ?, ?)`,
			id, id+".cbz", title, BuildTitleSortKey(title), lib.ID, id+".cbz"); err != nil {
			t.Fatal(err)
		}
		if i%3 == 0 {
			_ = AddTagsToComic(id, []string{"Action"})
		}
	}

	want, err := GetAllComics(ComicListOptions{
		SortBy:           "title",
		SortOrder:        "asc",
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
		PageSize:         0,
	})
	if err != nil {
		t.Fatal(err)
	}

	var streamed []ComicListItem
	batches := 0
	count, err := StreamComicsForExport(ComicListOptions{
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
	}, 7, func(batch []ComicListItem) error {
		batches++
		streamed = append(streamed, batch...)
		return nil
	})
	if err != nil {
		t.Fatalf("StreamComicsForExport failed: %v", err)
	}
	if count != len(want.Comics) || len(streamed) != len(want.Comics) || batches < 4 {
		t.Fatalf("unexpected export count=%d len=%d batches=%d want=%d", count, len(streamed), batches, len(want.Comics))
	}
	for i := range want.Comics {
		if streamed[i].ID != want.Comics[i].ID || len(streamed[i].Tags) != len(want.Comics[i].Tags) {
			t.Fatalf("mismatch at index %d: got %+v want %+v", i, streamed[i].ID, want.Comics[i].ID)
		}
	}
}

// ============================================================
// 100,000-Row Scale Benchmarks (Single-Seed Before vs After)
// ============================================================

func BenchmarkScale100k(b *testing.B) {
	setupScaleTestDB(b)

	lib := &model.Library{
		ID:            "bench-100k",
		Name:          "Bench 100k",
		Type:          "comic",
		RootPath:      b.TempDir(),
		Enabled:       true,
		DefaultAccess: "public",
	}
	if err := CreateLibrary(lib); err != nil {
		b.Fatal(err)
	}

	// Temporarily drop FTS insert trigger during synthetic 100k seeding so setup completes in ~2s
	_, _ = db.Exec(`DROP TRIGGER IF EXISTS "Comic_ai_fts"`)
	tx, err := beginImmediateTx()
	if err != nil {
		b.Fatal(err)
	}
	stmt, err := tx.Prepare(`INSERT INTO "Comic" ("id", "filename", "title", "titleSortKey", "type", "libraryId", "relativePath", "addedAt", "updatedAt", "pageCount", "fileSize") VALUES (?, ?, ?, ?, 'comic', ?, ?, ?, ?, 24, 1048576)`)
	if err != nil {
		b.Fatal(err)
	}
	base := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 100000; i++ {
		id := fmt.Sprintf("b100k-%06d", i)
		title := fmt.Sprintf("Manga Volume %06d", i)
		ts := base.Add(time.Duration(i) * time.Second)
		if _, err := stmt.Exec(id, id+".cbz", title, fmt.Sprintf("manga volume %06d", i), lib.ID, id+".cbz", ts, ts); err != nil {
			b.Fatal(err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}
	_, _ = db.Exec(`ANALYZE`)

	// Phase A: Measure true pre-optimization shelf queries (no Migration 51 composite indexes,
	// live COUNT(*) with LEFT JOIN UserComicState, temp B-tree sort + OFFSET).
	_, _ = db.Exec(`DROP INDEX IF EXISTS "Comic_lib_type_added_idx"`)
	_, _ = db.Exec(`DROP INDEX IF EXISTS "Comic_lib_type_title_idx"`)
	_, _ = db.Exec(`DROP INDEX IF EXISTS "Comic_lib_type_lastread_idx"`)
	_, _ = db.Exec(`DROP INDEX IF EXISTS "Comic_lib_added_idx"`)
	_, _ = db.Exec(`DROP INDEX IF EXISTS "Comic_lib_title_idx"`)
	_, _ = db.Exec(`DROP INDEX IF EXISTS "Comic_lib_lastread_idx"`)
	_, _ = db.Exec(`DROP INDEX IF EXISTS "Comic_addedAt_title_id_idx"`)
	_, _ = db.Exec(`ANALYZE`)

	runLegacyShelfQuery := func(offset int) error {
		var total int
		if err := db.QueryRow(
			`SELECT COUNT(*) FROM "Comic" c LEFT JOIN "UserComicState" ucs ON ucs."comicId" = c."id" AND ucs."userId" = ? WHERE c."libraryId" = ?`,
			"bench-user", lib.ID,
		).Scan(&total); err != nil {
			return err
		}
		rows, err := db.Query(`
			SELECT c."id", c."filename", c."title", c."titleSortKey", c."pageCount", c."fileSize",
			       c."addedAt", c."updatedAt", COALESCE(ucs."lastReadPage", 0), ucs."lastReadAt",
			       COALESCE(ucs."isFavorite", 0), ucs."rating", c."sortOrder", COALESCE(ucs."totalReadTime", 0),
			       c."author", c."publisher", c."year", c."description",
			       c."language", c."genre", c."metadataSource",
			       COALESCE(ucs."readingStatus", ''), c."type", COALESCE(c."libraryId", ''), c."coverAspectRatio",
			       c."externalRating", c."externalRatingMax", c."externalRatingSource", c."externalRatingUpdatedAt"
			FROM "Comic" c
			LEFT JOIN "UserComicState" ucs ON ucs."comicId" = c."id" AND ucs."userId" = ?
			WHERE c."libraryId" = ?
			ORDER BY c."addedAt" DESC, c."title" DESC, c."id" ASC
			LIMIT 50 OFFSET ?
		`, "bench-user", lib.ID, offset)
		if err != nil {
			return err
		}
		n := 0
		for rows.Next() {
			n++
		}
		rows.Close()
		if n != 50 {
			return fmt.Errorf("expected 50 rows, got %d", n)
		}
		return rows.Err()
	}

	b.Run("Before_Shelf_Page1_NoIdxLiveCount", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if err := runLegacyShelfQuery(0); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Before_Shelf_Deep50k_NoIdxOFFSET", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if err := runLegacyShelfQuery(50000); err != nil {
				b.Fatal(err)
			}
		}
	})

	// Phase B: Restore Migration 51 composite indexes & ANALYZE to measure optimized paths on the exact same 100k rows.
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS "Comic_lib_added_idx" ON "Comic"("libraryId", "addedAt" DESC, "title" DESC, "id" ASC)`)
	_, _ = db.Exec(`CREATE INDEX IF NOT EXISTS "Comic_lib_title_idx" ON "Comic"("libraryId", "titleSortKey", "title", "id")`)
	_, _ = db.Exec(`ANALYZE`)

	// Warm materialized LibraryCountCache once
	if _, err := GetAllLibraryCounts(); err != nil {
		b.Fatal(err)
	}

	// Grab a cursor at offset 50,000 for deep pagination comparison
	mid, err := GetAllComicsShelfSafe(ComicListOptions{
		SeriesView:       true,
		FilterLibraryIDs: true,
		LibraryIDs:       []string{lib.ID},
		UserID:           "bench-user",
		SortBy:           "addedAt",
		SortOrder:        "desc",
		Page:             1000,
		PageSize:         50,
	})
	if err != nil || mid.NextCursor == "" {
		b.Fatalf("setup mid cursor failed: err=%v", err)
	}
	deepCursor := mid.NextCursor

	pathIdx, err := LoadPathIDIndex(lib.ID)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("LibraryCounts_LiveCTE", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			rows, err := db.Query(libraryCountsCTESQL() + ` SELECT l."id", COALESCE(c.n, 0), COALESCE(c.n, 0) - COALESCE(s.n, 0) FROM "Library" l LEFT JOIN counts c ON c."libraryId" = l."id" LEFT JOIN savings s ON s."libraryId" = l."id"`)
			if err != nil {
				b.Fatal(err)
			}
			for rows.Next() {
				var id string
				var c, s int
				_ = rows.Scan(&id, &c, &s)
			}
			rows.Close()
		}
	})

	b.Run("LibraryCounts_Cached", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			counts, err := GetAllLibraryCounts()
			if err != nil || counts[lib.ID].ComicCount != 100000 {
				b.Fatalf("unexpected counts: err=%v got=%+v", err, counts[lib.ID])
			}
		}
	})

	b.Run("After_Shelf_Page1_IndexedCached", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			res, err := GetAllComicsShelfSafe(ComicListOptions{
				SeriesView:       true,
				FilterLibraryIDs: true,
				LibraryIDs:       []string{lib.ID},
				UserID:           "bench-user",
				SortBy:           "addedAt",
				SortOrder:        "desc",
				Page:             1,
				PageSize:         50,
			})
			if err != nil || len(res.Comics) != 50 {
				b.Fatalf("unexpected page1 result: err=%v len=%d", err, len(res.Comics))
			}
		}
	})

	b.Run("After_Shelf_Deep50k_IndexedOFFSET", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			res, err := GetAllComicsShelfSafe(ComicListOptions{
				SeriesView:       true,
				FilterLibraryIDs: true,
				LibraryIDs:       []string{lib.ID},
				UserID:           "bench-user",
				SortBy:           "addedAt",
				SortOrder:        "desc",
				Page:             1001,
				PageSize:         50,
			})
			if err != nil || len(res.Comics) != 50 {
				b.Fatalf("unexpected deep offset result: err=%v len=%d", err, len(res.Comics))
			}
		}
	})

	b.Run("After_Shelf_Deep50k_KeysetCursor", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			res, err := GetAllComicsShelfSafe(ComicListOptions{
				SeriesView:       true,
				FilterLibraryIDs: true,
				LibraryIDs:       []string{lib.ID},
				UserID:           "bench-user",
				SortBy:           "addedAt",
				SortOrder:        "desc",
				Page:             1,
				PageSize:         50,
				Cursor:           deepCursor,
			})
			if err != nil || len(res.Comics) != 50 {
				b.Fatalf("unexpected deep cursor result: err=%v len=%d", err, len(res.Comics))
			}
		}
	})

	b.Run("PathToID_LegacySQL", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = PathToID(lib.ID, fmt.Sprintf("b100k-%06d.cbz", i%100000))
		}
	})

	b.Run("PathIDIndex_MemoryO1", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = pathIdx.ResolvePathToID(lib.ID, fmt.Sprintf("b100k-%06d.cbz", i%100000))
		}
	})
}
