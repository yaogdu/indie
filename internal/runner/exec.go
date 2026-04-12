package runner

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"encoding/hex"

	"github.com/fsnotify/fsnotify"

	"indie/internal/approval"
	"indie/internal/audit"
	"indie/internal/auth"
	"indie/internal/config"
	"indie/internal/cost"
	"indie/internal/dashboard"
	"indie/internal/metrics"
	"indie/internal/model"
	"indie/internal/policy"
	"indie/internal/pricing"
	"indie/internal/process"
	"indie/internal/protocol/codec"
	"indie/internal/semantic"
	"indie/internal/session"
	"indie/internal/ulog"
)

var sensitivePattern = regexp.MustCompile(`(?i)(api[_-]?key|sk-[a-z0-9]{20,}|AKIA[0-9A-Z]{16})`)

type runtimeState struct {
	mu     sync.RWMutex
	cfg    config.Config
	policy *policy.Engine
}

func newRuntimeState(cfg config.Config, pe *policy.Engine) *runtimeState {
	return &runtimeState{
		cfg:    cfg,
		policy: pe,
	}
}

func (s *runtimeState) Snapshot() (config.Config, *policy.Engine) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg, s.policy
}

func (s *runtimeState) Config() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *runtimeState) Update(cfg config.Config, pe *policy.Engine) {
	s.mu.Lock()
	s.cfg = cfg
	s.policy = pe
	s.mu.Unlock()
}

func (s *runtimeState) SetAccessToken(token string) {
	s.mu.Lock()
	s.cfg.Console.AccessToken = token
	s.mu.Unlock()
}

func RunExec(ctx context.Context, configPath string, cfg config.Config, childCmd []string) error {
	if len(childCmd) == 0 {
		return errors.New("missing child command")
	}

	var generated bool
	cfg, generated, err := ensureAccessToken(cfg, "")
	if err != nil {
		return err
	}
	if generated {
		tokenPath, writeErr := writeGeneratedTokenFile(configPath, cfg.Console.AccessToken)
		if writeErr != nil {
			ulog.Warn("dashboard_token_write_failed", "error", writeErr.Error())
		}
		ulog.Info("dashboard_token_generated",
			"access_token_fingerprint", tokenFingerprint(cfg.Console.AccessToken),
			"token_file", tokenPath,
		)
	}

	pe, err := policy.NewEngine(cfg.PolicyFile)
	if err != nil {
		return fmt.Errorf("init policy engine: %w", err)
	}
	state := newRuntimeState(cfg, pe)

	ss := session.NewStore(session.Options{
		Window:          cfg.SessionWindow(),
		TTL:             cfg.SessionTTL(),
		MaxSessions:     cfg.Sessions.MaxSessions,
		MaxEventsWindow: cfg.Sessions.MaxEventsWindow,
	})
	defer ss.Close()

	metric := metrics.NewEngine()
	approvals, err := approval.NewStoreWithSQLite(cfg.Audit.SQLitePath)
	if err != nil {
		ulog.Warn("approval_store_fallback", "error", err.Error())
		approvals = approval.NewStore()
	}
	defer approvals.Close()

	auditLogger, err := audit.NewLogger(
		cfg.Audit.SQLitePath,
		cfg.Audit.Buffer,
		cfg.Audit.RetentionDays,
		cfg.Audit.MaxSizeGB,
	)
	if err != nil {
		return fmt.Errorf("init audit logger: %w", err)
	}
	defer func() {
		_ = auditLogger.Close(context.Background())
	}()

	if warning, err := pricing.WarnIfStale(cfg.Pricing.File, cfg.PricingMaxStale()); err == nil && warning != "" {
		ulog.Warn("pricing_warning", "warning", warning)
	}
	rates, rateWarning, err := pricing.LoadRates(cfg.Pricing.File, cfg.PricingMaxStale(), pricing.ModelRate{
		InputPer1KUSD:  cfg.Cost.DefaultInputPer1K,
		OutputPer1KUSD: cfg.Cost.DefaultOutputPer1K,
	})
	if err != nil {
		return fmt.Errorf("load pricing rates: %w", err)
	}
	if rateWarning != "" {
		ulog.Warn("pricing_warning", "warning", rateWarning)
	}
	costEngine := cost.NewEngine(cost.Options{
		Config:      toCostConfig(cfg.Cost),
		SessionTTL:  cfg.SessionTTL(),
		MaxSessions: cfg.Sessions.MaxSessions,
		Rates:       rates,
	})
	defer costEngine.Close()

	stopPricingSync, err := pricing.StartRemoteSync(ctx, pricing.RemoteSyncOptions{
		Config: pricing.RemoteConfig{
			URL:             cfg.Pricing.RemoteURL,
			Timeout:         cfg.PricingRequestTimeout(),
			SignatureKey:    cfg.Pricing.SignatureHMACKey,
			SignatureHeader: cfg.Pricing.SignatureHeader,
			PersistFile:     cfg.Pricing.File,
		},
		Interval: cfg.PricingRefreshInterval(),
		MaxAge:   cfg.PricingMaxStale(),
		Fallback: pricing.ModelRate{
			InputPer1KUSD:  cfg.Cost.DefaultInputPer1K,
			OutputPer1KUSD: cfg.Cost.DefaultOutputPer1K,
		},
		OnUpdate: func(updated pricing.Rates) {
			costEngine.UpdateRates(updated)
		},
		OnWarn: func(msg string) {
			ulog.Warn("pricing_warning", "warning", msg)
		},
	})
	if err != nil {
		return fmt.Errorf("init pricing remote sync: %w", err)
	}
	defer stopPricingSync()

	semanticEngine := semantic.NewEngine(semantic.Options{
		Config:      toSemanticConfig(cfg.Semantic),
		QueueSize:   cfg.Semantic.QueueSize,
		Workers:     cfg.Semantic.Workers,
		SessionTTL:  cfg.SessionTTL(),
		MaxSessions: cfg.Sessions.MaxSessions,
		OnBlock: func(alert semantic.Alert) {
			auditLogger.Log(model.AuditEvent{
				Timestamp: alert.Timestamp,
				RequestID: alert.RequestID,
				SessionID: alert.SessionID,
				Method:    "semantic/drift",
				ToolName:  alert.ToolName,
				Decision:  model.Deny,
				Reason:    "SEMANTIC_DRIFT:" + alert.Reason,
				LatencyMs: 0,
			})
		},
	})
	defer semanticEngine.Close()

	if cfg.Console.Listen != "" && !strings.HasPrefix(cfg.Console.Listen, "127.0.0.1:") && cfg.Console.AccessToken == "" {
		ulog.Warn("dashboard_auth_warning", "reason", "dashboard is not localhost-only and access_token is empty")
	}

	var dash *dashboard.Server
	if cfg.Console.Listen != "" {
		dash = dashboard.NewServer(cfg.Console.Listen, cfg.Console.AccessToken, metric, auditLogger, approvals, costEngine, semanticEngine)
		dash.SetRotateHook(func(token string) {
			state.SetAccessToken(token)
			ulog.Info("dashboard_token_rotated")
		})
		go func() {
			if err := dash.Start(ctx); err != nil {
				ulog.Error("dashboard_error", "error", err.Error())
			}
		}()
	}

	cleanupReloader, err := startConfigReloader(ctx, configPath, state, dash, costEngine, semanticEngine)
	if err != nil {
		ulog.Warn("config_hot_reload_disabled", "error", err.Error())
	} else {
		defer cleanupReloader()
	}

	child, err := process.Start(childCmd[0], childCmd[1:])
	if err != nil {
		return fmt.Errorf("start child process: %w", err)
	}

	wireCodec, err := codec.New(cfg.Protocol)
	if err != nil {
		return err
	}

	outWriter := newFrameWriter(os.Stdout, wireCodec)
	terminateChild := sync.OnceValue(func() struct{} {
		_ = process.Terminate(child, 3*time.Second)
		return struct{}{}
	})

	proxyErrCh := make(chan error, 2)
	waitErrCh := make(chan error, 1)
	go func() {
		proxyErrCh <- forwardClientToChild(ctx, state, ss, metric, auditLogger, approvals, costEngine, semanticEngine, func() {
			_ = terminateChild()
		}, wireCodec, outWriter, child.Stdin, os.Stdin)
	}()
	go func() {
		proxyErrCh <- forwardChildToClient(wireCodec, outWriter, child.Stdout)
	}()
	go func() {
		waitErrCh <- process.Wait(child)
	}()

	completedProxy := 0
	for {
		select {
		case <-ctx.Done():
			_ = process.Terminate(child, 3*time.Second)
			return ctx.Err()
		case err := <-proxyErrCh:
			completedProxy++
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
				_ = process.Terminate(child, 3*time.Second)
				return err
			}
			if completedProxy == 2 {
				select {
				case werr := <-waitErrCh:
					return werr
				case <-time.After(2 * time.Second):
					_ = process.Terminate(child, 3*time.Second)
					return nil
				}
			}
		case err := <-waitErrCh:
			if err == nil || errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func startConfigReloader(
	ctx context.Context,
	configPath string,
	state *runtimeState,
	dash *dashboard.Server,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
) (func(), error) {
	if configPath == "" {
		return func() {}, nil
	}
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		return nil, err
	}
	absConfigPath = normalizePath(absConfigPath)

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	watchedDirs := make(map[string]struct{}, 4)
	addWatchDir := func(path string) error {
		if path == "" {
			return nil
		}
		path = normalizePath(path)
		dir := filepath.Dir(path)
		if _, ok := watchedDirs[dir]; ok {
			return nil
		}
		if err := watcher.Add(dir); err != nil {
			return err
		}
		watchedDirs[dir] = struct{}{}
		return nil
	}

	curCfg := state.Config()
	if err := addWatchDir(absConfigPath); err != nil {
		_ = watcher.Close()
		return nil, err
	}
	if err := addWatchDir(curCfg.PolicyFile); err != nil {
		_ = watcher.Close()
		return nil, err
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGUSR1)

	triggerReload := func(source string) {
		oldCfg := state.Config()
		newCfg, err := config.Load(absConfigPath)
		if err != nil {
			ulog.Warn("hot_reload_failed", "source", source, "error", err.Error())
			return
		}
		newCfg, generated, err := ensureAccessToken(newCfg, oldCfg.Console.AccessToken)
		if err != nil {
			ulog.Warn("hot_reload_failed", "source", source, "error", err.Error())
			return
		}
		effectiveCfg, ignored := applyHotReloadWhitelist(oldCfg, newCfg)
		for _, item := range ignored {
			ulog.Info("hot_reload_ignored", "field", item)
		}

		newPolicy, err := policy.NewEngine(effectiveCfg.PolicyFile)
		if err != nil {
			ulog.Warn("hot_reload_failed", "source", source, "error", err.Error())
			return
		}

		state.Update(effectiveCfg, newPolicy)
		if costEngine != nil {
			costEngine.UpdateConfig(toCostConfig(effectiveCfg.Cost))
			rates, _, rateErr := pricing.LoadRates(effectiveCfg.Pricing.File, effectiveCfg.PricingMaxStale(), pricing.ModelRate{
				InputPer1KUSD:  effectiveCfg.Cost.DefaultInputPer1K,
				OutputPer1KUSD: effectiveCfg.Cost.DefaultOutputPer1K,
			})
			if rateErr == nil {
				costEngine.UpdateRates(rates)
			}
		}
		if semanticEngine != nil {
			semanticEngine.UpdateConfig(toSemanticConfig(effectiveCfg.Semantic))
		}
		if dash != nil {
			dash.SetAccessToken(effectiveCfg.Console.AccessToken)
		}
		_ = addWatchDir(effectiveCfg.PolicyFile)

		if generated {
			tokenPath, writeErr := writeGeneratedTokenFile(absConfigPath, effectiveCfg.Console.AccessToken)
			if writeErr != nil {
				ulog.Warn("dashboard_token_write_failed", "error", writeErr.Error())
			}
			ulog.Info("hot_reload_dashboard_token_generated",
				"access_token_fingerprint", tokenFingerprint(effectiveCfg.Console.AccessToken),
				"token_file", tokenPath,
			)
		}
		ulog.Info("config_reloaded", "config_path", absConfigPath, "source", source)
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-sigCh:
				if !ok {
					continue
				}
				triggerReload("sigusr1")
			case ev, ok := <-watcher.Events:
				if !ok {
					return
				}
				if ev.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) == 0 {
					continue
				}
				cfg := state.Config()
				evPath := normalizePath(ev.Name)
				if evPath == normalizePath(absConfigPath) || evPath == normalizePath(cfg.PolicyFile) {
					triggerReload("fsnotify")
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				ulog.Warn("hot_reload_watcher_error", "error", err.Error())
			}
		}
	}()

	cleanup := func() {
		signal.Stop(sigCh)
		_ = watcher.Close()
	}
	return cleanup, nil
}

func normalizePath(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return filepath.Clean(path)
}

func ensureAccessToken(cfg config.Config, fallback string) (config.Config, bool, error) {
	if cfg.Console.Listen == "" {
		return cfg, false, nil
	}
	if cfg.Console.AccessToken != "" || !cfg.Console.AutoGenerateToken {
		return cfg, false, nil
	}
	if fallback != "" {
		cfg.Console.AccessToken = fallback
		return cfg, false, nil
	}
	token, err := auth.GenerateToken(32)
	if err != nil {
		return cfg, false, err
	}
	cfg.Console.AccessToken = token
	return cfg, true, nil
}

func tokenFingerprint(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:8])
}

func writeGeneratedTokenFile(configPath, token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	absConfigPath, err := filepath.Abs(configPath)
	if err != nil {
		return "", err
	}
	tokenPath := filepath.Join(filepath.Dir(absConfigPath), ".indie_dashboard_token")
	if err := os.WriteFile(tokenPath, []byte(token+"\n"), 0o600); err != nil {
		return "", err
	}
	return tokenPath, nil
}

// applyHotReloadWhitelist restricts runtime changes to a known-safe subset.
// Dynamic fields:
// - mode / fail_strategy
// - policy_file and its content
// - approval.timeout_seconds
// - console.access_token / console.auto_generate_token
// - cost.enabled / task_budget_usd / terminate_on_exceed / default rates
// - semantic.enabled / semantic window + thresholds / llm scoring parameters
// Static-only (restart required): protocol, pricing remote sync parameters.
func applyHotReloadWhitelist(oldCfg, newCfg config.Config) (config.Config, []string) {
	merged := oldCfg
	ignored := make([]string, 0, 8)

	merged.Mode = newCfg.Mode
	merged.FailStrategy = newCfg.FailStrategy
	merged.PolicyFile = newCfg.PolicyFile
	merged.Approval = newCfg.Approval
	merged.Console.AccessToken = newCfg.Console.AccessToken
	merged.Console.AutoGenerateToken = newCfg.Console.AutoGenerateToken
	merged.Cost = newCfg.Cost
	merged.Semantic.Enabled = newCfg.Semantic.Enabled
	merged.Semantic.WindowSeconds = newCfg.Semantic.WindowSeconds
	merged.Semantic.RiskThreshold = newCfg.Semantic.RiskThreshold
	merged.Semantic.RiskyBurst = newCfg.Semantic.RiskyBurst
	merged.Semantic.LLMEnabled = newCfg.Semantic.LLMEnabled
	merged.Semantic.LLMEndpoint = newCfg.Semantic.LLMEndpoint
	merged.Semantic.LLMModel = newCfg.Semantic.LLMModel
	merged.Semantic.LLMAPIKey = newCfg.Semantic.LLMAPIKey
	merged.Semantic.LLMTimeoutMS = newCfg.Semantic.LLMTimeoutMS
	merged.Semantic.LLMMinHeuristicScore = newCfg.Semantic.LLMMinHeuristicScore
	merged.Semantic.LLMScoreWeight = newCfg.Semantic.LLMScoreWeight

	if oldCfg.Console.Listen != newCfg.Console.Listen {
		ignored = append(ignored, "console.listen")
	}
	if oldCfg.Audit.SQLitePath != newCfg.Audit.SQLitePath {
		ignored = append(ignored, "audit.sqlite_path")
	}
	if oldCfg.Audit.Buffer != newCfg.Audit.Buffer {
		ignored = append(ignored, "audit.buffer")
	}
	if oldCfg.Audit.RetentionDays != newCfg.Audit.RetentionDays {
		ignored = append(ignored, "audit.retention_days")
	}
	if oldCfg.Audit.MaxSizeGB != newCfg.Audit.MaxSizeGB {
		ignored = append(ignored, "audit.max_size_gb")
	}
	if oldCfg.Sessions.WindowSeconds != newCfg.Sessions.WindowSeconds {
		ignored = append(ignored, "sessions.window_seconds")
	}
	if oldCfg.Sessions.MaxSessions != newCfg.Sessions.MaxSessions {
		ignored = append(ignored, "sessions.max_sessions")
	}
	if oldCfg.Sessions.SessionTTLMin != newCfg.Sessions.SessionTTLMin {
		ignored = append(ignored, "sessions.session_ttl_min")
	}
	if oldCfg.Sessions.MaxEventsWindow != newCfg.Sessions.MaxEventsWindow {
		ignored = append(ignored, "sessions.max_events_window")
	}
	if oldCfg.Pricing.File != newCfg.Pricing.File {
		ignored = append(ignored, "pricing.file")
	}
	if oldCfg.Pricing.MaxStaleDays != newCfg.Pricing.MaxStaleDays {
		ignored = append(ignored, "pricing.max_stale_days")
	}
	if oldCfg.Pricing.RemoteURL != newCfg.Pricing.RemoteURL {
		ignored = append(ignored, "pricing.remote_url")
	}
	if oldCfg.Pricing.RefreshSeconds != newCfg.Pricing.RefreshSeconds {
		ignored = append(ignored, "pricing.refresh_seconds")
	}
	if oldCfg.Pricing.RequestTimeoutSeconds != newCfg.Pricing.RequestTimeoutSeconds {
		ignored = append(ignored, "pricing.request_timeout_seconds")
	}
	if oldCfg.Pricing.SignatureHeader != newCfg.Pricing.SignatureHeader {
		ignored = append(ignored, "pricing.signature_header")
	}
	if oldCfg.Pricing.SignatureHMACKey != newCfg.Pricing.SignatureHMACKey {
		ignored = append(ignored, "pricing.signature_hmac_key")
	}
	if oldCfg.Protocol != newCfg.Protocol {
		ignored = append(ignored, "protocol")
	}
	if oldCfg.Semantic.QueueSize != newCfg.Semantic.QueueSize {
		ignored = append(ignored, "semantic.queue_size")
	}
	if oldCfg.Semantic.Workers != newCfg.Semantic.Workers {
		ignored = append(ignored, "semantic.workers")
	}
	return merged, ignored
}

func forwardClientToChild(
	ctx context.Context,
	state *runtimeState,
	ss *session.Store,
	metric *metrics.Engine,
	auditLogger *audit.Logger,
	approvals *approval.Store,
	costEngine *cost.Engine,
	semanticEngine *semantic.Engine,
	terminateChild func(),
	wireCodec codec.Codec,
	clientWriter *frameWriter,
	childIn io.WriteCloser,
	in io.Reader,
) error {
	reader := bufio.NewReader(in)
	childWriter := bufio.NewWriter(childIn)
	defer func() {
		_ = childWriter.Flush()
		_ = childIn.Close()
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		payload, err := wireCodec.ReadPayload(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}

		cfg, pe := state.Snapshot()
		inReq, err := parseInboundRequest(cfg.Protocol, payload)
		if err != nil {
			if cfg.FailStrategy == model.FailClosed {
				return fmt.Errorf("decode request payload: %w", err)
			}
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				return err
			}
			if err := childWriter.Flush(); err != nil {
				return err
			}
			continue
		}
		if inReq == nil || inReq.Call == nil {
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				return err
			}
			if err := childWriter.Flush(); err != nil {
				return err
			}
			continue
		}

		call := inReq.Call
		sensitive := sensitivePattern.Match(payload)
		sctx := ss.Record(call.SessionID, call.ToolName, call.Resource, sensitive, time.Now())

		metric.Observe(metrics.EventToolCall)
		observationMode := strings.EqualFold(cfg.Mode, "observation")

		denyCurrent := func(reason string, latency time.Duration) error {
			metric.Observe(metrics.EventDenied)
			auditLogger.Log(model.AuditEvent{
				Timestamp: time.Now(),
				RequestID: call.RequestID,
				SessionID: call.SessionID,
				Method:    call.Method,
				ToolName:  call.ToolName,
				Decision:  model.Deny,
				Reason:    reason,
				LatencyMs: latency.Milliseconds(),
			})
			ulog.Warn("tool_call_denied",
				"request_id", call.RequestID,
				"session_id", call.SessionID,
				"tool_name", call.ToolName,
				"decision", model.Deny,
				"reason", reason,
				"latency_ms", latency.Milliseconds(),
			)
			if !inReq.HasResponse {
				return nil
			}
			return clientWriter.Write(denyPayload(cfg.Protocol, inReq.ResponseID, reason))
		}

		forwardAllowed := func(allowReason string, latency time.Duration) error {
			if costEngine != nil {
				costResult := costEngine.Observe(call)
				if costResult.OverBudget && !observationMode {
					reason := "COST_BUDGET_EXCEEDED"
					if cfg.Cost.TerminateOnExceed && terminateChild != nil {
						reason = "COST_BUDGET_EXCEEDED_TERMINATED"
						go terminateChild()
					}
					return denyCurrent(reason, latency)
				}
			}
			if semanticEngine != nil {
				semanticEngine.Submit(call, sctx)
			}

			auditLogger.Log(model.AuditEvent{
				Timestamp: time.Now(),
				RequestID: call.RequestID,
				SessionID: call.SessionID,
				Method:    call.Method,
				ToolName:  call.ToolName,
				Decision:  model.Allow,
				Reason:    allowReason,
				LatencyMs: latency.Milliseconds(),
			})
			ulog.Info("tool_call_allowed",
				"request_id", call.RequestID,
				"session_id", call.SessionID,
				"tool_name", call.ToolName,
				"decision", model.Allow,
				"reason", allowReason,
				"latency_ms", latency.Milliseconds(),
			)
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				return err
			}
			return childWriter.Flush()
		}

		if !observationMode {
			if semanticEngine != nil {
				if blocked, reason := semanticEngine.IsBlocked(call.SessionID); blocked {
					if reason == "" {
						reason = "SEMANTIC_DRIFT_BLOCKED"
					}
					if err := denyCurrent("SEMANTIC_DRIFT_BLOCKED: "+reason, 0); err != nil {
						return err
					}
					continue
				}
			}
			if costEngine != nil {
				if blocked, _ := costEngine.IsBlocked(call.SessionID); blocked {
					if err := denyCurrent("COST_BUDGET_EXCEEDED", 0); err != nil {
						return err
					}
					continue
				}
			}
		}

		start := time.Now()
		decision, reason, evalErr := model.Deny, "SEC-POLICY-000", error(nil)
		if pe == nil {
			evalErr = errors.New("nil policy engine")
		} else {
			decision, reason, evalErr = pe.Evaluate(ctx, call, sctx)
		}
		latency := time.Since(start)

		if evalErr != nil {
			if cfg.FailStrategy == model.FailOpen {
				decision = model.Allow
				reason = "SEC-FAIL-OPEN"
			} else {
				decision = model.Deny
				reason = "SEC-FAIL-CLOSED"
			}
		}

		if observationMode {
			if costEngine != nil {
				_ = costEngine.Observe(call)
			}
			if semanticEngine != nil {
				semanticEngine.Submit(call, sctx)
			}
			auditLogger.Log(model.AuditEvent{
				Timestamp: time.Now(),
				RequestID: call.RequestID,
				SessionID: call.SessionID,
				Method:    call.Method,
				ToolName:  call.ToolName,
				Decision:  decision,
				Reason:    "OBSERVE:" + reason,
				LatencyMs: latency.Milliseconds(),
			})
			ulog.Info("tool_call_observed",
				"request_id", call.RequestID,
				"session_id", call.SessionID,
				"tool_name", call.ToolName,
				"decision", decision,
				"reason", reason,
				"latency_ms", latency.Milliseconds(),
			)
			if err := wireCodec.WritePayload(childWriter, payload); err != nil {
				return err
			}
			if err := childWriter.Flush(); err != nil {
				return err
			}
			continue
		}

		if decision == model.Allow {
			if err := forwardAllowed(reason, latency); err != nil {
				return err
			}
			continue
		}

		if decision == model.Approve {
			pending, err := approvals.Create(call, reason, cfg.ApprovalTimeout())
			if err != nil {
				decision = model.Deny
				reason = "SEC-HITL-ERR"
			} else {
				metric.Observe(metrics.EventPendingInc)
				waitDecision, finalState, waitErr := approvals.Wait(pending.RequestID, cfg.ApprovalTimeout())
				metric.Observe(metrics.EventPendingDec)

				if waitErr == nil && waitDecision == model.Allow {
					metric.ObserveApprovalLatency(finalState.UpdatedAt.Sub(finalState.CreatedAt))
					if err := forwardAllowed("HITL_APPROVED", latency); err != nil {
						return err
					}
					continue
				}

				decision = model.Deny
				switch {
				case errors.Is(waitErr, approval.ErrTimeout):
					reason = "HITL_TIMEOUT"
				case waitErr == nil:
					reason = "HITL_DENIED"
				default:
					reason = "HITL_ERROR"
				}
			}
		}
		if err := denyCurrent(reason, latency); err != nil {
			return err
		}
	}
}

func forwardChildToClient(wireCodec codec.Codec, writer *frameWriter, out io.Reader) error {
	reader := bufio.NewReader(out)
	for {
		payload, err := wireCodec.ReadPayload(reader)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if err := writer.Write(payload); err != nil {
			return err
		}
	}
}

type frameWriter struct {
	mu    sync.Mutex
	w     *bufio.Writer
	codec codec.Codec
}

func newFrameWriter(w io.Writer, c codec.Codec) *frameWriter {
	return &frameWriter{
		w:     bufio.NewWriter(w),
		codec: c,
	}
}

func (w *frameWriter) Write(payload []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.codec.WritePayload(w.w, payload); err != nil {
		return err
	}
	return w.w.Flush()
}

func isToolCallMethod(method string) bool {
	switch method {
	case "tools/call", "call_tool", "tool.call":
		return true
	default:
		return false
	}
}

type inboundRequest struct {
	Call        *model.ToolCall
	ResponseID  json.RawMessage
	HasResponse bool
}

func parseInboundRequest(protocol string, payload []byte) (*inboundRequest, error) {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "claude", "claude_code":
		return parseClaudeRequest(payload)
	default:
		return parseOpenAICompatibleRequest(payload)
	}
}

func parseOpenAICompatibleRequest(payload []byte) (*inboundRequest, error) {
	var env model.RPCEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return nil, err
	}
	if !isToolCallMethod(env.Method) {
		return nil, nil
	}
	call := buildToolCall(env)
	return &inboundRequest{
		Call:        call,
		ResponseID:  env.ID,
		HasResponse: len(env.ID) > 0,
	}, nil
}

func parseClaudeRequest(payload []byte) (*inboundRequest, error) {
	var root map[string]any
	if err := json.Unmarshal(payload, &root); err != nil {
		return nil, err
	}

	toolObj, ok := findClaudeToolUse(root)
	if !ok {
		return nil, nil
	}

	toolName := pickMapString(toolObj, "name", "tool_name", "toolName")
	if toolName == "" {
		return nil, nil
	}

	requestID := pickMapString(root, "id", "request_id", "requestId")
	if requestID == "" {
		requestID = pickMapString(toolObj, "id", "tool_use_id", "toolUseId")
	}
	sessionID := pickMapString(root, "session_id", "sessionId", "session")
	if sessionID == "" {
		sessionID = requestID
	}
	if sessionID == "" {
		sessionID = "default"
	}

	args := pickAnyRaw(toolObj, "input", "arguments", "params")
	respID := pickRawID(requestID)

	return &inboundRequest{
		Call: &model.ToolCall{
			RequestID: requestID,
			SessionID: sessionID,
			Method:    "claude_code/tool_use",
			ToolName:  toolName,
			Resource:  toolName,
			Params:    json.RawMessage(payload),
			Arguments: args,
			Received:  time.Now(),
		},
		ResponseID:  respID,
		HasResponse: len(respID) > 0,
	}, nil
}

func findClaudeToolUse(v any) (map[string]any, bool) {
	switch x := v.(type) {
	case map[string]any:
		t, _ := x["type"].(string)
		if (strings.EqualFold(t, "tool_use") || strings.EqualFold(t, "tool_call")) && pickMapString(x, "name", "tool_name", "toolName") != "" {
			return x, true
		}
		if nested, ok := x["tool_use"].(map[string]any); ok {
			return nested, true
		}
		for _, child := range x {
			if obj, ok := findClaudeToolUse(child); ok {
				return obj, true
			}
		}
	case []any:
		for _, child := range x {
			if obj, ok := findClaudeToolUse(child); ok {
				return obj, true
			}
		}
	}
	return nil, false
}

func toCostConfig(cfg config.CostConfig) cost.Config {
	return cost.Config{
		Enabled:            cfg.Enabled,
		TaskBudgetUSD:      cfg.TaskBudgetUSD,
		TerminateOnExceed:  cfg.TerminateOnExceed,
		DefaultInputPer1K:  cfg.DefaultInputPer1K,
		DefaultOutputPer1K: cfg.DefaultOutputPer1K,
	}
}

func toSemanticConfig(cfg config.SemanticConfig) semantic.Config {
	return semantic.Config{
		Enabled:              cfg.Enabled,
		WindowSeconds:        cfg.WindowSeconds,
		RiskThreshold:        cfg.RiskThreshold,
		RiskyBurst:           cfg.RiskyBurst,
		LLMEnabled:           cfg.LLMEnabled,
		LLMEndpoint:          cfg.LLMEndpoint,
		LLMModel:             cfg.LLMModel,
		LLMAPIKey:            cfg.LLMAPIKey,
		LLMTimeoutMS:         cfg.LLMTimeoutMS,
		LLMMinHeuristicScore: cfg.LLMMinHeuristicScore,
		LLMScoreWeight:       cfg.LLMScoreWeight,
	}
}

func buildToolCall(env model.RPCEnvelope) *model.ToolCall {
	var params map[string]json.RawMessage
	_ = json.Unmarshal(env.Params, &params)

	requestID := normalizeID(env.ID)
	sessionID := pickString(params, "session_id", "sessionId", "session")
	if sessionID == "" {
		sessionID = requestID
	}
	toolName := pickString(params, "name", "tool_name", "toolName")
	args := pickRaw(params, "arguments", "input", "params")

	return &model.ToolCall{
		RequestID: requestID,
		SessionID: sessionID,
		Method:    env.Method,
		ToolName:  toolName,
		Resource:  toolName,
		Params:    env.Params,
		Arguments: args,
		Received:  time.Now(),
	}
}

func pickMapString(data map[string]any, keys ...string) string {
	for _, key := range keys {
		v, ok := data[key]
		if !ok {
			continue
		}
		switch val := v.(type) {
		case string:
			out := strings.TrimSpace(val)
			if out != "" {
				return out
			}
		case json.Number:
			return val.String()
		case float64:
			return strings.TrimSpace(fmt.Sprintf("%.0f", val))
		}
	}
	return ""
}

func pickAnyRaw(data map[string]any, keys ...string) json.RawMessage {
	for _, key := range keys {
		v, ok := data[key]
		if !ok {
			continue
		}
		raw, err := json.Marshal(v)
		if err == nil {
			return raw
		}
	}
	return nil
}

func pickRawID(id string) json.RawMessage {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	raw, err := json.Marshal(id)
	if err != nil {
		return nil
	}
	return raw
}

func pickString(params map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		raw, ok := params[key]
		if !ok {
			continue
		}
		var v string
		if err := json.Unmarshal(raw, &v); err == nil {
			return v
		}
	}
	return ""
}

func pickRaw(params map[string]json.RawMessage, keys ...string) json.RawMessage {
	for _, key := range keys {
		raw, ok := params[key]
		if ok {
			return raw
		}
	}
	return nil
}

func normalizeID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return string(raw)
}

func denyPayload(protocol string, id json.RawMessage, reason string) []byte {
	if len(id) == 0 {
		return nil
	}
	if strings.EqualFold(protocol, "claude") || strings.EqualFold(protocol, "claude_code") {
		resp := map[string]any{
			"type": "error",
			"id":   normalizeID(id),
			"error": map[string]any{
				"code":    "indie_blocked",
				"message": "indie blocked tool call: " + reason,
			},
		}
		raw, _ := json.Marshal(resp)
		return raw
	}
	resp := model.RPCEnvelope{
		JSONRPC: "2.0",
		ID:      id,
		Error: &model.RPCError{
			Code:    -32001,
			Message: "indie blocked tool call: " + reason,
		},
	}
	raw, _ := json.Marshal(resp)
	return raw
}
