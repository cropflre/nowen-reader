package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

// ============================================================
// OpenAI 兼容 TTS：POST {baseUrl}/audio/speech
//
// 兼容 OpenAI、SiliconFlow（CosyVoice2）、火山/豆包/MiniMax 等中转（one-api、
// new-api），以及本地自托管的 IndexTTS / CosyVoice2 / Fish Speech 网关。
// ============================================================

const openAITTSMaxAudioBytes = 64 << 20

// OpenAICompatibleTTSProvider 实现 TTSProvider。
type OpenAICompatibleTTSProvider struct {
	settings OpenAITTSSettings
	endpoint string
	client   *http.Client
}

// NewOpenAICompatibleTTSProvider 校验地址与模型后创建 Provider。
func NewOpenAICompatibleTTSProvider(settings OpenAITTSSettings, timeout time.Duration) (*OpenAICompatibleTTSProvider, error) {
	endpoint, err := resolveOpenAITTSEndpoint(settings.BaseURL)
	if err != nil {
		return nil, ttsInvalidConfig(err.Error())
	}
	if strings.TrimSpace(settings.Model) == "" {
		return nil, ttsInvalidConfig("OpenAI 兼容 TTS 需要填写模型名")
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &OpenAICompatibleTTSProvider{settings: settings, endpoint: endpoint, client: &http.Client{Timeout: timeout}}, nil
}

func (p *OpenAICompatibleTTSProvider) Name() string { return TTSProviderOpenAI }

func (p *OpenAICompatibleTTSProvider) Fingerprint() string {
	return fmt.Sprintf("openai|%s|%s|%s", p.endpoint, p.settings.Model, p.settings.EmotionField)
}

func (p *OpenAICompatibleTTSProvider) DefaultFormat() string {
	if openAITTSFormats[p.settings.Format] {
		return p.settings.Format
	}
	return "mp3"
}

func (p *OpenAICompatibleTTSProvider) SupportsFormat(format string) bool {
	return openAITTSFormats[format]
}

func (p *OpenAICompatibleTTSProvider) ValidateVoice(voice string) error {
	return validateGenericVoice(voice)
}

// buildRequestBody 只在非默认值时附带 speed，最大化兼容各类网关。
func (p *OpenAICompatibleTTSProvider) buildRequestBody(req TTSSynthesisRequest) map[string]any {
	body := map[string]any{
		"model":           p.settings.Model,
		"input":           req.Text,
		"voice":           req.Voice,
		"response_format": req.Format,
	}
	if req.Rate > 0 && (req.Rate < 0.995 || req.Rate > 1.005) {
		body["speed"] = req.Rate
	}
	switch p.settings.EmotionField {
	case "instructions":
		if instruction := ttsEmotionInstruction(req.Emotion, req.Style); instruction != "" {
			body["instructions"] = instruction
		}
	case "emotion":
		if req.Emotion != "" {
			body["emotion"] = req.Emotion
		}
	}
	return body
}

func (p *OpenAICompatibleTTSProvider) Synthesize(ctx context.Context, req TTSSynthesisRequest) ([]byte, error) {
	if !p.SupportsFormat(req.Format) {
		return nil, ttsInvalid(fmt.Sprintf("不支持的音频格式: %q", req.Format))
	}
	if err := p.ValidateVoice(req.Voice); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(p.buildRequestBody(req))
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", ttsMimeType(req.Format)+", application/octet-stream;q=0.9, */*;q=0.1")
	if key := strings.TrimSpace(p.settings.APIKey); key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, p.transportError(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := p.scrub(extractTTSUpstreamError(raw))
		code := "provider_error"
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			code = "provider_auth"
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return nil, ttsProviderError(code, fmt.Sprintf("TTS 服务返回 %d: %s", resp.StatusCode, msg), nil)
	}

	// 部分中转站会用 200 + JSON 返回错误。
	if mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); mediaType == "application/json" || strings.HasPrefix(mediaType, "text/") {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := p.scrub(extractTTSUpstreamError(raw))
		if msg == "" {
			msg = "返回的不是音频数据"
		}
		return nil, ttsProviderError("provider_error", "TTS 服务返回异常: "+msg, nil)
	}

	audio, err := io.ReadAll(io.LimitReader(resp.Body, openAITTSMaxAudioBytes+1))
	if err != nil {
		return nil, p.transportError(err)
	}
	if len(audio) > openAITTSMaxAudioBytes {
		return nil, ttsProviderError("provider_error", "TTS 服务返回的音频过大", nil)
	}
	if len(audio) == 0 {
		return nil, ttsProviderError("provider_no_audio", "TTS 服务没有返回音频", nil)
	}
	return audio, nil
}

// scrub 从上游错误中抹去配置的 API Key，防止经由错误信息泄露。
func (p *OpenAICompatibleTTSProvider) scrub(msg string) string {
	if key := strings.TrimSpace(p.settings.APIKey); len(key) >= 6 {
		msg = strings.ReplaceAll(msg, key, "****")
	}
	return strings.TrimSpace(msg)
}

// transportError 先按原始错误分类（保留超时判定），再把错误链替换为脱敏后的文本。
func (p *OpenAICompatibleTTSProvider) transportError(err error) error {
	e := classifyTTSTransportError("OpenAI 兼容 TTS", err)
	return &TTSError{Code: e.Code, Status: e.Status, Message: e.Message, Err: p.scrubError(err)}
}

func (p *OpenAICompatibleTTSProvider) scrubError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s", p.scrub(err.Error()))
}

// extractTTSUpstreamError 兼容 {"error":{"message":..}}、{"error":".."}、{"message":".."}、{"detail":".."}。
func extractTTSUpstreamError(raw []byte) string {
	var parsed map[string]any
	if json.Unmarshal(raw, &parsed) == nil {
		if e, ok := parsed["error"].(map[string]any); ok {
			if m, ok := e["message"].(string); ok && m != "" {
				return truncateRunes(m, 300)
			}
		}
		for _, key := range []string{"error", "message", "detail", "msg"} {
			if m, ok := parsed[key].(string); ok && m != "" {
				return truncateRunes(m, 300)
			}
		}
	}
	return truncateRunes(strings.TrimSpace(string(raw)), 300)
}

func (p *OpenAICompatibleTTSProvider) Voices(ctx context.Context, refresh bool) ([]TTSVoice, string, error) {
	names := append([]string(nil), p.settings.Voices...)
	casting := p.settings.Casting
	for _, v := range append(append([]string{casting.Narrator, casting.Thought, casting.System}, casting.Male...), casting.Female...) {
		if v != "" && !containsString(names, v) {
			names = append(names, v)
		}
	}
	voices := make([]TTSVoice, 0, len(names))
	for _, name := range names {
		voice := TTSVoice{ID: name, Name: name}
		switch {
		case containsString(casting.Male, name):
			voice.Gender = "male"
		case containsString(casting.Female, name):
			voice.Gender = "female"
		}
		voices = append(voices, voice)
	}
	return voices, "config", nil
}

func containsString(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}
