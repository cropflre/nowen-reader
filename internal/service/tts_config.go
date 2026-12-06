package service

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nowen-reader/nowen-reader/internal/config"
)

// ============================================================
// 神经 TTS 配置（持久化到 DATA_DIR/tts-config.json）
// ============================================================

const (
	TTSProviderEdge   = "edge"
	TTSProviderOpenAI = "openai"

	ttsMinRate        = 0.5
	ttsMaxRate        = 3.0
	ttsMaxVoiceLength = 200

	// ttsCastingVersion 默认音色池的版本。旧版本配置中原样保存着旧的默认男声池时，
	// 加载时升级为新的默认值；管理员保存过的配置带上当前版本，不再改动。
	ttsCastingVersion = 2
)

// legacyEdgeMalePool 是版本 1 的默认男声池（只有 3 个音色，多个男角色经常撞声）。
var legacyEdgeMalePool = []string{"zh-CN-YunxiNeural", "zh-CN-YunjianNeural", "zh-CN-YunyangNeural"}

// TTSCasting 多角色音色分配。Male/Female 是音色池：同一角色名稳定映射到池中
// 某个音色，让不同角色拥有不同声音；池为空时回落到旁白。
type TTSCasting struct {
	Narrator string   `json:"narrator"`
	Male     []string `json:"male"`
	Female   []string `json:"female"`
	Thought  string   `json:"thought"`
	System   string   `json:"system"`
}

// EdgeTTSSettings 微软 Edge 朗读端点设置。
type EdgeTTSSettings struct {
	Casting TTSCasting `json:"casting"`
	Pitch   int        `json:"pitch"`  // Hz 偏移，-50..50
	Volume  int        `json:"volume"` // 百分比偏移，-50..50
}

// OpenAITTSSettings 标准 POST /v1/audio/speech 兼容服务设置。
type OpenAITTSSettings struct {
	Preset       string     `json:"preset"`
	BaseURL      string     `json:"baseUrl"`
	APIKey       string     `json:"apiKey"`
	Model        string     `json:"model"`
	Format       string     `json:"format"`
	Voices       []string   `json:"voices"`
	EmotionField string     `json:"emotionField"` // "" | instructions | emotion
	Casting      TTSCasting `json:"casting"`
}

// TTSConfig 服务端神经 TTS 配置。
type TTSConfig struct {
	Enabled           bool              `json:"enabled"`
	Provider          string            `json:"provider"`
	RestrictToAIUsers bool              `json:"restrictToAIUsers"`
	DefaultRate       float64           `json:"defaultRate"`
	CacheMaxMB        int               `json:"cacheMaxMB"`
	MaxConcurrency    int               `json:"maxConcurrency"`
	TimeoutSec        int               `json:"timeoutSec"`
	Edge              EdgeTTSSettings   `json:"edge"`
	OpenAI            OpenAITTSSettings `json:"openai"`
	CastingVersion    int               `json:"castingVersion"`
}

// OpenAITTSPreset 供设置页一键填充的 OpenAI 兼容服务模板。
type OpenAITTSPreset struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	BaseURL      string     `json:"baseUrl"`
	Model        string     `json:"model"`
	Voices       []string   `json:"voices"`
	EmotionField string     `json:"emotionField"`
	Casting      TTSCasting `json:"casting"`
	Note         string     `json:"note,omitempty"`
}

var openAIVoices = []string{"alloy", "ash", "ballad", "coral", "echo", "fable", "nova", "onyx", "sage", "shimmer", "verse"}

const cosyVoice2Model = "FunAudioLLM/CosyVoice2-0.5B"

func cosyVoice(name string) string { return cosyVoice2Model + ":" + name }

// OpenAITTSPresets 返回预设的副本，调用方可以随意修改。
func OpenAITTSPresets() []OpenAITTSPreset {
	return []OpenAITTSPreset{
		{
			ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini-tts",
			Voices: append([]string(nil), openAIVoices...), EmotionField: "instructions",
			Casting: TTSCasting{Narrator: "alloy", Male: []string{"onyx", "echo", "ash", "ballad", "verse", "fable"}, Female: []string{"nova", "shimmer", "coral"}, Thought: "sage", System: "alloy"},
		},
		{
			ID: "siliconflow", Name: "SiliconFlow（CosyVoice2）", BaseURL: "https://api.siliconflow.cn/v1", Model: cosyVoice2Model,
			Voices: []string{
				cosyVoice("alex"), cosyVoice("benjamin"), cosyVoice("charles"), cosyVoice("david"),
				cosyVoice("anna"), cosyVoice("bella"), cosyVoice("claire"), cosyVoice("diana"),
			},
			Casting: TTSCasting{
				Narrator: cosyVoice("anna"),
				Male:     []string{cosyVoice("alex"), cosyVoice("benjamin"), cosyVoice("charles"), cosyVoice("david")},
				Female:   []string{cosyVoice("bella"), cosyVoice("claire"), cosyVoice("diana")},
				Thought:  cosyVoice("claire"),
				System:   cosyVoice("alex"),
			},
		},
		{
			ID: "custom", Name: "自定义（火山/豆包中转、MiniMax、Fish Audio、IndexTTS、CosyVoice2、Fish Speech 等）",
			Note: "填写服务的 /v1 地址；系统会请求 {baseUrl}/audio/speech",
		},
	}
}

// defaultEdgeCasting 的男声池按「先出场先分配」的顺序排列：前 4 个是不同的真人音色，
// 之后是声线变体，前 8 个男角色互不撞声。
func defaultEdgeCasting() TTSCasting {
	return TTSCasting{
		Narrator: "zh-CN-XiaoxiaoNeural",
		Male: []string{
			"zh-CN-YunxiNeural",         // 云希：青年
			"zh-CN-YunjianNeural",       // 云健：激昂
			"zh-CN-YunyangNeural",       // 云扬：成熟
			"zh-CN-YunjianNeural@deep",  // 云健·低沉：中年、硬汉
			"zh-CN-YunxiNeural@bright",  // 云希·清亮：少年
			"zh-TW-YunJheNeural",        // 雲哲：温和（台湾国语）
			"zh-CN-YunyangNeural@elder", // 云扬·苍老：老者
			"zh-CN-YunxiNeural@calm",    // 云希·沉稳：书生
		},
		Female:  []string{"zh-CN-XiaoyiNeural", "zh-TW-HsiaoChenNeural"},
		Thought: "zh-CN-XiaoxiaoNeural",
		System:  "zh-CN-YunyangNeural",
	}
}

// DefaultTTSConfig 默认开箱即用：免费的 Edge 神经语音。
func DefaultTTSConfig() TTSConfig {
	openai := OpenAITTSPresets()[0]
	return TTSConfig{
		Enabled:        true,
		Provider:       TTSProviderEdge,
		DefaultRate:    1.0,
		CacheMaxMB:     1024,
		MaxConcurrency: 3,
		TimeoutSec:     30,
		Edge:           EdgeTTSSettings{Casting: defaultEdgeCasting()},
		OpenAI: OpenAITTSSettings{
			Preset:       openai.ID,
			BaseURL:      openai.BaseURL,
			Model:        openai.Model,
			Format:       "mp3",
			Voices:       openai.Voices,
			EmotionField: openai.EmotionField,
			Casting:      openai.Casting,
		},
	}
}

// ActiveCasting 返回当前 Provider 的角色音色配置（副本）。
func (c TTSConfig) ActiveCasting() TTSCasting {
	return c.CastingFor(c.Provider)
}

// CastingFor 返回指定 Provider 的角色音色配置（副本）。
func (c TTSConfig) CastingFor(provider string) TTSCasting {
	if provider == TTSProviderOpenAI {
		return cloneTTSCasting(c.OpenAI.Casting)
	}
	return cloneTTSCasting(c.Edge.Casting)
}

func cloneTTSCasting(c TTSCasting) TTSCasting {
	c.Male = append([]string(nil), c.Male...)
	c.Female = append([]string(nil), c.Female...)
	return c
}

func cloneTTSConfig(c TTSConfig) TTSConfig {
	c.Edge.Casting = cloneTTSCasting(c.Edge.Casting)
	c.OpenAI.Casting = cloneTTSCasting(c.OpenAI.Casting)
	c.OpenAI.Voices = append([]string(nil), c.OpenAI.Voices...)
	return c
}

func ttsConfigPath() string {
	return filepath.Join(config.DataDir(), "tts-config.json")
}

// 配置读取缓存：TTS 每段音频请求都要读配置，按文件 mtime/size 失效。
var ttsConfigCache struct {
	mu   sync.Mutex
	path string
	mod  time.Time
	size int64
	cfg  TTSConfig
	ok   bool
}

// LoadTTSConfig 读取配置；文件缺失或损坏时返回默认配置。
func LoadTTSConfig() TTSConfig {
	path := ttsConfigPath()
	st, err := os.Stat(path)
	if err != nil {
		return DefaultTTSConfig()
	}

	ttsConfigCache.mu.Lock()
	defer ttsConfigCache.mu.Unlock()
	if ttsConfigCache.ok && ttsConfigCache.path == path && ttsConfigCache.mod.Equal(st.ModTime()) && ttsConfigCache.size == st.Size() {
		return cloneTTSConfig(ttsConfigCache.cfg)
	}

	cfg := DefaultTTSConfig()
	if data, readErr := os.ReadFile(path); readErr == nil {
		if jsonErr := json.Unmarshal(data, &cfg); jsonErr != nil {
			cfg = DefaultTTSConfig()
		} else {
			upgradeTTSCasting(&cfg, data)
		}
	}
	normalizeTTSConfig(&cfg)
	ttsConfigCache.path, ttsConfigCache.mod, ttsConfigCache.size = path, st.ModTime(), st.Size()
	ttsConfigCache.cfg, ttsConfigCache.ok = cloneTTSConfig(cfg), true
	return cfg
}

// SaveTTSConfig 校验后原子写入（0600：文件中含第三方 API Key）。
func SaveTTSConfig(cfg TTSConfig) error {
	normalizeTTSConfig(&cfg)
	if err := ValidateTTSConfig(cfg); err != nil {
		return err
	}
	path := ttsConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tts-config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	if st, err := os.Stat(path); err == nil {
		ttsConfigCache.mu.Lock()
		ttsConfigCache.path, ttsConfigCache.mod, ttsConfigCache.size = path, st.ModTime(), st.Size()
		ttsConfigCache.cfg, ttsConfigCache.ok = cloneTTSConfig(cfg), true
		ttsConfigCache.mu.Unlock()
	}
	return nil
}

// ApplyTTSConfigUpdate 以合并语义应用 PUT 请求体：未出现的字段保持原值；
// openai.apiKey 为空串或为脱敏值时保留原 Key，只有 clearApiKey=true 才清空。
func ApplyTTSConfigUpdate(existing TTSConfig, body []byte) (TTSConfig, error) {
	next := cloneTTSConfig(existing)
	if err := json.Unmarshal(body, &next); err != nil {
		return existing, ttsInvalidConfig("请求体不是合法的 TTS 配置 JSON")
	}
	var flags struct {
		ClearAPIKey bool `json:"clearApiKey"`
	}
	_ = json.Unmarshal(body, &flags)

	key := strings.TrimSpace(next.OpenAI.APIKey)
	switch {
	case flags.ClearAPIKey:
		next.OpenAI.APIKey = ""
	case key == "" || strings.Contains(key, "****"):
		next.OpenAI.APIKey = existing.OpenAI.APIKey
	default:
		next.OpenAI.APIKey = key
	}

	normalizeTTSConfig(&next)
	if err := ValidateTTSConfig(next); err != nil {
		return existing, err
	}
	return next, nil
}

// MaskTTSSecret 与 AI 设置一致的脱敏规则。
func MaskTTSSecret(secret string) string {
	if secret == "" {
		return ""
	}
	if len(secret) > 8 {
		return secret[:4] + "****" + secret[len(secret)-4:]
	}
	return "****"
}

// MaskedTTSConfig 返回可下发给前端的配置副本。
func MaskedTTSConfig(cfg TTSConfig) TTSConfig {
	masked := cloneTTSConfig(cfg)
	masked.OpenAI.APIKey = MaskTTSSecret(cfg.OpenAI.APIKey)
	return masked
}

// upgradeTTSCasting 把旧版本原样保存的默认男声池升级为当前默认值。
// 只看文件里的 castingVersion：管理员用当前版本保存过的选择（哪怕恰好是旧的 3 个）保持不变。
func upgradeTTSCasting(cfg *TTSConfig, persisted []byte) {
	var meta struct {
		CastingVersion int `json:"castingVersion"`
	}
	if json.Unmarshal(persisted, &meta) != nil || meta.CastingVersion >= ttsCastingVersion {
		return
	}
	if slices.Equal(dedupeTrimmed(cfg.Edge.Casting.Male), legacyEdgeMalePool) {
		cfg.Edge.Casting.Male = defaultEdgeCasting().Male
	}
}

func normalizeTTSConfig(cfg *TTSConfig) {
	cfg.CastingVersion = ttsCastingVersion
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	if cfg.Provider == "" {
		cfg.Provider = TTSProviderEdge
	}
	if cfg.DefaultRate == 0 {
		cfg.DefaultRate = 1.0
	}
	if cfg.CacheMaxMB == 0 {
		cfg.CacheMaxMB = 1024
	}
	if cfg.MaxConcurrency == 0 {
		cfg.MaxConcurrency = 3
	}
	if cfg.TimeoutSec == 0 {
		cfg.TimeoutSec = 30
	}
	cfg.Edge.Casting = normalizeTTSCasting(cfg.Edge.Casting)
	cfg.OpenAI.Preset = strings.TrimSpace(cfg.OpenAI.Preset)
	cfg.OpenAI.BaseURL = strings.TrimSpace(cfg.OpenAI.BaseURL)
	cfg.OpenAI.Model = strings.TrimSpace(cfg.OpenAI.Model)
	cfg.OpenAI.Format = strings.ToLower(strings.TrimSpace(cfg.OpenAI.Format))
	if cfg.OpenAI.Format == "" {
		cfg.OpenAI.Format = "mp3"
	}
	cfg.OpenAI.EmotionField = strings.ToLower(strings.TrimSpace(cfg.OpenAI.EmotionField))
	cfg.OpenAI.Voices = dedupeTrimmed(cfg.OpenAI.Voices)
	cfg.OpenAI.Casting = normalizeTTSCasting(cfg.OpenAI.Casting)
	if cfg.OpenAI.Casting.Narrator == "" && len(cfg.OpenAI.Voices) > 0 {
		cfg.OpenAI.Casting.Narrator = cfg.OpenAI.Voices[0]
	}
}

func normalizeTTSCasting(c TTSCasting) TTSCasting {
	c.Narrator = strings.TrimSpace(c.Narrator)
	c.Thought = strings.TrimSpace(c.Thought)
	c.System = strings.TrimSpace(c.System)
	c.Male = dedupeTrimmed(c.Male)
	c.Female = dedupeTrimmed(c.Female)
	return c
}

func dedupeTrimmed(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// 允许的 Edge 短音色名，例如 zh-CN-XiaoxiaoNeural、zh-CN-liaoning-XiaobeiNeural。
var edgeVoicePattern = regexp.MustCompile(`^[a-z]{2,3}-[A-Z]{2,3}(-[A-Za-z]{2,20})?-[A-Za-z0-9]{2,40}Neural$`)

var openAITTSFormats = map[string]bool{"mp3": true, "opus": true, "aac": true, "flac": true, "wav": true, "pcm": true}

// validateEdgeVoice 接受 Edge 短音色名，以及「音色@声线变体」（见 tts_edge.go）。
func validateEdgeVoice(voice string) error {
	_, _, err := parseEdgeVoice(voice)
	return err
}

func validateGenericVoice(voice string) error {
	if voice == "" {
		return ttsInvalid("音色不能为空")
	}
	if len(voice) > ttsMaxVoiceLength {
		return ttsInvalid("音色名过长")
	}
	for _, r := range voice {
		if unicode.IsControl(r) {
			return ttsInvalid("音色名包含控制字符")
		}
	}
	return nil
}

func validateCasting(c TTSCasting, validate func(string) error) error {
	voices := append([]string{c.Narrator, c.Thought, c.System}, c.Male...)
	voices = append(voices, c.Female...)
	for _, v := range voices {
		if v == "" {
			continue
		}
		if err := validate(v); err != nil {
			return ttsInvalidConfig(err.Error())
		}
	}
	return nil
}

// ValidateTTSConfig 校验配置；返回 *TTSError（code=invalid_config）。
func ValidateTTSConfig(cfg TTSConfig) error {
	switch cfg.Provider {
	case TTSProviderEdge, TTSProviderOpenAI:
	default:
		return ttsInvalidConfig(fmt.Sprintf("未知的 TTS Provider: %q", truncateForError(cfg.Provider)))
	}
	if math.IsNaN(cfg.DefaultRate) || cfg.DefaultRate < ttsMinRate || cfg.DefaultRate > ttsMaxRate {
		return ttsInvalidConfig(fmt.Sprintf("默认语速需在 %.1f–%.1f 之间", ttsMinRate, ttsMaxRate))
	}
	if cfg.CacheMaxMB < 16 || cfg.CacheMaxMB > 1<<20 {
		return ttsInvalidConfig("缓存上限需在 16MB–1TB 之间")
	}
	if cfg.MaxConcurrency < 1 || cfg.MaxConcurrency > 16 {
		return ttsInvalidConfig("并发数需在 1–16 之间")
	}
	if cfg.TimeoutSec < 5 || cfg.TimeoutSec > 300 {
		return ttsInvalidConfig("超时时间需在 5–300 秒之间")
	}
	if cfg.Edge.Pitch < -50 || cfg.Edge.Pitch > 50 || cfg.Edge.Volume < -50 || cfg.Edge.Volume > 50 {
		return ttsInvalidConfig("Edge 音高/音量偏移需在 -50–50 之间")
	}
	if err := validateCasting(cfg.Edge.Casting, validateEdgeVoice); err != nil {
		return err
	}
	if !openAITTSFormats[cfg.OpenAI.Format] {
		return ttsInvalidConfig(fmt.Sprintf("不支持的音频格式: %q", truncateForError(cfg.OpenAI.Format)))
	}
	switch cfg.OpenAI.EmotionField {
	case "", "instructions", "emotion":
	default:
		return ttsInvalidConfig("emotionField 只能是空、instructions 或 emotion")
	}
	for _, v := range cfg.OpenAI.Voices {
		if err := validateGenericVoice(v); err != nil {
			return ttsInvalidConfig(err.Error())
		}
	}
	if err := validateCasting(cfg.OpenAI.Casting, validateGenericVoice); err != nil {
		return err
	}
	if cfg.Provider == TTSProviderOpenAI {
		if _, err := resolveOpenAITTSEndpoint(cfg.OpenAI.BaseURL); err != nil {
			return ttsInvalidConfig(err.Error())
		}
		if cfg.OpenAI.Model == "" {
			return ttsInvalidConfig("OpenAI 兼容 TTS 需要填写模型名")
		}
		if cfg.OpenAI.Casting.Narrator == "" {
			return ttsInvalidConfig("OpenAI 兼容 TTS 需要至少一个音色（旁白音色）")
		}
	}
	return nil
}

// resolveOpenAITTSEndpoint 接受 /v1 基础地址或完整的 /v1/audio/speech 地址。
func resolveOpenAITTSEndpoint(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", fmt.Errorf("OpenAI 兼容 TTS 地址不能为空")
	}
	if u, err := url.Parse(trimmed); err == nil && u.User != nil {
		return "", fmt.Errorf("OpenAI 兼容 TTS 地址不能内嵌账号密码，请使用 API Key 字段")
	}
	trimmed = strings.TrimSuffix(trimmed, "/audio/speech")
	return resolveOpenAICompatibleEndpoint(trimmed, "audio/speech")
}

func truncateForError(s string) string {
	if len([]rune(s)) > 60 {
		return string([]rune(s)[:60]) + "…"
	}
	return s
}
