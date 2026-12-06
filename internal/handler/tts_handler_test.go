package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/middleware"
	"github.com/nowen-reader/nowen-reader/internal/service"
)

// handlerFakeTTS 不联网的 Provider：音频内容可预测，便于断言缓存与分段。
type handlerFakeTTS struct {
	mu    sync.Mutex
	calls int
}

func (f *handlerFakeTTS) Name() string                      { return "fake" }
func (f *handlerFakeTTS) Fingerprint() string               { return "fake|handler" }
func (f *handlerFakeTTS) DefaultFormat() string             { return "mp3" }
func (f *handlerFakeTTS) SupportsFormat(format string) bool { return format == "mp3" }
func (f *handlerFakeTTS) ValidateVoice(voice string) error  { return nil }

func (f *handlerFakeTTS) Synthesize(ctx context.Context, req service.TTSSynthesisRequest) ([]byte, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	return []byte(fakeTTSAudio(req.Voice, req.Text)), nil
}

func (f *handlerFakeTTS) Voices(ctx context.Context, refresh bool) ([]service.TTSVoice, string, error) {
	return []service.TTSVoice{
		{ID: "zh-CN-XiaoxiaoNeural", Name: "晓晓", Locale: "zh-CN", Gender: "female"},
		{ID: "en-US-AvaMultilingualNeural", Name: "Ava", Locale: "en-US", Gender: "female"},
	}, "fake", nil
}

func (f *handlerFakeTTS) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func fakeTTSAudio(voice, text string) string { return "FAKE-MP3|" + voice + "|" + text }

// setupTTSTestRouter 隔离 DATA_DIR（TTS 配置、音频缓存、剧本）并注入假 Provider。
func setupTTSTestRouter(t *testing.T) (*gin.Engine, *handlerFakeTTS) {
	t.Helper()
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	fake := &handlerFakeTTS{}
	t.Cleanup(service.SetTTSProviderOverrideForTesting(fake))
	return r, fake
}

func performRawRequest(r *gin.Engine, method, path, body, cookie string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeJSON(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
}

func requireErrorCode(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("expected HTTP %d (%s), got %d: %s", status, code, w.Code, w.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	decodeJSON(t, w, &body)
	if body.Code != code {
		t.Fatalf("expected code %q, got %q: %s", code, body.Code, w.Body.String())
	}
}

func TestTTSRoutesRequireAuthAndAdmin(t *testing.T) {
	r, _ := setupTTSTestRouter(t)
	_ = registerAndLogin(t, r)
	_, userCookie := registerUserAndGetCookie(t, r, "listener", "password123", "Listener")

	for _, path := range []string{"/api/tts/status", "/api/tts/voices"} {
		if w := performRequest(r, http.MethodGet, path, nil); w.Code != http.StatusUnauthorized {
			t.Fatalf("GET %s without login: %d", path, w.Code)
		}
	}
	if w := performRequest(r, http.MethodPost, "/api/tts/synthesize", map[string]any{"text": "你好"}); w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous synthesize: %d", w.Code)
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/tts/config"},
		{http.MethodPut, "/api/tts/config"},
		{http.MethodPost, "/api/tts/test"},
		{http.MethodGet, "/api/tts/cache"},
		{http.MethodDelete, "/api/tts/cache"},
	} {
		if w := performAuthedRequest(r, tc.method, tc.path, map[string]any{}, userCookie); w.Code != http.StatusForbidden {
			t.Fatalf("%s %s as a normal user: expected 403, got %d", tc.method, tc.path, w.Code)
		}
	}
}

func TestTTSConfigEndpointsMaskAPIKey(t *testing.T) {
	r, _ := setupTTSTestRouter(t)
	adminCookie := registerAndLogin(t, r)
	const secret = "sk-live-abcdef1234567890"
	const masked = "sk-l****7890"

	type configResp struct {
		Provider    string  `json:"provider"`
		DefaultRate float64 `json:"defaultRate"`
		HasAPIKey   bool    `json:"hasApiKey"`
		OpenAI      struct {
			APIKey string `json:"apiKey"`
			Model  string `json:"model"`
		} `json:"openai"`
		Presets []struct {
			ID string `json:"id"`
		} `json:"presets"`
	}

	w := performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{
		"provider": "openai",
		"openai": map[string]any{
			"preset": "custom", "baseUrl": "https://tts.example.com/v1", "apiKey": secret, "model": "cosyvoice2",
			"voices": []string{"alice", "bob"}, "casting": map[string]any{"narrator": "alice", "male": []string{"bob"}},
		},
	}, adminCookie)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), secret) {
		t.Fatalf("PUT config: %d %s", w.Code, w.Body.String())
	}
	var put struct {
		Success bool       `json:"success"`
		Config  configResp `json:"config"`
	}
	decodeJSON(t, w, &put)
	if !put.Success || put.Config.OpenAI.APIKey != masked || !put.Config.HasAPIKey || put.Config.Provider != "openai" {
		t.Fatalf("PUT response = %+v", put)
	}
	if got := service.LoadTTSConfig().OpenAI.APIKey; got != secret {
		t.Fatalf("stored key = %q", got)
	}

	w = performAuthedRequest(r, http.MethodGet, "/api/tts/config", nil, adminCookie)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), secret) {
		t.Fatalf("GET config leaked or failed: %d %s", w.Code, w.Body.String())
	}
	var got configResp
	decodeJSON(t, w, &got)
	if got.OpenAI.APIKey != masked || !got.HasAPIKey || len(got.Presets) < 3 {
		t.Fatalf("GET config = %+v", got)
	}

	// 留空、或原样回传脱敏值，都不会覆盖原 Key。
	for _, body := range []map[string]any{
		{"defaultRate": 1.2, "openai": map[string]any{"apiKey": ""}},
		{"openai": map[string]any{"apiKey": masked}},
		{"openai": map[string]any{"model": "cosyvoice2-pro"}},
	} {
		if w := performAuthedRequest(r, http.MethodPut, "/api/tts/config", body, adminCookie); w.Code != http.StatusOK {
			t.Fatalf("PUT %v: %d %s", body, w.Code, w.Body.String())
		}
	}
	cfg := service.LoadTTSConfig()
	if cfg.OpenAI.APIKey != secret || cfg.DefaultRate != 1.2 || cfg.OpenAI.Model != "cosyvoice2-pro" || cfg.Provider != "openai" {
		t.Fatalf("merge semantics broken: key kept=%v rate=%v model=%q provider=%q", cfg.OpenAI.APIKey == secret, cfg.DefaultRate, cfg.OpenAI.Model, cfg.Provider)
	}

	// 非法配置：400 invalid_config，且不落盘。
	requireErrorCode(t, performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{"defaultRate": 9}, adminCookie), http.StatusBadRequest, "invalid_config")
	requireErrorCode(t, performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{"openai": map[string]any{"baseUrl": "ftp://x.example.com"}}, adminCookie), http.StatusBadRequest, "invalid_config")
	requireErrorCode(t, performRawRequest(r, http.MethodPut, "/api/tts/config", "{oops", adminCookie, nil), http.StatusBadRequest, "invalid_config")
	if service.LoadTTSConfig().DefaultRate != 1.2 {
		t.Fatal("rejected updates must not be persisted")
	}

	// clearApiKey 显式清空。
	w = performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{"clearApiKey": true}, adminCookie)
	decodeJSON(t, w, &put)
	if w.Code != http.StatusOK || put.Config.HasAPIKey || put.Config.OpenAI.APIKey != "" || service.LoadTTSConfig().OpenAI.APIKey != "" {
		t.Fatalf("clearApiKey: %d %s", w.Code, w.Body.String())
	}
}

func TestTTSSynthesizeEndpointCachesAudio(t *testing.T) {
	r, fake := setupTTSTestRouter(t)
	adminCookie := registerAndLogin(t, r)
	_, userCookie := registerUserAndGetCookie(t, r, "listener", "password123", "Listener")
	narrator := service.DefaultTTSConfig().Edge.Casting.Narrator
	body := map[string]any{"text": "你好，世界。", "emotion": "开心"}

	first := performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", body, userCookie)
	if first.Code != http.StatusOK {
		t.Fatalf("synthesize: %d %s", first.Code, first.Body.String())
	}
	h := first.Header()
	if h.Get("Content-Type") != "audio/mpeg" || h.Get("X-TTS-Cache") != "miss" || h.Get("X-TTS-Provider") != "fake" || h.Get("X-TTS-Voice") != narrator {
		t.Fatalf("first response headers = %v", h)
	}
	key := h.Get("X-TTS-Key")
	if len(key) != 32 || h.Get("ETag") != `"`+key+`"` || h.Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("cache headers = %v", h)
	}
	if first.Body.String() != fakeTTSAudio(narrator, "你好，世界。") {
		t.Fatalf("audio body = %q", first.Body.String())
	}

	second := performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", body, userCookie)
	if second.Code != http.StatusOK || second.Header().Get("X-TTS-Cache") != "hit" || second.Header().Get("X-TTS-Key") != key || second.Body.String() != first.Body.String() {
		t.Fatalf("second response: %d %v %q", second.Code, second.Header(), second.Body.String())
	}
	if fake.callCount() != 1 {
		t.Fatalf("provider calls = %d, want 1", fake.callCount())
	}

	// 命中缓存时支持 Range（<audio> 拖动进度）。
	raw, _ := json.Marshal(body)
	ranged := performRawRequest(r, http.MethodPost, "/api/tts/synthesize", string(raw), userCookie, map[string]string{"Range": "bytes=0-3"})
	if ranged.Code != http.StatusPartialContent || ranged.Body.String() != "FAKE" {
		t.Fatalf("range request: %d %q", ranged.Code, ranged.Body.String())
	}

	requireErrorCode(t, performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", map[string]any{"text": "  "}, userCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", map[string]any{"text": "快", "rate": 9}, userCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", map[string]any{"text": "……"}, userCookie), http.StatusBadRequest, "unspeakable_text")
	requireErrorCode(t, performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", map[string]any{"text": "格式", "format": "flac"}, userCookie), http.StatusBadRequest, "invalid_request")
	requireErrorCode(t, performRawRequest(r, http.MethodPost, "/api/tts/synthesize", "{", userCookie, nil), http.StatusBadRequest, "invalid_request")

	// 管理员关闭服务端合成。
	if w := performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{"enabled": false}, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("disable: %d %s", w.Code, w.Body.String())
	}
	requireErrorCode(t, performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", body, userCookie), http.StatusServiceUnavailable, "tts_disabled")

	// 仅限开通 AI 的用户。
	if w := performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{"enabled": true, "restrictToAIUsers": true}, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("restrict: %d %s", w.Code, w.Body.String())
	}
	requireErrorCode(t, performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", body, userCookie), http.StatusForbidden, "tts_forbidden")
	if w := performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", body, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("admin keeps access when restricted: %d %s", w.Code, w.Body.String())
	}
}

func TestTTSStatusAndVoicesEndpoints(t *testing.T) {
	r, _ := setupTTSTestRouter(t)
	adminCookie := registerAndLogin(t, r)
	_, userCookie := registerUserAndGetCookie(t, r, "listener", "password123", "Listener")

	// 先存一个带 Key 的配置，确认普通用户可见的接口不会泄露。
	if w := performAuthedRequest(r, http.MethodPut, "/api/tts/config", map[string]any{
		"openai": map[string]any{"apiKey": "sk-secret-status-123456", "baseUrl": "https://private-gateway.example.com/v1"},
	}, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("PUT config: %d %s", w.Code, w.Body.String())
	}

	w := performAuthedRequest(r, http.MethodGet, "/api/tts/status", nil, userCookie)
	if w.Code != http.StatusOK {
		t.Fatalf("status: %d %s", w.Code, w.Body.String())
	}
	for _, leaked := range []string{"sk-secret", "apiKey", "private-gateway"} {
		if strings.Contains(w.Body.String(), leaked) {
			t.Fatalf("status leaks %q: %s", leaked, w.Body.String())
		}
	}
	var status service.TTSStatus
	decodeJSON(t, w, &status)
	if !status.Enabled || !status.CanUse || status.Provider != "edge" || status.Format != "mp3" || status.MimeType != "audio/mpeg" || status.MaxTextLength != 3000 || status.Casting.Narrator == "" {
		t.Fatalf("status = %+v", status)
	}

	w = performAuthedRequest(r, http.MethodGet, "/api/tts/voices?locale=zh-cn", nil, userCookie)
	if w.Code != http.StatusOK {
		t.Fatalf("voices: %d %s", w.Code, w.Body.String())
	}
	var voices service.TTSVoiceList
	decodeJSON(t, w, &voices)
	if voices.Provider != "edge" || voices.Source != "fake" || len(voices.Voices) != 1 || voices.Voices[0].ID != "zh-CN-XiaoxiaoNeural" {
		t.Fatalf("voices = %+v", voices)
	}
	requireErrorCode(t, performAuthedRequest(r, http.MethodGet, "/api/tts/voices?provider=azure", nil, userCookie), http.StatusBadRequest, "invalid_request")
}

func TestTTSTestAndCacheEndpoints(t *testing.T) {
	r, fake := setupTTSTestRouter(t)
	adminCookie := registerAndLogin(t, r)
	narrator := service.DefaultTTSConfig().Edge.Casting.Narrator

	w := performAuthedRequest(r, http.MethodPost, "/api/tts/test", map[string]any{"text": "试听一下"}, adminCookie)
	if w.Code != http.StatusOK {
		t.Fatalf("test: %d %s", w.Code, w.Body.String())
	}
	var res struct {
		Success   bool   `json:"success"`
		Provider  string `json:"provider"`
		Voice     string `json:"voice"`
		MimeType  string `json:"mimeType"`
		Bytes     int    `json:"bytes"`
		LatencyMs int64  `json:"latencyMs"`
		Audio     string `json:"audio"`
	}
	decodeJSON(t, w, &res)
	const prefix = "data:audio/mpeg;base64,"
	if !res.Success || res.Provider != "fake" || res.Voice != narrator || !strings.HasPrefix(res.Audio, prefix) {
		t.Fatalf("test response = %+v", res)
	}
	audio, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(res.Audio, prefix))
	if err != nil || string(audio) != fakeTTSAudio(narrator, "试听一下") || res.Bytes != len(audio) {
		t.Fatalf("decoded audio = %q (%v)", audio, err)
	}

	// 空请求体使用默认试听文本；可携带未保存的配置做校验。
	if w := performAuthedRequest(r, http.MethodPost, "/api/tts/test", nil, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("test with empty body: %d %s", w.Code, w.Body.String())
	}
	w = performAuthedRequest(r, http.MethodPost, "/api/tts/test", map[string]any{"config": map[string]any{"defaultRate": 9}}, adminCookie)
	requireErrorCode(t, w, http.StatusBadRequest, "invalid_config")
	if strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatal("failed test must report success=false")
	}
	if service.LoadTTSConfig().DefaultRate != 1 {
		t.Fatal("testing a config must not save it")
	}

	var stats service.TTSCacheStats
	w = performAuthedRequest(r, http.MethodGet, "/api/tts/cache", nil, adminCookie)
	decodeJSON(t, w, &stats)
	if stats.Entries != 0 || stats.MaxBytes != 1024<<20 {
		t.Fatalf("test synthesis must bypass the cache: %+v", stats)
	}

	if w := performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", map[string]any{"text": "缓存我"}, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("synthesize: %d", w.Code)
	}
	decodeJSON(t, performAuthedRequest(r, http.MethodGet, "/api/tts/cache", nil, adminCookie), &stats)
	if stats.Entries != 1 || stats.Bytes == 0 {
		t.Fatalf("cache stats after synth = %+v", stats)
	}
	if w := performAuthedRequest(r, http.MethodDelete, "/api/tts/cache", nil, adminCookie); w.Code != http.StatusOK {
		t.Fatalf("clear cache: %d %s", w.Code, w.Body.String())
	}
	decodeJSON(t, performAuthedRequest(r, http.MethodGet, "/api/tts/cache", nil, adminCookie), &stats)
	if stats.Entries != 0 {
		t.Fatalf("cache not cleared: %+v", stats)
	}
	before := fake.callCount()
	w = performAuthedRequest(r, http.MethodPost, "/api/tts/synthesize", map[string]any{"text": "缓存我"}, adminCookie)
	if w.Header().Get("X-TTS-Cache") != "miss" || fake.callCount() != before+1 {
		t.Fatal("synthesis after clearing the cache must call the provider again")
	}
}

func TestServeTTSAudioReturnsRetryWhenFileVanished(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/x", bytes.NewReader(nil))
	serveTTSAudio(c, &service.TTSAudioResult{Key: "k", Path: "/nonexistent/tts/k.mp3", MimeType: "audio/mpeg"}, true)
	requireErrorCode(t, w, http.StatusServiceUnavailable, "tts_retry")
}
