package runner

import (
	"fmt"
	"os"
	"strings"
	"time"

	"indie/internal/config"
	"indie/internal/policy"
	"indie/internal/runtimeconfig"
)

const (
	policyRuntimeDocumentKey = "policy.active"
	policyRuntimeVersionPath = "runtime://policy.active"
)

func normalizePolicyRuntimeSnapshot(policyYAML string) (string, error) {
	trimmed := strings.TrimSpace(policyYAML)
	if trimmed == "" {
		return "", fmt.Errorf("policy yaml is empty")
	}
	if _, err := policy.ValidateYAML([]byte(trimmed+"\n"), false); err != nil {
		return "", err
	}
	return trimmed + "\n", nil
}

func policyVersionChangedFields(path string) []string {
	if strings.TrimSpace(path) == policyRuntimeVersionPath {
		return []string{"policy.active"}
	}
	return []string{"policy_file"}
}

func loadPolicyRuntimeSnapshot(store *runtimeconfig.Store) (string, bool, error) {
	if store == nil {
		return "", false, nil
	}
	doc, ok, err := store.GetDocument(policyRuntimeDocumentKey)
	if err != nil || !ok {
		return "", ok, err
	}
	normalized, err := normalizePolicyRuntimeSnapshot(doc.Payload)
	if err != nil {
		return "", false, fmt.Errorf("decode %s: %w", policyRuntimeDocumentKey, err)
	}
	return normalized, true, nil
}

func savePolicyRuntimeSnapshot(store *runtimeconfig.Store, policyYAML string) error {
	if store == nil {
		return fmt.Errorf("runtime config store is not enabled")
	}
	normalized, err := normalizePolicyRuntimeSnapshot(policyYAML)
	if err != nil {
		return err
	}
	_, err = store.PutDocument(policyRuntimeDocumentKey, normalized)
	return err
}

func currentPolicyVersionPath(cfg config.Config, store *runtimeconfig.Store, configPath string) (string, error) {
	if _, ok, err := loadPolicyRuntimeSnapshot(store); err != nil {
		return "", err
	} else if ok {
		return policyRuntimeVersionPath, nil
	}
	return runtimeconfig.NormalizeVersionStoragePath(cfg.PolicyFile, configPath)
}

func loadEffectivePolicySnapshot(cfg config.Config, store *runtimeconfig.Store) ([]byte, string, bool, error) {
	if snapshot, ok, err := loadPolicyRuntimeSnapshot(store); err != nil {
		return nil, "", false, err
	} else if ok {
		return []byte(snapshot), policyRuntimeVersionPath, true, nil
	}
	policyPath, err := normalizeVersionPath(cfg.PolicyFile)
	if err != nil {
		return nil, "", false, err
	}
	raw, err := os.ReadFile(policyPath)
	if err != nil {
		return nil, "", false, err
	}
	return raw, policyPath, false, nil
}

func newPolicyEngine(cfg config.Config) (*policy.Engine, error) {
	engine, _, err := newPolicyEngineWithStore(cfg, nil)
	return engine, err
}

func newPolicyEngineWithStore(cfg config.Config, store *runtimeconfig.Store) (*policy.Engine, string, error) {
	raw, source, _, err := loadEffectivePolicySnapshot(cfg, store)
	if err != nil {
		return nil, "", err
	}
	engine, err := policy.NewEngineFromYAML(raw, policy.Options{
		AssociationWindow:      120 * time.Second,
		UnknownEgressAllowlist: append([]string(nil), cfg.Channels.CHTTPS.Allowlist...),
		LocalhostBypass:        true,
	})
	if err != nil {
		return nil, "", err
	}
	return engine, source, nil
}
