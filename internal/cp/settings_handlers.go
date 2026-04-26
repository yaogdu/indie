package cp

import (
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

type controlPlaneConfigVersionsResponse struct {
	GeneratedAt time.Time               `json:"generated_at"`
	ConfigPath  string                  `json:"config_path,omitempty"`
	Items       []runtimeconfig.Version `json:"items"`
}

type controlPlaneRollbackRequest struct {
	VersionID int64 `json:"version_id"`
}

func (s *Server) configGovernanceAvailable() bool {
	return s.configStore != nil && s.configPath != ""
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		response := map[string]any{
			"config_path": s.configPath,
			"settings":    controlPlaneSettingsSnapshot(s.runtimeConfigSnapshot()),
		}
		if s.configGovernanceAvailable() {
			if absPath, err := filepath.Abs(s.configPath); err == nil {
				response["config_path"] = absPath
			}
			candidates := runtimeconfig.VersionPathCandidates(response["config_path"].(string), s.configPath)
			if versions, err := s.configStore.ListVersionsByPaths(runtimeconfig.ScopeConfig, 1, candidates...); err == nil && len(versions) > 0 {
				response["latest_version"] = runtimeconfig.VersionWithDisplayPath(versions[0], s.configPath)
			}
		}
		writeJSON(w, http.StatusOK, response)
	case http.MethodPost:
		if !s.requireWriteLeader(w, r) {
			return
		}
		if !s.configGovernanceAvailable() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "control-plane config governance is unavailable"})
			return
		}
		var changes map[string]any
		if err := decodeJSONBody(r, 1<<20, &changes); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		s.settingsMu.Lock()
		defer s.settingsMu.Unlock()
		result, err := updateControlPlaneConfigFromDashboard(s.configPath, changes)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if len(result.ChangedFields) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":                      true,
				"config_path":             result.ConfigPath,
				"changed_fields":          []string{},
				"applied_runtime_fields":  []string{},
				"restart_required_fields": []string{},
				"unchanged_fields":        []string{},
				"settings":                controlPlaneSettingsSnapshot(s.runtimeConfigSnapshot()),
			})
			return
		}
		version, err := recordControlPlaneConfigVersion(s.configStore, result.ConfigPath, "control_plane_settings_api", fmt.Sprintf("control-plane settings update (%d fields)", len(result.ChangedFields)), result.ChangedFields, nil, nil, 0)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		newCfg, err := config.Load(result.ConfigPath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		outcome := s.applyConfig(newCfg)
		applied, restart, unchanged := classifyControlPlaneSettingsChanges(result.ChangedFields, outcome)
		if version.ID > 0 {
			if _, err := s.configStore.UpdateVersionMetadata(version.ID, applied, restart); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                      true,
			"config_path":             result.ConfigPath,
			"version_id":              version.ID,
			"changed_fields":          result.ChangedFields,
			"applied_runtime_fields":  applied,
			"restart_required_fields": restart,
			"unchanged_fields":        unchanged,
			"settings":                controlPlaneSettingsSnapshot(outcome.Effective),
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
	}
}

func (s *Server) handleConfigVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !s.configGovernanceAvailable() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "control-plane config governance is unavailable"})
		return
	}
	absPath, err := filepath.Abs(s.configPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	limit := parseLimit(r.URL.Query().Get("limit"), 20)
	candidates := runtimeconfig.VersionPathCandidates(absPath, s.configPath)
	items, err := s.configStore.ListVersionsByPaths(runtimeconfig.ScopeConfig, limit, candidates...)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	items = runtimeconfig.VersionsWithDisplayPath(items, s.configPath)
	writeJSON(w, http.StatusOK, controlPlaneConfigVersionsResponse{GeneratedAt: s.now(), ConfigPath: absPath, Items: items})
}

func (s *Server) handleConfigRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if !s.requireWriteLeader(w, r) {
		return
	}
	if !s.configGovernanceAvailable() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "control-plane config governance is unavailable"})
		return
	}
	var req controlPlaneRollbackRequest
	if err := decodeJSONBody(r, 1<<20, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.VersionID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "version_id is required"})
		return
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	result, err := rollbackControlPlaneConfigVersion(s.configStore, req.VersionID, s.configPath, s)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}
