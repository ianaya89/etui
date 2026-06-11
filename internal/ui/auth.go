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

type authKind int

const (
	authUser authKind = iota
	authRole
)

// authRow is one rendered line: either a section header or a selectable entity.
type authRow struct {
	header bool
	label  string
	kind   authKind
	idx    int // index into users/roles
}

type authModel struct {
	ctx    context.Context
	client *etcd.Client
	styles styles
	keys   keyMap

	width, height int
	info          etcd.AuthInfo
	users         []etcd.User
	roles         []etcd.Role
	rows          []authRow
	cursor        int // index into rows; always on a selectable (non-header) row
	offset        int
	loaded        bool
}

type authLoadedMsg struct {
	info  etcd.AuthInfo
	users []etcd.User
	roles []etcd.Role
}

func newAuthModel(ctx context.Context, c *etcd.Client, st styles, km keyMap) authModel {
	return authModel{ctx: ctx, client: c, styles: st, keys: km}
}

func (m authModel) Init() tea.Cmd { return m.load() }

func (m authModel) capturingInput() bool { return false }

func (m authModel) shortcuts() []shortcut {
	return []shortcut{{"↑↓", "move"}, {"r", "refresh"}}
}

func (m *authModel) setSize(w, h int) { m.width, m.height = w, h }

func (m authModel) Update(msg tea.Msg) (authModel, tea.Cmd) {
	switch msg := msg.(type) {
	case authLoadedMsg:
		m.info = msg.info
		m.users = msg.users
		m.roles = msg.roles
		m.loaded = true
		m.buildRows()
		return m, func() tea.Msg {
			return statusMsg(fmt.Sprintf("%d user(s), %d role(s)", len(m.users), len(m.roles)))
		}
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m authModel) handleKey(msg tea.KeyMsg) (authModel, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Up):
		m.move(-1)
	case key.Matches(msg, m.keys.Down):
		m.move(1)
	case key.Matches(msg, m.keys.Refresh):
		return m, m.load()
	}
	return m, nil
}

// buildRows flattens users and roles into a displayable list with section
// headers, then parks the cursor on the first selectable row.
func (m *authModel) buildRows() {
	rows := []authRow{{header: true, label: fmt.Sprintf("Users (%d)", len(m.users))}}
	for i := range m.users {
		rows = append(rows, authRow{kind: authUser, idx: i, label: m.users[i].Name})
	}
	rows = append(rows, authRow{header: true, label: fmt.Sprintf("Roles (%d)", len(m.roles))})
	for i := range m.roles {
		rows = append(rows, authRow{kind: authRole, idx: i, label: m.roles[i].Name})
	}
	m.rows = rows
	m.cursor = m.nextSelectable(0, 1)
	m.fixOffset()
}

// nextSelectable returns the index of the next non-header row from start in the
// given direction (+1/-1), or the original start if none exists.
func (m authModel) nextSelectable(start, dir int) int {
	for i := start; i >= 0 && i < len(m.rows); i += dir {
		if !m.rows[i].header {
			return i
		}
	}
	return start
}

func (m *authModel) move(dir int) {
	i := m.cursor + dir
	for i >= 0 && i < len(m.rows) {
		if !m.rows[i].header {
			m.cursor = i
			m.fixOffset()
			return
		}
		i += dir
	}
}

func (m *authModel) fixOffset() {
	visible := m.height - 2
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

func (m authModel) load() tea.Cmd {
	return func() tea.Msg {
		info, err := m.client.AuthStatus(m.ctx)
		if err != nil {
			return wrapErr("auth status", err)
		}
		users, err := m.client.Users(m.ctx)
		if err != nil {
			return wrapErr("users", err)
		}
		roles, err := m.client.Roles(m.ctx)
		if err != nil {
			return wrapErr("roles", err)
		}
		return authLoadedMsg{info: info, users: users, roles: roles}
	}
}

func (m authModel) View() string {
	if !m.loaded {
		return m.styles.dim.Render("\n  loading auth… (r to refresh)")
	}
	listW := m.width/3 - 2
	if listW < 16 {
		listW = m.width - 2
	}
	left := m.styles.paneActive.Width(listW).Height(m.height - 2).Render(m.renderList(listW))
	right := m.styles.pane.Width(m.width - listW - 4).Height(m.height - 2).Render(m.detail())
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m authModel) renderList(w int) string {
	status := m.styles.ok.Render("enabled")
	if !m.info.Enabled {
		status = m.styles.warn.Render("disabled")
	}
	var b strings.Builder
	b.WriteString(m.styles.label.Render("Auth ") + status +
		m.styles.dim.Render(fmt.Sprintf("  rev %d", m.info.Revision)))
	b.WriteString("\n")

	visible := m.height - 3
	end := minInt(m.offset+visible, len(m.rows))
	for i := m.offset; i < end; i++ {
		r := m.rows[i]
		if r.header {
			b.WriteString(m.styles.label.Render(truncate(r.label, w-2)))
		} else if i == m.cursor {
			b.WriteString(m.styles.listSel.Width(w - 2).Render(truncate("  "+r.label, w-2)))
		} else {
			b.WriteString(m.styles.listItem.Render(truncate("  "+r.label, w-2)))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m authModel) detail() string {
	if m.cursor >= len(m.rows) || m.rows[m.cursor].header {
		return m.styles.dim.Render("(nothing selected)")
	}
	row := m.rows[m.cursor]
	if row.kind == authUser {
		u := m.users[row.idx]
		lines := []string{
			m.styles.label.Render("User  ") + m.styles.value.Render(u.Name),
			m.styles.label.Render(fmt.Sprintf("Roles (%d)", len(u.Roles))),
		}
		if len(u.Roles) == 0 {
			lines = append(lines, m.styles.dim.Render("  (no roles)"))
		}
		for _, r := range u.Roles {
			lines = append(lines, m.styles.value.Render("  "+r))
		}
		return lipgloss.JoinVertical(lipgloss.Left, lines...)
	}

	r := m.roles[row.idx]
	lines := []string{
		m.styles.label.Render("Role  ") + m.styles.value.Render(r.Name),
		m.styles.label.Render(fmt.Sprintf("Permissions (%d)", len(r.Perms))),
	}
	if len(r.Perms) == 0 {
		lines = append(lines, m.styles.dim.Render("  (no permissions)"))
	}
	for _, p := range r.Perms {
		lines = append(lines, "  "+m.styles.put.Render(fmt.Sprintf("%-9s", p.Mode))+" "+
			m.styles.value.Render(permScope(p)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// permScope renders a permission's key target: a single key, a prefix, or an
// explicit range.
func permScope(p etcd.Perm) string {
	switch {
	case p.RangeEnd == "":
		return p.Key
	case p.RangeEnd == "\x00":
		return p.Key + "* (prefix)"
	default:
		return fmt.Sprintf("[%s, %s)", p.Key, p.RangeEnd)
	}
}
