package tui

import (
	"os"
	"runtime/debug"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// The model owns the terminal's capabilities. Keep native colors until both
// the profile and the background are known, unless a theme was requested.
type theme struct {
	mode, background string
	trueColor        bool
	palette          *strings.Replacer
}

func terminalTheme() theme {
	mode := strings.ToLower(os.Getenv("SOAP_THEME"))
	if os.Getenv("NO_COLOR") != "" {
		mode = "mono"
	}
	switch mode {
	case "native", "mono", "light", "dark":
	default:
		mode = "auto"
	}
	return theme{mode: mode}
}

func (t theme) probe() tea.Cmd {
	if t.mode == "auto" {
		return tea.RequestBackgroundColor
	}
	return nil
}

func (t *theme) update(msg tea.Msg) {
	switch v := msg.(type) {
	case tea.ColorProfileMsg:
		t.trueColor = v.Profile == colorprofile.TrueColor
	case tea.BackgroundColorMsg:
		if v.Color == nil {
			return
		}
		t.background = "light"
		if v.IsDark() {
			t.background = "dark"
		}
	}
	t.palette = nil
	mode := t.mode
	if mode == "auto" {
		mode = t.background
	}
	if !t.trueColor {
		if mode == "light" {
			t.palette = lightANSI
		}
		return
	}
	switch mode {
	case "dark":
		t.palette = darkPalette
	case "light":
		t.palette = lightPalette
	}
}

func (t theme) paint(frame string) string {
	if t.mode == "mono" {
		return ansi.Strip(frame)
	}
	if t.palette != nil {
		return t.palette.Replace(frame)
	}
	return frame
}

var (
	// On a light 16-color background use blue and magenta instead of
	// bright cyan and yellow. Avoid bold black on gray, which can render as gray on gray.
	lightANSI    = makePalette("4", "0", "0", "8", "0", "5", "1", "7", "5")
	darkPalette  = makePalette("#67E8F9", "#E2E8F0", "#94A3B8", "#64748B", "#4ADE80", "#FBBF24", "#FB7185", "#164E63", "#C4B5FD")
	lightPalette = makePalette("#0E7490", "#0F172A", "#475569", "#64748B", "#15803D", "#92400E", "#BE123C", "#CFFAFE", "#6D28D9")
)

// Translate only the style prefixes produced by our native palette. This
// preserves cell widths and avoids changing shared Lip Gloss styles on resize.
func makePalette(cyan, primary, secondary, muted, green, amber, red, highlight, purple string) *strings.Replacer {
	fg := func(hex string) lipgloss.Style { return plain.Foreground(lipgloss.Color(hex)) }
	prefix := func(s lipgloss.Style) string { p, _, _ := strings.Cut(s.Render("x"), "x"); return p }
	var pairs []string
	bind := func(from, to lipgloss.Style) { pairs = append(pairs, prefix(from), prefix(to)) }
	for _, pair := range []struct {
		native lipgloss.Style
		hex    string
	}{{accent, cyan}, {good, green}, {warn, amber}, {danger, red}, {developer, purple}} {
		bind(pair.native, fg(pair.hex))
		bind(pair.native.Bold(true), fg(pair.hex).Bold(true))
	}
	bind(faint, fg(secondary))
	bind(faint.Bold(true), fg(muted).Bold(true))
	bind(bold, fg(primary).Bold(true))
	if primary == "0" {
		bind(selected, fg("15").Background(lipgloss.Color(cyan)))
	} else {
		bind(selected, fg(primary).Background(lipgloss.Color(highlight)).Bold(true))
	}
	bind(activeTab, fg(cyan).Background(lipgloss.Color(highlight)).Bold(true).Underline(true))
	return strings.NewReplacer(pairs...)
}

var buildVersion = func() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return ""
}()
