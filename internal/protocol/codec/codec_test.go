package codec

import (
	"bufio"
	"bytes"
	"testing"
)

func TestOpenAICompatibleCodecAutoDetectJSONL(t *testing.T) {
	c, err := New("openai_compatible")
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}

	in := bytes.NewBufferString("{\"jsonrpc\":\"2.0\",\"id\":\"1\",\"method\":\"initialize\"}\n")
	payload, err := c.ReadPayload(bufio.NewReader(in))
	if err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if !bytes.Contains(payload, []byte(`"initialize"`)) {
		t.Fatalf("unexpected payload: %s", string(payload))
	}

	var out bytes.Buffer
	w := bufio.NewWriter(&out)
	if err := c.WritePayload(w, []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if got := out.String(); got != "{\"ok\":true}\n" {
		t.Fatalf("unexpected write output: %q", got)
	}
}

func TestAutoProtocolReturnsOpenAICompatibleCodec(t *testing.T) {
	c, err := New("auto")
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	if c.Name() != "openai_compatible" {
		t.Fatalf("expected auto protocol codec to resolve to openai_compatible, got %s", c.Name())
	}
}

func TestOpenAICompatibleCodecAutoDetectLSP(t *testing.T) {
	c, err := New("openai_compatible")
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}

	raw := "Content-Length: 11\r\n\r\n{\"ok\":true}"
	in := bytes.NewBufferString(raw)
	payload, err := c.ReadPayload(bufio.NewReader(in))
	if err != nil {
		t.Fatalf("read payload: %v", err)
	}
	if string(payload) != "{\"ok\":true}" {
		t.Fatalf("unexpected payload: %q", string(payload))
	}

	var out bytes.Buffer
	w := bufio.NewWriter(&out)
	if err := c.WritePayload(w, []byte(`{"x":1}`)); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if !bytes.Contains(out.Bytes(), []byte("Content-Length:")) {
		t.Fatalf("expected content-length framing, got: %q", out.String())
	}
}
