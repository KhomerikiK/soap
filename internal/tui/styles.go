package tui

import "charm.land/lipgloss/v2"

// Colors come from the terminal's own 16-color palette, so they follow the user's theme.
var (
	plain     = lipgloss.NewStyle()
	accent    = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	good      = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	warn      = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	danger    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	faint     = lipgloss.NewStyle().Faint(true)
	selected  = lipgloss.NewStyle().Reverse(true)
	activeTab = accent.Reverse(true).Bold(true)
	bold      = lipgloss.NewStyle().Bold(true)
	developer = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	chip      = accent.Bold(true) // a tab named on Home
)
