package dashboard

import (
	"strings"

	"indie/internal/consoleauth"
	"indie/internal/cost"
	"indie/internal/model"
	"indie/internal/pricing"
	"indie/internal/runtimeconfig"
)

func visibleCredentialHashFromIdentity(identity map[string]string) string {
	if hash := strings.TrimSpace(identity["credential_hash"]); hash != "" {
		return hash
	}
	if raw := strings.TrimSpace(identity["credential_raw"]); raw != "" {
		return runtimeconfig.HashConsoleSecret(raw)
	}
	return ""
}

func filterAuditEventsForViewer(items []model.AuditEvent, viewer consoleauth.Viewer) []model.AuditEvent {
	if viewer.IsAdmin() || len(items) == 0 {
		return items
	}
	out := make([]model.AuditEvent, 0, len(items))
	for _, item := range items {
		hash := visibleCredentialHashFromIdentity(item.Identity)
		if hash == "" {
			hash = runtimeconfig.HashConsoleSecret(item.APIKey)
		}
		if viewer.CanSeeCredentialHash(hash) {
			out = append(out, item)
		}
	}
	return out
}

func filterCostSnapshotForViewer(snapshot cost.Snapshot, viewer consoleauth.Viewer) cost.Snapshot {
	if viewer.IsAdmin() || len(snapshot.Sessions) == 0 {
		return snapshot
	}
	filtered := make([]cost.SessionSnapshot, 0, len(snapshot.Sessions))
	for _, session := range snapshot.Sessions {
		if viewer.CanSeeCredentialHash(runtimeconfig.HashConsoleSecret(session.APIKey)) {
			filtered = append(filtered, session)
		}
	}
	return cost.SnapshotFromSessions(cost.Config{
		Enabled:            snapshot.Enabled,
		TaskBudgetUSD:      snapshot.BudgetUSD,
		DefaultInputPer1K:  snapshot.DefaultInputPer1K,
		DefaultOutputPer1K: snapshot.DefaultOutputPer1K,
	}, pricing.Rates{
		Default: pricing.ModelRate{
			InputPer1KUSD:  snapshot.DefaultInputPer1K,
			OutputPer1KUSD: snapshot.DefaultOutputPer1K,
		},
		Models: map[string]pricing.ModelRate{},
	}, filtered)
}
