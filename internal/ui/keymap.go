package ui

import "github.com/charmbracelet/bubbles/key"

type keyMap struct {
	Up      key.Binding
	Down    key.Binding
	Tab     key.Binding
	ShiftTab key.Binding
	Enter   key.Binding
	Back    key.Binding
	Refresh key.Binding
	New     key.Binding
	Edit    key.Binding
	Delete  key.Binding
	Watch    key.Binding
	Filter   key.Binding
	Prefix   key.Binding
	Tree     key.Binding
	Expand   key.Binding
	Collapse key.Binding
	YankVal  key.Binding
	YankKey  key.Binding
	Export   key.Binding
	Import   key.Binding
	Help     key.Binding
	Quit     key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Up:       key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:     key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Tab:      key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next view")),
		ShiftTab: key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("⇧tab", "prev view")),
		Enter:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
		Back:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Refresh:  key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		New:      key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new")),
		Edit:     key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
		Delete:   key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
		Watch:    key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "watch")),
		Filter:   key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "fuzzy find")),
		Prefix:   key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "scope prefix")),
		Tree:     key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "tree/flat")),
		Expand:   key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("→/l", "expand")),
		Collapse: key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←/h", "collapse")),
		YankVal:  key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy value")),
		YankKey:  key.NewBinding(key.WithKeys("Y"), key.WithHelp("Y", "copy key")),
		Export:   key.NewBinding(key.WithKeys("E"), key.WithHelp("E", "export")),
		Import:   key.NewBinding(key.WithKeys("I"), key.WithHelp("I", "import")),
		Help:     key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:     key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}
