package config

import (
	"errors"
	"fmt"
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
	Audit        AuditConfig        `yaml:"audit"`
	Console      ConsoleConfig      `yaml:"console"`
	Sessions     SessionConfig      `yaml:"sessions"`
	Pricing      PricingConfig      `yaml:"pricing"`
	Approval     ApprovalConfig     `yaml:"approval"`
	Cost         CostConfig         `yaml:"cost"`
	Semantic     SemanticConfig     `yaml:"semantic"`
}

type AuditConfig struct {
	SQLitePath    string `yaml:"sqlite_path"`
	RetentionDays int    `yaml:"retention_days"`
	MaxSizeGB     int64  `yaml:"max_size_gb"`
	Buffer        int    `yaml:"buffer"`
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
	TimeoutSeconds int `yaml:"timeout_seconds"`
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

func Default() Config {
	return Config{
		Mode:         "strict",
		FailStrategy: model.FailClosed,
		Protocol:     "openai_compatible",
		PolicyFile:   "./policy.default.yaml",
		Audit: AuditConfig{
			SQLitePath:    "./audit.db",
			RetentionDays: 30,
			MaxSizeGB:     5,
			Buffer:        2048,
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
			TimeoutSeconds: 60,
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
	}
}

func Load(path string) (Config, error) {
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
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	switch strings.ToLower(c.Mode) {
	case "strict", "observation", "manual_approval":
	default:
		return fmt.Errorf("invalid mode %q", c.Mode)
	}

	switch strings.ToLower(strings.TrimSpace(c.Protocol)) {
	case "", "openai", "openai_compatible", "claude", "claude_code":
	default:
		return fmt.Errorf("invalid protocol %q", c.Protocol)
	}

	switch c.FailStrategy {
	case model.FailClosed, model.FailOpen:
	default:
		return fmt.Errorf("invalid fail_strategy %q", c.FailStrategy)
	}

	if c.PolicyFile == "" {
		return errors.New("policy_file is required")
	}
	if c.Audit.SQLitePath == "" {
		return errors.New("audit.sqlite_path is required")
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

func applyPathDefaults(cfg *Config, configPath string) {
	base := filepath.Dir(configPath)
	if !filepath.IsAbs(cfg.PolicyFile) {
		cfg.PolicyFile = filepath.Join(base, cfg.PolicyFile)
	}
	if !filepath.IsAbs(cfg.Audit.SQLitePath) {
		cfg.Audit.SQLitePath = filepath.Join(base, cfg.Audit.SQLitePath)
	}
	if cfg.Pricing.File != "" && !filepath.IsAbs(cfg.Pricing.File) {
		cfg.Pricing.File = filepath.Join(base, cfg.Pricing.File)
	}
}
