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

type FailStrategy string

const (
	FailClosed FailStrategy = "fail_closed"
	FailOpen   FailStrategy = "fail_open"
)

type ToolCall struct {
	RequestID string
	SessionID string
	Method    string
	ToolName  string
	Resource  string
	Params    json.RawMessage
	Arguments json.RawMessage
	Received  time.Time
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
	Timestamp time.Time `json:"timestamp"`
	RecordID  int64     `json:"record_id,omitempty"`
	RequestID string    `json:"request_id"`
	SessionID string    `json:"session_id"`
	Method    string    `json:"method"`
	ToolName  string    `json:"tool_name"`
	Decision  Decision  `json:"decision"`
	Reason    string    `json:"reason"`
	LatencyMs int64     `json:"latency_ms"`
	PrevHash  string    `json:"prev_hash,omitempty"`
	EventHash string    `json:"event_hash,omitempty"`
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
