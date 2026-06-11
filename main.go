package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ianaya89/etcdtl-tui/internal/config"
	"github.com/ianaya89/etcdtl-tui/internal/etcd"
	"github.com/ianaya89/etcdtl-tui/internal/ui"
)

// version is injected at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	for _, a := range os.Args[1:] {
		if a == "--version" || a == "-v" || a == "version" {
			fmt.Println("etui", version)
			return
		}
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "etui:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	client, err := etcd.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer client.Close()

	p := tea.NewProgram(ui.New(ctx, client), tea.WithAltScreen(), tea.WithContext(ctx))
	_, err = p.Run()
	return err
}
