package service

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func plainChapter(content string) *ChapterContent {
	return &ChapterContent{Title: "第一章", Content: content, MimeType: "text/plain"}
}

func manifestOpts(mutate func(*AudiobookManifestOptions)) AudiobookManifestOptions {
	opts := AudiobookManifestOptions{Source: "auto", MultiVoice: true}
	if mutate != nil {
		mutate(&opts)
	}
	return opts
}

func TestParseAudiobookManifestOptions(t *testing.T) {
	opts, err := ParseAudiobookManifestOptions(url.Values{})
	if err != nil || opts.Source != "auto" || !opts.MultiVoice || opts.Rate != 0 || opts.Format != "" || opts.Voice != "" {
		t.Fatalf("defaults = %+v %v", opts, err)
	}
	opts, err = ParseAudiobookManifestOptions(url.Values{
		"source": {"AI"}, "voice": {" zh-CN-YunxiNeural "}, "rate": {"1.234"}, "format": {"MP3"}, "multiVoice": {"0"},
	})
	if err != nil || opts.Source != "ai" || opts.Voice != "zh-CN-YunxiNeural" || opts.Rate != 1.23 || opts.Format != "mp3" || opts.MultiVoice {
		t.Fatalf("parsed = %+v %v", opts, err)
	}
	for _, q := range []url.Values{
		{"source": {"llm"}},
		{"rate": {"abc"}},
		{"rate": {"0.2"}},
		{"rate": {"NaN"}},
		{"voice": {strings.Repeat("v", 201)}},
	} {
		_, err := ParseAudiobookManifestOptions(q)
		requireTTSError(t, err, "invalid_request", http.StatusBadRequest)
	}
}

func TestBuildAudiobookManifestPlainTextWithAudio(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	chapter := plainChapter("第一章 风起\n“你来了。”\n……\n他点点头。")

	m, err := BuildAudiobookManifest("book/1", 0, chapter, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != 1 || m.ComicID != "book/1" || m.Title != "第一章" || m.Source != "plain" || m.Warning != "" {
		t.Fatalf("manifest header = %+v", m)
	}
	if m.ContentHash != ContentHash(PlainTextFromChapter(chapter.Content, chapter.MimeType)) {
		t.Fatal("contentHash must match the hash used for persisted scripts")
	}
	tts := m.TTS
	if !tts.Enabled || tts.Provider != "fake" || tts.Format != "mp3" || tts.MimeType != "audio/mpeg" || tts.Rate != 1 || !tts.MultiVoice || tts.Casting == nil {
		t.Fatalf("tts = %+v", tts)
	}

	wantText := []string{"第一章 风起", "“你来了。”", "他点点头。"}
	wantParagraph := []int{0, 1, 3}
	if m.SegmentCount != len(wantText) || len(m.Segments) != len(wantText) {
		t.Fatalf("segments = %+v", m.Segments)
	}
	for i, seg := range m.Segments {
		if seg.Index != i || seg.Text != wantText[i] || seg.Paragraph != wantParagraph[i] {
			t.Fatalf("segment %d = %+v", i, seg)
		}
		if len(seg.AudioKey) != 32 || seg.Voice == "" || seg.Cached || seg.VoiceRole != VoiceRoleNarrator {
			t.Fatalf("segment %d audio = %+v", i, seg)
		}
		u, err := url.Parse(seg.AudioURL)
		if err != nil {
			t.Fatal(err)
		}
		wantPath := "/api/comics/book%2F1/chapter/0/audiobook/audio/" + string(rune('0'+i))
		if u.EscapedPath() != wantPath || u.Query().Get("k") != seg.AudioKey || u.Query().Get("source") != "plain" || u.Query().Has("rate") {
			t.Fatalf("segment %d audioUrl = %q (path %q)", i, seg.AudioURL, u.EscapedPath())
		}
	}
	if m.Segments[1].Type != "dialogue" || m.Segments[1].PauseAfterMs != speechPauseParagraph {
		t.Fatalf("dialogue segment = %+v", m.Segments[1])
	}

	// 清单是确定性的：重建得到相同的 key（逐段音频接口据此校验）。
	again, err := BuildAudiobookManifest("book/1", 0, chapter, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	for i := range m.Segments {
		if again.Segments[i].AudioKey != m.Segments[i].AudioKey || again.Segments[i].AudioURL != m.Segments[i].AudioURL {
			t.Fatalf("segment %d not deterministic", i)
		}
	}

	ctx := context.Background()
	res, err := SynthesizeAudiobookSegment(ctx, m, 1)
	if err != nil || res.Cached || res.Key != m.Segments[1].AudioKey {
		t.Fatalf("segment synth = %+v %v", res, err)
	}
	if req := fake.lastRequest(); req.Text != "“你来了。”" || req.Rate != 1 {
		t.Fatalf("segment request = %+v", req)
	}
	// 与 /api/tts/synthesize 共用缓存：相同参数直接命中。
	direct, err := SynthesizeTTS(ctx, TTSSynthesizeParams{Text: "“你来了。”", Type: "dialogue"})
	if err != nil || !direct.Cached || direct.Key != res.Key {
		t.Fatalf("manifest audio should share the TTS cache: %+v %v", direct, err)
	}

	cached, err := BuildAudiobookManifest("book/1", 0, chapter, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !cached.Segments[1].Cached || cached.Segments[0].Cached || cached.CachedCount != 1 {
		t.Fatalf("cached flags = %+v (count %d)", cached.Segments, cached.CachedCount)
	}
	if res, err := SynthesizeAudiobookSegment(ctx, cached, 1); err != nil || !res.Cached {
		t.Fatalf("second synth should hit: %+v %v", res, err)
	}
	if fake.callCount() != 1 {
		t.Fatalf("provider calls = %d, want 1", fake.callCount())
	}
	_, err = SynthesizeAudiobookSegment(ctx, cached, 99)
	requireTTSError(t, err, "invalid_request", http.StatusBadRequest)
}

func TestBuildAudiobookManifestUsesCachedAIScriptAndCasting(t *testing.T) {
	useTempDataDir(t)
	useFakeTTSProvider(t)
	calls := installAudiobookLLMStub(t, func(string) (string, error) {
		t.Error("the manifest must not call the LLM when a script is cached")
		return "", nil
	})
	chapter := plainChapter("“你来了。”林黛玉说。\n贾宝玉笑了。")
	hash := ContentHash(PlainTextFromChapter(chapter.Content, chapter.MimeType))
	script := AudiobookPrepareResult{ChapterIndex: 1, Title: "第一章", Recap: "上回说到", Source: "ai", Model: "model-x", Segments: []AudiobookSegment{
		{Type: "dialogue", Speaker: "林黛玉", Gender: "female", Emotion: "sad", Text: "“你来了。”", PauseAfterMs: 600},
		{Type: "narration", Text: "林黛玉说。", PauseAfterMs: 300},
		{Type: "narration", Text: "……", PauseAfterMs: 900},
		{Type: "dialogue", Speaker: "贾宝玉", Gender: "male", Emotion: "happy", Text: "“妹妹。”", PauseAfterMs: 500},
		{Type: "thought", Speaker: "贾宝玉", Text: "她怎么哭了？", PauseAfterMs: 500},
		{Type: "system", Text: "本章完", PauseAfterMs: 500},
	}}
	if err := saveAudiobookScript(audiobookScriptFile{ComicID: "ai-book", ChapterIndex: 1, ContentHash: hash, Model: "model-x", Result: script}); err != nil {
		t.Fatal(err)
	}

	m, err := BuildAudiobookManifest("ai-book", 1, chapter, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	if m.Source != "ai" || m.Model != "model-x" || m.Recap != "上回说到" || calls.Load() != 0 {
		t.Fatalf("manifest = %+v", m)
	}
	if len(m.Segments) != 5 || m.Segments[1].PauseAfterMs != 900 {
		t.Fatalf("punctuation-only AI segment should merge into the previous pause: %+v", m.Segments)
	}
	casting := DefaultTTSConfig().Edge.Casting
	checks := []struct {
		role, voice string
	}{
		{VoiceRoleFemale, casting.Female[SpeakerHash("林黛玉")%uint32(len(casting.Female))]},
		{VoiceRoleNarrator, casting.Narrator},
		{VoiceRoleMale, casting.Male[SpeakerHash("贾宝玉")%uint32(len(casting.Male))]},
		{VoiceRoleThought, casting.Thought},
		{VoiceRoleSystem, casting.System},
	}
	for i, c := range checks {
		seg := m.Segments[i]
		if seg.VoiceRole != c.role || seg.Voice != c.voice || seg.Paragraph != -1 {
			t.Fatalf("segment %d = role %q voice %q paragraph %d, want %q %q", i, seg.VoiceRole, seg.Voice, seg.Paragraph, c.role, c.voice)
		}
		if !strings.Contains(seg.AudioURL, "source=ai") {
			t.Fatalf("segment %d audioUrl should carry source=ai: %s", i, seg.AudioURL)
		}
	}
	if m.Segments[0].Emotion != "sad" || m.Segments[0].Gender != "female" {
		t.Fatalf("emotion/gender lost: %+v", m.Segments[0])
	}

	plain, err := BuildAudiobookManifest("ai-book", 1, chapter, manifestOpts(func(o *AudiobookManifestOptions) { o.Source = "plain" }))
	if err != nil || plain.Source != "plain" || len(plain.Segments) != 2 {
		t.Fatalf("source=plain must ignore the script: %+v %v", plain, err)
	}

	single, err := BuildAudiobookManifest("ai-book", 1, chapter, manifestOpts(func(o *AudiobookManifestOptions) { o.MultiVoice = false }))
	if err != nil {
		t.Fatal(err)
	}
	for i, seg := range single.Segments {
		if seg.Voice != casting.Narrator || !strings.Contains(seg.AudioURL, "multiVoice=0") {
			t.Fatalf("single-voice segment %d = %+v", i, seg)
		}
	}

	override, err := BuildAudiobookManifest("ai-book", 1, chapter, manifestOpts(func(o *AudiobookManifestOptions) {
		o.Voice = "zh-CN-YunxiNeural"
		o.Rate = 1.25
	}))
	if err != nil {
		t.Fatal(err)
	}
	if override.Segments[1].Voice != "zh-CN-YunxiNeural" || override.Segments[3].Voice != "zh-CN-YunxiNeural" {
		t.Fatalf("narrator (and default thought) voice should follow the override: %+v", override.Segments)
	}
	if override.Segments[0].Voice != m.Segments[0].Voice {
		t.Fatal("character voices are not affected by the narrator override")
	}
	if !strings.Contains(override.Segments[0].AudioURL, "rate=1.25") || !strings.Contains(override.Segments[0].AudioURL, "voice=zh-CN-YunxiNeural") {
		t.Fatalf("override params must round-trip through the audio URL: %s", override.Segments[0].AudioURL)
	}
	if override.Segments[0].AudioKey == m.Segments[0].AudioKey {
		t.Fatal("a different rate must produce a different audio key")
	}
}

func TestBuildAudiobookManifestAIGenerationGating(t *testing.T) {
	useTempDataDir(t)
	useFakeTTSProvider(t)
	calls := installAudiobookLLMStub(t, echoAudiobookScript)
	chapter := plainChapter("甲说了一句话。\n乙回答了。")

	m, err := BuildAudiobookManifest("gate-book", 0, chapter, manifestOpts(func(o *AudiobookManifestOptions) { o.Source = "ai" }))
	if err != nil || m.Warning != "ai_not_permitted" || m.Source != "plain" || calls.Load() != 0 {
		t.Fatalf("no permission: %+v %v calls=%d", m, err, calls.Load())
	}
	m, err = BuildAudiobookManifest("gate-book", 0, chapter, manifestOpts(func(o *AudiobookManifestOptions) {
		o.Source, o.AllowAIGeneration = "ai", true
	}))
	if err != nil || m.Warning != "ai_unavailable" || m.Source != "plain" || calls.Load() != 0 {
		t.Fatalf("AI not configured: %+v %v calls=%d", m, err, calls.Load())
	}

	enableTestCloudAI(t, "gate-model")
	m, err = BuildAudiobookManifest("gate-book", 0, chapter, manifestOpts(func(o *AudiobookManifestOptions) {
		o.Source, o.AllowAIGeneration = "ai", true
	}))
	if err != nil || m.Source != "ai" || m.Model != "gate-model" || m.Warning != "" || calls.Load() != 1 {
		t.Fatalf("AI generation: %+v %v calls=%d", m, err, calls.Load())
	}
	// 之后任何人以 auto 获取清单都复用已持久化的剧本，不再消耗 Token。
	ClearAudiobookCache()
	m, err = BuildAudiobookManifest("gate-book", 0, chapter, manifestOpts(nil))
	if err != nil || m.Source != "ai" || calls.Load() != 1 {
		t.Fatalf("auto should reuse the persisted script: %+v %v calls=%d", m, err, calls.Load())
	}
}

func TestBuildAudiobookManifestWithoutServerTTS(t *testing.T) {
	useTempDataDir(t)
	fake := useFakeTTSProvider(t)
	chapter := plainChapter("第一句。\n第二句。")
	ctx := context.Background()

	saveTestTTSConfig(t, func(c *TTSConfig) { c.Enabled = false })
	m, err := BuildAudiobookManifest("tts-off", 0, chapter, manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	if m.TTS.Enabled || m.TTS.Casting != nil || len(m.Segments) != 2 || m.Warning != "" {
		t.Fatalf("disabled TTS manifest = %+v", m)
	}
	for _, seg := range m.Segments {
		if seg.AudioURL != "" || seg.AudioKey != "" || seg.Voice != "" {
			t.Fatalf("disabled TTS must not advertise audio: %+v", seg)
		}
	}
	_, err = SynthesizeAudiobookSegment(ctx, m, 0)
	requireTTSError(t, err, "tts_disabled", http.StatusServiceUnavailable)

	saveTestTTSConfig(t, func(c *TTSConfig) { c.RestrictToAIUsers = true })
	m, err = BuildAudiobookManifest("tts-off", 0, chapter, manifestOpts(nil))
	if err != nil || m.TTS.Enabled || m.Warning != "tts_forbidden" || m.Segments[0].AudioURL != "" {
		t.Fatalf("restricted TTS for a normal user = %+v %v", m, err)
	}
	m, err = BuildAudiobookManifest("tts-off", 0, chapter, manifestOpts(func(o *AudiobookManifestOptions) { o.UserAIEnabled = true }))
	if err != nil || !m.TTS.Enabled || m.Segments[0].AudioURL == "" {
		t.Fatalf("AI-enabled user should get audio: %+v %v", m, err)
	}

	_, err = BuildAudiobookManifest("tts-off", 0, chapter, manifestOpts(func(o *AudiobookManifestOptions) { o.UserAIEnabled, o.Format = true, "flac" }))
	requireTTSError(t, err, "invalid_request", http.StatusBadRequest)
	_, err = BuildAudiobookManifest("tts-off", 0, chapter, manifestOpts(func(o *AudiobookManifestOptions) { o.UserAIEnabled, o.Voice = true, "bad-voice" }))
	requireTTSError(t, err, "invalid_request", http.StatusBadRequest)
	if fake.callCount() != 0 {
		t.Fatalf("building manifests must never synthesize, got %d calls", fake.callCount())
	}
}

func TestBuildAudiobookManifestBrokenProviderConfig(t *testing.T) {
	dir := useTempDataDir(t)
	// 手工写入的配置缺少 OpenAI 地址：清单仍可用于端侧/系统朗读，只是不带音频。
	if err := os.WriteFile(filepath.Join(dir, "tts-config.json"), []byte(`{"enabled":true,"provider":"openai","openai":{"baseUrl":"","model":"m","voices":["v"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := BuildAudiobookManifest("broken", 0, plainChapter("还能读。"), manifestOpts(nil))
	if err != nil || m.TTS.Enabled || m.Warning != "tts_unavailable" || len(m.Segments) != 1 || m.Segments[0].AudioURL != "" {
		t.Fatalf("broken provider config = %+v %v", m, err)
	}
}

func TestBuildAudiobookManifestEmptyAndHTMLChapters(t *testing.T) {
	useTempDataDir(t)
	useFakeTTSProvider(t)
	m, err := BuildAudiobookManifest("empty", 0, plainChapter("  \n……\n"), manifestOpts(nil))
	if err != nil || m.Segments == nil || len(m.Segments) != 0 || m.SegmentCount != 0 {
		t.Fatalf("empty chapter should give an empty (non-nil) segment list: %+v %v", m, err)
	}
	html := &ChapterContent{Title: "HTML", MimeType: "text/html", Content: "<p>第一段。</p><script>bad()</script><p>第二段。</p>"}
	m, err = BuildAudiobookManifest("html", 0, html, manifestOpts(nil))
	if err != nil || len(m.Segments) != 2 || m.Segments[0].Text != "第一段。" || m.Segments[1].Paragraph != 1 {
		t.Fatalf("html chapter = %+v %v", m.Segments, err)
	}
}

// audioUrl 与其它接口返回的 URL 一样不含 BASE_PATH：App 以 serverUrl（已含子路径）拼接，
// Web 经 apiPath() 补前缀。若服务端自己加上 BASE_PATH，App 会得到重复的前缀。
func TestBuildAudiobookManifestAudioURLIsRelativeToDeploymentRoot(t *testing.T) {
	useTempDataDir(t)
	useFakeTTSProvider(t)
	t.Setenv("BASE_PATH", "/reader")
	m, err := BuildAudiobookManifest("bp", 2, plainChapter("一句话。"), manifestOpts(nil))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(m.Segments[0].AudioURL, "/api/comics/bp/chapter/2/audiobook/audio/0?") {
		t.Fatalf("audio URL must follow the existing /api/... convention: %s", m.Segments[0].AudioURL)
	}
}
