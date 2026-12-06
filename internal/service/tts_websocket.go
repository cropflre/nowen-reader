package service

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ============================================================
// 最小 RFC 6455 WebSocket 客户端（仅标准库）
//
// Edge 朗读端点只需要：握手（可读取失败响应头以校正时钟）、
// 发送掩码文本帧、接收文本/二进制消息（含分片重组）、响应 ping、处理关闭帧。
// ============================================================

const (
	wsOpContinuation byte = 0x0
	wsOpText         byte = 0x1
	wsOpBinary       byte = 0x2
	wsOpClose        byte = 0x8
	wsOpPing         byte = 0x9
	wsOpPong         byte = 0xA

	wsAcceptGUID         = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsDefaultMaxMessage  = 32 << 20
	wsMaxControlFrameLen = 125
)

// wsHandshakeError 握手未得到 101 时返回，保留响应头（Edge 403 时用 Date 校正时钟）。
type wsHandshakeError struct {
	StatusCode int
	Header     http.Header
	Body       string
}

func (e *wsHandshakeError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("websocket handshake failed: HTTP %d: %s", e.StatusCode, e.Body)
	}
	return fmt.Sprintf("websocket handshake failed: HTTP %d", e.StatusCode)
}

// wsCloseError 对端发送了关闭帧。
type wsCloseError struct {
	Code   int
	Reason string
}

func (e *wsCloseError) Error() string {
	return fmt.Sprintf("websocket closed by peer: %d %s", e.Code, e.Reason)
}

type wsConn struct {
	conn       net.Conn
	br         *bufio.Reader
	mask       bool // 客户端必须掩码；测试用服务端不掩码
	maxMessage int64
	writeMu    sync.Mutex
	stopCtx    func() bool
}

func wsAcceptKey(key string) string {
	sum := sha1.Sum([]byte(key + wsAcceptGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func headerHasToken(h http.Header, name, token string) bool {
	for _, value := range h.Values(name) {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

// dialWebSocket 建立 ws:// 或 wss:// 连接。ctx 的截止时间同时约束握手与后续读写。
func dialWebSocket(ctx context.Context, rawURL string, header http.Header) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid websocket url: %w", err)
	}
	var useTLS bool
	switch u.Scheme {
	case "wss":
		useTLS = true
	case "ws":
	default:
		return nil, fmt.Errorf("unsupported websocket scheme %q", u.Scheme)
	}
	hostPort := u.Host
	if u.Port() == "" {
		if useTLS {
			hostPort = net.JoinHostPort(u.Hostname(), "443")
		} else {
			hostPort = net.JoinHostPort(u.Hostname(), "80")
		}
	}

	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	raw, err := dialer.DialContext(ctx, "tcp", hostPort)
	if err != nil {
		return nil, err
	}
	conn := raw
	if useTLS {
		tlsConn := tls.Client(raw, &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			raw.Close()
			return nil, err
		}
		conn = tlsConn
	}

	// 截止时间与取消：ctx 结束时立即打断阻塞中的读写。
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })

	fail := func(err error) (*wsConn, error) {
		stop()
		conn.Close()
		return nil, err
	}

	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return fail(err)
	}
	key := base64.StdEncoding.EncodeToString(nonce[:])

	var req strings.Builder
	req.WriteString("GET " + u.RequestURI() + " HTTP/1.1\r\n")
	req.WriteString("Host: " + u.Host + "\r\n")
	req.WriteString("Upgrade: websocket\r\nConnection: Upgrade\r\n")
	req.WriteString("Sec-WebSocket-Key: " + key + "\r\n")
	req.WriteString("Sec-WebSocket-Version: 13\r\n")
	for name, values := range header {
		for _, value := range values {
			if strings.ContainsAny(name+value, "\r\n") {
				return fail(fmt.Errorf("invalid websocket header %q", name))
			}
			req.WriteString(name + ": " + value + "\r\n")
		}
	}
	req.WriteString("\r\n")
	if _, err := io.WriteString(conn, req.String()); err != nil {
		return fail(err)
	}

	br := bufio.NewReaderSize(conn, 64<<10)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet, URL: u})
	if err != nil {
		return fail(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		return fail(&wsHandshakeError{StatusCode: resp.StatusCode, Header: resp.Header, Body: strings.TrimSpace(string(body))})
	}
	if !headerHasToken(resp.Header, "Upgrade", "websocket") || !headerHasToken(resp.Header, "Connection", "upgrade") {
		return fail(errors.New("websocket handshake: missing upgrade headers"))
	}
	if resp.Header.Get("Sec-WebSocket-Accept") != wsAcceptKey(key) {
		return fail(errors.New("websocket handshake: bad Sec-WebSocket-Accept"))
	}
	return &wsConn{conn: conn, br: br, mask: true, maxMessage: wsDefaultMaxMessage, stopCtx: stop}, nil
}

// writeWSFrame 写入单个完整帧（FIN=1）。
func writeWSFrame(w io.Writer, opcode byte, payload []byte, mask bool) error {
	n := len(payload)
	frame := make([]byte, 0, 14+n)
	frame = append(frame, 0x80|opcode)
	var maskBit byte
	if mask {
		maskBit = 0x80
	}
	switch {
	case n <= 125:
		frame = append(frame, maskBit|byte(n))
	case n <= 0xFFFF:
		frame = append(frame, maskBit|126, byte(n>>8), byte(n))
	default:
		frame = append(frame, maskBit|127)
		frame = binary.BigEndian.AppendUint64(frame, uint64(n))
	}
	if mask {
		var key [4]byte
		if _, err := rand.Read(key[:]); err != nil {
			return err
		}
		frame = append(frame, key[:]...)
		start := len(frame)
		frame = append(frame, payload...)
		for i := range payload {
			frame[start+i] ^= key[i%4]
		}
	} else {
		frame = append(frame, payload...)
	}
	_, err := w.Write(frame)
	return err
}

type wsFrame struct {
	fin     bool
	opcode  byte
	payload []byte
}

func readWSFrame(r io.Reader, maxPayload int64) (wsFrame, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return wsFrame{}, err
	}
	f := wsFrame{fin: head[0]&0x80 != 0, opcode: head[0] & 0x0F}
	if head[0]&0x70 != 0 {
		return wsFrame{}, errors.New("websocket: unexpected RSV bits (no extension negotiated)")
	}
	masked := head[1]&0x80 != 0
	length := int64(head[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return wsFrame{}, err
		}
		length = int64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return wsFrame{}, err
		}
		v := binary.BigEndian.Uint64(ext[:])
		if v > 1<<62 {
			return wsFrame{}, errors.New("websocket: frame too large")
		}
		length = int64(v)
	}
	if f.opcode >= 0x8 && (!f.fin || length > wsMaxControlFrameLen) {
		return wsFrame{}, errors.New("websocket: invalid control frame")
	}
	if length > maxPayload {
		return wsFrame{}, fmt.Errorf("websocket: frame of %d bytes exceeds limit", length)
	}
	var key [4]byte
	if masked {
		if _, err := io.ReadFull(r, key[:]); err != nil {
			return wsFrame{}, err
		}
	}
	f.payload = make([]byte, length)
	if _, err := io.ReadFull(r, f.payload); err != nil {
		return wsFrame{}, err
	}
	if masked {
		for i := range f.payload {
			f.payload[i] ^= key[i%4]
		}
	}
	return f, nil
}

func (c *wsConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return writeWSFrame(c.conn, opcode, payload, c.mask)
}

// WriteText 发送文本消息。
func (c *wsConn) WriteText(text string) error {
	return c.writeFrame(wsOpText, []byte(text))
}

// ReadMessage 读取一条完整的数据消息（自动重组分片、回复 ping、处理关闭帧）。
func (c *wsConn) ReadMessage() (byte, []byte, error) {
	var opcode byte
	var buf []byte
	inMessage := false
	for {
		f, err := readWSFrame(c.br, c.maxMessage)
		if err != nil {
			return 0, nil, err
		}
		switch f.opcode {
		case wsOpPing:
			if err := c.writeFrame(wsOpPong, f.payload); err != nil {
				return 0, nil, err
			}
		case wsOpPong:
		case wsOpClose:
			closeErr := &wsCloseError{Code: 1005}
			if len(f.payload) >= 2 {
				closeErr.Code = int(binary.BigEndian.Uint16(f.payload[:2]))
				closeErr.Reason = string(f.payload[2:])
			}
			_ = c.writeFrame(wsOpClose, f.payload)
			return 0, nil, closeErr
		case wsOpText, wsOpBinary:
			if inMessage {
				return 0, nil, errors.New("websocket: new message before previous one finished")
			}
			opcode, buf, inMessage = f.opcode, f.payload, !f.fin
			if f.fin {
				return opcode, buf, nil
			}
		case wsOpContinuation:
			if !inMessage {
				return 0, nil, errors.New("websocket: unexpected continuation frame")
			}
			if int64(len(buf)+len(f.payload)) > c.maxMessage {
				return 0, nil, errors.New("websocket: message too large")
			}
			buf = append(buf, f.payload...)
			if f.fin {
				return opcode, buf, nil
			}
		default:
			return 0, nil, fmt.Errorf("websocket: unknown opcode %d", f.opcode)
		}
	}
}

// Close 尽力发送关闭帧后断开连接。
func (c *wsConn) Close() error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(time.Second))
	_ = c.writeFrame(wsOpClose, []byte{0x03, 0xE8}) // 1000 正常关闭
	if c.stopCtx != nil {
		c.stopCtx()
	}
	return c.conn.Close()
}
