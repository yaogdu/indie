package hostguard

import (
	"context"
	"encoding/json"
	"strings"
)

type Probe interface {
	Name() string
	Supported() bool
	Start(ctx context.Context, emit func(Event)) error
}

type noopProbe struct {
	name      string
	supported bool
}

func NewTierBProbe(backend string, supported bool) Probe {
	name := strings.TrimSpace(strings.ToLower(backend))
	if name == "" {
		name = "noop"
	}
	return &noopProbe{
		name:      name,
		supported: supported,
	}
}

func (p *noopProbe) Name() string {
	if p == nil || p.name == "" {
		return "noop"
	}
	return p.name
}

func (p *noopProbe) Supported() bool {
	if p == nil {
		return false
	}
	return p.supported
}

func (p *noopProbe) Start(ctx context.Context, emit func(Event)) error {
	<-ctx.Done()
	return nil
}

func ParseEvent(body []byte) (Event, error) {
	var ev Event
	if err := json.Unmarshal(body, &ev); err != nil {
		return Event{}, err
	}
	return ev, nil
}
