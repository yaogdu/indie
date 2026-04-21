package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
	"indie/internal/transparenthelper"
)

const (
	transparentInterceptionDocumentKey = "onboarding.transparent_interception"
	transparentInterceptionVersionPath = "runtime://onboarding.transparent_interception"
)

var (
	transparentInterceptionChangedFields = []string{
		"onboarding.transparent_interception.enabled",
		"onboarding.transparent_interception.platform_mode",
		"onboarding.transparent_interception.fail_open_policy",
		"onboarding.transparent_interception.listener",
		"onboarding.transparent_interception.target_hosts",
		"onboarding.transparent_interception.status_hint",
	}
	transparentInterceptionHelperScriptPath     = filepath.Join("scripts", "transparent_interception.sh")
	transparentInterceptionHelperSocketPathFunc = transparenthelper.DefaultSocketPath
	transparentInterceptionHelperCallFunc       = transparenthelper.Call
	transparentInterceptionHelperStatusFunc     = runTransparentInterceptionHelperStatus
)

type transparentInterceptionRuntimeSnapshot struct {
	Enabled        bool     `json:"enabled"`
	PlatformMode   string   `json:"platform_mode,omitempty"`
	FailOpenPolicy string   `json:"fail_open_policy,omitempty"`
	Listener       string   `json:"listener,omitempty"`
	TargetHosts    []string `json:"target_hosts,omitempty"`
	StatusHint     string   `json:"status_hint,omitempty"`
}

type transparentInterceptionRuntimeStatus struct {
	State            string   `json:"state"`
	Platform         string   `json:"platform"`
	PlatformMode     string   `json:"platform_mode"`
	Supported        bool     `json:"supported"`
	ActivationReady  bool     `json:"activation_ready"`
	Listener         string   `json:"listener"`
	ListenerReady    bool     `json:"listener_ready"`
	HelperScript     string   `json:"helper_script"`
	HelperPresent    bool     `json:"helper_present"`
	HelperMessage    string   `json:"helper_message,omitempty"`
	HelperWarnings   []string `json:"helper_warnings,omitempty"`
	RulesActive      bool     `json:"rules_active"`
	LastHealthResult string   `json:"last_health_result,omitempty"`
	CAReady          bool     `json:"ca_ready"`
	TargetHosts      []string `json:"target_hosts,omitempty"`
	Reasons          []string `json:"reasons,omitempty"`
	StatusHint       string   `json:"status_hint,omitempty"`
}

type transparentInterceptionHelperStatus struct {
	OK           bool     `json:"ok"`
	Action       string   `json:"action,omitempty"`
	Platform     string   `json:"platform,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Listener     string   `json:"listener,omitempty"`
	HealthURL    string   `json:"health_url,omitempty"`
	HealthResult string   `json:"health_result,omitempty"`
	FailOpen     string   `json:"fail_open,omitempty"`
	RulesActive  bool     `json:"rules_active"`
	Message      string   `json:"message,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
	Commands     []string `json:"commands,omitempty"`
}

func defaultTransparentInterceptionSnapshot() transparentInterceptionRuntimeSnapshot {
	return normalizeTransparentInterceptionSnapshot(transparentInterceptionRuntimeSnapshot{
		Enabled:        false,
		PlatformMode:   "auto",
		FailOpenPolicy: "bypass",
		TargetHosts: []string{
			"api.openai.com",
			"auth.openai.com",
			"api.anthropic.com",
		},
	})
}

func normalizeTransparentInterceptionSnapshot(snapshot transparentInterceptionRuntimeSnapshot) transparentInterceptionRuntimeSnapshot {
	out := transparentInterceptionRuntimeSnapshot{
		Enabled:        snapshot.Enabled,
		PlatformMode:   strings.ToLower(strings.TrimSpace(snapshot.PlatformMode)),
		FailOpenPolicy: strings.ToLower(strings.TrimSpace(snapshot.FailOpenPolicy)),
		Listener:       strings.TrimSpace(snapshot.Listener),
		TargetHosts:    make([]string, 0, len(snapshot.TargetHosts)),
		StatusHint:     strings.TrimSpace(snapshot.StatusHint),
	}
	if out.PlatformMode == "" {
		out.PlatformMode = "auto"
	}
	if out.FailOpenPolicy == "" {
		out.FailOpenPolicy = "bypass"
	}
	seen := map[string]struct{}{}
	for _, host := range snapshot.TargetHosts {
		host = strings.ToLower(strings.TrimSpace(host))
		if host == "" {
			continue
		}
		if _, ok := seen[host]; ok {
			continue
		}
		seen[host] = struct{}{}
		out.TargetHosts = append(out.TargetHosts, host)
	}
	return out
}

func validateTransparentInterceptionSnapshot(snapshot transparentInterceptionRuntimeSnapshot) error {
	snapshot = normalizeTransparentInterceptionSnapshot(snapshot)
	switch snapshot.PlatformMode {
	case "auto", "macos_pf", "linux_iptables", "linux_nft":
	default:
		return fmt.Errorf("onboarding.transparent_interception.platform_mode %q is invalid", snapshot.PlatformMode)
	}
	switch snapshot.FailOpenPolicy {
	case "bypass", "remove":
	default:
		return fmt.Errorf("onboarding.transparent_interception.fail_open_policy %q is invalid", snapshot.FailOpenPolicy)
	}
	return nil
}

func saveTransparentInterceptionSnapshot(store *runtimeconfig.Store, snapshot transparentInterceptionRuntimeSnapshot) error {
	if store == nil {
		return fmt.Errorf("runtime config store is not enabled")
	}
	normalized := normalizeTransparentInterceptionSnapshot(snapshot)
	if err := validateTransparentInterceptionSnapshot(normalized); err != nil {
		return err
	}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", transparentInterceptionDocumentKey, err)
	}
	_, err = store.PutDocument(transparentInterceptionDocumentKey, string(payload))
	return err
}

func loadTransparentInterceptionSnapshot(store *runtimeconfig.Store) (transparentInterceptionRuntimeSnapshot, bool, error) {
	if store == nil {
		return transparentInterceptionRuntimeSnapshot{}, false, nil
	}
	doc, ok, err := store.GetDocument(transparentInterceptionDocumentKey)
	if err != nil || !ok {
		return transparentInterceptionRuntimeSnapshot{}, ok, err
	}
	var snapshot transparentInterceptionRuntimeSnapshot
	if err := json.Unmarshal([]byte(doc.Payload), &snapshot); err != nil {
		return transparentInterceptionRuntimeSnapshot{}, false, fmt.Errorf("decode %s: %w", transparentInterceptionDocumentKey, err)
	}
	normalized := normalizeTransparentInterceptionSnapshot(snapshot)
	if err := validateTransparentInterceptionSnapshot(normalized); err != nil {
		return transparentInterceptionRuntimeSnapshot{}, false, err
	}
	return normalized, true, nil
}

func buildTransparentInterceptionDashboardPayload(runtimeCfg config.Config, store *runtimeconfig.Store) (map[string]any, error) {
	snapshot := defaultTransparentInterceptionSnapshot()
	source := "compiled_default_config"
	if stored, ok, err := loadTransparentInterceptionSnapshot(store); err != nil {
		return nil, err
	} else if ok {
		snapshot = stored
		source = transparentInterceptionDocumentKey
	}
	status := evaluateTransparentInterceptionStatus(runtimeCfg, snapshot)
	result := map[string]any{
		"ok":           true,
		"document":     transparentInterceptionSnapshotMap(snapshot),
		"status":       transparentInterceptionStatusMap(status),
		"source":       source,
		"generated_at": time.Now().UTC().Format(time.RFC3339),
	}
	if store != nil {
		if versions, err := store.ListVersions(runtimeconfig.VersionFilter{Scope: runtimeconfig.ScopeConfig, Path: transparentInterceptionVersionPath, Limit: 1}); err == nil && len(versions) > 0 {
			version := versions[0]
			result["version"] = map[string]any{
				"id":             version.ID,
				"scope":          version.Scope,
				"path":           version.Path,
				"source":         version.Source,
				"summary":        version.Summary,
				"created_at":     version.CreatedAt.Format(time.RFC3339),
				"changed_fields": append([]string(nil), version.ChangedFields...),
				"applied_fields": append([]string(nil), version.AppliedFields...),
				"restart_fields": append([]string(nil), version.RestartFields...),
			}
		}
	}
	return result, nil
}

func decodeTransparentInterceptionDashboardPayload(input map[string]any) (transparentInterceptionRuntimeSnapshot, error) {
	candidate := any(input)
	if raw, ok := input["document"]; ok {
		candidate = raw
	}
	raw, err := json.Marshal(candidate)
	if err != nil {
		return transparentInterceptionRuntimeSnapshot{}, fmt.Errorf("marshal transparent interception payload: %w", err)
	}
	var snapshot transparentInterceptionRuntimeSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return transparentInterceptionRuntimeSnapshot{}, fmt.Errorf("decode transparent interception payload: %w", err)
	}
	normalized := normalizeTransparentInterceptionSnapshot(snapshot)
	if err := validateTransparentInterceptionSnapshot(normalized); err != nil {
		return transparentInterceptionRuntimeSnapshot{}, err
	}
	return normalized, nil
}

func resolveTransparentInterceptionMode(platform, configured string) string {
	mode := strings.ToLower(strings.TrimSpace(configured))
	if mode == "" || mode == "auto" {
		switch platform {
		case "darwin":
			return "macos_pf"
		case "linux":
			return "linux_iptables"
		default:
			return "unsupported"
		}
	}
	switch mode {
	case "macos_pf", "linux_iptables", "linux_nft":
		return mode
	default:
		return "unsupported"
	}
}

func runTransparentInterceptionHelperStatus(ctx context.Context, snapshot transparentInterceptionRuntimeSnapshot, mode, listener string) (transparentInterceptionHelperStatus, bool, error) {
	if status, invoked, err := callTransparentInterceptionHelper(ctx, "status", snapshot, mode, listener); invoked || err != nil {
		return status, invoked, err
	}
	helperScript := strings.TrimSpace(transparentInterceptionHelperScriptPath)
	if helperScript == "" {
		return transparentInterceptionHelperStatus{}, false, nil
	}
	if _, err := os.Stat(helperScript); err != nil {
		if os.IsNotExist(err) {
			return transparentInterceptionHelperStatus{}, false, nil
		}
		return transparentInterceptionHelperStatus{}, false, fmt.Errorf("stat transparent helper: %w", err)
	}
	args := []string{helperScript, "status", "--json"}
	if strings.TrimSpace(mode) != "" {
		args = append(args, "--mode", strings.TrimSpace(mode))
	}
	if strings.TrimSpace(listener) != "" {
		args = append(args, "--listener", strings.TrimSpace(listener))
	}
	if strings.TrimSpace(snapshot.FailOpenPolicy) != "" {
		args = append(args, "--fail-open", strings.TrimSpace(snapshot.FailOpenPolicy))
	}
	if len(snapshot.TargetHosts) > 0 {
		args = append(args, "--targets", strings.Join(snapshot.TargetHosts, ","))
	}
	cmd := exec.CommandContext(ctx, "bash", args...)
	output, err := cmd.Output()
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		if err != nil {
			return transparentInterceptionHelperStatus{}, true, fmt.Errorf("run transparent helper: %w", err)
		}
		return transparentInterceptionHelperStatus{}, true, fmt.Errorf("transparent helper returned empty output")
	}
	var status transparentInterceptionHelperStatus
	if decodeErr := json.Unmarshal([]byte(trimmed), &status); decodeErr != nil {
		if err != nil {
			return transparentInterceptionHelperStatus{}, true, fmt.Errorf("decode transparent helper output: %w", err)
		}
		return transparentInterceptionHelperStatus{}, true, fmt.Errorf("decode transparent helper output: %w", decodeErr)
	}
	return status, true, nil
}

func callTransparentInterceptionHelper(ctx context.Context, action string, snapshot transparentInterceptionRuntimeSnapshot, mode, listener string) (transparentInterceptionHelperStatus, bool, error) {
	if transparentInterceptionHelperSocketPathFunc == nil || transparentInterceptionHelperCallFunc == nil {
		return transparentInterceptionHelperStatus{}, false, nil
	}
	socketPath := strings.TrimSpace(transparentInterceptionHelperSocketPathFunc())
	if socketPath == "" || !fileExists(socketPath) {
		return transparentInterceptionHelperStatus{}, false, nil
	}
	result, err := transparentInterceptionHelperCallFunc(ctx, socketPath, action, transparenthelper.Request{
		Mode:     strings.TrimSpace(mode),
		Listener: strings.TrimSpace(listener),
		Targets:  append([]string(nil), snapshot.TargetHosts...),
		FailOpen: strings.TrimSpace(snapshot.FailOpenPolicy),
	})
	if err != nil {
		return transparentInterceptionHelperStatus{}, true, err
	}
	return transparentInterceptionHelperStatus{
		OK:           result.OK,
		Action:       result.Action,
		Platform:     result.Platform,
		Mode:         result.Mode,
		Listener:     result.Listener,
		HealthURL:    result.HealthURL,
		HealthResult: result.HealthResult,
		FailOpen:     result.FailOpen,
		RulesActive:  result.RulesActive,
		Message:      result.Message,
		Warnings:     append([]string(nil), result.Warnings...),
		Commands:     append([]string(nil), result.Commands...),
	}, true, nil
}

func transparentInterceptionHelperPresent() bool {
	if transparentInterceptionHelperSocketPathFunc != nil {
		if socketPath := strings.TrimSpace(transparentInterceptionHelperSocketPathFunc()); socketPath != "" && fileExists(socketPath) {
			return true
		}
	}
	helperScript := strings.TrimSpace(transparentInterceptionHelperScriptPath)
	return helperScript != "" && fileExists(helperScript)
}

func transparentInterceptionLocallyReady(runtimeCfg config.Config, snapshot transparentInterceptionRuntimeSnapshot) bool {
	listener := strings.TrimSpace(snapshot.Listener)
	if listener == "" {
		listener = strings.TrimSpace(runtimeCfg.Channels.CHTTPS.Listen)
	}
	if listener == "" || len(snapshot.TargetHosts) == 0 {
		return false
	}
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return false
	}
	if !runtimeCfg.Channels.CHTTPS.Enabled || !runtimeCfg.Channels.CHTTPS.MITMEnabled {
		return false
	}
	if !fileExists(runtimeCfg.Channels.CHTTPS.CACertPath) || !fileExists(runtimeCfg.Channels.CHTTPS.CAKeyPath) {
		return false
	}
	return true
}

func reconcileTransparentInterceptionHelper(ctx context.Context, runtimeCfg config.Config, snapshot transparentInterceptionRuntimeSnapshot) (bool, error) {
	mode := resolveTransparentInterceptionMode(runtime.GOOS, snapshot.PlatformMode)
	listener := strings.TrimSpace(snapshot.Listener)
	if listener == "" {
		listener = strings.TrimSpace(runtimeCfg.Channels.CHTTPS.Listen)
	}
	action := "disable"
	if snapshot.Enabled && transparentInterceptionLocallyReady(runtimeCfg, snapshot) {
		action = "enable"
	}
	status, invoked, err := callTransparentInterceptionHelper(ctx, action, snapshot, mode, listener)
	if err != nil {
		return invoked, err
	}
	if !invoked {
		return false, nil
	}
	if !status.OK {
		message := strings.TrimSpace(status.Message)
		if message == "" {
			message = "helper_apply_failed"
		}
		return true, fmt.Errorf("transparent helper %s failed: %s", action, message)
	}
	return true, nil
}

func evaluateTransparentInterceptionStatus(runtimeCfg config.Config, snapshot transparentInterceptionRuntimeSnapshot) transparentInterceptionRuntimeStatus {
	snapshot = normalizeTransparentInterceptionSnapshot(snapshot)
	platform := runtime.GOOS
	supported := platform == "darwin" || platform == "linux"
	mode := resolveTransparentInterceptionMode(platform, snapshot.PlatformMode)
	listener := snapshot.Listener
	if listener == "" {
		listener = strings.TrimSpace(runtimeCfg.Channels.CHTTPS.Listen)
	}
	helperScript := strings.TrimSpace(transparentInterceptionHelperScriptPath)
	helperPresent := transparentInterceptionHelperPresent()
	caReady := fileExists(runtimeCfg.Channels.CHTTPS.CACertPath) && fileExists(runtimeCfg.Channels.CHTTPS.CAKeyPath)
	listenerReady := runtimeCfg.Channels.CHTTPS.Enabled && runtimeCfg.Channels.CHTTPS.MITMEnabled && listener != ""
	reasons := make([]string, 0, 6)
	if !supported {
		reasons = append(reasons, "platform_not_supported")
	}
	if !runtimeCfg.Channels.CHTTPS.Enabled {
		reasons = append(reasons, "c_https_disabled")
	}
	if !runtimeCfg.Channels.CHTTPS.MITMEnabled {
		reasons = append(reasons, "c_https_mitm_disabled")
	}
	if !caReady {
		reasons = append(reasons, "ca_material_missing")
	}
	if !helperPresent {
		reasons = append(reasons, "helper_script_missing")
	}

	helperStatus := transparentInterceptionHelperStatus{}
	if helperPresent && transparentInterceptionHelperStatusFunc != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		status, invoked, err := transparentInterceptionHelperStatusFunc(ctx, snapshot, mode, listener)
		if err != nil {
			helperStatus.Message = err.Error()
			reasons = append(reasons, "helper_status_error")
		} else if invoked {
			helperStatus = status
			if !status.OK {
				reason := strings.TrimSpace(status.Message)
				if reason == "" {
					reason = "helper_status_not_ready"
				}
				reasons = append(reasons, "helper:"+reason)
			}
		}
	}

	activationReady := supported && listenerReady && caReady && helperPresent && helperStatus.OK
	state := "disabled"
	if snapshot.Enabled && !supported {
		state = "unsupported"
	} else if snapshot.Enabled && activationReady && helperStatus.RulesActive {
		state = "active"
	} else if snapshot.Enabled && activationReady {
		state = "ready"
	} else if snapshot.Enabled {
		state = "degraded"
	}
	return transparentInterceptionRuntimeStatus{
		State:            state,
		Platform:         platform,
		PlatformMode:     mode,
		Supported:        supported,
		ActivationReady:  activationReady,
		Listener:         listener,
		ListenerReady:    listenerReady,
		HelperScript:     helperScript,
		HelperPresent:    helperPresent,
		HelperMessage:    strings.TrimSpace(helperStatus.Message),
		HelperWarnings:   append([]string(nil), helperStatus.Warnings...),
		RulesActive:      helperStatus.RulesActive,
		LastHealthResult: strings.TrimSpace(helperStatus.HealthResult),
		CAReady:          caReady,
		TargetHosts:      append([]string(nil), snapshot.TargetHosts...),
		Reasons:          reasons,
		StatusHint:       snapshot.StatusHint,
	}
}

func fileExists(path string) bool {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return false
	}
	_, err := os.Stat(trimmed)
	return err == nil
}

func transparentInterceptionSnapshotMap(snapshot transparentInterceptionRuntimeSnapshot) map[string]any {
	normalized := normalizeTransparentInterceptionSnapshot(snapshot)
	raw, err := json.Marshal(normalized)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func transparentInterceptionStatusMap(status transparentInterceptionRuntimeStatus) map[string]any {
	raw, err := json.Marshal(status)
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}
