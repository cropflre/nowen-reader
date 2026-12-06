package service

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"net"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ============================================================
// TTS Provider 抽象
// ============================================================

const maxTTSTextRunes = 3000

// TTSSynthesisRequest 已归一化、已校验的单次合成请求。
type TTSSynthesisRequest struct {
	Text    string
	Voice   string
	Rate    float64 // 倍速，1.0 为原速
	Emotion string  // NormalizeTTSEmotion 之后的值，空为中性
	Style   string  // "" | "thought"
	Format  string
}

// TTSVoice 音色描述。
type TTSVoice struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Locale      string   `json:"locale"`
	Gender      string   `json:"gender"`
	Description string   `json:"description,omitempty"`
	Roles       []string `json:"roles,omitempty"`
}

// TTSProvider 由具体的神经语音服务实现。
type TTSProvider interface {
	// Name 返回 Provider 类型（edge / openai）。
	Name() string
	// Fingerprint 标识会影响输出音频的配置（不含密钥），参与缓存 key 计算。
	Fingerprint() string
	DefaultFormat() string
	SupportsFormat(format string) bool
	ValidateVoice(voice string) error
	Synthesize(ctx context.Context, req TTSSynthesisRequest) ([]byte, error)
	// Voices 返回可选音色与来源（builtin / remote / config）。
	Voices(ctx context.Context, refresh bool) ([]TTSVoice, string, error)
}

// ============================================================
// 错误
// ============================================================

// TTSError 携带 HTTP 状态与机器可读错误码。
type TTSError struct {
	Code    string
	Status  int
	Message string
	Err     error
}

func (e *TTSError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *TTSError) Unwrap() error { return e.Err }

var ErrTTSDisabled = &TTSError{Code: "tts_disabled", Status: http.StatusServiceUnavailable, Message: "服务端语音合成未启用"}

func ttsInvalid(msg string) *TTSError {
	return &TTSError{Code: "invalid_request", Status: http.StatusBadRequest, Message: msg}
}

func ttsInvalidConfig(msg string) *TTSError {
	return &TTSError{Code: "invalid_config", Status: http.StatusBadRequest, Message: msg}
}

func ttsProviderError(code, msg string, err error) *TTSError {
	status := http.StatusBadGateway
	if code == "provider_timeout" {
		status = http.StatusGatewayTimeout
	}
	return &TTSError{Code: code, Status: status, Message: msg, Err: err}
}

// classifyTTSTransportError 把网络层错误归类为超时或通用上游错误。
func classifyTTSTransportError(provider string, err error) *TTSError {
	var ttsErr *TTSError
	if errors.As(err, &ttsErr) {
		return ttsErr
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return ttsProviderError("provider_timeout", provider+" 语音合成超时", err)
	}
	return ttsProviderError("provider_error", provider+" 语音合成失败", err)
}

// AsTTSError 把任意错误转为 *TTSError（未知错误视为上游失败）。
func AsTTSError(err error) *TTSError {
	if err == nil {
		return nil
	}
	var ttsErr *TTSError
	if errors.As(err, &ttsErr) {
		return ttsErr
	}
	return classifyTTSTransportError("TTS", err)
}

// ============================================================
// 文本与情绪
// ============================================================

// sanitizeTTSText 去掉控制字符并压缩空白，避免污染 SSML 或上游请求。
func sanitizeTTSText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	lastSpace := false
	for _, r := range text {
		if r == utf8.RuneError || r == 0xFEFF {
			continue
		}
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(b.String())
}

// hasSpeakableRune 判断文本是否含有可朗读字符（字母、数字、汉字等）。
func hasSpeakableRune(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

var ttsEmotionAliases = map[string]string{
	"neutral": "", "calm": "", "平静": "", "中性": "", "无": "",
	"happy": "happy", "joy": "happy", "joyful": "happy", "cheerful": "happy", "excited": "happy", "开心": "happy", "高兴": "happy", "喜悦": "happy", "兴奋": "happy", "愉快": "happy",
	"sad": "sad", "sorrow": "sad", "悲伤": "sad", "难过": "sad", "伤心": "sad", "哀伤": "sad", "低落": "sad",
	"angry": "angry", "anger": "angry", "furious": "angry", "愤怒": "angry", "生气": "angry", "恼怒": "angry",
	"fear": "fear", "afraid": "fear", "scared": "fear", "nervous": "fear", "恐惧": "fear", "害怕": "fear", "紧张": "fear", "惊恐": "fear",
	"surprise": "surprise", "surprised": "surprise", "惊讶": "surprise", "吃惊": "surprise", "震惊": "surprise",
	"gentle": "gentle", "tender": "gentle", "soft": "gentle", "温柔": "gentle", "柔和": "gentle",
	"serious": "serious", "cold": "serious", "stern": "serious", "严肃": "serious", "冷漠": "serious", "冷淡": "serious", "低沉": "serious",
	"whisper": "whisper", "whispering": "whisper", "低语": "whisper", "耳语": "whisper", "小声": "whisper", "悄声": "whisper",
}

// NormalizeTTSEmotion 把各种写法归一到固定词表；未知或中性返回空串。
func NormalizeTTSEmotion(emotion string) string {
	return ttsEmotionAliases[strings.ToLower(strings.TrimSpace(emotion))]
}

// NormalizeAudiobookGender 归一化为 male / female，未知返回空串。
func NormalizeAudiobookGender(gender string) string {
	switch strings.ToLower(strings.TrimSpace(gender)) {
	case "male", "m", "man", "boy", "男", "男性", "男声", "男生":
		return "male"
	case "female", "f", "woman", "girl", "女", "女性", "女声", "女生":
		return "female"
	}
	return ""
}

// ttsEmotionInstruction 供支持 instructions 的 OpenAI 兼容模型使用。
func ttsEmotionInstruction(emotion, style string) string {
	var parts []string
	switch emotion {
	case "happy":
		parts = append(parts, "Speak in a cheerful, happy tone.")
	case "sad":
		parts = append(parts, "Speak in a sad, subdued tone.")
	case "angry":
		parts = append(parts, "Speak in an angry, forceful tone.")
	case "fear":
		parts = append(parts, "Speak in a frightened, nervous tone.")
	case "surprise":
		parts = append(parts, "Speak with surprise.")
	case "gentle":
		parts = append(parts, "Speak gently and softly.")
	case "serious":
		parts = append(parts, "Speak in a serious, cold tone.")
	case "whisper":
		parts = append(parts, "Speak in a soft whisper.")
	}
	if style == "thought" {
		parts = append(parts, "This is the character's inner monologue; keep it quiet and introspective.")
	}
	return strings.Join(parts, " ")
}

// ============================================================
// 多角色音色分配
// ============================================================

const (
	VoiceRoleNarrator = "narrator"
	VoiceRoleMale     = "male"
	VoiceRoleFemale   = "female"
	VoiceRoleThought  = "thought"
	VoiceRoleSystem   = "system"
)

// TTSVoiceQuery 描述一段文本的朗读角色。
type TTSVoiceQuery struct {
	Voice   string // 显式音色，优先级最高
	Role    string // narrator | male | female | thought | system
	Type    string // narration | dialogue | thought | system
	Gender  string
	Speaker string
	// CastIndex 是说话人在本书角色表中的序号（按首次出场分配，见 audiobook_cast.go）。
	// 非空时按序号在音色池中轮转，前 len(池) 个角色互不撞声；为空时按 SpeakerHash 取模。
	CastIndex *int
}

// TTSVoiceAssignment 分配结果。Voice 为空表示使用 Provider 默认音色。
type TTSVoiceAssignment struct {
	Role  string
	Slot  int
	Voice string
}

func normalizeVoiceRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case VoiceRoleNarrator, "narration":
		return VoiceRoleNarrator
	case VoiceRoleMale:
		return VoiceRoleMale
	case VoiceRoleFemale:
		return VoiceRoleFemale
	case VoiceRoleThought:
		return VoiceRoleThought
	case VoiceRoleSystem:
		return VoiceRoleSystem
	}
	return ""
}

// AudiobookVoiceRole 由分段类型与性别推导朗读角色。
func AudiobookVoiceRole(segType, gender string) string {
	switch segType {
	case "dialogue":
		switch NormalizeAudiobookGender(gender) {
		case "male":
			return VoiceRoleMale
		case "female":
			return VoiceRoleFemale
		}
	case "thought":
		return VoiceRoleThought
	case "system":
		return VoiceRoleSystem
	}
	return VoiceRoleNarrator
}

// SpeakerHash 是跨端约定的角色哈希：FNV-1a 32 位，作用于去空白、转小写后的名字。
func SpeakerHash(speaker string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(speaker))))
	return h.Sum32()
}

// ResolveTTSVoice 按角色、性别、说话人在音色池中稳定地选择音色。
func ResolveTTSVoice(c TTSCasting, q TTSVoiceQuery) TTSVoiceAssignment {
	role := normalizeVoiceRole(q.Role)
	if role == "" {
		role = AudiobookVoiceRole(q.Type, q.Gender)
	}
	if voice := strings.TrimSpace(q.Voice); voice != "" {
		return TTSVoiceAssignment{Role: role, Voice: voice}
	}

	narrator := c.Narrator
	switch role {
	case VoiceRoleThought:
		return TTSVoiceAssignment{Role: role, Voice: firstNonEmpty(c.Thought, narrator)}
	case VoiceRoleSystem:
		return TTSVoiceAssignment{Role: role, Voice: firstNonEmpty(c.System, narrator)}
	case VoiceRoleMale, VoiceRoleFemale:
		pool := c.Male
		if role == VoiceRoleFemale {
			pool = c.Female
		}
		if len(pool) == 0 {
			return TTSVoiceAssignment{Role: role, Voice: narrator}
		}
		slot := 0
		if q.CastIndex != nil && *q.CastIndex >= 0 {
			slot = *q.CastIndex % len(pool)
		} else if speaker := strings.TrimSpace(q.Speaker); speaker != "" && len(pool) > 1 {
			slot = int(SpeakerHash(speaker) % uint32(len(pool)))
		}
		return TTSVoiceAssignment{Role: role, Slot: slot, Voice: pool[slot]}
	}
	return TTSVoiceAssignment{Role: VoiceRoleNarrator, Voice: narrator}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ttsMimeType 返回音频格式对应的 Content-Type。
func ttsMimeType(format string) string {
	switch format {
	case "mp3":
		return "audio/mpeg"
	case "opus":
		return "audio/ogg"
	case "aac":
		return "audio/aac"
	case "flac":
		return "audio/flac"
	case "wav":
		return "audio/wav"
	case "pcm":
		return "audio/pcm"
	}
	return "application/octet-stream"
}

func ttsRateLabel(rate float64) string {
	return fmt.Sprintf("%.2f", rate)
}
