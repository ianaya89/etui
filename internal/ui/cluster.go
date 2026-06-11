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

type clusterModel struct {
	ctx    context.Context
	client *etcd.Client
	styles styles
	keys   keyMap

	width, height int
	members       []etcd.Member
	loaded        bool
	loading       bool
}

type membersLoadedMsg struct{ members []etcd.Member }

func newClusterModel(ctx context.Context, c *etcd.Client, st styles, km keyMap) clusterModel {
	return clusterModel{ctx: ctx, client: c, styles: st, keys: km}
}

func (m clusterModel) Init() tea.Cmd { return m.load() }

func (m clusterModel) capturingInput() bool { return false }

func (m clusterModel) shortcuts() []shortcut { return []shortcut{{"r", "refresh"}} }

func (m *clusterModel) setSize(w, h int) { m.width, m.height = w, h }

func (m clusterModel) Update(msg tea.Msg) (clusterModel, tea.Cmd) {
	switch msg := msg.(type) {
	case membersLoadedMsg:
		m.members = msg.members
		m.loaded = true
		m.loading = false
		return m, func() tea.Msg { return statusMsg(fmt.Sprintf("%d member(s)", len(m.members))) }
	case tea.KeyMsg:
		if key.Matches(msg, m.keys.Refresh) {
			return m, m.load()
		}
	}
	return m, nil
}

func (m *clusterModel) load() tea.Cmd {
	m.loading = true
	return func() tea.Msg {
		members, err := m.client.Members(m.ctx)
		if err != nil {
			return wrapErr("members", err)
		}
		return membersLoadedMsg{members: members}
	}
}

func (m clusterModel) View() string {
	if !m.loaded {
		return m.styles.dim.Render("\n  loading cluster status… (r to refresh)")
	}
	var b strings.Builder
	b.WriteString(m.styles.label.Render(fmt.Sprintf("Cluster — %d member(s)", len(m.members))))
	b.WriteString("\n\n")
	for _, mem := range m.members {
		b.WriteString(m.renderMember(mem))
		b.WriteString("\n")
	}
	return m.styles.paneActive.Width(m.width - 2).Height(m.height - 2).Render(b.String())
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
