package service

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	thinkBlockRe   = regexp.MustCompile(`(?is)<think>.*?</think>`)
	thinkTagOnlyRe = regexp.MustCompile(`(?i)</?think>`)
)

// stripThinkTags removes reasoning <think>...</think> wrappers from LLM output.
// If removing closed think blocks leaves non-empty content, that content is returned;
// otherwise lone <think>/<​/think> tags are unwrapped so thinking-only payloads are not lost.
func stripThinkTags(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	withoutBlocks := strings.TrimSpace(thinkBlockRe.ReplaceAllString(trimmed, ""))
	if withoutBlocks != "" {
		return strings.TrimSpace(thinkTagOnlyRe.ReplaceAllString(withoutBlocks, ""))
	}
	return strings.TrimSpace(thinkTagOnlyRe.ReplaceAllString(trimmed, ""))
}

// extractOpenAIMessageText supports both standard string content and multipart
// array content ([{"type":"text","text":"..."}]) returned by some OpenAI-compatible gateways.
func extractOpenAIMessageText(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var parts []struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var sb strings.Builder
		for _, p := range parts {
			partType := strings.ToLower(strings.TrimSpace(p.Type))
			if partType != "" && partType != "text" && partType != "output_text" {
				continue
			}
			val := p.Text
			if val == "" {
				val = p.Content
			}
			if val != "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(val)
			}
		}
		return sb.String()
	}
	return ""
}

// ============================================================
// Cloud LLM Unified Caller (增强版)
// ============================================================

// LLMCallOptions 调用选项
type LLMCallOptions struct {
	// 场景标识，用于统计（如 translate, summary, tag, chat）
	Scenario string
	// 覆盖 config 的 MaxTokens（0 表示使用 config 的值）
	MaxTokens int
	// 覆盖 config 的 Temperature（nil 表示使用默认 0.3）
	Temperature *float64
	// 图片列表（多模态）
	Images []ImageContent
	// 期望严格 JSON 输出（对支持原生 JSON 模式的供应商如 Gemini 启用 responseMimeType）
	JSONMode bool
}

// CallCloudLLM 调用 LLM，支持重试和 token 统计。
// 优先使用本地模型（如果启用且运行中），否则使用云端模型。
// opts 可传 nil 使用默认选项。
func CallCloudLLM(cfg AIConfig, systemPrompt, userPrompt string, opts *LLMCallOptions) (string, error) {
	// 优先尝试本地模型
	if cfg.EnableLocalAI && LocalAI.IsRunning() {
		result, err := callLocalLLM(cfg, systemPrompt, userPrompt, opts)
		if err == nil {
			return result, nil
		}
		log.Printf("[AI] 本地模型调用失败，回退到云端: %v", err)
	}

	if !cfg.EnableCloudAI || cfg.CloudAPIKey == "" {
		return "", fmt.Errorf("cloud AI not configured")
	}

	if opts == nil {
		opts = &LLMCallOptions{}
	}

	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			// 指数退避：1s, 2s, 4s...
			backoff := time.Duration(math.Pow(2, float64(attempt-1))) * time.Second
			log.Printf("[AI] Retry %d/%d after %v (error: %v)", attempt, maxRetries, backoff, lastErr)
			time.Sleep(backoff)
		}

		start := time.Now()
		result, usage, err := callCloudLLMOnce(cfg, systemPrompt, userPrompt, opts)
		duration := time.Since(start).Milliseconds()

		// 记录使用量
		record := AIUsageRecord{
			Timestamp:    time.Now(),
			Provider:     cfg.CloudProvider,
			Model:        cfg.CloudModel,
			PromptTokens: usage.PromptTokens,
			OutputTokens: usage.OutputTokens,
			TotalTokens:  usage.TotalTokens,
			Scenario:     opts.Scenario,
			Success:      err == nil,
			DurationMs:   duration,
		}
		recordUsage(record)

		if err == nil {
			return result, nil
		}

		lastErr = err

		// 4xx 参数/认证错误通常是确定性的，原样重试不会改变结果。
		// 仅对网络错误、429/408/425 和 5xx 等瞬态错误继续重试。
		if !isRetryableLLMError(err) {
			return "", err
		}
	}

	return "", fmt.Errorf("after %d retries: %w", maxRetries, lastErr)
}

// tokenUsage 从 API 响应中提取的 token 使用量
type tokenUsage struct {
	PromptTokens int
	OutputTokens int
	TotalTokens  int
}

// callLocalLLM 调用本地模型（通过 llama.cpp 的 OpenAI Compatible API）
func callLocalLLM(cfg AIConfig, systemPrompt, userPrompt string, opts *LLMCallOptions) (string, error) {
	if opts == nil {
		opts = &LLMCallOptions{}
	}

	apiURL := LocalAI.GetAPIURL()
	maxTokens := cfg.MaxTokens
	if opts.MaxTokens > 0 {
		maxTokens = opts.MaxTokens
	}
	if maxTokens <= 0 {
		maxTokens = 2000
	}

	temp := 0.3
	if opts.Temperature != nil {
		temp = *opts.Temperature
	}

	start := time.Now()
	result, usage, err := callOpenAICompatible(cfg, apiURL, systemPrompt, userPrompt, maxTokens, temp, opts.Images)
	duration := time.Since(start).Milliseconds()

	// 记录使用量
	record := AIUsageRecord{
		Timestamp:    time.Now(),
		Provider:     "local",
		Model:        filepath.Base(cfg.LocalModelPath),
		PromptTokens: usage.PromptTokens,
		OutputTokens: usage.OutputTokens,
		TotalTokens:  usage.TotalTokens,
		Scenario:     opts.Scenario,
		Success:      err == nil,
		DurationMs:   duration,
	}
	recordUsage(record)

	return result, err
}

// callCloudLLMOnce 单次调用（不重试）
func callCloudLLMOnce(cfg AIConfig, systemPrompt, userPrompt string, opts *LLMCallOptions) (string, tokenUsage, error) {
	provider := cfg.CloudProvider
	apiURL := cfg.CloudAPIURL
	if apiURL == "" {
		if p, ok := ProviderPresets[provider]; ok {
			apiURL = p.APIURL
		}
	}

	maxTokens := cfg.MaxTokens
	if opts.MaxTokens > 0 {
		maxTokens = opts.MaxTokens
	}
	if maxTokens <= 0 {
		maxTokens = 2000
	}

	temp := 0.3
	if opts.Temperature != nil {
		temp = *opts.Temperature
	}

	switch provider {
	case "anthropic":
		return callAnthropic(cfg, apiURL, systemPrompt, userPrompt, maxTokens, temp, opts.Images)
	case "google":
		return callGeminiWithOptions(cfg, apiURL, systemPrompt, userPrompt, maxTokens, temp, opts.Images, geminiPayloadOptions{
			JSONMode: opts.JSONMode,
		})
	default:
		return callOpenAICompatible(cfg, apiURL, systemPrompt, userPrompt, maxTokens, temp, opts.Images)
	}
}

// ============================================================
// OpenAI Compatible Provider (含多模态)
// ============================================================

func callOpenAICompatible(cfg AIConfig, apiURL, systemPrompt, userPrompt string, maxTokens int, temperature float64, images []ImageContent) (string, tokenUsage, error) {
	reqURL, err := resolveOpenAICompatibleEndpoint(apiURL, "chat/completions")
	if err != nil {
		return "", tokenUsage{}, err
	}

	// 构建 messages
	messages := []interface{}{
		map[string]string{"role": "system", "content": systemPrompt},
	}

	// 用户消息：如果有图片，使用多模态格式
	if len(images) > 0 {
		contentParts := []interface{}{
			map[string]string{"type": "text", "text": userPrompt},
		}
		for _, img := range images {
			imageURL := ""
			if img.Base64 != "" {
				mimeType := img.MimeType
				if mimeType == "" {
					mimeType = "image/jpeg"
				}
				imageURL = fmt.Sprintf("data:%s;base64,%s", mimeType, img.Base64)
			} else if img.URL != "" {
				imageURL = img.URL
			}
			if imageURL != "" {
				contentParts = append(contentParts, map[string]interface{}{
					"type": "image_url",
					"image_url": map[string]string{
						"url": imageURL,
					},
				})
			}
		}
		messages = append(messages, map[string]interface{}{
			"role":    "user",
			"content": contentParts,
		})
	} else {
		messages = append(messages, map[string]string{
			"role":    "user",
			"content": userPrompt,
		})
	}

	body, err := json.Marshal(map[string]interface{}{
		"model":       cfg.CloudModel,
		"messages":    messages,
		"max_tokens":  maxTokens,
		"temperature": temperature,
	})
	if err != nil {
		return "", tokenUsage{}, fmt.Errorf("encode OpenAI-compatible request: %w", err)
	}

	client := &http.Client{Timeout: 120 * time.Second}
	req, err := http.NewRequest("POST", reqURL, strings.NewReader(string(body)))
	if err != nil {
		return "", tokenUsage{}, fmt.Errorf("build OpenAI-compatible request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.CloudAPIKey)

	resp, err := client.Do(req)
	if err != nil {
		return "", tokenUsage{}, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", tokenUsage{}, newLLMHTTPError("OpenAI", resp.StatusCode, string(respBody))
	}

	var data struct {
		Choices []struct {
			Message struct {
				Content          json.RawMessage `json:"content"`
				ReasoningContent string          `json:"reasoning_content"`
				Reasoning        string          `json:"reasoning"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &data); err != nil {
		preview := string(respBody)
		if len(preview) > 500 {
			preview = preview[:500]
		}
		return "", tokenUsage{}, fmt.Errorf("failed to parse OpenAI API response: %w\nResponse body: %s", err, preview)
	}
	if len(data.Choices) == 0 {
		return "", tokenUsage{}, fmt.Errorf("no response from LLM")
	}

	usage := tokenUsage{
		PromptTokens: data.Usage.PromptTokens,
		OutputTokens: data.Usage.CompletionTokens,
		TotalTokens:  data.Usage.TotalTokens,
	}

	msg := data.Choices[0].Message
	content := stripThinkTags(extractOpenAIMessageText(msg.Content))
	if content == "" {
		content = stripThinkTags(msg.ReasoningContent)
	}
	if content == "" {
		content = stripThinkTags(msg.Reasoning)
	}
	if content == "" {
		return "", usage, fmt.Errorf("empty response from LLM")
	}
	return content, usage, nil
}

// ============================================================
// Anthropic Provider (含多模态)
// ============================================================

func callAnthropic(cfg AIConfig, apiURL, systemPrompt, userPrompt string, maxTokens int, temperature float64, images []ImageContent) (string, tokenUsage, error) {
	reqURL := apiURL + "/v1/messages"

	// 构建 content
	var content []interface{}
	if len(images) > 0 {
		for _, img := range images {
			if img.Base64 != "" {
				mimeType := img.MimeType
				if mimeType == "" {
					mimeType = "image/jpeg"
				}
				content = append(content, map[string]interface{}{
					"type": "image",
					"source": map[string]string{
						"type":       "base64",
						"media_type": mimeType,
						"data":       img.Base64,
					},
				})
			}
		}
	}
	content = append(content, map[string]interface{}{
		"type": "text",
		"text": userPrompt,
	})

	body, _ := json.Marshal(map[string]interface{}{
		"model":       cfg.CloudModel,
		"max_tokens":  maxTokens,
		"temperature": temperature,
		"system":      systemPrompt,
		"messages":    []map[string]interface{}{{"role": "user", "content": content}},
	})

	client := &http.Client{Timeout: 120 * time.Second}
	req, err := http.NewRequest("POST", reqURL, strings.NewReader(string(body)))
	if err != nil {
		return "", tokenUsage{}, fmt.Errorf("build Anthropic request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", strings.TrimSpace(cfg.CloudAPIKey))
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := client.Do(req)
	if err != nil {
		return "", tokenUsage{}, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", tokenUsage{}, newLLMHTTPError("Anthropic", resp.StatusCode, string(respBody))
	}

	var data struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(respBody, &data); err != nil {
		return "", tokenUsage{}, err
	}

	usage := tokenUsage{
		PromptTokens: data.Usage.InputTokens,
		OutputTokens: data.Usage.OutputTokens,
		TotalTokens:  data.Usage.InputTokens + data.Usage.OutputTokens,
	}

	for _, c := range data.Content {
		if c.Type == "text" {
			return c.Text, usage, nil
		}
	}
	return "", usage, fmt.Errorf("no text in Anthropic response")
}

// ============================================================
// Google Gemini Provider (含多模态)
// ============================================================

func callGemini(cfg AIConfig, apiURL, systemPrompt, userPrompt string, maxTokens int, temperature float64, images []ImageContent) (string, tokenUsage, error) {
	return callGeminiWithOptions(cfg, apiURL, systemPrompt, userPrompt, maxTokens, temperature, images, geminiPayloadOptions{})
}

func callGeminiWithOptions(cfg AIConfig, apiURL, systemPrompt, userPrompt string, maxTokens int, temperature float64, images []ImageContent, payloadOpts geminiPayloadOptions) (string, tokenUsage, error) {
	reqURL, err := resolveGeminiGenerateURL(apiURL, cfg.CloudModel, false)
	if err != nil {
		return "", tokenUsage{}, err
	}

	body, effectiveMaxTokens, err := buildGeminiGeneratePayload(cfg.CloudModel, systemPrompt, userPrompt, maxTokens, temperature, images, payloadOpts)
	if err != nil {
		return "", tokenUsage{}, err
	}

	client := &http.Client{Timeout: 120 * time.Second}
	req, err := http.NewRequest("POST", reqURL, strings.NewReader(string(body)))
	if err != nil {
		return "", tokenUsage{}, fmt.Errorf("build Gemini request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey := strings.TrimSpace(cfg.CloudAPIKey); apiKey != "" {
		req.Header.Set("x-goog-api-key", apiKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", tokenUsage{}, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		if nextOpts, retry := shouldRetryGeminiWithoutOptionalConfig(resp.StatusCode, string(respBody), cfg.CloudModel, payloadOpts); retry {
			return callGeminiWithOptions(cfg, apiURL, systemPrompt, userPrompt, maxTokens, temperature, images, nextOpts)
		}
		return "", tokenUsage{}, newLLMHTTPError("Gemini", resp.StatusCode, string(respBody))
	}

	var data struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(respBody, &data); err != nil {
		return "", tokenUsage{}, err
	}

	usage := tokenUsage{
		PromptTokens: data.UsageMetadata.PromptTokenCount,
		OutputTokens: data.UsageMetadata.CandidatesTokenCount,
		TotalTokens:  data.UsageMetadata.TotalTokenCount,
	}

	var finishReason string
	var answerParts []string
	var thoughtParts []string
	if len(data.Candidates) > 0 {
		finishReason = strings.TrimSpace(data.Candidates[0].FinishReason)
		for _, p := range data.Candidates[0].Content.Parts {
			text := strings.TrimSpace(p.Text)
			if text == "" {
				continue
			}
			if p.Thought {
				thoughtParts = append(thoughtParts, text)
				continue
			}
			answerParts = append(answerParts, text)
		}
		if len(answerParts) > 0 {
			if out := stripThinkTags(strings.Join(answerParts, "\n")); out != "" {
				if payloadOpts.JSONMode && finishReason == "MAX_TOKENS" {
					extracted := extractJSON(out)
					if extracted == "" || !json.Valid([]byte(extracted)) {
						return "", usage, fmt.Errorf("Gemini truncated JSON output at maxOutputTokens (%d) (thoughtsTokenCount=%d, outputTokens=%d); try increasing Max Output Tokens", effectiveMaxTokens, data.UsageMetadata.ThoughtsTokenCount, data.UsageMetadata.CandidatesTokenCount)
					}
				}
				return out, usage, nil
			}
		}
	}

	if reason := strings.TrimSpace(data.PromptFeedback.BlockReason); reason != "" {
		return "", usage, fmt.Errorf("Gemini blocked the prompt (reason: %s)", reason)
	}
	if finishReason == "MAX_TOKENS" {
		return "", usage, fmt.Errorf("Gemini reached maxOutputTokens (%d) before producing an answer (thoughtsTokenCount=%d); try increasing Max Output Tokens", effectiveMaxTokens, data.UsageMetadata.ThoughtsTokenCount)
	}
	if finishReason != "" && finishReason != "STOP" {
		return "", usage, fmt.Errorf("Gemini returned no text (finishReason: %s)", finishReason)
	}
	if len(thoughtParts) > 0 {
		return "", usage, fmt.Errorf("Gemini returned only thought parts without a final answer")
	}
	return "", usage, fmt.Errorf("no response from Gemini")
}
