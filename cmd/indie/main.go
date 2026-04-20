package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"indie/internal/auth"
	"indie/internal/config"
	"indie/internal/policy"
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
	case "policy":
		if err := runPolicy(os.Args[2:], os.Stdout); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "indie policy error: %v\n", err)
			os.Exit(1)
		}
	case "runtime":
		if err := runRuntime(os.Args[2:], os.Stdout); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "indie runtime error: %v\n", err)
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

	cfg, err := config.LoadUnvalidated(*configPath)
	if err != nil {
		return err
	}
	if *protocol != "" {
		cfg.Protocol = *protocol
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runner.RunExec(ctx, *configPath, cfg, childCmd); err != nil {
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

func runPolicy(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("missing policy subcommand")
	}
	switch args[0] {
	case "validate":
		return runPolicyValidate(args[1:], stdout)
	case "test":
		return runPolicyTest(args[1:], stdout)
	default:
		return fmt.Errorf("unsupported policy subcommand %q", args[0])
	}
}

func runPolicyValidate(args []string, stdout io.Writer) error {
	flagSet := flag.NewFlagSet("policy validate", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)
	file := flagSet.String("file", "./policy.default.yaml", "policy file path")
	if err := flagSet.Parse(args); err != nil {
		return err
	}
	report, err := policy.ValidateFile(*file)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(stdout, policy.FormatValidateReport(report))
	if report.HasErrors() {
		return fmt.Errorf("policy validation failed")
	}
	return nil
}

func runPolicyTest(args []string, stdout io.Writer) error {
	flagSet := flag.NewFlagSet("policy test", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)
	file := flagSet.String("file", "./policy.default.yaml", "policy file path")
	payload := flagSet.String("payload", "", "single payload to evaluate instead of bundled scenarios")
	if err := flagSet.Parse(args); err != nil {
		return err
	}
	if *payload != "" {
		result, err := policy.EvaluatePayload(*file, *payload)
		if err != nil {
			return err
		}
		_, _ = io.WriteString(stdout, policy.FormatPayloadResult(result))
		return nil
	}
	report, err := policy.RunBundledScenarios(*file)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(stdout, policy.FormatTestReport(report))
	if report.HasFailures() {
		return fmt.Errorf("policy tests failed")
	}
	return nil
}

func usage() {
	fmt.Fprintf(os.Stderr, `indie - local MCP safety sidecar

Usage:
  indie exec --config ./indie.yaml [--protocol auto|openai_compatible|claude_code] -- <server command> [args...]
  indie token [--bytes 32]
  indie policy validate [--file ./policy.default.yaml]
  indie policy test [--file ./policy.default.yaml] [--payload "rm -rf /tmp"]
  indie runtime migrate [--config ./indie.yaml] [--strip-yaml=true]
  indie version
`)
}

func runRuntime(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("missing runtime subcommand")
	}
	switch args[0] {
	case "migrate":
		return runRuntimeMigrate(args[1:], stdout)
	default:
		return fmt.Errorf("unsupported runtime subcommand %q", args[0])
	}
}

func runRuntimeMigrate(args []string, stdout io.Writer) error {
	flagSet := flag.NewFlagSet("runtime migrate", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)
	configPath := flagSet.String("config", "./indie.yaml", "path to indie.yaml")
	stripYAML := flagSet.Bool("strip-yaml", true, "remove DB-backed runtime settings from YAML after writing them to DB")
	if err := flagSet.Parse(args); err != nil {
		return err
	}
	result, err := runner.MigrateRuntimeSettingsToDB(*configPath, *stripYAML)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "config_path=%s\n", result.ConfigPath)
	_, _ = fmt.Fprintf(stdout, "sqlite_path=%s\n", result.SQLitePath)
	_, _ = fmt.Fprintf(stdout, "documents=%s\n", strings.Join(result.Documents, ","))
	_, _ = fmt.Fprintf(stdout, "stripped_fields=%d\n", len(result.StrippedFields))
	for _, field := range result.StrippedFields {
		_, _ = fmt.Fprintln(stdout, field)
	}
	return nil
}
