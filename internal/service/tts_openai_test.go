package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type capturedTTSRequest struct {
	Method, Path, Auth, ContentType string
	Body                            map[string]any
}

func newOpenAITTSTestServer(t *testing.T, respond func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, func() []capturedTTSRequest) {
	t.Helper()
	var mu sync.Mutex
	var captured []capturedTTSRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		captured = append(captured, capturedTTSRequest{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body})
		mu.Unlock()
		respond(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []capturedTTSRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]capturedTTSRequest(nil), captured...)
	}
}

func audioResponder(payload string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte(payload))
	}
}

func newTestOpenAIProvider(t *testing.T, baseURL string, mutate func(*OpenAITTSSettings)) *OpenAICompatibleTTSProvider {
	t.Helper()
	settings := OpenAITTSSettings{BaseURL: baseURL + "/v1", APIKey: "sk-test-1234567890", Model: "tts-model", Format: "mp3", EmotionField: "instructions"}
	if mutate != nil {
		mutate(&settings)
	}
	p, err := NewOpenAICompatibleTTSProvider(settings, 5*time.Second)
	if err != nil {
		t.Fatalf("NewOpenAICompatibleTTSProvider: %v", err)
	}
	return p
}

func TestOpenAITTSRequestShapeAndAuth(t *testing.T) {
	srv, captured := newOpenAITTSTestServer(t, audioResponder("ID3-openai"))
	p := newTestOpenAIProvider(t, srv.URL, nil)
	ctx := context.Background()

	audio, err := p.Synthesize(ctx, TTSSynthesisRequest{Text: "你好", Voice: "alloy", Rate: 1.25, Emotion: "happy", Format: "mp3"})
	if err != nil || string(audio) != "ID3-openai" {
		t.Fatalf("Synthesize = %q, %v", audio, err)
	}
	req := captured()[0]
	if req.Method != http.MethodPost || req.Path != "/v1/audio/speech" || req.Auth != "Bearer sk-test-1234567890" || req.ContentType != "application/json" {
		t.Fatalf("unexpected request: %+v", req)
	}
	if req.Body["model"] != "tts-model" || req.Body["input"] != "你好" || req.Body["voice"] != "alloy" || req.Body["response_format"] != "mp3" || req.Body["speed"] != 1.25 {
		t.Fatalf("unexpected body: %v", req.Body)
	}
	if instr, _ := req.Body["instructions"].(string); !strings.Contains(instr, "cheerful") {
		t.Fatalf("instructions should describe the emotion, got %q", instr)
	}

	// 原速不发送 speed；中性情绪不发送 instructions（最大化兼容各类网关）。
	if _, err := p.Synthesize(ctx, TTSSynthesisRequest{Text: "原速", Voice: "alloy", Rate: 1, Format: "mp3"}); err != nil {
		t.Fatal(err)
	}
	body := captured()[1].Body
	if _, ok := body["speed"]; ok {
		t.Fatalf("speed must be omitted at 1.0: %v", body)
	}
	if _, ok := body["instructions"]; ok {
		t.Fatalf("instructions must be omitted for neutral speech: %v", body)
	}

	// 内心独白在 instructions 模式下也会被描述。
	if _, err := p.Synthesize(ctx, TTSSynthesisRequest{Text: "心想", Voice: "alloy", Rate: 1, Style: "thought", Format: "mp3"}); err != nil {
		t.Fatal(err)
	}
	if instr, _ := captured()[2].Body["instructions"].(string); !strings.Contains(instr, "inner monologue") {
		t.Fatalf("thought style should be described, got %q", instr)
	}
}

func TestOpenAITTSEmotionFieldModes(t *testing.T) {
	srv, captured := newOpenAITTSTestServer(t, audioResponder("ok"))
	ctx := context.Background()

	emotion := newTestOpenAIProvider(t, srv.URL, func(s *OpenAITTSSettings) { s.EmotionField = "emotion"; s.APIKey = "" })
	if _, err := emotion.Synthesize(ctx, TTSSynthesisRequest{Text: "哭", Voice: "v", Rate: 1, Emotion: "sad", Format: "wav"}); err != nil {
		t.Fatal(err)
	}
	req := captured()[0]
	if req.Body["emotion"] != "sad" || req.Body["response_format"] != "wav" || req.Auth != "" {
		t.Fatalf("emotion mode request: %+v", req)
	}
	if _, ok := req.Body["instructions"]; ok {
		t.Fatal("emotion mode must not send instructions")
	}

	plain := newTestOpenAIProvider(t, srv.URL, func(s *OpenAITTSSettings) { s.EmotionField = "" })
	if _, err := plain.Synthesize(ctx, TTSSynthesisRequest{Text: "哭", Voice: "v", Rate: 1, Emotion: "sad", Format: "mp3"}); err != nil {
		t.Fatal(err)
	}
	body := captured()[1].Body
	if _, ok := body["emotion"]; ok {
		t.Fatalf("plain mode must not send emotion: %v", body)
	}
	if _, ok := body["instructions"]; ok {
		t.Fatalf("plain mode must not send instructions: %v", body)
	}
}

func TestOpenAITTSUpstreamErrors(t *testing.T) {
	const secret = "sk-test-1234567890"
	cases := []struct {
		name     string
		respond  func(http.ResponseWriter, *http.Request)
		wantCode string
		status   int
		contains string
	}{
		{
			name: "401 leaks no key",
			respond: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided: ` + secret + `"}}`))
			},
			wantCode: "provider_auth", status: http.StatusBadGateway, contains: "****",
		},
		{
			name: "500 plain text",
			respond: func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "model overloaded", http.StatusInternalServerError)
			},
			wantCode: "provider_error", status: http.StatusBadGateway, contains: "model overloaded",
		},
		{
			name: "200 with JSON error body",
			respond: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_, _ = w.Write([]byte(`{"code":40001,"message":"quota exceeded"}`))
			},
			wantCode: "provider_error", status: http.StatusBadGateway, contains: "quota exceeded",
		},
		{
			name: "200 without audio",
			respond: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "audio/mpeg")
			},
			wantCode: "provider_no_audio", status: http.StatusBadGateway,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := newOpenAITTSTestServer(t, c.respond)
			p := newTestOpenAIProvider(t, srv.URL, nil)
			_, err := p.Synthesize(context.Background(), TTSSynthesisRequest{Text: "测试", Voice: "alloy", Rate: 1, Format: "mp3"})
			e := requireTTSError(t, err, c.wantCode, c.status)
			if strings.Contains(e.Error(), secret) {
				t.Fatalf("API key leaked through error: %v", e)
			}
			if c.contains != "" && !strings.Contains(e.Error(), c.contains) {
				t.Fatalf("error %q should mention %q", e.Error(), c.contains)
			}
		})
	}
}

func TestOpenAITTSTimeout(t *testing.T) {
	srv, _ := newOpenAITTSTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	settings := OpenAITTSSettings{BaseURL: srv.URL + "/v1", Model: "m", Format: "mp3"}
	p, err := NewOpenAICompatibleTTSProvider(settings, 150*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Synthesize(context.Background(), TTSSynthesisRequest{Text: "慢", Voice: "v", Rate: 1, Format: "mp3"})
	requireTTSError(t, err, "provider_timeout", http.StatusGatewayTimeout)
}

func TestOpenAITTSProviderValidation(t *testing.T) {
	if _, err := NewOpenAICompatibleTTSProvider(OpenAITTSSettings{BaseURL: "https://x.example.com/v1"}, time.Second); err == nil {
		t.Fatal("missing model must be rejected")
	} else {
		requireTTSError(t, err, "invalid_config", 400)
	}
	if _, err := NewOpenAICompatibleTTSProvider(OpenAITTSSettings{BaseURL: "file:///etc/passwd", Model: "m"}, time.Second); err == nil {
		t.Fatal("non-http endpoint must be rejected")
	}

	srv, captured := newOpenAITTSTestServer(t, audioResponder("never"))
	p := newTestOpenAIProvider(t, srv.URL, nil)
	ctx := context.Background()
	_, err := p.Synthesize(ctx, TTSSynthesisRequest{Text: "x", Voice: "alloy", Rate: 1, Format: "mp4"})
	requireTTSError(t, err, "invalid_request", 400)
	_, err = p.Synthesize(ctx, TTSSynthesisRequest{Text: "x", Voice: "", Rate: 1, Format: "mp3"})
	requireTTSError(t, err, "invalid_request", 400)
	if n := len(captured()); n != 0 {
		t.Fatalf("invalid requests must not reach the upstream, got %d", n)
	}

	if !strings.HasPrefix(p.Fingerprint(), "openai|"+srv.URL+"/v1/audio/speech|tts-model|") || strings.Contains(p.Fingerprint(), "sk-") {
		t.Fatalf("fingerprint must identify the endpoint/model without secrets: %q", p.Fingerprint())
	}
}

func TestOpenAITTSVoicesFromConfig(t *testing.T) {
	p := newTestOpenAIProvider(t, "https://tts.example.com", func(s *OpenAITTSSettings) {
		s.Voices = []string{"alloy", "nova"}
		s.Casting = TTSCasting{Narrator: "alloy", Male: []string{"onyx"}, Female: []string{"nova"}, Thought: "sage"}
	})
	voices, source, err := p.Voices(context.Background(), true)
	if err != nil || source != "config" {
		t.Fatalf("Voices: source=%q err=%v", source, err)
	}
	got := map[string]string{}
	for _, v := range voices {
		got[v.ID] = v.Gender
	}
	want := map[string]string{"alloy": "", "nova": "female", "onyx": "male", "sage": ""}
	if len(got) != len(want) {
		t.Fatalf("voices = %v, want %v", got, want)
	}
	for id, gender := range want {
		if g, ok := got[id]; !ok || g != gender {
			t.Fatalf("voice %q gender = %q (present=%v), want %q", id, g, ok, gender)
		}
	}
}
