package ui

import (
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// editorModel is the CRUD overlay: a key field plus a value editor.
type editorModel struct {
	styles styles
	keyIn  textinput.Model
	valIn  textarea.Model
	focus  int // 0 = key, 1 = value
	title  string
	isNew  bool
	rev    int64 // mod revision the value was loaded at (0 = new/absent)

	width, height int
}

func newEditorModel(st styles) editorModel {
	ki := textinput.New()
	ki.Prompt = ""
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	return editorModel{styles: st, keyIn: ki, valIn: ta}
}

func (e *editorModel) setSize(w, h int) {
	e.width, e.height = w, h
	e.keyIn.Width = w - 8
	e.valIn.SetWidth(w - 6)
	e.valIn.SetHeight(h - 8)
}

func (e *editorModel) openNew(prefix string) {
	e.isNew = true
	e.title = "New key"
	e.rev = 0
	e.keyIn.SetValue(prefix)
	e.keyIn.CursorEnd()
	e.valIn.SetValue("")
	e.focus = 0
	e.keyIn.Focus()
	e.valIn.Blur()
}

func (e *editorModel) openEdit(key, val string, rev int64) {
	e.isNew = false
	e.title = "Edit key"
	e.rev = rev
	e.keyIn.SetValue(key)
	e.valIn.SetValue(val)
	e.focus = 1 // jump straight to value; key is usually fixed
	e.keyIn.Blur()
	e.valIn.Focus()
}

func (e editorModel) key() string   { return e.keyIn.Value() }
func (e editorModel) value() string { return e.valIn.Value() }
func (e editorModel) modRev() int64 { return e.rev }

// setValue replaces the value-area contents (used after an external $EDITOR session).
func (e *editorModel) setValue(v string) { e.valIn.SetValue(v) }

func (e editorModel) focusCmd() tea.Cmd { return textinput.Blink }

func (e editorModel) Update(msg tea.Msg) (editorModel, tea.Cmd) {
	if km, ok := msg.(tea.KeyMsg); ok && km.Type == tea.KeyTab {
		e.focus = (e.focus + 1) % 2
		if e.focus == 0 {
			e.keyIn.Focus()
			e.valIn.Blur()
		} else {
			e.keyIn.Blur()
			e.valIn.Focus()
		}
		return e, textinput.Blink
	}
	var cmd tea.Cmd
	if e.focus == 0 {
		e.keyIn, cmd = e.keyIn.Update(msg)
	} else {
		e.valIn, cmd = e.valIn.Update(msg)
	}
	return e, cmd
}

func (e editorModel) View() string {
	keyBox := e.styles.pane
	valBox := e.styles.pane
	if e.focus == 0 {
		keyBox = e.styles.paneActive
	} else {
		valBox = e.styles.paneActive
	}
	body := lipgloss.JoinVertical(lipgloss.Left,
		e.styles.title.Render(e.title),
		"",
		e.styles.label.Render("Key"),
		keyBox.Width(e.width-4).Render(e.keyIn.View()),
		e.styles.label.Render("Value"),
		valBox.Width(e.width-4).Render(e.valIn.View()),
		"",
		e.styles.dim.Render("tab: field · ctrl+e: $EDITOR · ctrl+s: save · ctrl+g: guarded save · esc: cancel"),
	)
	return body
}
