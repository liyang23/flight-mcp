// 本文件是**极简 WebSocket 客户端**（RFC 6455），只够与 Chrome DevTools 协议对话。
//
// 为什么自己写：本服务的依赖只有 jsonschema-go 与 MCP SDK，模块缓存里没有任何
// WebSocket 库（gorilla / nhooyr / x/net 都没有），而 CDP 的命令通道只走 WebSocket。
// 这里只实现 CDP 需要的那部分：文本帧、掩码、分片续帧、ping/pong。
//
// 只连回环地址（C-9）：调用方给的地址必须落在 127.0.0.1 / ::1 上。
package cdp

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// wsGUID 是 RFC 6455 规定的手势串。
const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// WebSocket 帧类型。
const (
	opContinuation = 0x0
	opText         = 0x1
	opBinary       = 0x2
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xA
)

// wsConn 是一条 WebSocket 连接。
type wsConn struct {
	conn net.Conn
	br   *bufio.Reader
}

// wsDial 连到 ws://host/path。
//
// 只允许回环地址：非回环的主机名 / IP 一律拒绝（C-9：CDP 端点不暴露到局域网）。
func wsDial(ctx context.Context, rawURL string) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("CDP 地址不合法：%w", err)
	}
	if u.Scheme != "ws" {
		return nil, fmt.Errorf("只支持 ws:// 的 CDP 地址，实际 = %q", u.Scheme)
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		host += ":80"
	}
	if err := requireLoopback(host); err != nil {
		return nil, err
	}
	path := u.RequestURI()
	if path == "" {
		path = "/"
	}

	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("连 CDP 失败：%w", err)
	}
	keyRaw := make([]byte, 16)
	if _, err := rand.Read(keyRaw); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("生成握手密钥失败：%w", err)
	}
	key := base64.StdEncoding.EncodeToString(keyRaw)
	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + host + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("写 CDP 握手失败：%w", err)
	}
	br := bufio.NewReader(conn)
	httpReq, err := http.NewRequest(http.MethodGet, "http://"+host+path, nil)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	resp, err := http.ReadResponse(br, httpReq)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("读 CDP 握手响应失败：%w", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		return nil, fmt.Errorf("CDP 握手失败：HTTP %d", resp.StatusCode)
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	if want, got := base64.StdEncoding.EncodeToString(sum[:]), resp.Header.Get("Sec-WebSocket-Accept"); want != got {
		_ = conn.Close()
		return nil, errors.New("CDP 握手校验失败")
	}
	return &wsConn{conn: conn, br: br}, nil
}

// requireLoopback 断言地址落在回环段（C-9）。
func requireLoopback(host string) error {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	if name == "localhost" {
		return nil
	}
	ip := net.ParseIP(name)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("CDP 端点只允许回环地址（C-9），实际 = %q", host)
	}
	return nil
}

// writeFrame 写一帧（客户端帧必须掩码）。
func (c *wsConn) writeFrame(opcode byte, payload []byte) error {
	head := []byte{0x80 | opcode}
	n := len(payload)
	switch {
	case n < 126:
		head = append(head, 0x80|byte(n))
	case n <= 0xffff:
		head = append(head, 0x80|126, byte(n>>8), byte(n))
	default:
		head = append(head, 0x80|127)
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(n))
		head = append(head, buf[:]...)
	}
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return fmt.Errorf("生成掩码失败：%w", err)
	}
	head = append(head, mask[:]...)
	masked := make([]byte, n)
	for i := range payload {
		masked[i] = payload[i] ^ mask[i%4]
	}
	if _, err := c.conn.Write(append(head, masked...)); err != nil {
		return fmt.Errorf("写 WebSocket 帧失败：%w", err)
	}
	return nil
}

// readMessage 读一条完整消息（处理分片续帧与 ping/pong）。
func (c *wsConn) readMessage() ([]byte, error) {
	var msg []byte
	for {
		fin, opcode, payload, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch opcode {
		case opText, opContinuation:
			msg = append(msg, payload...)
			if fin {
				return msg, nil
			}
		case opBinary:
			return nil, errors.New("CDP 不该发二进制帧")
		case opClose:
			return nil, io.EOF
		case opPing:
			if err := c.writeFrame(opPong, payload); err != nil {
				return nil, err
			}
		case opPong:
			// 忽略。
		default:
			return nil, fmt.Errorf("未知的 WebSocket 帧类型 %d", opcode)
		}
	}
}

// readFrame 读一帧。
func (c *wsConn) readFrame() (bool, byte, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(c.br, head[:]); err != nil {
		return false, 0, nil, err
	}
	fin := head[0]&0x80 != 0
	opcode := head[0] & 0x0f
	masked := head[1]&0x80 != 0
	length := uint64(head[1] & 0x7f)
	switch length {
	case 126:
		var buf [2]byte
		if _, err := io.ReadFull(c.br, buf[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(buf[:]))
	case 127:
		var buf [8]byte
		if _, err := io.ReadFull(c.br, buf[:]); err != nil {
			return false, 0, nil, err
		}
		length = binary.BigEndian.Uint64(buf[:])
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
			return false, 0, nil, err
		}
	}
	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return false, 0, nil, err
		}
	}
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return fin, opcode, payload, nil
}

// setDeadline 把连接的读写截止时间对齐到 ctx 的截止时间（没有则不设）。
func (c *wsConn) setDeadline(ctx context.Context) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.conn.SetDeadline(deadline)
		return
	}
	_ = c.conn.SetDeadline(time.Time{})
}

// close 关掉连接。
func (c *wsConn) close() error {
	return c.conn.Close()
}
