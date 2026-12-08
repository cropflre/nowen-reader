package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// ============================================================
// 微软 Edge「大声朗读」神经语音（免费、开箱即用）
//
// 协议与开源 edge-tts（>= 7.3.0）一致：wss 握手时携带 Sec-MS-GEC v2（5 分钟粒度的时间令牌），
// 先发 speech.config，再发 SSML，接收 Path:audio 的二进制帧直到 turn.end。
// 这是非官方用法，端点可能变化，所以版本常量集中放在这里。
// ============================================================

const (
	edgeTrustedClientToken  = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"
	edgeChromiumFullVersion = "143.0.3650.75"
	edgeChromiumMajor       = "143"
	edgeSecMSGECVersion     = "2-" + edgeChromiumFullVersion
	edgeDefaultWSSURL       = "wss://speech.platform.bing.com/consumer/speech/synthesize/readaloud/edge/v1"
	edgeDefaultVoicesURL    = "https://speech.platform.bing.com/consumer/speech/synthesize/readaloud/voices/list"
	edgeOrigin              = "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold"
	edgeUserAgent           = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/" + edgeChromiumMajor + ".0.0.0 Safari/537.36 Edg/" + edgeChromiumMajor + ".0.0.0"
	edgeSecCHUA             = `" Not;A Brand";v="99", "Microsoft Edge";v="` + edgeChromiumMajor + `", "Chromium";v="` + edgeChromiumMajor + `"`
	edgeOutputFormat        = "audio-24khz-48kbitrate-mono-mp3"
	edgeMaxChunkBytes       = 4096
	edgeMaxAudioBytes       = 64 << 20
	edgeWindowsEpochSeconds = 11644473600
)

// edgeClockSkew 服务器与本机的时钟差（纳秒）。NAS 时钟不准时 Edge 会返回 403，
// 此时用响应头 Date 校正后重试一次。
var edgeClockSkew atomic.Int64

// EdgeTTSProvider 实现 TTSProvider。
type EdgeTTSProvider struct {
	settings   EdgeTTSSettings
	wsURL      string
	voicesURL  string
	httpClient *http.Client
	now        func() time.Time
}

// NewEdgeTTSProvider 创建 Edge Provider。
func NewEdgeTTSProvider(settings EdgeTTSSettings, timeout time.Duration) *EdgeTTSProvider {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &EdgeTTSProvider{
		settings:   settings,
		wsURL:      edgeDefaultWSSURL,
		voicesURL:  edgeDefaultVoicesURL,
		httpClient: &http.Client{Timeout: timeout},
		now:        time.Now,
	}
}

func (p *EdgeTTSProvider) Name() string { return TTSProviderEdge }

func (p *EdgeTTSProvider) Fingerprint() string {
	return fmt.Sprintf("edge|%s|pitch=%d|volume=%d", edgeOutputFormat, p.settings.Pitch, p.settings.Volume)
}

func (p *EdgeTTSProvider) DefaultFormat() string { return "mp3" }

func (p *EdgeTTSProvider) SupportsFormat(format string) bool { return format == "mp3" }

func (p *EdgeTTSProvider) ValidateVoice(voice string) error { return validateEdgeVoice(voice) }

func (p *EdgeTTSProvider) skewedNow() time.Time {
	return p.now().Add(time.Duration(edgeClockSkew.Load()))
}

// Synthesize 按 4096 字节分块（不切断 XML 实体与 UTF-8 字符），拼接各块 MP3。
func (p *EdgeTTSProvider) Synthesize(ctx context.Context, req TTSSynthesisRequest) ([]byte, error) {
	if !p.SupportsFormat(req.Format) {
		return nil, ttsInvalid("Edge 神经语音只支持 mp3 格式")
	}
	base, variant, err := parseEdgeVoice(req.Voice)
	if err != nil {
		return nil, err
	}
	voiceName := edgeLongVoiceName(base)
	prosody := edgeProsodyFor(req.Rate, req.Emotion, req.Style, edgeProsody{
		RatePercent:   variant.RatePercent,
		PitchHz:       p.settings.Pitch + variant.PitchHz,
		VolumePercent: p.settings.Volume + variant.VolumePercent,
	})
	var out []byte
	for _, chunk := range splitEscapedForEdge(edgeEscapeText(req.Text), edgeMaxChunkBytes) {
		audio, err := p.synthesizeChunk(ctx, voiceName, prosody, chunk)
		if err != nil {
			return nil, err
		}
		out = append(out, audio...)
		if len(out) > edgeMaxAudioBytes {
			return nil, ttsProviderError("provider_error", "Edge 返回的音频过大", nil)
		}
	}
	return out, nil
}

func (p *EdgeTTSProvider) synthesizeChunk(ctx context.Context, voiceName string, prosody edgeProsody, escapedText string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		audio, err := p.synthesizeOnce(ctx, voiceName, prosody, escapedText)
		if err == nil {
			return audio, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
		var hs *wsHandshakeError
		if errors.As(err, &hs) {
			if hs.StatusCode == http.StatusForbidden && attempt == 0 && p.adjustClockSkew(hs.Header) {
				continue
			}
			break
		}
		var ttsErr *TTSError
		if errors.As(err, &ttsErr) && ttsErr.Code != "provider_no_audio" {
			break
		}
		// 连接被重置、无音频等瞬时错误：重试一次。
	}
	var hs *wsHandshakeError
	if errors.As(lastErr, &hs) {
		if hs.StatusCode == http.StatusForbidden || hs.StatusCode == http.StatusUnauthorized {
			return nil, ttsProviderError("provider_auth", fmt.Sprintf("Edge 拒绝了请求（HTTP %d），请检查服务器时间或稍后再试", hs.StatusCode), lastErr)
		}
		return nil, ttsProviderError("provider_error", fmt.Sprintf("Edge 握手失败（HTTP %d）", hs.StatusCode), lastErr)
	}
	return nil, classifyTTSTransportError("Edge", lastErr)
}

func (p *EdgeTTSProvider) adjustClockSkew(header http.Header) bool {
	serverDate, err := http.ParseTime(header.Get("Date"))
	if err != nil {
		return false
	}
	edgeClockSkew.Store(int64(serverDate.Sub(p.now())))
	return true
}

func (p *EdgeTTSProvider) synthesizeOnce(ctx context.Context, voiceName string, prosody edgeProsody, escapedText string) ([]byte, error) {
	now := p.skewedNow()
	wsURL := fmt.Sprintf("%s?TrustedClientToken=%s&ConnectionId=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=%s",
		p.wsURL, edgeTrustedClientToken, edgeRandomID(), edgeSecMSGEC(now), edgeSecMSGECVersion)
	header := http.Header{}
	header.Set("Pragma", "no-cache")
	header.Set("Cache-Control", "no-cache")
	header.Set("Origin", edgeOrigin)
	header.Set("User-Agent", edgeUserAgent)
	header.Set("Accept-Encoding", "gzip, deflate, br, zstd")
	header.Set("Accept-Language", "en-US,en;q=0.9")
	header.Set("Cookie", "muid="+strings.ToUpper(edgeRandomID())+";")

	conn, err := dialWebSocket(ctx, wsURL, header)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	timestamp := edgeTimestamp(now)
	speechConfig := "X-Timestamp:" + timestamp + "\r\n" +
		"Content-Type:application/json; charset=utf-8\r\n" +
		"Path:speech.config\r\n\r\n" +
		`{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"true","wordBoundaryEnabled":"false"},"outputFormat":"` + edgeOutputFormat + `"}}}}` + "\r\n"
	if err := conn.WriteText(speechConfig); err != nil {
		return nil, err
	}
	ssmlRequest := "X-RequestId:" + edgeRandomID() + "\r\n" +
		"Content-Type:application/ssml+xml\r\n" +
		"X-Timestamp:" + timestamp + "Z\r\n" + // 末尾的 Z 与 Edge 浏览器行为一致
		"Path:ssml\r\n\r\n" +
		edgeSSML(voiceName, prosody, escapedText)
	if err := conn.WriteText(ssmlRequest); err != nil {
		return nil, err
	}

	var audio bytes.Buffer
	for {
		opcode, data, err := conn.ReadMessage()
		if err != nil {
			return nil, err
		}
		switch opcode {
		case wsOpText:
			if edgeTextPath(data) == "turn.end" {
				if audio.Len() == 0 {
					return nil, ttsProviderError("provider_no_audio", "Edge 没有返回音频", nil)
				}
				return audio.Bytes(), nil
			}
		case wsOpBinary:
			path, contentType, payload, err := parseEdgeBinaryMessage(data)
			if err != nil {
				return nil, err
			}
			if path != "audio" {
				continue
			}
			if contentType == "" {
				if len(payload) == 0 {
					continue // 流结束时的空帧
				}
				return nil, errors.New("edge: audio frame without content type")
			}
			if !strings.HasPrefix(contentType, "audio/") {
				return nil, fmt.Errorf("edge: unexpected content type %q", contentType)
			}
			audio.Write(payload)
			if audio.Len() > edgeMaxAudioBytes {
				return nil, ttsProviderError("provider_error", "Edge 返回的音频过大", nil)
			}
		}
	}
}

// ============================================================
// 协议细节
// ============================================================

func edgeTimestamp(now time.Time) string {
	return now.UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")
}

func edgeRandomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b[:])
}

var edgeShortVoicePattern = regexp.MustCompile(`^([a-z]{2,3})-([A-Z]{2,3})-(.+Neural)$`)

// edgeLongVoiceName 把 zh-CN-XiaoxiaoNeural 转为 SSML 需要的完整名称。
func edgeLongVoiceName(voice string) string {
	m := edgeShortVoicePattern.FindStringSubmatch(voice)
	if m == nil {
		return voice
	}
	lang, region, name := m[1], m[2], m[3]
	if i := strings.Index(name, "-"); i >= 0 {
		region += "-" + name[:i]
		name = name[i+1:]
	}
	return fmt.Sprintf("Microsoft Server Speech Text to Speech Voice (%s-%s, %s)", lang, region, name)
}

var edgeXMLEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")

// edgeEscapeText 转义 XML 并把 Edge 不接受的控制字符替换为空格。
func edgeEscapeText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if (r >= 0 && r <= 8) || r == 11 || r == 12 || (r >= 14 && r <= 31) {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	return edgeXMLEscaper.Replace(b.String())
}

type edgeProsody struct {
	RatePercent   int
	PitchHz       int
	VolumePercent int
}

func (p edgeProsody) rate() string   { return fmt.Sprintf("%+d%%", p.RatePercent) }
func (p edgeProsody) pitch() string  { return fmt.Sprintf("%+dHz", p.PitchHz) }
func (p edgeProsody) volume() string { return fmt.Sprintf("%+d%%", p.VolumePercent) }

// edgeProsodyFor 把倍速、情绪与内心独白映射为韵律微调（Edge 免费端点不支持 express-as）。
// base 是叠加在最前面的固定偏移：管理员设置的音高/音量，加上声线变体。
func edgeProsodyFor(rate float64, emotion, style string, base edgeProsody) edgeProsody {
	if rate <= 0 {
		rate = 1
	}
	p := edgeProsody{
		RatePercent:   int(math.Round((rate-1)*100)) + base.RatePercent,
		PitchHz:       base.PitchHz,
		VolumePercent: base.VolumePercent,
	}
	switch emotion {
	case "happy":
		p.RatePercent += 6
		p.PitchHz += 6
	case "sad":
		p.RatePercent -= 10
		p.PitchHz -= 6
		p.VolumePercent -= 10
	case "angry":
		p.RatePercent += 8
		p.PitchHz += 3
		p.VolumePercent += 10
	case "fear":
		p.RatePercent += 10
		p.PitchHz += 4
	case "surprise":
		p.RatePercent += 5
		p.PitchHz += 10
	case "gentle":
		p.RatePercent -= 6
		p.PitchHz -= 2
		p.VolumePercent -= 5
	case "serious":
		p.RatePercent -= 4
		p.PitchHz -= 4
	case "whisper":
		p.RatePercent -= 8
		p.VolumePercent -= 30
	}
	if style == "thought" {
		p.RatePercent -= 3
		p.VolumePercent -= 12
	}
	p.RatePercent = clampInt(p.RatePercent, -50, 200)
	p.PitchHz = clampInt(p.PitchHz, -50, 50)
	p.VolumePercent = clampInt(p.VolumePercent, -50, 50)
	return p
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func edgeSSML(voiceName string, p edgeProsody, escapedText string) string {
	return "<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='en-US'>" +
		"<voice name='" + edgeXMLEscaper.Replace(voiceName) + "'>" +
		"<prosody pitch='" + p.pitch() + "' rate='" + p.rate() + "' volume='" + p.volume() + "'>" +
		escapedText +
		"</prosody></voice></speak>"
}

var edgeBreakRunes = []string{"\n", "。", "！", "？", "；", "，", "、", ". ", "! ", "? ", "; ", ", ", " "}

// splitEscapedForEdge 把已转义文本切成不超过 maxBytes 的块：优先在标点/空白处断开，
// 不切断 UTF-8 字符，也不切断 &amp; 这类实体。
func splitEscapedForEdge(s string, maxBytes int) []string {
	var out []string
	s = strings.TrimSpace(s)
	for len(s) > maxBytes {
		cut := maxBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		window := s[:cut]
		best := -1
		for _, br := range edgeBreakRunes {
			if i := strings.LastIndex(window, br); i >= 0 && i+len(br) > best {
				best = i + len(br)
			}
		}
		if best > maxBytes/2 {
			cut = best
		}
		if amp := strings.LastIndexByte(s[:cut], '&'); amp >= 0 && !strings.Contains(s[amp:cut], ";") {
			cut = amp
		}
		if cut <= 0 {
			cut = maxBytes
			for cut > 0 && !utf8.RuneStart(s[cut]) {
				cut--
			}
		}
		if piece := strings.TrimSpace(s[:cut]); piece != "" {
			out = append(out, piece)
		}
		s = strings.TrimSpace(s[cut:])
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

func parseEdgeHeaders(block []byte) map[string]string {
	headers := map[string]string{}
	for _, line := range strings.Split(string(block), "\r\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		headers[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return headers
}

// edgeTextPath 取文本消息头中的 Path（turn.start / response / audio.metadata / turn.end）。
func edgeTextPath(data []byte) string {
	head := data
	if i := bytes.Index(data, []byte("\r\n\r\n")); i >= 0 {
		head = data[:i]
	}
	return parseEdgeHeaders(head)["Path"]
}

// parseEdgeBinaryMessage 解析二进制消息：2 字节大端头长度 + 头文本 + 音频数据。
func parseEdgeBinaryMessage(data []byte) (path, contentType string, payload []byte, err error) {
	if len(data) < 2 {
		return "", "", nil, errors.New("edge: binary message missing header length")
	}
	headerLen := int(binary.BigEndian.Uint16(data[:2]))
	if 2+headerLen > len(data) {
		return "", "", nil, errors.New("edge: binary header length exceeds message")
	}
	headers := parseEdgeHeaders(data[2 : 2+headerLen])
	return headers["Path"], headers["Content-Type"], data[2+headerLen:], nil
}

// ============================================================
// 音色
// ============================================================

// edgeBuiltinVoices 精选中文与常用多语种音色，无需联网即可列出。
var edgeBuiltinVoices = []TTSVoice{
	{ID: "zh-CN-XiaoxiaoNeural", Name: "晓晓", Locale: "zh-CN", Gender: "female", Description: "温暖 · 新闻/小说", Roles: []string{VoiceRoleNarrator, VoiceRoleFemale}},
	{ID: "zh-CN-XiaoyiNeural", Name: "晓伊", Locale: "zh-CN", Gender: "female", Description: "活泼 · 动漫/小说", Roles: []string{VoiceRoleFemale}},
	{ID: "zh-CN-YunxiNeural", Name: "云希", Locale: "zh-CN", Gender: "male", Description: "阳光 · 小说", Roles: []string{VoiceRoleNarrator, VoiceRoleMale}},
	{ID: "zh-CN-YunjianNeural", Name: "云健", Locale: "zh-CN", Gender: "male", Description: "激情 · 体育/小说", Roles: []string{VoiceRoleMale}},
	{ID: "zh-CN-YunyangNeural", Name: "云扬", Locale: "zh-CN", Gender: "male", Description: "专业 · 新闻", Roles: []string{VoiceRoleSystem, VoiceRoleMale}},
	{ID: "zh-CN-YunxiaNeural", Name: "云夏", Locale: "zh-CN", Gender: "male", Description: "可爱 · 童声", Roles: []string{VoiceRoleMale}},
	{ID: "zh-CN-liaoning-XiaobeiNeural", Name: "晓北", Locale: "zh-CN-liaoning", Gender: "female", Description: "幽默 · 东北话", Roles: []string{VoiceRoleFemale}},
	{ID: "zh-CN-shaanxi-XiaoniNeural", Name: "晓妮", Locale: "zh-CN-shaanxi", Gender: "female", Description: "明亮 · 陕西话", Roles: []string{VoiceRoleFemale}},
	{ID: "zh-TW-HsiaoChenNeural", Name: "曉臻", Locale: "zh-TW", Gender: "female", Description: "台湾国语", Roles: []string{VoiceRoleFemale}},
	{ID: "zh-TW-HsiaoYuNeural", Name: "曉雨", Locale: "zh-TW", Gender: "female", Description: "台湾国语", Roles: []string{VoiceRoleFemale}},
	{ID: "zh-TW-YunJheNeural", Name: "雲哲", Locale: "zh-TW", Gender: "male", Description: "台湾国语", Roles: []string{VoiceRoleMale}},
	{ID: "zh-HK-HiuGaaiNeural", Name: "曉佳", Locale: "zh-HK", Gender: "female", Description: "粤语"},
	{ID: "zh-HK-HiuMaanNeural", Name: "曉曼", Locale: "zh-HK", Gender: "female", Description: "粤语"},
	{ID: "zh-HK-WanLungNeural", Name: "雲龍", Locale: "zh-HK", Gender: "male", Description: "粤语"},
	{ID: "en-US-AvaMultilingualNeural", Name: "Ava", Locale: "en-US", Gender: "female", Description: "多语种"},
	{ID: "en-US-AndrewMultilingualNeural", Name: "Andrew", Locale: "en-US", Gender: "male", Description: "多语种"},
	{ID: "en-US-EmmaMultilingualNeural", Name: "Emma", Locale: "en-US", Gender: "female", Description: "多语种"},
	{ID: "en-US-BrianMultilingualNeural", Name: "Brian", Locale: "en-US", Gender: "male", Description: "多语种"},
	{ID: "ja-JP-NanamiNeural", Name: "七海", Locale: "ja-JP", Gender: "female", Description: "日语"},
	{ID: "ja-JP-KeitaNeural", Name: "圭太", Locale: "ja-JP", Gender: "male", Description: "日语"},
}

var edgeRemoteVoices struct {
	mu      sync.Mutex
	voices  []TTSVoice
	fetched time.Time
}

func cloneTTSVoices(voices []TTSVoice) []TTSVoice {
	out := make([]TTSVoice, len(voices))
	for i, v := range voices {
		v.Roles = append([]string(nil), v.Roles...)
		out[i] = v
	}
	return out
}

// Voices 默认返回内置精选表；refresh=true 时拉取 Edge 在线全量表（内存缓存 24h）。
func (p *EdgeTTSProvider) Voices(ctx context.Context, refresh bool) ([]TTSVoice, string, error) {
	if !refresh {
		return withEdgeVoiceVariants(edgeBuiltinVoices), "builtin", nil
	}
	edgeRemoteVoices.mu.Lock()
	defer edgeRemoteVoices.mu.Unlock()
	if len(edgeRemoteVoices.voices) > 0 && time.Since(edgeRemoteVoices.fetched) < 24*time.Hour {
		return withEdgeVoiceVariants(edgeRemoteVoices.voices), "remote", nil
	}
	voices, err := p.fetchRemoteVoices(ctx)
	if err != nil {
		return withEdgeVoiceVariants(edgeBuiltinVoices), "builtin", err
	}
	edgeRemoteVoices.voices, edgeRemoteVoices.fetched = voices, time.Now()
	return withEdgeVoiceVariants(voices), "remote", nil
}

// ============================================================
// 声线变体：Edge 免费端点的普通话男声只有云希、云健、云扬与台湾国语雲哲。
// 在同一音色上叠加固定的音高/语速/音量偏移，得到听感明显不同的角色声线，
// 写法为「音色@变体」，例如 zh-CN-YunjianNeural@deep。变体名进入音色字符串，
// 因而进入缓存 key，不同声线的音频互不混用。
// ============================================================

type edgeVoiceVariant struct {
	ID            string
	Name          string
	Description   string
	PitchHz       int
	RatePercent   int
	VolumePercent int
}

var edgeVoiceVariants = []edgeVoiceVariant{
	{ID: "deep", Name: "低沉", Description: "声音更低、语速稍慢：中年、硬汉、反派", PitchHz: -10, RatePercent: -4},
	{ID: "elder", Name: "苍老", Description: "声音低、语速慢：老者、长辈", PitchHz: -15, RatePercent: -12, VolumePercent: -6},
	{ID: "bright", Name: "清亮", Description: "声音更高、语速稍快：少年、少女、活泼角色", PitchHz: 10, RatePercent: 6},
	{ID: "calm", Name: "沉稳", Description: "略低、从容放慢：书生、谋士、温柔角色", PitchHz: -4, RatePercent: -12},
}

// edgeCuratedVariants 出现在音色列表里的变体（设置页可直接勾选进音色池）。
var edgeCuratedVariants = []struct{ base, variant string }{
	{"zh-CN-YunxiNeural", "bright"},
	{"zh-CN-YunxiNeural", "calm"},
	{"zh-CN-YunxiNeural", "deep"},
	{"zh-CN-YunjianNeural", "deep"},
	{"zh-CN-YunjianNeural", "calm"},
	{"zh-CN-YunyangNeural", "deep"},
	{"zh-CN-YunyangNeural", "elder"},
	{"zh-TW-YunJheNeural", "deep"},
	{"zh-TW-YunJheNeural", "elder"},
	{"zh-CN-XiaoyiNeural", "bright"},
	{"zh-CN-XiaoyiNeural", "deep"},
	{"zh-TW-HsiaoChenNeural", "calm"},
}

func edgeVoiceVariantByID(id string) (edgeVoiceVariant, bool) {
	for _, v := range edgeVoiceVariants {
		if v.ID == id {
			return v, true
		}
	}
	return edgeVoiceVariant{}, false
}

// parseEdgeVoice 拆分「音色@变体」；没有变体时返回零值偏移。
func parseEdgeVoice(voice string) (string, edgeVoiceVariant, error) {
	base, variantID, hasVariant := strings.Cut(voice, "@")
	if !edgeVoicePattern.MatchString(base) {
		return "", edgeVoiceVariant{}, ttsInvalid(fmt.Sprintf("Edge 音色名不合法: %q（示例: zh-CN-XiaoxiaoNeural、zh-CN-YunjianNeural@deep）", truncateForError(voice)))
	}
	if !hasVariant {
		return base, edgeVoiceVariant{}, nil
	}
	variant, ok := edgeVoiceVariantByID(variantID)
	if !ok {
		return "", edgeVoiceVariant{}, ttsInvalid(fmt.Sprintf("未知的声线变体: %q（可选 deep、elder、bright、calm）", truncateForError(variantID)))
	}
	return base, variant, nil
}

// withEdgeVoiceVariants 复制音色表，并在末尾追加列表中已有音色的精选变体。
func withEdgeVoiceVariants(voices []TTSVoice) []TTSVoice {
	out := cloneTTSVoices(voices)
	byID := make(map[string]TTSVoice, len(voices))
	for _, v := range voices {
		byID[v.ID] = v
	}
	for _, c := range edgeCuratedVariants {
		base, ok := byID[c.base]
		variant, known := edgeVoiceVariantByID(c.variant)
		if !ok || !known {
			continue
		}
		var roles []string
		switch base.Gender {
		case "male":
			roles = []string{VoiceRoleMale}
		case "female":
			roles = []string{VoiceRoleFemale}
		}
		out = append(out, TTSVoice{
			ID:          base.ID + "@" + variant.ID,
			Name:        base.Name + "·" + variant.Name,
			Locale:      base.Locale,
			Gender:      base.Gender,
			Description: variant.Description,
			Roles:       roles,
		})
	}
	return out
}

func (p *EdgeTTSProvider) fetchRemoteVoices(ctx context.Context) ([]TTSVoice, error) {
	for attempt := 0; attempt < 2; attempt++ {
		voices, retry, err := p.fetchRemoteVoicesOnce(ctx, attempt == 0)
		if retry {
			continue
		}
		return voices, err
	}
	return nil, ttsProviderError("provider_error", "获取 Edge 音色列表失败", nil)
}

func (p *EdgeTTSProvider) fetchRemoteVoicesOnce(ctx context.Context, allowSkewRetry bool) ([]TTSVoice, bool, error) {
	reqURL := fmt.Sprintf("%s?trustedclienttoken=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=%s",
		p.voicesURL, edgeTrustedClientToken, edgeSecMSGEC(p.skewedNow()), edgeSecMSGECVersion)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", edgeUserAgent)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Sec-CH-UA", edgeSecCHUA)
	req.Header.Set("Sec-CH-UA-Mobile", "?0")
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	req.Header.Set("Cookie", "muid="+strings.ToUpper(edgeRandomID())+";")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, false, classifyTTSTransportError("Edge", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden && allowSkewRetry && p.adjustClockSkew(resp.Header) {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, ttsProviderError("provider_error", fmt.Sprintf("获取 Edge 音色列表失败（HTTP %d）", resp.StatusCode), nil)
	}
	var raw []struct {
		ShortName    string `json:"ShortName"`
		FriendlyName string `json:"FriendlyName"`
		Gender       string `json:"Gender"`
		Locale       string `json:"Locale"`
		VoiceTag     struct {
			ContentCategories  []string `json:"ContentCategories"`
			VoicePersonalities []string `json:"VoicePersonalities"`
		} `json:"VoiceTag"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&raw); err != nil {
		return nil, false, ttsProviderError("provider_error", "Edge 音色列表格式异常", err)
	}
	voices := make([]TTSVoice, 0, len(raw))
	for _, v := range raw {
		if validateEdgeVoice(v.ShortName) != nil {
			continue
		}
		desc := strings.Join(append(append([]string{}, v.VoiceTag.VoicePersonalities...), v.VoiceTag.ContentCategories...), " · ")
		voices = append(voices, TTSVoice{
			ID:          v.ShortName,
			Name:        strings.TrimSpace(strings.TrimPrefix(v.FriendlyName, "Microsoft ")),
			Locale:      v.Locale,
			Gender:      strings.ToLower(v.Gender),
			Description: desc,
		})
	}
	if len(voices) == 0 {
		return nil, false, ttsProviderError("provider_error", "Edge 音色列表为空", nil)
	}
	return voices, false, nil
}
