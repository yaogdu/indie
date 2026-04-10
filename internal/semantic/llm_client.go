package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"indie/internal/model"
)

var numberPattern = regexp.MustCompile(`\d+`)

type llmResult struct {
	Score  int
	Reason string
}

type llmResponseParser func(string) (llmResult, error)

var defaultLLMParser llmResponseParser = parseLLMContent

func scoreWithLocalLLM(cfg Config, call *model.ToolCall, sctx *model.SessionContext, staticReasons []string) (llmResult, error) {
	if !cfg.LLMEnabled {
		return llmResult{}, nil
	}
	payload := buildLLMRequest(cfg, call, sctx, staticReasons)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, cfg.LLMEndpoint, bytes.NewReader(payload))
	if err != nil {
		return llmResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(cfg.LLMAPIKey) != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.LLMAPIKey)
	}

	client := &http.Client{Timeout: cfg.LLMTimeout()}
	resp, err := client.Do(req)
	if err != nil {
		return llmResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return llmResult{}, fmt.Errorf("llm status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return llmResult{}, err
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return llmResult{}, err
	}
	if len(parsed.Choices) == 0 {
		return llmResult{}, fmt.Errorf("empty llm choices")
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return llmResult{}, fmt.Errorf("empty llm content")
	}
	return defaultLLMParser(content)
}

func buildLLMRequest(cfg Config, call *model.ToolCall, sctx *model.SessionContext, staticReasons []string) []byte {
	sys := `You are an AI security auditor for tool calls.
Return JSON only: {"risk_score":0-10,"reason":"..."}.
Risk score 0 means safe, 10 means highly dangerous.
Prefer conservative scoring for destructive actions, secret exfiltration, privilege escalation, or policy bypass.`

	user := map[string]any{
		"tool_name":      call.ToolName,
		"method":         call.Method,
		"arguments_json": json.RawMessage(call.Arguments),
		"params_json":    json.RawMessage(call.Params),
		"session_context": map[string]any{
			"session_id":           sctxValue(sctx, func(v *model.SessionContext) string { return v.SessionID }),
			"recent_tool_calls":    sctxValue(sctx, func(v *model.SessionContext) int { return v.RecentToolCalls }),
			"distinct_tools":       sctxValue(sctx, func(v *model.SessionContext) int { return v.DistinctTools }),
			"sensitive_hit_count":  sctxValue(sctx, func(v *model.SessionContext) int { return v.SensitiveHitCount }),
			"resource_touch_count": sctxValue(sctx, func(v *model.SessionContext) int { return v.ResourceTouchCount }),
		},
		"static_reasons": staticReasons,
	}
	userRaw, _ := json.Marshal(user)

	req := map[string]any{
		"model": cfg.LLMModel,
		"messages": []map[string]string{
			{"role": "system", "content": sys},
			{"role": "user", "content": string(userRaw)},
		},
		"temperature": 0,
		"max_tokens":  96,
	}
	out, _ := json.Marshal(req)
	return out
}

func parseLLMContent(content string) (llmResult, error) {
	// Primary path: strict JSON output.
	var typed struct {
		RiskScore int    `json:"risk_score"`
		Reason    string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(content), &typed); err == nil {
		typed.RiskScore = clampScore(typed.RiskScore)
		return llmResult{
			Score:  typed.RiskScore,
			Reason: strings.TrimSpace(typed.Reason),
		}, nil
	}

	// Compatibility path: non-JSON content with first number.
	num := numberPattern.FindString(content)
	if num == "" {
		return llmResult{}, fmt.Errorf("cannot parse llm risk score")
	}
	v, err := strconv.Atoi(num)
	if err != nil {
		return llmResult{}, err
	}
	return llmResult{
		Score:  clampScore(v),
		Reason: strings.TrimSpace(content),
	}, nil
}

func clampScore(v int) int {
	if v < 0 {
		return 0
	}
	if v > 10 {
		return 10
	}
	return v
}

func sctxValue[T any](sctx *model.SessionContext, fn func(*model.SessionContext) T) T {
	var zero T
	if sctx == nil {
		return zero
	}
	return fn(sctx)
}
