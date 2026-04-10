package pricing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ModelRate struct {
	InputPer1KUSD  float64 `json:"input_per_1k_usd"`
	OutputPer1KUSD float64 `json:"output_per_1k_usd"`
}

type Table struct {
	LastUpdated string               `json:"last_updated"`
	Default     ModelRate            `json:"default"`
	Models      map[string]ModelRate `json:"models"`
}

type Rates struct {
	LastUpdated time.Time
	Source      string
	Stale       bool
	Default     ModelRate
	Models      map[string]ModelRate
}

func BuiltinDefaultRate() ModelRate {
	// Conservative built-in fallback in USD / 1K tokens.
	return ModelRate{
		InputPer1KUSD:  0.0015,
		OutputPer1KUSD: 0.0060,
	}
}

func (r Rates) RateForModel(model string) ModelRate {
	model = strings.TrimSpace(strings.ToLower(model))
	if model != "" {
		if rt, ok := r.Models[model]; ok && rt.InputPer1KUSD > 0 && rt.OutputPer1KUSD > 0 {
			return rt
		}
	}
	return r.Default
}

func LoadRates(path string, maxAge time.Duration, fallback ModelRate) (Rates, string, error) {
	fallback = normalizeRate(fallback, BuiltinDefaultRate())
	rates := Rates{
		Source:  "built-in",
		Default: fallback,
		Models:  map[string]ModelRate{},
	}

	if path == "" {
		return rates, "pricing file is empty; using built-in rates", nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return rates, fmt.Sprintf("pricing file %s not found; using built-in rates", path), nil
		}
		return rates, "", err
	}
	return LoadRatesFromBytes(data, path, maxAge, fallback)
}

func WarnIfStale(path string, maxAge time.Duration) (string, error) {
	if path == "" || maxAge <= 0 {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("pricing file %s not found; fallback to built-in rates", path), nil
		}
		return "", err
	}

	var table Table
	if err := json.Unmarshal(data, &table); err != nil {
		return "", fmt.Errorf("parse pricing file: %w", err)
	}
	if table.LastUpdated == "" {
		return fmt.Sprintf("pricing file %s has no last_updated; fallback to built-in rates", path), nil
	}

	updated, err := time.Parse(time.RFC3339, table.LastUpdated)
	if err != nil {
		return "", fmt.Errorf("parse pricing last_updated: %w", err)
	}
	if time.Since(updated) > maxAge {
		return fmt.Sprintf("pricing file %s is stale (> %s old)", path, maxAge), nil
	}
	return "", nil
}

func normalizeRate(candidate, fallback ModelRate) ModelRate {
	out := candidate
	if out.InputPer1KUSD <= 0 {
		out.InputPer1KUSD = fallback.InputPer1KUSD
	}
	if out.OutputPer1KUSD <= 0 {
		out.OutputPer1KUSD = fallback.OutputPer1KUSD
	}
	return out
}

func LoadRatesFromBytes(data []byte, source string, maxAge time.Duration, fallback ModelRate) (Rates, string, error) {
	fallback = normalizeRate(fallback, BuiltinDefaultRate())
	sourceLabel := strings.TrimSpace(source)
	if sourceLabel == "" {
		sourceLabel = "in-memory"
	}

	var table Table
	if err := json.Unmarshal(data, &table); err != nil {
		return Rates{
			Source:  "built-in",
			Default: fallback,
			Models:  map[string]ModelRate{},
		}, fmt.Sprintf("pricing source %s parse failed; using built-in rates", sourceLabel), nil
	}

	table.Default = normalizeRate(table.Default, fallback)
	models := make(map[string]ModelRate, len(table.Models))
	for model, rt := range table.Models {
		rt = normalizeRate(rt, table.Default)
		models[strings.ToLower(model)] = rt
	}

	stale := false
	var updated time.Time
	if table.LastUpdated != "" {
		parsed, err := time.Parse(time.RFC3339, table.LastUpdated)
		if err == nil {
			updated = parsed
			if maxAge > 0 && time.Since(parsed) > maxAge {
				stale = true
			}
		}
	}

	rates := Rates{
		LastUpdated: updated,
		Source:      sourceLabel,
		Stale:       stale,
		Default:     table.Default,
		Models:      models,
	}

	if stale {
		return rates, fmt.Sprintf("pricing source %s is stale (> %s old)", sourceLabel, maxAge), nil
	}
	if updated.IsZero() {
		return rates, fmt.Sprintf("pricing source %s has no valid last_updated", sourceLabel), nil
	}
	return rates, "", nil
}

func PersistRatesFile(path string, table Table) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	buf, err := json.MarshalIndent(table, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(buf, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
