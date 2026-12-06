package service

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultTTSConfigIsValidAndFreeOutOfTheBox(t *testing.T) {
	cfg := DefaultTTSConfig()
	if err := ValidateTTSConfig(cfg); err != nil {
		t.Fatalf("default config must be valid: %v", err)
	}
	if !cfg.Enabled || cfg.Provider != TTSProviderEdge {
		t.Fatalf("default should enable the free Edge provider, got enabled=%v provider=%q", cfg.Enabled, cfg.Provider)
	}
	if cfg.OpenAI.APIKey != "" {
		t.Fatal("default config must not carry an API key")
	}
	// 内置精选音色必须都能通过配置校验，否则设置页选中后保存会失败。
	for _, v := range edgeBuiltinVoices {
		if err := validateEdgeVoice(v.ID); err != nil {
			t.Errorf("builtin Edge voice %q rejected by validator: %v", v.ID, err)
		}
	}
	for _, preset := range OpenAITTSPresets() {
		for _, v := range preset.Voices {
			if err := validateGenericVoice(v); err != nil {
				t.Errorf("preset %s voice %q rejected: %v", preset.ID, v, err)
			}
		}
	}
}

func TestTTSConfigSaveLoadRoundTrip(t *testing.T) {
	dir := useTempDataDir(t)

	if got := LoadTTSConfig(); got.Provider != TTSProviderEdge || !got.Enabled {
		t.Fatalf("missing file should load defaults, got %+v", got)
	}

	cfg := DefaultTTSConfig()
	cfg.Provider = TTSProviderOpenAI
	cfg.DefaultRate = 1.25
	cfg.OpenAI.BaseURL = "https://tts.example.com/v1"
	cfg.OpenAI.APIKey = "sk-roundtrip-1234567890"
	cfg.OpenAI.Model = "cosyvoice2"
	cfg.OpenAI.Voices = []string{" alice ", "bob", "alice"}
	cfg.OpenAI.Casting = TTSCasting{Narrator: "alice", Male: []string{"bob"}}
	if err := SaveTTSConfig(cfg); err != nil {
		t.Fatalf("SaveTTSConfig: %v", err)
	}

	path := filepath.Join(dir, "tts-config.json")
	if runtime.GOOS != "windows" {
		st, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := st.Mode().Perm(); perm != 0o600 {
			t.Fatalf("config holds an API key and must be 0600, got %o", perm)
		}
	}

	got := LoadTTSConfig()
	if got.Provider != TTSProviderOpenAI || got.DefaultRate != 1.25 || got.OpenAI.APIKey != cfg.OpenAI.APIKey {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if strings.Join(got.OpenAI.Voices, ",") != "alice,bob" {
		t.Fatalf("voices should be trimmed and deduplicated, got %q", got.OpenAI.Voices)
	}

	// 返回的是副本：调用方修改不得污染缓存。
	got.OpenAI.Casting.Male[0] = "mutated"
	if again := LoadTTSConfig(); again.OpenAI.Casting.Male[0] != "bob" {
		t.Fatalf("LoadTTSConfig must return a defensive copy, got %q", again.OpenAI.Casting.Male)
	}

	// 损坏的文件回落到默认配置，而不是让听书整体不可用。
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if broken := LoadTTSConfig(); broken.Provider != TTSProviderEdge || broken.OpenAI.APIKey != "" {
		t.Fatalf("corrupt config should fall back to defaults, got %+v", broken)
	}
}

func TestSaveTTSConfigRejectsInvalidConfig(t *testing.T) {
	useTempDataDir(t)
	cfg := DefaultTTSConfig()
	cfg.DefaultRate = 9
	requireTTSError(t, SaveTTSConfig(cfg), "invalid_config", 400)
	if _, err := os.Stat(ttsConfigPath()); !os.IsNotExist(err) {
		t.Fatalf("invalid config must not be written, stat err=%v", err)
	}
}

func TestMaskTTSSecret(t *testing.T) {
	cases := map[string]string{
		"":                       "",
		"short":                  "****",
		"12345678":               "****",
		"sk-abcdef1234567890":    "sk-a****7890",
		"sk-live-abcdefghijklmn": "sk-l****klmn",
	}
	for in, want := range cases {
		if got := MaskTTSSecret(in); got != want {
			t.Errorf("MaskTTSSecret(%q) = %q, want %q", in, got, want)
		}
	}

	cfg := DefaultTTSConfig()
	cfg.OpenAI.APIKey = "sk-abcdef1234567890"
	masked := MaskedTTSConfig(cfg)
	if masked.OpenAI.APIKey != "sk-a****7890" {
		t.Fatalf("masked key = %q", masked.OpenAI.APIKey)
	}
	if cfg.OpenAI.APIKey != "sk-abcdef1234567890" {
		t.Fatal("MaskedTTSConfig must not mutate its input")
	}
}

func TestApplyTTSConfigUpdateMergeAndAPIKeyRules(t *testing.T) {
	const secret = "sk-existing-1234567890"
	existing := DefaultTTSConfig()
	existing.Provider = TTSProviderOpenAI
	existing.OpenAI.BaseURL = "https://tts.example.com/v1"
	existing.OpenAI.Model = "tts-1"
	existing.OpenAI.APIKey = secret

	apply := func(body string) TTSConfig {
		t.Helper()
		next, err := ApplyTTSConfigUpdate(existing, []byte(body))
		if err != nil {
			t.Fatalf("ApplyTTSConfigUpdate(%s): %v", body, err)
		}
		return next
	}

	// 未出现的字段保持原值。
	next := apply(`{"defaultRate":1.5}`)
	if next.DefaultRate != 1.5 || next.Provider != TTSProviderOpenAI || next.OpenAI.Model != "tts-1" || next.OpenAI.APIKey != secret {
		t.Fatalf("partial update should merge, got %+v", next)
	}
	// 空串与脱敏值都不覆盖原 Key。
	if got := apply(`{"openai":{"apiKey":""}}`).OpenAI.APIKey; got != secret {
		t.Fatalf("empty apiKey must keep the stored key, got %q", got)
	}
	if got := apply(`{"openai":{"apiKey":"` + MaskTTSSecret(secret) + `"}}`).OpenAI.APIKey; got != secret {
		t.Fatalf("echoed masked apiKey must keep the stored key, got %q", got)
	}
	// 新值覆盖，clearApiKey 显式清空。
	if got := apply(`{"openai":{"apiKey":"  sk-new-0987654321  "}}`).OpenAI.APIKey; got != "sk-new-0987654321" {
		t.Fatalf("new apiKey should replace (trimmed), got %q", got)
	}
	if got := apply(`{"clearApiKey":true}`).OpenAI.APIKey; got != "" {
		t.Fatalf("clearApiKey should clear the key, got %q", got)
	}

	// 非法请求返回 invalid_config，并原样返回旧配置。
	for _, body := range []string{
		`{not json`,
		`{"provider":"azure"}`,
		`{"defaultRate":0.1}`,
		`{"openai":{"baseUrl":"ftp://tts.example.com/v1"}}`,
	} {
		got, err := ApplyTTSConfigUpdate(existing, []byte(body))
		requireTTSError(t, err, "invalid_config", 400)
		if got.OpenAI.APIKey != secret || got.DefaultRate != existing.DefaultRate {
			t.Fatalf("failed update must return the existing config, got %+v", got)
		}
	}
	if existing.OpenAI.APIKey != secret {
		t.Fatal("ApplyTTSConfigUpdate must not mutate the existing config")
	}
}

func TestValidateTTSConfigRejectsBadValues(t *testing.T) {
	openai := func(mutate func(*TTSConfig)) TTSConfig {
		cfg := DefaultTTSConfig()
		cfg.Provider = TTSProviderOpenAI
		cfg.OpenAI.BaseURL = "https://tts.example.com/v1"
		mutate(&cfg)
		return cfg
	}
	edge := func(mutate func(*TTSConfig)) TTSConfig {
		cfg := DefaultTTSConfig()
		mutate(&cfg)
		return cfg
	}
	cases := map[string]TTSConfig{
		"unknown provider":     edge(func(c *TTSConfig) { c.Provider = "azure" }),
		"rate too low":         edge(func(c *TTSConfig) { c.DefaultRate = 0.2 }),
		"rate too high":        edge(func(c *TTSConfig) { c.DefaultRate = 3.5 }),
		"cache too small":      edge(func(c *TTSConfig) { c.CacheMaxMB = 1 }),
		"concurrency":          edge(func(c *TTSConfig) { c.MaxConcurrency = 64 }),
		"timeout":              edge(func(c *TTSConfig) { c.TimeoutSec = 1 }),
		"pitch":                edge(func(c *TTSConfig) { c.Edge.Pitch = 80 }),
		"edge voice":           edge(func(c *TTSConfig) { c.Edge.Casting.Narrator = "Xiaoxiao" }),
		"edge ssml injection":  edge(func(c *TTSConfig) { c.Edge.Casting.Male = []string{"zh-CN-'/><x/>Neural"} }),
		"format":               edge(func(c *TTSConfig) { c.OpenAI.Format = "mp4" }),
		"emotion field":        edge(func(c *TTSConfig) { c.OpenAI.EmotionField = "tone" }),
		"control char voice":   edge(func(c *TTSConfig) { c.OpenAI.Voices = []string{"ali\x01ce"} }),
		"openai no url":        openai(func(c *TTSConfig) { c.OpenAI.BaseURL = "" }),
		"openai bad scheme":    openai(func(c *TTSConfig) { c.OpenAI.BaseURL = "ftp://tts.example.com/v1" }),
		"openai userinfo":      openai(func(c *TTSConfig) { c.OpenAI.BaseURL = "https://user:pass@tts.example.com/v1" }),
		"openai no model":      openai(func(c *TTSConfig) { c.OpenAI.Model = "" }),
		"openai no narrator":   openai(func(c *TTSConfig) { c.OpenAI.Casting = TTSCasting{}; c.OpenAI.Voices = nil }),
		"openai too long name": openai(func(c *TTSConfig) { c.OpenAI.Casting.Narrator = strings.Repeat("v", 201) }),
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			requireTTSError(t, ValidateTTSConfig(cfg), "invalid_config", 400)
		})
	}

	// OpenAI Provider 配好地址/模型/音色后合法；未选用时 OpenAI 段可以不完整。
	if err := ValidateTTSConfig(openai(func(*TTSConfig) {})); err != nil {
		t.Fatalf("valid OpenAI config rejected: %v", err)
	}
	if err := ValidateTTSConfig(edge(func(c *TTSConfig) { c.OpenAI.BaseURL = "" })); err != nil {
		t.Fatalf("inactive OpenAI section should not be required: %v", err)
	}
}

func TestResolveOpenAITTSEndpoint(t *testing.T) {
	ok := map[string]string{
		"https://api.openai.com/v1":                  "https://api.openai.com/v1/audio/speech",
		"https://api.openai.com/v1/":                 "https://api.openai.com/v1/audio/speech",
		"https://api.siliconflow.cn/v1/audio/speech": "https://api.siliconflow.cn/v1/audio/speech",
		" http://127.0.0.1:9880/v1 ":                 "http://127.0.0.1:9880/v1/audio/speech",
		"https://gw.example.com/proxy/openai/v1":     "https://gw.example.com/proxy/openai/v1/audio/speech",
	}
	for in, want := range ok {
		got, err := resolveOpenAITTSEndpoint(in)
		if err != nil || got != want {
			t.Errorf("resolveOpenAITTSEndpoint(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "ftp://x.example.com/v1", "https://user:secret@x.example.com/v1", "not a url"} {
		if got, err := resolveOpenAITTSEndpoint(bad); err == nil {
			t.Errorf("resolveOpenAITTSEndpoint(%q) = %q, want error", bad, got)
		}
	}
}
