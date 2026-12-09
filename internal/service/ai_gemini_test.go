package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestResolveGeminiGenerateURLAndModelNormalization(t *testing.T) {
	tests := []struct {
		name   string
		rawURL string
		model  string
		stream bool
		want   string
	}{
		{
			name:   "standard v1beta base",
			rawURL: "https://generativelanguage.googleapis.com/v1beta",
			model:  "gemini-2.5-flash",
			want:   "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent",
		},
		{
			name:   "trailing slash and models prefix",
			rawURL: "https://generativelanguage.googleapis.com/v1beta/",
			model:  "models/gemini-3.8-flash",
			want:   "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.8-flash:generateContent",
		},
		{
			name:   "bare host adds v1beta",
			rawURL: "https://generativelanguage.googleapis.com",
			model:  "gemini-2.5-pro",
			want:   "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-pro:generateContent",
		},
		{
			name:   "full pasted endpoint with key param is stripped",
			rawURL: "https://generativelanguage.googleapis.com/v1beta/models/gemini-1.5-pro:generateContent?key=old-secret",
			model:  "gemini-2.5-flash",
			stream: true,
			want:   "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:streamGenerateContent?alt=sse",
		},
		{
			name:   "openai compatibility suffix stripped when provider is google",
			rawURL: "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions",
			model:  "gemini-2.5-flash",
			want:   "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-flash:generateContent",
		},
		{
			name:   "custom reverse proxy path preserved",
			rawURL: "https://proxy.example.com/gemini/v1beta/",
			model:  "",
			want:   "https://proxy.example.com/gemini/v1beta/models/gemini-4-hydrogen:generateContent",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveGeminiGenerateURL(tt.rawURL, tt.model, tt.stream)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCallGeminiUsesHeaderSystemInstructionInlineDataAndThinkingFloor(t *testing.T) {
	var capturedPath string
	var capturedQuery string
	var capturedAPIKey string
	var capturedBody map[string]interface{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedQuery = r.URL.RawQuery
		capturedAPIKey = r.Header.Get("x-goog-api-key")
		_ = json.NewDecoder(r.Body).Decode(&capturedBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates":[{"content":{"parts":[{"text":"OK"}]},"finishReason":"STOP"}],
			"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":1,"totalTokenCount":6}
		}`))
	}))
	defer server.Close()

	cfg := AIConfig{
		CloudAPIKey: "  AIza-secret-key  ",
		CloudModel:  "models/gemini-2.5-flash",
	}
	got, usage, err := callGemini(cfg, server.URL+"/v1beta/", "Be concise.", "Reply OK", 10, 0.2, []ImageContent{
		{Base64: "YWJj", MimeType: "image/png"},
	})
	if err != nil {
		t.Fatalf("callGemini failed: %v", err)
	}
	if got != "OK" || usage.TotalTokens != 6 {
		t.Fatalf("got=%q usage=%+v", got, usage)
	}
	if capturedPath != "/v1beta/models/gemini-2.5-flash:generateContent" {
		t.Fatalf("unexpected path: %q", capturedPath)
	}
	if strings.Contains(capturedQuery, "key=") {
		t.Fatalf("API key must not be sent in URL query string, got %q", capturedQuery)
	}
	if capturedAPIKey != "AIza-secret-key" {
		t.Fatalf("x-goog-api-key = %q, want trimmed key", capturedAPIKey)
	}

	// Verify native systemInstruction
	sysInst, ok := capturedBody["systemInstruction"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected systemInstruction in payload, got %#v", capturedBody)
	}
	sysParts := sysInst["parts"].([]interface{})
	if sysParts[0].(map[string]interface{})["text"] != "Be concise." {
		t.Fatalf("unexpected systemInstruction parts: %#v", sysParts)
	}

	// Verify role=user and camelCase inlineData
	contents := capturedBody["contents"].([]interface{})
	firstContent := contents[0].(map[string]interface{})
	if firstContent["role"] != "user" {
		t.Fatalf("contents[0].role = %#v, want user", firstContent["role"])
	}
	parts := firstContent["parts"].([]interface{})
	if len(parts) != 2 {
		t.Fatalf("expected 2 parts (text + inlineData), got %d", len(parts))
	}
	inlineData := parts[1].(map[string]interface{})["inlineData"].(map[string]interface{})
	if inlineData["mimeType"] != "image/png" || inlineData["data"] != "YWJj" {
		t.Fatalf("unexpected inlineData: %#v", inlineData)
	}

	// Verify thinking floor raised tiny MaxTokens=10 to >= 4096
	genCfg := capturedBody["generationConfig"].(map[string]interface{})
	if gotMax := int(genCfg["maxOutputTokens"].(float64)); gotMax < geminiThinkingMinOutputTokens {
		t.Fatalf("maxOutputTokens = %d, want >= %d for thinking model", gotMax, geminiThinkingMinOutputTokens)
	}
	if _, hasTemp := genCfg["temperature"]; !hasTemp {
		t.Fatalf("expected temperature for gemini-2.5-flash, got %#v", genCfg)
	}
}

func TestCallGemini4OmitsDeprecatedTemperature(t *testing.T) {
	var capturedBody map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&capturedBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"ok\":true}"}]},"finishReason":"STOP"}]}`))
	}))
	defer server.Close()

	got, _, err := callGeminiWithOptions(AIConfig{CloudAPIKey: "k", CloudModel: "gemini-4-hydrogen"}, server.URL, "sys", "Reply JSON", 4000, 0.3, nil, geminiPayloadOptions{JSONMode: true})
	if err != nil {
		t.Fatalf("callGemini failed for gemini-4-hydrogen: %v", err)
	}
	if got != `{"ok":true}` {
		t.Fatalf("got %q, want JSON", got)
	}
	genCfg := capturedBody["generationConfig"].(map[string]interface{})
	if _, hasTemp := genCfg["temperature"]; hasTemp {
		t.Fatalf("gemini-4 requests should omit deprecated temperature, got %#v", genCfg)
	}
	if gotMax := int(genCfg["maxOutputTokens"].(float64)); gotMax != 4000+geminiThinkingHeadroom {
		t.Fatalf("maxOutputTokens = %d, want %d (requested + thinking headroom)", gotMax, 4000+geminiThinkingHeadroom)
	}
	thinkingCfg, ok := genCfg["thinkingConfig"].(map[string]interface{})
	if !ok || thinkingCfg["thinkingLevel"] != "low" {
		t.Fatalf("expected thinkingConfig.thinkingLevel=low for gemini-4, got %#v", genCfg["thinkingConfig"])
	}
	if genCfg["responseMimeType"] != "application/json" {
		t.Fatalf("expected responseMimeType=application/json in JSONMode, got %#v", genCfg["responseMimeType"])
	}
}

func TestCallGeminiFallsBackWhenProxyRejectsThinkingConfigAndDetectsTruncatedJSON(t *testing.T) {
	t.Run("retries once without thinkingConfig on HTTP 400", func(t *testing.T) {
		var calls int
		var sawSecondWithoutThinking bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			var body map[string]interface{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			genCfg := body["generationConfig"].(map[string]interface{})
			if calls == 1 {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"message":"Unknown name \"thinkingConfig\""}}`))
				return
			}
			_, hasThinking := genCfg["thinkingConfig"]
			sawSecondWithoutThinking = !hasThinking
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"OK"}]},"finishReason":"STOP"}]}`))
		}))
		defer server.Close()

		got, _, err := callGemini(AIConfig{CloudAPIKey: "k", CloudModel: "gemini-4-hydrogen"}, server.URL, "sys", "hi", 100, 0.3, nil)
		if err != nil {
			t.Fatalf("expected fallback retry to succeed, got %v", err)
		}
		if got != "OK" || calls != 2 || !sawSecondWithoutThinking {
			t.Fatalf("got=%q calls=%d sawSecondWithoutThinking=%v", got, calls, sawSecondWithoutThinking)
		}
	})

	t.Run("truncated JSON at MAX_TOKENS returns clear error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"candidates":[{"content":{"parts":[{"text":"{\"recap\":\"\",\"segments\":[{\"text\":\"半截"}]},"finishReason":"MAX_TOKENS"}],
				"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":50,"thoughtsTokenCount":12000,"totalTokenCount":12150}
			}`))
		}))
		defer server.Close()

		_, _, err := callGeminiWithOptions(AIConfig{CloudAPIKey: "k", CloudModel: "gemini-4-hydrogen"}, server.URL, "sys", "chunk", 4000, 0.3, nil, geminiPayloadOptions{JSONMode: true})
		if err == nil || !strings.Contains(err.Error(), "truncated JSON") {
			t.Fatalf("expected truncated JSON error, got %v", err)
		}
	})
}

func TestCallGeminiDoesNotRetry4xxAndReportsBlockAndMaxTokens(t *testing.T) {
	t.Run("HTTP 404 is not retried", func(t *testing.T) {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":404,"message":"models/gemini-1.5-pro is not found"}}`))
		}))
		defer server.Close()

		cfg := AIConfig{
			EnableCloudAI: true,
			CloudProvider: "google",
			CloudAPIKey:   "test-key",
			CloudAPIURL:   server.URL + "/v1beta",
			CloudModel:    "gemini-1.5-pro",
			MaxRetries:    2,
		}
		_, err := CallCloudLLM(cfg, "sys", "hi", &LLMCallOptions{Scenario: "test"})
		if err == nil {
			t.Fatal("expected 404 error")
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1 (404 must not retry)", calls.Load())
		}
		if strings.Contains(err.Error(), "after 2 retries") {
			t.Fatalf("expected direct 404 error, got %v", err)
		}
	})

	t.Run("MAX_TOKENS with thought only returns actionable error instead of leaking thought", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"candidates":[{"content":{"parts":[{"text":"internal reasoning","thought":true}]},"finishReason":"MAX_TOKENS"}],
				"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":0,"thoughtsTokenCount":2048,"totalTokenCount":2058}
			}`))
		}))
		defer server.Close()

		_, _, err := callGemini(AIConfig{CloudAPIKey: "k", CloudModel: "gemini-2.5-flash"}, server.URL, "sys", "usr", 2048, 0.3, nil)
		if err == nil {
			t.Fatal("expected error when response only has thought parts and MAX_TOKENS")
		}
		if !strings.Contains(err.Error(), "maxOutputTokens") {
			t.Fatalf("expected actionable maxOutputTokens error, got %v", err)
		}
	})

	t.Run("promptFeedback blockReason reported", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"promptFeedback":{"blockReason":"SAFETY"}}`))
		}))
		defer server.Close()

		_, _, err := callGemini(AIConfig{CloudAPIKey: "k", CloudModel: "gemini-2.5-flash"}, server.URL, "sys", "usr", 2048, 0.3, nil)
		if err == nil || !strings.Contains(err.Error(), "SAFETY") {
			t.Fatalf("expected SAFETY blockReason error, got %v", err)
		}
	})
}

func TestStreamGeminiSkipsThoughtsHandlesMultiPartAndLargeChunks(t *testing.T) {
	largeTail := strings.Repeat("a", 80*1024) // > 64KB default bufio.Scanner limit
	var capturedAPIKey string
	var capturedQuery string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAPIKey = r.Header.Get("x-goog-api-key")
		capturedQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "text/event-stream")
		// Chunk 1: thought-only part
		_, _ = w.Write([]byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"secret chain of thought\",\"thought\":true}]}}]}\n\n"))
		// Chunk 2: thought in Parts[0] AND real answer in Parts[1], without space after "data:"
		_, _ = w.Write([]byte("data:{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"more thinking\",\"thought\":true},{\"text\":\"Hello \"}]}}]}\n\n"))
		// Chunk 3: >64KB line with final text
		_, _ = w.Write([]byte(`data: {"candidates":[{"content":{"parts":[{"text":"` + largeTail + `"}]},"finishReason":"STOP"}]}` + "\n\n"))
	}))
	defer server.Close()

	var out strings.Builder
	done := false
	err := streamGemini(AIConfig{CloudAPIKey: "key-123", CloudModel: "models/gemini-2.5-flash"}, server.URL+"/", "sys", "usr", 100, 0.3, func(chunk StreamChunk) bool {
		out.WriteString(chunk.Content)
		if chunk.Done {
			done = true
		}
		return true
	})
	if err != nil {
		t.Fatalf("streamGemini failed: %v", err)
	}
	if capturedAPIKey != "key-123" || strings.Contains(capturedQuery, "key=") {
		t.Fatalf("header=%q query=%q", capturedAPIKey, capturedQuery)
	}
	if !done {
		t.Fatal("expected Done chunk")
	}
	if strings.Contains(out.String(), "secret chain") || strings.Contains(out.String(), "more thinking") {
		t.Fatalf("stream leaked thought content: %q", out.String()[:min(len(out.String()), 120)])
	}
	want := "Hello " + largeTail
	if out.String() != want {
		t.Fatalf("got len=%d, want len=%d", out.Len(), len(want))
	}
}

func TestFetchGeminiModelsPaginatesFiltersAndSorts(t *testing.T) {
	var pages int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "my-gemini-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v1beta/models" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		pages++
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("pageToken") == "" {
			_, _ = w.Write([]byte(`{
				"models": [
					{"name":"models/text-embedding-004","displayName":"Embedding","supportedGenerationMethods":["embedContent"]},
					{"name":"models/gemini-2.5-flash","displayName":"Gemini 2.5 Flash","supportedGenerationMethods":["generateContent","countTokens"]},
					{"name":"models/gemma-3-27b-it","displayName":"Gemma 3 27B","supportedGenerationMethods":["generateContent"]}
				],
				"nextPageToken": "page-2"
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"models": [
				{"name":"models/gemini-3.8-flash","displayName":"Gemini 3.8 Flash","supportedGenerationMethods":["generateContent"]},
				{"name":"models/aqa","displayName":"AQA","supportedGenerationMethods":["generateContent"]}
			]
		}`))
	}))
	defer server.Close()

	models, err := FetchGeminiModels(server.URL, "  my-gemini-key ")
	if err != nil {
		t.Fatalf("FetchGeminiModels failed: %v", err)
	}
	if pages != 2 {
		t.Fatalf("expected 2 pages fetched, got %d", pages)
	}
	if len(models) != 3 {
		t.Fatalf("models = %#v, want 3 generateContent models", models)
	}
	// Newer gemini models should sort first, then non-gemini models.
	if models[0].ID != "gemini-3.8-flash" || models[1].ID != "gemini-2.5-flash" || models[2].ID != "gemma-3-27b-it" {
		t.Fatalf("unexpected model order: %#v", models)
	}
	if models[0].Name != "Gemini 3.8 Flash" {
		t.Fatalf("displayName lost: %#v", models[0])
	}
}
