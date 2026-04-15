package channel

import (
	"errors"
	"sync"

	"indie/internal/model"
)

var ErrAdapterNotFound = errors.New("channel adapter not found")

type Adapter interface {
	Channel() model.TrafficChannel
	Normalize(call *model.ToolCall) model.NormalizedRequest
}

type Registry struct {
	mu       sync.RWMutex
	adapters map[model.TrafficChannel]Adapter
}

func NewRegistry() *Registry {
	r := &Registry{
		adapters: make(map[model.TrafficChannel]Adapter, 4),
	}
	r.Register(passthroughAdapter{channel: model.ChannelLIPC})
	r.Register(passthroughAdapter{channel: model.ChannelLHTTP})
	r.Register(passthroughAdapter{channel: model.ChannelCHTTPS})
	r.Register(passthroughAdapter{channel: model.ChannelHostGuard})
	return r
}

func (r *Registry) Register(adapter Adapter) {
	if r == nil || adapter == nil {
		return
	}
	channel := adapter.Channel()
	if channel == "" {
		return
	}
	r.mu.Lock()
	r.adapters[channel] = adapter
	r.mu.Unlock()
}

func (r *Registry) Normalize(call *model.ToolCall) (model.NormalizedRequest, error) {
	if call == nil {
		return model.NormalizedRequest{}, errors.New("nil tool call")
	}
	channel := call.Channel
	if channel == "" {
		channel = model.ChannelLIPC
	}

	r.mu.RLock()
	adapter := r.adapters[channel]
	r.mu.RUnlock()
	if adapter == nil {
		return model.NormalizedRequest{}, ErrAdapterNotFound
	}
	req := adapter.Normalize(call)
	if req.Channel == "" {
		req.Channel = channel
	}
	if req.Direction == "" {
		req.Direction = model.DirectionRequest
	}
	return req, nil
}

type passthroughAdapter struct {
	channel model.TrafficChannel
}

func (a passthroughAdapter) Channel() model.TrafficChannel {
	return a.channel
}

func (a passthroughAdapter) Normalize(call *model.ToolCall) model.NormalizedRequest {
	action := "EXEC"
	if call.Method != "" {
		action = call.Method
	}
	resource := call.Resource
	if resource == "" {
		resource = call.ToolName
	}
	return model.NormalizedRequest{
		RequestID:     call.RequestID,
		SessionID:     call.SessionID,
		Resource:      resource,
		Action:        action,
		Channel:       a.channel,
		Direction:     model.DirectionRequest,
		ToolName:      call.ToolName,
		Method:        call.Method,
		Arguments:     call.Arguments,
		Params:        call.Params,
		RiskSignature: call.RiskSignature,
		ReceivedAt:    call.Received,
	}
}
