package ui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ianaya89/etcdtl-tui/internal/etcd"
)

type clusterMode int

const (
	clusterNormal clusterMode = iota
	clusterConfirm
	clusterSnapshot
)

type clusterModel struct {
	ctx    context.Context
	client *etcd.Client
	styles styles
	keys   keyMap

	width, height int
	members       []etcd.Member
	alarms        []etcd.Alarm
	loaded        bool

	mode    clusterMode
	pending string // action awaiting confirmation: "defrag" | "compact"
	input   textinput.Model
}

type membersLoadedMsg struct {
	members []etcd.Member
	alarms  []etcd.Alarm
}
type maintDoneMsg struct{ status string }

func newClusterModel(ctx context.Context, c *etcd.Client, st styles, km keyMap) clusterModel {
	in := textinput.New()
	in.Prompt = "snapshot path> "
	return clusterModel{ctx: ctx, client: c, styles: st, keys: km, input: in}
}

func (m clusterModel) Init() tea.Cmd { return m.load() }

func (m clusterModel) capturingInput() bool { return m.mode == clusterSnapshot }

func (m clusterModel) shortcuts() []shortcut {
	switch m.mode {
	case clusterConfirm:
		return []shortcut{{"y", m.pending}, {"n", "cancel"}}
	case clusterSnapshot:
		return []shortcut{{"type", "path"}, {"enter", "save"}, {"esc", "cancel"}}
	default:
		return []shortcut{{"r", "refresh"}, {"f", "defrag"}, {"c", "compact"}, {"s", "snapshot"}}
	}
}

func (m *clusterModel) setSize(w, h int) {
	m.width, m.height = w, h
	m.input.Width = w - 20
}

func (m clusterModel) Update(msg tea.Msg) (clusterModel, tea.Cmd) {
	switch msg := msg.(type) {
	case membersLoadedMsg:
		m.members = msg.members
		m.alarms = msg.alarms
		m.loaded = true
		return m, func() tea.Msg { return statusMsg(fmt.Sprintf("%d member(s)", len(m.members))) }
	case maintDoneMsg:
		return m, tea.Batch(m.load(), func() tea.Msg { return statusMsg(msg.status) })
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m clusterModel) handleKey(msg tea.KeyMsg) (clusterModel, tea.Cmd) {
	switch m.mode {
	case clusterConfirm:
		switch msg.String() {
		case "y", "Y":
			action := m.pending
			m.mode = clusterNormal
			if action == "defrag" {
				return m, m.defrag()
			}
			return m, m.compact()
		default:
			m.mode = clusterNormal
			return m, nil
		}
	case clusterSnapshot:
		switch msg.String() {
		case "enter":
			path := m.input.Value()
			m.mode = clusterNormal
			if path == "" {
				return m, func() tea.Msg { return statusMsg("snapshot cancelled (no path)") }
			}
			return m, m.snapshot(path)
		case "esc":
			m.mode = clusterNormal
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}

	switch {
	case key.Matches(msg, m.keys.Refresh):
		return m, m.load()
	case msg.String() == "f":
		m.pending = "defrag"
		m.mode = clusterConfirm
	case msg.String() == "c":
		m.pending = "compact"
		m.mode = clusterConfirm
	case msg.String() == "s":
		m.mode = clusterSnapshot
		m.input.SetValue("etcd-snapshot.db")
		m.input.CursorEnd()
		m.input.Focus()
		return m, textinput.Blink
	}
	return m, nil
}

func (m clusterModel) load() tea.Cmd {
	return func() tea.Msg {
		members, err := m.client.Members(m.ctx)
		if err != nil {
			return wrapErr("members", err)
		}
		alarms, _ := m.client.Alarms(m.ctx) // best-effort
		return membersLoadedMsg{members: members, alarms: alarms}
	}
}

func (m clusterModel) defrag() tea.Cmd {
	return func() tea.Msg {
		n, err := m.client.Defragment(m.ctx)
		if err != nil {
			return wrapErr("defrag", err)
		}
		return maintDoneMsg{status: fmt.Sprintf("defragmented %d member(s)", n)}
	}
}

func (m clusterModel) compact() tea.Cmd {
	return func() tea.Msg {
		rev, err := m.client.Compact(m.ctx)
		if err != nil {
			return wrapErr("compact", err)
		}
		return maintDoneMsg{status: fmt.Sprintf("compacted to revision %d", rev)}
	}
}

func (m clusterModel) snapshot(path string) tea.Cmd {
	return func() tea.Msg {
		n, err := m.client.SnapshotSave(m.ctx, path)
		if err != nil {
			return wrapErr("snapshot", err)
		}
		return maintDoneMsg{status: fmt.Sprintf("saved snapshot %s (%s)", path, humanBytes(n))}
	}
}

func (m clusterModel) View() string {
	if !m.loaded {
		return m.styles.dim.Render("\n  loading cluster status… (r to refresh)")
	}
	var b strings.Builder
	b.WriteString(m.styles.label.Render(fmt.Sprintf("Cluster — %d member(s)", len(m.members))))
	b.WriteString("\n")
	b.WriteString(m.renderAlarms())
	b.WriteString("\n")
	for _, mem := range m.members {
		b.WriteString(m.renderMember(mem))
		b.WriteString("\n")
	}

	switch m.mode {
	case clusterConfirm:
		warn := map[string]string{
			"defrag":  " defragment ALL members? (rebuilds the backend db; safe but blocking) (y/n)",
			"compact": " compact history to the current revision? (irreversible) (y/n)",
		}[m.pending]
		b.WriteString(m.styles.warn.Render(warn))
	case clusterSnapshot:
		b.WriteString(m.styles.statusBar.Width(m.width - 4).Render(m.input.View()))
	}
	return m.styles.paneActive.Width(m.width - 2).Height(m.height - 2).Render(b.String())
}

func (m clusterModel) renderAlarms() string {
	if len(m.alarms) == 0 {
		return m.styles.ok.Render("no active alarms")
	}
	parts := make([]string, len(m.alarms))
	for i, a := range m.alarms {
		parts[i] = fmt.Sprintf("%s@%x", a.Type, a.MemberID)
	}
	return m.styles.err.Render("⚠ alarms: " + strings.Join(parts, ", "))
}

func (m clusterModel) renderMember(mem etcd.Member) string {
	var head string
	role := ""
	if mem.IsLeader {
		role = m.styles.leader.Render(" ★ leader")
	}
	if mem.Healthy {
		head = m.styles.ok.Render("● ") + m.styles.value.Render(mem.Name) + role
	} else {
		head = m.styles.err.Render("● ") + m.styles.value.Render(mem.Name) + m.styles.err.Render(" unhealthy")
	}

	lines := []string{head}
	add := func(label, val string) {
		lines = append(lines, "  "+m.styles.label.Render(label)+" "+m.styles.value.Render(val))
	}
	add("id     ", fmt.Sprintf("%x", mem.ID))
	add("client ", strings.Join(mem.ClientURLs, ", "))
	add("peer   ", strings.Join(mem.PeerURLs, ", "))
	if mem.Healthy {
		add("version", mem.Version)
		add("db size", fmt.Sprintf("%s (in use %s)", humanBytes(mem.DBSize), humanBytes(mem.DBSizeUsed)))
	} else if mem.Error != "" {
		lines = append(lines, "  "+m.styles.err.Render(truncate(mem.Error, m.width-6)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
