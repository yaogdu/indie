package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"indie/internal/approval"
	"indie/internal/config"
	"indie/internal/model"
	"indie/internal/ulog"
)

func notifyApprovalWebhook(cfg config.Config, pending approval.Pending, call *model.ToolCall) {
	webhookURL := strings.TrimSpace(cfg.Approval.WebhookURL)
	if webhookURL == "" {
		return
	}
	timeoutSec := cfg.Approval.WebhookTimeoutSeconds
	if timeoutSec <= 0 {
		timeoutSec = 3
	}

	toolName := pending.ToolName
	if toolName == "" && call != nil {
		toolName = strings.TrimSpace(call.ToolName)
	}
	reason := pending.Reason
	if reason == "" && call != nil {
		reason = strings.TrimSpace(call.Resource)
	}
	expires := "-"
	if !pending.ExpiresAt.IsZero() {
		expires = pending.ExpiresAt.Format(time.RFC3339)
	}

	text := fmt.Sprintf(
		"[indie approval pending]\nrequest_id=%s\nsession_id=%s\ntool=%s\nreason=%s\nexpires_at=%s",
		strings.TrimSpace(pending.RequestID),
		strings.TrimSpace(pending.SessionID),
		strings.TrimSpace(toolName),
		strings.TrimSpace(reason),
		expires,
	)

	payload := map[string]any{
		"msg_type": "text",
		"content": map[string]string{
			"text": text,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		ulog.Warn("approval_webhook_build_failed", "error", err.Error())
		return
	}

	go func(url string, timeout time.Duration, reqBody []byte) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
		if err != nil {
			ulog.Warn("approval_webhook_build_failed", "error", err.Error())
			return
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			ulog.Warn("approval_webhook_send_failed", "error", err.Error())
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode >= http.StatusBadRequest {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			ulog.Warn("approval_webhook_send_failed", "status", resp.StatusCode, "body", strings.TrimSpace(string(raw)))
			return
		}
		ulog.Info("approval_webhook_sent", "status", resp.StatusCode)
	}(webhookURL, time.Duration(timeoutSec)*time.Second, body)
}
