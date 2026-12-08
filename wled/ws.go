package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
)

// Minimal WebSocket endpoint compatible with WLED's /ws protocol: on connect
// the server sends {"state":..,"info":..}, and text messages are applied as
// state patches. Both the WLED mobile app and the web UI rely on it to decide
// whether a device is online.

const wsMagicGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

const (
	wsOpText   = 0x1
	wsOpBinary = 0x2
	wsOpClose  = 0x8
	wsOpPing   = 0x9
	wsOpPong   = 0xA
)

type wsClient struct {
	conn net.Conn
	r    *bufio.Reader
	app  *App
}

func (s *server) websocket(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "expected websocket", http.StatusBadRequest)
		return
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		http.Error(w, "missing websocket key", http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "websocket unsupported", http.StatusInternalServerError)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()

	sum := sha1.Sum([]byte(key + wsMagicGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	_, _ = conn.Write([]byte(
		"HTTP/1.1 101 Switching Protocols\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"))

	c := &wsClient{conn: conn, r: rw.Reader, app: s.app}
	s.app.wsAdd()
	defer s.app.wsRemove()
	c.sendSnapshot()

	for {
		op, payload, err := readWSFrame(c.r)
		if err != nil {
			return
		}
		switch op {
		case wsOpClose:
			_ = writeWSFrame(c.conn, wsOpClose, payload)
			return
		case wsOpPing:
			_ = writeWSFrame(c.conn, wsOpPong, payload)
		case wsOpText:
			if !c.handleText(payload) {
				return
			}
		}
	}
}

func (c *wsClient) sendSnapshot() {
	c.app.mu.Lock()
	st := c.app.state.Clone(c.app.cfg.LEDCount)
	c.app.mu.Unlock()
	data, err := json.Marshal(map[string]any{
		"state": st,
		"info":  c.app.Info(),
	})
	if err != nil {
		return
	}
	_ = writeWSFrame(c.conn, wsOpText, data)
}

func (c *wsClient) sendSuccess() {
	_ = writeWSFrame(c.conn, wsOpText, []byte(`{"success":true}`))
}

// handleText applies one client command. It returns false when the connection
// should be closed.
func (c *wsClient) handleText(payload []byte) bool {
	if string(payload) == "p" {
		// WLED's application-level heartbeat.
		if err := writeWSFrame(c.conn, wsOpText, []byte("pong")); err != nil {
			return false
		}
		return true
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(payload, &raw); err != nil {
		return true
	}
	if v, ok := raw["v"]; ok && len(raw) == 1 {
		var verbose bool
		if json.Unmarshal(v, &verbose) == nil && verbose {
			c.sendSnapshot()
		}
		return true
	}
	if _, ok := raw["lv"]; ok {
		// Live LED streaming is not implemented; acknowledge the command so
		// the client keeps the socket open.
		c.sendSuccess()
		return true
	}
	var p StatePatch
	if err := json.Unmarshal(payload, &p); err != nil {
		return true
	}
	c.app.ApplyPatch(p)
	c.sendSuccess()
	c.sendSnapshot()
	return true
}

func readWSFrame(r *bufio.Reader) (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	fin := h[0]&0x80 != 0
	op := h[0] & 0x0f
	masked := h[1]&0x80 != 0
	n := int64(h[1] & 0x7f)
	switch n {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		n = int64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		n = int64(binary.BigEndian.Uint64(ext[:]))
	}
	if n < 0 || n > 1<<20 {
		return 0, nil, errors.New("ws: frame too large")
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i&3]
		}
	}
	if !fin && op == 0 {
		return 0, nil, errors.New("ws: fragmented messages unsupported")
	}
	return op, payload, nil
}

func writeWSFrame(w io.Writer, op byte, payload []byte) error {
	var hdr [10]byte
	hdr[0] = 0x80 | op
	n := len(payload)
	var hl int
	switch {
	case n < 126:
		hdr[1] = byte(n)
		hl = 2
	case n <= 0xffff:
		hdr[1] = 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(n))
		hl = 4
	default:
		hdr[1] = 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(n))
		hl = 10
	}
	if _, err := w.Write(hdr[:hl]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}
