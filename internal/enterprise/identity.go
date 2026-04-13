package enterprise

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type IdentityConfig struct {
	UserEmail    string
	DeviceIDPath string
	RepoRoot     string
	AgentCommand string
}

type IdentityTuple struct {
	UserEmail  string `json:"user_email"`
	DeviceUUID string `json:"device_uuid"`
	RepoRemote string `json:"repo_remote"`
	AgentHash  string `json:"agent_hash"`
	AgentName  string `json:"agent_name"`
}

func (id IdentityTuple) Subject() string {
	if strings.TrimSpace(id.UserEmail) == "" || strings.TrimSpace(id.DeviceUUID) == "" {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(id.UserEmail)) + "+" + strings.ToLower(strings.TrimSpace(id.DeviceUUID))
}

func CollectIdentity(cfg IdentityConfig) (IdentityTuple, error) {
	out := IdentityTuple{
		UserEmail: strings.TrimSpace(cfg.UserEmail),
	}
	device, err := loadOrCreateDeviceUUID(cfg.DeviceIDPath)
	if err != nil {
		return IdentityTuple{}, err
	}
	out.DeviceUUID = device
	out.RepoRemote = detectRepoRemote(cfg.RepoRoot)
	out.AgentName, out.AgentHash = detectAgentBinary(cfg.AgentCommand)
	return out, nil
}

func loadOrCreateDeviceUUID(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("enterprise identity device_id_path is empty")
	}
	if raw, err := os.ReadFile(path); err == nil {
		saved := strings.TrimSpace(string(raw))
		if saved != "" {
			return saved, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	deterministic, detErr := deterministicDeviceID()
	if detErr != nil || deterministic == "" {
		deterministic = randomLikeUUID(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("create device id directory: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(deterministic+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write device id temp file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("replace device id file: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o600); err != nil {
			return "", fmt.Errorf("chmod device id file: %w", err)
		}
	}
	return deterministic, nil
}

func deterministicDeviceID() (string, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	macs := make([]string, 0, len(ifs))
	for _, iface := range ifs {
		if iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if len(iface.HardwareAddr) == 0 {
			continue
		}
		mac := strings.ToLower(iface.HardwareAddr.String())
		if mac == "" || mac == "00:00:00:00:00:00" {
			continue
		}
		macs = append(macs, mac)
	}
	if len(macs) == 0 {
		return "", errors.New("no stable hardware identifiers")
	}
	sort.Strings(macs)
	sum := sha256.Sum256([]byte("indie.io/device/v1|" + strings.Join(macs, ",")))
	bytes := sum[:16]
	bytes[6] = (bytes[6] & 0x0f) | 0x50 // v5-like marker
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return formatUUID(bytes), nil
}

func randomLikeUUID(seed string) string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		sum := sha256.Sum256([]byte(seed + "|fallback"))
		copy(bytes, sum[:16])
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return formatUUID(bytes)
}

func formatUUID(b []byte) string {
	hexv := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", hexv[0:8], hexv[8:12], hexv[12:16], hexv[16:20], hexv[20:32])
}

func detectRepoRemote(repoRoot string) string {
	repoRoot = strings.TrimSpace(repoRoot)
	if repoRoot == "" {
		return ""
	}
	cmd := exec.Command("git", "config", "--get", "remote.origin.url")
	cmd.Dir = repoRoot
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func detectAgentBinary(agentCommand string) (string, string) {
	agentCommand = strings.TrimSpace(agentCommand)
	if agentCommand == "" {
		return "", ""
	}
	name := filepath.Base(agentCommand)
	path, err := exec.LookPath(agentCommand)
	if err != nil {
		return name, ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return name, ""
	}
	sum := sha256.Sum256(raw)
	return name, hex.EncodeToString(sum[:])
}
