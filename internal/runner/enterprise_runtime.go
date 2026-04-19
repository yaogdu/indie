package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"indie/internal/audit"
	"indie/internal/config"
	"indie/internal/enterprise"
	"indie/internal/model"
	"indie/internal/policy"
	"indie/internal/ulog"
)

func startEnterpriseRuntime(
	ctx context.Context,
	cfg config.Config,
	state *runtimeState,
	status *enterpriseStatusTracker,
	auditLogger *audit.Logger,
	repoRoot string,
	childCmd []string,
) (func(), error) {
	if !cfg.EnterpriseEnabled() {
		return func() {}, nil
	}

	verifier, err := enterprise.NewPolicyVerifier(enterprise.PolicyVerifierConfig{
		PublicKeysPath: cfg.Enterprise.Policy.PublicKeysPath,
		StatePath:      cfg.Enterprise.Policy.StatePath,
		MaxClockSkew:   cfg.EnterpriseClockSkew(),
	})
	if err != nil {
		return nil, err
	}

	assetCache, err := enterprise.NewAssetCache(enterprise.AssetCacheConfig{
		StatePath: enterprise.DefaultAssetStatePath(cfg.Enterprise.Policy.StatePath),
		TTL:       cfg.EnterpriseAssetTTL(),
	})
	if err != nil {
		return nil, err
	}
	assetSnapshot := assetCache.Snapshot(time.Now())
	if len(assetSnapshot.Allowlist) > 0 {
		_, pe := state.Snapshot()
		if pe != nil {
			pe.SetUnknownEgressAllowlist(assetSnapshot.Allowlist)
		}
	}

	tokenMgr := enterprise.NewTokenManager(enterprise.TokenManagerConfig{
		AccessToken:      cfg.Enterprise.Tokens.AccessToken,
		AccessTTL:        cfg.EnterpriseAccessTTL(),
		RefreshBefore:    cfg.EnterpriseRefreshBefore(),
		RefreshEndpoint:  cfg.Enterprise.Tokens.RefreshEndpoint,
		RefreshTokenPath: cfg.Enterprise.Tokens.RefreshTokenPath,
		RequestTimeout:   cfg.EnterpriseConnectTimeout(),
	})

	auditIngestURL := enterprise.DeriveHTTPSURLFromWS(cfg.Enterprise.ControlPlane.URL, "/api/v1/audit/ingest")
	outbox, err := enterprise.NewOutbox(enterprise.OutboxConfig{
		SQLitePath:     cfg.Audit.SQLitePath,
		MaxRecords:     cfg.Enterprise.Outbox.MaxRecords,
		MaxBytes:       cfg.EnterpriseOutboxMaxBytes(),
		SendEndpoint:   auditIngestURL,
		BatchSize:      200,
		SendInterval:   2 * time.Second,
		RequestTimeout: cfg.EnterpriseConnectTimeout(),
	})
	if err != nil {
		return nil, err
	}
	outbox.SetStatsHook(func(stats enterprise.OutboxStats) {
		status.SetOutbox(stats.Depth, stats.PendingBytes, stats.Retries, stats.Overflow, stats.LastAckAt)
	})
	initialStats := outbox.Stats()
	status.SetOutbox(initialStats.Depth, initialStats.PendingBytes, initialStats.Retries, initialStats.Overflow, initialStats.LastAckAt)
	if auditLogger != nil {
		auditLogger.SetInsertHook(func(event model.AuditEvent) {
			outbox.Enqueue(event)
		})
	}

	var byoSigner enterprise.CertificateSigner
	if cfg.Enterprise.BYOCA.Enabled {
		mode := strings.ToLower(strings.TrimSpace(cfg.Enterprise.BYOCA.PrivateKeyMode))
		switch mode {
		case enterprise.BYOCAKeyModeEphemeral:
			signer, signerErr := enterprise.NewEphemeralSigner()
			if signerErr != nil {
				return nil, signerErr
			}
			byoSigner = signer
		case enterprise.BYOCAKeyModeKMS, enterprise.BYOCAKeyModeHSM:
			signer, signerErr := enterprise.NewKMSSigner(cfg.Enterprise.BYOCA.KMSSignEndpoint, nil)
			if signerErr != nil {
				return nil, signerErr
			}
			byoSigner = signer
		}
	}

	agentCommand := ""
	if len(childCmd) > 0 {
		agentCommand = childCmd[0]
	}
	identity, idErr := enterprise.CollectIdentity(enterprise.IdentityConfig{
		UserEmail:    cfg.Enterprise.Identity.UserEmail,
		DeviceIDPath: cfg.Enterprise.Identity.DeviceIDPath,
		RepoRoot:     repoRoot,
		AgentCommand: agentCommand,
	})
	if idErr != nil {
		ulog.Warn("enterprise_identity_collect_failed", "error", idErr.Error())
	} else {
		state.SetEnterpriseIdentity(identity.Subject(), map[string]string{
			"user_email":  identity.UserEmail,
			"device_uuid": identity.DeviceUUID,
			"repo_path":   repoRoot,
			"repo_remote": identity.RepoRemote,
			"agent_hash":  identity.AgentHash,
			"agent_name":  identity.AgentName,
		})
	}

	runtimeCtx, cancel := context.WithCancel(ctx)
	go outbox.Start(runtimeCtx)
	var link *enterprise.ControlLink
	link = enterprise.NewControlLink(enterprise.ControlLinkConfig{
		Endpoint:       enterpriseControlPlaneEndpoint(cfg),
		ConnectTimeout: cfg.EnterpriseConnectTimeout(),
		Heartbeat:      cfg.EnterpriseHeartbeatInterval(),
		ReconnectBase:  time.Duration(cfg.Enterprise.ControlPlane.ReconnectBaseMS) * time.Millisecond,
		ReconnectMax:   time.Duration(cfg.Enterprise.ControlPlane.ReconnectMaxMS) * time.Millisecond,
		TokenManager:   tokenMgr,
		Dispatcher: func(msg enterprise.ControlMessage) {
			handleEnterpriseControlMessage(msg, state, cfg, verifier, assetCache, status, auditLogger, link)
		},
		OnConnected: func(endpoint string, now time.Time) {
			status.SetControlConnected(endpoint, now)
			ulog.Info("enterprise_control_connected", "endpoint", endpoint)
			snap := assetCache.Snapshot(now)
			if snap.Degraded {
				if auditLogger != nil {
					auditLogger.Log(model.AuditEvent{
						Timestamp: now,
						Method:    "enterprise/asset",
						ToolName:  "control_plane",
						Decision:  model.Deny,
						Reason:    "ASSET_CACHE_DEGRADED:" + strings.TrimSpace(snap.Reason),
					})
				}
			}
			payload, _ := json.Marshal(map[string]any{
				"local_version": snap.Version,
			})
			if link != nil {
				_ = link.Send(enterprise.ControlMessage{
					Type:    enterprise.MessageTypeAssetSyncReq,
					Payload: payload,
				})
			}
		},
		OnDisconnected: func(err error, now time.Time) {
			status.SetControlDisconnected(err, now)
			snap := assetCache.Snapshot(now)
			if snap.Degraded {
				assetCache.MarkDegraded("ASSET_CACHE_TTL_EXPIRED", now)
			}
			if err != nil {
				ulog.Warn("enterprise_control_disconnected", "error", err.Error())
			}
		},
		OnHeartbeat: func(now time.Time) {
			status.SetControlHeartbeat(now)
		},
		OnAuthError: func(err error, now time.Time) {
			status.SetControlDisconnected(err, now)
			ulog.Warn("enterprise_auth_degraded", "error", err.Error())
			if auditLogger != nil {
				auditLogger.Log(model.AuditEvent{
					Timestamp: now,
					Method:    "enterprise/auth",
					ToolName:  "control_plane",
					Decision:  model.Deny,
					Reason:    "ENTERPRISE_AUTH_DEGRADED:" + strings.TrimSpace(err.Error()),
				})
			}
		},
	})

	go link.Run(runtimeCtx)
	stop := func() {
		cancel()
		if byoSigner != nil {
			_ = byoSigner.Close()
		}
		_ = outbox.Close()
	}
	return stop, nil
}

func handleEnterpriseControlMessage(
	msg enterprise.ControlMessage,
	state *runtimeState,
	cfg config.Config,
	verifier *enterprise.PolicyVerifier,
	assetCache *enterprise.AssetCache,
	status *enterpriseStatusTracker,
	auditLogger *audit.Logger,
	link *enterprise.ControlLink,
) {
	now := time.Now()
	switch strings.TrimSpace(msg.Type) {
	case enterprise.MessageTypePolicyUpdate:
		var env enterprise.PolicyEnvelope
		if err := json.Unmarshal(msg.Payload, &env); err != nil {
			status.SetPolicyRejected("POLICY_MESSAGE_INVALID", now)
			emitEnterprisePolicyAudit(auditLogger, model.Deny, "POLICY_MESSAGE_INVALID", "", "", now)
			return
		}
		if err := verifier.ValidateAndTrack(env, now); err != nil {
			reason := normalizeEnterprisePolicyRejectReason(err)
			status.SetPolicyRejected(reason, now)
			emitEnterprisePolicyAudit(auditLogger, model.Deny, reason, fmt.Sprintf("%d", env.Version), env.JTI, now)
			if err == enterprise.ErrPolicyClockSkew {
				emitEnterprisePolicyAudit(auditLogger, model.Deny, "CLOCK_SKEW_WARN", fmt.Sprintf("%d", env.Version), env.JTI, now)
			}
			sendEnterprisePolicyAck(link, cfg, env, "", "REJECTED", reason, now)
			return
		}

		var payload enterprise.PolicyPayload
		if err := json.Unmarshal(env.Payload, &payload); err != nil {
			reason := "POLICY_PAYLOAD_INVALID"
			status.SetPolicyRejected(reason, now)
			emitEnterprisePolicyAudit(auditLogger, model.Deny, reason, fmt.Sprintf("%d", env.Version), env.JTI, now)
			sendEnterprisePolicyAck(link, cfg, env, "", "REJECTED", reason, now)
			return
		}
		policyYAML := strings.TrimSpace(payload.PolicyYAML)
		versionLabel := strings.TrimSpace(payload.VersionLabel)
		if policyYAML == "" {
			reason := "POLICY_PAYLOAD_EMPTY"
			status.SetPolicyRejected(reason, now)
			emitEnterprisePolicyAudit(auditLogger, model.Deny, reason, fmt.Sprintf("%d", env.Version), env.JTI, now)
			sendEnterprisePolicyAck(link, cfg, env, versionLabel, "REJECTED", reason, now)
			return
		}
		pe, err := policy.NewEngineFromYAML([]byte(policyYAML), policy.Options{
			AssociationWindow:      120 * time.Second,
			UnknownEgressAllowlist: append([]string(nil), cfg.Channels.CHTTPS.Allowlist...),
			LocalhostBypass:        true,
		})
		if err != nil {
			reason := "POLICY_APPLY_FAILED"
			status.SetPolicyRejected(reason, now)
			emitEnterprisePolicyAudit(auditLogger, model.Deny, reason, fmt.Sprintf("%d", env.Version), env.JTI, now)
			sendEnterprisePolicyAck(link, cfg, env, versionLabel, "REJECTED", reason, now)
			return
		}

		currentCfg := state.Config()
		state.Update(currentCfg, pe)
		status.SetPolicyApplied(fmt.Sprintf("%d", env.Version), env.JTI, now)
		reason := "POLICY_ACCEPTED"
		if env.RollbackDirective {
			reason = "POLICY_ROLLBACK_APPLIED"
		}
		emitEnterprisePolicyAudit(auditLogger, model.Allow, reason, fmt.Sprintf("%d", env.Version), env.JTI, now)
		sendEnterprisePolicyAck(link, cfg, env, versionLabel, "APPLIED", reason, now)
	case enterprise.MessageTypeAssetUpdate:
		var snap enterprise.AssetSnapshot
		if err := json.Unmarshal(msg.Payload, &snap); err != nil {
			return
		}
		oldVersion, newVersion, changed, err := assetCache.Apply(snap, now)
		if err != nil {
			if auditLogger != nil {
				auditLogger.Log(model.AuditEvent{
					Timestamp: now,
					Method:    "enterprise/asset",
					ToolName:  "control_plane",
					Decision:  model.Deny,
					Reason:    "ASSET_SYNC_REJECTED",
				})
			}
			return
		}
		cacheSnap := assetCache.Snapshot(now)
		if _, pe := state.Snapshot(); pe != nil {
			pe.SetUnknownEgressAllowlist(cacheSnap.Allowlist)
		}
		if auditLogger != nil {
			reason := fmt.Sprintf("ASSET_SYNC_APPLIED:old=%d,new=%d", oldVersion, newVersion)
			if !changed {
				reason = fmt.Sprintf("ASSET_SYNC_NOOP:version=%d", newVersion)
			}
			auditLogger.Log(model.AuditEvent{
				Timestamp: now,
				Method:    "enterprise/asset",
				ToolName:  "control_plane",
				Decision:  model.Allow,
				Reason:    reason,
			})
		}
	case enterprise.MessageTypeModeCommand:
		var cmd enterprise.ModeCommand
		if err := json.Unmarshal(msg.Payload, &cmd); err != nil {
			return
		}
		enabled := strings.EqualFold(cmd.Mode, "INTERCEPT_ONLY") && strings.EqualFold(cmd.Command, "enable")
		if strings.EqualFold(cmd.Command, "clear") {
			enabled = false
		}
		autoRecover := time.Time{}
		if enabled && cmd.TTLSecond > 0 {
			autoRecover = now.Add(time.Duration(cmd.TTLSecond) * time.Second)
		}
		state.SetInterceptMode(enabled, strings.TrimSpace(cmd.Reason), now, autoRecover)
		if auditLogger != nil {
			reason := "INTERCEPT_MODE_COMMAND"
			if enabled {
				reason = "INTERCEPT_ONLY_ENABLED"
			}
			auditLogger.Log(model.AuditEvent{
				Timestamp: now,
				Method:    "enterprise/mode",
				ToolName:  "control_plane",
				Decision:  model.Allow,
				Reason:    reason,
			})
		}
		sendEnterpriseModeAck(link, cmd, now)
	}
}

func sendEnterprisePolicyAck(link *enterprise.ControlLink, cfg config.Config, env enterprise.PolicyEnvelope, versionLabel string, status string, reason string, now time.Time) {
	if link == nil {
		return
	}
	payload, err := json.Marshal(enterprise.PolicyAckPayload{
		Version:       env.Version,
		VersionLabel:  strings.TrimSpace(versionLabel),
		JTI:           env.JTI,
		Status:        strings.ToUpper(strings.TrimSpace(status)),
		Reason:        strings.TrimSpace(reason),
		NodeID:        deploymentNodeID(cfg),
		AppliedAtUnix: now.UTC().Unix(),
	})
	if err != nil {
		return
	}
	_ = link.Send(enterprise.ControlMessage{Type: enterprise.MessageTypePolicyAck, Payload: payload})
}

func sendEnterpriseModeAck(link *enterprise.ControlLink, cmd enterprise.ModeCommand, now time.Time) {
	if link == nil {
		return
	}
	payload, err := json.Marshal(enterprise.ModeAckPayload{
		Mode:          strings.TrimSpace(cmd.Mode),
		Command:       strings.TrimSpace(cmd.Command),
		Status:        "APPLIED",
		Reason:        strings.TrimSpace(cmd.Reason),
		AppliedAtUnix: now.UTC().Unix(),
	})
	if err != nil {
		return
	}
	_ = link.Send(enterprise.ControlMessage{Type: enterprise.MessageTypeModeAck, Payload: payload})
}

func enterpriseControlPlaneEndpoint(cfg config.Config) string {
	raw := strings.TrimSpace(cfg.Enterprise.ControlPlane.URL)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	query := parsed.Query()
	query.Set("node_id", deploymentNodeID(cfg))
	if clusterID := strings.TrimSpace(cfg.Deployment.ClusterID); clusterID != "" {
		query.Set("cluster_id", clusterID)
	}
	query.Set("deployment_mode", cfg.DeploymentMode())
	query.Set("version", runtimeBinaryVersion())
	listenAddrs := clusterNodeListenAddrs(cfg)
	if len(listenAddrs) > 0 {
		query.Set("listen_addrs", strings.Join(listenAddrs, ","))
	}
	channels := clusterNodeChannels(cfg)
	if len(channels) > 0 {
		parts := make([]string, 0, len(channels))
		for _, channel := range channels {
			parts = append(parts, string(channel))
		}
		query.Set("channels", strings.Join(parts, ","))
	}
	for key, value := range clusterNodeMetadataForControlLink(cfg) {
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			continue
		}
		query.Set("meta_"+key, value)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func normalizeEnterprisePolicyRejectReason(err error) string {
	switch err {
	case enterprise.ErrPolicyReplay:
		return "POLICY_REPLAY_REJECTED"
	case enterprise.ErrPolicyVersion:
		return "POLICY_VERSION_REJECTED"
	case enterprise.ErrPolicyClockSkew:
		return "CLOCK_SKEW_WARN"
	case enterprise.ErrPolicyExpired:
		return "POLICY_EXPIRED"
	case enterprise.ErrPolicyBadSig:
		return "POLICY_SIGNATURE_INVALID"
	case enterprise.ErrPolicyUnknownKey:
		return "POLICY_KEY_UNKNOWN"
	default:
		return "POLICY_REJECTED"
	}
}

func emitEnterprisePolicyAudit(auditLogger *audit.Logger, decision model.Decision, reason string, version string, jti string, now time.Time) {
	if auditLogger == nil {
		return
	}
	payload := reason
	if version != "" || jti != "" {
		payload = fmt.Sprintf("%s version=%s jti=%s", reason, strings.TrimSpace(version), strings.TrimSpace(jti))
	}
	auditLogger.Log(model.AuditEvent{
		Timestamp: now,
		Method:    "enterprise/policy",
		ToolName:  "control_plane",
		Decision:  decision,
		Reason:    payload,
	})
}
