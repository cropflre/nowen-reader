package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nowen-reader/nowen-reader/internal/service"
)

func TestAIHandlerGeminiModelsAndTestConnection(t *testing.T) {
	t.Setenv("DATA_DIR", t.TempDir())
	r := setupTestRouter(t)
	cookie := registerAndLogin(t, r)

	var seenGenerateMaxTokens int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("x-goog-api-key") != "AIza-test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid key"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.URL.Path {
		case "/v1beta/models":
			_, _ = w.Write([]byte(`{
				"models": [
					{"name":"models/gemini-3.8-flash","displayName":"Gemini 3.8 Flash","supportedGenerationMethods":["generateContent"]},
					{"name":"models/gemini-2.5-flash","displayName":"Gemini 2.5 Flash","supportedGenerationMethods":["generateContent"]}
				]
			}`))
		case "/v1beta/models/gemini-3.8-flash:generateContent":
			var body struct {
				GenerationConfig struct {
					MaxOutputTokens int `json:"maxOutputTokens"`
				} `json:"generationConfig"`
			}
			_ = json.NewDecoder(req.Body).Decode(&body)
			seenGenerateMaxTokens = body.GenerationConfig.MaxOutputTokens
			_, _ = w.Write([]byte(`{
				"candidates":[{"content":{"parts":[{"text":"thinking...","thought":true},{"text":"OK"}]},"finishReason":"STOP"}],
				"usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":1,"thoughtsTokenCount":25,"totalTokenCount":34}
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()

	// 1. Save Gemini settings with surrounding whitespace to verify trimming.
	w := performAuthedRequest(r, http.MethodPut, "/api/ai/settings", map[string]interface{}{
		"enableCloudAI": true,
		"cloudProvider": "google",
		"cloudApiKey":   "  AIza-test-key  ",
		"cloudApiUrl":   "  " + upstream.URL + "/v1beta/  ",
		"cloudModel":    "  gemini-3.8-flash  ",
		"maxTokens":     2000,
		"maxRetries":    1,
	}, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT /api/ai/settings = %d %s", w.Code, w.Body.String())
	}

	// 2. GET /api/ai/models?provider=google must dynamically query upstream /v1beta/models.
	w = performAuthedRequest(r, http.MethodGet, "/api/ai/models?provider=google", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /api/ai/models = %d %s", w.Code, w.Body.String())
	}
	var modelsResp struct {
		Source string                          `json:"source"`
		Models []service.OpenAICompatibleModel `json:"models"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &modelsResp); err != nil {
		t.Fatal(err)
	}
	if modelsResp.Source != "remote" {
		t.Fatalf("source = %q, want remote", modelsResp.Source)
	}
	if len(modelsResp.Models) != 2 || modelsResp.Models[0].ID != "gemini-3.8-flash" {
		t.Fatalf("unexpected models: %#v", modelsResp.Models)
	}

	// 3. POST /api/ai/test must succeed against a thinking Gemini model and send ample maxOutputTokens.
	w = performAuthedRequest(r, http.MethodPost, "/api/ai/test", nil, cookie)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/ai/test = %d %s", w.Code, w.Body.String())
	}
	var testResp struct {
		Success bool   `json:"success"`
		Reply   string `json:"reply"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &testResp); err != nil {
		t.Fatal(err)
	}
	if !testResp.Success || testResp.Reply != "OK" {
		t.Fatalf("unexpected test response: %+v", testResp)
	}
	if seenGenerateMaxTokens < 512 {
		t.Fatalf("expected maxOutputTokens >= 512 on test connection, got %d", seenGenerateMaxTokens)
	}
}
