package enterprise

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"sync"
	"time"
)

type ControlLinkConfig struct {
	Endpoint       string
	ConnectTimeout time.Duration
	Heartbeat      time.Duration
	ReconnectBase  time.Duration
	ReconnectMax   time.Duration

	TokenManager *TokenManager
	Dispatcher   func(ControlMessage)

	OnConnected    func(endpoint string, now time.Time)
	OnDisconnected func(err error, now time.Time)
	OnHeartbeat    func(now time.Time)
	OnAuthError    func(err error, now time.Time)
}

type ControlLink struct {
	cfg ControlLinkConfig

	mu        sync.Mutex
	conn      *wsClientConn
	retries   int
	connected bool
}

func NewControlLink(cfg ControlLinkConfig) *ControlLink {
	if cfg.ConnectTimeout <= 0 {
		cfg.ConnectTimeout = 5 * time.Second
	}
	if cfg.Heartbeat <= 0 {
		cfg.Heartbeat = 30 * time.Second
	}
	if cfg.ReconnectBase <= 0 {
		cfg.ReconnectBase = 1 * time.Second
	}
	if cfg.ReconnectMax <= 0 {
		cfg.ReconnectMax = 30 * time.Second
	}
	if cfg.ReconnectMax < cfg.ReconnectBase {
		cfg.ReconnectMax = cfg.ReconnectBase
	}
	return &ControlLink{cfg: cfg}
}

func (l *ControlLink) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			l.close()
			return
		default:
		}

		token, err := l.accessToken(ctx)
		if err != nil {
			if l.cfg.OnAuthError != nil {
				l.cfg.OnAuthError(err, time.Now())
			}
			if !sleepCtx(ctx, l.nextBackoff()) {
				return
			}
			continue
		}

		conn, err := dialWS(ctx, l.cfg.Endpoint, token, l.cfg.ConnectTimeout)
		if err != nil {
			if l.cfg.OnDisconnected != nil {
				l.cfg.OnDisconnected(err, time.Now())
			}
			if !sleepCtx(ctx, l.nextBackoff()) {
				return
			}
			continue
		}

		l.setConnected(conn)
		if l.cfg.OnConnected != nil {
			l.cfg.OnConnected(l.cfg.Endpoint, time.Now())
		}

		err = l.serveConnection(ctx, conn, token)
		l.setDisconnected()
		_ = conn.Close()
		if err != nil && !errors.Is(err, context.Canceled) && l.cfg.OnDisconnected != nil {
			l.cfg.OnDisconnected(err, time.Now())
		}
		if !sleepCtx(ctx, l.nextBackoff()) {
			return
		}
	}
}

func (l *ControlLink) close() {
	l.mu.Lock()
	conn := l.conn
	l.conn = nil
	l.connected = false
	l.mu.Unlock()
	if conn != nil {
		_ = conn.WriteClose(nil)
		_ = conn.Close()
	}
}

func (l *ControlLink) Send(msg ControlMessage) error {
	if strings.TrimSpace(msg.Type) == "" {
		return errors.New("enterprise control message type is required")
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	l.mu.Lock()
	conn := l.conn
	connected := l.connected
	l.mu.Unlock()
	if !connected || conn == nil {
		return errors.New("enterprise control link is not connected")
	}
	return conn.WriteText(raw)
}

func (l *ControlLink) setConnected(conn *wsClientConn) {
	l.mu.Lock()
	l.conn = conn
	l.connected = true
	l.retries = 0
	l.mu.Unlock()
}

func (l *ControlLink) setDisconnected() {
	l.mu.Lock()
	l.connected = false
	l.conn = nil
	l.mu.Unlock()
}

func (l *ControlLink) nextBackoff() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.retries++
	pow := 1 << minInt(l.retries, 10)
	d := time.Duration(pow) * l.cfg.ReconnectBase
	if d > l.cfg.ReconnectMax {
		d = l.cfg.ReconnectMax
	}
	jitter := time.Duration(rand.Int63n(int64(maxDuration(d/4, 100*time.Millisecond))))
	return d + jitter
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (l *ControlLink) accessToken(ctx context.Context) (string, error) {
	if l.cfg.TokenManager == nil {
		return "", errors.New("enterprise token manager is nil")
	}
	token, err := l.cfg.TokenManager.AccessToken(ctx)
	if err == nil {
		return token, nil
	}
	if errors.Is(err, ErrRefreshTokenMissing) || errors.Is(err, ErrRefreshEndpointNotSet) {
		return "", err
	}
	return "", err
}

func (l *ControlLink) serveConnection(ctx context.Context, conn *wsClientConn, accessToken string) error {
	heartbeatTicker := time.NewTicker(l.cfg.Heartbeat)
	defer heartbeatTicker.Stop()

	readErr := make(chan error, 1)
	go func() {
		for {
			frame, err := conn.ReadFrame()
			if err != nil {
				readErr <- err
				return
			}
			switch frame.opcode {
			case opcodeText:
				var msg ControlMessage
				if err := json.Unmarshal(frame.payload, &msg); err != nil {
					continue
				}
				if msg.Type == "" {
					continue
				}
				if l.cfg.Dispatcher != nil {
					l.cfg.Dispatcher(msg)
				}
			case opcodePing:
				_ = conn.WritePong(frame.payload)
			case opcodePong:
				if l.cfg.OnHeartbeat != nil {
					l.cfg.OnHeartbeat(time.Now())
				}
			case opcodeClose:
				readErr <- errors.New("websocket close frame received")
				return
			default:
				// Ignore unknown opcodes.
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readErr:
			return err
		case <-heartbeatTicker.C:
			if l.cfg.TokenManager != nil {
				nextToken, err := l.cfg.TokenManager.AccessToken(ctx)
				if err != nil {
					return err
				}
				if strings.TrimSpace(nextToken) != strings.TrimSpace(accessToken) {
					return errors.New("enterprise access token rotated, reconnect required")
				}
			}
			if err := conn.WritePing([]byte("hb")); err != nil {
				return err
			}
			if l.cfg.OnHeartbeat != nil {
				l.cfg.OnHeartbeat(time.Now())
			}
		}
	}
}
