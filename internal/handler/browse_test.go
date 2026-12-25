package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestBrowseDirsIncludesQuickPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)

	root := t.TempDir()
	comicsDir := filepath.Join(root, "comics")
	novelsDir := filepath.Join(root, "novels")
	accessibleDir := filepath.Join(root, "my-manga")
	extraDir := filepath.Join(root, "extra-books")
	missingDir := filepath.Join(root, "does-not-exist")
	for _, dir := range []string{comicsDir, novelsDir, accessibleDir, extraDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	t.Setenv("COMICS_DIR", comicsDir)
	t.Setenv("NOVELS_DIR", novelsDir)
	t.Setenv("NOWEN_ACCESSIBLE_PATHS", accessibleDir+string(os.PathListSeparator)+missingDir+string(os.PathListSeparator)+accessibleDir)
	t.Setenv("EXTRA_DIRS", extraDir+","+comicsDir)

	router := gin.New()
	h := NewBrowseHandler()
	router.GET("/api/browse-dirs", h.BrowseDirs)

	req := httptest.NewRequest(http.MethodGet, "/api/browse-dirs?path="+root, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Current    string      `json:"current"`
		Parent     string      `json:"parent"`
		Dirs       []DirEntry  `json:"dirs"`
		QuickPaths []QuickPath `json:"quickPaths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}

	if resp.Current != filepath.Clean(root) {
		t.Fatalf("expected current=%s, got %s", root, resp.Current)
	}
	if len(resp.Dirs) != 4 {
		t.Fatalf("expected 4 dirs, got %d", len(resp.Dirs))
	}

	found := make(map[string]QuickPath)
	for _, qp := range resp.QuickPaths {
		if _, dup := found[qp.Path]; dup {
			t.Fatalf("duplicate quick path returned: %s", qp.Path)
		}
		found[qp.Path] = qp
	}

	if qp, ok := found[accessibleDir]; !ok || qp.Kind != "accessible" {
		t.Fatalf("expected accessible quick path %s, got %+v", accessibleDir, found)
	}
	if qp, ok := found[extraDir]; !ok || qp.Kind != "accessible" {
		t.Fatalf("expected extra quick path %s, got %+v", extraDir, found)
	}
	if qp, ok := found[comicsDir]; !ok || qp.Kind != "library" {
		t.Fatalf("expected comics quick path %s, got %+v", comicsDir, found)
	}
	if qp, ok := found[novelsDir]; !ok || qp.Kind != "library" {
		t.Fatalf("expected novels quick path %s, got %+v", novelsDir, found)
	}
	if _, ok := found[missingDir]; ok {
		t.Fatalf("non-existent path %s must not appear in quickPaths", missingDir)
	}
}
