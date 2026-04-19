package clusterstate

import (
	"sort"
	"strings"
)

const configVersionNodesMetadataKey = "node_ids"

func ConfigVersionCoveredNodes(version ConfigVersion) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, 4)
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	add(version.NodeID)
	for _, part := range strings.Split(strings.TrimSpace(version.Metadata[configVersionNodesMetadataKey]), ",") {
		add(part)
	}
	sort.Strings(out)
	return out
}

func mergeConfigVersionCoverage(existing, incoming ConfigVersion) ConfigVersion {
	merged := normalizeConfigVersion(existing)
	incoming = normalizeConfigVersion(incoming)
	if merged.Version == "" {
		merged = incoming
	}
	if incoming.ClusterID != "" {
		merged.ClusterID = incoming.ClusterID
	}
	if incoming.DeploymentMode != "" {
		merged.DeploymentMode = incoming.DeploymentMode
	}
	if incoming.NodeID != "" {
		merged.NodeID = incoming.NodeID
	}
	if incoming.Source != "" {
		merged.Source = incoming.Source
	}
	if incoming.Hash != "" {
		merged.Hash = incoming.Hash
	}
	if incoming.AppliedAt.After(merged.AppliedAt) {
		merged.AppliedAt = incoming.AppliedAt
	}
	if merged.Metadata == nil {
		merged.Metadata = map[string]string{}
	}
	for key, value := range incoming.Metadata {
		if strings.TrimSpace(key) == configVersionNodesMetadataKey {
			continue
		}
		merged.Metadata[key] = strings.TrimSpace(value)
	}
	nodes := append(ConfigVersionCoveredNodes(existing), ConfigVersionCoveredNodes(incoming)...)
	if len(nodes) > 0 {
		merged.Metadata[configVersionNodesMetadataKey] = strings.Join(uniqueSortedStrings(nodes), ",")
	}
	return normalizeConfigVersion(merged)
}

func uniqueSortedStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	sort.Strings(out)
	return out
}
