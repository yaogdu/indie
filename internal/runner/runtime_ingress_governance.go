package runner

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

const (
	ingressGovernanceDocumentKey = "security.ingress_governance"
	ingressGovernanceVersionPath = "runtime://security.ingress_governance"
)

var ingressGovernanceChangedFields = []string{
	"security.ingress_governance.deployment_intent",
	"security.ingress_governance.admission_mode",
	"security.ingress_governance.unknown_credential_policy",
}

type ingressGovernanceSnapshot struct {
	DeploymentIntent        string `json:"deployment_intent"`
	AdmissionMode           string `json:"admission_mode"`
	UnknownCredentialPolicy string `json:"unknown_credential_policy"`
}

func defaultIngressGovernanceSnapshot(cfg config.Config) ingressGovernanceSnapshot {
	if cfg.IsClusteredDeployment() {
		return ingressGovernanceSnapshot{
			DeploymentIntent:        "shared_gateway",
			AdmissionMode:           "registered_only",
			UnknownCredentialPolicy: "reject",
		}
	}
	return ingressGovernanceSnapshot{
		DeploymentIntent:        "workstation",
		AdmissionMode:           "allow_all",
		UnknownCredentialPolicy: "observe",
	}
}

func normalizeIngressGovernanceSnapshot(snapshot ingressGovernanceSnapshot) ingressGovernanceSnapshot {
	out := ingressGovernanceSnapshot{
		DeploymentIntent:        strings.ToLower(strings.TrimSpace(snapshot.DeploymentIntent)),
		AdmissionMode:           strings.ToLower(strings.TrimSpace(snapshot.AdmissionMode)),
		UnknownCredentialPolicy: strings.ToLower(strings.TrimSpace(snapshot.UnknownCredentialPolicy)),
	}
	if out.DeploymentIntent == "" {
		out.DeploymentIntent = "workstation"
	}
	if out.AdmissionMode == "" {
		out.AdmissionMode = "allow_all"
	}
	if out.UnknownCredentialPolicy == "" {
		out.UnknownCredentialPolicy = "observe"
	}
	return out
}

func validateIngressGovernanceSnapshot(snapshot ingressGovernanceSnapshot) error {
	snapshot = normalizeIngressGovernanceSnapshot(snapshot)
	switch snapshot.DeploymentIntent {
	case "workstation", "shared_gateway":
	default:
		return fmt.Errorf("deployment_intent %q is invalid", snapshot.DeploymentIntent)
	}
	switch snapshot.AdmissionMode {
	case "allow_all", "registered_only":
	default:
		return fmt.Errorf("admission_mode %q is invalid", snapshot.AdmissionMode)
	}
	switch snapshot.UnknownCredentialPolicy {
	case "observe", "reject":
	default:
		return fmt.Errorf("unknown_credential_policy %q is invalid", snapshot.UnknownCredentialPolicy)
	}
	return nil
}

func saveIngressGovernanceSnapshot(store *runtimeconfig.Store, snapshot ingressGovernanceSnapshot) error {
	if store == nil {
		return fmt.Errorf("runtime config store is not enabled")
	}
	normalized := normalizeIngressGovernanceSnapshot(snapshot)
	if err := validateIngressGovernanceSnapshot(normalized); err != nil {
		return err
	}
	payload, err := json.Marshal(normalized)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", ingressGovernanceDocumentKey, err)
	}
	_, err = store.PutDocument(ingressGovernanceDocumentKey, string(payload))
	return err
}

func loadIngressGovernanceSnapshot(store *runtimeconfig.Store) (ingressGovernanceSnapshot, bool, error) {
	if store == nil {
		return ingressGovernanceSnapshot{}, false, nil
	}
	doc, ok, err := store.GetDocument(ingressGovernanceDocumentKey)
	if err != nil || !ok {
		return ingressGovernanceSnapshot{}, ok, err
	}
	var snapshot ingressGovernanceSnapshot
	if err := json.Unmarshal([]byte(doc.Payload), &snapshot); err != nil {
		return ingressGovernanceSnapshot{}, false, fmt.Errorf("decode %s: %w", ingressGovernanceDocumentKey, err)
	}
	normalized := normalizeIngressGovernanceSnapshot(snapshot)
	if err := validateIngressGovernanceSnapshot(normalized); err != nil {
		return ingressGovernanceSnapshot{}, false, err
	}
	return normalized, true, nil
}

func buildIngressGovernanceDashboardPayload(runtimeCfg config.Config, store *runtimeconfig.Store) (map[string]any, error) {
	snapshot := defaultIngressGovernanceSnapshot(runtimeCfg)
	source := "effective_runtime_config"
	if stored, ok, err := loadIngressGovernanceSnapshot(store); err != nil {
		return nil, err
	} else if ok {
		snapshot = stored
		source = ingressGovernanceDocumentKey
	}
	result := map[string]any{
		"ok":           true,
		"document":     ingressGovernanceSnapshotMap(snapshot),
		"source":       source,
		"generated_at": time.Now().UTC().Format(time.RFC3339),
	}
	if store != nil {
		if versions, err := store.ListVersions(runtimeconfig.VersionFilter{Scope: runtimeconfig.ScopeConfig, Path: ingressGovernanceVersionPath, Limit: 1}); err == nil && len(versions) > 0 {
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

func decodeIngressGovernanceDashboardPayload(input map[string]any) (ingressGovernanceSnapshot, error) {
	candidate := any(input)
	if raw, ok := input["document"]; ok {
		candidate = raw
	}
	raw, err := json.Marshal(candidate)
	if err != nil {
		return ingressGovernanceSnapshot{}, fmt.Errorf("marshal ingress governance payload: %w", err)
	}
	var snapshot ingressGovernanceSnapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return ingressGovernanceSnapshot{}, fmt.Errorf("decode ingress governance payload: %w", err)
	}
	normalized := normalizeIngressGovernanceSnapshot(snapshot)
	if err := validateIngressGovernanceSnapshot(normalized); err != nil {
		return ingressGovernanceSnapshot{}, err
	}
	return normalized, nil
}

func ingressGovernanceSnapshotMap(snapshot ingressGovernanceSnapshot) map[string]any {
	snapshot = normalizeIngressGovernanceSnapshot(snapshot)
	return map[string]any{
		"deployment_intent":         snapshot.DeploymentIntent,
		"admission_mode":            snapshot.AdmissionMode,
		"unknown_credential_policy": snapshot.UnknownCredentialPolicy,
	}
}
