package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// fakeTTSProvider 记录调用的内存 Provider，用于不联网地测试编排、缓存与清单。
type fakeTTSProvider struct {
	mu       sync.Mutex
	calls    int
	requests []TTSSynthesisRequest
	gate     chan struct{} // 非 nil 时 Synthesize 阻塞到 gate 关闭
	failOn   string        // 文本包含该子串时返回上游错误
	formats  map[string]bool
}

func newFakeTTSProvider() *fakeTTSProvider {
	return &fakeTTSProvider{formats: map[string]bool{"mp3": true, "wav": true}}
}

func (f *fakeTTSProvider) Name() string          { return "fake" }
func (f *fakeTTSProvider) Fingerprint() string   { return "fake|v1" }
func (f *fakeTTSProvider) DefaultFormat() string { return "mp3" }

func (f *fakeTTSProvider) SupportsFormat(format string) bool { return f.formats[format] }

func (f *fakeTTSProvider) ValidateVoice(voice string) error {
	if voice == "" || strings.Contains(voice, "bad") {
		return ttsInvalid("fake: invalid voice " + voice)
	}
	return nil
}

func (f *fakeTTSProvider) Synthesize(ctx context.Context, req TTSSynthesisRequest) ([]byte, error) {
	f.mu.Lock()
	f.calls++
	f.requests = append(f.requests, req)
	gate, failOn := f.gate, f.failOn
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if failOn != "" && strings.Contains(req.Text, failOn) {
		return nil, ttsProviderError("provider_error", "fake upstream failure", nil)
	}
	return []byte(fakeAudio(req)), nil
}

func (f *fakeTTSProvider) Voices(ctx context.Context, refresh bool) ([]TTSVoice, string, error) {
	return []TTSVoice{
		{ID: "zh-CN-XiaoxiaoNeural", Name: "晓晓", Locale: "zh-CN", Gender: "female"},
		{ID: "zh-TW-HsiaoChenNeural", Name: "曉臻", Locale: "zh-TW", Gender: "female"},
		{ID: "en-US-AvaMultilingualNeural", Name: "Ava", Locale: "en-US", Gender: "female"},
	}, "fake", nil
}

func (f *fakeTTSProvider) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeTTSProvider) lastRequest() TTSSynthesisRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		return TTSSynthesisRequest{}
	}
	return f.requests[len(f.requests)-1]
}

func fakeAudio(req TTSSynthesisRequest) string {
	return fmt.Sprintf("AUDIO|%s|%s|%.2f|%s|%s|%s", req.Voice, req.Text, req.Rate, req.Emotion, req.Style, req.Format)
}

// useTempDataDir 把 DATA_DIR 指向临时目录，配置、音频缓存与剧本都写在这里。
func useTempDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("DATA_DIR", dir)
	return dir
}

func useFakeTTSProvider(t *testing.T) *fakeTTSProvider {
	t.Helper()
	fake := newFakeTTSProvider()
	t.Cleanup(SetTTSProviderOverrideForTesting(fake))
	return fake
}

// saveTestTTSConfig 以默认配置为基础修改后保存。
func saveTestTTSConfig(t *testing.T, mutate func(*TTSConfig)) TTSConfig {
	t.Helper()
	cfg := DefaultTTSConfig()
	if mutate != nil {
		mutate(&cfg)
	}
	if err := SaveTTSConfig(cfg); err != nil {
		t.Fatalf("SaveTTSConfig: %v", err)
	}
	return LoadTTSConfig()
}

func requireTTSError(t *testing.T, err error, code string, status int) *TTSError {
	t.Helper()
	if err == nil {
		t.Fatalf("expected TTS error %s, got nil", code)
	}
	e := AsTTSError(err)
	if e.Code != code || (status != 0 && e.Status != status) {
		t.Fatalf("expected code=%s status=%d, got code=%s status=%d (%v)", code, status, e.Code, e.Status, err)
	}
	return e
}
