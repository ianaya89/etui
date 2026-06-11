package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ianaya89/etcdtl-tui/internal/etcd"
)

const maxWatchEvents = 1000

type watchEntry struct {
	seq int
	ev  etcd.WatchEvent
}

type watchModel struct {
	ctx    context.Context
	client *etcd.Client
	styles styles
	keys   keyMap

	width, height int

	prefix   string
	watching bool
	editing  bool
	input    textinput.Model
	log      viewport.Model

	entries []watchEntry
	seq     int

	cancel  context.CancelFunc
	ch      <-chan etcd.WatchEvent
	genID   int // identifies the active watch; stale events are dropped
}

// --- messages ---

type watchStartedMsg struct {
	gen int
	ch  <-chan etcd.WatchEvent
}
type watchEventMsg struct {
	gen int
	ev  etcd.WatchEvent
}
type watchClosedMsg struct{ gen int }

func newWatchModel(ctx context.Context, c *etcd.Client, st styles, km keyMap) watchModel {
	in := textinput.New()
	in.Prompt = "watch prefix> "
	in.Placeholder = "/"
	return watchModel{
		ctx:    ctx,
		client: c,
		styles: st,
		keys:   km,
		input:  in,
		log:    viewport.New(0, 0),
	}
}

func (m watchModel) Init() tea.Cmd { return nil }

func (m watchModel) capturingInput() bool { return m.editing }

func (m watchModel) shortcuts() []shortcut {
	if m.editing {
		return []shortcut{{"type", "prefix"}, {"enter", "watch"}, {"esc", "cancel"}}
	}
	toggle := "start"
	if m.watching {
		toggle = "stop"
	}
	return []shortcut{{"w", toggle}, {"/", "prefix"}, {"c", "clear"}, {"↑↓", "scroll"}}
}

func (m *watchModel) setSize(w, h int) {
	m.width, m.height = w, h
	m.log.Width = w - 2
	m.log.Height = h - 3
}

func (m watchModel) Update(msg tea.Msg) (watchModel, tea.Cmd) {
	switch msg := msg.(type) {
	case watchStartedMsg:
		if msg.gen != m.genID {
			return m, nil
		}
		m.ch = msg.ch
		m.watching = true
		return m, m.waitForEvent()

	case watchEventMsg:
		if msg.gen != m.genID {
			return m, nil
		}
		m.append(msg.ev)
		return m, m.waitForEvent()

	case watchClosedMsg:
		if msg.gen == m.genID {
			m.watching = false
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	var cmd tea.Cmd
	m.log, cmd = m.log.Update(msg)
	return m, cmd
}

func (m watchModel) handleKey(msg tea.KeyMsg) (watchModel, tea.Cmd) {
	if m.editing {
		switch msg.String() {
		case "enter":
			m.editing = false
			m.prefix = m.input.Value()
			return m, m.startWatch()
		case "esc":
			m.editing = false
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	switch {
	case key.Matches(msg, m.keys.Filter):
		m.editing = true
		m.input.SetValue(m.prefix)
		m.input.CursorEnd()
		m.input.Focus()
		return m, textinput.Blink
	case key.Matches(msg, m.keys.Watch):
		if m.watching {
			return m, m.stopWatch()
		}
		return m, m.startWatch()
	case msg.String() == "c":
		m.entries = nil
		m.refreshLog()
		return m, nil
	}
	var cmd tea.Cmd
	m.log, cmd = m.log.Update(msg)
	return m, cmd
}

// startWatch cancels any running watch and opens a fresh one.
func (m *watchModel) startWatch() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	m.genID++
	gen := m.genID
	wctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	ch := m.client.Watch(wctx, m.prefix)
	return func() tea.Msg { return watchStartedMsg{gen: gen, ch: ch} }
}

func (m *watchModel) stopWatch() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.watching = false
	m.genID++ // invalidate in-flight events
	return func() tea.Msg { return statusMsg("watch stopped") }
}

// waitForEvent blocks (off the UI thread) for the next event on the channel.
func (m watchModel) waitForEvent() tea.Cmd {
	ch := m.ch
	gen := m.genID
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return watchClosedMsg{gen: gen}
		}
		return watchEventMsg{gen: gen, ev: ev}
	}
}

func (m *watchModel) append(ev etcd.WatchEvent) {
	m.seq++
	m.entries = append(m.entries, watchEntry{seq: m.seq, ev: ev})
	if len(m.entries) > maxWatchEvents {
		m.entries = m.entries[len(m.entries)-maxWatchEvents:]
	}
	m.refreshLog()
	m.log.GotoBottom()
}

func (m *watchModel) refreshLog() {
	var b strings.Builder
	for _, e := range m.entries {
		var tag string
		if e.ev.Type == etcd.EventPut {
			tag = m.styles.put.Render("PUT   ")
		} else {
			tag = m.styles.del.Render("DELETE")
		}
		line := fmt.Sprintf("%s %s rev=%d %s",
			m.styles.dim.Render(fmt.Sprintf("%4d", e.seq)),
			tag, e.ev.Revision, e.ev.Key)
		if e.ev.Type == etcd.EventPut && len(e.ev.Value) > 0 {
			line += m.styles.dim.Render(" = ") + truncate(string(e.ev.Value), 60)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	m.log.SetContent(b.String())
}

func (m watchModel) View() string {
	status := m.styles.err.Render("● stopped")
	if m.watching {
		status = m.styles.ok.Render("● watching")
	}
	header := fmt.Sprintf("%s  prefix=%q  events=%d", status, m.prefix, len(m.entries))
	top := m.styles.label.Render(header)

	logBox := m.styles.pane.Width(m.width - 2).Height(m.log.Height + 2).Render(m.log.View())
	bottom := m.styles.dim.Render("w: start/stop · /: set prefix · c: clear")
	if m.editing {
		bottom = m.styles.statusBar.Width(m.width).Render(m.input.View())
	}
	return lipgloss.JoinVertical(lipgloss.Left, top, logBox, bottom)
}
