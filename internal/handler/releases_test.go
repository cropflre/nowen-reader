package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReleaseFetcherAPISuccessAndCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/repos/cropflre/nowen-reader/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", `"v131"`)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name":     "v1.3.1",
			"name":         "v1.3.1",
			"html_url":     "https://github.com/cropflre/nowen-reader/releases/tag/v1.3.1",
			"published_at": "2026-12-19T14:56:37Z",
			"assets": []map[string]any{
				{
					"name":                 "nowen-reader-v1.3.1-arm64-v8a.apk",
					"size":                 27332566,
					"content_type":         "application/vnd.android.package-archive",
					"browser_download_url": "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-arm64-v8a.apk",
				},
			},
		})
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	fetcher := newReleaseFetcher("cropflre", "nowen-reader", srv.URL, srv.URL, "", 15*time.Minute, 5*time.Minute, nil)
	fetcher.now = func() time.Time { return now }

	first := fetcher.GetLatest(context.Background())
	if !first.Available || first.Version != "1.3.1" || first.Tag != "v1.3.1" || len(first.Assets) != 1 {
		t.Fatalf("unexpected first payload: %+v", first)
	}

	// Second call within TTL must hit cache.
	second := fetcher.GetLatest(context.Background())
	if !second.Available || second.Version != "1.3.1" {
		t.Fatalf("unexpected cached payload: %+v", second)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit while cached, got %d", hits.Load())
	}
}

func TestReleaseFetcherETag304AndStaleFallback(t *testing.T) {
	var mode atomic.Int32 // 0 = 200, 1 = 304, 2 = 500
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case 0:
			w.Header().Set("ETag", `"etag-1"`)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v1.3.1",
				"html_url": "https://github.com/cropflre/nowen-reader/releases/tag/v1.3.1",
				"assets": []map[string]any{
					{
						"name":                 "nowen-reader-v1.3.1-arm64-v8a.apk",
						"size":                 1024,
						"browser_download_url": "https://github.com/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-arm64-v8a.apk",
					},
				},
			})
		case 1:
			if r.Header.Get("If-None-Match") != `"etag-1"` {
				t.Errorf("expected If-None-Match header, got %q", r.Header.Get("If-None-Match"))
			}
			w.WriteHeader(http.StatusNotModified)
		default:
			http.Error(w, "rate limited", http.StatusForbidden)
		}
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	fetcher := newReleaseFetcher("cropflre", "nowen-reader", srv.URL, srv.URL, "", 10*time.Minute, 2*time.Minute, nil)
	fetcher.now = func() time.Time { return now }

	p1 := fetcher.GetLatest(context.Background())
	if !p1.Available || p1.Version != "1.3.1" {
		t.Fatalf("initial fetch failed: %+v", p1)
	}

	// Expire cache and return 304.
	mode.Store(1)
	now = now.Add(11 * time.Minute)
	p2 := fetcher.GetLatest(context.Background())
	if !p2.Available || p2.Version != "1.3.1" || len(p2.Assets) != 1 {
		t.Fatalf("304 refresh failed: %+v", p2)
	}

	// Expire cache again and fail both API and HTML fallback -> stale-while-error returns last success.
	mode.Store(2)
	now = now.Add(11 * time.Minute)
	p3 := fetcher.GetLatest(context.Background())
	if !p3.Available || p3.Version != "1.3.1" {
		t.Fatalf("stale fallback failed: %+v", p3)
	}
}

func TestReleaseFetcherHTMLFallbackAndDedup(t *testing.T) {
	var apiHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/cropflre/nowen-reader/releases/latest":
			apiHits.Add(1)
			time.Sleep(30 * time.Millisecond)
			http.Error(w, "API rate limit exceeded", http.StatusForbidden)
		case "/cropflre/nowen-reader/releases/latest":
			http.Redirect(w, r, "/cropflre/nowen-reader/releases/tag/v1.3.1", http.StatusFound)
		case "/cropflre/nowen-reader/releases/tag/v1.3.1":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html>release v1.3.1</html>"))
		case "/cropflre/nowen-reader/releases/expanded_assets/v1.3.1":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`
				<div>
					<a href="/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-arm64-v8a.apk">arm64</a>
					<a href="/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-arm64-v8a.apk">duplicate</a>
					<a href="/other/repo/releases/download/v1.3.1/evil.apk">ignored</a>
					<a href="/cropflre/nowen-reader/releases/download/v1.3.1/nowen-reader-v1.3.1-armeabi-v7a.apk">armv7</a>
				</div>
			`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	fetcher := newReleaseFetcher("cropflre", "nowen-reader", srv.URL, srv.URL, "", 15*time.Minute, 5*time.Minute, nil)

	var wg sync.WaitGroup
	results := make([]LatestReleasePayload, 4)
	for i := range results {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = fetcher.GetLatest(context.Background())
		}(i)
	}
	wg.Wait()

	if apiHits.Load() != 1 {
		t.Fatalf("expected concurrent callers to share 1 upstream request, got %d", apiHits.Load())
	}
	for i, res := range results {
		if !res.Available || res.Version != "1.3.1" || len(res.Assets) != 2 {
			t.Fatalf("result %d unexpected: %+v", i, res)
		}
		if res.Assets[0].Name != "nowen-reader-v1.3.1-arm64-v8a.apk" {
			t.Fatalf("result %d unexpected first asset: %+v", i, res.Assets[0])
		}
	}
}

func TestReleaseFetcherUnavailableWhenBothFail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	fetcher := newReleaseFetcher("cropflre", "nowen-reader", srv.URL, srv.URL, "", 15*time.Minute, 5*time.Minute, nil)
	res := fetcher.GetLatest(context.Background())
	if res.Available {
		t.Fatalf("expected unavailable payload, got %+v", res)
	}
	if res.Reason == "" {
		t.Fatalf("expected failure reason to be populated")
	}
}

func TestReleaseFetcherContributorsCacheAndBotFilter(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/repos/cropflre/nowen-reader/contributors" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", `"contrib-1"`)
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"login":         "cropflre",
				"avatar_url":    "https://avatars.githubusercontent.com/u/21305704?v=4",
				"html_url":      "https://github.com/cropflre",
				"type":          "User",
				"contributions": 695,
			},
			{
				"login":         "dependabot[bot]",
				"avatar_url":    "https://avatars.githubusercontent.com/in/29110?v=4",
				"html_url":      "https://github.com/apps/dependabot",
				"type":          "Bot",
				"contributions": 12,
			},
			{
				"login":         "zoffyultraman",
				"avatar_url":    "https://avatars.githubusercontent.com/u/18696463?v=4",
				"html_url":      "https://github.com/zoffyultraman",
				"type":          "User",
				"contributions": 181,
			},
		})
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	fetcher := newReleaseFetcher("cropflre", "nowen-reader", srv.URL, srv.URL, "", 15*time.Minute, 5*time.Minute, nil)
	fetcher.now = func() time.Time { return now }

	p1 := fetcher.GetContributors(context.Background())
	if !p1.Available || len(p1.Contributors) != 2 {
		t.Fatalf("expected 2 non-bot contributors, got %+v", p1)
	}
	if p1.Contributors[0].Login != "cropflre" || p1.Contributors[1].Login != "zoffyultraman" {
		t.Fatalf("unexpected contributors order/content: %+v", p1.Contributors)
	}

	// Second call within TTL must hit cache.
	p2 := fetcher.GetContributors(context.Background())
	if !p2.Available || len(p2.Contributors) != 2 {
		t.Fatalf("unexpected cached contributors: %+v", p2)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit while cached, got %d", hits.Load())
	}
}
