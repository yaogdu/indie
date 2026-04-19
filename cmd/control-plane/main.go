package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"indie/internal/config"
	"indie/internal/cp"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "control-plane error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flagSet := flag.NewFlagSet("control-plane", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)
	configPath := flagSet.String("config", "./indie.yaml", "path to indie.yaml")
	listen := flagSet.String("listen", "", "control-plane listen address")
	accessToken := flagSet.String("access-token", "", "optional control-plane access token override")
	clusterID := flagSet.String("cluster-id", "", "optional default cluster id filter")
	staleAfter := flagSet.Duration("stale-after", 0, "heartbeat age threshold before a node is marked stale")
	if err := flagSet.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if !flagProvided(flagSet, "listen") {
		*listen = cfg.ControlPlane.Listen
	}
	if !flagProvided(flagSet, "access-token") {
		*accessToken = cfg.ControlPlane.AccessToken
	}
	if !flagProvided(flagSet, "cluster-id") {
		*clusterID = cfg.Deployment.ClusterID
	}
	if !flagProvided(flagSet, "stale-after") {
		*staleAfter = cfg.ControlPlaneStaleAfter()
	}
	cfg.ControlPlane.Listen = *listen
	cfg.ControlPlane.AccessToken = *accessToken
	cfg.Deployment.ClusterID = *clusterID
	if *staleAfter > 0 {
		cfg.ControlPlane.StaleAfterSeconds = int((*staleAfter) / time.Second)
	}
	server, closeFn, err := cp.OpenServerFromConfig(*configPath, cfg)
	if err != nil {
		return err
	}
	defer closeFn()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Start(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	return nil
}

func flagProvided(flagSet *flag.FlagSet, name string) bool {
	found := false
	flagSet.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}
