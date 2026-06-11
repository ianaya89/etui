package ui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ianaya89/etui/internal/config"
	"github.com/ianaya89/etui/internal/etcd"
)

// drain runs a cmd (and any it batches) to completion, feeding each resulting
// message back through Update, until no commands remain or a deadline hits.
func drive(t *testing.T, m Model, cmds ...tea.Cmd) Model {
	t.Helper()
	deadline := time.After(5 * time.Second)
	queue := cmds
	for len(queue) > 0 {
		cmd := queue[0]
		queue = queue[1:]
		if cmd == nil {
			continue
		}
		done := make(chan tea.Msg, 1)
		go func() { done <- cmd() }()
		var msg tea.Msg
		select {
		case msg = <-done:
		case <-deadline:
			t.Fatal("timeout waiting for cmd")
		}
		// Unwrap batch messages into individual cmds is internal to bubbletea;
		// our cmds return single messages, so handle directly.
		var next tea.Cmd
		mm, c := m.Update(msg)
		m = mm.(Model)
		next = c
		if next != nil {
			queue = append(queue, next)
		}
	}
	return m
}

func TestSmokeAgainstLiveEtcd(t *testing.T) {
	ep := os.Getenv("ETCD_TEST_ENDPOINT")
	if ep == "" {
		ep = "127.0.0.1:2379"
	}
	cfg, err := config.Load([]string{"-endpoints", ep, "-dial-timeout", "3s"})
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := etcd.New(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	// Seed a key the view must show (don't assume pre-existing data).
	const seedKey = "/app/config/db_host"
	if err := client.Put(ctx, seedKey, "postgres.local"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	defer client.Delete(ctx, seedKey)

	m := New(ctx, client)
	mm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = mm.(Model)

	// Initial key load.
	m = drive(t, m, m.Init())

	view := m.View()
	if !strings.Contains(view, seedKey) {
		t.Errorf("keys view missing seeded key. view:\n%s", view)
	}

	// Cluster tab should list at least one member after Init.
	m.active = tabCluster
	m = drive(t, m, m.cluster.Init())
	if !m.cluster.loaded || len(m.cluster.members) == 0 {
		t.Errorf("cluster not loaded: loaded=%v members=%d", m.cluster.loaded, len(m.cluster.members))
	}
	cview := m.cluster.View()
	if !strings.Contains(cview, "member") {
		t.Errorf("cluster view unexpected:\n%s", cview)
	}
}

func TestCRUDRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg, _ := config.Load([]string{"-endpoints", "127.0.0.1:2379", "-dial-timeout", "3s"})
	client, err := etcd.New(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	const k, v = "/_smoke/crud", "hello-world"
	if err := client.Put(ctx, k, v); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, err := client.Get(ctx, k)
	if err != nil || got == nil || string(got.Value) != v {
		t.Fatalf("get after put: got=%v err=%v", got, err)
	}
	n, err := client.Delete(ctx, k)
	if err != nil || n != 1 {
		t.Fatalf("delete: n=%d err=%v", n, err)
	}
	if got, _ := client.Get(ctx, k); got != nil {
		t.Fatalf("key still present after delete")
	}
}

func TestWatchBridge(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg, _ := config.Load([]string{"-endpoints", "127.0.0.1:2379", "-dial-timeout", "3s"})
	client, err := etcd.New(ctx, cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	wctx, wcancel := context.WithCancel(ctx)
	defer wcancel()
	ch := client.Watch(wctx, "/_watch/")

	if err := client.Put(ctx, "/_watch/x", "1"); err != nil {
		t.Fatalf("put: %v", err)
	}
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("watch channel closed early")
		}
		if ev.Type != etcd.EventPut || ev.Key != "/_watch/x" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no watch event received")
	}
	client.Delete(ctx, "/_watch/x")
}
