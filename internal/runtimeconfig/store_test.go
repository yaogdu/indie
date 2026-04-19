package runtimeconfig

import (
	"path/filepath"
	"testing"
)

func TestRecordVersionDeduplicatesSameSnapshot(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "runtime.db"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	first, err := store.RecordVersion(Version{
		Scope:    ScopePolicy,
		Path:     "/tmp/policy.default.yaml",
		Source:   "startup",
		Snapshot: "version: 1\nrules: []\n",
	})
	if err != nil {
		t.Fatalf("record first version: %v", err)
	}
	second, err := store.RecordVersion(Version{
		Scope:    ScopePolicy,
		Path:     "/tmp/policy.default.yaml",
		Source:   "reload",
		Snapshot: "version: 1\nrules: []\n",
	})
	if err != nil {
		t.Fatalf("record second version: %v", err)
	}
	if first.ID == 0 || second.ID == 0 {
		t.Fatalf("expected stored ids, got %#v / %#v", first, second)
	}
	if first.ID != second.ID {
		t.Fatalf("expected duplicate snapshot to reuse same version id, got %d vs %d", first.ID, second.ID)
	}
	items, err := store.ListVersions(VersionFilter{Scope: ScopePolicy, Limit: 10})
	if err != nil {
		t.Fatalf("list versions: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one stored version, got %d", len(items))
	}
}

func TestCreateAndUpdateSuggestion(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "runtime.db"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	created, err := store.CreateSuggestion(Suggestion{
		Kind:           "guardrail",
		Title:          "Protect suspicious upload",
		Status:         SuggestionStatusPending,
		RequestID:      "req-1",
		SessionID:      "sess-1",
		BasePolicyPath: "./policy.default.yaml",
		DraftRuleYAML:  "id: SUG-1\naction: APPROVE\nmatch:\n  field: payload\n  regex: '(?i)curl --upload-file'\n",
	})
	if err != nil {
		t.Fatalf("create suggestion: %v", err)
	}
	if created.ID == 0 {
		t.Fatalf("expected suggestion id, got %#v", created)
	}
	created.ValidationOK = true
	created.ValidationReport = "ok"
	created.Status = SuggestionStatusValidated
	updated, err := store.UpdateSuggestion(created)
	if err != nil {
		t.Fatalf("update suggestion: %v", err)
	}
	if !updated.ValidationOK || updated.Status != SuggestionStatusValidated {
		t.Fatalf("unexpected updated suggestion: %#v", updated)
	}
	items, err := store.ListSuggestions(SuggestionFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list suggestions: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one suggestion, got %d", len(items))
	}
	if items[0].ValidationReport != "ok" {
		t.Fatalf("expected validation report to persist, got %#v", items[0])
	}
}

func TestUpdateVersionMetadata(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "runtime.db"))
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	created, err := store.RecordVersion(Version{
		Scope:         ScopeConfig,
		Path:          "/tmp/indie.yaml",
		Source:        "dashboard_settings_api",
		ChangedFields: []string{"mode", "console.listen"},
		Snapshot:      "mode: observe\n",
	})
	if err != nil {
		t.Fatalf("record version: %v", err)
	}
	updated, err := store.UpdateVersionMetadata(created.ID, []string{"mode"}, []string{"console.listen"})
	if err != nil {
		t.Fatalf("update version metadata: %v", err)
	}
	if len(updated.AppliedFields) != 1 || updated.AppliedFields[0] != "mode" {
		t.Fatalf("unexpected applied fields: %#v", updated)
	}
	if len(updated.RestartFields) != 1 || updated.RestartFields[0] != "console.listen" {
		t.Fatalf("unexpected restart fields: %#v", updated)
	}
}
