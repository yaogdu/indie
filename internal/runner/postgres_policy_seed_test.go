package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultPostgresPolicySeedSQLMatchesCommittedArtifact(t *testing.T) {
	artifactPath := filepath.Join("..", "..", "deploy", "postgres", "10_policy_active_default_seed.sql")
	raw, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatalf("read postgres policy seed artifact: %v", err)
	}
	generated, err := DefaultPostgresPolicySeedSQL(mustReadDefaultPolicy(t))
	if err != nil {
		t.Fatalf("generate postgres policy seed sql: %v", err)
	}
	if string(raw) != generated {
		t.Fatalf("postgres policy seed artifact is out of date: %s", artifactPath)
	}
}
