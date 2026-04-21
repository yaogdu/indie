package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultPostgresRuntimeSeedSQLMatchesCommittedArtifact(t *testing.T) {
	artifactPath := filepath.Join("..", "..", "deploy", "postgres", "05_runtime_defaults_seed.sql")
	raw, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatalf("read postgres runtime seed artifact: %v", err)
	}
	generated, err := DefaultPostgresRuntimeSeedSQL()
	if err != nil {
		t.Fatalf("generate postgres runtime seed sql: %v", err)
	}
	if string(raw) != generated {
		t.Fatalf("postgres runtime seed artifact is out of date: %s", artifactPath)
	}
}
