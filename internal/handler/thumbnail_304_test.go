package handler

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/archive"
	"github.com/nowen-reader/nowen-reader/internal/config"
	"github.com/nowen-reader/nowen-reader/internal/middleware"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

func TestGetThumbnail304PreCheck(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	// Create a comic whose archive does NOT exist on disk.
	// If GetThumbnail falls through to service.GetComicThumbnail, it returns 404.
	comicID := "thumb-304-comic"
	if _, err := store.DB().Exec(`
		INSERT INTO "Comic" ("id", "filename", "title", "coverAspectRatio")
		VALUES (?, ?, ?, ?)
	`, comicID, "missing-on-disk.cbz", "Thumb 304 Test", 0.72); err != nil {
		t.Fatalf("insert comic failed: %v", err)
	}

	thumbDir := config.GetThumbnailsDir()
	if err := os.MkdirAll(thumbDir, 0o755); err != nil {
		t.Fatalf("MkdirAll thumbnails dir: %v", err)
	}
	cachePath := filepath.Join(thumbDir, archive.ThumbnailCacheName(comicID))
	if err := os.WriteFile(cachePath, []byte("fake-webp-thumbnail-bytes"), 0o644); err != nil {
		t.Fatalf("WriteFile thumbnail cache: %v", err)
	}
	stat, err := os.Stat(cachePath)
	if err != nil {
		t.Fatalf("Stat thumbnail cache: %v", err)
	}
	expectedETag := thumbnailETagFromStat(stat)

	// 1. Matching If-None-Match + CoverAspectRatio > 0 => immediate 304 without calling GetComicThumbnail.
	req, _ := http.NewRequest(http.MethodGet, "/api/comics/"+comicID+"/thumbnail", nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: cookie})
	req.Header.Set("If-None-Match", expectedETag)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d (body=%q)", w.Code, w.Body.String())
	}
	if w.Body.Len() != 0 {
		t.Fatalf("expected empty body for 304, got %d bytes", w.Body.Len())
	}
	if got := w.Header().Get("ETag"); got != expectedETag {
		t.Fatalf("expected ETag %q, got %q", expectedETag, got)
	}
	if got := w.Header().Get("Cache-Control"); got != "public, max-age=300, must-revalidate" {
		t.Fatalf("unexpected Cache-Control %q", got)
	}
	if got := w.Header().Get("Vary"); got != "" {
		t.Fatalf("expected empty Vary header for public cache, got %q", got)
	}

	// 2. Private image cache context must preserve private Cache-Control and Vary headers on 304.
	privateRouter := gin.New()
	imgHandler := NewImageHandler()
	privateRouter.GET("/api/comics/:id/thumbnail", func(c *gin.Context) {
		c.Set(contextKeyPrivateImageCache, true)
		imgHandler.GetThumbnail(c)
	})
	privReq, _ := http.NewRequest(http.MethodGet, "/api/comics/"+comicID+"/thumbnail", nil)
	privReq.Header.Set("If-None-Match", expectedETag)
	privW := httptest.NewRecorder()
	privateRouter.ServeHTTP(privW, privReq)

	if privW.Code != http.StatusNotModified {
		t.Fatalf("expected 304 for private thumbnail pre-check, got %d", privW.Code)
	}
	if got := privW.Header().Get("ETag"); got != expectedETag {
		t.Fatalf("expected private ETag %q, got %q", expectedETag, got)
	}
	if got := privW.Header().Get("Cache-Control"); got != "private, max-age=300, must-revalidate" {
		t.Fatalf("expected private Cache-Control, got %q", got)
	}
	if got := privW.Header().Get("Vary"); got != "Authorization, Cookie" {
		t.Fatalf("expected Vary Authorization, Cookie, got %q", got)
	}

	// 3. Mismatched If-None-Match must NOT short-circuit to 304 (falls through to GetComicThumbnail -> 404).
	missReq, _ := http.NewRequest(http.MethodGet, "/api/comics/"+comicID+"/thumbnail", nil)
	missReq.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: cookie})
	missReq.Header.Set("If-None-Match", `"stale-etag"`)
	missW := httptest.NewRecorder()
	r.ServeHTTP(missW, missReq)
	if missW.Code != http.StatusNotFound {
		t.Fatalf("expected fallback to GetComicThumbnail (404 for missing archive) on ETag mismatch, got %d", missW.Code)
	}

	// 4. CoverAspectRatio == 0 must NOT short-circuit to 304 so aspect ratio backfill still runs.
	zeroAspectID := "thumb-zero-aspect"
	if _, err := store.DB().Exec(`
		INSERT INTO "Comic" ("id", "filename", "title", "coverAspectRatio")
		VALUES (?, ?, ?, ?)
	`, zeroAspectID, "missing-zero-aspect.cbz", "Zero Aspect Test", 0); err != nil {
		t.Fatalf("insert zero aspect comic: %v", err)
	}
	zeroCachePath := filepath.Join(thumbDir, archive.ThumbnailCacheName(zeroAspectID))
	if err := os.WriteFile(zeroCachePath, []byte("fake-webp-bytes-2"), 0o644); err != nil {
		t.Fatalf("WriteFile zero aspect cache: %v", err)
	}
	zeroStat, err := os.Stat(zeroCachePath)
	if err != nil {
		t.Fatalf("Stat zero aspect cache: %v", err)
	}
	zeroReq, _ := http.NewRequest(http.MethodGet, "/api/comics/"+zeroAspectID+"/thumbnail", nil)
	zeroReq.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: cookie})
	zeroReq.Header.Set("If-None-Match", thumbnailETagFromStat(zeroStat))
	zeroW := httptest.NewRecorder()
	r.ServeHTTP(zeroW, zeroReq)
	if zeroW.Code != http.StatusNotFound {
		t.Fatalf("expected CoverAspectRatio==0 to bypass 304 pre-check and call GetComicThumbnail (404), got %d", zeroW.Code)
	}
}
