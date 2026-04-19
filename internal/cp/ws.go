package cp

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"strings"
)

type wsOpcode byte

const (
	wsOpcodeText  wsOpcode = 0x1
	wsOpcodeClose wsOpcode = 0x8
	wsOpcodePing  wsOpcode = 0x9
	wsOpcodePong  wsOpcode = 0xA
)

type wsFrame struct {
	opcode  wsOpcode
	payload []byte
}

type wsServerConn struct {
	conn net.Conn
	br   *bufio.Reader
	bw   *bufio.Writer

	closed  bool
	writeMu syncCompatMutex
}

type syncCompatMutex struct{ ch chan struct{} }

func newSyncCompatMutex() syncCompatMutex {
	ch := make(chan struct{}, 1)
	ch <- struct{}{}
	return syncCompatMutex{ch: ch}
}

func (m *syncCompatMutex) Lock()   { <-m.ch }
func (m *syncCompatMutex) Unlock() { m.ch <- struct{}{} }

func upgradeWS(w http.ResponseWriter, r *http.Request) (*wsServerConn, error) {
	if !headerHasToken(r.Header, "Connection", "upgrade") {
		return nil, errors.New("websocket connection header missing upgrade token")
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return nil, errors.New("websocket upgrade header is required")
	}
	if strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")) != "13" {
		return nil, errors.New("unsupported websocket version")
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return nil, errors.New("missing websocket key")
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		return nil, errors.New("http server does not support websocket hijack")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, err
	}
	accept := wsAcceptValue(key)
	response := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := rw.WriteString(response); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	ws := &wsServerConn{conn: conn, br: rw.Reader, bw: rw.Writer, writeMu: newSyncCompatMutex()}
	return ws, nil
}

func headerHasToken(header http.Header, key, want string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	for _, raw := range header.Values(key) {
		for _, token := range strings.Split(raw, ",") {
			if strings.ToLower(strings.TrimSpace(token)) == want {
				return true
			}
		}
	}
	return false
}

func wsAcceptValue(secKey string) string {
	sum := sha1.Sum([]byte(secKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func (c *wsServerConn) Close() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	return c.conn.Close()
}

func (c *wsServerConn) WriteText(payload []byte) error  { return c.writeFrame(wsOpcodeText, payload) }
func (c *wsServerConn) WritePong(payload []byte) error  { return c.writeFrame(wsOpcodePong, payload) }
func (c *wsServerConn) WritePing(payload []byte) error  { return c.writeFrame(wsOpcodePing, payload) }
func (c *wsServerConn) WriteClose(payload []byte) error { return c.writeFrame(wsOpcodeClose, payload) }

func (c *wsServerConn) writeFrame(op wsOpcode, payload []byte) error {
	if len(payload) > math.MaxInt32 {
		return errors.New("websocket payload too large")
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return io.ErrClosedPipe
	}
	header := make([]byte, 2, 10)
	header[0] = 0x80 | byte(op)
	n := len(payload)
	switch {
	case n <= 125:
		header[1] = byte(n)
	case n <= 65535:
		header[1] = 126
		header = append(header, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(n))
	default:
		header[1] = 127
		header = append(header, make([]byte, 8)...)
		binary.BigEndian.PutUint64(header[len(header)-8:], uint64(n))
	}
	if _, err := c.bw.Write(header); err != nil {
		return err
	}
	if n > 0 {
		if _, err := c.bw.Write(payload); err != nil {
			return err
		}
	}
	return c.bw.Flush()
}

func (c *wsServerConn) ReadFrame() (wsFrame, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(c.br, header); err != nil {
		return wsFrame{}, err
	}
	if header[0]&0x80 == 0 {
		return wsFrame{}, errors.New("fragmented websocket frames are not supported")
	}
	op := wsOpcode(header[0] & 0x0F)
	masked := header[1]&0x80 != 0
	lengthCode := int(header[1] & 0x7F)
	payloadLen := 0
	switch lengthCode {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return wsFrame{}, err
		}
		payloadLen = int(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return wsFrame{}, err
		}
		n := binary.BigEndian.Uint64(ext[:])
		if n > math.MaxInt32 {
			return wsFrame{}, errors.New("websocket frame too large")
		}
		payloadLen = int(n)
	default:
		payloadLen = lengthCode
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
			return wsFrame{}, err
		}
	}
	payload := make([]byte, payloadLen)
	if payloadLen > 0 {
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return wsFrame{}, err
		}
	}
	if masked {
		for i := 0; i < len(payload); i++ {
			payload[i] ^= maskKey[i%4]
		}
	}
	return wsFrame{opcode: op, payload: payload}, nil
}
