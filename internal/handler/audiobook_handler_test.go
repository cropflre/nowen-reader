package handler

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/model"
	"github.com/nowen-reader/nowen-reader/internal/service"
	"github.com/nowen-reader/nowen-reader/internal/store"
)

const audiobookTestNovel = "第一章 起点\n“你来了。”\n……\n他点点头，转身离去。\n第二章 远行\n她望着他的背影。\n"

type manifestResp struct {
	ComicID      string `json:"comicId"`
	ChapterIndex int    `json:"chapterIndex"`
	Source       string `json:"source"`
	ContentHash  string `json:"contentHash"`
	SegmentCount int    `json:"segmentCount"`
	CachedCount  int    `json:"cachedCount"`
	Warning      string `json:"warning"`
	TTS          struct {
		Enabled  bool    `json:"enabled"`
		Provider string  `json:"provider"`
		Format   string  `json:"format"`
		MimeType string  `json:"mimeType"`
		Rate     float64 `json:"rate"`
	} `json:"tts"`
	Segments []struct {
		Index        int    `json:"index"`
		Type         string `json:"type"`
		Text         string `json:"text"`
		PauseAfterMs int    `json:"pauseAfterMs"`
		Voice        string `json:"voice"`
		AudioKey     string `json:"audioKey"`
		AudioURL     string `json:"audioUrl"`
		Cached       bool   `json:"cached"`
	} `json:"segments"`
}

// setupAudiobookLibraries 建立私有与公开两个小说书库，各放一本相同内容的 TXT。
func setupAudiobookLibraries(t *testing.T) {
	t.Helper()
	t.Cleanup(service.InvalidateAllCaches)
	for _, lib := range []struct{ id, access, file, comic string }{
		{"ab-private-lib", "private", "secret.txt", "ab-secret"},
		{"ab-public-lib", "public", "open.txt", "ab-open"},
	} {
		dir := t.TempDir()
		if err := store.CreateLibrary(&model.Library{ID: lib.id, Name: lib.id, Type: "novel", RootPath: dir, Enabled: true, DefaultAccess: lib.access}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, lib.file), []byte(audiobookTestNovel), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := store.DB().Exec(`INSERT INTO "Comic" ("id", "filename", "title", "type", "libraryId", "relativePath") VALUES (?, ?, ?, 'novel', ?, ?)`,
			lib.comic, lib.file, lib.comic, lib.id, lib.file); err != nil {
			t.Fatal(err)
		}
	}
}

func getManifest(t *testing.T, r *gin.Engine, path, cookie string) manifestResp {
	t.Helper()
	w := performAuthedRequest(r, http.MethodGet, path, nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, w.Code, w.Body.String())
	}
	var m manifestResp
	decodeJSON(t, w, &m)
	return m
}

func TestAudiobookManifestAndSegmentAudioEndpoints(t *testing.T) {
	r, fake := setupTTSTestRouter(t)
	adminCookie := registerAndLogin(t, r)
	_, userCookie := registerUserAndGetCookie(t, r, "listener", "password123", "Listener")
	setupAudiobookLibraries(t)

	base := "/api/comics/ab-secret/chapter/0/audiobook"

	// 书库权限：普通用户无权访问私有书库；未登录 401。
	for _, path := range []string{base + "/manifest", base + "/audio/0"} {
		if w := performAuthedRequest(r, http.MethodGet, path, nil, userCookie); w.Code != http.StatusForbidden {
			t.Fatalf("GET %s as an outsider: expected 403, got %d", path, w.Code)
		}
		if w := performRequest(r, http.MethodGet, path, nil); w.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s anonymously: expected 401, got %d", path, w.Code)
		}
	}

	m := getManifest(t, r, base+"/manifest", adminCookie)
	if m.ComicID != "ab-secret" || m.Source != "plain" || !m.TTS.Enabled || m.TTS.Provider != "fake" || m.TTS.MimeType != "audio/mpeg" || m.Warning != "" {
		t.Fatalf("manifest = %+v", m)
	}
	if m.SegmentCount < 2 || m.SegmentCount != len(m.Segments) || m.CachedCount != 0 {
		t.Fatalf("segments = %+v", m.Segments)
	}
	for i, seg := range m.Segments {
		if seg.Index != i || seg.AudioKey == "" || !strings.HasPrefix(seg.AudioURL, base+"/audio/") || seg.Text == "……" {
			t.Fatalf("segment %d = %+v", i, seg)
		}
	}

	// 逐段音频：首次合成、二次命中；带 k 的 URL 可永久缓存。
	seg0 := m.Segments[0]
	w := performAuthedRequest(r, http.MethodGet, seg0.AudioURL, nil, adminCookie)
	if w.Code != http.StatusOK || w.Header().Get("X-TTS-Cache") != "miss" || w.Header().Get("Content-Type") != "audio/mpeg" ||
		w.Header().Get("Cache-Control") != "private, max-age=31536000, immutable" || w.Body.String() != fakeTTSAudio(seg0.Voice, seg0.Text) {
		t.Fatalf("segment audio: %d %v %q", w.Code, w.Header(), w.Body.String())
	}
	if w := performAuthedRequest(r, http.MethodGet, seg0.AudioURL, nil, adminCookie); w.Code != http.StatusOK || w.Header().Get("X-TTS-Cache") != "hit" {
		t.Fatalf("second fetch should hit the cache: %d %v", w.Code, w.Header())
	}
	again := getManifest(t, r, base+"/manifest", adminCookie)
	if !again.Segments[0].Cached || again.CachedCount != 1 || again.Segments[0].AudioKey != seg0.AudioKey {
		t.Fatalf("manifest should reflect the cached segment: %+v", again.Segments[0])
	}

	// 兼容 .mp3 后缀；不带 k 时不可永久缓存。
	u, _ := url.Parse(seg0.AudioURL)
	if w := performAuthedRequest(r, http.MethodGet, base+"/audio/0.mp3?"+u.RawQuery, nil, adminCookie); w.Code != http.StatusOK {
		t.Fatalf(".mp3 suffix: %d %s", w.Code, w.Body.String())
	}
	if w := performAuthedRequest(r, http.MethodGet, base+"/audio/0", nil, adminCookie); w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("keyless fetch: %d %v", w.Code, w.Header())
	}

	// 清单过期（章节内容或配置变了）：409，客户端重新拉清单。
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/audio/0?k=00000000000000000000000000000000", nil, adminCookie), http.StatusConflict, "manifest_stale")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/audio/99?k="+seg0.AudioKey, nil, adminCookie), http.StatusConflict, "manifest_stale")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/audio/99", nil, adminCookie), http.StatusNotFound, "segment_not_found")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/audio/abc", nil, adminCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/audio/-1", nil, adminCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, "/api/comics/ab-secret/chapter/99/audiobook/manifest", nil, adminCookie), http.StatusNotFound, "chapter_not_found")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, "/api/comics/ab-secret/chapter/x/audiobook/manifest", nil, adminCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/manifest?source=llm", nil, adminCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/manifest?rate=9", nil, adminCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, base+"/manifest?format=flac", nil, adminCookie), http.StatusBadRequest, "invalid_request")

	// 语速参数进入 key 与 URL，按 URL 请求即可合成对应版本。
	fast := getManifest(t, r, base+"/manifest?rate=1.25", adminCookie)
	if fast.TTS.Rate != 1.25 || fast.Segments[0].AudioKey == seg0.AudioKey || !strings.Contains(fast.Segments[0].AudioURL, "rate=1.25") {
		t.Fatalf("rate manifest = %+v", fast.Segments[0])
	}
	if w := performAuthedRequest(r, http.MethodGet, fast.Segments[0].AudioURL, nil, adminCookie); w.Code != http.StatusOK || w.Header().Get("X-TTS-Key") != fast.Segments[0].AudioKey {
		t.Fatalf("rate audio: %d %v", w.Code, w.Header())
	}

	// 公开书库的普通用户：可以听；请求 AI 剧本但无 AI 权限时不消耗 Token。
	pub := "/api/comics/ab-open/chapter/0/audiobook"
	pm := getManifest(t, r, pub+"/manifest?source=ai", userCookie)
	if pm.Warning != "ai_not_permitted" || pm.Source != "plain" || pm.ContentHash != m.ContentHash {
		t.Fatalf("public manifest for a normal user = %+v", pm)
	}
	if am := getManifest(t, r, pub+"/manifest?source=ai", adminCookie); am.Warning != "ai_unavailable" || am.Source != "plain" {
		t.Fatalf("admin without AI configured = %+v", am)
	}
	// 相同文本与参数跨书共享缓存。
	if w := performAuthedRequest(r, http.MethodGet, pm.Segments[0].AudioURL, nil, userCookie); w.Code != http.StatusOK || w.Header().Get("X-TTS-Cache") != "hit" {
		t.Fatalf("normal user audio: %d %v", w.Code, w.Header())
	}

	// 关闭服务端 TTS：清单仍可用于端侧朗读（无 audioUrl），音频接口 503。
	if w := performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{"enabled": false}, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("disable TTS: %d", w.Code)
	}
	off := getManifest(t, r, pub+"/manifest", userCookie)
	if off.TTS.Enabled || len(off.Segments) == 0 {
		t.Fatalf("manifest with TTS disabled = %+v", off)
	}
	for _, seg := range off.Segments {
		if seg.AudioURL != "" || seg.AudioKey != "" {
			t.Fatalf("disabled TTS must not advertise audio: %+v", seg)
		}
	}
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, pub+"/audio/0", nil, userCookie), http.StatusServiceUnavailable, "tts_disabled")

	if fake.callCount() != 2 {
		t.Fatalf("provider calls = %d, want 2 (one per distinct rate)", fake.callCount())
	}
}

func TestAudiobookPrepareRequiresLibraryAccess(t *testing.T) {
	r, _ := setupTTSTestRouter(t)
	_ = registerAndLogin(t, r)
	userID, userCookie := registerUserAndGetCookie(t, r, "ai-reader", "password123", "AI Reader")
	if _, err := store.DB().Exec(`UPDATE "User" SET "aiEnabled" = 1 WHERE "id" = ?`, userID); err != nil {
		t.Fatal(err)
	}
	setupAudiobookLibraries(t)

	// 有 AI 权限但无书库权限：此前会直接返回私有书的正文分段，现在必须 403。
	w := performAuthedRequest(r, http.MethodPost, "/api/comics/ab-secret/chapter/0/audiobook/prepare", map[string]any{"includeRecap": false}, userCookie)
	if w.Code != http.StatusForbidden {
		t.Fatalf("prepare on an inaccessible book: expected 403, got %d %s", w.Code, w.Body.String())
	}

	// 有权限的书：AI 未配置时回退为规则分段（保持原有响应结构）。
	w = performAuthedRequest(r, http.MethodPost, "/api/comics/ab-open/chapter/0/audiobook/prepare", map[string]any{"includeRecap": false}, userCookie)
	if w.Code != http.StatusOK {
		t.Fatalf("prepare: %d %s", w.Code, w.Body.String())
	}
	var res struct {
		Source   string                     `json:"source"`
		Error    string                     `json:"error"`
		Cached   bool                       `json:"cached"`
		Segments []service.AudiobookSegment `json:"segments"`
	}
	decodeJSON(t, w, &res)
	if res.Source != "fallback" || res.Error == "" || len(res.Segments) == 0 {
		t.Fatalf("fallback prepare = %+v", res)
	}
	for _, seg := range res.Segments {
		if seg.Text == "……" || seg.PauseAfterMs <= 0 {
			t.Fatalf("fallback segments should be speakable with pauses: %+v", seg)
		}
	}

	// 没有 AI 权限的用户仍被 AIRequired 拦截。
	_, plainCookie := registerUserAndGetCookie(t, r, "plain-reader", "password123", "Plain")
	if w := performAuthedRequest(r, http.MethodPost, "/api/comics/ab-open/chapter/0/audiobook/prepare", nil, plainCookie); w.Code != http.StatusForbidden {
		t.Fatalf("prepare without AI access: expected 403, got %d", w.Code)
	}
}
