package handler

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func makeTestPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 16; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDirectoryCoverListPreviewApplyAndSecurity(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())

	r := setupTestRouter(t)
	_ = registerAndLogin(t, r)

	rootDir := t.TempDir()
	outsideDir := t.TempDir()

	// Seed a nested directory containing 曹操残梦.mobi and multiple images.
	bookDir := filepath.Join(rootDir, "历史")
	if err := os.MkdirAll(bookDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, "曹操残梦.mobi"), []byte("dummy-mobi"), 0644); err != nil {
		t.Fatal(err)
	}
	matchedPNG := makeTestPNG(t, color.RGBA{R: 200, G: 80, B: 40, A: 255})
	coverPNG := makeTestPNG(t, color.RGBA{R: 40, G: 120, B: 200, A: 255})
	otherPNG := makeTestPNG(t, color.RGBA{R: 80, G: 180, B: 80, A: 255})

	// Deliberately use filenames that test sorting priority:
	// 1. exact stem match ("曹操残梦.png")
	// 2. common cover name ("cover.png")
	// 3. normal image ("aaa.png", "zzz.png")
	if err := os.WriteFile(filepath.Join(bookDir, "zzz.png"), otherPNG, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, "aaa.png"), otherPNG, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, "cover.png"), coverPNG, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, "曹操残梦.png"), matchedPNG, 0644); err != nil {
		t.Fatal(err)
	}
	// Hidden file, non-image, and subdirectory should all be ignored.
	if err := os.WriteFile(filepath.Join(bookDir, ".hidden.png"), otherPNG, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, "notes.txt"), []byte("text"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(bookDir, "subdir.png"), 0755); err != nil {
		t.Fatal(err)
	}

	// Symlink escaping outside library root must NOT be listed or readable.
	outsideImg := filepath.Join(outsideDir, "secret.png")
	if err := os.WriteFile(outsideImg, otherPNG, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideImg, filepath.Join(bookDir, "escape.png")); err != nil {
		t.Fatal(err)
	}

	const libID = "dir-cover-lib"
	const comicID = "dir-cover-book-01"
	if err := store.CreateLibrary(&model.Library{
		ID:            libID,
		Name:          "Directory Cover Test Library",
		Type:          "novel",
		RootPath:      rootDir,
		Enabled:       true,
		DefaultAccess: "private",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().Exec(`
		INSERT INTO "Comic" ("id", "filename", "title", "pageCount", "type", "libraryId")
		VALUES (?, '历史/曹操残梦.mobi', '曹操残梦', 10, 'novel', ?)
	`, comicID, libID); err != nil {
		t.Fatal(err)
	}

	// Create a manager user (canManage=true) and a view-only user (canManage=false).
	createUserSession := func(uid, cookie string, canManage bool) {
		if err := store.CreateUser(&model.User{
			ID:       uid,
			Username: uid,
			Password: "unused",
			Role:     "user",
		}); err != nil {
			t.Fatal(err)
		}
		if err := store.SetUserLibraryAccess(uid, []store.LibraryAccessReq{{
			LibraryID: libID,
			CanView:   true,
			CanManage: canManage,
		}}); err != nil {
			t.Fatal(err)
		}
		if err := store.CreateSession(&model.UserSession{
			ID:        cookie,
			UserID:    uid,
			ExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
	}

	const managerCookie = "dir-cover-manager-session"
	const viewerCookie = "dir-cover-viewer-session"
	createUserSession("dir-cover-manager", managerCookie, true)
	createUserSession("dir-cover-viewer", viewerCookie, false)

	// 1. View-only user must be rejected with 403 on list, preview, and cover apply.
	if w := performAuthedRequest(r, http.MethodGet, "/api/comics/"+comicID+"/directory-images", nil, viewerCookie); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer on directory-images, got %d %s", w.Code, w.Body.String())
	}
	if w := performAuthedRequest(r, http.MethodGet, "/api/comics/"+comicID+"/directory-image?name="+url.QueryEscape("曹操残梦.png"), nil, viewerCookie); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer on directory-image, got %d %s", w.Code, w.Body.String())
	}
	if w := performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/cover", map[string]interface{}{
		"directoryImage": "曹操残梦.png",
	}, viewerCookie); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer on cover update, got %d %s", w.Code, w.Body.String())
	}

	// 2. Manager lists directory images: exact match first, cover.png second, escape/hidden/non-images excluded.
	wList := performAuthedRequest(r, http.MethodGet, "/api/comics/"+comicID+"/directory-images", nil, managerCookie)
	if wList.Code != http.StatusOK {
		t.Fatalf("expected 200 on directory-images, got %d %s", wList.Code, wList.Body.String())
	}
	var listResp struct {
		Directory string `json:"directory"`
		Total     int    `json:"total"`
		Images    []struct {
			Name    string `json:"name"`
			Size    int64  `json:"size"`
			Matched bool   `json:"matched"`
		} `json:"images"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Directory != "历史" {
		t.Fatalf("expected relative directory '历史', got %q", listResp.Directory)
	}
	if listResp.Total != 4 || len(listResp.Images) != 4 {
		t.Fatalf("expected 4 images, got total=%d images=%+v", listResp.Total, listResp.Images)
	}
	expectedOrder := []string{"曹操残梦.png", "cover.png", "aaa.png", "zzz.png"}
	for i, want := range expectedOrder {
		if listResp.Images[i].Name != want {
			t.Fatalf("image[%d] = %q, want %q (all=%+v)", i, listResp.Images[i].Name, want, listResp.Images)
		}
	}
	if !listResp.Images[0].Matched || listResp.Images[1].Matched {
		t.Fatalf("expected only first image matched=true, got %+v", listResp.Images)
	}

	// 3. Preview image works and supports ETag 304.
	previewURL := "/api/comics/" + comicID + "/directory-image?name=" + url.QueryEscape("曹操残梦.png")
	wPreview := performAuthedRequest(r, http.MethodGet, previewURL, nil, managerCookie)
	if wPreview.Code != http.StatusOK {
		t.Fatalf("expected 200 on directory-image preview, got %d %s", wPreview.Code, wPreview.Body.String())
	}
	if ct := wPreview.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("expected image/png Content-Type, got %q", ct)
	}
	if !bytes.Equal(wPreview.Body.Bytes(), matchedPNG) {
		t.Fatalf("preview body mismatch")
	}
	etag := wPreview.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected ETag header")
	}
	req304 := httptest.NewRequest(http.MethodGet, previewURL, nil)
	req304.AddCookie(&http.Cookie{Name: "nowen_session", Value: managerCookie})
	req304.Header.Set("If-None-Match", etag)
	w304 := httptest.NewRecorder()
	r.ServeHTTP(w304, req304)
	if w304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 with matching ETag, got %d", w304.Code)
	}

	// 4. Apply directory image as cover.
	wApply := performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/cover", map[string]interface{}{
		"directoryImage": "曹操残梦.png",
	}, managerCookie)
	if wApply.Code != http.StatusOK {
		t.Fatalf("expected 200 applying directory cover, got %d %s", wApply.Code, wApply.Body.String())
	}
	cachePath := archive.ThumbnailCachePath(comicID)
	savedCover, err := os.ReadFile(cachePath)
	if err != nil || len(savedCover) == 0 {
		t.Fatalf("expected cover to be saved at %s, err=%v len=%d", cachePath, err, len(savedCover))
	}

	// 5. Security checks: path traversal, non-image, symlink escape, missing file.
	badInputs := []struct {
		name       string
		wantStatus int
	}{
		{"../secret.png", http.StatusBadRequest},
		{"subdir/cover.png", http.StatusBadRequest},
		{".hidden.png", http.StatusBadRequest},
		{"notes.txt", http.StatusBadRequest},
		{"曹操残梦.mobi", http.StatusBadRequest},
		{"escape.png", http.StatusBadRequest},
		{"missing.png", http.StatusNotFound},
	}
	for _, tc := range badInputs {
		wGet := performAuthedRequest(r, http.MethodGet, "/api/comics/"+comicID+"/directory-image?name="+url.QueryEscape(tc.name), nil, managerCookie)
		if wGet.Code != tc.wantStatus {
			t.Fatalf("GET directory-image %q: got %d, want %d (%s)", tc.name, wGet.Code, tc.wantStatus, wGet.Body.String())
		}
		wPost := performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/cover", map[string]interface{}{
			"directoryImage": tc.name,
		}, managerCookie)
		if wPost.Code != tc.wantStatus {
			t.Fatalf("POST cover directoryImage %q: got %d, want %d (%s)", tc.name, wPost.Code, tc.wantStatus, wPost.Body.String())
		}
	}

	// Verify existing cover remained intact after all failed attempts.
	stillCover, err := os.ReadFile(cachePath)
	if err != nil || !bytes.Equal(stillCover, savedCover) {
		t.Fatalf("expected existing cover to remain intact after rejected requests, err=%v", err)
	}
}
