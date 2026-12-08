package service

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

var edgeSecMSGECV2Pattern = regexp.MustCompile(`^[0-9A-F]{16}-[0-9A-F]{64}$`)

func TestEdgeSecMSGECKnownVector(t *testing.T) {
	// 1700000000 + 11644473600 = 13344473600 → 按 300 秒取整 13344473400 → ×1e7
	wantInput := "133444734000000000" + edgeTrustedClientToken
	// 与开源 edge-tts >= 7.3.0 generate_sec_ms_gec_v2 逐字节一致的参考向量。
	wantToken := "2CD23A2CA0B2595A-F3C846C370E05F9CC83ACC5F995C5F5D87A4D0F14CE8936A0F902E64099E38A2"
	// 同一窗口为 Unix [1699999800, 1700000100)。
	for _, ts := range []int64{1699999800, 1700000000, 1700000099} {
		if got := edgeSecMSGECInput(time.Unix(ts, 0)); got != wantInput {
			t.Fatalf("edgeSecMSGECInput(%d) = %q, want %q", ts, got, wantInput)
		}
		if got := edgeSecMSGEC(time.Unix(ts, 0)); got != wantToken {
			t.Fatalf("edgeSecMSGEC(%d) = %q, want %q", ts, got, wantToken)
		}
	}
	if edgeSecMSGECInput(time.Unix(1700000100, 0)) == wantInput || edgeSecMSGECInput(time.Unix(1699999799, 0)) == wantInput {
		t.Fatal("a new 5-minute window must produce a new token")
	}
	vectors := map[int64]string{
		1700000100: "0919602B5750900A-EC9DD394F23CB5635CF62A0E8E24136DCD32B26D10C543B10082E482D7516397",
		1760000000: "6D50DDDB91812C33-DD68EFB01898B0750C9797D51A5FF93471DFDAE6888A1039D532CBDCCE54545D",
	}
	for ts, want := range vectors {
		got := edgeSecMSGEC(time.Unix(ts, 0))
		if got != want || !edgeSecMSGECV2Pattern.MatchString(got) {
			t.Fatalf("edgeSecMSGEC(%d) = %q, want %q", ts, got, want)
		}
	}
}

func TestEdgeLongVoiceName(t *testing.T) {
	cases := map[string]string{
		"zh-CN-XiaoxiaoNeural":         "Microsoft Server Speech Text to Speech Voice (zh-CN, XiaoxiaoNeural)",
		"zh-CN-liaoning-XiaobeiNeural": "Microsoft Server Speech Text to Speech Voice (zh-CN-liaoning, XiaobeiNeural)",
		"en-US-AvaMultilingualNeural":  "Microsoft Server Speech Text to Speech Voice (en-US, AvaMultilingualNeural)",
		"already a long name":          "already a long name",
	}
	for in, want := range cases {
		if got := edgeLongVoiceName(in); got != want {
			t.Errorf("edgeLongVoiceName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEdgeEscapeTextAndSSML(t *testing.T) {
	escaped := edgeEscapeText("<b>\"Tom\" & 'Jerry'</b>\x01\x0b")
	if escaped != "&lt;b&gt;&quot;Tom&quot; &amp; &apos;Jerry&apos;&lt;/b&gt;  " {
		t.Fatalf("edgeEscapeText = %q", escaped)
	}
	ssml := edgeSSML(edgeLongVoiceName("zh-CN-XiaoxiaoNeural"), edgeProsody{RatePercent: 25, PitchHz: -3, VolumePercent: 0}, escaped)
	for _, want := range []string{
		"<voice name='Microsoft Server Speech Text to Speech Voice (zh-CN, XiaoxiaoNeural)'>",
		"<prosody pitch='-3Hz' rate='+25%' volume='+0%'>",
		escaped + "</prosody></voice></speak>",
	} {
		if !strings.Contains(ssml, want) {
			t.Fatalf("SSML missing %q:\n%s", want, ssml)
		}
	}
	if strings.Contains(ssml, "<b>") {
		t.Fatal("user text must never inject markup into SSML")
	}
}

func TestEdgeProsodyFor(t *testing.T) {
	cases := []struct {
		name                string
		rate                float64
		emotion, style      string
		pitch, volume       int
		wantRate, wantPitch int
		wantVolume          int
	}{
		{"neutral", 1, "", "", 0, 0, 0, 0, 0},
		{"zero rate means 1x", 0, "", "", 0, 0, 0, 0, 0},
		{"slower rounds", 0.9, "", "", 0, 0, -10, 0, 0},
		{"faster", 1.25, "", "", 0, 0, 25, 0, 0},
		{"clamped fast", 3, "happy", "", 0, 0, 200, 6, 0},
		{"clamped slow", 0.5, "sad", "", 0, 0, -50, -6, -10},
		{"whisper", 1, "whisper", "", 0, 0, -8, 0, -30},
		{"thought", 1, "", "thought", 0, 0, -3, 0, -12},
		{"base offsets", 1, "angry", "", 5, -10, 8, 8, 0},
		{"pitch clamp", 1, "surprise", "", 45, 0, 5, 50, 0},
	}
	for _, c := range cases {
		p := edgeProsodyFor(c.rate, c.emotion, c.style, edgeProsody{PitchHz: c.pitch, VolumePercent: c.volume})
		if p.RatePercent != c.wantRate || p.PitchHz != c.wantPitch || p.VolumePercent != c.wantVolume {
			t.Errorf("%s: got %+v, want rate=%d pitch=%d volume=%d", c.name, p, c.wantRate, c.wantPitch, c.wantVolume)
		}
	}
	p := edgeProsody{RatePercent: 0, PitchHz: 0, VolumePercent: -12}
	if p.rate() != "+0%" || p.pitch() != "+0Hz" || p.volume() != "-12%" {
		t.Fatalf("prosody formatting: %s %s %s", p.rate(), p.pitch(), p.volume())
	}
}

func TestSplitEscapedForEdge(t *testing.T) {
	// 优先在句末标点断开，且每块不超过上限。
	sentence := strings.Repeat("天", 99) + "。"
	text := strings.Repeat(sentence, 30) // 30 × 300 字节
	chunks := splitEscapedForEdge(text, 4096)
	if len(chunks) < 3 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if len(c) > 4096 || !utf8.ValidString(c) {
			t.Fatalf("chunk %d invalid: %d bytes, utf8=%v", i, len(c), utf8.ValidString(c))
		}
		if i < len(chunks)-1 && !strings.HasSuffix(c, "。") {
			t.Fatalf("chunk %d should end at a sentence boundary: ...%q", i, c[len(c)-9:])
		}
	}
	if strings.Join(chunks, "") != text {
		t.Fatal("chunks must reassemble to the original text")
	}

	// 无标点时不切断多字节字符。
	han := strings.Repeat("中", 2000)
	chunks = splitEscapedForEdge(han, 4096)
	if len(chunks) != 2 || strings.Join(chunks, "") != han {
		t.Fatalf("unexpected han split: %d chunks", len(chunks))
	}
	for _, c := range chunks {
		if !utf8.ValidString(c) {
			t.Fatal("split cut through a UTF-8 rune")
		}
	}

	// 不切断 XML 实体。
	entity := strings.Repeat("a", 4093) + "&amp;bbb"
	chunks = splitEscapedForEdge(entity, 4096)
	if len(chunks) != 2 || chunks[0] != strings.Repeat("a", 4093) || chunks[1] != "&amp;bbb" {
		t.Fatalf("entity split wrong: %q", chunks)
	}

	if got := splitEscapedForEdge("  短文本  ", 4096); len(got) != 1 || got[0] != "短文本" {
		t.Fatalf("short text: %q", got)
	}
	if got := splitEscapedForEdge("   ", 4096); len(got) != 0 {
		t.Fatalf("blank text should yield no chunks, got %q", got)
	}
}

func TestParseEdgeMessages(t *testing.T) {
	msg := edgeAudioMessage("audio/mpeg", []byte("ID3data"))
	path, contentType, payload, err := parseEdgeBinaryMessage(msg)
	if err != nil || path != "audio" || contentType != "audio/mpeg" || string(payload) != "ID3data" {
		t.Fatalf("parseEdgeBinaryMessage = %q %q %q %v", path, contentType, payload, err)
	}
	if _, _, _, err := parseEdgeBinaryMessage([]byte{0x01}); err == nil {
		t.Fatal("expected error for truncated header length")
	}
	if _, _, _, err := parseEdgeBinaryMessage([]byte{0x00, 0x20, 'P'}); err == nil {
		t.Fatal("expected error for header length beyond message")
	}
	if got := edgeTextPath([]byte("X-RequestId:abc\r\nContent-Type:application/json\r\nPath:turn.end\r\n\r\n{\"Path\":\"nope\"}")); got != "turn.end" {
		t.Fatalf("edgeTextPath = %q", got)
	}
}

// ============================================================
// 假 Edge 服务端：标准库 httptest + Hijack 实现服务端 WebSocket
// ============================================================

type edgeTestServer struct {
	*httptest.Server
	attempts atomic.Int32
	wg       sync.WaitGroup
	mu       sync.Mutex
	gecs     []string
}

func newEdgeTestServer(t *testing.T, handle func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request)) *edgeTestServer {
	t.Helper()
	s := &edgeTestServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.wg.Add(1)
		defer s.wg.Done()
		s.mu.Lock()
		s.gecs = append(s.gecs, r.URL.Query().Get("Sec-MS-GEC"))
		s.mu.Unlock()
		handle(t, int(s.attempts.Add(1)), w, r)
	}))
	t.Cleanup(func() {
		s.Server.Close()
		done := make(chan struct{})
		go func() { s.wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("fake Edge handlers did not finish")
		}
	})
	return s
}

func (s *edgeTestServer) provider() *EdgeTTSProvider {
	p := NewEdgeTTSProvider(EdgeTTSSettings{}, 5*time.Second)
	p.wsURL = "ws" + strings.TrimPrefix(s.URL, "http") + "/consumer/speech/synthesize/readaloud/edge/v1"
	return p
}

func (s *edgeTestServer) gecValues() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.gecs...)
}

func acceptTestWebSocket(w http.ResponseWriter, r *http.Request) (net.Conn, *bufio.ReadWriter, error) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" || !headerHasToken(r.Header, "Upgrade", "websocket") || r.Header.Get("Sec-WebSocket-Version") != "13" {
		return nil, nil, errors.New("not a websocket upgrade request")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijacking unsupported")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + wsAcceptKey(key) + "\r\n\r\n")
	if err := rw.Flush(); err != nil {
		conn.Close()
		return nil, nil, err
	}
	return conn, rw, nil
}

// writeTestFrame 服务端帧（不掩码），可构造分片。
func writeTestFrame(rw *bufio.ReadWriter, fin bool, opcode byte, payload []byte) {
	b0 := opcode
	if fin {
		b0 |= 0x80
	}
	frame := []byte{b0}
	switch n := len(payload); {
	case n <= 125:
		frame = append(frame, byte(n))
	case n <= 0xFFFF:
		frame = append(frame, 126, byte(n>>8), byte(n))
	default:
		frame = append(frame, 127)
		frame = binary.BigEndian.AppendUint64(frame, uint64(n))
	}
	_, _ = rw.Write(append(frame, payload...))
	_ = rw.Flush()
}

func edgeAudioMessage(contentType string, payload []byte) []byte {
	header := "X-RequestId:test\r\n"
	if contentType != "" {
		header += "Content-Type:" + contentType + "\r\n"
	}
	header += "X-StreamId:stream\r\nPath:audio\r\n"
	msg := make([]byte, 2, 2+len(header)+len(payload))
	binary.BigEndian.PutUint16(msg, uint16(len(header)))
	msg = append(msg, header...)
	return append(msg, payload...)
}

func edgeTextMessage(path string) []byte {
	return []byte("X-RequestId:test\r\nContent-Type:application/json; charset=utf-8\r\nPath:" + path + "\r\n\r\n{}")
}

// readEdgeRequest 读取客户端的 speech.config 与 SSML 两条消息并校验客户端帧已掩码。
func readEdgeRequest(t *testing.T, rw *bufio.ReadWriter) (config, ssml string, ok bool) {
	t.Helper()
	if head, err := rw.Peek(2); err != nil || head[1]&0x80 == 0 {
		t.Errorf("client frames must be masked (peek err=%v)", err)
		return "", "", false
	}
	first, err := readWSFrame(rw, 1<<20)
	if err != nil || first.opcode != wsOpText {
		t.Errorf("speech.config frame: opcode=%d err=%v", first.opcode, err)
		return "", "", false
	}
	second, err := readWSFrame(rw, 1<<20)
	if err != nil || second.opcode != wsOpText {
		t.Errorf("ssml frame: opcode=%d err=%v", second.opcode, err)
		return "", "", false
	}
	return string(first.payload), string(second.payload), true
}

// expectClientClose 读到客户端的关闭帧（尽力而为）。
func expectClientClose(t *testing.T, rw *bufio.ReadWriter) {
	t.Helper()
	f, err := readWSFrame(rw, 1<<20)
	if err != nil {
		t.Errorf("expected client close frame, got error %v", err)
		return
	}
	if f.opcode != wsOpClose {
		t.Errorf("expected close frame, got opcode %d", f.opcode)
	}
}

func resetEdgeClockSkew(t *testing.T) {
	edgeClockSkew.Store(0)
	t.Cleanup(func() { edgeClockSkew.Store(0) })
}

func TestEdgeProviderSynthesizesAgainstFakeServer(t *testing.T) {
	resetEdgeClockSkew(t)
	ssmlCh := make(chan string, 1)
	srv := newEdgeTestServer(t, func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("TrustedClientToken") != edgeTrustedClientToken || q.Get("Sec-MS-GEC-Version") != edgeSecMSGECVersion || q.Get("ConnectionId") == "" {
			t.Errorf("unexpected query: %v", q)
		}
		if gec := q.Get("Sec-MS-GEC"); !edgeSecMSGECV2Pattern.MatchString(gec) {
			t.Errorf("bad Sec-MS-GEC %q", gec)
		}
		if r.Header.Get("Origin") != edgeOrigin || !strings.Contains(r.Header.Get("User-Agent"), "Edg/") {
			t.Errorf("missing Edge browser headers: %v", r.Header)
		}
		conn, rw, err := acceptTestWebSocket(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		config, ssml, ok := readEdgeRequest(t, rw)
		if !ok {
			return
		}
		if !strings.Contains(config, "Path:speech.config") || !strings.Contains(config, edgeOutputFormat) {
			t.Errorf("unexpected speech.config message: %q", config)
		}
		ssmlCh <- ssml

		writeTestFrame(rw, true, wsOpText, edgeTextMessage("turn.start"))
		// ping 必须得到同载荷的 pong。
		writeTestFrame(rw, true, wsOpPing, []byte("hb"))
		if pong, err := readWSFrame(rw, 1<<20); err != nil || pong.opcode != wsOpPong || string(pong.payload) != "hb" {
			t.Errorf("expected pong(hb), got opcode=%d payload=%q err=%v", pong.opcode, pong.payload, err)
		}
		// 分片的二进制音频消息 + 普通音频消息 + 元数据 + 流结束空帧。
		first := edgeAudioMessage("audio/mpeg", []byte("ID3-part-one|"))
		writeTestFrame(rw, false, wsOpBinary, first[:9])
		writeTestFrame(rw, false, wsOpContinuation, first[9:20])
		writeTestFrame(rw, true, wsOpContinuation, first[20:])
		writeTestFrame(rw, true, wsOpBinary, edgeAudioMessage("audio/mpeg", []byte("part-two")))
		writeTestFrame(rw, true, wsOpText, edgeTextMessage("audio.metadata"))
		writeTestFrame(rw, true, wsOpBinary, edgeAudioMessage("", nil))
		writeTestFrame(rw, true, wsOpText, edgeTextMessage("turn.end"))
		expectClientClose(t, rw)
	})

	p := srv.provider()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	audio, err := p.Synthesize(ctx, TTSSynthesisRequest{
		Text: "你好 <世界> & “朋友”", Voice: "zh-CN-XiaoxiaoNeural", Rate: 1.2, Emotion: "happy", Format: "mp3",
	})
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if string(audio) != "ID3-part-one|part-two" {
		t.Fatalf("audio = %q", audio)
	}
	ssml := <-ssmlCh
	for _, want := range []string{
		"Path:ssml",
		"(zh-CN, XiaoxiaoNeural)",
		"rate='+26%'", // 1.2× = +20%，happy 再 +6%
		"pitch='+6Hz'",
		"你好 &lt;世界&gt; &amp; “朋友”",
	} {
		if !strings.Contains(ssml, want) {
			t.Errorf("SSML missing %q:\n%s", want, ssml)
		}
	}
	if srv.attempts.Load() != 1 {
		t.Fatalf("expected a single connection, got %d", srv.attempts.Load())
	}
}

func TestEdgeProviderRetriesWithServerClockAfter403(t *testing.T) {
	resetEdgeClockSkew(t)
	srv := newEdgeTestServer(t, func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
		if attempt == 1 {
			// NAS 时钟落后两小时：Edge 拒绝并在 Date 中给出服务器时间。
			w.Header().Set("Date", time.Now().Add(2*time.Hour).UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusForbidden)
			return
		}
		conn, rw, err := acceptTestWebSocket(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		if _, _, ok := readEdgeRequest(t, rw); !ok {
			return
		}
		writeTestFrame(rw, true, wsOpBinary, edgeAudioMessage("audio/mpeg", []byte("after-skew")))
		writeTestFrame(rw, true, wsOpText, edgeTextMessage("turn.end"))
		expectClientClose(t, rw)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	audio, err := srv.provider().Synthesize(ctx, TTSSynthesisRequest{Text: "校时", Voice: "zh-CN-YunxiNeural", Rate: 1, Format: "mp3"})
	if err != nil || string(audio) != "after-skew" {
		t.Fatalf("Synthesize after skew = %q, %v", audio, err)
	}
	if srv.attempts.Load() != 2 {
		t.Fatalf("expected exactly one retry, got %d attempts", srv.attempts.Load())
	}
	skew := time.Duration(edgeClockSkew.Load())
	if skew < 2*time.Hour-time.Minute || skew > 2*time.Hour+time.Minute {
		t.Fatalf("clock skew not learned from Date header: %v", skew)
	}
	if gecs := srv.gecValues(); len(gecs) != 2 || gecs[0] == gecs[1] {
		t.Fatalf("retry must use a token from the corrected clock, got %q", gecs)
	}
}

func TestEdgeProviderFailureModes(t *testing.T) {
	cases := []struct {
		name         string
		handle       func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request)
		wantCode     string
		wantAttempts int32
	}{
		{
			name: "always forbidden",
			handle: func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusForbidden)
			},
			wantCode: "provider_auth", wantAttempts: 2,
		},
		{
			name: "server error is not retried",
			handle: func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantCode: "provider_error", wantAttempts: 1,
		},
		{
			name: "turn ends without audio",
			handle: func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
				conn, rw, err := acceptTestWebSocket(w, r)
				if err != nil {
					t.Errorf("upgrade: %v", err)
					return
				}
				defer conn.Close()
				if _, _, ok := readEdgeRequest(t, rw); !ok {
					return
				}
				writeTestFrame(rw, true, wsOpText, edgeTextMessage("turn.end"))
				expectClientClose(t, rw)
			},
			wantCode: "provider_no_audio", wantAttempts: 2,
		},
		{
			name: "peer closes mid stream",
			handle: func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
				conn, rw, err := acceptTestWebSocket(w, r)
				if err != nil {
					t.Errorf("upgrade: %v", err)
					return
				}
				defer conn.Close()
				if _, _, ok := readEdgeRequest(t, rw); !ok {
					return
				}
				writeTestFrame(rw, true, wsOpClose, append([]byte{0x03, 0xF3}, "busy"...)) // 1011
			},
			wantCode: "provider_error", wantAttempts: 2,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetEdgeClockSkew(t)
			srv := newEdgeTestServer(t, c.handle)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, err := srv.provider().Synthesize(ctx, TTSSynthesisRequest{Text: "失败", Voice: "zh-CN-XiaoxiaoNeural", Rate: 1, Format: "mp3"})
			requireTTSError(t, err, c.wantCode, 0)
			if got := srv.attempts.Load(); got != c.wantAttempts {
				t.Fatalf("attempts = %d, want %d", got, c.wantAttempts)
			}
		})
	}
}

func TestEdgeProviderSplitsLongTextAcrossConnections(t *testing.T) {
	resetEdgeClockSkew(t)
	srv := newEdgeTestServer(t, func(t *testing.T, attempt int, w http.ResponseWriter, r *http.Request) {
		conn, rw, err := acceptTestWebSocket(w, r)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		_, ssml, ok := readEdgeRequest(t, rw)
		if !ok {
			return
		}
		open := strings.Index(ssml, "<prosody ")
		end := strings.Index(ssml, "</prosody>")
		if open < 0 || end < open {
			t.Errorf("malformed SSML: %q", ssml)
			return
		}
		body := ssml[open+strings.Index(ssml[open:], ">")+1 : end]
		if len(body) == 0 || len(body) > edgeMaxChunkBytes || !strings.HasSuffix(body, "。") {
			t.Errorf("chunk %d should be a non-empty sentence-aligned piece within %d bytes, got %d bytes", attempt, edgeMaxChunkBytes, len(body))
		}
		writeTestFrame(rw, true, wsOpBinary, edgeAudioMessage("audio/mpeg", []byte{byte('0' + attempt)}))
		writeTestFrame(rw, true, wsOpText, edgeTextMessage("turn.end"))
		expectClientClose(t, rw)
	})
	text := strings.Repeat(strings.Repeat("长", 199)+"。", 8) // 8 × 600 字节 > 4096
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	audio, err := srv.provider().Synthesize(ctx, TTSSynthesisRequest{Text: text, Voice: "zh-CN-XiaoxiaoNeural", Rate: 1, Format: "mp3"})
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if string(audio) != "12" || srv.attempts.Load() != 2 {
		t.Fatalf("expected two chunks concatenated in order, got %q after %d connections", audio, srv.attempts.Load())
	}
}

func TestEdgeProviderValidatesBeforeDialing(t *testing.T) {
	p := NewEdgeTTSProvider(EdgeTTSSettings{}, time.Second)
	p.wsURL = "ws://127.0.0.1:1/never-dialed"
	ctx := context.Background()
	requireTTSError(t, func() error {
		_, err := p.Synthesize(ctx, TTSSynthesisRequest{Text: "x", Voice: "zh-CN-XiaoxiaoNeural", Format: "wav"})
		return err
	}(), "invalid_request", 400)
	requireTTSError(t, func() error {
		_, err := p.Synthesize(ctx, TTSSynthesisRequest{Text: "x", Voice: "Xiaoxiao", Format: "mp3"})
		return err
	}(), "invalid_request", 400)
	if p.Fingerprint() != "edge|"+edgeOutputFormat+"|pitch=0|volume=0" {
		t.Fatalf("fingerprint = %q", p.Fingerprint())
	}
}

func resetEdgeRemoteVoices(t *testing.T) {
	reset := func() {
		edgeRemoteVoices.mu.Lock()
		edgeRemoteVoices.voices, edgeRemoteVoices.fetched = nil, time.Time{}
		edgeRemoteVoices.mu.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

func TestEdgeVoicesBuiltinRemoteAndFallback(t *testing.T) {
	resetEdgeRemoteVoices(t)
	resetEdgeClockSkew(t)
	var hits atomic.Int32
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Query().Get("trustedclienttoken") != edgeTrustedClientToken || !edgeSecMSGECV2Pattern.MatchString(r.URL.Query().Get("Sec-MS-GEC")) || r.URL.Query().Get("Sec-MS-GEC-Version") != edgeSecMSGECVersion {
			t.Errorf("voices request missing auth query: %v", r.URL.Query())
		}
		if !strings.HasPrefix(r.Header.Get("Cookie"), "muid=") || r.Header.Get("Sec-CH-UA") == "" {
			t.Errorf("voices request missing Edge headers: %v", r.Header)
		}
		if fail.Load() {
			http.Error(w, "nope", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"ShortName":"zh-CN-XiaoxiaoNeural","FriendlyName":"Microsoft Xiaoxiao Online (Natural) - Chinese (Mainland)","Gender":"Female","Locale":"zh-CN","VoiceTag":{"ContentCategories":["News","Novel"],"VoicePersonalities":["Warm"]}},
			{"ShortName":"bad voice name","Gender":"Male","Locale":"xx-XX"}
		]`))
	}))
	defer srv.Close()

	p := NewEdgeTTSProvider(EdgeTTSSettings{}, 5*time.Second)
	p.voicesURL = srv.URL
	ctx := context.Background()

	builtin, source, err := p.Voices(ctx, false)
	if err != nil || source != "builtin" || len(builtin) != len(edgeBuiltinVoices)+len(edgeCuratedVariants) || hits.Load() != 0 {
		t.Fatalf("builtin voices: source=%q n=%d err=%v hits=%d", source, len(builtin), err, hits.Load())
	}
	builtin[0].Roles[0] = "mutated"
	if edgeBuiltinVoices[0].Roles[0] == "mutated" {
		t.Fatal("Voices must return copies of the builtin table")
	}

	remote, source, err := p.Voices(ctx, true)
	if err != nil || source != "remote" || len(remote) != 1 {
		t.Fatalf("remote voices: source=%q voices=%+v err=%v", source, remote, err)
	}
	v := remote[0]
	if v.ID != "zh-CN-XiaoxiaoNeural" || v.Gender != "female" || v.Description != "Warm · News · Novel" || strings.HasPrefix(v.Name, "Microsoft") {
		t.Fatalf("remote voice mapping: %+v", v)
	}
	if _, _, err := p.Voices(ctx, true); err != nil || hits.Load() != 1 {
		t.Fatalf("remote list should be cached, hits=%d err=%v", hits.Load(), err)
	}

	resetEdgeRemoteVoices(t)
	fail.Store(true)
	fallback, source, err := p.Voices(ctx, true)
	if err == nil || source != "builtin" || len(fallback) != len(edgeBuiltinVoices)+len(edgeCuratedVariants) {
		t.Fatalf("failed refresh should fall back to builtin with an error: source=%q n=%d err=%v", source, len(fallback), err)
	}
}

func TestEdgeVoicesRetriesWithServerClockAfter403(t *testing.T) {
	resetEdgeRemoteVoices(t)
	resetEdgeClockSkew(t)
	var attempts atomic.Int32
	var mu sync.Mutex
	var gecs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gecs = append(gecs, r.URL.Query().Get("Sec-MS-GEC"))
		mu.Unlock()
		if attempts.Add(1) == 1 {
			w.Header().Set("Date", time.Now().Add(2*time.Hour).UTC().Format(http.TimeFormat))
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"ShortName":"zh-CN-XiaoxiaoNeural","FriendlyName":"Microsoft Xiaoxiao Online","Gender":"Female","Locale":"zh-CN"}]`))
	}))
	defer srv.Close()

	p := NewEdgeTTSProvider(EdgeTTSSettings{}, 5*time.Second)
	p.voicesURL = srv.URL
	voices, source, err := p.Voices(context.Background(), true)
	if err != nil || source != "remote" || len(voices) != 1 {
		t.Fatalf("Voices after skew retry: source=%q n=%d err=%v", source, len(voices), err)
	}
	if attempts.Load() != 2 || len(gecs) != 2 || gecs[0] == gecs[1] {
		t.Fatalf("expected 1 retry with updated token, attempts=%d gecs=%q", attempts.Load(), gecs)
	}
}
