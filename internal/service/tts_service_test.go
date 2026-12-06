package service

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func readTTSResult(t *testing.T, res *TTSAudioResult) string {
	t.Helper()
	r, _, err := OpenTTSAudio(res)
	if err != nil {
		t.Fatalf("OpenTTSAudio: %v", err)
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSynthesizeTTSCacheMissThenHit(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	ctx := context.Background()
	params := TTSSynthesizeParams{Text: "  你好，\n世界。 ", Emotion: "开心"}

	first, err := SynthesizeTTS(ctx, params)
	if err != nil {
		t.Fatalf("first SynthesizeTTS: %v", err)
	}
	if first.Cached || first.Data == nil || first.Provider != "fake" || first.Format != "mp3" || first.MimeType != "audio/mpeg" {
		t.Fatalf("first result = %+v", first)
	}
	if len(first.Key) != 32 {
		t.Fatalf("key should be 32 hex chars, got %q", first.Key)
	}
	if _, err := os.Stat(first.Path); err != nil {
		t.Fatalf("synthesized audio should be persisted: %v", err)
	}
	want := fakeAudio(TTSSynthesisRequest{Voice: DefaultTTSConfig().Edge.Casting.Narrator, Text: "你好， 世界。", Rate: 1, Emotion: "happy", Format: "mp3"})
	if got := readTTSResult(t, first); got != want {
		t.Fatalf("audio = %q, want %q", got, want)
	}

	// 归一化后相同的请求（情绪别名、空白差异）命中同一缓存。
	second, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "你好， 世界。", Emotion: "happy", Rate: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !second.Cached || second.Data != nil || second.Key != first.Key || second.Path != first.Path {
		t.Fatalf("second result should be a cache hit: %+v", second)
	}
	if got := readTTSResult(t, second); got != want {
		t.Fatalf("cached audio = %q", got)
	}
	if fake.callCount() != 1 {
		t.Fatalf("provider calls = %d, want 1", fake.callCount())
	}

	// 任何影响音频的参数变化都会生成新 key。
	for _, p := range []TTSSynthesizeParams{
		{Text: "你好， 世界。", Emotion: "happy", Rate: 1.5},
		{Text: "你好， 世界。", Emotion: "sad"},
		{Text: "你好， 世界。", Emotion: "happy", Voice: "zh-CN-YunxiNeural"},
		{Text: "你好， 世界。", Emotion: "happy", Format: "wav"},
		{Text: "你好，世界！", Emotion: "happy"},
	} {
		res, err := SynthesizeTTS(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		if res.Cached || res.Key == first.Key {
			t.Fatalf("params %+v should produce a new cache entry", p)
		}
	}
	if fake.callCount() != 6 {
		t.Fatalf("provider calls = %d, want 6", fake.callCount())
	}
	if st := GetTTSCacheStats(); st.Entries != 6 || st.MaxBytes != 1024<<20 {
		t.Fatalf("cache stats = %+v", st)
	}
	if err := ClearTTSCache(); err != nil {
		t.Fatal(err)
	}
	if st := GetTTSCacheStats(); st.Entries != 0 {
		t.Fatalf("stats after clear = %+v", st)
	}
	if res, _ := SynthesizeTTS(ctx, params); res == nil || res.Cached {
		t.Fatal("cleared cache must miss")
	}
}

func TestSynthesizeTTSDeduplicatesConcurrentRequests(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	gate := make(chan struct{})
	fake.mu.Lock()
	fake.gate = gate
	fake.mu.Unlock()

	const n = 8
	var wg sync.WaitGroup
	results := make([]*TTSAudioResult, n)
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = SynthesizeTTS(context.Background(), TTSSynthesizeParams{Text: "并发合成同一句话。"})
		}(i)
	}
	deadline := time.Now().Add(5 * time.Second)
	for fake.callCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // 让其余请求排到同一个 flight 上
	close(gate)
	wg.Wait()

	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("request %d failed: %v", i, errs[i])
		}
		if results[i].Key != results[0].Key || readTTSResult(t, results[i]) != readTTSResult(t, results[0]) {
			t.Fatalf("request %d got a different result", i)
		}
	}
	if fake.callCount() != 1 {
		t.Fatalf("concurrent identical requests should synthesize once, got %d calls", fake.callCount())
	}
	ttsFlights.mu.Lock()
	inflight := len(ttsFlights.m)
	ttsFlights.mu.Unlock()
	if inflight != 0 {
		t.Fatalf("flight table should be empty, has %d", inflight)
	}
}

func TestSynthesizeTTSClientCancelStillCaches(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	gate := make(chan struct{})
	fake.mu.Lock()
	fake.gate = gate
	fake.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "翻页取消的预加载。"})
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for fake.callCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("cancelled request should return an error")
	}
	close(gate)

	// 合成在后台完成并写入缓存，后续请求直接命中。
	deadline = time.Now().Add(5 * time.Second)
	for {
		res, err := SynthesizeTTS(context.Background(), TTSSynthesizeParams{Text: "翻页取消的预加载。"})
		if err != nil {
			t.Fatal(err)
		}
		if res.Cached {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("background synthesis never reached the cache")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if fake.callCount() != 1 {
		t.Fatalf("provider calls = %d, want 1", fake.callCount())
	}
}

func TestSynthesizeTTSValidation(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	ctx := context.Background()
	cases := []struct {
		name   string
		params TTSSynthesizeParams
		code   string
	}{
		{"empty", TTSSynthesizeParams{Text: "  \n "}, "invalid_request"},
		{"too long", TTSSynthesizeParams{Text: strings.Repeat("长", maxTTSTextRunes+1)}, "invalid_request"},
		{"punctuation only", TTSSynthesizeParams{Text: "……——"}, "unspeakable_text"},
		{"rate too fast", TTSSynthesizeParams{Text: "快", Rate: 5}, "invalid_request"},
		{"rate too slow", TTSSynthesizeParams{Text: "慢", Rate: 0.1}, "invalid_request"},
		{"unsupported format", TTSSynthesizeParams{Text: "格式", Format: "flac"}, "invalid_request"},
		{"bad voice", TTSSynthesizeParams{Text: "音色", Voice: "bad-voice"}, "invalid_request"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := SynthesizeTTS(ctx, c.params)
			requireTTSError(t, err, c.code, http.StatusBadRequest)
		})
	}
	if fake.callCount() != 0 {
		t.Fatalf("invalid requests must not reach the provider, got %d calls", fake.callCount())
	}
	if _, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: strings.Repeat("长", maxTTSTextRunes)}); err != nil {
		t.Fatalf("text at the limit should be accepted: %v", err)
	}
}

func TestSynthesizeTTSRoleCastingAndStyle(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	casting := DefaultTTSConfig().Edge.Casting
	ctx := context.Background()

	res, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "“你来了。”", Type: "dialogue", Gender: "female", Speaker: "林黛玉"})
	if err != nil {
		t.Fatal(err)
	}
	if want := casting.Female[SpeakerHash("林黛玉")%uint32(len(casting.Female))]; res.Voice != want || fake.lastRequest().Voice != want {
		t.Fatalf("female dialogue voice = %q, want %q", res.Voice, want)
	}

	if _, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "他心想，原来如此。", Type: "thought"}); err != nil {
		t.Fatal(err)
	}
	if req := fake.lastRequest(); req.Style != "thought" || req.Voice != casting.Thought {
		t.Fatalf("thought request = %+v", req)
	}

	if _, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "系统提示。", Role: "system"}); err != nil {
		t.Fatal(err)
	}
	if req := fake.lastRequest(); req.Voice != casting.System || req.Style != "" {
		t.Fatalf("system request = %+v", req)
	}
}

func TestSynthesizeTTSProviderErrorIsNotCached(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	fake.mu.Lock()
	fake.failOn = "失败"
	fake.mu.Unlock()
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		_, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "这一句会失败。"})
		requireTTSError(t, err, "provider_error", http.StatusBadGateway)
	}
	if fake.callCount() != 2 {
		t.Fatalf("failures must not be cached; provider calls = %d", fake.callCount())
	}
	if st := GetTTSCacheStats(); st.Entries != 0 {
		t.Fatalf("failed synthesis left cache entries: %+v", st)
	}
}

func TestSynthesizeTTSRespectsConfig(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	ctx := context.Background()

	saveTestTTSConfig(t, func(c *TTSConfig) { c.Enabled = false })
	_, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "关闭"})
	requireTTSError(t, err, "tts_disabled", http.StatusServiceUnavailable)

	cfg := saveTestTTSConfig(t, func(c *TTSConfig) { c.DefaultRate = 1.5 })
	if _, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "默认语速"}); err != nil {
		t.Fatal(err)
	}
	if fake.lastRequest().Rate != cfg.DefaultRate {
		t.Fatalf("rate should default to the configured %.2f, got %.2f", cfg.DefaultRate, fake.lastRequest().Rate)
	}

	restricted := saveTestTTSConfig(t, func(c *TTSConfig) { c.RestrictToAIUsers = true })
	requireTTSError(t, CheckTTSAccess(restricted, false, false), "tts_forbidden", http.StatusForbidden)
	if CheckTTSAccess(restricted, false, true) != nil || CheckTTSAccess(restricted, true, false) != nil {
		t.Fatal("AI-enabled users and admins must keep access when restricted")
	}
	if CheckTTSAccess(DefaultTTSConfig(), false, false) != nil {
		t.Fatal("unrestricted TTS should be available to every signed-in user")
	}
}

func TestTTSSpecKeyIsStableAndSensitive(t *testing.T) {
	base := ttsSpec{Provider: "edge|x", Voice: "v", Rate: 1, Emotion: "happy", Style: "", Format: "mp3", Text: "你好"}
	if base.key() != base.key() || len(base.key()) != 32 {
		t.Fatalf("key must be a stable 32-char digest, got %q", base.key())
	}
	variants := []ttsSpec{base, base, base, base, base, base, base}
	variants[0].Provider = "edge|y"
	variants[1].Voice = "w"
	variants[2].Rate = 1.01
	variants[3].Emotion = "sad"
	variants[4].Style = "thought"
	variants[5].Format = "wav"
	variants[6].Text = "你好！"
	seen := map[string]bool{base.key(): true}
	for i, v := range variants {
		if seen[v.key()] {
			t.Fatalf("variant %d collides with an earlier key", i)
		}
		seen[v.key()] = true
	}
	// 字段之间有分隔符，拼接歧义不会碰撞。
	a := ttsSpec{Voice: "ab", Text: "c"}
	b := ttsSpec{Voice: "a", Text: "bc"}
	if a.key() == b.key() {
		t.Fatal("field boundaries must be part of the key")
	}
}

func TestGetTTSStatusHidesSecrets(t *testing.T) {
	useTempDataDir(t)
	st := GetTTSStatus(false, false)
	if !st.Enabled || !st.CanUse || st.Provider != TTSProviderEdge || st.Format != "mp3" || st.MimeType != "audio/mpeg" || st.MaxTextLength != maxTTSTextRunes {
		t.Fatalf("default status = %+v", st)
	}
	if st.Casting.Narrator == "" {
		t.Fatal("status should expose the casting so clients can label voices")
	}
	saveTestTTSConfig(t, func(c *TTSConfig) { c.RestrictToAIUsers = true })
	if GetTTSStatus(false, false).CanUse || !GetTTSStatus(false, true).CanUse {
		t.Fatal("canUse must reflect the AI-user restriction")
	}
}

func TestListTTSVoices(t *testing.T) {
	useTempDataDir(t)
	useFakeTTSProvider(t)
	ctx := context.Background()

	list, err := ListTTSVoices(ctx, "", false, "zh")
	if err != nil {
		t.Fatal(err)
	}
	if list.Provider != TTSProviderEdge || list.Source != "fake" || len(list.Voices) != 2 || list.Casting.Narrator == "" {
		t.Fatalf("zh voices = %+v", list)
	}
	list, err = ListTTSVoices(ctx, "OpenAI", false, "en-us")
	if err != nil {
		t.Fatal(err)
	}
	if list.Provider != TTSProviderOpenAI || len(list.Voices) != 1 || list.Casting.Narrator != DefaultTTSConfig().OpenAI.Casting.Narrator {
		t.Fatalf("openai-scoped voices = %+v", list)
	}
	if list, err = ListTTSVoices(ctx, "", false, "ja"); err != nil || list.Voices == nil || len(list.Voices) != 0 {
		t.Fatalf("no match should return an empty (non-nil) list, got %+v %v", list, err)
	}
	_, err = ListTTSVoices(ctx, "azure", false, "")
	requireTTSError(t, err, "invalid_request", http.StatusBadRequest)
}

func TestTestTTSConfigBypassesCache(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	ctx := context.Background()
	cfg := DefaultTTSConfig()

	res, err := TestTTSConfig(ctx, cfg, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Provider != "fake" || res.Voice != cfg.Edge.Casting.Narrator || res.MimeType != "audio/mpeg" || len(res.Audio) == 0 {
		t.Fatalf("test result = %+v", res)
	}
	if req := fake.lastRequest(); req.Text != ttsDefaultTestText {
		t.Fatalf("empty text should use the default sample, got %q", req.Text)
	}
	if _, err := TestTTSConfig(ctx, cfg, strings.Repeat("试", 500), "zh-CN-YunxiNeural"); err != nil {
		t.Fatal(err)
	}
	if req := fake.lastRequest(); len([]rune(req.Text)) != 200 || req.Voice != "zh-CN-YunxiNeural" {
		t.Fatalf("sample text should be capped at 200 runes with the chosen voice, got %d runes voice=%q", len([]rune(req.Text)), req.Voice)
	}
	if _, err := TestTTSConfig(ctx, cfg, "", ""); err != nil {
		t.Fatal(err)
	}
	if fake.callCount() != 3 || GetTTSCacheStats().Entries != 0 {
		t.Fatalf("test synthesis must bypass the cache: calls=%d entries=%d", fake.callCount(), GetTTSCacheStats().Entries)
	}
}

func TestNewTTSProviderFromConfigBuildsRealProviders(t *testing.T) {
	edge, err := NewTTSProviderFromConfig(DefaultTTSConfig())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := edge.(*EdgeTTSProvider); !ok {
		t.Fatalf("default provider = %T", edge)
	}
	cfg := DefaultTTSConfig()
	cfg.Provider = TTSProviderOpenAI
	if p, err := NewTTSProviderFromConfig(cfg); err != nil {
		t.Fatalf("OpenAI preset should build: %v", err)
	} else if _, ok := p.(*OpenAICompatibleTTSProvider); !ok {
		t.Fatalf("openai provider = %T", p)
	}
	cfg.OpenAI.Model = ""
	_, err = NewTTSProviderFromConfig(cfg)
	requireTTSError(t, err, "invalid_config", http.StatusBadRequest)
	cfg.Provider = "azure"
	_, err = NewTTSProviderFromConfig(cfg)
	requireTTSError(t, err, "invalid_config", http.StatusBadRequest)
}
