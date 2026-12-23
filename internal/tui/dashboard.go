package tui

import (
	"fmt"
	"strings"

	"github.com/KhomerikiK/soap/internal/model"
	"github.com/charmbracelet/x/ansi"
)

// Reserve room for every selectable section. On shorter terminals the
// network card itself is the target for the Connections shortcut.
func dashboardFindings(height, n int) int {
	return min(max(1, n), 5, max(1, height-13))
}

func (m Model) dashboard(width, height int, sel homeSel) []string {
	v := m.home.view
	n := dashboardFindings(height, len(v.findings))
	roomy := height >= 22
	out := m.cards(width, height >= 19, sel.cursor == keyNetwork)
	if roomy {
		out = append(out, "")
	}
	count := model.AttentionCount(sel.start, n, len(v.findings))
	out = append(out, accent.Bold(true).Render(" Needs attention")+faint.Render("  "+count))
	out = append(out, attentionLines(v, width, n, sel)...)
	// Two independent columns, with an additional traffic list on large screens.
	if roomy {
		out = append(out, "")
	}
	cols := 2
	if width >= 160 {
		cols = 3
	}
	cw := (width - 2*(cols-1)) / cols
	section := func(name string) string { return accent.Bold(true).Render(" " + name) }
	join := func(parts ...[]string) {
		for i := range parts[0] {
			var line []string
			for _, p := range parts {
				line = append(line, fit(p[i], (width-2*(len(parts)-1))/len(parts)))
			}
			out = append(out, strings.Join(line, "  "))
		}
	}
	free := append([]string{section("Reclaimable space")}, freeLines(v.free, cw, sel)...)
	memory := append([]string{section("Top memory")}, selectFirst(memoryLeaders(v, cw), sel.cursor == keyTop, cw)...)
	if cols == 3 {
		traffic := append([]string{section("Network")}, selectFirst(networkLines(v.in, cw, 5), sel.cursor == keyNetwork, cw)...)
		join(free, memory, traffic)
	} else {
		join(free, memory)
	}
	if height-len(out) >= 4 {
		out = append(out, "")
	}
	rows := min(5, height-len(out)-1)
	if rows > 0 {
		w := (width - 2) / 2
		ports := append([]string{section("Ports")}, selectFirst(portLines(v, w, rows), sel.cursor == keyPorts, w)...)
		history := append([]string{section("History")}, selectFirst(historyLines(v.history, w, rows), sel.cursor == keyHistory, w)...)
		join(ports, history)
	}
	return out
}

func memoryLeaders(v homeView, width int) []string {
	if v.in.ProcessErr != nil {
		return topLines(v.in, width, 5)
	}
	var lines []string
	for _, a := range v.in.Top[:min(5, len(v.in.Top))] {
		bar := meter(float64(a.Memory), float64(v.in.Memory.Total), min(28, width/3))
		lines = append(lines, " "+fit(a.Name, width-len([]rune(bar))-13)+" "+accent.Render(bar)+bold.Render(fmt.Sprintf("%10s", model.HumanBytes(a.Memory))))
	}
	return padLines(lines, 5)
}

func (m Model) cards(width int, roomy, networkSelected bool) []string {
	s := m.snap
	w := (width - 3) / 4
	inner := w - 4
	var out []string
	card := func(label, value, graph, note string) {
		top := faint.Render("╭─ ") + accent.Bold(true).Render(label) + faint.Render(" "+strings.Repeat("─", w-5-ansi.StringWidth(label))+"╮")
		lines := []string{top}
		for i, text := range []string{value, graph, note} {
			if i == 2 && !roomy {
				break
			}
			lines = append(lines, faint.Render("│ ")+fit(text, inner)+faint.Render(" │"))
		}
		lines = append(lines, faint.Render("╰"+strings.Repeat("─", w-2)+"╯"))
		if out == nil {
			out = lines
			return
		}
		for i := range lines {
			out[i] += " " + lines[i]
		}
	}
	card("CPU", bold.Render(fmt.Sprintf("%.0f%%", s.CPU)), cpuGraph(m.cpuHist, inner), faint.Render("Recent usage"))
	if s.MemoryErr != nil || s.Memory.Total == 0 {
		card("Memory", warn.Render("Unavailable"), "", "")
	} else {
		ps := pressureStyle(s.Memory.Pressure)
		card("Memory", bold.Render(model.MemoryText(s.Memory)), gauge(inner, m.motion.share(), ps), ps.Render(s.Memory.Pressure.String())+faint.Render(" · "+model.HumanBytes(s.Memory.SwapUsed)+" swap"))
	}
	if s.DiskTotal == 0 {
		card("Storage", faint.Render("Free space unknown"), "", "")
	} else {
		used := 1 - float64(min(s.DiskFree, s.DiskTotal))/float64(s.DiskTotal)
		style := good
		if s.DiskFree < 60<<30 {
			style = warn
		}
		if s.DiskFree < 20<<30 {
			style = danger
		}
		card("Storage", bold.Render(model.HumanBytes(s.DiskFree)+" free"), gauge(inner, used, style), faint.Render(fmt.Sprintf("%.0f%% used", used*100)))
	}
	down := plain.Render("↓ " + model.HumanRate(s.Net.Rx))
	if networkSelected && width < 160 {
		down = selected.Render(fit("❯ "+ansi.Strip(down), inner))
	}
	card("Network", down, plain.Render("↑ "+model.HumanRate(s.Net.Tx)), accent.Render(rateGraph(m.motion.rates, inner)))
	return out
}
