package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ianaya89/etcdtl-tui/internal/etcd"
)

type tab int

const (
	tabKeys tab = iota
	tabWatch
	tabLeases
	tabAuth
	tabCluster
)

var tabNames = []string{"Keys", "Watch", "Leases", "Auth", "Cluster"}

// Model is the root Bubble Tea model. It owns the etcd client, dispatches window
// and key events, and delegates rendering to the active sub-view.
type Model struct {
	ctx    context.Context
	client *etcd.Client
	styles styles
	keys   keyMap

	width  int
	height int

	active   tab
	keysView keysModel
	watch    watchModel
	leases   leaseModel
	auth     authModel
	cluster  clusterModel

	status string // transient status line message
	err    string
}

// New builds the root model wired to an etcd client.
func New(ctx context.Context, client *etcd.Client) Model {
	st := newStyles()
	km := defaultKeyMap()
	return Model{
		ctx:      ctx,
		client:   client,
		styles:   st,
		keys:     km,
		active:   tabKeys,
		keysView: newKeysModel(ctx, client, st, km),
		watch:    newWatchModel(ctx, client, st, km),
		leases:   newLeaseModel(ctx, client, st, km),
		auth:     newAuthModel(ctx, client, st, km),
		cluster:  newClusterModel(ctx, client, st, km),
	}
}

func (m Model) Init() tea.Cmd {
	// Kick off the initial key listing.
	return m.keysView.Init()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.propagateSize()
		return m, nil

	case statusMsg:
		m.status = string(msg)
		m.err = ""
		return m, nil

	case errMsg:
		m.err = msg.Error()
		m.status = ""
		return m, nil

	case tea.KeyMsg:
		// When a sub-view is capturing text input, let it consume keys first.
		if m.inputCaptured() {
			return m.routeToActive(msg)
		}
		switch {
		case key.Matches(msg, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(msg, m.keys.Tab):
			m.active = (m.active + 1) % tab(len(tabNames))
			return m, m.onTabEnter()
		case key.Matches(msg, m.keys.ShiftTab):
			m.active = (m.active - 1 + tab(len(tabNames))) % tab(len(tabNames))
			return m, m.onTabEnter()
		}
	}
	return m.routeToActive(msg)
}

// routeToActive forwards a message to the active sub-view and stores it back.
func (m Model) routeToActive(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.active {
	case tabKeys:
		m.keysView, cmd = m.keysView.Update(msg)
	case tabWatch:
		m.watch, cmd = m.watch.Update(msg)
	case tabLeases:
		m.leases, cmd = m.leases.Update(msg)
	case tabAuth:
		m.auth, cmd = m.auth.Update(msg)
	case tabCluster:
		m.cluster, cmd = m.cluster.Update(msg)
	}
	return m, cmd
}

// onTabEnter lazily loads data the first time a tab is shown.
func (m *Model) onTabEnter() tea.Cmd {
	switch m.active {
	case tabCluster:
		return m.cluster.Init()
	case tabWatch:
		return m.watch.Init()
	case tabLeases:
		return m.leases.Init()
	case tabAuth:
		return m.auth.Init()
	}
	return nil
}

func (m Model) inputCaptured() bool {
	switch m.active {
	case tabKeys:
		return m.keysView.capturingInput()
	case tabWatch:
		return m.watch.capturingInput()
	}
	return false
}

func (m *Model) propagateSize() {
	bodyH := m.height - 3 // tab bar + status bar
	if bodyH < 1 {
		bodyH = 1
	}
	m.keysView.setSize(m.width, bodyH)
	m.watch.setSize(m.width, bodyH)
	m.leases.setSize(m.width, bodyH)
	m.auth.setSize(m.width, bodyH)
	m.cluster.setSize(m.width, bodyH)
}

func (m Model) View() string {
	if m.width == 0 {
		return "loading…"
	}
	var body string
	switch m.active {
	case tabKeys:
		body = m.keysView.View()
	case tabWatch:
		body = m.watch.View()
	case tabLeases:
		body = m.leases.View()
	case tabAuth:
		body = m.auth.View()
	case tabCluster:
		body = m.cluster.View()
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		m.renderTabs(),
		body,
		m.renderBar(),
	)
}

type shortcut struct{ key, desc string }

func (m Model) activeShortcuts() []shortcut {
	switch m.active {
	case tabKeys:
		return m.keysView.shortcuts()
	case tabWatch:
		return m.watch.shortcuts()
	case tabLeases:
		return m.leases.shortcuts()
	case tabAuth:
		return m.auth.shortcuts()
	case tabCluster:
		return m.cluster.shortcuts()
	}
	return nil
}

// renderBar draws the persistent shortcut bar: context keys for the active view
// on the left, global keys plus any transient status on the right.
func (m Model) renderBar() string {
	sc := m.activeShortcuts()
	sc = append(sc, shortcut{"tab", "view"}, shortcut{"q", "quit"})

	parts := make([]string, len(sc))
	for i, s := range sc {
		parts[i] = m.styles.statusKey.Render(s.key) + " " + m.styles.dim.Render(s.desc)
	}
	left := strings.Join(parts, m.styles.dim.Render(" · "))

	right := ""
	if m.err != "" {
		right = m.styles.err.Render("✗ " + m.err)
	} else if m.status != "" {
		right = m.styles.ok.Render(m.status)
	}

	pad := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if pad < 1 {
		// Too narrow for both — drop the status, truncate shortcuts.
		return m.styles.statusBar.Width(m.width).Render(" " + truncate(left, m.width-2))
	}
	return m.styles.statusBar.Width(m.width).Render(" " + left + strings.Repeat(" ", pad) + right + " ")
}

func (m Model) renderTabs() string {
	var tabs []string
	for i, name := range tabNames {
		if tab(i) == m.active {
			tabs = append(tabs, m.styles.tabActive.Render(name))
		} else {
			tabs = append(tabs, m.styles.tabInactive.Render(name))
		}
	}
	left := lipgloss.JoinHorizontal(lipgloss.Top, tabs...)
	right := m.styles.dim.Render(strings.Join(m.client.Endpoints(), ","))
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return m.styles.tabBar.Width(m.width).Render(left + strings.Repeat(" ", gap) + right)
}

// --- shared messages ---

type statusMsg string

type errMsg struct{ err error }

func (e errMsg) Error() string { return e.err.Error() }

func wrapErr(prefix string, err error) errMsg {
	return errMsg{fmt.Errorf("%s: %w", prefix, err)}
}
