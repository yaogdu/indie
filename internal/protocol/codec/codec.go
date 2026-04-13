package codec

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"sync"

	"indie/internal/protocol/frame"
)

type Codec interface {
	Name() string
	ReadPayload(r *bufio.Reader) ([]byte, error)
	WritePayload(w *bufio.Writer, payload []byte) error
}

type streamMode int

const (
	modeUnknown streamMode = iota
	modeLSP
	modeJSONL
)

type openAICompatibleCodec struct {
	mu   sync.RWMutex
	mode streamMode
}

func (openAICompatibleCodec) Name() string { return "openai_compatible" }

func (c *openAICompatibleCodec) ReadPayload(r *bufio.Reader) ([]byte, error) {
	switch c.getMode() {
	case modeLSP:
		return frame.ReadPayload(r)
	case modeJSONL:
		return readJSONLine(r)
	default:
		return c.readAuto(r)
	}
}

func (c *openAICompatibleCodec) WritePayload(w *bufio.Writer, payload []byte) error {
	if c.getMode() == modeJSONL {
		if _, err := w.Write(payload); err != nil {
			return err
		}
		if len(payload) == 0 || payload[len(payload)-1] != '\n' {
			if err := w.WriteByte('\n'); err != nil {
				return err
			}
		}
		return nil
	}
	return frame.WritePayload(w, payload)
}

type claudeCodeCodec struct{}

func (claudeCodeCodec) Name() string { return "claude_code" }

func (claudeCodeCodec) ReadPayload(r *bufio.Reader) ([]byte, error) {
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		line = []byte(strings.TrimSpace(string(line)))
		if len(line) == 0 {
			continue
		}
		return line, nil
	}
}

func (claudeCodeCodec) WritePayload(w *bufio.Writer, payload []byte) error {
	if _, err := w.Write(payload); err != nil {
		return err
	}
	if len(payload) == 0 || payload[len(payload)-1] != '\n' {
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
	}
	return nil
}

func New(name string) (Codec, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto", "mixed", "openai", "openai_compatible":
		return &openAICompatibleCodec{}, nil
	case "claude", "claude_code":
		return claudeCodeCodec{}, nil
	default:
		return nil, fmt.Errorf("unsupported protocol %q", name)
	}
}

func (c *openAICompatibleCodec) getMode() streamMode {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.mode
}

func (c *openAICompatibleCodec) setMode(m streamMode) {
	c.mu.Lock()
	c.mode = m
	c.mu.Unlock()
}

func (c *openAICompatibleCodec) readAuto(r *bufio.Reader) ([]byte, error) {
	for {
		b, err := r.Peek(1)
		if err != nil {
			return nil, err
		}
		if len(b) == 0 {
			return nil, io.EOF
		}
		switch b[0] {
		case ' ', '\t', '\r', '\n':
			if _, err := r.ReadByte(); err != nil {
				return nil, err
			}
			continue
		case '{', '[':
			c.setMode(modeJSONL)
			return readJSONLine(r)
		default:
			c.setMode(modeLSP)
			return frame.ReadPayload(r)
		}
	}
}

func readJSONLine(r *bufio.Reader) ([]byte, error) {
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				trimmed := strings.TrimSpace(string(line))
				if trimmed == "" {
					return nil, io.EOF
				}
				return []byte(trimmed), nil
			}
			return nil, err
		}
		trimmed := strings.TrimSpace(string(line))
		if trimmed == "" {
			continue
		}
		return []byte(trimmed), nil
	}
}
