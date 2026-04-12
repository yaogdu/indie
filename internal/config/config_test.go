package config

import (
	"strings"
	"testing"
)

func TestValidateApprovalTimeoutZeroAllowed(t *testing.T) {
	cfg := Default()
	cfg.Approval.TimeoutSeconds = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected timeout_seconds=0 to be valid, got err=%v", err)
	}
}

func TestValidateApprovalTimeoutNegativeRejected(t *testing.T) {
	cfg := Default()
	cfg.Approval.TimeoutSeconds = -1
	err := cfg.Validate()
	if err == nil {
		t.Fatalf("expected timeout_seconds=-1 to be rejected")
	}
	if !strings.Contains(err.Error(), ">= 0") {
		t.Fatalf("unexpected error: %v", err)
	}
}
