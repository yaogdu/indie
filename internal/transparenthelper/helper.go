package transparenthelper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const helperDisableEnv = "INDIE_TRANSPARENT_HELPER_DISABLE"

var httpDoTimeout = 5 * time.Second

type Request struct {
	Mode            string   `json:"mode,omitempty"`
	Listener        string   `json:"listener,omitempty"`
	Targets         []string `json:"targets,omitempty"`
	FailOpen        string   `json:"fail_open,omitempty"`
	StateDir        string   `json:"state_dir,omitempty"`
	ExcludeUID      string   `json:"exclude_uid,omitempty"`
	SkipHealthCheck bool     `json:"skip_health_check,omitempty"`
	DryRun          bool     `json:"dry_run,omitempty"`
}

type Result struct {
	OK           bool     `json:"ok"`
	Action       string   `json:"action,omitempty"`
	Platform     string   `json:"platform,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Listener     string   `json:"listener,omitempty"`
	HealthURL    string   `json:"health_url,omitempty"`
	HealthResult string   `json:"health_result,omitempty"`
	FailOpen     string   `json:"fail_open,omitempty"`
	RulesActive  bool     `json:"rules_active"`
	Message      string   `json:"message,omitempty"`
	Targets      []string `json:"targets,omitempty"`
	ResolvedIPs  []string `json:"resolved_ips,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
	Commands     []string `json:"commands,omitempty"`
}

type ServiceOptions struct {
	SocketPath string
	ScriptPath string
	OwnerUID   int
	OwnerGID   int
}

type Service struct {
	opts ServiceOptions
}

func DefaultSocketPathForUID(uid int) string {
	if uid <= 0 {
		uid = os.Getuid()
	}
	return filepath.Join("/var/run", fmt.Sprintf("indie-transparent-helper-%d.sock", uid))
}

func DefaultSocketPath() string {
	return DefaultSocketPathForUID(os.Getuid())
}

func DefaultScriptPath() string {
	exe, err := os.Executable()
	if err == nil {
		candidate := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "scripts", "transparent_interception.sh"))
		if _, statErr := os.Stat(candidate); statErr == nil {
			return candidate
		}
	}
	return filepath.Join("scripts", "transparent_interception.sh")
}

func NewService(opts ServiceOptions) *Service {
	if strings.TrimSpace(opts.SocketPath) == "" {
		opts.SocketPath = DefaultSocketPath()
	}
	if strings.TrimSpace(opts.ScriptPath) == "" {
		opts.ScriptPath = DefaultScriptPath()
	}
	return &Service{opts: opts}
}

func SocketExists(path string) bool {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return false
	}
	st, err := os.Stat(trimmed)
	if err != nil {
		return false
	}
	return (st.Mode() & os.ModeSocket) != 0
}

func Call(ctx context.Context, socketPath, action string, req Request) (Result, error) {
	socketPath = strings.TrimSpace(socketPath)
	if socketPath == "" {
		return Result{}, errors.New("transparent helper socket path is required")
	}
	body, err := json.Marshal(req)
	if err != nil {
		return Result{}, fmt.Errorf("marshal helper request: %w", err)
	}
	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
			},
		},
		Timeout: httpDoTimeout,
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://unix/v1/"+strings.TrimSpace(action), bytes.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("build helper request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(request)
	if err != nil {
		return Result{}, fmt.Errorf("call transparent helper: %w", err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return Result{}, fmt.Errorf("read helper response: %w", err)
	}
	var result Result
	if err := json.Unmarshal(payload, &result); err != nil {
		return Result{}, fmt.Errorf("decode helper response: %w", err)
	}
	if resp.StatusCode >= 400 {
		if strings.TrimSpace(result.Message) == "" {
			result.Message = strings.TrimSpace(string(payload))
		}
		return result, fmt.Errorf("transparent helper returned status %d", resp.StatusCode)
	}
	return result, nil
}

func (s *Service) Serve(ctx context.Context) error {
	if s == nil {
		return errors.New("transparent helper service is nil")
	}
	socketPath := strings.TrimSpace(s.opts.SocketPath)
	if socketPath == "" {
		return errors.New("transparent helper socket path is required")
	}
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o755); err != nil {
		return fmt.Errorf("mkdir helper socket dir: %w", err)
	}
	_ = os.Remove(socketPath)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return fmt.Errorf("listen helper socket: %w", err)
	}
	defer func() {
		_ = ln.Close()
		_ = os.Remove(socketPath)
	}()
	if s.opts.OwnerUID >= 0 || s.opts.OwnerGID >= 0 {
		uid := s.opts.OwnerUID
		gid := s.opts.OwnerGID
		if uid < 0 {
			uid = os.Getuid()
		}
		if gid < 0 {
			gid = os.Getgid()
		}
		if err := os.Chown(socketPath, uid, gid); err != nil {
			return fmt.Errorf("chown helper socket: %w", err)
		}
		if err := os.Chmod(socketPath, 0o660); err != nil {
			return fmt.Errorf("chmod helper socket: %w", err)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	for _, action := range []string{"validate", "render", "enable", "disable", "status"} {
		action := action
		mux.HandleFunc("/v1/"+action, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				writeJSON(w, http.StatusMethodNotAllowed, Result{OK: false, Action: action, Message: "method_not_allowed"})
				return
			}
			defer r.Body.Close()
			var req Request
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
				writeJSON(w, http.StatusBadRequest, Result{OK: false, Action: action, Message: "invalid_json_body"})
				return
			}
			res, err := s.runScriptAction(r.Context(), action, req)
			if err != nil {
				if strings.TrimSpace(res.Message) == "" {
					res.Message = err.Error()
				}
				writeJSON(w, http.StatusInternalServerError, res)
				return
			}
			writeJSON(w, http.StatusOK, res)
		})
	}
	server := &http.Server{Handler: mux}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Service) runScriptAction(ctx context.Context, action string, req Request) (Result, error) {
	scriptPath := strings.TrimSpace(s.opts.ScriptPath)
	if scriptPath == "" {
		return Result{OK: false, Action: action, Message: "helper_script_path_missing"}, errors.New("transparent helper script path is required")
	}
	args := []string{scriptPath, action, "--json"}
	if strings.TrimSpace(req.Mode) != "" {
		args = append(args, "--mode", strings.TrimSpace(req.Mode))
	}
	if strings.TrimSpace(req.Listener) != "" {
		args = append(args, "--listener", strings.TrimSpace(req.Listener))
	}
	if len(req.Targets) > 0 {
		args = append(args, "--targets", strings.Join(req.Targets, ","))
	}
	if strings.TrimSpace(req.FailOpen) != "" {
		args = append(args, "--fail-open", strings.TrimSpace(req.FailOpen))
	}
	if strings.TrimSpace(req.StateDir) != "" {
		args = append(args, "--state-dir", strings.TrimSpace(req.StateDir))
	}
	if strings.TrimSpace(req.ExcludeUID) != "" {
		args = append(args, "--exclude-uid", strings.TrimSpace(req.ExcludeUID))
	}
	if req.SkipHealthCheck {
		args = append(args, "--skip-health-check")
	}
	if req.DryRun {
		args = append(args, "--dry-run")
	}
	cmd := exec.CommandContext(ctx, "bash", args...)
	cmd.Env = append(os.Environ(), helperDisableEnv+"=1")
	output, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		if err != nil {
			return Result{OK: false, Action: action, Message: err.Error()}, fmt.Errorf("run helper script: %w", err)
		}
		return Result{OK: false, Action: action, Message: "helper_script_empty_output"}, errors.New("transparent helper script returned empty output")
	}
	var result Result
	if decodeErr := decodeResult(trimmed, &result); decodeErr != nil {
		if err != nil {
			return Result{OK: false, Action: action, Message: strings.TrimSpace(trimmed)}, fmt.Errorf("decode helper script output: %w", err)
		}
		return Result{OK: false, Action: action, Message: strings.TrimSpace(trimmed)}, fmt.Errorf("decode helper script output: %w", decodeErr)
	}
	if result.Action == "" {
		result.Action = action
	}
	if err != nil {
		return result, nil
	}
	return result, nil
}

func RenderOutput(w io.Writer, action string, jsonMode bool, result Result) error {
	if jsonMode {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		return enc.Encode(result)
	}
	switch action {
	case "render", "enable", "disable":
		if len(result.Commands) > 0 {
			for _, cmd := range result.Commands {
				if _, err := fmt.Fprintln(w, cmd); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if _, err := fmt.Fprintln(w, strings.TrimSpace(result.Message)); err != nil {
		return err
	}
	return nil
}

func decodeResult(raw string, result *Result) error {
	trimmed := strings.TrimSpace(raw)
	if err := json.Unmarshal([]byte(trimmed), result); err == nil {
		return nil
	}
	if idx := strings.LastIndex(trimmed, "\n{"); idx >= 0 {
		return json.Unmarshal([]byte(strings.TrimSpace(trimmed[idx+1:])), result)
	}
	return json.Unmarshal([]byte(trimmed), result)
}

func ParseTargetsCSV(raw string) []string {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func MustUID(text string) (int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return -1, nil
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, err
	}
	return v, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
