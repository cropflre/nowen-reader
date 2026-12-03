package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func TestComicsCursorPaginationAndStreamingJSONExport(t *testing.T) {
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	lib := &model.Library{
		ID:            "api-scale-lib",
		Name:          "API Scale Lib",
		Type:          "comic",
		RootPath:      t.TempDir(),
		Enabled:       true,
		DefaultAccess: "public",
		ScanEnabled:   false,
	}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("api-cur-%02d", i)
		title := fmt.Sprintf("API Book %02d", i)
		if _, err := store.DB().Exec(`
			INSERT INTO "Comic" ("id", "filename", "title", "titleSortKey", "pageCount", "fileSize", "type", "libraryId", "relativePath")
			VALUES (?, ?, ?, ?, 12, 4096, 'comic', ?, ?)
		`, id, id+".cbz", title, store.BuildTitleSortKey(title), lib.ID, id+".cbz"); err != nil {
			t.Fatal(err)
		}
	}

	// Walk all 5 items via cursor with pageSize=2 (use libraryIds matching resolveComicListScope)
	var collected []string
	cursor := ""
	for step := 0; step < 5; step++ {
		url := fmt.Sprintf("/api/comics?libraryIds=%s&sortBy=title&sortOrder=asc&pageSize=2", lib.ID)
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		w := performAuthedRequest(r, http.MethodGet, url, nil, cookie)
		if w.Code != http.StatusOK {
			t.Fatalf("step %d status=%d body=%s", step, w.Code, w.Body.String())
		}
		var resp store.ComicListResult
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal step %d: %v", step, err)
		}
		if resp.Total != 5 {
			t.Fatalf("expected total=5, got %d", resp.Total)
		}
		for _, c := range resp.Comics {
			collected = append(collected, c.ID)
		}
		if !resp.HasMore {
			break
		}
		cursor = resp.NextCursor
	}
	if len(collected) != 5 {
		t.Fatalf("expected 5 items via cursor pagination, got %v", collected)
	}

	// Invalid cursor returns HTTP 400
	wBad := performAuthedRequest(r, http.MethodGet, fmt.Sprintf("/api/comics?libraryIds=%s&pageSize=2&cursor=invalid!!!", lib.ID), nil, cookie)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid cursor, got %d %s", wBad.Code, wBad.Body.String())
	}

	// Streaming ExportJSON returns valid JSON with all comics & metadata fields
	wExp := performAuthedRequest(r, http.MethodGet, "/api/export/json", nil, cookie)
	if wExp.Code != http.StatusOK {
		t.Fatalf("export JSON failed: %d %s", wExp.Code, wExp.Body.String())
	}
	var exported map[string]interface{}
	if err := json.Unmarshal(wExp.Body.Bytes(), &exported); err != nil {
		t.Fatalf("streaming export JSON produced invalid JSON: %v\nbody=%s", err, wExp.Body.String())
	}
	if int(exported["totalComics"].(float64)) != 5 {
		t.Fatalf("expected totalComics=5, got %v", exported["totalComics"])
	}
	comicsArr, ok := exported["comics"].([]interface{})
	if !ok || len(comicsArr) != 5 {
		t.Fatalf("expected 5 comics in exported JSON, got %v", exported["comics"])
	}
	if exported["version"] != "1.0" || exported["exportedAt"] == "" {
		t.Fatalf("missing version/exportedAt in exported JSON: %+v", exported)
	}
}

func TestUpdateCoverPreservesExistingCoverOnInvalidRequest(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	comicID := "cover-preserve-01"
	if _, err := store.DB().Exec(`
		INSERT INTO "Comic" ("id", "filename", "title", "pageCount", "type")
		VALUES (?, 'book.cbz', 'Cover Preserve', 10, 'comic')
	`, comicID); err != nil {
		t.Fatal(err)
	}

	cachePath := archive.ThumbnailCachePath(comicID)
	if err := archive.EnsureThumbnailParentDir(cachePath); err != nil {
		t.Fatal(err)
	}
	original := []byte("original-working-webp-cover")
	if err := os.WriteFile(cachePath, original, 0644); err != nil {
		t.Fatal(err)
	}

	// Send invalid URL scheme (400) — must NOT wipe existing cover
	wBadURL := performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/cover", map[string]interface{}{"url": "file:///etc/passwd"}, cookie)
	if wBadURL.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid URL scheme, got %d %s", wBadURL.Code, wBadURL.Body.String())
	}
	got, err := os.ReadFile(cachePath)
	if err != nil || string(got) != string(original) {
		t.Fatalf("expected existing cover to be preserved after 400 error, err=%v got=%q", err, string(got))
	}

	// Explicit reset must still clear the cover
	wReset := performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/cover", map[string]interface{}{"reset": true}, cookie)
	if wReset.Code != http.StatusOK {
		t.Fatalf("expected 200 on reset, got %d %s", wReset.Code, wReset.Body.String())
	}
	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatalf("expected cover to be deleted after explicit reset, err=%v", err)
	}
}
