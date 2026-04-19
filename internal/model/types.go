package model

import (
	"encoding/json"
	"time"
)

type Decision string

const (
	Allow   Decision = "ALLOW"
	Deny    Decision = "DENY"
	Approve Decision = "APPROVE"
)

type TrafficChannel string

const (
	ChannelLIPC      TrafficChannel = "L-IPC"
	ChannelLHTTP     TrafficChannel = "L-HTTP"
	ChannelCHTTPS    TrafficChannel = "C-HTTPS"
	ChannelHostGuard TrafficChannel = "HOST-GUARD"
)

type TrafficDirection string

const (
	DirectionRequest  TrafficDirection = "REQUEST"
	DirectionResponse TrafficDirection = "RESPONSE"
)

type FailStrategy string

const (
	FailClosed FailStrategy = "fail_closed"
	FailOpen   FailStrategy = "fail_open"
)

type ToolCall struct {
	RequestID     string
	SessionID     string
	Subject       string
	Identity      map[string]string
	Provider      string
	APIKey        string
	Method        string
	ToolName      string
	Resource      string
	Params        json.RawMessage
	Arguments     json.RawMessage
	Received      time.Time
	Channel       TrafficChannel
	Direction     TrafficDirection
	RiskSignature string
}

const (
	ActionExec   = "EXEC"
	ActionWrite  = "WRITE"
	ActionEgress = "EGRESS"
)

type NormalizedRequest struct {
	RequestID     string           `json:"request_id"`
	SessionID     string           `json:"session_id"`
	Subject       string           `json:"subject,omitempty"`
	Resource      string           `json:"resource"`
	Action        string           `json:"action"`
	Channel       TrafficChannel   `json:"channel"`
	Direction     TrafficDirection `json:"direction"`
	ToolName      string           `json:"tool_name,omitempty"`
	Method        string           `json:"method,omitempty"`
	Arguments     json.RawMessage  `json:"arguments,omitempty"`
	Params        json.RawMessage  `json:"params,omitempty"`
	RiskSignature string           `json:"risk_signature,omitempty"`
	ReceivedAt    time.Time        `json:"received_at"`
}

type NormalizedResponse struct {
	RequestID  string           `json:"request_id"`
	SessionID  string           `json:"session_id"`
	Channel    TrafficChannel   `json:"channel"`
	Direction  TrafficDirection `json:"direction"`
	Decision   Decision         `json:"decision"`
	Reason     string           `json:"reason,omitempty"`
	LatencyMS  int64            `json:"latency_ms,omitempty"`
	OccurredAt time.Time        `json:"occurred_at"`
}

type SessionContext struct {
	SessionID          string
	WindowSeconds      int
	RecentToolCalls    int
	DistinctTools      int
	SensitiveHitCount  int
	ResourceTouchCount int
}

type AuditEvent struct {
	Timestamp      time.Time         `json:"timestamp"`
	RecordID       int64             `json:"record_id,omitempty"`
	RequestID      string            `json:"request_id"`
	SessionID      string            `json:"session_id"`
	Repo           string            `json:"repo,omitempty"`
	NodeID         string            `json:"node_id,omitempty"`
	DeploymentMode string            `json:"deployment_mode,omitempty"`
	Protocol       string            `json:"protocol,omitempty"`
	Provider       string            `json:"provider,omitempty"`
	APIKey         string            `json:"api_key,omitempty"`
	Subject        string            `json:"subject,omitempty"`
	Identity       map[string]string `json:"identity,omitempty"`
	Method         string            `json:"method"`
	Action         string            `json:"action,omitempty"`
	ToolName       string            `json:"tool_name"`
	Channel        TrafficChannel    `json:"channel,omitempty"`
	Direction      TrafficDirection  `json:"direction,omitempty"`
	Decision       Decision          `json:"decision"`
	Reason         string            `json:"reason"`
	LatencyMs      int64             `json:"latency_ms"`
	MaskStatus     string            `json:"mask_status,omitempty"`
	UnmaskStatus   string            `json:"unmask_status,omitempty"`
	MappingRefs    []string          `json:"mapping_refs,omitempty"`
	PrevHash       string            `json:"prev_hash,omitempty"`
	EventHash      string            `json:"event_hash,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type RPCEnvelope struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}
