package tui

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"strings"

	"github.com/KhomerikiK/soap/internal/model"
	"github.com/charmbracelet/x/ansi"
)

func (m Model) spinner() string {
	return accent.Render(string(spinFrames[m.home.frame%len(spinFrames)]))
}

func (m Model) scanProgress(cs *checkState, label string) string {
	line := " " + m.spinner() + " " + label
	if cs.total > 0 {
		line += "  " + accent.Render(meter(float64(cs.done), float64(cs.total), meterWidth(m.width))) + faint.Render(fmt.Sprintf("  %d of %d checks done", cs.done, cs.total))
	}
	return line
}

// Keep the question, consequences and keys together. The table above uses
// the remaining height, so a wrapped prompt never covers a preview row.
func (m Model) confirmationPanel() ([]string, bool) {
	c := m.confirm
	width := min(m.width, 100)
	indent := strings.Repeat(" ", (m.width-width)/2)
	title := "Confirm action"
	keys := "[y] yes   [n] no"
	if c.preview {
		title = "Confirm clean-up"
		keys += "   j/k scroll"
	}
	tone := warn
	if c.danger {
		tone = danger
	}
	top := "╭─ " + title + " "
	bottom := "╰─ " + keys + " "
	border := func(s, end string) string {
		return indent + tone.Bold(true).Render(s+strings.Repeat("─", width-ansi.StringWidth(s)-1)+end)
	}
	lines := []string{border(top, "╮")}
	parts := []string{c.text, c.detail}
	if c.preview {
		sc := m.screens[m.tab].(cleanupScreen)
		parts = append(parts, cleanupBreakdown(m.checks[sc.cleanupID()].queue)...)
	}
	for i, part := range parts {
		if part == "" {
			continue
		}
		style := bold
		if i > 0 {
			style = plain
		}
		if i < 2 {
			part = oneLine(part)
		}
		if strings.Contains(part, "cannot be restored") {
			style = danger.Bold(true)
		}
		for _, line := range strings.Split(ansi.Wrap(part, width-4, ""), "\n") {
			lines = append(lines, indent+tone.Render("│ ")+style.Render(fit(line, width-4))+tone.Render(" │"))
		}
	}
	// Leave space for the preview, even when the terminal is resized.
	if len(lines)+1 > m.height-10 {
		return []string{lines[0], indent + tone.Render("│ ") + fit("Widen the window to review this action before confirming.", width-4) + tone.Render(" │"), border("╰─ [n] no ", "╯")}, false
	}
	return append(lines, border(bottom, "╯")), true
}

func (m Model) selectionSummary(cs *checkState, id model.Screen) string {
	var chosen, total uint64
	count := 0
	groups := map[string]bool{}
	for _, it := range cs.items {
		total += it.Size
		if !it.Tickable() || !cs.ticked[it.ID] {
			continue
		}
		count++
		chosen += it.Size
		groups[it.Group] = true
	}
	if id != model.ScreenDev && id != model.ScreenJunk && count == 0 {
		return ""
	}
	if id == model.ScreenDisk && m.disk.tree != nil {
		if e, ok := m.disk.tree.Entry(m.disk.tree.Root); ok {
			total = e.Size
		}
	}
	left := good.Bold(true).Render(model.HumanBytes(chosen) + " selected")
	right := counted(count, "item", "items")
	if id == model.ScreenDev || id == model.ScreenJunk {
		right += " · " + counted(len(groups), "category", "categories")
	}
	right = faint.Render(right)
	bar := meter(float64(chosen), float64(total), min(40, max(1, m.width-ansi.StringWidth(left+right)-9)))
	return " " + left + "   " + accent.Render(bar) + "   " + right
}

func treeBranch(i, n int) string {
	if i == n-1 {
		return "  ╰ "
	}
	return "  ├ "
}

func cleanupBreakdown(items []model.CleanItem) []string {
	counts := map[model.Method]int{}
	for _, it := range items {
		counts[it.Method]++
	}
	var lines []string
	for _, action := range []struct {
		method model.Method
		label  string
	}{
		{model.MethodTrash, "Move to Trash"}, {model.MethodCommand, "Run cleanup commands"}, {model.MethodDelete, "Permanently delete"},
	} {
		if n := counts[action.method]; n > 0 {
			lines = append(lines, fmt.Sprintf("%-24s %s", action.label, counted(n, "item", "items")))
		}
	}
	if counts[model.MethodDelete] > 0 {
		lines = append(lines, "Permanently deleted items cannot be restored.")
	}
	return lines
}

func notice(text string, width int, style lipgloss.Style) []string {
	lines := strings.Split(ansi.Wrap(oneLine(text), max(1, width-2), ""), "\n")
	for i, line := range lines {
		lines[i] = " " + style.Render(line)
	}
	return lines
}
