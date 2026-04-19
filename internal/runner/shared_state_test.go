package runner

import (
	"context"
	"path/filepath"
	"testing"

	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/pricing"
)

func TestInitSharedStateStoresSQLite(t *testing.T) {
	cfg := config.Default()
	cfg.Audit.SQLitePath = filepath.Join(t.TempDir(), "audit.db")
	cfg.Storage.SharedState.Driver = "sqlite"
	cfg.Storage.SharedState.SQLitePath = filepath.Join(t.TempDir(), "cluster-state.db")

	stores, closeFn, err := initSharedStateStores(cfg, pricing.Rates{
		Default: pricing.ModelRate{InputPer1KUSD: 0.001, OutputPer1KUSD: 0.002},
		Models:  map[string]pricing.ModelRate{},
	})
	if err != nil {
		t.Fatalf("init shared state stores: %v", err)
	}
	defer closeFn()

	profile := stores.Profile()
	if profile.Approvals != clusterstate.BackendSQLite || profile.Audit != clusterstate.BackendSQLite || profile.Analytics != clusterstate.BackendSQLite || profile.ConfigVersions != clusterstate.BackendSQLite || profile.Nodes != clusterstate.BackendSQLite {
		t.Fatalf("unexpected shared-state profile: %#v", profile)
	}
}

func TestInitClusterCoordinationMemory(t *testing.T) {
	cfg := config.Default()
	cfg.Storage.Coordination.Driver = "memory"
	cfg.Storage.Coordination.Prefix = "indie:test"
	cfg.Storage.Coordination.LockTTLSeconds = 9

	coordinator, closeFn, profile, err := initClusterCoordination(context.Background(), cfg)
	if err != nil {
		t.Fatalf("init cluster coordination: %v", err)
	}
	defer closeFn()
	if coordinator.BackendKind() != clusterstate.BackendMemory {
		t.Fatalf("expected memory coordination backend, got %s", coordinator.BackendKind())
	}
	if profile.Driver != clusterstate.BackendMemory || profile.Prefix != "indie:test" || profile.LockTTLSeconds != 9 {
		t.Fatalf("unexpected coordination profile: %#v", profile)
	}
}
