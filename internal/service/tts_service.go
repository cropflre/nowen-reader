package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// ============================================================
// TTS 编排：配置 → Provider → 规格/key → 缓存 → 同 key 合并 → 并发上限 → 落盘
// ============================================================

// TTSSynthesizeParams 对外的合成参数（POST /api/tts/synthesize 的请求体）。
type TTSSynthesizeParams struct {
	Text    string  `json:"text"`
	Voice   string  `json:"voice"`
	Role    string  `json:"role"`
	Speaker string  `json:"speaker"`
	Gender  string  `json:"gender"`
	Type    string  `json:"type"`
	Rate    float64 `json:"rate"`
	Emotion string  `json:"emotion"`
	Format  string  `json:"format"`
}

// TTSAudioResult 合成或命中缓存的结果。Data 仅在本次刚合成时非空。
type TTSAudioResult struct {
	Key      string
	Path     string
	Size     int64
	Format   string
	MimeType string
	Voice    string
	Provider string
	Cached   bool
	Data     []byte
}

// ttsSpec 一段音频的完整规格；key 由它确定，与请求来源无关。
type ttsSpec struct {
	Provider string
	Voice    string
	Rate     float64
	Emotion  string
	Style    string
	Format   string
	Text     string
}

func (s ttsSpec) key() string {
	h := sha256.New()
	for _, part := range []string{"nowen-tts-v1", s.Provider, s.Voice, ttsRateLabel(s.Rate), s.Emotion, s.Style, s.Format, s.Text} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func (s ttsSpec) request() TTSSynthesisRequest {
	return TTSSynthesisRequest{Text: s.Text, Voice: s.Voice, Rate: s.Rate, Emotion: s.Emotion, Style: s.Style, Format: s.Format}
}

var ErrTTSForbidden = &TTSError{Code: "tts_forbidden", Status: http.StatusForbidden, Message: "管理员已将语音合成限制为开通 AI 的用户"}

// CheckTTSAccess 判断当前用户能否使用服务端合成。
func CheckTTSAccess(cfg TTSConfig, isAdmin, aiEnabled bool) error {
	if !cfg.Enabled {
		return ErrTTSDisabled
	}
	if cfg.RestrictToAIUsers && !isAdmin && !aiEnabled {
		return ErrTTSForbidden
	}
	return nil
}

// ============================================================
// Provider 构造（测试可注入）
// ============================================================

var ttsProviderOverride struct {
	mu       sync.RWMutex
	provider TTSProvider
}

// SetTTSProviderOverrideForTesting 让测试替换真实 Provider，返回恢复函数。
func SetTTSProviderOverrideForTesting(p TTSProvider) func() {
	ttsProviderOverride.mu.Lock()
	prev := ttsProviderOverride.provider
	ttsProviderOverride.provider = p
	ttsProviderOverride.mu.Unlock()
	return func() {
		ttsProviderOverride.mu.Lock()
		ttsProviderOverride.provider = prev
		ttsProviderOverride.mu.Unlock()
	}
}

// NewTTSProviderFromConfig 按配置创建 Provider（不检查 Enabled）。
func NewTTSProviderFromConfig(cfg TTSConfig) (TTSProvider, error) {
	ttsProviderOverride.mu.RLock()
	override := ttsProviderOverride.provider
	ttsProviderOverride.mu.RUnlock()
	if override != nil {
		return override, nil
	}
	timeout := time.Duration(cfg.TimeoutSec) * time.Second
	switch cfg.Provider {
	case TTSProviderEdge:
		return NewEdgeTTSProvider(cfg.Edge, timeout), nil
	case TTSProviderOpenAI:
		return NewOpenAICompatibleTTSProvider(cfg.OpenAI, timeout)
	}
	return nil, ttsInvalidConfig(fmt.Sprintf("未知的 TTS Provider: %q", cfg.Provider))
}

func (c TTSConfig) defaultFormat() string {
	if c.Provider == TTSProviderOpenAI && openAITTSFormats[c.OpenAI.Format] {
		return c.OpenAI.Format
	}
	return "mp3"
}

// buildTTSSpec 把对外参数解析为已校验的规格。
func buildTTSSpec(cfg TTSConfig, provider TTSProvider, casting TTSCasting, p TTSSynthesizeParams) (ttsSpec, TTSVoiceAssignment, error) {
	text := sanitizeTTSText(p.Text)
	if text == "" {
		return ttsSpec{}, TTSVoiceAssignment{}, ttsInvalid("text 不能为空")
	}
	if utf8.RuneCountInString(text) > maxTTSTextRunes {
		return ttsSpec{}, TTSVoiceAssignment{}, ttsInvalid(fmt.Sprintf("text 不能超过 %d 个字符", maxTTSTextRunes))
	}
	if !hasSpeakableRune(text) {
		return ttsSpec{}, TTSVoiceAssignment{}, &TTSError{Code: "unspeakable_text", Status: http.StatusBadRequest, Message: "文本中没有可朗读的字符"}
	}
	rate := p.Rate
	if rate == 0 {
		rate = cfg.DefaultRate
	}
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < ttsMinRate || rate > ttsMaxRate {
		return ttsSpec{}, TTSVoiceAssignment{}, ttsInvalid(fmt.Sprintf("rate 需在 %.1f–%.1f 之间", ttsMinRate, ttsMaxRate))
	}
	format := strings.ToLower(strings.TrimSpace(p.Format))
	if format == "" {
		format = provider.DefaultFormat()
	}
	if !provider.SupportsFormat(format) {
		return ttsSpec{}, TTSVoiceAssignment{}, ttsInvalid(fmt.Sprintf("当前 Provider 不支持 %q 格式", truncateForError(format)))
	}
	assignment := ResolveTTSVoice(casting, TTSVoiceQuery{Voice: p.Voice, Role: p.Role, Type: p.Type, Gender: p.Gender, Speaker: p.Speaker})
	if assignment.Voice == "" {
		return ttsSpec{}, TTSVoiceAssignment{}, ttsInvalid("未配置可用音色")
	}
	if err := provider.ValidateVoice(assignment.Voice); err != nil {
		return ttsSpec{}, TTSVoiceAssignment{}, err
	}
	style := ""
	if assignment.Role == VoiceRoleThought {
		style = "thought"
	}
	return ttsSpec{
		Provider: provider.Fingerprint(),
		Voice:    assignment.Voice,
		Rate:     math.Round(rate*100) / 100,
		Emotion:  NormalizeTTSEmotion(p.Emotion),
		Style:    style,
		Format:   format,
		Text:     text,
	}, assignment, nil
}

// SynthesizeTTS 对外的单段合成入口（带缓存）。
func SynthesizeTTS(ctx context.Context, p TTSSynthesizeParams) (*TTSAudioResult, error) {
	cfg := LoadTTSConfig()
	if !cfg.Enabled {
		return nil, ErrTTSDisabled
	}
	provider, err := NewTTSProviderFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	spec, _, err := buildTTSSpec(cfg, provider, cfg.ActiveCasting(), p)
	if err != nil {
		return nil, err
	}
	return synthesizeTTSSpec(ctx, cfg, provider, spec)
}

func synthesizeTTSSpec(ctx context.Context, cfg TTSConfig, provider TTSProvider, spec ttsSpec) (*TTSAudioResult, error) {
	key := spec.key()
	cache := getTTSCache(int64(cfg.CacheMaxMB) << 20)
	base := TTSAudioResult{Key: key, Format: spec.Format, MimeType: ttsMimeType(spec.Format), Voice: spec.Voice, Provider: provider.Name()}

	if path, size, ok := cache.Get(key); ok {
		res := base
		res.Path, res.Size, res.Cached = path, size, true
		return &res, nil
	}

	return ttsFlightDo(ctx, key, func() (*TTSAudioResult, error) {
		if path, size, ok := cache.Get(key); ok {
			res := base
			res.Path, res.Size, res.Cached = path, size, true
			return &res, nil
		}
		timeout := time.Duration(cfg.TimeoutSec) * time.Second * time.Duration(1+utf8.RuneCountInString(spec.Text)/1000)
		// 排队等待并发槽位单独限时，避免队列等待吃掉上游调用的超时。
		waitCtx, cancelWait := context.WithTimeout(context.Background(), 2*time.Minute)
		release, err := acquireTTSSlot(waitCtx, cfg.MaxConcurrency)
		cancelWait()
		if err != nil {
			return nil, ttsProviderError("provider_timeout", "语音合成排队超时", err)
		}
		defer release()

		synthCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		data, err := provider.Synthesize(synthCtx, spec.request())
		if err != nil {
			return nil, AsTTSError(err)
		}
		res := base
		res.Data, res.Size = data, int64(len(data))
		if path, putErr := cache.Put(key, spec.Format, data); putErr != nil {
			log.Printf("[tts] 写入缓存失败（仍返回本次音频）: %v", putErr)
		} else {
			res.Path = path
		}
		return &res, nil
	})
}

// OpenTTSAudio 打开结果用于响应；刚合成的结果直接从内存读取。
func OpenTTSAudio(res *TTSAudioResult) (io.ReadSeekCloser, time.Time, error) {
	if res.Data != nil {
		return nopReadSeekCloser{bytes.NewReader(res.Data)}, time.Now(), nil
	}
	f, err := os.Open(res.Path)
	if err != nil {
		return nil, time.Time{}, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, time.Time{}, err
	}
	return f, st.ModTime(), nil
}

type nopReadSeekCloser struct{ *bytes.Reader }

func (nopReadSeekCloser) Close() error { return nil }

// ============================================================
// 同 key 合并与全局并发上限
// ============================================================

type ttsFlight struct {
	done chan struct{}
	res  *TTSAudioResult
	err  error
}

var ttsFlights = struct {
	mu sync.Mutex
	m  map[string]*ttsFlight
}{m: map[string]*ttsFlight{}}

// ttsFlightDo 同一 key 只合成一次。合成在独立 goroutine 中完成：即使发起请求的
// 客户端中途断开（例如快速翻页取消预加载），结果仍会写入缓存供后续请求使用。
func ttsFlightDo(ctx context.Context, key string, fn func() (*TTSAudioResult, error)) (*TTSAudioResult, error) {
	ttsFlights.mu.Lock()
	f, ok := ttsFlights.m[key]
	if !ok {
		f = &ttsFlight{done: make(chan struct{})}
		ttsFlights.m[key] = f
		go func() {
			defer func() {
				if r := recover(); r != nil {
					f.res, f.err = nil, fmt.Errorf("tts synthesis panic: %v", r)
				}
				ttsFlights.mu.Lock()
				delete(ttsFlights.m, key)
				ttsFlights.mu.Unlock()
				close(f.done)
			}()
			f.res, f.err = fn()
		}()
	}
	ttsFlights.mu.Unlock()

	select {
	case <-f.done:
		if f.err != nil {
			return nil, f.err
		}
		res := *f.res
		return &res, nil
	case <-ctx.Done():
		return nil, classifyTTSTransportError("TTS", ctx.Err())
	}
}

var ttsSlots struct {
	mu   sync.Mutex
	size int
	ch   chan struct{}
}

func acquireTTSSlot(ctx context.Context, size int) (func(), error) {
	if size < 1 {
		size = 1
	}
	ttsSlots.mu.Lock()
	if ttsSlots.ch == nil || ttsSlots.size != size {
		ttsSlots.ch, ttsSlots.size = make(chan struct{}, size), size
	}
	ch := ttsSlots.ch
	ttsSlots.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ============================================================
// 状态、音色、测试、缓存管理
// ============================================================

// TTSStatus 供所有登录用户查询（不含任何密钥或上游地址）。
type TTSStatus struct {
	Enabled           bool       `json:"enabled"`
	CanUse            bool       `json:"canUse"`
	Provider          string     `json:"provider"`
	Format            string     `json:"format"`
	MimeType          string     `json:"mimeType"`
	DefaultRate       float64    `json:"defaultRate"`
	RestrictToAIUsers bool       `json:"restrictToAIUsers"`
	MaxTextLength     int        `json:"maxTextLength"`
	Casting           TTSCasting `json:"casting"`
}

func GetTTSStatus(isAdmin, aiEnabled bool) TTSStatus {
	cfg := LoadTTSConfig()
	format := cfg.defaultFormat()
	return TTSStatus{
		Enabled:           cfg.Enabled,
		CanUse:            CheckTTSAccess(cfg, isAdmin, aiEnabled) == nil,
		Provider:          cfg.Provider,
		Format:            format,
		MimeType:          ttsMimeType(format),
		DefaultRate:       cfg.DefaultRate,
		RestrictToAIUsers: cfg.RestrictToAIUsers,
		MaxTextLength:     maxTTSTextRunes,
		Casting:           cfg.ActiveCasting(),
	}
}

// TTSVoiceList GET /api/tts/voices 的响应。
type TTSVoiceList struct {
	Provider string     `json:"provider"`
	Source   string     `json:"source"`
	Voices   []TTSVoice `json:"voices"`
	Casting  TTSCasting `json:"casting"`
	// DefaultCasting 推荐的角色音色（设置页「恢复推荐音色池」使用）；自定义服务没有推荐值。
	DefaultCasting *TTSCasting `json:"defaultCasting,omitempty"`
	Warning        string      `json:"warning,omitempty"`
}

// RecommendedTTSCasting 返回指定 Provider 的推荐角色音色：Edge 为内置默认，
// OpenAI 兼容服务为当前预设的默认；自定义服务返回 nil。
func RecommendedTTSCasting(cfg TTSConfig, providerName string) *TTSCasting {
	if providerName != TTSProviderOpenAI {
		c := defaultEdgeCasting()
		return &c
	}
	for _, preset := range OpenAITTSPresets() {
		if preset.ID == cfg.OpenAI.Preset && preset.Casting.Narrator != "" {
			c := cloneTTSCasting(preset.Casting)
			return &c
		}
	}
	return nil
}

// ListTTSVoices 列出指定 Provider（为空则为当前 Provider）的音色；locale 为前缀过滤。
// 在线列表拉取失败时退回内置表并给出 warning，而不是报错。
func ListTTSVoices(ctx context.Context, providerName string, refresh bool, locale string) (*TTSVoiceList, error) {
	cfg := LoadTTSConfig()
	providerName = strings.ToLower(strings.TrimSpace(providerName))
	if providerName == "" {
		providerName = cfg.Provider
	}
	if providerName != TTSProviderEdge && providerName != TTSProviderOpenAI {
		return nil, ttsInvalid(fmt.Sprintf("未知的 TTS Provider: %q", truncateForError(providerName)))
	}
	scoped := cloneTTSConfig(cfg)
	scoped.Provider = providerName
	provider, err := NewTTSProviderFromConfig(scoped)
	if err != nil {
		return nil, err
	}
	voices, source, err := provider.Voices(ctx, refresh)
	if err != nil && len(voices) == 0 {
		return nil, AsTTSError(err)
	}
	list := &TTSVoiceList{Provider: providerName, Source: source, Voices: voices, Casting: scoped.ActiveCasting(),
		DefaultCasting: RecommendedTTSCasting(scoped, providerName)}
	if err != nil {
		list.Warning = AsTTSError(err).Message
	}
	if locale = strings.ToLower(strings.TrimSpace(locale)); locale != "" {
		filtered := list.Voices[:0]
		for _, v := range list.Voices {
			if strings.HasPrefix(strings.ToLower(v.Locale), locale) {
				filtered = append(filtered, v)
			}
		}
		list.Voices = filtered
	}
	if list.Voices == nil {
		list.Voices = []TTSVoice{}
	}
	return list, nil
}

// TTSTestResult 管理员「测试连接 / 试听」的结果。
type TTSTestResult struct {
	Provider  string
	Voice     string
	Format    string
	MimeType  string
	LatencyMs int64
	Audio     []byte
}

const ttsDefaultTestText = "你好，欢迎使用 NowenReader 神经语音听书。"

// TestTTSConfig 不走缓存、直接调用 Provider，用于验证未保存的配置。
func TestTTSConfig(ctx context.Context, cfg TTSConfig, text, voice string) (*TTSTestResult, error) {
	provider, err := NewTTSProviderFromConfig(cfg)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		text = ttsDefaultTestText
	}
	text = truncateRunes(text, 200)
	spec, _, err := buildTTSSpec(cfg, provider, cfg.ActiveCasting(), TTSSynthesizeParams{Text: text, Voice: voice, Rate: 1})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSec)*time.Second)
	defer cancel()
	start := time.Now()
	audio, err := provider.Synthesize(ctx, spec.request())
	if err != nil {
		return nil, AsTTSError(err)
	}
	return &TTSTestResult{
		Provider:  provider.Name(),
		Voice:     spec.Voice,
		Format:    spec.Format,
		MimeType:  ttsMimeType(spec.Format),
		LatencyMs: time.Since(start).Milliseconds(),
		Audio:     audio,
	}, nil
}

func GetTTSCacheStats() TTSCacheStats {
	cfg := LoadTTSConfig()
	return getTTSCache(int64(cfg.CacheMaxMB) << 20).Stats()
}

func ClearTTSCache() error {
	cfg := LoadTTSConfig()
	return getTTSCache(int64(cfg.CacheMaxMB) << 20).Clear()
}
