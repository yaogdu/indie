package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"indie/internal/consoleauth"
	"indie/internal/runtimeconfig"
)

const authSessionCookieName = "indie_dashboard_session"

type viewerContextKey struct{}

func legacyTokenViewer() consoleauth.Viewer {
	return consoleauth.Viewer{
		User: runtimeconfig.ConsoleUser{
			Username: "legacy-token",
			Role:     runtimeconfig.ConsoleUserRoleAdmin,
		},
	}
}

func isLegacyTokenViewer(viewer consoleauth.Viewer) bool {
	return viewer.User.ID == 0 && strings.EqualFold(strings.TrimSpace(viewer.User.Username), "legacy-token")
}

func (s *Server) SetConsoleAuth(service *consoleauth.Service) {
	s.tokenMu.Lock()
	s.consoleAuth = service
	s.tokenMu.Unlock()
}

func (s *Server) consoleAuthService() *consoleauth.Service {
	s.tokenMu.RLock()
	defer s.tokenMu.RUnlock()
	return s.consoleAuth
}

func (s *Server) extractSessionToken(r *http.Request) string {
	if token := strings.TrimSpace(r.Header.Get("X-Session-Token")); token != "" {
		return token
	}
	if c, err := r.Cookie(authSessionCookieName); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     authSessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((12 * time.Hour).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     authSessionCookieName,
		Path:     "/",
		Value:    "",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) authenticateRequestWithSession(r *http.Request) (consoleauth.Viewer, bool, error) {
	service := s.consoleAuthService()
	if service == nil {
		return consoleauth.Viewer{}, false, nil
	}
	return service.ViewerForSession(r.Context(), s.extractSessionToken(r))
}

func viewerFromContext(ctx context.Context) (consoleauth.Viewer, bool) {
	if ctx == nil {
		return consoleauth.Viewer{}, false
	}
	viewer, ok := ctx.Value(viewerContextKey{}).(consoleauth.Viewer)
	return viewer, ok
}

func withViewer(r *http.Request, viewer consoleauth.Viewer) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), viewerContextKey{}, viewer))
}

func (s *Server) authViewer(r *http.Request) (consoleauth.Viewer, bool) {
	if viewer, ok := viewerFromContext(r.Context()); ok {
		return viewer, true
	}
	viewer, ok, _ := s.authenticateRequestWithSession(r)
	return viewer, ok
}

func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		viewer, ok := s.authViewer(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		if !viewer.IsAdmin() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		next(w, withViewer(r, viewer))
	}
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	viewer, ok := s.authViewer(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	mode := "session"
	if isLegacyTokenViewer(viewer) {
		mode = "token"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"mode":         mode,
		"legacy_token": mode == "token",
		"user":         viewer.User,
		"role":         viewer.User.Role,
	})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if service := s.consoleAuthService(); service != nil {
		_ = service.Logout(r.Context(), s.extractSessionToken(r))
	}
	s.clearSessionCookie(w, r)
	s.setAuthCookie(w, r, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAccountPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	viewer, ok := s.authViewer(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	if isLegacyTokenViewer(viewer) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "legacy token sessions cannot change account password"})
		return
	}
	service := s.consoleAuthService()
	if service == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "console auth disabled"})
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	updated, err := service.ChangeOwnPassword(r.Context(), viewer, req.CurrentPassword, req.NewPassword)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, consoleauth.ErrInvalidCredentials) {
			status = http.StatusUnauthorized
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": updated})
}

func (s *Server) handleAccessUsers(w http.ResponseWriter, r *http.Request) {
	viewer, ok := s.authViewer(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	service := s.consoleAuthService()
	if service == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "console auth disabled"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := service.ListUsers(r.Context(), viewer)
		if err != nil {
			status := http.StatusForbidden
			if !errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusInternalServerError
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
	case http.MethodPost:
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		created, err := service.CreateUser(r.Context(), viewer, req.Username, req.Password, req.Role)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": created})
	case http.MethodPatch:
		var req struct {
			UserID   int64  `json:"user_id"`
			Role     string `json:"role"`
			Disabled bool   `json:"disabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		updated, err := service.UpdateUserRole(r.Context(), viewer, req.UserID, req.Role, req.Disabled)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": updated})
	case http.MethodDelete:
		var req struct {
			UserID int64 `json:"user_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		if err := service.DeleteUser(r.Context(), viewer, req.UserID); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleAccessUserPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	viewer, ok := s.authViewer(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	service := s.consoleAuthService()
	if service == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "console auth disabled"})
		return
	}
	var req struct {
		UserID              int64  `json:"user_id"`
		NewPassword         string `json:"new_password"`
		ForcePasswordChange bool   `json:"force_password_change"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	updated, err := service.ResetUserPassword(r.Context(), viewer, req.UserID, req.NewPassword, req.ForcePasswordChange)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, consoleauth.ErrForbidden) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "user": updated})
}

func (s *Server) handleAccessCredentials(w http.ResponseWriter, r *http.Request) {
	viewer, ok := s.authViewer(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	service := s.consoleAuthService()
	if service == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "console auth disabled"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := service.ListCredentials(r.Context(), viewer)
		if err != nil {
			status := http.StatusForbidden
			if !errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusInternalServerError
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items})
	case http.MethodPost:
		var req struct {
			OwnerUserID int64  `json:"owner_user_id"`
			Label       string `json:"label"`
			Kind        string `json:"kind"`
			Provider    string `json:"provider"`
			ProfileID   string `json:"profile_id"`
			Secret      string `json:"secret"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		created, err := service.CreateCredential(r.Context(), viewer, req.OwnerUserID, req.Label, req.Kind, req.Provider, req.ProfileID, req.Secret)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "credential": created})
	case http.MethodPatch:
		var req struct {
			ID          int64  `json:"id"`
			OwnerUserID int64  `json:"owner_user_id"`
			Label       string `json:"label"`
			Kind        string `json:"kind"`
			Provider    string `json:"provider"`
			ProfileID   string `json:"profile_id"`
			Enabled     bool   `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		updated, err := service.UpdateCredential(r.Context(), viewer, runtimeconfig.ConsoleCredential{
			ID:          req.ID,
			OwnerUserID: req.OwnerUserID,
			Label:       req.Label,
			Kind:        req.Kind,
			Provider:    req.Provider,
			ProfileID:   req.ProfileID,
			Enabled:     req.Enabled,
		})
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "credential": updated})
	case http.MethodDelete:
		var req struct {
			ID int64 `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		if err := service.DeleteCredential(r.Context(), viewer, req.ID); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, consoleauth.ErrForbidden) {
				status = http.StatusForbidden
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) SetAccessGovernanceProvider(provider func() (map[string]any, error)) {
	s.tokenMu.Lock()
	s.accessGovernanceFn = provider
	s.tokenMu.Unlock()
}

func (s *Server) SetAccessGovernanceUpdater(updater func(map[string]any) (map[string]any, error)) {
	s.tokenMu.Lock()
	s.accessGovernanceSet = updater
	s.tokenMu.Unlock()
}

func (s *Server) handleAccessGovernance(w http.ResponseWriter, r *http.Request) {
	s.tokenMu.RLock()
	provider := s.accessGovernanceFn
	updater := s.accessGovernanceSet
	s.tokenMu.RUnlock()
	switch r.Method {
	case http.MethodGet:
		if provider == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "access governance unavailable"})
			return
		}
		payload, err := provider()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, payload)
	case http.MethodPatch, http.MethodPost:
		if updater == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "access governance update unavailable"})
			return
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		result, err := updater(payload)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, ErrBadSettingsRequest) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}
