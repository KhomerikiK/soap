package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/KhomerikiK/soap/internal/model"
)

const pressureBarWidth = 24

type memoryScreen struct{}

func (memoryScreen) name() string { return "Memory" }

func (memoryScreen) columns(width int) []column {
	return []column{{"APP", 0}, {"", 13}, {"MEMORY", 10}, {"RAM SHARE", meterWidth(width)}, {"CPU", 9}}
}

func (memoryScreen) sortModes() []string { return []string{"memory", "cpu", "name"} }

func (memoryScreen) hints() []hint {
	return []hint{{"j/k", "move"}, {"x", "quit app"}, {"X", "force quit"}, {"enter", "open"}, {"g", "group"}, {"/", "filter"}, {"s", "sort"}, {"q", "quit"}}
}

func (memoryScreen) problem(m *Model) string {
	if err := m.snap.ProcessErr; err != nil {
		return "Couldn't read processes: " + err.Error()
	}
	return ""
}

func (memoryScreen) empty(*Model) string { return "No processes." }

func (memoryScreen) preamble(m *Model) []string {
	if err := m.snap.MemoryErr; err != nil {
		return []string{" " + danger.Render(oneLine("Couldn't read memory totals: "+err.Error()))}
	}
	st := m.snap.Memory
	filled := 0
	if st.Total > 0 {
		filled = min(int(m.motion.share()*pressureBarWidth+0.5), pressureBarWidth)
	}
	ps := pressureStyle(st.Pressure)
	bar := ps.Render(strings.Repeat("█", filled)) + faint.Render(strings.Repeat("░", pressureBarWidth-filled))
	mode := "grouped by app"
	if m.opt.RawProcesses {
		mode = "one row per process"
	}
	if m.width < 105 {
		return []string{
			" " + accent.Bold(true).Render("Memory pressure") + "  " + bar + "  " + ps.Bold(true).Render(st.Pressure.String()),
			" " + bold.Render(mode) + faint.Render(fmt.Sprintf(" · used %s of %s · swap %s", model.HumanBytes(st.Used), model.HumanBytes(st.Total), model.HumanBytes(st.SwapUsed))),
		}
	}
	return []string{
		" " + accent.Bold(true).Render("Memory pressure") + "  " + bar + "  " + ps.Bold(true).Render(st.Pressure.String()),
		faint.Render(fmt.Sprintf(" used %s of %s · cached %s · compressed %s · swap %s · %s",
			model.HumanBytes(st.Used), model.HumanBytes(st.Total), model.HumanBytes(st.Cached),
			model.HumanBytes(st.Compressed), model.HumanBytes(st.SwapUsed), mode)),
	}
}

func (memoryScreen) rows(m *Model) []row {
	apps := m.memoryApps()
	switch m.sortIdx[m.tab] {
	case 1:
		sort.SliceStable(apps, func(i, j int) bool { return apps[i].CPU > apps[j].CPU })
	case 2:
		sort.SliceStable(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	}
	rows := make([]row, 0, len(apps))
	add := func(a model.AppUsage, prefix string) {
		detail, detailStyle := "", faint
		switch {
		case a.System:
			detail, detailStyle = "system", faint
		case len(a.PIDs) > 1:
			detail = fmt.Sprintf("%d processes", len(a.PIDs))
		}
		searchDetail := detail
		if m.technical || strings.HasPrefix(prefix, "  ") {
			detail = "PID " + strconv.Itoa(a.Main.PID)
		}
		rows = append(rows, row{
			match:  strings.Join([]string{a.Name, a.Main.Name, m.identify(a.Name, a.Main.PID).name, searchDetail, strconv.Itoa(a.Main.PID), a.AppPath, model.HumanBytes(a.Memory)}, " "),
			cells:  []string{prefix + m.displayName(a.Name, a.Main), detail, model.HumanBytes(a.Memory), meter(float64(a.Memory), float64(m.snap.Memory.Total), meterWidth(m.width)), fmt.Sprintf("%.1f%%", a.CPU)},
			styles: []lipgloss.Style{bold, detailStyle, plain, accent, plain},
			item:   a,
		})
	}
	for _, a := range apps {
		if len(a.PIDs) < 2 || len(m.snap.Processes) == 0 {
			add(a, "")
			continue
		}
		if !m.expanded[memoryID(a)] {
			add(a, "▸ ")
			continue
		}
		add(a, "▾ ")
		children := m.members(a)
		for i, c := range children {
			add(c, treeBranch(i, len(children)))
		}
	}
	return rows
}

func (memoryScreen) key(m *Model, key string, r *row) (tea.Cmd, bool) {
	switch key {
	case "enter":
		if r != nil {
			a := r.item.(model.AppUsage)
			if len(m.members(a)) > 0 {
				key := memoryID(a)
				m.expanded[key] = !m.expanded[key]
			} else {
				m.openGuide()
			}
		}
		return nil, true
	case "g":
		m.opt.RawProcesses = !m.opt.RawProcesses
		m.resetSelection()
		return m.refresh(), true
	case "x", "X":
		if r != nil {
			a := r.item.(model.AppUsage)
			m.askQuit(quitTarget{name: a.Name, appPath: a.AppPath, main: a.Main, uid: a.UID}, key == "X")
		}
		return nil, true
	}
	return nil, false
}
