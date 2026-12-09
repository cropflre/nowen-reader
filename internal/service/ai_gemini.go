package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	defaultGeminiModel            = "gemini-4-hydrogen"
	geminiThinkingHeadroom        = 8192
	geminiThinkingMinOutputTokens = 8192
	geminiMaxOutputTokensCap      = 65536
)

type geminiPayloadOptions struct {
	JSONMode              bool
	DisableThinkingConfig bool
	DisableJSONMode       bool
}

// normalizeGeminiModel cleans user-entered or API-returned Gemini model names
// (e.g. "models/gemini-2.5-flash" -> "gemini-2.5-flash").
func normalizeGeminiModel(model string) string {
	model = strings.TrimSpace(model)
	for _, prefix := range []string{"publishers/google/models/", "models/"} {
		if len(model) > len(prefix) && strings.EqualFold(model[:len(prefix)], prefix) {
			model = strings.TrimSpace(model[len(prefix):])
			break
		}
	}
	model = strings.TrimLeft(model, "/")
	if model == "" {
		if preset, ok := ProviderPresets["google"]; ok && preset.DefaultModel != "" {
			return preset.DefaultModel
		}
		return defaultGeminiModel
	}
	return model
}

// isGemini4Model reports whether the target model belongs to the Gemini 4 family,
// where sampling parameters like temperature are deprecated in favor of thinkingConfig.
func isGemini4Model(model string) bool {
	return strings.HasPrefix(strings.ToLower(normalizeGeminiModel(model)), "gemini-4")
}

// isGeminiThinkingLevelModel reports whether the model belongs to Gemini 3/4
// families that support generationConfig.thinkingConfig.thinkingLevel.
func isGeminiThinkingLevelModel(model string) bool {
	m := strings.ToLower(normalizeGeminiModel(model))
	return strings.HasPrefix(m, "gemini-3") || strings.HasPrefix(m, "gemini-4")
}

// isGeminiThinkingModel reports whether a Gemini model uses internal thinking
// tokens that share the generationConfig.maxOutputTokens ceiling.
func isGeminiThinkingModel(model string) bool {
	m := strings.ToLower(normalizeGeminiModel(model))
	return strings.Contains(m, "thinking") ||
		strings.HasPrefix(m, "gemini-2.5") ||
		strings.HasPrefix(m, "gemini-3") ||
		strings.HasPrefix(m, "gemini-4") ||
		strings.HasPrefix(m, "gemini-exp")
}

// geminiEffectiveMaxOutputTokens reserves dedicated thinking headroom on top of
// the caller's requested visible output budget so Gemini thinking models do not
// exhaust maxOutputTokens on hidden thoughts (which share the same ceiling).
func geminiEffectiveMaxOutputTokens(model string, requestedMaxTokens int) int {
	if !isGeminiThinkingModel(model) {
		if requestedMaxTokens <= 0 {
			return 2048
		}
		return requestedMaxTokens
	}
	base := requestedMaxTokens
	if base <= 0 {
		base = 2000
	}
	effective := base + geminiThinkingHeadroom
	if effective < geminiThinkingMinOutputTokens {
		effective = geminiThinkingMinOutputTokens
	}
	if effective > geminiMaxOutputTokensCap {
		effective = geminiMaxOutputTokensCap
	}
	return effective
}

// resolveGeminiBaseURL normalizes user-provided Gemini API URLs, supporting:
//   - official base URLs with or without trailing slash (.../v1beta, .../v1beta/)
//   - bare origins (https://generativelanguage.googleapis.com -> .../v1beta)
//   - full pasted endpoints (.../v1beta/models/gemini-2.5-flash:generateContent)
//   - accidentally pasted Google OpenAI-compat URLs (.../v1beta/openai)
//   - custom reverse proxies with custom path prefixes
func resolveGeminiBaseURL(rawURL string) (*url.URL, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		if preset, ok := ProviderPresets["google"]; ok {
			rawURL = strings.TrimSpace(preset.APIURL)
		}
	}
	if rawURL == "" {
		return nil, fmt.Errorf("Gemini API URL is empty")
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Gemini API URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("invalid Gemini API URL scheme: %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("invalid Gemini API URL: missing host")
	}

	cleanPath := strings.TrimRight(u.Path, "/")
	if idx := strings.Index(cleanPath, "/models/"); idx >= 0 {
		cleanPath = cleanPath[:idx]
	} else if strings.HasSuffix(cleanPath, "/models") {
		cleanPath = strings.TrimSuffix(cleanPath, "/models")
	}
	for _, suffix := range []string{"/openai/chat/completions", "/openai/models", "/openai"} {
		if strings.HasSuffix(cleanPath, suffix) {
			cleanPath = strings.TrimSuffix(cleanPath, suffix)
			break
		}
	}
	cleanPath = strings.TrimRight(cleanPath, "/")
	if cleanPath == "" {
		cleanPath = "/v1beta"
	}

	q := u.Query()
	q.Del("key")
	q.Del("alt")
	u.RawQuery = q.Encode()
	u.Path = cleanPath
	u.RawPath = ""
	u.Fragment = ""
	return u, nil
}

func resolveGeminiGenerateURL(rawURL, model string, stream bool) (string, error) {
	u, err := resolveGeminiBaseURL(rawURL)
	if err != nil {
		return "", err
	}
	m := normalizeGeminiModel(model)
	action := ":generateContent"
	if stream {
		action = ":streamGenerateContent"
		q := u.Query()
		q.Set("alt", "sse")
		u.RawQuery = q.Encode()
	}
	u.Path = u.Path + "/models/" + m + action
	return u.String(), nil
}

func resolveGeminiModelsURL(rawURL, pageToken string) (string, error) {
	u, err := resolveGeminiBaseURL(rawURL)
	if err != nil {
		return "", err
	}
	u.Path = u.Path + "/models"
	q := u.Query()
	q.Set("pageSize", "200")
	if pageToken != "" {
		q.Set("pageToken", pageToken)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func buildGeminiGeneratePayload(model, systemPrompt, userPrompt string, maxTokens int, temperature float64, images []ImageContent, opts geminiPayloadOptions) ([]byte, int, error) {
	effectiveMaxTokens := geminiEffectiveMaxOutputTokens(model, maxTokens)

	parts := make([]interface{}, 0, 1+len(images))
	if userPrompt != "" || len(images) == 0 {
		parts = append(parts, map[string]string{"text": userPrompt})
	}
	for _, img := range images {
		if img.Base64 != "" {
			mimeType := img.MimeType
			if mimeType == "" {
				mimeType = "image/jpeg"
			}
			parts = append(parts, map[string]interface{}{
				"inlineData": map[string]string{
					"mimeType": mimeType,
					"data":     img.Base64,
				},
			})
		}
	}

	genConfig := map[string]interface{}{
		"maxOutputTokens": effectiveMaxTokens,
	}
	if !isGemini4Model(model) {
		genConfig["temperature"] = temperature
	}
	if isGeminiThinkingLevelModel(model) && !opts.DisableThinkingConfig {
		// Default thinkingLevel on Gemini 3/4 (often "high") can burn 4000+ tokens
		// on internal reasoning for routine reading/audiobook JSON tasks. "low"
		// is supported across all Gemini 3/4 tiers and keeps latency & token use sane.
		genConfig["thinkingConfig"] = map[string]interface{}{
			"thinkingLevel": "low",
		}
	}
	if opts.JSONMode && !opts.DisableJSONMode {
		genConfig["responseMimeType"] = "application/json"
	}

	payload := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"role":  "user",
				"parts": parts,
			},
		},
		"generationConfig": genConfig,
	}
	if strings.TrimSpace(systemPrompt) != "" {
		payload["systemInstruction"] = map[string]interface{}{
			"parts": []map[string]string{
				{"text": systemPrompt},
			},
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, effectiveMaxTokens, fmt.Errorf("encode Gemini request: %w", err)
	}
	return body, effectiveMaxTokens, nil
}

// shouldRetryGeminiWithoutOptionalConfig detects HTTP 400 validation failures
// from older or third-party Gemini relays that do not accept thinkingConfig or
// responseMimeType, returning the adjusted payload options for a single retry.
func shouldRetryGeminiWithoutOptionalConfig(statusCode int, respBody string, model string, opts geminiPayloadOptions) (geminiPayloadOptions, bool) {
	if statusCode != http.StatusBadRequest {
		return opts, false
	}
	lower := strings.ToLower(respBody)
	next := opts
	changed := false
	if isGeminiThinkingLevelModel(model) && !opts.DisableThinkingConfig &&
		(strings.Contains(lower, "thinkingconfig") || strings.Contains(lower, "thinkinglevel") || strings.Contains(lower, "thinking_config") || strings.Contains(lower, "thinking_level")) {
		next.DisableThinkingConfig = true
		changed = true
	}
	if opts.JSONMode && !opts.DisableJSONMode &&
		(strings.Contains(lower, "responsemimetype") || strings.Contains(lower, "response_mime_type")) {
		next.DisableJSONMode = true
		changed = true
	}
	return next, changed
}

// FetchGeminiModels queries Gemini's native GET /models discovery endpoint and
// returns models capable of generateContent (with "models/" prefix stripped).
func FetchGeminiModels(apiURL, apiKey string) ([]OpenAICompatibleModel, error) {
	apiKey = strings.TrimSpace(apiKey)
	client := &http.Client{Timeout: 30 * time.Second}

	models := make([]OpenAICompatibleModel, 0, 32)
	seen := make(map[string]struct{})
	pageToken := ""

	for page := 0; page < 5; page++ {
		reqURL, err := resolveGeminiModelsURL(apiURL, pageToken)
		if err != nil {
			return nil, err
		}

		req, err := http.NewRequest(http.MethodGet, reqURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build Gemini models request: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		if apiKey != "" {
			req.Header.Set("x-goog-api-key", apiKey)
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}

		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("read Gemini models response: %w", readErr)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, newLLMHTTPError("Gemini models", resp.StatusCode, string(respBody))
		}

		var payload struct {
			Models []struct {
				Name                       string   `json:"name"`
				DisplayName                string   `json:"displayName"`
				SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
			} `json:"models"`
			NextPageToken string `json:"nextPageToken"`
		}
		if err := json.Unmarshal(respBody, &payload); err != nil {
			return nil, fmt.Errorf("parse Gemini models response: %w", err)
		}

		for _, item := range payload.Models {
			if len(item.SupportedGenerationMethods) > 0 {
				supportsGenerate := false
				for _, m := range item.SupportedGenerationMethods {
					if strings.EqualFold(strings.TrimSpace(m), "generateContent") {
						supportsGenerate = true
						break
					}
				}
				if !supportsGenerate {
					continue
				}
			}

			rawName := strings.TrimSpace(item.Name)
			if rawName == "" {
				continue
			}
			id := normalizeGeminiModel(rawName)
			lowerID := strings.ToLower(id)
			if strings.Contains(lowerID, "embedding") || lowerID == "aqa" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			models = append(models, OpenAICompatibleModel{
				ID:   id,
				Name: strings.TrimSpace(item.DisplayName),
			})
		}

		if strings.TrimSpace(payload.NextPageToken) == "" {
			break
		}
		pageToken = strings.TrimSpace(payload.NextPageToken)
	}

	sort.Slice(models, func(i, j int) bool {
		a := strings.ToLower(models[i].ID)
		b := strings.ToLower(models[j].ID)
		aGem := strings.HasPrefix(a, "gemini-")
		bGem := strings.HasPrefix(b, "gemini-")
		if aGem != bGem {
			return aGem
		}
		if aGem && bGem {
			// Newer Gemini model versions (e.g. gemini-3.8-flash, gemini-2.5-flash) first.
			return a > b
		}
		return a < b
	})
	return models, nil
}
