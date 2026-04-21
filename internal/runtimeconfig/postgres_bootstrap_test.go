package runtimeconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPostgresSchemaSQLMatchesCommittedArtifact(t *testing.T) {
	artifactPath := filepath.Join("..", "..", "deploy", "postgres", "00_runtime_shared_state_schema.sql")
	raw, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatalf("read postgres schema artifact: %v", err)
	}
	generated := PostgresSchemaSQL()
	if string(raw) != generated {
		t.Fatalf("postgres schema artifact is out of date: %s", artifactPath)
	}
}
