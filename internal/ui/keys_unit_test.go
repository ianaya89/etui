package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ianaya89/etcdtl-tui/internal/etcd"
)

func enterKey() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyEnter} }
func escKey() tea.KeyMsg   { return tea.KeyMsg{Type: tea.KeyEsc} }

func keysWith(keys ...string) keysModel {
	st := newStyles()
	m := keysModel{styles: st, keys: defaultKeyMap(), editor: newEditorModel(st)}
	m.height = 20
	m.items = make([]etcd.KV, len(keys))
	for i, k := range keys {
		m.items[i] = etcd.KV{Key: k}
	}
	return m
}

func rowKeys(m keysModel) []string {
	out := make([]string, len(m.rows))
	for i, r := range m.rows {
		out[i] = r.kv.Key
	}
	return out
}

func TestFuzzyFilter(t *testing.T) {
	m := keysWith(
		"/app/config/db_host",
		"/app/config/db_port",
		"/app/secrets/api_key",
		"/service/web/1",
		"/locks/leader",
	)

	// Empty query → all rows, original order.
	m.recompute()
	if len(m.rows) != 5 {
		t.Fatalf("empty query: want 5 rows, got %d", len(m.rows))
	}

	// Fuzzy "dbh" should match db_host (chars d,b,h in order).
	m.query = "dbh"
	m.recompute()
	got := rowKeys(m)
	if len(got) == 0 || !strings.Contains(got[0], "db_host") {
		t.Fatalf("fuzzy dbh: want db_host first, got %v", got)
	}

	// Matched positions recorded for highlighting.
	if len(m.rows[0].pos) == 0 {
		t.Errorf("expected matched positions for highlight, got none")
	}

	// Nonsense query → no matches.
	m.query = "zzzzz"
	m.recompute()
	if len(m.rows) != 0 {
		t.Errorf("nonsense query: want 0 rows, got %d", len(m.rows))
	}

	// Cursor clamped when rows shrink.
	if m.cursor != 0 {
		t.Errorf("cursor not clamped: %d", m.cursor)
	}
}

func TestFormatValueJSON(t *testing.T) {
	st := newStyles()
	kv := &etcd.KV{
		Key:   "/app/config/feature_flags",
		Value: []byte(`{"dark":true,"max":10,"name":"x"}`),
	}
	out := st.formatValue(kv, 80)
	for _, want := range []string{"JSON", "dark", "true", "10", "/app/config/feature_flags"} {
		if !strings.Contains(out, want) {
			t.Errorf("formatted JSON missing %q in:\n%s", want, out)
		}
	}
	// Pretty-printed → multi-line.
	if strings.Count(out, "\n") < 3 {
		t.Errorf("expected multi-line pretty JSON, got:\n%s", out)
	}
}

func TestFormatValueText(t *testing.T) {
	st := newStyles()
	kv := &etcd.KV{Key: "/x", Value: []byte("postgres.local")}
	out := st.formatValue(kv, 80)
	if !strings.Contains(out, "text") || !strings.Contains(out, "postgres.local") {
		t.Errorf("text value format unexpected:\n%s", out)
	}
}

func TestFullValueViewer(t *testing.T) {
	m := keysWith("/app/config/feature_flags")
	m.setSize(100, 30)
	m.recompute()
	m.selectedVal = &etcd.KV{Key: "/app/config/feature_flags", Value: []byte(`{"dark":true}`)}

	// Enter opens the full-screen viewer.
	mm, _ := m.handleKey(enterKey())
	m = mm
	if m.mode != modeValue {
		t.Fatalf("enter did not open value viewer, mode=%d", m.mode)
	}
	if !strings.Contains(m.View(), "feature_flags") {
		t.Errorf("value view missing key title:\n%s", m.View())
	}

	// Esc returns to browse.
	mm, _ = m.handleKey(escKey())
	if mm.mode != modeBrowse {
		t.Errorf("esc did not close value viewer, mode=%d", mm.mode)
	}
}

func TestShortcutsPerMode(t *testing.T) {
	m := keysWith("/a", "/b")
	if len(m.shortcuts()) == 0 {
		t.Error("browse shortcuts empty")
	}
	m.mode = modeValue
	got := m.shortcuts()
	if len(got) == 0 || got[0].desc != "scroll" {
		t.Errorf("value-mode shortcuts unexpected: %+v", got)
	}
}

func TestFormatValueNil(t *testing.T) {
	st := newStyles()
	if out := st.formatValue(nil, 80); !strings.Contains(out, "no value") {
		t.Errorf("nil value: %q", out)
	}
}
