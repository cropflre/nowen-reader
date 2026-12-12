package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/service"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func buildSampleTxtChapters(count int) string {
	var sb strings.Builder
	for i := 1; i <= count; i++ {
		sb.WriteString(fmt.Sprintf("第%d章 章节标题%d\n\n", i, i))
		sb.WriteString(fmt.Sprintf("这是第%d章的正文内容，用于测试连载小说原地追加章节后的同步更新逻辑。\n\n", i))
	}
	return sb.String()
}

func TestTxtNovelInPlaceChapterAppendSyncsAcrossAllPaths(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	root := t.TempDir()
	lib := &model.Library{
		ID:            "novel-issue59-lib",
		Name:          "Issue 59 Novel Library",
		Type:          "novel",
		RootPath:      root,
		Enabled:       true,
		DefaultAccess: "public",
		ScanEnabled:   true,
	}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatalf("CreateLibrary failed: %v", err)
	}

	txtPath := filepath.Join(root, "连载测试小说.txt")
	if err := os.WriteFile(txtPath, []byte(buildSampleTxtChapters(3)), 0644); err != nil {
		t.Fatalf("write initial txt: %v", err)
	}

	// 1. Initial library sync + first pages load resolves 3 chapters.
	added, removed, err := service.SyncLibraryByID(lib.ID)
	if err != nil {
		t.Fatalf("initial SyncLibraryByID failed: %v", err)
	}
	if added != 1 || removed != 0 {
		t.Fatalf("initial sync added=%d removed=%d, want 1/0", added, removed)
	}

	comicID, err := store.FindComicIDByLibraryPath(lib.ID, "连载测试小说.txt")
	if err != nil || comicID == "" {
		t.Fatalf("FindComicIDByLibraryPath failed: id=%q err=%v", comicID, err)
	}

	w := performAuthedRequest(r, http.MethodGet, "/api/comics/"+comicID+"/pages", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("initial GET /pages = %d %s", w.Code, w.Body.String())
	}
	comic, err := store.GetComicByID(comicID)
	if err != nil || comic == nil {
		t.Fatalf("GetComicByID: %v", err)
	}
	if comic.PageCount != 3 {
		t.Fatalf("initial pageCount = %d, want 3", comic.PageCount)
	}

	// Set user reading progress + favorite + dummy md5Hash to ensure in-place
	// refreshes preserve user data while clearing stale md5Hash.
	if err := store.UpdateReadingProgressWithPosition(comicID, 1, 3, nil, ""); err != nil {
		t.Fatalf("UpdateReadingProgressWithPosition: %v", err)
	}
	if _, err := store.DB().Exec(`UPDATE "Comic" SET "isFavorite" = 1, "md5Hash" = 'stale-md5' WHERE "id" = ?`, comicID); err != nil {
		t.Fatalf("seed favorite/md5: %v", err)
	}

	// 2. Append 2 chapters (3 -> 5) and open GET /pages: DB pageCount & fileSize must sync immediately.
	if err := os.WriteFile(txtPath, []byte(buildSampleTxtChapters(5)), 0644); err != nil {
		t.Fatalf("write 5 chapters: %v", err)
	}
	w = performAuthedRequest(r, http.MethodGet, "/api/comics/"+comicID+"/pages", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /pages after append = %d %s", w.Code, w.Body.String())
	}
	stat5, _ := os.Stat(txtPath)
	comic, _ = store.GetComicByID(comicID)
	if comic.PageCount != 5 || comic.FileSize != stat5.Size() {
		t.Fatalf("after GET /pages: pageCount=%d fileSize=%d, want 5 / %d", comic.PageCount, comic.FileSize, stat5.Size())
	}
	if !comic.IsFavorite || comic.LastReadPage != 1 {
		t.Fatalf("user state must be preserved: isFavorite=%v lastReadPage=%d", comic.IsFavorite, comic.LastReadPage)
	}
	var md5Hash string
	if err := store.DB().QueryRow(`SELECT COALESCE("md5Hash", '') FROM "Comic" WHERE "id" = ?`, comicID).Scan(&md5Hash); err != nil {
		t.Fatalf("query md5Hash: %v", err)
	}
	if md5Hash != "" {
		t.Fatalf("expected stale md5Hash to be cleared, got %q", md5Hash)
	}

	// 3. Append 2 more chapters (5 -> 7) and run SyncLibraryByID: fileSize diff refreshes in place.
	if err := os.WriteFile(txtPath, []byte(buildSampleTxtChapters(7)), 0644); err != nil {
		t.Fatalf("write 7 chapters: %v", err)
	}
	added, removed, err = service.SyncLibraryByID(lib.ID)
	if err != nil {
		t.Fatalf("second SyncLibraryByID failed: %v", err)
	}
	if added != 0 || removed != 0 {
		t.Fatalf("in-place update should not add/remove records: added=%d removed=%d", added, removed)
	}
	comic, _ = store.GetComicByID(comicID)
	if comic.PageCount != 7 {
		t.Fatalf("after SyncLibraryByID: pageCount=%d, want 7", comic.PageCount)
	}

	// 4. Append 1 more chapter (7 -> 8) and call POST /api/sync (ForceSync): must report updated=1.
	if err := os.WriteFile(txtPath, []byte(buildSampleTxtChapters(8)), 0644); err != nil {
		t.Fatalf("write 8 chapters: %v", err)
	}
	w = performAuthedRequest(r, http.MethodPost, "/api/sync", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/sync = %d %s", w.Code, w.Body.String())
	}
	var syncResp struct {
		Success bool `json:"success"`
		Result  struct {
			Updated int `json:"updated"`
		} `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &syncResp); err != nil {
		t.Fatalf("decode /api/sync response: %v", err)
	}
	if syncResp.Result.Updated != 1 {
		t.Fatalf("sync result.updated = %d, want 1", syncResp.Result.Updated)
	}
	comic, _ = store.GetComicByID(comicID)
	if comic.PageCount != 8 {
		t.Fatalf("after POST /api/sync: pageCount=%d, want 8", comic.PageCount)
	}

	// 5. Append 1 more chapter (8 -> 9) and trigger fsnotify.Write path (RefreshComicByAbsolutePath).
	if err := os.WriteFile(txtPath, []byte(buildSampleTxtChapters(9)), 0644); err != nil {
		t.Fatalf("write 9 chapters: %v", err)
	}
	refreshRes, found, err := service.RefreshComicByAbsolutePath(txtPath)
	if err != nil || !found || refreshRes == nil {
		t.Fatalf("RefreshComicByAbsolutePath failed: found=%v res=%+v err=%v", found, refreshRes, err)
	}
	if !refreshRes.Changed || refreshRes.PrevPageCount != 8 || refreshRes.PageCount != 9 {
		t.Fatalf("unexpected fsnotify refresh result: %+v", refreshRes)
	}

	// 6. Append 1 more chapter (9 -> 10) and call POST /api/comics/:id/refresh-file.
	if err := os.WriteFile(txtPath, []byte(buildSampleTxtChapters(10)), 0644); err != nil {
		t.Fatalf("write 10 chapters: %v", err)
	}
	w = performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/refresh-file", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /refresh-file = %d %s", w.Code, w.Body.String())
	}
	var refreshResp struct {
		Success       bool `json:"success"`
		PageCount     int  `json:"pageCount"`
		PrevPageCount int  `json:"prevPageCount"`
		Changed       bool `json:"changed"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &refreshResp); err != nil {
		t.Fatalf("decode /refresh-file response: %v", err)
	}
	if !refreshResp.Success || !refreshResp.Changed || refreshResp.PrevPageCount != 9 || refreshResp.PageCount != 10 {
		t.Fatalf("unexpected /refresh-file response: %+v", refreshResp)
	}

	// Calling /refresh-file again with no file change reports changed=false and keeps pageCount=10.
	w = performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/refresh-file", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("second POST /refresh-file = %d %s", w.Code, w.Body.String())
	}
	refreshResp = struct {
		Success       bool `json:"success"`
		PageCount     int  `json:"pageCount"`
		PrevPageCount int  `json:"prevPageCount"`
		Changed       bool `json:"changed"`
	}{}
	if err := json.Unmarshal(w.Body.Bytes(), &refreshResp); err != nil {
		t.Fatal(err)
	}
	if refreshResp.Changed || refreshResp.PageCount != 10 {
		t.Fatalf("expected unchanged=false & pageCount=10, got %+v", refreshResp)
	}
}

func TestRefreshComicFileRespectsCustomTxtChapterRule(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	root := t.TempDir()
	lib := &model.Library{
		ID:            "novel-custom-rule-lib",
		Name:          "Custom Rule Library",
		Type:          "novel",
		RootPath:      root,
		Enabled:       true,
		DefaultAccess: "public",
		ScanEnabled:   true,
	}
	if err := store.CreateLibrary(lib); err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}

	makeCustomTxt := func(n int) string {
		var sb strings.Builder
		for i := 1; i <= n; i++ {
			sb.WriteString(fmt.Sprintf("=== 卷%d ===\n这里是自定义分章规则的内容第 %d 段。\n\n", i, i))
		}
		return sb.String()
	}

	txtPath := filepath.Join(root, "自定义分章.txt")
	if err := os.WriteFile(txtPath, []byte(makeCustomTxt(2)), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.SyncLibraryByID(lib.ID); err != nil {
		t.Fatal(err)
	}
	comicID, err := store.FindComicIDByLibraryPath(lib.ID, "自定义分章.txt")
	if err != nil || comicID == "" {
		t.Fatalf("FindComicIDByLibraryPath: %q %v", comicID, err)
	}

	rule, err := store.CreateNovelChapterRule("Custom Equals Heading", `^===\s*卷\d+\s*===`)
	if err != nil {
		t.Fatalf("CreateNovelChapterRule: %v", err)
	}
	w := performAuthedRequest(r, http.MethodPut, "/api/comics/"+comicID+"/chapter-rule", map[string]string{
		"ruleId": rule.ID,
	}, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT /chapter-rule = %d %s", w.Code, w.Body.String())
	}

	// Append 2 more custom-heading chapters (2 -> 4) and sync the library.
	if err := os.WriteFile(txtPath, []byte(makeCustomTxt(4)), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.SyncLibraryByID(lib.ID); err != nil {
		t.Fatalf("SyncLibraryByID after custom append: %v", err)
	}

	comic, _ := store.GetComicByID(comicID)
	if comic.PageCount != 4 {
		t.Fatalf("expected custom TXT rule pageCount=4 after SyncLibraryByID, got %d", comic.PageCount)
	}
}
