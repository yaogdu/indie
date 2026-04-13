package enterprise

import "encoding/json"

const (
	MessageTypePolicyUpdate = "policy.update"
	MessageTypeAssetUpdate  = "asset.update"
	MessageTypeAssetSyncReq = "asset.sync.request"
	MessageTypeModeCommand  = "mode.command"
)

type ControlMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type PolicyEnvelope struct {
	Alg               string          `json:"alg"`
	Kid               string          `json:"kid"`
	Version           int64           `json:"version"`
	IssuedAtUnix      int64           `json:"issued_at"`
	ExpireAtUnix      int64           `json:"expire_at"`
	JTI               string          `json:"jti"`
	Payload           json.RawMessage `json:"payload"`
	Signature         string          `json:"signature"`
	RollbackDirective bool            `json:"rollback_directive,omitempty"`
}

type PolicyPayload struct {
	PolicyYAML string `json:"policy_yaml"`
	Source     string `json:"source,omitempty"`
}

type AssetSnapshot struct {
	Version int64           `json:"version"`
	Source  string          `json:"source,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type ModeCommand struct {
	Mode      string `json:"mode"`
	Command   string `json:"command"`
	Reason    string `json:"reason,omitempty"`
	TTLSecond int    `json:"ttl_seconds,omitempty"`
}
