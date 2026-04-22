package runner

import (
	"path/filepath"
	"testing"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func TestRuntimeDocumentKeyForVersionPathIncludesIngressGovernance(t *testing.T) {
	if got := runtimeDocumentKeyForVersionPath(ingressGovernanceVersionPath); got != ingressGovernanceDocumentKey {
		t.Fatalf("expected ingress governance document key %q, got %q", ingressGovernanceDocumentKey, got)
	}
}

func TestBuildIngressGovernanceDashboardPayloadUsesStoredDocument(t *testing.T) {
	cfg := config.Default()
	store, err := runtimeconfig.NewStore(filepath.Join(t.TempDir(), "runtime.db"))
	if err != nil {
		t.Fatalf("open runtime store: %v", err)
	}
	defer store.Close()
	if err := saveIngressGovernanceSnapshot(store, ingressGovernanceSnapshot{
		DeploymentIntent:        "shared_gateway",
		AdmissionMode:           "registered_only",
		UnknownCredentialPolicy: "reject",
	}); err != nil {
		t.Fatalf("save ingress governance snapshot: %v", err)
	}
	if _, err := recordRuntimeVersion(store, runtimeconfig.ScopeConfig, ingressGovernanceVersionPath, "test", "ingress governance snapshot", ingressGovernanceChangedFields, nil, nil, 0); err != nil {
		t.Fatalf("record ingress governance version: %v", err)
	}

	payload, err := buildIngressGovernanceDashboardPayload(cfg, store)
	if err != nil {
		t.Fatalf("build ingress governance payload: %v", err)
	}
	doc, ok := payload["document"].(map[string]any)
	if !ok {
		t.Fatalf("expected document payload, got %#v", payload)
	}
	if got := doc["deployment_intent"]; got != "shared_gateway" {
		t.Fatalf("expected deployment_intent=shared_gateway, got %#v", got)
	}
	if got := doc["admission_mode"]; got != "registered_only" {
		t.Fatalf("expected admission_mode=registered_only, got %#v", got)
	}
	if got := doc["unknown_credential_policy"]; got != "reject" {
		t.Fatalf("expected unknown_credential_policy=reject, got %#v", got)
	}
	if payload["source"] != ingressGovernanceDocumentKey {
		t.Fatalf("expected source %q, got %#v", ingressGovernanceDocumentKey, payload["source"])
	}
	version, ok := payload["version"].(map[string]any)
	if !ok {
		t.Fatalf("expected version metadata, got %#v", payload)
	}
	if got := version["path"]; got != ingressGovernanceVersionPath {
		t.Fatalf("expected version path %q, got %#v", ingressGovernanceVersionPath, got)
	}
}
