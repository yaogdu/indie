package enterprise

import "encoding/json"

const (
	MessageTypePolicyUpdate = "policy.update"
	MessageTypePolicyAck    = "policy.ack"
	MessageTypeAssetUpdate  = "asset.update"
	MessageTypeAssetSyncReq = "asset.sync.request"
	MessageTypeModeCommand  = "mode.command"
	MessageTypeModeAck      = "mode.ack"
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
	PolicyYAML   string `json:"policy_yaml"`
	Source       string `json:"source,omitempty"`
	VersionLabel string `json:"version_label,omitempty"`
}

type PolicyAckPayload struct {
	Version       int64  `json:"version"`
	VersionLabel  string `json:"version_label,omitempty"`
	JTI           string `json:"jti,omitempty"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
	NodeID        string `json:"node_id,omitempty"`
	AppliedAtUnix int64  `json:"applied_at,omitempty"`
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

type ModeAckPayload struct {
	Mode          string `json:"mode"`
	Command       string `json:"command"`
	Status        string `json:"status"`
	Reason        string `json:"reason,omitempty"`
	AppliedAtUnix int64  `json:"applied_at,omitempty"`
}
