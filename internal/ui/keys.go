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
	"github.com/sahilm/fuzzy"
)

type keysMode int

const (
	modeBrowse keysMode = iota
	modeFilter // live fuzzy find over loaded keys
	modePrefix // change server-side scope prefix (reloads)
	modeEdit
	modeConfirmDel
	modeValue // full-screen scrollable value viewer
)

// keyRow is a key currently visible in the list, with any fuzzy-matched rune
// positions for highlighting.
type keyRow struct {
	kv  etcd.KV
	pos []int
}

type keysModel struct {
	ctx    context.Context
	client *etcd.Client
	styles styles
	keys   keyMap

	width, height int

	items  []etcd.KV // full set loaded under scope
	rows   []keyRow  // visible (post-fuzzy) subset
	cursor int
	offset int
	scope  string // server-side prefix
	query  string // fuzzy query

	mode    keysMode
	input   textinput.Model
	preview viewport.Model
	full    viewport.Model // full-screen value viewer
	editor  editorModel

	selectedKey string
	selectedVal *etcd.KV
}

// --- messages ---

type keysLoadedMsg struct {
	scope string
	items []etcd.KV
}
type valueLoadedMsg struct{ kv *etcd.KV }
type opDoneMsg struct {
	status string
	reload bool
}

func newKeysModel(ctx context.Context, c *etcd.Client, st styles, km keyMap) keysModel {
	in := textinput.New()
	in.Prompt = "fuzzy> "
	m := keysModel{
		ctx:     ctx,
		client:  c,
		styles:  st,
		keys:    km,
		input:   in,
		preview: viewport.New(0, 0),
		full:    viewport.New(0, 0),
		editor:  newEditorModel(st),
	}
	return m
}

func (m keysModel) Init() tea.Cmd { return m.loadKeys(m.scope) }

func (m keysModel) capturingInput() bool {
	return m.mode == modeFilter || m.mode == modePrefix || m.mode == modeEdit || m.mode == modeValue
}

func (m *keysModel) setSize(w, h int) {
	m.width, m.height = w, h
	listW := m.listWidth()
	m.preview.Width = w - listW - 4
	m.preview.Height = h - 4
	m.full.Width = w - 4
	m.full.Height = h - 4
	m.editor.setSize(w, h)
	m.renderPreview()
}

func (m keysModel) listWidth() int {
	lw := m.width/2 - 2
	if lw < 16 {
		lw = m.width - 2
	}
	return lw
}

func (m keysModel) Update(msg tea.Msg) (keysModel, tea.Cmd) {
	switch msg := msg.(type) {
	case keysLoadedMsg:
		m.items = msg.items
		m.scope = msg.scope
		m.recompute()
		return m, m.loadSelectedValue()

	case valueLoadedMsg:
		m.selectedVal = msg.kv
		m.preview.GotoTop()
		m.renderPreview()
		return m, nil

	case opDoneMsg:
		var cmd tea.Cmd
		if msg.reload {
			cmd = m.loadKeys(m.scope)
		}
		return m, tea.Batch(cmd, func() tea.Msg { return statusMsg(msg.status) })

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	if m.mode == modeEdit {
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd
	}
	var cmd tea.Cmd
	m.preview, cmd = m.preview.Update(msg)
	return m, cmd
}

func (m keysModel) handleKey(msg tea.KeyMsg) (keysModel, tea.Cmd) {
	switch m.mode {
	case modeFilter:
		switch msg.String() {
		case "enter", "esc":
			if msg.String() == "esc" {
				m.query = ""
				m.input.SetValue("")
				m.recompute()
			}
			m.mode = modeBrowse
			return m, m.loadSelectedValue()
		case "up", "ctrl+p":
			m.moveCursor(-1)
			return m, m.loadSelectedValue()
		case "down", "ctrl+n":
			m.moveCursor(1)
			return m, m.loadSelectedValue()
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.query = m.input.Value()
		m.recompute()
		return m, tea.Batch(cmd, m.loadSelectedValue())

	case modePrefix:
		switch msg.String() {
		case "enter":
			m.mode = modeBrowse
			m.cursor, m.offset = 0, 0
			return m, m.loadKeys(m.input.Value())
		case "esc":
			m.mode = modeBrowse
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd

	case modeEdit:
		if msg.String() == "esc" {
			m.mode = modeBrowse
			return m, nil
		}
		if msg.Type == tea.KeyCtrlS {
			k, v := m.editor.key(), m.editor.value()
			if k == "" {
				return m, func() tea.Msg { return statusMsg("key required") }
			}
			m.mode = modeBrowse
			return m, m.putKey(k, v)
		}
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return m, cmd

	case modeConfirmDel:
		switch msg.String() {
		case "y", "Y":
			m.mode = modeBrowse
			return m, m.deleteKey(m.selectedKey)
		default:
			m.mode = modeBrowse
			return m, nil
		}

	case modeValue:
		switch msg.String() {
		case "esc", "enter", "q":
			m.mode = modeBrowse
			return m, nil
		}
		var cmd tea.Cmd
		m.full, cmd = m.full.Update(msg)
		return m, cmd
	}

	// Browse mode.
	switch {
	case key.Matches(msg, m.keys.Up):
		m.moveCursor(-1)
		return m, m.loadSelectedValue()
	case key.Matches(msg, m.keys.Down):
		m.moveCursor(1)
		return m, m.loadSelectedValue()
	case key.Matches(msg, m.keys.Enter):
		if m.selectedVal != nil {
			m.mode = modeValue
			m.full.SetContent(m.styles.formatValue(m.selectedVal, m.full.Width))
			m.full.GotoTop()
		}
		return m, nil
	case key.Matches(msg, m.keys.Filter):
		m.mode = modeFilter
		m.input.Prompt = "fuzzy> "
		m.input.SetValue(m.query)
		m.input.CursorEnd()
		m.input.Focus()
		return m, textinput.Blink
	case key.Matches(msg, m.keys.Prefix):
		m.mode = modePrefix
		m.input.Prompt = "prefix> "
		m.input.SetValue(m.scope)
		m.input.CursorEnd()
		m.input.Focus()
		return m, textinput.Blink
	case key.Matches(msg, m.keys.Refresh):
		return m, m.loadKeys(m.scope)
	case key.Matches(msg, m.keys.New):
		m.mode = modeEdit
		m.editor.openNew(m.scope)
		return m, m.editor.focusCmd()
	case key.Matches(msg, m.keys.Edit):
		if m.selectedVal != nil {
			m.mode = modeEdit
			m.editor.openEdit(m.selectedVal.Key, string(m.selectedVal.Value))
			return m, m.editor.focusCmd()
		}
	case key.Matches(msg, m.keys.Delete):
		if len(m.rows) > 0 {
			m.selectedKey = m.rows[m.cursor].kv.Key
			m.mode = modeConfirmDel
		}
	}
	return m, nil
}

// recompute rebuilds the visible rows from items + query and clamps the cursor.
func (m *keysModel) recompute() {
	if m.query == "" {
		m.rows = make([]keyRow, len(m.items))
		for i, kv := range m.items {
			m.rows[i] = keyRow{kv: kv}
		}
	} else {
		keys := make([]string, len(m.items))
		for i, kv := range m.items {
			keys[i] = kv.Key
		}
		matches := fuzzy.Find(m.query, keys)
		m.rows = make([]keyRow, len(matches))
		for i, mt := range matches {
			m.rows[i] = keyRow{kv: m.items[mt.Index], pos: mt.MatchedIndexes}
		}
	}
	if m.cursor >= len(m.rows) {
		m.cursor = maxInt(0, len(m.rows)-1)
	}
	m.fixOffset()
}

func (m *keysModel) moveCursor(d int) {
	if len(m.rows) == 0 {
		return
	}
	m.cursor += d
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	m.fixOffset()
}

func (m *keysModel) fixOffset() {
	visible := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+visible {
		m.offset = m.cursor - visible + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m keysModel) listHeight() int {
	h := m.height - 4
	if h < 1 {
		h = 1
	}
	return h
}

// --- commands ---

func (m keysModel) loadKeys(scope string) tea.Cmd {
	return func() tea.Msg {
		items, err := m.client.List(m.ctx, scope, false)
		if err != nil {
			return wrapErr("list", err)
		}
		return keysLoadedMsg{scope: scope, items: items}
	}
}

func (m keysModel) loadSelectedValue() tea.Cmd {
	if len(m.rows) == 0 || m.cursor >= len(m.rows) {
		return func() tea.Msg { return valueLoadedMsg{kv: nil} }
	}
	k := m.rows[m.cursor].kv.Key
	return func() tea.Msg {
		kv, err := m.client.Get(m.ctx, k)
		if err != nil {
			return wrapErr("get", err)
		}
		return valueLoadedMsg{kv: kv}
	}
}

func (m keysModel) putKey(k, v string) tea.Cmd {
	return func() tea.Msg {
		if err := m.client.Put(m.ctx, k, v); err != nil {
			return wrapErr("put", err)
		}
		return opDoneMsg{status: "saved " + k, reload: true}
	}
}

func (m keysModel) deleteKey(k string) tea.Cmd {
	return func() tea.Msg {
		n, err := m.client.Delete(m.ctx, k)
		if err != nil {
			return wrapErr("delete", err)
		}
		return opDoneMsg{status: fmt.Sprintf("deleted %d key(s): %s", n, k), reload: true}
	}
}

func (m *keysModel) renderPreview() {
	m.preview.SetContent(m.styles.formatValue(m.selectedVal, m.preview.Width))
}

// --- view ---

func (m keysModel) View() string {
	if m.mode == modeEdit {
		return m.editor.View()
	}
	if m.mode == modeValue {
		title := "(no value)"
		if m.selectedVal != nil {
			title = m.selectedVal.Key
		}
		head := m.styles.title.Render(" value ") + " " + m.styles.label.Render(truncate(title, m.width-12)) +
			m.styles.dim.Render(fmt.Sprintf("  %3.0f%%", m.full.ScrollPercent()*100))
		box := m.styles.paneActive.Width(m.width - 2).Height(m.full.Height + 2).Render(m.full.View())
		return lipgloss.JoinVertical(lipgloss.Left, head, box)
	}
	listW := m.listWidth()
	list := m.renderList(listW)
	preview := m.styles.pane.Width(m.preview.Width).Height(m.preview.Height + 2).Render(m.preview.View())
	row := lipgloss.JoinHorizontal(lipgloss.Top, list, preview)

	switch m.mode {
	case modeConfirmDel:
		return lipgloss.JoinVertical(lipgloss.Left, row,
			m.styles.warn.Render(fmt.Sprintf(" delete %q ? (y/n)", m.selectedKey)))
	case modeFilter, modePrefix:
		return lipgloss.JoinVertical(lipgloss.Left, row,
			m.styles.statusBar.Width(m.width).Render(m.input.View()))
	}
	return row
}

func (m keysModel) renderList(w int) string {
	var b strings.Builder
	header := fmt.Sprintf("Keys %d/%d  scope=%q", len(m.rows), len(m.items), m.scope)
	if m.query != "" {
		header += "  /" + m.query
	}
	b.WriteString(m.styles.label.Render(truncate(header, w-2)))
	b.WriteString("\n")

	visible := m.listHeight()
	end := minInt(m.offset+visible, len(m.rows))
	if len(m.rows) == 0 {
		if m.query != "" {
			b.WriteString(m.styles.dim.Render("(no matches)"))
		} else {
			b.WriteString(m.styles.dim.Render("(no keys)"))
		}
	}
	for i := m.offset; i < end; i++ {
		selected := i == m.cursor
		line := m.renderRow(m.rows[i], w-2, selected)
		if selected {
			b.WriteString(m.styles.listSel.Width(w - 2).Render(line))
		} else {
			b.WriteString(line)
		}
		b.WriteString("\n")
	}
	return m.styles.paneActive.Width(w).Height(m.height - 2).Render(b.String())
}

// renderRow draws a key with fuzzy-matched runes highlighted (unless selected,
// where the row already has a high-contrast background).
func (m keysModel) renderRow(r keyRow, w int, selected bool) string {
	key := truncate(r.kv.Key, w)
	if selected || len(r.pos) == 0 {
		if selected {
			return key
		}
		return m.styles.listItem.Render(key)
	}
	hit := make(map[int]bool, len(r.pos))
	for _, p := range r.pos {
		hit[p] = true
	}
	var b strings.Builder
	for i, ch := range key {
		if hit[i] {
			b.WriteString(m.styles.matchHi.Render(string(ch)))
		} else {
			b.WriteString(m.styles.listItem.Render(string(ch)))
		}
	}
	return b.String()
}

func (m keysModel) shortcuts() []shortcut {
	switch m.mode {
	case modeFilter:
		return []shortcut{{"type", "filter"}, {"↑↓", "move"}, {"enter", "keep"}, {"esc", "clear"}}
	case modePrefix:
		return []shortcut{{"type", "prefix"}, {"enter", "apply"}, {"esc", "cancel"}}
	case modeConfirmDel:
		return []shortcut{{"y", "delete"}, {"n", "cancel"}}
	case modeValue:
		return []shortcut{{"↑↓", "scroll"}, {"pgup/pgdn", "page"}, {"esc", "back"}}
	case modeEdit:
		return []shortcut{{"tab", "field"}, {"ctrl+s", "save"}, {"esc", "cancel"}}
	default:
		return []shortcut{
			{"↑↓", "move"}, {"enter", "view"}, {"/", "find"}, {"p", "scope"},
			{"n", "new"}, {"e", "edit"}, {"d", "del"}, {"r", "refresh"},
		}
	}
}

func truncate(s string, w int) string {
	if w < 1 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	if w <= 1 {
		return "…"
	}
	return s[:w-1] + "…"
}
