package enterprise

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCollectIdentityPersistsStableDeviceID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "device.id")
	cfg := IdentityConfig{
		UserEmail:    "dev@example.com",
		DeviceIDPath: path,
		RepoRoot:     t.TempDir(),
		AgentCommand: "cat",
	}
	first, err := CollectIdentity(cfg)
	if err != nil {
		t.Fatalf("CollectIdentity(first) failed: %v", err)
	}
	if first.DeviceUUID == "" {
		t.Fatalf("expected non-empty device uuid")
	}
	if first.Subject() == "" {
		t.Fatalf("expected non-empty subject")
	}

	second, err := CollectIdentity(cfg)
	if err != nil {
		t.Fatalf("CollectIdentity(second) failed: %v", err)
	}
	if second.DeviceUUID != first.DeviceUUID {
		t.Fatalf("expected stable device uuid, got %s vs %s", first.DeviceUUID, second.DeviceUUID)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat device id file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 file mode, got %o", info.Mode().Perm())
	}
}
