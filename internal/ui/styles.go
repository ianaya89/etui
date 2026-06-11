package ui

import "github.com/charmbracelet/lipgloss"

// Palette — etcd brand blue with neutral greys.
var (
	colorAccent  = lipgloss.Color("#419EDA")
	colorAccent2 = lipgloss.Color("#2D7DB8")
	colorMuted   = lipgloss.Color("#6C7086")
	colorFg      = lipgloss.Color("#CDD6F4")
	colorBg      = lipgloss.Color("#1E1E2E")
	colorOK      = lipgloss.Color("#A6E3A1")
	colorWarn    = lipgloss.Color("#F9E2AF")
	colorErr     = lipgloss.Color("#F38BA8")
	colorPut     = lipgloss.Color("#A6E3A1")
	colorDelete  = lipgloss.Color("#F38BA8")
)

type styles struct {
	app        lipgloss.Style
	title      lipgloss.Style
	tabActive  lipgloss.Style
	tabInactive lipgloss.Style
	tabBar     lipgloss.Style
	statusBar  lipgloss.Style
	statusKey  lipgloss.Style
	help       lipgloss.Style
	pane       lipgloss.Style
	paneActive lipgloss.Style
	listSel    lipgloss.Style
	listItem   lipgloss.Style
	dim        lipgloss.Style
	ok         lipgloss.Style
	warn       lipgloss.Style
	err        lipgloss.Style
	label      lipgloss.Style
	value      lipgloss.Style
	put        lipgloss.Style
	del        lipgloss.Style
	leader     lipgloss.Style
	matchHi    lipgloss.Style
	jsonKey    lipgloss.Style
	jsonStr    lipgloss.Style
	jsonNum    lipgloss.Style
	jsonBool   lipgloss.Style
	jsonNull   lipgloss.Style
	jsonPunct  lipgloss.Style
	badge      lipgloss.Style
}

func newStyles() styles {
	return styles{
		title: lipgloss.NewStyle().Bold(true).Foreground(colorBg).Background(colorAccent).Padding(0, 1),
		tabActive: lipgloss.NewStyle().Bold(true).Foreground(colorBg).Background(colorAccent).Padding(0, 2),
		tabInactive: lipgloss.NewStyle().Foreground(colorMuted).Padding(0, 2),
		tabBar:    lipgloss.NewStyle().Background(colorBg),
		statusBar: lipgloss.NewStyle().Foreground(colorFg).Background(lipgloss.Color("#313244")).Padding(0, 1),
		statusKey: lipgloss.NewStyle().Bold(true).Foreground(colorAccent),
		help:      lipgloss.NewStyle().Foreground(colorMuted),
		pane:      lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorMuted),
		paneActive: lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colorAccent),
		listSel:   lipgloss.NewStyle().Bold(true).Foreground(colorBg).Background(colorAccent2),
		listItem:  lipgloss.NewStyle().Foreground(colorFg),
		dim:       lipgloss.NewStyle().Foreground(colorMuted),
		ok:        lipgloss.NewStyle().Foreground(colorOK),
		warn:      lipgloss.NewStyle().Foreground(colorWarn),
		err:       lipgloss.NewStyle().Foreground(colorErr),
		label:     lipgloss.NewStyle().Bold(true).Foreground(colorAccent),
		value:     lipgloss.NewStyle().Foreground(colorFg),
		put:       lipgloss.NewStyle().Bold(true).Foreground(colorPut),
		del:       lipgloss.NewStyle().Bold(true).Foreground(colorDelete),
		leader:    lipgloss.NewStyle().Bold(true).Foreground(colorWarn),
		matchHi:   lipgloss.NewStyle().Bold(true).Foreground(colorWarn),
		jsonKey:   lipgloss.NewStyle().Foreground(colorAccent),
		jsonStr:   lipgloss.NewStyle().Foreground(colorOK),
		jsonNum:   lipgloss.NewStyle().Foreground(colorWarn),
		jsonBool:  lipgloss.NewStyle().Foreground(lipgloss.Color("#CBA6F7")),
		jsonNull:  lipgloss.NewStyle().Foreground(colorMuted),
		jsonPunct: lipgloss.NewStyle().Foreground(colorMuted),
		badge:     lipgloss.NewStyle().Bold(true).Foreground(colorBg).Background(colorMuted).Padding(0, 1),
	}
}
