package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func TestUpdateCoverBlocksSSRFTargetsForLibraryManager(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")

	r := setupTestRouter(t)
	_ = registerAndLogin(t, r)

	const libID = "cover-ssrf-lib"
	const comicID = "cover-ssrf-01"
	if err := store.CreateLibrary(&model.Library{
		ID:            libID,
		Name:          "SSRF Test Library",
		Type:          "comic",
		RootPath:      t.TempDir(),
		Enabled:       true,
		DefaultAccess: "private",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().Exec(`
		INSERT INTO "Comic" ("id", "filename", "title", "pageCount", "type", "libraryId")
		VALUES (?, 'book.cbz', 'Cover SSRF', 10, 'comic', ?)
	`, comicID, libID); err != nil {
		t.Fatal(err)
	}

	// Create a non-admin user granted canManage access on the library (exact Issue #60 scenario).
	const managerID = "ssrf-manager"
	const managerCookie = "ssrf-manager-session"
	if err := store.CreateUser(&model.User{
		ID:       managerID,
		Username: managerID,
		Password: "unused",
		Role:     "user",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetUserLibraryAccess(managerID, []store.LibraryAccessReq{{
		LibraryID: libID,
		CanView:   true,
		CanManage: true,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateSession(&model.UserSession{
		ID:        managerCookie,
		UserID:    managerID,
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	// Seed an existing cover to make sure blocked SSRF attempts leave it intact.
	cachePath := archive.ThumbnailCachePath(comicID)
	if err := archive.EnsureThumbnailParentDir(cachePath); err != nil {
		t.Fatal(err)
	}
	originalCover := []byte("existing-cover-bytes")
	if err := os.WriteFile(cachePath, originalCover, 0644); err != nil {
		t.Fatal(err)
	}

	var hits atomic.Int32
	internalSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer internalSrv.Close()

	blockedURLs := []string{
		internalSrv.URL + "/internal-check",
		"http://localhost:8080/internal-check",
		"http://localhost.:8080/internal-check",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/secret.png",
		"http://100.64.0.1/secret.png",
		"http://[::1]:8080/internal-check",
		"http://[::ffff:127.0.0.1]:8080/internal-check",
	}

	for _, target := range blockedURLs {
		w := performAuthedRequest(r, http.MethodPost, "/api/comics/"+comicID+"/cover", map[string]interface{}{
			"url": target,
		}, managerCookie)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for SSRF URL %q, got %d %s", target, w.Code, w.Body.String())
		}
	}

	if hits.Load() != 0 {
		t.Fatalf("expected internal loopback server not to be contacted, got %d hit(s)", hits.Load())
	}

	gotCover, err := os.ReadFile(cachePath)
	if err != nil || string(gotCover) != string(originalCover) {
		t.Fatalf("expected existing cover to remain intact, err=%v got=%q", err, string(gotCover))
	}
}
