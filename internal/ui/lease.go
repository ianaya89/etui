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

type leaseModel struct {
	ctx    context.Context
	client *etcd.Client
	styles styles
	keys   keyMap

	width, height int
	leases        []etcd.Lease
	cursor        int
	offset        int
	loaded        bool
	confirming    bool
}

type leasesLoadedMsg struct{ leases []etcd.Lease }

func newLeaseModel(ctx context.Context, c *etcd.Client, st styles, km keyMap) leaseModel {
	return leaseModel{ctx: ctx, client: c, styles: st, keys: km}
}

func (m leaseModel) Init() tea.Cmd { return m.load() }

func (m leaseModel) capturingInput() bool { return false }

func (m leaseModel) shortcuts() []shortcut {
	if m.confirming {
		return []shortcut{{"y", "revoke"}, {"n", "cancel"}}
	}
	return []shortcut{{"↑↓", "move"}, {"x", "revoke"}, {"r", "refresh"}}
}

func (m *leaseModel) setSize(w, h int) { m.width, m.height = w, h }

func (m leaseModel) Update(msg tea.Msg) (leaseModel, tea.Cmd) {
	switch msg := msg.(type) {
	case leasesLoadedMsg:
		m.leases = msg.leases
		m.loaded = true
		if m.cursor >= len(m.leases) {
			m.cursor = maxInt(0, len(m.leases)-1)
		}
		return m, func() tea.Msg { return statusMsg(fmt.Sprintf("%d lease(s)", len(m.leases))) }
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m leaseModel) handleKey(msg tea.KeyMsg) (leaseModel, tea.Cmd) {
	if m.confirming {
		switch msg.String() {
		case "y", "Y":
			m.confirming = false
			if m.cursor < len(m.leases) {
				return m, m.revoke(m.leases[m.cursor].ID)
			}
		default:
			m.confirming = false
		}
		return m, nil
	}
	switch {
	case key.Matches(msg, m.keys.Up):
		if m.cursor > 0 {
			m.cursor--
		}
	case key.Matches(msg, m.keys.Down):
		if m.cursor < len(m.leases)-1 {
			m.cursor++
		}
	case key.Matches(msg, m.keys.Refresh):
		return m, m.load()
	case msg.String() == "x":
		if len(m.leases) > 0 {
			m.confirming = true
		}
	}
	m.fixOffset()
	return m, nil
}

func (m *leaseModel) fixOffset() {
	visible := m.height - 3
	if visible < 1 {
		visible = 1
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+visible {
		m.offset = m.cursor - visible + 1
	}
}

func (m leaseModel) load() tea.Cmd {
	return func() tea.Msg {
		leases, err := m.client.Leases(m.ctx)
		if err != nil {
			return wrapErr("leases", err)
		}
		return leasesLoadedMsg{leases: leases}
	}
}

func (m leaseModel) revoke(id int64) tea.Cmd {
	return func() tea.Msg {
		if err := m.client.Revoke(m.ctx, id); err != nil {
			return wrapErr("revoke", err)
		}
		return opDoneMsg{status: fmt.Sprintf("revoked lease %x", id), reload: true}
	}
}

func (m leaseModel) View() string {
	if !m.loaded {
		return m.styles.dim.Render("\n  loading leases… (r to refresh)")
	}
	listW := m.width/3 - 2
	if listW < 16 {
		listW = m.width - 2
	}

	var b strings.Builder
	b.WriteString(m.styles.label.Render(fmt.Sprintf("Leases (%d)", len(m.leases))))
	b.WriteString("\n")
	visible := m.height - 3
	end := minInt(m.offset+visible, len(m.leases))
	if len(m.leases) == 0 {
		b.WriteString(m.styles.dim.Render("(no active leases)"))
	}
	for i := m.offset; i < end; i++ {
		l := m.leases[i]
		line := fmt.Sprintf("%x  ttl %ds  keys %d", l.ID, l.TTL, len(l.Keys))
		if i == m.cursor {
			b.WriteString(m.styles.listSel.Width(listW - 2).Render(truncate(line, listW-2)))
		} else {
			b.WriteString(m.styles.listItem.Render(truncate(line, listW-2)))
		}
		b.WriteString("\n")
	}
	left := m.styles.paneActive.Width(listW).Height(m.height - 2).Render(b.String())

	right := m.styles.pane.Width(m.width - listW - 4).Height(m.height - 2).Render(m.detail())
	row := lipgloss.JoinHorizontal(lipgloss.Top, left, right)

	if m.confirming && m.cursor < len(m.leases) {
		return lipgloss.JoinVertical(lipgloss.Left, row,
			m.styles.warn.Render(fmt.Sprintf(" revoke lease %x and delete its %d key(s)? (y/n)",
				m.leases[m.cursor].ID, len(m.leases[m.cursor].Keys))))
	}
	return row
}

func (m leaseModel) detail() string {
	if m.cursor >= len(m.leases) {
		return m.styles.dim.Render("(no lease)")
	}
	l := m.leases[m.cursor]
	head := lipgloss.JoinVertical(lipgloss.Left,
		m.styles.label.Render("Lease  ")+m.styles.value.Render(fmt.Sprintf("%x", l.ID)),
		m.styles.label.Render("TTL    ")+m.styles.value.Render(fmt.Sprintf("%ds remaining (granted %ds)", l.TTL, l.GrantedTTL)),
		m.styles.label.Render(fmt.Sprintf("Keys (%d)", len(l.Keys))),
	)
	var keys strings.Builder
	for _, k := range l.Keys {
		keys.WriteString(m.styles.value.Render("  " + k))
		keys.WriteString("\n")
	}
	if len(l.Keys) == 0 {
		keys.WriteString(m.styles.dim.Render("  (none attached)"))
	}
	return lipgloss.JoinVertical(lipgloss.Left, head, keys.String())
}
