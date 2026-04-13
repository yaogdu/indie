package runner

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"indie/internal/config"
	"indie/internal/dashboard"
)

func TestUpdateConfigFromDashboardWritesFile(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "indie.yaml")

	cfg := config.Default()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	result, err := updateConfigFromDashboard(path, map[string]any{
		"mode":                     "observation",
		"approval.timeout_seconds": 300,
		"cost.task_budget_usd":     2.5,
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if len(result.ChangedFields) != 3 {
		t.Fatalf("expected 3 changed fields, got %d (%v)", len(result.ChangedFields), result.ChangedFields)
	}
	if !slices.Contains(result.ChangedFields, "mode") {
		t.Fatalf("expected mode in changed fields, got %v", result.ChangedFields)
	}

	updated := config.Default()
	updatedRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read updated config: %v", err)
	}
	if err := yaml.Unmarshal(updatedRaw, &updated); err != nil {
		t.Fatalf("unmarshal updated config: %v", err)
	}
	if updated.Mode != "observation" {
		t.Fatalf("expected mode=observation, got %s", updated.Mode)
	}
	if updated.Approval.TimeoutSeconds != 300 {
		t.Fatalf("expected approval.timeout_seconds=300, got %d", updated.Approval.TimeoutSeconds)
	}
	if updated.Cost.TaskBudgetUSD != 2.5 {
		t.Fatalf("expected cost.task_budget_usd=2.5, got %f", updated.Cost.TaskBudgetUSD)
	}
}

func TestUpdateConfigFromDashboardRejectsUnknownField(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "indie.yaml")

	cfg := config.Default()
	raw, err := yaml.Marshal(&cfg)
	if err != nil {
		t.Fatalf("marshal default config: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	_, err = updateConfigFromDashboard(path, map[string]any{
		"unknown.field": true,
	})
	if err == nil {
		t.Fatalf("expected error for unknown field")
	}
	if !errors.Is(err, dashboard.ErrBadSettingsRequest) {
		t.Fatalf("expected ErrBadSettingsRequest, got %v", err)
	}
}
