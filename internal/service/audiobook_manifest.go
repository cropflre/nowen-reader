package service

import (
	"context"
	"errors"
	"log"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ============================================================
// 章节听书清单（App 批量离线 / Web 滑动窗口播放的共同入口）
//
// 清单是确定性的：相同章节内容、TTS 配置与剧本 ⇒ 相同的分段与 audioKey。
// 逐段音频接口据此无状态地重算并校验 k，不一致即返回 409，客户端重新拉清单。
// ============================================================

const audiobookManifestVersion = 1

// AudiobookManifestSegment 清单中的一段。
type AudiobookManifestSegment struct {
	Index        int    `json:"index"`
	Type         string `json:"type"`
	Speaker      string `json:"speaker"`
	Gender       string `json:"gender,omitempty"`
	Emotion      string `json:"emotion,omitempty"`
	Text         string `json:"text"`
	PauseAfterMs int    `json:"pauseAfterMs"`
	Paragraph    int    `json:"paragraph"` // 规则分段时为非空段落序号；AI 剧本为 -1
	VoiceRole    string `json:"voiceRole"`
	VoiceSlot    int    `json:"voiceSlot"`
	// CastIndex 说话人在本书角色表中的序号（男、女分别从 0 起，按首次出场分配）。
	// 只有带名字的男、女角色才有；客户端在自己的音色池中按它轮转，与服务端一样不撞声。
	CastIndex *int   `json:"castIndex,omitempty"`
	Voice     string `json:"voice,omitempty"`
	AudioKey  string `json:"audioKey,omitempty"`
	AudioURL  string `json:"audioUrl,omitempty"`
	Cached    bool   `json:"cached"`

	spec          ttsSpec
	resolvedVoice string
}

// AudiobookManifestTTS 清单中的合成参数。
type AudiobookManifestTTS struct {
	Enabled    bool        `json:"enabled"`
	Provider   string      `json:"provider,omitempty"`
	Format     string      `json:"format,omitempty"`
	MimeType   string      `json:"mimeType,omitempty"`
	Rate       float64     `json:"rate"`
	MultiVoice bool        `json:"multiVoice"`
	Casting    *TTSCasting `json:"casting,omitempty"`
}

// AudiobookManifest 章节听书清单。
type AudiobookManifest struct {
	Version      int                        `json:"version"`
	ComicID      string                     `json:"comicId"`
	ChapterIndex int                        `json:"chapterIndex"`
	Title        string                     `json:"title"`
	ContentHash  string                     `json:"contentHash"`
	Source       string                     `json:"source"` // ai | plain
	Model        string                     `json:"model,omitempty"`
	Recap        string                     `json:"recap,omitempty"`
	TTS          AudiobookManifestTTS       `json:"tts"`
	SegmentCount int                        `json:"segmentCount"`
	CachedCount  int                        `json:"cachedCount"`
	Segments     []AudiobookManifestSegment `json:"segments"`
	Warning      string                     `json:"warning,omitempty"`
	GeneratedAt  time.Time                  `json:"generatedAt"`

	cfg      TTSConfig
	provider TTSProvider
}

// AudiobookManifestOptions 清单参数（与逐段音频 URL 的查询参数同名）。
type AudiobookManifestOptions struct {
	Source            string // auto | ai | plain
	Voice             string // 覆盖旁白音色
	Rate              float64
	Format            string
	MultiVoice        bool
	AllowAIGeneration bool // 调用者有权消耗 Token 现场生成剧本
	UserIsAdmin       bool
	UserAIEnabled     bool
}

// ParseAudiobookManifestOptions 解析 source / voice / rate / format / multiVoice。
func ParseAudiobookManifestOptions(q url.Values) (AudiobookManifestOptions, error) {
	opts := AudiobookManifestOptions{Source: "auto", MultiVoice: true}
	switch s := strings.ToLower(strings.TrimSpace(q.Get("source"))); s {
	case "", "auto":
	case "ai", "plain":
		opts.Source = s
	default:
		return opts, ttsInvalid("source 只能是 auto、ai 或 plain")
	}
	opts.Voice = strings.TrimSpace(q.Get("voice"))
	if len(opts.Voice) > ttsMaxVoiceLength {
		return opts, ttsInvalid("voice 过长")
	}
	if raw := strings.TrimSpace(q.Get("rate")); raw != "" {
		rate, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < ttsMinRate || rate > ttsMaxRate {
			return opts, ttsInvalid("rate 需在 0.5–3.0 之间")
		}
		opts.Rate = math.Round(rate*100) / 100
	}
	opts.Format = strings.ToLower(strings.TrimSpace(q.Get("format")))
	switch strings.ToLower(strings.TrimSpace(q.Get("multiVoice"))) {
	case "0", "false", "off", "no":
		opts.MultiVoice = false
	}
	return opts, nil
}

func appendManifestSegment(segments []AudiobookManifestSegment, seg AudiobookManifestSegment) []AudiobookManifestSegment {
	seg.Text = strings.TrimSpace(seg.Text)
	if !hasSpeakableRune(seg.Text) {
		// 「……」「——」这类纯符号片段：上游常常不出声或报错，并入上一段的停顿。
		if n := len(segments); n > 0 {
			segments[n-1].PauseAfterMs = max(segments[n-1].PauseAfterMs, seg.PauseAfterMs)
		}
		return segments
	}
	seg.Index = len(segments)
	return append(segments, seg)
}

// BuildAudiobookManifest 生成章节清单。只有 Source=ai 且 AllowAIGeneration 时才可能调用 LLM。
func BuildAudiobookManifest(comicID string, chapterIndex int, chapter *ChapterContent, opts AudiobookManifestOptions) (*AudiobookManifest, error) {
	text := PlainTextFromChapter(chapter.Content, chapter.MimeType)
	m := &AudiobookManifest{
		Version:      audiobookManifestVersion,
		ComicID:      comicID,
		ChapterIndex: chapterIndex,
		Title:        chapter.Title,
		ContentHash:  ContentHash(text),
		Source:       "plain",
		GeneratedAt:  time.Now().UTC(),
	}

	var script *AudiobookPrepareResult
	if opts.Source != "plain" && text != "" {
		if cached, ok := FindCachedAudiobookScript(comicID, chapterIndex, m.ContentHash); ok {
			script = cached
		} else if opts.Source == "ai" {
			if !opts.AllowAIGeneration {
				m.Warning = "ai_not_permitted"
			} else if generated, err := PrepareAudiobook(comicID, chapterIndex, chapter.Title, text, false, false); err == nil {
				script = generated
			} else {
				log.Printf("[audiobook] 清单生成剧本失败，改用规则分段: %v", err)
				m.Warning = "ai_unavailable"
			}
		}
	}

	var segments []AudiobookManifestSegment
	if script != nil {
		m.Source, m.Model, m.Recap = "ai", script.Model, script.Recap
		for _, seg := range script.Segments {
			segments = appendManifestSegment(segments, AudiobookManifestSegment{
				Type: seg.Type, Speaker: seg.Speaker, Gender: NormalizeAudiobookGender(seg.Gender), Emotion: NormalizeTTSEmotion(seg.Emotion),
				Text: seg.Text, PauseAfterMs: seg.PauseAfterMs, Paragraph: -1,
			})
		}
	} else {
		for _, piece := range splitSpeechPieces(text) {
			segments = appendManifestSegment(segments, AudiobookManifestSegment{
				Type: speechPieceType(piece.Text), Text: piece.Text, PauseAfterMs: speechPiecePause(piece), Paragraph: piece.Paragraph,
			})
		}
	}

	cfg := LoadTTSConfig()
	rate := opts.Rate
	if rate == 0 {
		rate = 1
	}
	m.TTS = AudiobookManifestTTS{Rate: rate, MultiVoice: opts.MultiVoice}

	casting := cfg.ActiveCasting()
	if opts.Voice != "" {
		if casting.Thought == "" || casting.Thought == casting.Narrator {
			casting.Thought = opts.Voice
		}
		casting.Narrator = opts.Voice
	}
	if !opts.MultiVoice {
		casting = TTSCasting{Narrator: casting.Narrator}
	} else if script != nil {
		assignAudiobookCast(comicID, segments)
	}
	for i := range segments {
		seg := &segments[i]
		a := ResolveTTSVoice(casting, TTSVoiceQuery{Type: seg.Type, Gender: seg.Gender, Speaker: seg.Speaker, CastIndex: seg.CastIndex})
		seg.VoiceRole, seg.VoiceSlot, seg.resolvedVoice = a.Role, a.Slot, a.Voice
	}

	if err := m.attachAudio(cfg, casting, opts, segments); err != nil {
		return nil, err
	}
	if segments == nil {
		segments = []AudiobookManifestSegment{}
	}
	m.Segments = segments
	m.SegmentCount = len(segments)
	return m, nil
}

// attachAudio 为每段计算音频规格、key 与 URL；TTS 不可用时清单仍然有效（供端侧引擎使用）。
func (m *AudiobookManifest) attachAudio(cfg TTSConfig, casting TTSCasting, opts AudiobookManifestOptions, segments []AudiobookManifestSegment) error {
	if err := CheckTTSAccess(cfg, opts.UserIsAdmin, opts.UserAIEnabled); err != nil {
		if errors.Is(err, ErrTTSForbidden) {
			m.Warning = firstNonEmpty(m.Warning, "tts_forbidden")
		}
		return nil
	}
	provider, err := NewTTSProviderFromConfig(cfg)
	if err != nil {
		log.Printf("[audiobook] TTS 配置不可用: %v", err)
		m.Warning = firstNonEmpty(m.Warning, "tts_unavailable")
		return nil
	}
	format := opts.Format
	if format == "" {
		format = provider.DefaultFormat()
	}
	if !provider.SupportsFormat(format) {
		return ttsInvalid("当前 Provider 不支持 " + strconv.Quote(truncateForError(format)) + " 格式")
	}
	if opts.Voice != "" {
		if err := provider.ValidateVoice(opts.Voice); err != nil {
			return err
		}
	}

	m.cfg, m.provider = cfg, provider
	m.TTS.Enabled = true
	m.TTS.Provider = provider.Name()
	m.TTS.Format = format
	m.TTS.MimeType = ttsMimeType(format)
	m.TTS.Casting = &casting

	query := url.Values{}
	query.Set("source", m.Source)
	if opts.Format != "" {
		query.Set("format", format)
	}
	if m.TTS.Rate != 1 {
		query.Set("rate", strconv.FormatFloat(m.TTS.Rate, 'f', -1, 64))
	}
	if opts.Voice != "" {
		query.Set("voice", opts.Voice)
	}
	if !opts.MultiVoice {
		query.Set("multiVoice", "0")
	}
	// 与其它接口返回的 URL 约定一致：相对部署根、不含 BASE_PATH，由客户端拼接
	// （App: serverUrl + audioUrl；Web: apiPath(audioUrl)）。带上 BASE_PATH 会让 App 重复前缀。
	basePath := "/api/comics/" + url.PathEscape(m.ComicID) + "/chapter/" + strconv.Itoa(m.ChapterIndex) + "/audiobook/audio/"

	cache := getTTSCache(int64(cfg.CacheMaxMB) << 20)
	skipped := 0
	for i := range segments {
		seg := &segments[i]
		// 音色已按角色表分配好，直接传入，保证与 voiceSlot / castIndex 一致。
		spec, _, err := buildTTSSpec(cfg, provider, casting, TTSSynthesizeParams{
			Text: seg.Text, Voice: seg.resolvedVoice, Role: seg.VoiceRole, Type: seg.Type, Gender: seg.Gender, Speaker: seg.Speaker,
			Rate: m.TTS.Rate, Emotion: seg.Emotion, Format: format,
		})
		if err != nil {
			skipped++
			continue
		}
		seg.spec = spec
		seg.Voice = spec.Voice
		seg.AudioKey = spec.key()
		q := url.Values{}
		for k, v := range query {
			q[k] = v
		}
		q.Set("k", seg.AudioKey)
		seg.AudioURL = basePath + strconv.Itoa(seg.Index) + "?" + q.Encode()
		if cache.Has(seg.AudioKey) {
			seg.Cached = true
			m.CachedCount++
		}
	}
	if skipped > 0 {
		log.Printf("[audiobook] %s 第 %d 章有 %d 段无法合成（已留空 audioUrl）", m.ComicID, m.ChapterIndex, skipped)
		m.Warning = firstNonEmpty(m.Warning, "tts_segment_skipped")
	}
	return nil
}

// SynthesizeAudiobookSegment 合成（或命中缓存）清单中的某一段。
func SynthesizeAudiobookSegment(ctx context.Context, m *AudiobookManifest, index int) (*TTSAudioResult, error) {
	if !m.TTS.Enabled || m.provider == nil {
		return nil, ErrTTSDisabled
	}
	if index < 0 || index >= len(m.Segments) || m.Segments[index].AudioKey == "" {
		return nil, ttsInvalid("该段没有可合成的音频")
	}
	return synthesizeTTSSpec(ctx, m.cfg, m.provider, m.Segments[index].spec)
}
