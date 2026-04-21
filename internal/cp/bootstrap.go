package cp

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"

	"indie/internal/clusterstate"
	"indie/internal/config"
	"indie/internal/cost"
	"indie/internal/pricing"
	"indie/internal/runtimeconfig"
)

func OpenServerFromConfig(configPath string, cfg config.Config) (*Server, func(), error) {
	rates, _, err := pricing.LoadRates(cfg.Pricing.File, cfg.PricingMaxStale(), pricing.ModelRate{
		InputPer1KUSD:  cfg.Cost.DefaultInputPer1K,
		OutputPer1KUSD: cfg.Cost.DefaultOutputPer1K,
	})
	if err != nil {
		return nil, func() {}, err
	}
	stores, closeStores, err := openSharedStores(cfg, rates)
	if err != nil {
		return nil, func() {}, err
	}
	runtimeStore, closeRuntimeStore, err := OpenSQLRuntimeStore(cfg.SharedStateDriver(), cfg.SharedStateSQLitePath(), cfg.SharedStatePostgresDSN())
	if err != nil {
		closeStores()
		return nil, func() {}, err
	}
	configStore, closeConfigStore, err := openControlPlaneConfigStore(cfg)
	if err != nil {
		closeRuntimeStore()
		closeStores()
		return nil, func() {}, err
	}
	coordinator, closeCoordinator, coordinationProfile, err := openControlPlaneCoordinator(context.Background(), cfg)
	if err != nil {
		closeConfigStore()
		closeRuntimeStore()
		closeStores()
		return nil, func() {}, err
	}
	server := NewServer(Options{
		Listen:                cfg.ControlPlane.Listen,
		AccessToken:           cfg.ControlPlane.AccessToken,
		ClusterID:             cfg.Deployment.ClusterID,
		SharedStateDriver:     cfg.SharedStateDriver(),
		Stores:                stores,
		RuntimeStore:          runtimeStore,
		StaleAfter:            cfg.ControlPlaneStaleAfter(),
		WebSocketPath:         cfg.ControlPlane.WebSocketPath,
		AuditIngestPath:       cfg.ControlPlane.AuditIngestPath,
		IngestMaxBatchRecords: cfg.ControlPlane.IngestMaxBatchRecords,
		PublishAckTimeout:     cfg.ControlPlanePublishAckTimeout(),
		PolicySigningKeyPath:  cfg.ControlPlane.PolicySigningKeyPath,
		PolicySigningKID:      cfg.ControlPlane.PolicySigningKID,
		PolicyPublicKeysPath:  cfg.Enterprise.Policy.PublicKeysPath,
		ConfigPath:            strings.TrimSpace(configPath),
		ConfigStore:           configStore,
		Config:                cfg,
		Coordinator:           coordinator,
		CoordinationProfile:   coordinationProfile,
		InstanceID:            deriveControlPlaneInstanceID(cfg),
		WriteLeaseTTL:         cfg.CoordinationLockTTL(),
	})
	if configStore != nil && strings.TrimSpace(configPath) != "" {
		if _, err := recordControlPlaneConfigVersion(configStore, configPath, "startup", "startup config snapshot", nil, nil, nil, 0); err != nil {
			closeCoordinator()
			closeConfigStore()
			closeRuntimeStore()
			closeStores()
			return nil, func() {}, fmt.Errorf("record startup config version: %w", err)
		}
	}
	return server, func() {
		closeCoordinator()
		closeConfigStore()
		closeRuntimeStore()
		closeStores()
	}, nil
}

func openControlPlaneConfigStore(cfg config.Config) (*runtimeconfig.Store, func(), error) {
	store, err := runtimeconfig.OpenStore(cfg.SharedStateDriver(), cfg.SharedStateSQLitePath(), cfg.SharedStatePostgresDSN())
	if err != nil {
		return nil, func() {}, err
	}
	return store, func() { _ = store.Close() }, nil
}

func openControlPlaneCoordinator(ctx context.Context, cfg config.Config) (clusterstate.Coordinator, func(), clusterstate.CoordinationProfile, error) {
	opts := clusterstate.CoordinationOptions{
		RedisURL:       cfg.CoordinationRedisURL(),
		Prefix:         cfg.CoordinationPrefix(),
		DefaultLockTTL: cfg.CoordinationLockTTL(),
	}
	switch cfg.CoordinationDriver() {
	case "memory":
		coordinator := clusterstate.NewMemoryCoordinator(opts)
		return coordinator, func() { _ = coordinator.Close() }, clusterstate.CoordinationProfileFor(coordinator, opts), nil
	case "redis":
		coordinator, err := clusterstate.NewRedisCoordinator(ctx, opts)
		if err != nil {
			return nil, func() {}, clusterstate.CoordinationProfileFor(nil, opts), err
		}
		return coordinator, func() { _ = coordinator.Close() }, clusterstate.CoordinationProfileFor(coordinator, opts), nil
	default:
		return nil, func() {}, clusterstate.CoordinationProfileFor(nil, opts), fmt.Errorf("unsupported coordination driver %q", cfg.CoordinationDriver())
	}
}

func deriveControlPlaneInstanceID(cfg config.Config) string {
	if explicit := strings.TrimSpace(os.Getenv("INDIE_CONTROL_PLANE_INSTANCE_ID")); explicit != "" {
		return explicit
	}
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "localhost"
	}
	listen := strings.TrimSpace(cfg.ControlPlane.Listen)
	listen = strings.NewReplacer(":", "-", ".", "-").Replace(listen)
	if listen == "" {
		listen = "control-plane"
	}
	return fmt.Sprintf("%s-%s-%d", host, listen, os.Getpid())
}

func openSharedStores(cfg config.Config, rates pricing.Rates) (*clusterstate.Stores, func(), error) {
	opts := clusterstate.SQLRuntimeOptions{
		AnalyticsConfig: cost.Config{
			Enabled:            cfg.Cost.Enabled,
			TaskBudgetUSD:      cfg.Cost.TaskBudgetUSD,
			TerminateOnExceed:  cfg.Cost.TerminateOnExceed,
			DefaultInputPer1K:  cfg.Cost.DefaultInputPer1K,
			DefaultOutputPer1K: cfg.Cost.DefaultOutputPer1K,
		},
		AnalyticsRates:       rates,
		ApprovalPollInterval: 200 * time.Millisecond,
	}
	var db *sql.DB
	var err error
	switch cfg.SharedStateDriver() {
	case "sqlite":
		db, err = clusterstate.OpenSQLiteDB(cfg.SharedStateSQLitePath())
		if err != nil {
			return nil, func() {}, err
		}
		stores, err := clusterstate.NewSQLiteStores(db, opts)
		if err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return stores, func() { _ = db.Close() }, nil
	case "postgres":
		db, err = clusterstate.OpenPostgresDB(cfg.SharedStatePostgresDSN())
		if err != nil {
			return nil, func() {}, err
		}
		stores, err := clusterstate.NewPostgresStores(db, clusterstate.PostgresStoreOptions{
			AnalyticsConfig:      opts.AnalyticsConfig,
			AnalyticsRates:       opts.AnalyticsRates,
			ApprovalPollInterval: opts.ApprovalPollInterval,
		})
		if err != nil {
			_ = db.Close()
			return nil, func() {}, err
		}
		return stores, func() { _ = db.Close() }, nil
	default:
		return nil, func() {}, fmt.Errorf("unsupported shared state driver %q", cfg.SharedStateDriver())
	}
}
