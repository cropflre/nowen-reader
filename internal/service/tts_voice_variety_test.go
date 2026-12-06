package service

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseEdgeVoiceVariants(t *testing.T) {
	cases := []struct {
		in, base, variant string
		ok                bool
	}{
		{"zh-CN-YunjianNeural", "zh-CN-YunjianNeural", "", true},
		{"zh-CN-YunjianNeural@deep", "zh-CN-YunjianNeural", "deep", true},
		{"zh-CN-YunyangNeural@elder", "zh-CN-YunyangNeural", "elder", true},
		{"zh-CN-liaoning-XiaobeiNeural@bright", "zh-CN-liaoning-XiaobeiNeural", "bright", true},
		{"zh-TW-YunJheNeural@calm", "zh-TW-YunJheNeural", "calm", true},
		{"zh-CN-YunjianNeural@", "", "", false},
		{"zh-CN-YunjianNeural@robot", "", "", false},
		{"zh-CN-YunjianNeural@DEEP", "", "", false},
		{"zh-CN-YunjianNeural@deep@elder", "", "", false},
		{"@deep", "", "", false},
		{"<voice>@deep", "", "", false},
	}
	for _, c := range cases {
		base, variant, err := parseEdgeVoice(c.in)
		if c.ok != (err == nil) {
			t.Fatalf("parseEdgeVoice(%q) err = %v, want ok=%v", c.in, err, c.ok)
		}
		if err != nil {
			requireTTSError(t, err, "invalid_request", http.StatusBadRequest)
			if verr := validateEdgeVoice(c.in); verr == nil {
				t.Fatalf("validateEdgeVoice(%q) must reject what parseEdgeVoice rejects", c.in)
			}
			continue
		}
		if base != c.base || variant.ID != c.variant {
			t.Fatalf("parseEdgeVoice(%q) = %q, %q; want %q, %q", c.in, base, variant.ID, c.base, c.variant)
		}
		if err := NewEdgeTTSProvider(EdgeTTSSettings{}, time.Second).ValidateVoice(c.in); err != nil {
			t.Fatalf("ValidateVoice(%q) = %v", c.in, err)
		}
	}
}

func TestEdgeVoiceVariantsSoundDifferent(t *testing.T) {
	seen := map[edgeProsody]string{{}: "base voice"}
	for _, v := range edgeVoiceVariants {
		if v.ID == "" || v.Name == "" || v.Description == "" {
			t.Fatalf("variant must be fully described: %+v", v)
		}
		key := edgeProsody{RatePercent: v.RatePercent, PitchHz: v.PitchHz, VolumePercent: v.VolumePercent}
		if other, dup := seen[key]; dup {
			t.Fatalf("variant %q has the same prosody as %s", v.ID, other)
		}
		seen[key] = v.ID
		// 偏移过大时 Edge 的声音会失真：音高控制在 ±20Hz、语速 ±15% 以内。
		if v.PitchHz < -20 || v.PitchHz > 20 || v.RatePercent < -15 || v.RatePercent > 15 {
			t.Fatalf("variant %q offset too large: %+v", v.ID, v)
		}
	}
	for _, c := range edgeCuratedVariants {
		if _, ok := edgeVoiceVariantByID(c.variant); !ok {
			t.Fatalf("curated variant %s@%s is not defined", c.base, c.variant)
		}
	}
}

func TestEdgeVoicesIncludeCuratedVariants(t *testing.T) {
	builtinBefore := cloneTTSVoices(edgeBuiltinVoices)
	voices, source, err := NewEdgeTTSProvider(EdgeTTSSettings{}, time.Second).Voices(context.Background(), false)
	if err != nil || source != "builtin" {
		t.Fatalf("Voices = %s, %v", source, err)
	}
	byID := map[string]TTSVoice{}
	for _, v := range voices {
		if _, dup := byID[v.ID]; dup {
			t.Fatalf("duplicate voice %q", v.ID)
		}
		byID[v.ID] = v
	}
	if len(voices) != len(edgeBuiltinVoices)+len(edgeCuratedVariants) {
		t.Fatalf("got %d voices, want %d builtin + %d variants", len(voices), len(edgeBuiltinVoices), len(edgeCuratedVariants))
	}
	deep, ok := byID["zh-CN-YunjianNeural@deep"]
	if !ok || deep.Name != "云健·低沉" || deep.Gender != "male" || deep.Locale != "zh-CN" || !slices.Equal(deep.Roles, []string{VoiceRoleMale}) || deep.Description == "" {
		t.Fatalf("Yunjian deep variant = %+v", deep)
	}
	calm, ok := byID["zh-TW-HsiaoChenNeural@calm"]
	if !ok || calm.Gender != "female" || !slices.Equal(calm.Roles, []string{VoiceRoleFemale}) {
		t.Fatalf("HsiaoChen calm variant = %+v", calm)
	}
	maleVoices := 0
	for _, v := range voices {
		if v.Gender == "male" && strings.HasPrefix(v.Locale, "zh-") && slices.Contains(v.Roles, VoiceRoleMale) {
			maleVoices++
		}
	}
	if maleVoices < 12 {
		t.Fatalf("only %d Chinese male voices offered for role casting", maleVoices)
	}
	if !slices.EqualFunc(edgeBuiltinVoices, builtinBefore, func(a, b TTSVoice) bool {
		return a.ID == b.ID && slices.Equal(a.Roles, b.Roles)
	}) {
		t.Fatal("listing voices must not mutate the builtin table")
	}

	// 只给列表里已有的音色追加变体（远程全量表同样适用）。
	only := withEdgeVoiceVariants([]TTSVoice{{ID: "zh-CN-YunxiNeural", Name: "云希", Locale: "zh-CN", Gender: "male"}})
	var ids []string
	for _, v := range only {
		ids = append(ids, v.ID)
	}
	want := []string{"zh-CN-YunxiNeural", "zh-CN-YunxiNeural@bright", "zh-CN-YunxiNeural@calm", "zh-CN-YunxiNeural@deep"}
	if !slices.Equal(ids, want) {
		t.Fatalf("variants for a single voice = %v, want %v", ids, want)
	}
}

func TestEdgeProviderSynthesizesVoiceVariant(t *testing.T) {
	resetEdgeClockSkew(t)
	ssmlCh := make(chan string, 1)
	srv := newEdgeTestServer(t, func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
		conn, rw, err := acceptTestWebSocket(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		_, ssml, ok := readEdgeRequest(t, rw)
		if !ok {
			return
		}
		ssmlCh <- ssml
		writeTestFrame(rw, true, wsOpBinary, edgeAudioMessage("audio/mpeg", []byte("deep-voice")))
		writeTestFrame(rw, true, wsOpText, edgeTextMessage("turn.end"))
		expectClientClose(t, rw)
	})

	p := srv.provider()
	p.settings.Pitch = 2 // 管理员的全局音高与变体叠加
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	audio, err := p.Synthesize(ctx, TTSSynthesisRequest{Text: "站住！", Voice: "zh-CN-YunjianNeural@deep", Rate: 1.1, Emotion: "angry", Format: "mp3"})
	if err != nil || string(audio) != "deep-voice" {
		t.Fatalf("Synthesize = %q, %v", audio, err)
	}
	ssml := <-ssmlCh
	for _, want := range []string{
		"(zh-CN, YunjianNeural)",
		"pitch='-5Hz'", // 2 - 10（低沉）+ 3（生气）
		"rate='+14%'",  // +10（1.1×）- 4（低沉）+ 8（生气）
		"volume='+10%'",
	} {
		if !strings.Contains(ssml, want) {
			t.Errorf("SSML missing %q:\n%s", want, ssml)
		}
	}
	if strings.Contains(ssml, "@") {
		t.Fatalf("the variant suffix must never reach Edge:\n%s", ssml)
	}

	_, err = p.Synthesize(ctx, TTSSynthesisRequest{Text: "站住！", Voice: "zh-CN-YunjianNeural@robot", Rate: 1, Format: "mp3"})
	requireTTSError(t, err, "invalid_request", http.StatusBadRequest)
	if srv.attempts.Load() != 1 {
		t.Fatalf("an unknown variant must be rejected before connecting, got %d connections", srv.attempts.Load())
	}
}

func TestDefaultEdgeCastingHasManyDistinctMaleVoices(t *testing.T) {
	c := defaultEdgeCasting()
	if len(c.Male) < 8 {
		t.Fatalf("default male pool has only %d voices", len(c.Male))
	}
	if !slices.Equal(dedupeTrimmed(c.Male), c.Male) {
		t.Fatalf("default male pool has duplicates: %v", c.Male)
	}
	voices, _, err := NewEdgeTTSProvider(EdgeTTSSettings{}, time.Second).Voices(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	offered := map[string]TTSVoice{}
	for _, v := range voices {
		offered[v.ID] = v
	}
	for i, voice := range c.Male {
		if err := validateEdgeVoice(voice); err != nil {
			t.Fatalf("default male voice %q: %v", voice, err)
		}
		v, ok := offered[voice]
		if !ok || v.Gender != "male" {
			t.Fatalf("default male voice %q must be listed as a male voice so the settings page can show it", voice)
		}
		// 前 3 个是不同的原生音色：主角们的音色差异最大。
		if base, variant, _ := parseEdgeVoice(voice); i < 3 && (variant.ID != "" || slices.ContainsFunc(c.Male[:i], func(prev string) bool {
			prevBase, _, _ := parseEdgeVoice(prev)
			return prevBase == base
		})) {
			t.Fatalf("the first male voices must be distinct native voices: %v", c.Male[:3])
		}
	}
	if slices.Contains(c.Male, "zh-CN-YunxiaNeural") {
		t.Fatal("the child voice must not be picked for adult male roles by default")
	}
	if err := ValidateTTSConfig(DefaultTTSConfig()); err != nil {
		t.Fatalf("default config must validate: %v", err)
	}

	openAI := OpenAITTSPresets()[0]
	if openAI.Model != "gpt-4o-mini-tts" || len(openAI.Casting.Male) < 6 {
		t.Fatalf("OpenAI preset male pool = %v (model %s)", openAI.Casting.Male, openAI.Model)
	}
	for _, voice := range openAI.Casting.Male {
		if !slices.Contains(openAI.Voices, voice) {
			t.Fatalf("OpenAI preset casting uses %q which is not in its voice list", voice)
		}
	}
}

func TestLoadTTSConfigUpgradesLegacyDefaultMalePool(t *testing.T) {
	writeRaw := func(t *testing.T, raw string) {
		t.Helper()
		if err := os.WriteFile(ttsConfigPath(), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	legacyFile := `{"enabled":true,"provider":"edge","edge":{"casting":{"narrator":"zh-CN-XiaoxiaoNeural",` +
		`"male":["zh-CN-YunxiNeural","zh-CN-YunjianNeural","zh-CN-YunyangNeural"],"female":["zh-CN-XiaoyiNeural"]}}%s}`

	t.Run("legacy default pool without a version is upgraded", func(t *testing.T) {
		useTempDataDir(t)
		writeRaw(t, strings.Replace(legacyFile, "%s", "", 1))
		cfg := LoadTTSConfig()
		if !slices.Equal(cfg.Edge.Casting.Male, defaultEdgeCasting().Male) {
			t.Fatalf("male pool = %v, want the new default", cfg.Edge.Casting.Male)
		}
		if !slices.Equal(cfg.Edge.Casting.Female, []string{"zh-CN-XiaoyiNeural"}) || cfg.Edge.Casting.Narrator != "zh-CN-XiaoxiaoNeural" {
			t.Fatalf("other casting must be kept: %+v", cfg.Edge.Casting)
		}
		if cfg.CastingVersion != ttsCastingVersion {
			t.Fatalf("castingVersion = %d", cfg.CastingVersion)
		}
	})

	t.Run("version 1 file is upgraded too", func(t *testing.T) {
		useTempDataDir(t)
		writeRaw(t, strings.Replace(legacyFile, "%s", `,"castingVersion":1`, 1))
		if cfg := LoadTTSConfig(); !slices.Equal(cfg.Edge.Casting.Male, defaultEdgeCasting().Male) {
			t.Fatalf("male pool = %v", cfg.Edge.Casting.Male)
		}
	})

	t.Run("a custom pool is kept", func(t *testing.T) {
		useTempDataDir(t)
		writeRaw(t, `{"enabled":true,"provider":"edge","edge":{"casting":{"narrator":"zh-CN-XiaoxiaoNeural","male":["zh-TW-YunJheNeural","zh-CN-YunxiNeural"]}}}`)
		if cfg := LoadTTSConfig(); !slices.Equal(cfg.Edge.Casting.Male, []string{"zh-TW-YunJheNeural", "zh-CN-YunxiNeural"}) {
			t.Fatalf("custom male pool changed: %v", cfg.Edge.Casting.Male)
		}
	})

	t.Run("an admin choice saved at the current version is kept", func(t *testing.T) {
		useTempDataDir(t)
		cfg := saveTestTTSConfig(t, func(c *TTSConfig) {
			c.Edge.Casting.Male = slices.Clone(legacyEdgeMalePool)
		})
		if !slices.Equal(cfg.Edge.Casting.Male, legacyEdgeMalePool) {
			t.Fatalf("saved male pool = %v, want the admin's three voices", cfg.Edge.Casting.Male)
		}
		data, err := os.ReadFile(ttsConfigPath())
		if err != nil {
			t.Fatal(err)
		}
		var persisted struct {
			CastingVersion int `json:"castingVersion"`
		}
		if err := json.Unmarshal(data, &persisted); err != nil || persisted.CastingVersion != ttsCastingVersion {
			t.Fatalf("persisted castingVersion = %d (%v)", persisted.CastingVersion, err)
		}
	})
}

func TestResolveTTSVoiceCastIndexRotatesThroughPool(t *testing.T) {
	c := TTSCasting{Narrator: "narrator", Male: []string{"m0", "m1", "m2"}, Female: []string{"f0", "f1"}, Thought: "thought"}
	idx := func(i int) *int { return &i }
	for i, want := range []string{"m0", "m1", "m2", "m0", "m1"} {
		a := ResolveTTSVoice(c, TTSVoiceQuery{Type: "dialogue", Gender: "male", Speaker: "同一个名字", CastIndex: idx(i)})
		if a.Role != VoiceRoleMale || a.Voice != want || a.Slot != i%3 {
			t.Fatalf("castIndex %d = %+v, want %s", i, a, want)
		}
	}
	if a := ResolveTTSVoice(c, TTSVoiceQuery{Type: "dialogue", Gender: "female", Speaker: "小红", CastIndex: idx(1)}); a.Voice != "f1" {
		t.Fatalf("female castIndex 1 = %+v", a)
	}
	// 负数视为未分配：回落到按名字哈希。
	hashed := c.Female[SpeakerHash("小红")%uint32(len(c.Female))]
	if a := ResolveTTSVoice(c, TTSVoiceQuery{Type: "dialogue", Gender: "female", Speaker: "小红", CastIndex: idx(-1)}); a.Voice != hashed {
		t.Fatalf("negative castIndex should fall back to the hash: %+v, want %s", a, hashed)
	}
	if a := ResolveTTSVoice(c, TTSVoiceQuery{Voice: "explicit", Type: "dialogue", Gender: "male", CastIndex: idx(2)}); a.Voice != "explicit" || a.Role != VoiceRoleMale {
		t.Fatalf("an explicit voice wins over castIndex: %+v", a)
	}
	if a := ResolveTTSVoice(c, TTSVoiceQuery{Type: "thought", Gender: "male", Speaker: "张三", CastIndex: idx(2)}); a.Voice != "thought" {
		t.Fatalf("castIndex applies only to character pools: %+v", a)
	}
	if a := ResolveTTSVoice(TTSCasting{Narrator: "narrator"}, TTSVoiceQuery{Type: "dialogue", Gender: "male", CastIndex: idx(5)}); a.Voice != "narrator" {
		t.Fatalf("an empty pool falls back to the narrator: %+v", a)
	}
}

func TestRecommendedTTSCasting(t *testing.T) {
	cfg := DefaultTTSConfig()
	edge := RecommendedTTSCasting(cfg, TTSProviderEdge)
	if edge == nil || !slices.Equal(edge.Male, defaultEdgeCasting().Male) {
		t.Fatalf("edge recommendation = %+v", edge)
	}
	edge.Male[0] = "mutated"
	if defaultEdgeCasting().Male[0] == "mutated" {
		t.Fatal("the recommendation must be a copy")
	}

	cfg.OpenAI.Preset = "openai"
	openAI := RecommendedTTSCasting(cfg, TTSProviderOpenAI)
	if openAI == nil || !slices.Equal(openAI.Male, OpenAITTSPresets()[0].Casting.Male) {
		t.Fatalf("openai recommendation = %+v", openAI)
	}
	cfg.OpenAI.Preset = "custom"
	if got := RecommendedTTSCasting(cfg, TTSProviderOpenAI); got != nil {
		t.Fatalf("a custom service has no recommendation, got %+v", got)
	}
}
