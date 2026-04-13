package enterprise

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
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

type wsOpcode byte

const (
	opcodeText  wsOpcode = 0x1
	opcodeClose wsOpcode = 0x8
	opcodePing  wsOpcode = 0x9
	opcodePong  wsOpcode = 0xA
)

type wsFrame struct {
	opcode  wsOpcode
	payload []byte
}

type wsClientConn struct {
	conn net.Conn
	br   *bufio.Reader

	writeMu sync.Mutex
	closed  bool
}

func dialWS(ctx context.Context, endpoint, accessToken string, timeout time.Duration) (*wsClientConn, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return nil, fmt.Errorf("parse websocket endpoint: %w", err)
	}
	if u.Scheme != "ws" && u.Scheme != "wss" {
		return nil, fmt.Errorf("unsupported websocket scheme %q", u.Scheme)
	}

	hostPort := u.Host
	if !strings.Contains(hostPort, ":") {
		if u.Scheme == "wss" {
			hostPort += ":443"
		} else {
			hostPort += ":80"
		}
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	dialer := &net.Dialer{Timeout: timeout}
	var conn net.Conn
	if u.Scheme == "wss" {
		hostname := u.Hostname()
		tlsCfg := &tls.Config{
			MinVersion: tls.VersionTLS13,
			ServerName: hostname,
		}
		conn, err = tls.DialWithDialer(dialer, "tcp", hostPort, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", hostPort)
	}
	if err != nil {
		return nil, err
	}

	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		_ = conn.Close()
		return nil, err
	}

	secKeyRaw := make([]byte, 16)
	if _, err := rand.Read(secKeyRaw); err != nil {
		_ = conn.Close()
		return nil, err
	}
	secKey := base64.StdEncoding.EncodeToString(secKeyRaw)

	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	request := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n", path, u.Host, secKey)
	if token := strings.TrimSpace(accessToken); token != "" {
		request += fmt.Sprintf("Authorization: Bearer %s\r\n", token)
	}
	request += "\r\n"
	if _, err := io.WriteString(conn, request); err != nil {
		_ = conn.Close()
		return nil, err
	}

	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("read websocket handshake response: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		return nil, fmt.Errorf("websocket handshake failed: status=%d", resp.StatusCode)
	}
	acceptWant := wsAccept(secKey)
	acceptGot := strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept"))
	if acceptWant != acceptGot {
		_ = conn.Close()
		return nil, errors.New("websocket handshake invalid Sec-WebSocket-Accept")
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &wsClientConn{conn: conn, br: br}, nil
}

func wsAccept(secKey string) string {
	h := sha1.Sum([]byte(secKey + wsGUID))
	return base64.StdEncoding.EncodeToString(h[:])
}

func (c *wsClientConn) Close() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	return c.conn.Close()
}

func (c *wsClientConn) WriteText(payload []byte) error {
	return c.writeFrame(opcodeText, payload)
}

func (c *wsClientConn) WritePing(payload []byte) error {
	return c.writeFrame(opcodePing, payload)
}

func (c *wsClientConn) WritePong(payload []byte) error {
	return c.writeFrame(opcodePong, payload)
}

func (c *wsClientConn) WriteClose(payload []byte) error {
	return c.writeFrame(opcodeClose, payload)
}

func (c *wsClientConn) writeFrame(op wsOpcode, payload []byte) error {
	if len(payload) > math.MaxInt32 {
		return errors.New("websocket payload too large")
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return io.ErrClosedPipe
	}

	header := make([]byte, 2, 14)
	header[0] = 0x80 | byte(op)
	maskBit := byte(0x80)
	n := len(payload)
	switch {
	case n <= 125:
		header[1] = maskBit | byte(n)
	case n <= 65535:
		header[1] = maskBit | 126
		header = append(header, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(n))
	default:
		header[1] = maskBit | 127
		header = append(header, make([]byte, 8)...)
		binary.BigEndian.PutUint64(header[len(header)-8:], uint64(n))
	}

	maskKey := make([]byte, 4)
	if _, err := rand.Read(maskKey); err != nil {
		return err
	}
	header = append(header, maskKey...)
	masked := make([]byte, n)
	for i := 0; i < n; i++ {
		masked[i] = payload[i] ^ maskKey[i%4]
	}

	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	_, err := c.conn.Write(masked)
	return err
}

func (c *wsClientConn) ReadFrame() (wsFrame, error) {
	header := make([]byte, 2)
	if _, err := io.ReadFull(c.br, header); err != nil {
		return wsFrame{}, err
	}
	fin := header[0]&0x80 != 0
	if !fin {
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
	if payloadLen < 0 {
		return wsFrame{}, errors.New("invalid websocket payload length")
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
		for i := 0; i < payloadLen; i++ {
			payload[i] ^= maskKey[i%4]
		}
	}
	return wsFrame{opcode: op, payload: payload}, nil
}
