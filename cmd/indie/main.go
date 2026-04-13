package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"indie/internal/auth"
	"indie/internal/config"
	"indie/internal/runner"
)

const version = "0.4.0-p0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	switch os.Args[1] {
	case "exec":
		if err := runExec(os.Args[2:]); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "indie exec error: %v\n", err)
			os.Exit(1)
		}
	case "token":
		if err := runToken(os.Args[2:]); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "indie token error: %v\n", err)
			os.Exit(1)
		}
	case "version":
		fmt.Println(version)
	default:
		usage()
		os.Exit(2)
	}
}

func runExec(args []string) error {
	flagSet := flag.NewFlagSet("exec", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)
	configPath := flagSet.String("config", "./indie.yaml", "path to indie.yaml")
	protocol := flagSet.String("protocol", "", "protocol adapter: auto|openai_compatible (default) or claude_code")

	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep == -1 {
		return fmt.Errorf("missing child command delimiter \"--\"")
	}

	if err := flagSet.Parse(args[:sep]); err != nil {
		return err
	}
	childCmd := args[sep+1:]
	if len(childCmd) == 0 {
		return fmt.Errorf("missing child command after \"--\"")
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	if *protocol != "" {
		cfg.Protocol = *protocol
		if err := cfg.Validate(); err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runner.RunExec(ctx, *configPath, cfg, childCmd); err != nil {
		// User-triggered Ctrl+C/SIGTERM should exit quietly.
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	return nil
}

func runToken(args []string) error {
	flagSet := flag.NewFlagSet("token", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)
	length := flagSet.Int("bytes", 32, "token entropy bytes")
	if err := flagSet.Parse(args); err != nil {
		return err
	}
	token, err := auth.GenerateToken(*length)
	if err != nil {
		return err
	}
	fmt.Println(token)
	return nil
}

func usage() {
	fmt.Fprintf(os.Stderr, `indie - local MCP safety sidecar

Usage:
  indie exec --config ./indie.yaml [--protocol auto|openai_compatible|claude_code] -- <server command> [args...]
  indie token [--bytes 32]
  indie version
`)
}
