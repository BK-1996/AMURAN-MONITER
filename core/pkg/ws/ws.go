package ws

import (
	"bufio"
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

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

const (
	OpContinuation = 0x0
	OpText         = 0x1
	OpBinary       = 0x2
	OpClose        = 0x8
	OpPing         = 0x9
	OpPong         = 0xA
)

// Conn is a minimal, thread-safe RFC 6455 WebSocket connection using only Go stdlib.
type Conn struct {
	netConn     net.Conn
	br          *bufio.Reader
	isClient    bool
	writeMu     sync.Mutex
	closed      bool
	readTimeout time.Duration
}

func computeAcceptKey(key string) string {
	h := sha1.New()
	h.Write([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "expected websocket upgrade", http.StatusBadRequest)
		return nil, errors.New("not a websocket upgrade request")
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "missing Sec-WebSocket-Key", http.StatusBadRequest)
		return nil, errors.New("missing Sec-WebSocket-Key")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return nil, errors.New("http.Hijacker not supported")
	}
	nc, rw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	if tc, ok := nc.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}

	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + computeAcceptKey(key) + "\r\n\r\n"
	if _, err := nc.Write([]byte(resp)); err != nil {
		nc.Close()
		return nil, err
	}
	return &Conn{
		netConn:  nc,
		br:       rw.Reader,
		isClient: false,
	}, nil
}

func Dial(rawURL string) (*Conn, error) {
	return DialTimeout(rawURL, 8*time.Second)
}

func DialTimeout(rawURL string, timeout time.Duration) (*Conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		if u.Scheme == "wss" {
			host += ":443"
		} else {
			host += ":80"
		}
	}

	dialer := &net.Dialer{Timeout: timeout}
	var nc net.Conn
	if u.Scheme == "wss" {
		nc, err = tls.DialWithDialer(dialer, "tcp", host, &tls.Config{MinVersion: tls.VersionTLS12})
	} else {
		nc, err = dialer.Dial("tcp", host)
	}
	if err != nil {
		return nil, err
	}
	if tc, ok := nc.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}

	_ = nc.SetDeadline(time.Now().Add(timeout))
	keyBytes := make([]byte, 16)
	_, _ = rand.Read(keyBytes)
	key := base64.StdEncoding.EncodeToString(keyBytes)

	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		path, u.Host, key)
	if _, err := nc.Write([]byte(req)); err != nil {
		nc.Close()
		return nil, err
	}

	br := bufio.NewReader(nc)
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101") {
		nc.Close()
		if err == nil {
			err = fmt.Errorf("websocket handshake failed: %s", strings.TrimSpace(statusLine))
		}
		return nil, err
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			nc.Close()
			return nil, err
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	_ = nc.SetDeadline(time.Time{})

	return &Conn{
		netConn:  nc,
		br:       br,
		isClient: true,
	}, nil
}

func (c *Conn) RemoteAddr() net.Addr {
	if c == nil || c.netConn == nil {
		return nil
	}
	return c.netConn.RemoteAddr()
}

func (c *Conn) SetReadDeadline(t time.Time) error {
	if !t.IsZero() {
		d := time.Until(t)
		if d > 0 {
			c.readTimeout = d
		}
	} else {
		c.readTimeout = 0
	}
	return c.netConn.SetReadDeadline(t)
}

func (c *Conn) refreshReadDeadline() {
	if c.readTimeout > 0 {
		_ = c.netConn.SetReadDeadline(time.Now().Add(c.readTimeout))
	}
}

func (c *Conn) WritePing() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.writeFrameLocked(OpPing, []byte("ka"))
}

func (c *Conn) Close() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	_ = c.writeFrameLocked(OpClose, nil)
	return c.netConn.Close()
}

func (c *Conn) WriteText(data []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.writeFrameLocked(OpText, data)
}

func (c *Conn) writeFrameLocked(opcode byte, payload []byte) error {
	if c.closed && opcode != OpClose {
		return net.ErrClosed
	}
	var hdr []byte
	hdr = append(hdr, 0x80|opcode)

	n := len(payload)
	var maskBit byte
	if c.isClient {
		maskBit = 0x80
	}
	switch {
	case n <= 125:
		hdr = append(hdr, maskBit|byte(n))
	case n <= 65535:
		hdr = append(hdr, maskBit|126, byte(n>>8), byte(n))
	default:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n))
		hdr = append(hdr, maskBit|127)
		hdr = append(hdr, b[:]...)
	}

	var out []byte
	if c.isClient {
		var mask [4]byte
		_, _ = rand.Read(mask[:])
		out = make([]byte, len(hdr)+4+n)
		copy(out, hdr)
		copy(out[len(hdr):], mask[:])
		for i := 0; i < n; i++ {
			out[len(hdr)+4+i] = payload[i] ^ mask[i%4]
		}
	} else {
		out = make([]byte, len(hdr)+n)
		copy(out, hdr)
		copy(out[len(hdr):], payload)
	}
	_ = c.netConn.SetWriteDeadline(time.Now().Add(8 * time.Second))
	_, err := c.netConn.Write(out)
	_ = c.netConn.SetWriteDeadline(time.Time{})
	if err != nil {
		// Force close on partial write/timeout so frame boundaries never desynchronize
		c.closed = true
		_ = c.netConn.Close()
	}
	return err
}

func (c *Conn) ReadMessage() (byte, []byte, error) {
	var msg []byte
	var msgOp byte
	for {
		b1, err := c.br.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		b2, err := c.br.ReadByte()
		if err != nil {
			return 0, nil, err
		}
		fin := (b1 & 0x80) != 0
		op := b1 & 0x0F
		masked := (b2 & 0x80) != 0
		ln := uint64(b2 & 0x7F)
		if ln == 126 {
			var ext [2]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return 0, nil, err
			}
			ln = uint64(binary.BigEndian.Uint16(ext[:]))
		} else if ln == 127 {
			var ext [8]byte
			if _, err := io.ReadFull(c.br, ext[:]); err != nil {
				return 0, nil, err
			}
			ln = binary.BigEndian.Uint64(ext[:])
		}
		if ln > 32*1024*1024 {
			return 0, nil, errors.New("websocket frame too large")
		}

		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(c.br, mask[:]); err != nil {
				return 0, nil, err
			}
		}

		payload := make([]byte, ln)
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return 0, nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= mask[i%4]
			}
		}

		switch op {
		case OpClose:
			return OpClose, nil, io.EOF
		case OpPing:
			c.refreshReadDeadline()
			c.writeMu.Lock()
			_ = c.writeFrameLocked(OpPong, payload)
			c.writeMu.Unlock()
			continue
		case OpPong:
			c.refreshReadDeadline()
			continue
		case OpText, OpBinary:
			c.refreshReadDeadline()
			msgOp = op
			msg = append(msg, payload...)
		case OpContinuation:
			c.refreshReadDeadline()
			msg = append(msg, payload...)
		}
		if fin {
			return msgOp, msg, nil
		}
	}
}
