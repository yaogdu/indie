package cp

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"indie/internal/clusterstate"
)

type clusterContractNode struct {
	Node               nodeView  `json:"node"`
	SharedStateDriver  string    `json:"shared_state_driver,omitempty"`
	SharedStateProfile string    `json:"shared_state_profile,omitempty"`
	CoordinationDriver string    `json:"coordination_driver,omitempty"`
	SupportedTopology  bool      `json:"supported_topology"`
	SupportKnown       bool      `json:"support_known"`
	ConfigVersion      string    `json:"config_version,omitempty"`
	ConfigHash         string    `json:"config_hash,omitempty"`
	ConfigCovered      bool      `json:"config_covered"`
	PolicyVersion      string    `json:"policy_version,omitempty"`
	PolicyStatus       string    `json:"policy_status,omitempty"`
	PolicyConverged    bool      `json:"policy_converged"`
	Warnings           []string  `json:"warnings,omitempty"`
	LastConfigApplied  time.Time `json:"last_config_applied,omitempty"`
}

type clusterContractResponse struct {
	ClusterID              string                `json:"cluster_id,omitempty"`
	GeneratedAt            time.Time             `json:"generated_at"`
	Status                 string                `json:"status"`
	Supported              bool                  `json:"supported"`
	NodeCount              int                   `json:"node_count"`
	ActiveNodes            int                   `json:"active_nodes"`
	ReadyNodes             int                   `json:"ready_nodes"`
	HealthyNodes           int                   `json:"healthy_nodes"`
	StaleNodes             int                   `json:"stale_nodes"`
	DrainingNodes          int                   `json:"draining_nodes"`
	UnsupportedNodes       int                   `json:"unsupported_nodes"`
	PendingApprovals       int                   `json:"pending_approvals"`
	SharedStateDrivers     []valueCount          `json:"shared_state_drivers,omitempty"`
	CoordinationDrivers    []valueCount          `json:"coordination_drivers,omitempty"`
	ConfigTargetVersion    string                `json:"config_target_version,omitempty"`
	ConfigTargetHash       string                `json:"config_target_hash,omitempty"`
	ConfigExpectedCoverage int                   `json:"config_expected_coverage"`
	ConfigCoverage         int                   `json:"config_coverage"`
	ConfigConverged        bool                  `json:"config_converged"`
	ConfigVersions         []valueCount          `json:"config_versions,omitempty"`
	PolicyManaged          bool                  `json:"policy_managed"`
	PolicyTargetVersion    string                `json:"policy_target_version,omitempty"`
	PolicyConverged        bool                  `json:"policy_converged"`
	PolicyStatusCounts     []valueCount          `json:"policy_status_counts,omitempty"`
	Warnings               []string              `json:"warnings,omitempty"`
	Nodes                  []clusterContractNode `json:"nodes,omitempty"`
}

type nodeContractMetadata struct {
	SharedStateDriver  string
	SharedStateProfile string
	CoordinationDriver string
	SupportedTopology  bool
	SupportKnown       bool
	Warnings           []string
}

func (s *Server) handleClusterContract(w http.ResponseWriter, r *http.Request) {
	response, err := s.buildClusterContractResponse(s.requestClusterID(r))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) buildClusterContractResponse(clusterID string) (clusterContractResponse, error) {
	views, err := s.listNodeViews(clusterID, 1000)
	if err != nil {
		return clusterContractResponse{}, err
	}
	response := clusterContractResponse{
		ClusterID:           clusterID,
		GeneratedAt:         s.now(),
		Status:              "healthy",
		ConfigConverged:     true,
		PolicyConverged:     true,
		SharedStateDrivers:  nil,
		CoordinationDrivers: nil,
	}
	activeNodeIDs := make([]string, 0, len(views))
	activeNodeSet := make(map[string]struct{}, len(views))
	driverCounts := map[string]int{}
	coordCounts := map[string]int{}
	nodeIndex := make(map[string]int, len(views))
	for _, view := range views {
		meta := parseNodeContractMetadata(view)
		item := clusterContractNode{
			Node:               view,
			SharedStateDriver:  firstNonEmpty(meta.SharedStateDriver, "(unknown)"),
			SharedStateProfile: firstNonEmpty(meta.SharedStateProfile, "(unknown)"),
			CoordinationDriver: firstNonEmpty(meta.CoordinationDriver, "(unknown)"),
			SupportedTopology:  meta.SupportedTopology,
			SupportKnown:       meta.SupportKnown,
			PolicyVersion:      view.PolicyVersion,
			PolicyStatus:       firstNonEmpty(view.PolicyPublishStatus, "MISSING"),
			Warnings:           append([]string(nil), meta.Warnings...),
		}
		response.NodeCount++
		if view.Ready {
			response.ReadyNodes++
		}
		switch view.Health {
		case "healthy":
			response.HealthyNodes++
		case "stale":
			response.StaleNodes++
		case "draining":
			response.DrainingNodes++
		}
		if !clusterContractNodeExcluded(view) {
			response.ActiveNodes++
			activeNodeIDs = append(activeNodeIDs, view.NodeID)
			activeNodeSet[view.NodeID] = struct{}{}
			driverCounts[item.SharedStateDriver]++
			coordCounts[item.CoordinationDriver]++
			if !item.SupportKnown {
				item.Warnings = append(item.Warnings, "cluster support metadata unavailable")
				response.UnsupportedNodes++
			} else if !item.SupportedTopology {
				response.UnsupportedNodes++
			}
		}
		nodeIndex[view.NodeID] = len(response.Nodes)
		response.Nodes = append(response.Nodes, item)
	}
	if s.stores != nil && s.stores.Approvals != nil {
		response.PendingApprovals = len(s.stores.Approvals.ListPending(1000))
	}
	response.SharedStateDrivers = countMapToSlice(driverCounts, 8)
	response.CoordinationDrivers = countMapToSlice(coordCounts, 8)

	versions, err := s.clusterConfigVersions(clusterID, 200)
	if err != nil {
		return clusterContractResponse{}, err
	}
	response.applyConfigContract(versions, activeNodeIDs, activeNodeSet, nodeIndex)
	response.applyPolicyContract(s.latestPolicyVersion(), activeNodeIDs, nodeIndex)
	response.Warnings = responseWarnings(response, len(driverCounts), len(coordCounts))
	response.Status = contractStatus(response)
	response.Supported = response.Status == "healthy"
	return response, nil
}

func (s *Server) clusterConfigVersions(clusterID string, limit int) ([]clusterstate.ConfigVersion, error) {
	if s.stores == nil || s.stores.ConfigVersions == nil {
		return nil, nil
	}
	items, err := s.stores.ConfigVersions.List(limit)
	if err != nil {
		return nil, err
	}
	filtered := make([]clusterstate.ConfigVersion, 0, len(items))
	for _, item := range items {
		if clusterID != "" && strings.TrimSpace(item.ClusterID) != clusterID {
			continue
		}
		source := strings.ToLower(strings.TrimSpace(item.Source))
		if strings.HasPrefix(source, "policy") {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered, nil
}

func (s *Server) latestPolicyVersion() *PolicyVersion {
	items, err := s.runtimeStore.ListPolicyVersions(1)
	if err != nil || len(items) == 0 {
		return nil
	}
	item := items[0]
	return &item
}

func (r *clusterContractResponse) applyConfigContract(versions []clusterstate.ConfigVersion, activeNodeIDs []string, activeNodeSet map[string]struct{}, nodeIndex map[string]int) {
	r.ConfigExpectedCoverage = len(activeNodeIDs)
	if len(activeNodeIDs) == 0 {
		r.ConfigConverged = true
		return
	}
	nodeLatest := make(map[string]clusterstate.ConfigVersion, len(activeNodeIDs))
	for _, version := range versions {
		covered := clusterstate.ConfigVersionCoveredNodes(version)
		for _, nodeID := range covered {
			if _, ok := activeNodeSet[nodeID]; !ok {
				continue
			}
			if _, exists := nodeLatest[nodeID]; exists {
				continue
			}
			nodeLatest[nodeID] = version
		}
	}
	hashCounts := map[string]int{}
	for _, nodeID := range activeNodeIDs {
		idx, ok := nodeIndex[nodeID]
		if !ok {
			continue
		}
		version, exists := nodeLatest[nodeID]
		if !exists {
			hashCounts["(missing)"]++
			r.Nodes[idx].Warnings = append(r.Nodes[idx].Warnings, "config version coverage missing")
			continue
		}
		r.Nodes[idx].ConfigVersion = version.Version
		r.Nodes[idx].ConfigHash = firstNonEmpty(version.Hash, version.Version)
		r.Nodes[idx].LastConfigApplied = version.AppliedAt
		hashCounts[firstNonEmpty(version.Hash, version.Version, version.Version)]++
	}
	if len(versions) == 0 {
		r.ConfigConverged = false
		return
	}
	target := versions[0]
	r.ConfigTargetVersion = target.Version
	r.ConfigTargetHash = firstNonEmpty(target.Hash, target.Version)
	targetCovered := make(map[string]struct{}, len(activeNodeIDs))
	for _, nodeID := range clusterstate.ConfigVersionCoveredNodes(target) {
		if _, ok := activeNodeSet[nodeID]; ok {
			targetCovered[nodeID] = struct{}{}
		}
	}
	for _, nodeID := range activeNodeIDs {
		if _, ok := targetCovered[nodeID]; ok {
			r.ConfigCoverage++
			if idx, exists := nodeIndex[nodeID]; exists {
				r.Nodes[idx].ConfigCovered = true
			}
		}
	}
	r.ConfigConverged = r.ConfigTargetHash != "" && r.ConfigCoverage == len(activeNodeIDs)
	r.ConfigVersions = countMapToSlice(hashCounts, 8)
}

func (r *clusterContractResponse) applyPolicyContract(target *PolicyVersion, activeNodeIDs []string, nodeIndex map[string]int) {
	if target == nil || strings.TrimSpace(target.Version) == "" {
		r.PolicyManaged = false
		r.PolicyConverged = true
		return
	}
	r.PolicyManaged = true
	r.PolicyTargetVersion = target.Version
	statusCounts := map[string]int{}
	converged := 0
	for _, nodeID := range activeNodeIDs {
		idx, ok := nodeIndex[nodeID]
		if !ok {
			continue
		}
		status := firstNonEmpty(strings.ToUpper(strings.TrimSpace(r.Nodes[idx].PolicyStatus)), "MISSING")
		statusCounts[status]++
		if r.Nodes[idx].Node.PolicyVersion == target.Version && status == "APPLIED" {
			r.Nodes[idx].PolicyConverged = true
			converged++
			continue
		}
		r.Nodes[idx].Warnings = append(r.Nodes[idx].Warnings, fmt.Sprintf("policy rollout not converged: want %s/APPLIED got %s/%s", target.Version, firstNonEmpty(r.Nodes[idx].Node.PolicyVersion, "-"), status))
	}
	r.PolicyStatusCounts = countMapToSlice(statusCounts, 8)
	r.PolicyConverged = converged == len(activeNodeIDs)
}

func parseNodeContractMetadata(view nodeView) nodeContractMetadata {
	warnings := splitContractWarnings(view.Metadata["cluster_support_warnings"])
	supportedRaw := strings.ToLower(strings.TrimSpace(view.Metadata["cluster_supported_topology"]))
	meta := nodeContractMetadata{
		SharedStateDriver:  strings.TrimSpace(view.Metadata["shared_state_driver"]),
		SharedStateProfile: strings.TrimSpace(view.Metadata["shared_state_profile"]),
		CoordinationDriver: strings.TrimSpace(view.Metadata["coordination_driver"]),
		SupportedTopology:  supportedRaw == "true" || supportedRaw == "1" || supportedRaw == "yes",
		SupportKnown:       supportedRaw != "",
		Warnings:           warnings,
	}
	return meta
}

func splitContractWarnings(raw string) []string {
	parts := strings.Split(strings.TrimSpace(raw), "\n")
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, ok := seen[part]; ok {
			continue
		}
		seen[part] = struct{}{}
		out = append(out, part)
	}
	return out
}

func clusterContractNodeExcluded(view nodeView) bool {
	return strings.EqualFold(view.State, string(clusterstate.NodeStateExited)) || strings.EqualFold(view.Health, "exited")
}

func responseWarnings(response clusterContractResponse, sharedDrivers, coordinationDrivers int) []string {
	warnings := make([]string, 0, 8)
	add := func(format string, args ...any) {
		message := strings.TrimSpace(fmt.Sprintf(format, args...))
		if message == "" {
			return
		}
		for _, existing := range warnings {
			if existing == message {
				return
			}
		}
		warnings = append(warnings, message)
	}
	if response.NodeCount == 0 || response.ActiveNodes == 0 {
		add("no active workers registered for cluster")
	}
	if response.UnsupportedNodes > 0 {
		add("%d active worker(s) are not on a supported clustered topology", response.UnsupportedNodes)
	}
	if sharedDrivers > 1 {
		add("mixed shared-state drivers detected across active workers")
	}
	if coordinationDrivers > 1 {
		add("mixed coordination drivers detected across active workers")
	}
	if response.StaleNodes > 0 {
		add("%d worker(s) are stale", response.StaleNodes)
	}
	if response.DrainingNodes > 0 {
		add("%d worker(s) are draining", response.DrainingNodes)
	}
	if !response.ConfigConverged {
		add("config rollout is not converged across active workers")
	}
	if response.PolicyManaged && !response.PolicyConverged {
		add("policy rollout is not converged across active workers")
	}
	for _, node := range response.Nodes {
		for _, warning := range node.Warnings {
			add("%s: %s", node.Node.NodeID, warning)
		}
	}
	sort.Strings(warnings)
	return warnings
}

func contractStatus(response clusterContractResponse) string {
	if response.NodeCount == 0 || response.ActiveNodes == 0 || response.UnsupportedNodes > 0 || response.StaleNodes > 0 {
		return "unsupported"
	}
	if !response.ConfigConverged || (response.PolicyManaged && !response.PolicyConverged) || response.DrainingNodes > 0 {
		return "degraded"
	}
	return "healthy"
}
