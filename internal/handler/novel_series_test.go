package handler

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nowen-reader/nowen-reader/internal/service"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func TestNovelLibraryOptionalDirectorySeriesLifecycle(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	root := t.TempDir()
	workDir := filepath.Join(root, "碧血剑")
	if err := os.MkdirAll(workDir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"01.碧血剑.txt", "02.碧血剑.txt", "03.碧血剑.txt"} {
		content := "第1章 开篇\n\n这是" + name + "的正文内容。\n"
		if err := os.WriteFile(filepath.Join(workDir, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Create a normal novel library (seriesEnabled defaults to false).
	w := performAuthedRequest(r, http.MethodPost, "/api/admin/libraries", map[string]interface{}{
		"name":          "Novel Flat",
		"type":          "novel",
		"rootPath":      root,
		"defaultAccess": "public",
	}, cookie)
	if w.Code != http.StatusCreated {
		t.Fatalf("create novel library = %d %s", w.Code, w.Body.String())
	}
	var createResp struct {
		Library struct {
			ID            string `json:"id"`
			SeriesEnabled bool   `json:"seriesEnabled"`
			SeriesDepth   int    `json:"seriesDepth"`
		} `json:"library"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createResp); err != nil {
		t.Fatal(err)
	}
	libID := createResp.Library.ID
	if createResp.Library.SeriesEnabled || createResp.Library.SeriesDepth != 1 {
		t.Fatalf("expected default novel seriesEnabled=false depth=1, got %+v", createResp.Library)
	}

	if _, _, err := service.SyncLibraryByID(libID); err != nil {
		t.Fatalf("SyncLibraryByID: %v", err)
	}

	// Shelf should show 3 separate novels when seriesEnabled is false.
	w = performAuthedRequest(r, http.MethodGet, "/api/comics?seriesView=true&libraryId="+libID, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/comics = %d %s", w.Code, w.Body.String())
	}
	var listResp struct {
		Total  int `json:"total"`
		Comics []struct {
			ID         string `json:"id"`
			Title      string `json:"title"`
			Type       string `json:"type"`
			ComicCount int    `json:"comicCount"`
		} `json:"comics"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Total != 3 || len(listResp.Comics) != 3 {
		t.Fatalf("disabled novel series should show 3 standalone items, got total=%d len=%d", listResp.Total, len(listResp.Comics))
	}
	firstComicID := listResp.Comics[0].ID

	// Single comic detail should have empty seriesId while disabled.
	w = performAuthedRequest(r, http.MethodGet, "/api/comics/"+firstComicID, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/comics/:id = %d %s", w.Code, w.Body.String())
	}
	var detailResp struct {
		ID       string `json:"id"`
		SeriesID string `json:"seriesId"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &detailResp); err != nil {
		t.Fatal(err)
	}
	if detailResp.SeriesID != "" {
		t.Fatalf("expected empty seriesId when novel seriesEnabled=false, got %q", detailResp.SeriesID)
	}

	// 2. Preview enabling directory series on this novel library.
	w = performAuthedRequest(r, http.MethodPost, "/api/admin/libraries/"+libID+"/series-layout-preview", map[string]interface{}{
		"seriesDepth":   1,
		"seriesEnabled": true,
	}, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("series-layout-preview for novel = %d %s", w.Code, w.Body.String())
	}
	var previewResp struct {
		NewSeriesCount int    `json:"newSeriesCount"`
		NewShelfCount  int    `json:"newShelfCount"`
		SourceRevision string `json:"sourceRevision"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &previewResp); err != nil {
		t.Fatal(err)
	}
	if previewResp.NewSeriesCount != 1 || previewResp.NewShelfCount != 1 {
		t.Fatalf("expected preview newSeriesCount=1 newShelfCount=1, got %+v", previewResp)
	}

	// 3. Enable seriesEnabled=true on the novel library.
	w = performAuthedRequest(r, http.MethodPut, "/api/admin/libraries/"+libID, map[string]interface{}{
		"seriesEnabled":          true,
		"seriesDepth":            1,
		"expectedSourceRevision": previewResp.SourceRevision,
	}, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("enable novel seriesEnabled = %d %s", w.Code, w.Body.String())
	}

	// AutoGroupByDirectory must skip novel libraries with seriesEnabled=true.
	createdGroups, err := store.AutoGroupByDirectory()
	if err != nil {
		t.Fatalf("AutoGroupByDirectory: %v", err)
	}
	if createdGroups != 0 {
		t.Fatalf("expected AutoGroupByDirectory to skip series-enabled novel library, created=%d", createdGroups)
	}

	// Bookshelf should now collapse the 3 files into 1 "碧血剑" directory work card!
	w = performAuthedRequest(r, http.MethodGet, "/api/comics?seriesView=true&libraryId="+libID, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/comics after enable = %d %s", w.Code, w.Body.String())
	}
	listResp = struct {
		Total  int `json:"total"`
		Comics []struct {
			ID         string `json:"id"`
			Title      string `json:"title"`
			Type       string `json:"type"`
			ComicCount int    `json:"comicCount"`
		} `json:"comics"`
	}{}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Total != 1 || len(listResp.Comics) != 1 {
		t.Fatalf("expected 1 collapsed novel series card, got total=%d comics=%+v", listResp.Total, listResp.Comics)
	}
	card := listResp.Comics[0]
	if !strings.HasPrefix(card.ID, store.SeriesShelfIDPrefix) || card.Title != "碧血剑" || card.Type != "novel" || card.ComicCount != 3 {
		t.Fatalf("unexpected collapsed novel series card: %+v", card)
	}
	seriesID := strings.TrimPrefix(card.ID, store.SeriesShelfIDPrefix)

	// Single comic detail now exposes seriesId so the novel reader can load volumes.
	w = performAuthedRequest(r, http.MethodGet, "/api/comics/"+firstComicID, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/comics/:id after enable = %d %s", w.Code, w.Body.String())
	}
	detailResp = struct {
		ID       string `json:"id"`
		SeriesID string `json:"seriesId"`
	}{}
	if err := json.Unmarshal(w.Body.Bytes(), &detailResp); err != nil {
		t.Fatal(err)
	}
	if detailResp.SeriesID != seriesID {
		t.Fatalf("comic detail seriesId = %q, want %q", detailResp.SeriesID, seriesID)
	}

	// Series detail endpoint returns contentType="novel" and all 3 ordered volumes.
	w = performAuthedRequest(r, http.MethodGet, "/api/series/"+seriesID, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/series/:id = %d %s", w.Code, w.Body.String())
	}
	var seriesDetailResp struct {
		Series struct {
			ContentType string `json:"contentType"`
			Title       string `json:"title"`
			ItemCount   int    `json:"itemCount"`
		} `json:"series"`
		Unsectioned []struct {
			Comic struct {
				ID string `json:"id"`
			} `json:"comic"`
		} `json:"unsectioned"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &seriesDetailResp); err != nil {
		t.Fatal(err)
	}
	if seriesDetailResp.Series.ContentType != "novel" || seriesDetailResp.Series.Title != "碧血剑" || len(seriesDetailResp.Unsectioned) != 3 {
		t.Fatalf("unexpected series detail: %+v", seriesDetailResp)
	}

	// 4. Turn seriesEnabled back off -> shelf returns to 3 standalone books.
	w = performAuthedRequest(r, http.MethodPut, "/api/admin/libraries/"+libID, map[string]interface{}{
		"seriesEnabled": false,
	}, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("disable novel seriesEnabled = %d %s", w.Code, w.Body.String())
	}
	w = performAuthedRequest(r, http.MethodGet, "/api/comics?seriesView=true&libraryId="+libID, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/comics after disable = %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Total != 3 {
		t.Fatalf("after disabling seriesEnabled, expected 3 standalone items, got %d", listResp.Total)
	}
}

func TestNovelLibraryMultiDepthDirectoriesAndSeries(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	root := t.TempDir()
	workDir := filepath.Join(root, "武侠", "碧血剑")
	if err := os.MkdirAll(workDir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"01.碧血剑.txt", "02.碧血剑.txt"} {
		if err := os.WriteFile(filepath.Join(workDir, name), []byte("第1章\n正文\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	w := performAuthedRequest(r, http.MethodPost, "/api/admin/libraries", map[string]interface{}{
		"name":          "Novel Depth 2",
		"type":          "novel",
		"seriesEnabled": true,
		"seriesDepth":   2,
		"rootPath":      root,
		"defaultAccess": "public",
	}, cookie)
	if w.Code != http.StatusCreated {
		t.Fatalf("create depth=2 novel lib = %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Library struct {
			ID            string `json:"id"`
			SeriesEnabled bool   `json:"seriesEnabled"`
			SeriesDepth   int    `json:"seriesDepth"`
		} `json:"library"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Library.SeriesEnabled || resp.Library.SeriesDepth != 2 {
		t.Fatalf("unexpected library config: %+v", resp.Library)
	}
	libID := resp.Library.ID

	if _, _, err := service.SyncLibraryByID(libID); err != nil {
		t.Fatalf("SyncLibraryByID: %v", err)
	}

	// Directory listing returns top-level category "武侠" with 1 logical work.
	w = performAuthedRequest(r, http.MethodGet, "/api/libraries/"+libID+"/directories", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /directories = %d %s", w.Code, w.Body.String())
	}
	var dirResp struct {
		SeriesDepth       int `json:"seriesDepth"`
		MaxDirectoryDepth int `json:"maxDirectoryDepth"`
		Directories       []struct {
			Name      string `json:"name"`
			WorkCount int    `json:"workCount"`
		} `json:"directories"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &dirResp); err != nil {
		t.Fatal(err)
	}
	if dirResp.SeriesDepth != 2 || dirResp.MaxDirectoryDepth != 1 || len(dirResp.Directories) != 1 || dirResp.Directories[0].Name != "武侠" || dirResp.Directories[0].WorkCount != 1 {
		t.Fatalf("unexpected directory listing: %+v", dirResp)
	}

	// Filtering shelf by directoryPath="武侠" returns the collapsed "碧血剑" novel work.
	w = performAuthedRequest(r, http.MethodGet, "/api/comics?seriesView=true&libraryIds="+libID+"&directoryPath="+url.QueryEscape("武侠"), nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/comics by directory = %d %s", w.Code, w.Body.String())
	}
	var shelfResp struct {
		Total  int `json:"total"`
		Comics []struct {
			ID         string `json:"id"`
			Title      string `json:"title"`
			ComicCount int    `json:"comicCount"`
		} `json:"comics"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &shelfResp); err != nil {
		t.Fatal(err)
	}
	if shelfResp.Total != 1 || len(shelfResp.Comics) != 1 || shelfResp.Comics[0].Title != "碧血剑" || shelfResp.Comics[0].ComicCount != 2 {
		t.Fatalf("unexpected directory shelf response: %+v", shelfResp)
	}
}
