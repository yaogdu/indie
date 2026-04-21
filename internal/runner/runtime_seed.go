package runner

import (
	"fmt"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

func applyRuntimeOverlays(cfg config.Config, store *runtimeconfig.Store) (config.Config, error) {
	var err error
	cfg, _, err = applyStoredRuntimeSettingsSnapshot(cfg, store)
	if err != nil {
		return config.Config{}, fmt.Errorf("apply runtime settings overlay: %w", err)
	}
	cfg, _, err = applyStoredUpstreamGovernanceSnapshot(cfg, store)
	if err != nil {
		return config.Config{}, fmt.Errorf("apply upstream governance overlay: %w", err)
	}
	cfg, _, err = applyStoredSingleEntryRuntimeSnapshot(cfg, store)
	if err != nil {
		return config.Config{}, fmt.Errorf("apply single-entry runtime overlay: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return config.Config{}, err
	}
	return cfg, nil
}
