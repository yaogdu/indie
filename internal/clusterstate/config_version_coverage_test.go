package clusterstate

import (
	"testing"
	"time"
)

func TestMemoryConfigVersionStoreMergesNodeCoverage(t *testing.T) {
	store := NewMemoryConfigVersionStore()
	appliedAt := time.Date(2026, 4, 18, 7, 0, 0, 0, time.UTC)
	if _, err := store.Put(ConfigVersion{Version: "cfg-hash", Hash: "cfg-hash", ClusterID: "cluster-prod", NodeID: "worker-a", AppliedAt: appliedAt}); err != nil {
		t.Fatalf("put worker-a version: %v", err)
	}
	if _, err := store.Put(ConfigVersion{Version: "cfg-hash", Hash: "cfg-hash", ClusterID: "cluster-prod", NodeID: "worker-b", AppliedAt: appliedAt.Add(time.Minute)}); err != nil {
		t.Fatalf("put worker-b version: %v", err)
	}
	item, ok, err := store.Get("cfg-hash")
	if err != nil || !ok {
		t.Fatalf("get merged version: ok=%v err=%v", ok, err)
	}
	nodes := ConfigVersionCoveredNodes(item)
	if len(nodes) != 2 || nodes[0] != "worker-a" || nodes[1] != "worker-b" {
		t.Fatalf("unexpected merged nodes: %#v metadata=%#v", nodes, item.Metadata)
	}
	if item.NodeID != "worker-b" {
		t.Fatalf("expected latest writer to remain visible, got %#v", item)
	}
}
