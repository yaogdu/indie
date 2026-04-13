package metrics

import (
	"testing"

	"indie/internal/model"
)

func TestSnapshotIncludesPerChannelCounters(t *testing.T) {
	engine := NewEngine()

	engine.ObserveChannelCall(model.ChannelLIPC)
	engine.ObserveChannelCall(model.ChannelLHTTP)
	engine.ObserveChannelCall(model.ChannelLHTTP)
	engine.ObserveChannelCall(model.ChannelCHTTPS)
	engine.ObserveChannelDenied(model.ChannelLHTTP)
	engine.ObserveChannelDenied(model.ChannelCHTTPS)

	snap := engine.Snapshot()
	if snap.Processed24h != 4 {
		t.Fatalf("expected processed_24h=4, got %d", snap.Processed24h)
	}
	if len(snap.Channels) < 3 {
		t.Fatalf("expected at least 3 channel snapshots, got %d", len(snap.Channels))
	}

	lipc := snap.Channels[string(model.ChannelLIPC)]
	if lipc.Processed24h != 1 || lipc.Total60 != 1 || lipc.Denied60 != 0 {
		t.Fatalf("unexpected L-IPC snapshot: %#v", lipc)
	}

	lhttp := snap.Channels[string(model.ChannelLHTTP)]
	if lhttp.Processed24h != 2 || lhttp.Total60 != 2 || lhttp.Denied60 != 1 {
		t.Fatalf("unexpected L-HTTP snapshot: %#v", lhttp)
	}
	if lhttp.DenyRate != 50 {
		t.Fatalf("expected L-HTTP deny_rate=50, got %f", lhttp.DenyRate)
	}

	chttps := snap.Channels[string(model.ChannelCHTTPS)]
	if chttps.Processed24h != 1 || chttps.Total60 != 1 || chttps.Denied60 != 1 {
		t.Fatalf("unexpected C-HTTPS snapshot: %#v", chttps)
	}
	if chttps.DenyRate != 100 {
		t.Fatalf("expected C-HTTPS deny_rate=100, got %f", chttps.DenyRate)
	}
}
