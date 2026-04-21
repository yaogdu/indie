package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"indie/internal/model"
)

type Config struct {
	Mode         string             `yaml:"mode"`
	FailStrategy model.FailStrategy `yaml:"fail_strategy"`
	Protocol     string             `yaml:"protocol"`
	PolicyFile   string             `yaml:"policy_file"`
	Deployment   DeploymentConfig   `yaml:"deployment"`
	Channels     ChannelsConfig     `yaml:"channels"`
	Routing      RoutingConfig      `yaml:"routing"`
	HostGuard    HostGuardConfig    `yaml:"host_guard"`
	Audit        AuditConfig        `yaml:"audit"`
	Storage      StorageConfig      `yaml:"storage"`
	Console      ConsoleConfig      `yaml:"console"`
	Sessions     SessionConfig      `yaml:"sessions"`
	Pricing      PricingConfig      `yaml:"pricing"`
	Approval     ApprovalConfig     `yaml:"approval"`
	Cost         CostConfig         `yaml:"cost"`
	Semantic     SemanticConfig     `yaml:"semantic"`
	SSE          SSEConfig          `yaml:"sse"`
	Enterprise   EnterpriseConfig   `yaml:"enterprise"`
	ControlPlane ControlPlaneConfig `yaml:"control_plane"`
}

type AuditConfig struct {
	SQLitePath    string `yaml:"sqlite_path"`
	RetentionDays int    `yaml:"retention_days"`
	MaxSizeGB     int64  `yaml:"max_size_gb"`
	Buffer        int    `yaml:"buffer"`
}

type StorageConfig struct {
	SharedState  SharedStateStorageConfig  `yaml:"shared_state"`
	Coordination CoordinationStorageConfig `yaml:"coordination"`
}

type SharedStateStorageConfig struct {
	Driver      string `yaml:"driver"`
	SQLitePath  string `yaml:"sqlite_path"`
	PostgresDSN string `yaml:"postgres_dsn"`
}

type CoordinationStorageConfig struct {
	Driver         string `yaml:"driver"`
	RedisURL       string `yaml:"redis_url"`
	Prefix         string `yaml:"prefix"`
	LockTTLSeconds int    `yaml:"lock_ttl_seconds"`
}

type DeploymentConfig struct {
	Mode      string `yaml:"mode"`
	NodeID    string `yaml:"node_id"`
	ClusterID string `yaml:"cluster_id"`
}

type ConsoleConfig struct {
	Listen            string `yaml:"listen"`
	AccessToken       string `yaml:"access_token"`
	AutoGenerateToken bool   `yaml:"auto_generate_token"`
}

type SessionConfig struct {
	WindowSeconds   int `yaml:"window_seconds"`
	MaxSessions     int `yaml:"max_sessions"`
	SessionTTLMin   int `yaml:"session_ttl_min"`
	MaxEventsWindow int `yaml:"max_events_window"`
}

type PricingConfig struct {
	File                  string `yaml:"file"`
	MaxStaleDays          int    `yaml:"max_stale_days"`
	RemoteURL             string `yaml:"remote_url"`
	RefreshSeconds        int    `yaml:"refresh_seconds"`
	RequestTimeoutSeconds int    `yaml:"request_timeout_seconds"`
	SignatureHeader       string `yaml:"signature_header"`
	SignatureHMACKey      string `yaml:"signature_hmac_key"`
}

type ApprovalConfig struct {
	TimeoutSeconds        int    `yaml:"timeout_seconds"`
	WebhookURL            string `yaml:"webhook_url"`
	WebhookTimeoutSeconds int    `yaml:"webhook_timeout_seconds"`
}

type CostConfig struct {
	Enabled            bool    `yaml:"enabled"`
	TaskBudgetUSD      float64 `yaml:"task_budget_usd"`
	TerminateOnExceed  bool    `yaml:"terminate_on_exceed"`
	DefaultInputPer1K  float64 `yaml:"default_input_per_1k_usd"`
	DefaultOutputPer1K float64 `yaml:"default_output_per_1k_usd"`
}

type SemanticConfig struct {
	Enabled       bool `yaml:"enabled"`
	QueueSize     int  `yaml:"queue_size"`
	Workers       int  `yaml:"workers"`
	WindowSeconds int  `yaml:"window_seconds"`
	RiskThreshold int  `yaml:"risk_threshold"`
	RiskyBurst    int  `yaml:"risky_burst"`

	LLMEnabled           bool   `yaml:"llm_enabled"`
	LLMEndpoint          string `yaml:"llm_endpoint"`
	LLMModel             string `yaml:"llm_model"`
	LLMAPIKey            string `yaml:"llm_api_key"`
	LLMTimeoutMS         int    `yaml:"llm_timeout_ms"`
	LLMMinHeuristicScore int    `yaml:"llm_min_heuristic_score"`
	LLMScoreWeight       int    `yaml:"llm_score_weight"`
}

type SSEConfig struct {
	Enabled           bool               `yaml:"enabled"`
	ThresholdBytes    int                `yaml:"threshold_bytes"`
	MaxBufferBytes    int                `yaml:"max_buffer_bytes"`
	QueueSize         int                `yaml:"queue_size"`
	Workers           int                `yaml:"workers"`
	AnalyzerTimeoutMS int                `yaml:"analyzer_timeout_ms"`
	FailStrategy      model.FailStrategy `yaml:"fail_strategy"`
}

type EnterpriseConfig struct {
	Enabled      bool                         `yaml:"enabled"`
	ControlPlane EnterpriseControlPlaneConfig `yaml:"control_plane"`
	Tokens       EnterpriseTokenConfig        `yaml:"tokens"`
	Policy       EnterprisePolicyConfig       `yaml:"policy"`
	Assets       EnterpriseAssetsConfig       `yaml:"assets"`
	Outbox       EnterpriseOutboxConfig       `yaml:"outbox"`
	Identity     EnterpriseIdentityConfig     `yaml:"identity"`
	Intercept    EnterpriseInterceptConfig    `yaml:"intercept_only"`
	BYOCA        EnterpriseBYOCAConfig        `yaml:"byoca"`
}

type EnterpriseControlPlaneConfig struct {
	URL                   string `yaml:"url"`
	ConnectTimeoutSeconds int    `yaml:"connect_timeout_seconds"`
	HeartbeatSeconds      int    `yaml:"heartbeat_seconds"`
	ReconnectBaseMS       int    `yaml:"reconnect_base_ms"`
	ReconnectMaxMS        int    `yaml:"reconnect_max_ms"`
}

type EnterpriseTokenConfig struct {
	AccessToken       string `yaml:"access_token"`
	AccessTTLHours    int    `yaml:"access_ttl_hours"`
	RefreshTokenPath  string `yaml:"refresh_token_path"`
	RefreshEndpoint   string `yaml:"refresh_endpoint"`
	RefreshBeforeMins int    `yaml:"refresh_before_mins"`
}

type EnterprisePolicyConfig struct {
	PublicKeysPath  string `yaml:"public_keys_path"`
	StatePath       string `yaml:"state_path"`
	MaxClockSkewSec int    `yaml:"max_clock_skew_sec"`
}

type EnterpriseAssetsConfig struct {
	TTLHours int `yaml:"ttl_hours"`
}

type EnterpriseOutboxConfig struct {
	MaxRecords int   `yaml:"max_records"`
	MaxSizeMB  int64 `yaml:"max_size_mb"`
}

type EnterpriseIdentityConfig struct {
	UserEmail    string `yaml:"user_email"`
	DeviceIDPath string `yaml:"device_id_path"`
}

type EnterpriseInterceptConfig struct {
	AutoRecoverMinutes int `yaml:"auto_recover_minutes"`
}

type EnterpriseBYOCAConfig struct {
	Enabled               bool   `yaml:"enabled"`
	TrustChainPath        string `yaml:"trust_chain_path"`
	PrivateKeyMode        string `yaml:"private_key_mode"`
	KMSSignEndpoint       string `yaml:"kms_sign_endpoint"`
	LocalPrivateKeyPath   string `yaml:"local_private_key_path"`
	AllowLocalPrivateKeys bool   `yaml:"allow_local_private_keys"`
}

type ControlPlaneConfig struct {
	Listen                   string `yaml:"listen"`
	AccessToken              string `yaml:"access_token"`
	WebSocketPath            string `yaml:"websocket_path"`
	AuditIngestPath          string `yaml:"audit_ingest_path"`
	StaleAfterSeconds        int    `yaml:"stale_after_seconds"`
	IngestMaxBatchRecords    int    `yaml:"ingest_max_batch_records"`
	PublishAckTimeoutSeconds int    `yaml:"publish_ack_timeout_seconds"`
	PolicySigningKeyPath     string `yaml:"policy_signing_key_path"`
	PolicySigningKID         string `yaml:"policy_signing_kid"`
}

type ChannelsConfig struct {
	LIPC        ChannelConfig     `yaml:"l_ipc"`
	LHTTP       ChannelConfig     `yaml:"l_http"`
	CHTTPS      ChannelConfig     `yaml:"c_https"`
	SingleEntry SingleEntryConfig `yaml:"single_entry"`
}

type RoutingConfig struct {
	UpstreamGovernance UpstreamGovernanceConfig `yaml:"upstream_governance"`
}

type UpstreamGovernanceConfig struct {
	Enabled        bool                    `yaml:"enabled" json:"enabled"`
	DefaultProfile string                  `yaml:"default_profile" json:"default_profile,omitempty"`
	Profiles       []UpstreamProfileConfig `yaml:"profiles" json:"profiles,omitempty"`
	Routes         []UpstreamRouteConfig   `yaml:"routes" json:"routes,omitempty"`
}

type UpstreamProfileConfig struct {
	ID          string `yaml:"id" json:"id"`
	BaseURL     string `yaml:"base_url" json:"base_url"`
	Provider    string `yaml:"provider" json:"provider,omitempty"`
	Enabled     bool   `yaml:"enabled" json:"enabled"`
	Description string `yaml:"description" json:"description,omitempty"`
}

type UpstreamRouteConfig struct {
	ID        string `yaml:"id" json:"id,omitempty"`
	APIKey    string `yaml:"api_key" json:"api_key,omitempty"`
	Model     string `yaml:"model" json:"model,omitempty"`
	ProfileID string `yaml:"profile_id" json:"profile_id"`
}

type SingleEntryConfig struct {
	Enabled         bool              `yaml:"enabled"`
	MaxBodyBytes    int64             `yaml:"max_body_bytes"`
	ProtocolRoutes  map[string]string `yaml:"protocol_routes"`
	ProviderAliases map[string]string `yaml:"provider_aliases"`
	ModelAliases    map[string]string `yaml:"model_aliases"`
}

type HostGuardConfig struct {
	Enabled             bool               `yaml:"enabled"`
	Listen              string             `yaml:"listen"`
	Mode                string             `yaml:"mode"`
	Tier                string             `yaml:"tier"`
	ProbeBackend        string             `yaml:"probe_backend"`
	PollIntervalSeconds int                `yaml:"poll_interval_seconds"`
	FailStrategy        model.FailStrategy `yaml:"fail_strategy"`
}

type ChannelConfig struct {
	Enabled                    bool               `yaml:"enabled"`
	Listen                     string             `yaml:"listen"`
	FailStrategy               model.FailStrategy `yaml:"fail_strategy"`
	MaxBodyBytes               int64              `yaml:"max_body_bytes"`
	MITMEnabled                bool               `yaml:"mitm_enabled"`
	UpstreamInsecureSkipVerify bool               `yaml:"upstream_insecure_skip_verify"`
	Allowlist                  []string           `yaml:"allowlist"`
	AllowlistYAML              string             `yaml:"allowlist_yaml"`
	CACertPath                 string             `yaml:"ca_cert_path"`
	CAKeyPath                  string             `yaml:"ca_key_path"`
	LeafTTLSeconds             int                `yaml:"leaf_ttl_seconds"`
}

const (
	DeploymentModeSingleNode          = "single-node"
	DeploymentModeClusteredActiveNode = "clustered-active-active"
)

func Default() Config {
	return Config{
		Mode:         "strict",
		FailStrategy: model.FailClosed,
		Protocol:     "openai_compatible",
		PolicyFile:   "./policy.default.yaml",
		Deployment: DeploymentConfig{
			Mode:      DeploymentModeSingleNode,
			NodeID:    "",
			ClusterID: "",
		},
		Channels: ChannelsConfig{
			LIPC: ChannelConfig{
				Enabled:      true,
				FailStrategy: model.FailClosed,
			},
			LHTTP: ChannelConfig{
				Enabled:      false,
				Listen:       "127.0.0.1:17780",
				FailStrategy: model.FailClosed,
				MaxBodyBytes: 8 << 20,
				MITMEnabled:  false,
			},
			CHTTPS: ChannelConfig{
				Enabled:      false,
				Listen:       "127.0.0.1:17781",
				FailStrategy: model.FailClosed,
				MaxBodyBytes: 2 << 20,
				MITMEnabled:  false,
				Allowlist: []string{
					"api.openai.com",
					"auth.openai.com",
					"api.anthropic.com",
				},
				CACertPath:     "./certs/indie_ca.crt",
				CAKeyPath:      "./certs/indie_ca.key",
				LeafTTLSeconds: 600,
			},
			SingleEntry: SingleEntryConfig{
				Enabled:      false,
				MaxBodyBytes: 8 << 20,
				ProtocolRoutes: map[string]string{
					"openai_compatible": "",
					"claude_code":       "",
					"default":           "",
				},
				ProviderAliases: map[string]string{},
				ModelAliases:    map[string]string{},
			},
		},
		Routing: RoutingConfig{
			UpstreamGovernance: UpstreamGovernanceConfig{
				Enabled:        false,
				DefaultProfile: "",
				Profiles:       []UpstreamProfileConfig{},
				Routes:         []UpstreamRouteConfig{},
			},
		},
		HostGuard: HostGuardConfig{
			Enabled:             false,
			Listen:              "127.0.0.1:17782",
			Mode:                "enforce",
			Tier:                "auto",
			ProbeBackend:        "noop",
			PollIntervalSeconds: 2,
			FailStrategy:        model.FailClosed,
		},
		Audit: AuditConfig{
			SQLitePath:    "./audit.db",
			RetentionDays: 30,
			MaxSizeGB:     5,
			Buffer:        2048,
		},
		Storage: StorageConfig{
			SharedState: SharedStateStorageConfig{
				Driver:      "sqlite",
				SQLitePath:  "",
				PostgresDSN: "",
			},
			Coordination: CoordinationStorageConfig{
				Driver:         "memory",
				RedisURL:       "",
				Prefix:         "indie:cluster",
				LockTTLSeconds: 15,
			},
		},
		Console: ConsoleConfig{
			Listen:            "127.0.0.1:17800",
			AutoGenerateToken: true,
		},
		Sessions: SessionConfig{
			WindowSeconds:   300,
			MaxSessions:     10000,
			SessionTTLMin:   30,
			MaxEventsWindow: 4096,
		},
		Pricing: PricingConfig{
			File:                  "./pricing.json",
			MaxStaleDays:          7,
			RefreshSeconds:        3600,
			RequestTimeoutSeconds: 3,
			SignatureHeader:       "X-Price-Signature",
		},
		Approval: ApprovalConfig{
			TimeoutSeconds:        60,
			WebhookTimeoutSeconds: 3,
		},
		Cost: CostConfig{
			Enabled:            true,
			TaskBudgetUSD:      1.00,
			TerminateOnExceed:  false,
			DefaultInputPer1K:  0.0015,
			DefaultOutputPer1K: 0.0060,
		},
		Semantic: SemanticConfig{
			Enabled:              true,
			QueueSize:            2048,
			Workers:              2,
			WindowSeconds:        300,
			RiskThreshold:        10,
			RiskyBurst:           4,
			LLMEnabled:           false,
			LLMEndpoint:          "http://127.0.0.1:11434/v1/chat/completions",
			LLMModel:             "qwen2.5:3b-instruct",
			LLMTimeoutMS:         800,
			LLMMinHeuristicScore: 2,
			LLMScoreWeight:       1,
		},
		SSE: SSEConfig{
			Enabled:           false,
			ThresholdBytes:    4096,
			MaxBufferBytes:    65536,
			QueueSize:         256,
			Workers:           1,
			AnalyzerTimeoutMS: 500,
			FailStrategy:      model.FailOpen,
		},
		Enterprise: EnterpriseConfig{
			Enabled: false,
			ControlPlane: EnterpriseControlPlaneConfig{
				URL:                   "",
				ConnectTimeoutSeconds: 5,
				HeartbeatSeconds:      30,
				ReconnectBaseMS:       1000,
				ReconnectMaxMS:        30000,
			},
			Tokens: EnterpriseTokenConfig{
				AccessToken:       "",
				AccessTTLHours:    24,
				RefreshTokenPath:  "./.indie_refresh_token",
				RefreshEndpoint:   "",
				RefreshBeforeMins: 10,
			},
			Policy: EnterprisePolicyConfig{
				PublicKeysPath:  "./enterprise_policy_keys.json",
				StatePath:       "./enterprise_policy_state.json",
				MaxClockSkewSec: 30,
			},
			Assets: EnterpriseAssetsConfig{
				TTLHours: 12,
			},
			Outbox: EnterpriseOutboxConfig{
				MaxRecords: 100000,
				MaxSizeMB:  500,
			},
			Identity: EnterpriseIdentityConfig{
				UserEmail:    "",
				DeviceIDPath: "./.indie_device_id",
			},
			Intercept: EnterpriseInterceptConfig{
				AutoRecoverMinutes: 30,
			},
			BYOCA: EnterpriseBYOCAConfig{
				Enabled:               false,
				TrustChainPath:        "./enterprise_ca_chain.pem",
				PrivateKeyMode:        "kms",
				KMSSignEndpoint:       "",
				LocalPrivateKeyPath:   "",
				AllowLocalPrivateKeys: false,
			},
		},
		ControlPlane: ControlPlaneConfig{
			Listen:                   "127.0.0.1:17820",
			AccessToken:              "",
			WebSocketPath:            "/ws/control",
			AuditIngestPath:          "/api/v1/audit/ingest",
			StaleAfterSeconds:        90,
			IngestMaxBatchRecords:    200,
			PublishAckTimeoutSeconds: 30,
			PolicySigningKeyPath:     "./enterprise_policy_signing_key.json",
			PolicySigningKID:         "cp-local",
		},
	}
}

func LoadUnvalidated(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	applyPathDefaults(&cfg, path)
	return cfg, nil
}

func Load(path string) (Config, error) {
	cfg, err := LoadUnvalidated(path)
	if err != nil {
		return cfg, err
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	switch strings.ToLower(strings.TrimSpace(c.Deployment.Mode)) {
	case "", DeploymentModeSingleNode, DeploymentModeClusteredActiveNode:
	default:
		return fmt.Errorf("invalid deployment.mode %q", c.Deployment.Mode)
	}
	if c.IsClusteredDeployment() && strings.TrimSpace(c.Deployment.ClusterID) == "" {
		return errors.New("deployment.cluster_id is required when deployment.mode=clustered-active-active")
	}

	switch strings.ToLower(c.Mode) {
	case "strict", "observation", "manual_approval":
	default:
		return fmt.Errorf("invalid mode %q", c.Mode)
	}

	switch strings.ToLower(strings.TrimSpace(c.Protocol)) {
	case "", "auto", "mixed", "openai", "openai_compatible", "claude", "claude_code":
	default:
		return fmt.Errorf("invalid protocol %q", c.Protocol)
	}

	switch c.FailStrategy {
	case model.FailClosed, model.FailOpen:
	default:
		return fmt.Errorf("invalid fail_strategy %q", c.FailStrategy)
	}
	for key, ch := range map[string]ChannelConfig{
		"channels.l_ipc":   c.Channels.LIPC,
		"channels.l_http":  c.Channels.LHTTP,
		"channels.c_https": c.Channels.CHTTPS,
	} {
		if ch.FailStrategy != "" {
			switch ch.FailStrategy {
			case model.FailClosed, model.FailOpen:
			default:
				return fmt.Errorf("invalid %s.fail_strategy %q", key, ch.FailStrategy)
			}
		}
		if ch.Enabled && strings.TrimSpace(ch.Listen) == "" && key != "channels.l_ipc" {
			return fmt.Errorf("%s.listen is required when enabled", key)
		}
		if key != "channels.l_ipc" && ch.Enabled && ch.MaxBodyBytes <= 0 {
			return fmt.Errorf("%s.max_body_bytes must be > 0 when enabled", key)
		}
		if key == "channels.c_https" && ch.Enabled {
			if strings.TrimSpace(ch.CACertPath) == "" {
				return errors.New("channels.c_https.ca_cert_path is required when enabled")
			}
			if strings.TrimSpace(ch.CAKeyPath) == "" {
				return errors.New("channels.c_https.ca_key_path is required when enabled")
			}
			if ch.LeafTTLSeconds <= 0 {
				return errors.New("channels.c_https.leaf_ttl_seconds must be > 0 when enabled")
			}
		}
		if key != "channels.c_https" && ch.MITMEnabled {
			return fmt.Errorf("%s.mitm_enabled is only supported for channels.c_https", key)
		}
	}
	if c.Channels.SingleEntry.Enabled {
		if !c.Channels.LHTTP.Enabled {
			return errors.New("channels.single_entry.enabled requires channels.l_http.enabled=true")
		}
		if strings.TrimSpace(c.Channels.LHTTP.Listen) == "" {
			return errors.New("channels.single_entry.enabled requires channels.l_http.listen")
		}
		if c.Channels.SingleEntry.MaxBodyBytes <= 0 {
			return errors.New("channels.single_entry.max_body_bytes must be > 0 when enabled")
		}
		nonEmptyRoutes := 0
		for key, raw := range c.Channels.SingleEntry.ProtocolRoutes {
			k := strings.ToLower(strings.TrimSpace(key))
			switch k {
			case "openai_compatible", "claude_code", "default":
			default:
				return fmt.Errorf("channels.single_entry.protocol_routes has unsupported key %q", key)
			}
			value := strings.TrimSpace(raw)
			if value == "" {
				continue
			}
			parsed, err := url.Parse(value)
			if err != nil || strings.TrimSpace(parsed.Scheme) == "" || strings.TrimSpace(parsed.Host) == "" {
				return fmt.Errorf("channels.single_entry.protocol_routes.%s must be valid absolute URL", k)
			}
			switch strings.ToLower(strings.TrimSpace(parsed.Scheme)) {
			case "http", "https":
			default:
				return fmt.Errorf("channels.single_entry.protocol_routes.%s must use http/https", k)
			}
			nonEmptyRoutes++
		}
		if nonEmptyRoutes == 0 && !c.Routing.UpstreamGovernance.Enabled {
			return errors.New("channels.single_entry.enabled requires at least one protocol route or active routing.upstream_governance")
		}

		aliasProvider := make(map[string]string, len(c.Channels.SingleEntry.ProviderAliases)+len(c.Channels.SingleEntry.ModelAliases))
		for alias, rawProvider := range c.Channels.SingleEntry.ProviderAliases {
			name := strings.ToLower(strings.TrimSpace(alias))
			if name == "" {
				return errors.New("channels.single_entry.provider_aliases contains empty alias")
			}
			provider := normalizeProviderAliasValue(rawProvider)
			if provider == "" {
				return fmt.Errorf("channels.single_entry.provider_aliases.%s has invalid provider", name)
			}
			if prev, ok := aliasProvider[name]; ok && prev != provider {
				return fmt.Errorf("channels.single_entry alias %q maps to multiple providers (%s, %s)", name, prev, provider)
			}
			aliasProvider[name] = provider
		}
		for alias, rawProvider := range c.Channels.SingleEntry.ModelAliases {
			name := strings.ToLower(strings.TrimSpace(alias))
			if name == "" {
				return errors.New("channels.single_entry.model_aliases contains empty alias")
			}
			provider := normalizeProviderAliasValue(rawProvider)
			if provider == "" {
				return fmt.Errorf("channels.single_entry.model_aliases.%s has invalid provider", name)
			}
			if prev, ok := aliasProvider[name]; ok && prev != provider {
				return fmt.Errorf("channels.single_entry alias %q maps to multiple providers (%s, %s)", name, prev, provider)
			}
			aliasProvider[name] = provider
		}
	}
	if c.Routing.UpstreamGovernance.Enabled {
		profiles := make(map[string]UpstreamProfileConfig, len(c.Routing.UpstreamGovernance.Profiles))
		for idx, profile := range c.Routing.UpstreamGovernance.Profiles {
			id := strings.TrimSpace(profile.ID)
			if id == "" {
				return fmt.Errorf("routing.upstream_governance.profiles[%d].id is required", idx)
			}
			if _, exists := profiles[id]; exists {
				return fmt.Errorf("routing.upstream_governance.profiles contains duplicate id %q", id)
			}
			baseURL := strings.TrimSpace(profile.BaseURL)
			if baseURL == "" {
				return fmt.Errorf("routing.upstream_governance.profiles[%d].base_url is required", idx)
			}
			parsed, err := url.Parse(baseURL)
			if err != nil || strings.TrimSpace(parsed.Scheme) == "" || strings.TrimSpace(parsed.Host) == "" {
				return fmt.Errorf("routing.upstream_governance.profiles[%d].base_url must be a valid absolute URL", idx)
			}
			switch strings.ToLower(strings.TrimSpace(parsed.Scheme)) {
			case "http", "https":
			default:
				return fmt.Errorf("routing.upstream_governance.profiles[%d].base_url must use http/https", idx)
			}
			profiles[id] = profile
		}
		if defaultID := strings.TrimSpace(c.Routing.UpstreamGovernance.DefaultProfile); defaultID != "" {
			profile, ok := profiles[defaultID]
			if !ok {
				return fmt.Errorf("routing.upstream_governance.default_profile references unknown profile %q", defaultID)
			}
			if !profile.Enabled {
				return fmt.Errorf("routing.upstream_governance.default_profile references disabled profile %q", defaultID)
			}
		}
		seenRoutes := make(map[string]string, len(c.Routing.UpstreamGovernance.Routes))
		seenRouteIDs := make(map[string]struct{}, len(c.Routing.UpstreamGovernance.Routes))
		for idx, route := range c.Routing.UpstreamGovernance.Routes {
			profileID := strings.TrimSpace(route.ProfileID)
			if profileID == "" {
				return fmt.Errorf("routing.upstream_governance.routes[%d].profile_id is required", idx)
			}
			profile, ok := profiles[profileID]
			if !ok {
				return fmt.Errorf("routing.upstream_governance.routes[%d].profile_id references unknown profile %q", idx, profileID)
			}
			if !profile.Enabled {
				return fmt.Errorf("routing.upstream_governance.routes[%d].profile_id references disabled profile %q", idx, profileID)
			}
			apiKey := strings.TrimSpace(route.APIKey)
			if apiKey == "" {
				return fmt.Errorf("routing.upstream_governance.routes[%d].api_key is required", idx)
			}
			model := strings.ToLower(strings.TrimSpace(route.Model))
			key := apiKey + "\x00" + model
			if prev, exists := seenRoutes[key]; exists {
				return fmt.Errorf("routing.upstream_governance.routes[%d] duplicates existing route for api_key/model -> %s", idx, prev)
			}
			routeID := strings.TrimSpace(route.ID)
			if routeID != "" {
				if _, exists := seenRouteIDs[routeID]; exists {
					return fmt.Errorf("routing.upstream_governance.routes contains duplicate id %q", routeID)
				}
				seenRouteIDs[routeID] = struct{}{}
			}
			seenRoutes[key] = profileID
		}
	}
	if c.HostGuard.FailStrategy != "" {
		switch c.HostGuard.FailStrategy {
		case model.FailClosed, model.FailOpen:
		default:
			return fmt.Errorf("invalid host_guard.fail_strategy %q", c.HostGuard.FailStrategy)
		}
	}
	if c.HostGuard.Enabled {
		if strings.TrimSpace(c.HostGuard.Listen) == "" {
			return errors.New("host_guard.listen is required when host_guard.enabled=true")
		}
		switch strings.ToLower(strings.TrimSpace(c.HostGuard.Mode)) {
		case "", "enforce", "observe_only":
		default:
			return fmt.Errorf("invalid host_guard.mode %q", c.HostGuard.Mode)
		}
		switch strings.ToLower(strings.TrimSpace(c.HostGuard.Tier)) {
		case "", "auto", "tier_a", "tier_b":
		default:
			return fmt.Errorf("invalid host_guard.tier %q", c.HostGuard.Tier)
		}
		if c.HostGuard.PollIntervalSeconds <= 0 {
			return errors.New("host_guard.poll_interval_seconds must be > 0 when host_guard.enabled=true")
		}
	}

	if c.PolicyFile == "" {
		return errors.New("policy_file is required")
	}
	if c.Audit.SQLitePath == "" {
		return errors.New("audit.sqlite_path is required")
	}
	switch strings.ToLower(strings.TrimSpace(c.Storage.SharedState.Driver)) {
	case "", "sqlite", "postgres":
	default:
		return fmt.Errorf("invalid storage.shared_state.driver %q", c.Storage.SharedState.Driver)
	}
	if strings.EqualFold(strings.TrimSpace(c.Storage.SharedState.Driver), "postgres") && strings.TrimSpace(c.Storage.SharedState.PostgresDSN) == "" {
		return errors.New("storage.shared_state.postgres_dsn is required when storage.shared_state.driver=postgres")
	}
	switch strings.ToLower(strings.TrimSpace(c.Storage.Coordination.Driver)) {
	case "", "memory", "redis":
	default:
		return fmt.Errorf("invalid storage.coordination.driver %q", c.Storage.Coordination.Driver)
	}
	if strings.EqualFold(strings.TrimSpace(c.Storage.Coordination.Driver), "redis") && strings.TrimSpace(c.Storage.Coordination.RedisURL) == "" {
		return errors.New("storage.coordination.redis_url is required when storage.coordination.driver=redis")
	}
	if strings.TrimSpace(c.Storage.Coordination.Prefix) == "" {
		return errors.New("storage.coordination.prefix is required")
	}
	if c.Storage.Coordination.LockTTLSeconds <= 0 {
		return errors.New("storage.coordination.lock_ttl_seconds must be > 0")
	}
	if c.Audit.Buffer <= 0 {
		return errors.New("audit.buffer must be > 0")
	}
	if c.Sessions.WindowSeconds <= 0 {
		return errors.New("sessions.window_seconds must be > 0")
	}
	if c.Sessions.MaxSessions <= 0 {
		return errors.New("sessions.max_sessions must be > 0")
	}
	if c.Sessions.SessionTTLMin <= 0 {
		return errors.New("sessions.session_ttl_min must be > 0")
	}
	if c.Sessions.MaxEventsWindow <= 0 {
		return errors.New("sessions.max_events_window must be > 0")
	}
	if c.Approval.TimeoutSeconds < 0 {
		return errors.New("approval.timeout_seconds must be >= 0")
	}
	if c.Approval.WebhookTimeoutSeconds < 0 {
		return errors.New("approval.webhook_timeout_seconds must be >= 0")
	}
	if c.Cost.TaskBudgetUSD < 0 {
		return errors.New("cost.task_budget_usd must be >= 0")
	}
	if c.Pricing.RefreshSeconds <= 0 {
		return errors.New("pricing.refresh_seconds must be > 0")
	}
	if c.Pricing.RequestTimeoutSeconds <= 0 {
		return errors.New("pricing.request_timeout_seconds must be > 0")
	}
	if c.Pricing.RemoteURL != "" && c.Pricing.SignatureHMACKey == "" {
		return errors.New("pricing.signature_hmac_key is required when pricing.remote_url is set")
	}
	if c.Pricing.SignatureHeader == "" {
		return errors.New("pricing.signature_header is required")
	}
	if c.Cost.DefaultInputPer1K <= 0 {
		return errors.New("cost.default_input_per_1k_usd must be > 0")
	}
	if c.Cost.DefaultOutputPer1K <= 0 {
		return errors.New("cost.default_output_per_1k_usd must be > 0")
	}
	if c.Semantic.QueueSize <= 0 {
		return errors.New("semantic.queue_size must be > 0")
	}
	if c.Semantic.Workers <= 0 {
		return errors.New("semantic.workers must be > 0")
	}
	if c.Semantic.WindowSeconds <= 0 {
		return errors.New("semantic.window_seconds must be > 0")
	}
	if c.Semantic.RiskThreshold <= 0 {
		return errors.New("semantic.risk_threshold must be > 0")
	}
	if c.Semantic.RiskyBurst <= 0 {
		return errors.New("semantic.risky_burst must be > 0")
	}
	if c.Semantic.LLMTimeoutMS <= 0 {
		return errors.New("semantic.llm_timeout_ms must be > 0")
	}
	if c.Semantic.LLMMinHeuristicScore < 0 {
		return errors.New("semantic.llm_min_heuristic_score must be >= 0")
	}
	if c.Semantic.LLMScoreWeight <= 0 {
		return errors.New("semantic.llm_score_weight must be > 0")
	}
	if c.Semantic.LLMEnabled {
		if strings.TrimSpace(c.Semantic.LLMEndpoint) == "" {
			return errors.New("semantic.llm_endpoint is required when semantic.llm_enabled=true")
		}
		if strings.TrimSpace(c.Semantic.LLMModel) == "" {
			return errors.New("semantic.llm_model is required when semantic.llm_enabled=true")
		}
	}
	if c.SSE.ThresholdBytes <= 0 {
		return errors.New("sse.threshold_bytes must be > 0")
	}
	if c.SSE.MaxBufferBytes <= 0 {
		return errors.New("sse.max_buffer_bytes must be > 0")
	}
	if c.SSE.QueueSize <= 0 {
		return errors.New("sse.queue_size must be > 0")
	}
	if c.SSE.Workers <= 0 {
		return errors.New("sse.workers must be > 0")
	}
	if c.SSE.AnalyzerTimeoutMS <= 0 {
		return errors.New("sse.analyzer_timeout_ms must be > 0")
	}
	if c.SSE.FailStrategy != "" && c.SSE.FailStrategy != model.FailOpen && c.SSE.FailStrategy != model.FailClosed {
		return fmt.Errorf("invalid sse.fail_strategy %q", c.SSE.FailStrategy)
	}
	if c.Enterprise.Enabled {
		cpURL := strings.TrimSpace(c.Enterprise.ControlPlane.URL)
		if cpURL == "" {
			return errors.New("enterprise.control_plane.url is required when enterprise.enabled=true")
		}
		parsed, err := url.Parse(cpURL)
		if err != nil || parsed.Host == "" {
			return errors.New("enterprise.control_plane.url must be a valid websocket URL")
		}
		switch strings.ToLower(parsed.Scheme) {
		case "ws", "wss":
		default:
			return errors.New("enterprise.control_plane.url must use ws or wss scheme")
		}
		if c.Enterprise.ControlPlane.ConnectTimeoutSeconds <= 0 {
			return errors.New("enterprise.control_plane.connect_timeout_seconds must be > 0")
		}
		if c.Enterprise.ControlPlane.HeartbeatSeconds <= 0 {
			return errors.New("enterprise.control_plane.heartbeat_seconds must be > 0")
		}
		if c.Enterprise.ControlPlane.ReconnectBaseMS <= 0 {
			return errors.New("enterprise.control_plane.reconnect_base_ms must be > 0")
		}
		if c.Enterprise.ControlPlane.ReconnectMaxMS <= 0 {
			return errors.New("enterprise.control_plane.reconnect_max_ms must be > 0")
		}
		if c.Enterprise.ControlPlane.ReconnectMaxMS < c.Enterprise.ControlPlane.ReconnectBaseMS {
			return errors.New("enterprise.control_plane.reconnect_max_ms must be >= reconnect_base_ms")
		}
		if c.Enterprise.Tokens.AccessTTLHours <= 0 {
			return errors.New("enterprise.tokens.access_ttl_hours must be > 0")
		}
		if c.Enterprise.Tokens.RefreshBeforeMins <= 0 {
			return errors.New("enterprise.tokens.refresh_before_mins must be > 0")
		}
		if strings.TrimSpace(c.Enterprise.Tokens.RefreshTokenPath) == "" {
			return errors.New("enterprise.tokens.refresh_token_path is required when enterprise.enabled=true")
		}
		if c.Enterprise.Policy.MaxClockSkewSec <= 0 {
			return errors.New("enterprise.policy.max_clock_skew_sec must be > 0")
		}
		if strings.TrimSpace(c.Enterprise.Policy.PublicKeysPath) == "" {
			return errors.New("enterprise.policy.public_keys_path is required when enterprise.enabled=true")
		}
		if strings.TrimSpace(c.Enterprise.Policy.StatePath) == "" {
			return errors.New("enterprise.policy.state_path is required when enterprise.enabled=true")
		}
		if c.Enterprise.Assets.TTLHours <= 0 {
			return errors.New("enterprise.assets.ttl_hours must be > 0")
		}
		if c.Enterprise.Outbox.MaxRecords <= 0 {
			return errors.New("enterprise.outbox.max_records must be > 0")
		}
		if c.Enterprise.Outbox.MaxSizeMB <= 0 {
			return errors.New("enterprise.outbox.max_size_mb must be > 0")
		}
		if strings.TrimSpace(c.Enterprise.Identity.DeviceIDPath) == "" {
			return errors.New("enterprise.identity.device_id_path is required when enterprise.enabled=true")
		}
		if c.Enterprise.BYOCA.Enabled {
			if strings.TrimSpace(c.Enterprise.BYOCA.TrustChainPath) == "" {
				return errors.New("enterprise.byoca.trust_chain_path is required when enterprise.byoca.enabled=true")
			}
			mode := strings.ToLower(strings.TrimSpace(c.Enterprise.BYOCA.PrivateKeyMode))
			switch mode {
			case "kms", "hsm", "ephemeral":
			default:
				return errors.New("enterprise.byoca.private_key_mode must be one of kms/hsm/ephemeral")
			}
			if c.Enterprise.BYOCA.AllowLocalPrivateKeys {
				return errors.New("enterprise.byoca.allow_local_private_keys must remain false")
			}
			if strings.TrimSpace(c.Enterprise.BYOCA.LocalPrivateKeyPath) != "" {
				return errors.New("enterprise.byoca.local_private_key_path is not allowed")
			}
			if (mode == "kms" || mode == "hsm") && strings.TrimSpace(c.Enterprise.BYOCA.KMSSignEndpoint) == "" {
				return errors.New("enterprise.byoca.kms_sign_endpoint is required for kms/hsm mode")
			}
		}
	}
	if strings.TrimSpace(c.ControlPlane.Listen) == "" {
		return errors.New("control_plane.listen is required")
	}
	if strings.TrimSpace(c.ControlPlane.WebSocketPath) == "" {
		return errors.New("control_plane.websocket_path is required")
	}
	if !strings.HasPrefix(strings.TrimSpace(c.ControlPlane.WebSocketPath), "/") {
		return errors.New("control_plane.websocket_path must start with /")
	}
	if strings.TrimSpace(c.ControlPlane.AuditIngestPath) == "" {
		return errors.New("control_plane.audit_ingest_path is required")
	}
	if !strings.HasPrefix(strings.TrimSpace(c.ControlPlane.AuditIngestPath), "/") {
		return errors.New("control_plane.audit_ingest_path must start with /")
	}
	if c.ControlPlane.StaleAfterSeconds <= 0 {
		return errors.New("control_plane.stale_after_seconds must be > 0")
	}
	if c.ControlPlane.IngestMaxBatchRecords <= 0 {
		return errors.New("control_plane.ingest_max_batch_records must be > 0")
	}
	if c.ControlPlane.PublishAckTimeoutSeconds <= 0 {
		return errors.New("control_plane.publish_ack_timeout_seconds must be > 0")
	}
	if strings.TrimSpace(c.ControlPlane.PolicySigningKeyPath) == "" {
		return errors.New("control_plane.policy_signing_key_path is required")
	}
	return nil
}

func (c Config) SessionWindow() time.Duration {
	return time.Duration(c.Sessions.WindowSeconds) * time.Second
}

func (c Config) SessionTTL() time.Duration {
	return time.Duration(c.Sessions.SessionTTLMin) * time.Minute
}

func (c Config) PricingMaxStale() time.Duration {
	return time.Duration(c.Pricing.MaxStaleDays) * 24 * time.Hour
}

func (c Config) PricingRefreshInterval() time.Duration {
	return time.Duration(c.Pricing.RefreshSeconds) * time.Second
}

func (c Config) PricingRequestTimeout() time.Duration {
	return time.Duration(c.Pricing.RequestTimeoutSeconds) * time.Second
}

func (c Config) ApprovalTimeout() time.Duration {
	return time.Duration(c.Approval.TimeoutSeconds) * time.Second
}

func (c Config) SharedStateDriver() string {
	driver := strings.ToLower(strings.TrimSpace(c.Storage.SharedState.Driver))
	if driver == "" {
		return "sqlite"
	}
	return driver
}

func (c Config) SharedStateSQLitePath() string {
	if path := strings.TrimSpace(c.Storage.SharedState.SQLitePath); path != "" {
		return path
	}
	return strings.TrimSpace(c.Audit.SQLitePath)
}

func (c Config) SharedStatePostgresDSN() string {
	return strings.TrimSpace(c.Storage.SharedState.PostgresDSN)
}

func (c Config) CoordinationDriver() string {
	driver := strings.ToLower(strings.TrimSpace(c.Storage.Coordination.Driver))
	if driver == "" {
		return "memory"
	}
	return driver
}

func (c Config) CoordinationRedisURL() string {
	return strings.TrimSpace(c.Storage.Coordination.RedisURL)
}

func (c Config) CoordinationPrefix() string {
	prefix := strings.TrimSpace(c.Storage.Coordination.Prefix)
	if prefix == "" {
		return "indie:cluster"
	}
	return prefix
}

func (c Config) CoordinationLockTTL() time.Duration {
	seconds := c.Storage.Coordination.LockTTLSeconds
	if seconds <= 0 {
		seconds = 15
	}
	return time.Duration(seconds) * time.Second
}

func (c Config) SSEAnalyzerTimeout() time.Duration {
	return time.Duration(c.SSE.AnalyzerTimeoutMS) * time.Millisecond
}

func (c Config) EnterpriseEnabled() bool {
	return c.Enterprise.Enabled
}

func (c Config) EnterpriseConnectTimeout() time.Duration {
	seconds := c.Enterprise.ControlPlane.ConnectTimeoutSeconds
	if seconds <= 0 {
		seconds = 5
	}
	return time.Duration(seconds) * time.Second
}

func (c Config) EnterpriseHeartbeatInterval() time.Duration {
	seconds := c.Enterprise.ControlPlane.HeartbeatSeconds
	if seconds <= 0 {
		seconds = 30
	}
	return time.Duration(seconds) * time.Second
}

func (c Config) EnterpriseAccessTTL() time.Duration {
	hours := c.Enterprise.Tokens.AccessTTLHours
	if hours <= 0 {
		hours = 24
	}
	return time.Duration(hours) * time.Hour
}

func (c Config) EnterpriseRefreshBefore() time.Duration {
	mins := c.Enterprise.Tokens.RefreshBeforeMins
	if mins <= 0 {
		mins = 10
	}
	return time.Duration(mins) * time.Minute
}

func (c Config) EnterpriseAssetTTL() time.Duration {
	hours := c.Enterprise.Assets.TTLHours
	if hours <= 0 {
		hours = 12
	}
	return time.Duration(hours) * time.Hour
}

func (c Config) ControlPlaneStaleAfter() time.Duration {
	seconds := c.ControlPlane.StaleAfterSeconds
	if seconds <= 0 {
		seconds = 90
	}
	return time.Duration(seconds) * time.Second
}

func (c Config) ControlPlanePublishAckTimeout() time.Duration {
	seconds := c.ControlPlane.PublishAckTimeoutSeconds
	if seconds <= 0 {
		seconds = 30
	}
	return time.Duration(seconds) * time.Second
}

func (c Config) EnterpriseOutboxMaxBytes() int64 {
	maxMB := c.Enterprise.Outbox.MaxSizeMB
	if maxMB <= 0 {
		maxMB = 500
	}
	return maxMB * 1024 * 1024
}

func (c Config) EnterpriseClockSkew() time.Duration {
	seconds := c.Enterprise.Policy.MaxClockSkewSec
	if seconds <= 0 {
		seconds = 30
	}
	return time.Duration(seconds) * time.Second
}

func normalizeDeploymentMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", DeploymentModeSingleNode:
		return DeploymentModeSingleNode
	case DeploymentModeClusteredActiveNode:
		return DeploymentModeClusteredActiveNode
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func (c Config) DeploymentMode() string {
	return normalizeDeploymentMode(c.Deployment.Mode)
}

func (c Config) IsClusteredDeployment() bool {
	return c.DeploymentMode() == DeploymentModeClusteredActiveNode
}

func (c Config) NodeLocalChannels() []model.TrafficChannel {
	return []model.TrafficChannel{model.ChannelLIPC, model.ChannelHostGuard}
}

func (c Config) GatewayIngressChannels() []model.TrafficChannel {
	return []model.TrafficChannel{model.ChannelLHTTP, model.ChannelCHTTPS}
}

func (c Config) ChannelFailStrategy(channel model.TrafficChannel) model.FailStrategy {
	var strategy model.FailStrategy
	switch channel {
	case model.ChannelLHTTP:
		strategy = c.Channels.LHTTP.FailStrategy
	case model.ChannelCHTTPS:
		strategy = c.Channels.CHTTPS.FailStrategy
	case model.ChannelHostGuard:
		strategy = c.HostGuard.FailStrategy
	default:
		strategy = c.Channels.LIPC.FailStrategy
	}
	if strategy == "" {
		return c.FailStrategy
	}
	return strategy
}

func (c Config) ChannelEnabled(channel model.TrafficChannel) bool {
	switch channel {
	case model.ChannelLHTTP:
		return c.Channels.LHTTP.Enabled
	case model.ChannelCHTTPS:
		return c.Channels.CHTTPS.Enabled
	case model.ChannelHostGuard:
		return c.HostGuard.Enabled
	default:
		return c.Channels.LIPC.Enabled
	}
}

func applyPathDefaults(cfg *Config, configPath string) {
	base := filepath.Dir(configPath)
	if !filepath.IsAbs(cfg.PolicyFile) {
		cfg.PolicyFile = filepath.Join(base, cfg.PolicyFile)
	}
	if !filepath.IsAbs(cfg.Audit.SQLitePath) {
		cfg.Audit.SQLitePath = filepath.Join(base, cfg.Audit.SQLitePath)
	}
	if cfg.Storage.SharedState.SQLitePath != "" && !filepath.IsAbs(cfg.Storage.SharedState.SQLitePath) {
		cfg.Storage.SharedState.SQLitePath = filepath.Join(base, cfg.Storage.SharedState.SQLitePath)
	}
	if cfg.Pricing.File != "" && !filepath.IsAbs(cfg.Pricing.File) {
		cfg.Pricing.File = filepath.Join(base, cfg.Pricing.File)
	}
	if cfg.Channels.CHTTPS.AllowlistYAML != "" && !filepath.IsAbs(cfg.Channels.CHTTPS.AllowlistYAML) {
		cfg.Channels.CHTTPS.AllowlistYAML = filepath.Join(base, cfg.Channels.CHTTPS.AllowlistYAML)
	}
	if cfg.Channels.CHTTPS.CACertPath != "" && !filepath.IsAbs(cfg.Channels.CHTTPS.CACertPath) {
		cfg.Channels.CHTTPS.CACertPath = filepath.Join(base, cfg.Channels.CHTTPS.CACertPath)
	}
	if cfg.Channels.CHTTPS.CAKeyPath != "" && !filepath.IsAbs(cfg.Channels.CHTTPS.CAKeyPath) {
		cfg.Channels.CHTTPS.CAKeyPath = filepath.Join(base, cfg.Channels.CHTTPS.CAKeyPath)
	}
	if cfg.Enterprise.Tokens.RefreshTokenPath != "" && !filepath.IsAbs(cfg.Enterprise.Tokens.RefreshTokenPath) {
		cfg.Enterprise.Tokens.RefreshTokenPath = filepath.Join(base, cfg.Enterprise.Tokens.RefreshTokenPath)
	}
	if cfg.Enterprise.Policy.PublicKeysPath != "" && !filepath.IsAbs(cfg.Enterprise.Policy.PublicKeysPath) {
		cfg.Enterprise.Policy.PublicKeysPath = filepath.Join(base, cfg.Enterprise.Policy.PublicKeysPath)
	}
	if cfg.Enterprise.Policy.StatePath != "" && !filepath.IsAbs(cfg.Enterprise.Policy.StatePath) {
		cfg.Enterprise.Policy.StatePath = filepath.Join(base, cfg.Enterprise.Policy.StatePath)
	}
	if cfg.Enterprise.Identity.DeviceIDPath != "" && !filepath.IsAbs(cfg.Enterprise.Identity.DeviceIDPath) {
		cfg.Enterprise.Identity.DeviceIDPath = filepath.Join(base, cfg.Enterprise.Identity.DeviceIDPath)
	}
	if cfg.Enterprise.BYOCA.TrustChainPath != "" && !filepath.IsAbs(cfg.Enterprise.BYOCA.TrustChainPath) {
		cfg.Enterprise.BYOCA.TrustChainPath = filepath.Join(base, cfg.Enterprise.BYOCA.TrustChainPath)
	}
	if cfg.Enterprise.BYOCA.LocalPrivateKeyPath != "" && !filepath.IsAbs(cfg.Enterprise.BYOCA.LocalPrivateKeyPath) {
		cfg.Enterprise.BYOCA.LocalPrivateKeyPath = filepath.Join(base, cfg.Enterprise.BYOCA.LocalPrivateKeyPath)
	}
	if cfg.ControlPlane.PolicySigningKeyPath != "" && !filepath.IsAbs(cfg.ControlPlane.PolicySigningKeyPath) {
		cfg.ControlPlane.PolicySigningKeyPath = filepath.Join(base, cfg.ControlPlane.PolicySigningKeyPath)
	}
}

func normalizeProviderAliasValue(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "openai", "openai_compatible", "codex":
		return "openai"
	case "claude", "claude_code", "anthropic":
		return "claude"
	case "openrouter":
		return "openrouter"
	case "google", "gemini":
		return "google"
	case "deepseek":
		return "deepseek"
	case "qwen", "dashscope":
		return "qwen"
	case "xai", "grok":
		return "xai"
	case "cohere":
		return "cohere"
	default:
		return ""
	}
}
