package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	miniredis "github.com/alicebob/miniredis/v2"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "miniredis-helper error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flagSet := flag.NewFlagSet("miniredis-helper", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)
	listen := flagSet.String("listen", "127.0.0.1:0", "listen address for the embedded Redis server")
	addrFile := flagSet.String("addr-file", "", "optional path to write the resolved Redis address")
	fastForwardStep := flagSet.Duration("fast-forward-step", 0, "optional miniredis TTL fast-forward duration triggered by SIGUSR1")
	if err := flagSet.Parse(args); err != nil {
		return err
	}
	mini := miniredis.NewMiniRedis()
	if err := mini.StartAddr(strings.TrimSpace(*listen)); err != nil {
		return err
	}
	defer mini.Close()
	addr := mini.Addr()
	if path := strings.TrimSpace(*addrFile); path != "" {
		if err := os.WriteFile(path, []byte(addr+"\n"), 0o600); err != nil {
			return err
		}
	}
	fmt.Println(addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	advance := make(chan os.Signal, 1)
	signal.Notify(advance, syscall.SIGUSR1)
	defer signal.Stop(advance)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-advance:
			if *fastForwardStep > 0 {
				mini.FastForward(*fastForwardStep)
			}
		}
	}
}
