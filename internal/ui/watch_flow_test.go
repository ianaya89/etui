package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ianaya89/etcdtl-tui/internal/config"
	"github.com/ianaya89/etcdtl-tui/internal/etcd"
)

// runCmd executes a single tea.Cmd with a timeout and returns its message.
func runCmd(t *testing.T, cmd tea.Cmd, d time.Duration) tea.Msg {
	t.Helper()
	if cmd == nil {
		return nil
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case m := <-done:
		return m
	case <-time.After(d):
		t.Fatal("cmd timed out")
		return nil
	}
}

func TestWatchUIFlow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg, _ := config.Load([]string{"-endpoints", "127.0.0.1:2379", "-dial-timeout", "3s"})
	client, err := etcd.New(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	w := newWatchModel(ctx, client, newStyles(), defaultKeyMap())
	w.setSize(100, 30)
	w.prefix = "/_wflow/"

	// Press 'w' to start watching.
	w, cmd := w.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("w")})
	msg := runCmd(t, cmd, 3*time.Second) // watchStartedMsg
	started, ok := msg.(watchStartedMsg)
	if !ok {
		t.Fatalf("expected watchStartedMsg, got %T", msg)
	}
	w, cmd = w.Update(started)
	if !w.watching {
		t.Fatal("model not in watching state after start")
	}

	// cmd now blocks on the event channel. Write a key, then resolve it.
	if err := client.Put(ctx, "/_wflow/k1", "v1"); err != nil {
		t.Fatalf("put: %v", err)
	}
	evMsg := runCmd(t, cmd, 5*time.Second) // watchEventMsg
	ev, ok := evMsg.(watchEventMsg)
	if !ok {
		t.Fatalf("expected watchEventMsg, got %T (%v)", evMsg, evMsg)
	}
	w, _ = w.Update(ev)

	if len(w.entries) == 0 {
		t.Fatal("no entries recorded after event")
	}
	view := w.View()
	if !strings.Contains(view, "/_wflow/k1") || !strings.Contains(view, "PUT") {
		t.Errorf("watch view missing event. view:\n%s", view)
	}
	client.Delete(ctx, "/_wflow/k1")
}
