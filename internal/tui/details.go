package tui

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/KhomerikiK/soap/internal/model"
)

// Inspect the row already selected by the table. No separate lookups or
// commands are started when the window is widened.
func (m Model) detailLines(item any, width int) []string {
	var lines []string
	add := func(s string, style lipgloss.Style) {
		if s == "" {
			return
		}
		for _, part := range strings.Split(ansi.Wrap(oneLine(s), width, ""), "\n") {
			lines = append(lines, style.Render(part))
		}
	}
	heading := func(name string) { lines = append(lines, ""); add(name, accent.Bold(true)) }
	field := func(name, value string) {
		if value == "" {
			return
		}
		labelWidth := max(12, ansi.StringWidth(name)+1)
		if ansi.StringWidth(value)+labelWidth > width {
			add(name, faint)
			add(value, plain)
			return
		}
		lines = append(lines, faint.Render(fit(name, labelWidth))+bold.Render(value))
	}
	size := func(n uint64) { field("Size", model.HumanBytes(n)) }
	process := func(pid int) {
		if pid > 0 {
			field("PID", fmt.Sprint(pid))
		}
	}
	cleanItem := func(it model.CleanItem) {
		add(it.Name, bold)
		if m.technical {
			field("ID", it.ID)
			field("Marker", it.Marker)
		}
		if it.IsApp() {
			field("Source", source(it))
		}
		add(cleanupEffect(it), warn)
		field("Size", sizeText(it))
		badge, style := safety(it)
		add(badge, style)
		add(it.Reason(), warn)
		field("Method", it.How())
		add(it.Detail, plain)
		if it.Marker != "" && len(it.Paths) > 0 {
			field("Project", filepath.Dir(it.Paths[0]))
		}
		if len(it.Paths) > 0 {
			heading("LOCATION")
		}
		for _, p := range it.Paths {
			add(p, plain)
		}
	}
	context := func(name string, id model.ProcessID) {
		info := m.identify(name, id.PID)
		add(info.role, plain)
		add(info.effect, warn)
		if m.technical {
			field("Executable", id.Name)
			if p, ok := m.snap.Processes[id.PID]; ok {
				field("PPID", fmt.Sprint(p.PPID))
				field("Path", p.Path)
				field("User", p.User)
			}
		}
	}
	switch v := item.(type) {
	case model.Listener:
		add(fmt.Sprintf(":%d  %s", v.Port, m.displayName(v.Process, v.ID)), bold)
		field("Project", v.Project)
		add(service(v), accent)
		process(v.PID)
		context(v.Process, v.ID)
		field("Owner", v.User)
		field("Protocol", v.Proto)
		field("Listening on", v.Bind)
		if v.Container != "" {
			heading("DOCKER")
			add(v.Container, developer)
		}
		add(v.Note, faint)
	case model.ConnGroup:
		add(m.displayName(v.App, v.Main), bold)
		process(v.Main.PID)
		context(v.App, v.Main)
		field("Download", model.HumanRate(v.Rate.Rx))
		field("Upload", model.HumanRate(v.Rate.Tx))
		heading("REMOTE ENDPOINTS")
		counts := make(map[netip.AddrPort]int)
		for _, c := range v.Conns {
			counts[c.Remote]++
		}
		for _, c := range v.Conns {
			n := counts[c.Remote]
			if n == 0 {
				continue
			}
			delete(counts, c.Remote)
			endpoint := c.Remote.String()
			if n > 1 {
				endpoint += fmt.Sprintf(" ×%d", n)
			}
			add(endpoint, bold)
			add(m.hostname(c.Remote.Addr()), accent)
			add(m.owner(c.Remote.Addr()), faint)
		}
	case model.AppUsage:
		add(m.displayName(v.Name, v.Main), bold)
		process(v.Main.PID)
		context(v.Name, v.Main)
		field("Processes", fmt.Sprint(len(v.PIDs)))
		field("CPU", fmt.Sprintf("%.1f%%", v.CPU))
		heading("MEMORY")
		total := m.snap.Memory.Total
		if total > 0 {
			add(meter(float64(v.Memory), float64(total), width), accent)
			add(fmt.Sprintf("%s · %.1f%% of RAM", model.HumanBytes(v.Memory), 100*float64(v.Memory)/float64(total)), plain)
		} else {
			size(v.Memory)
		}
		add(v.AppPath, faint)
	case diskRow:
		add(v.e.Path, bold)
		if v.e.Dir {
			add(folderHint(v.e.Path), plain)
		}
		field("Size", diskSize(v.e))
		if tree := m.disk.tree; tree != nil {
			if dir, ok := tree.Entry(m.disk.dir); ok && dir.Size > 0 && !v.e.Unmeasured {
				field("Folder share", fmt.Sprintf("%.1f%%", 100*float64(v.e.Size)/float64(dir.Size)))
				add(meter(float64(v.e.Size), float64(dir.Size), width), accent)
			}
		}
		if v.e.Package != "" {
			field("Package", v.e.Package)
		}
		if model.InICloudDrive(m.deps.Home, v.e.Path) {
			add(model.ICloudWarning, warn)
		}
	case model.CleanItem:
		cleanItem(v)
		if v.Set != "" {
			heading("OTHER COPIES")
			for _, c := range v.Copies {
				if len(v.Paths) > 0 && c.Path == v.Paths[0] {
					continue
				}
				add(c.Path, plain)
			}
		}
	case groupRef:
		s := m.screens[m.tab].(cleanupScreen).cleanupID()
		cs := m.checks[s]
		for _, g := range cs.groups(m.sortIdx[m.tab] == 1) {
			if g.Name != v.name {
				continue
			}
			add(g.Name, bold)
			size(g.Size)
			add(g.Err, danger)
			if len(g.Items) == 0 {
				break
			}
			selected := 0
			var bytes uint64
			for _, it := range g.Items {
				if it.Tickable() && cs.ticked[it.ID] {
					selected++
					bytes += it.Size
				}
			}
			add(fmt.Sprintf("%d of %d selected · %s", selected, len(g.Items), model.HumanBytes(bytes)), accent)
			heading("ITEMS")
			for _, it := range g.Items[:min(5, len(g.Items))] {
				badge, style := safety(it)
				add(projectLabel(it), bold)
				if m.technical {
					field("ID", it.ID)
				}
				add(sizeText(it)+" · "+badge, style)
			}
			if len(g.Items) > 5 {
				add(fmt.Sprintf("+ %d more", len(g.Items)-5), faint)
			}
			if !cs.open[g.Name] {
				heading("Enter to inspect individual items")
			}
			break
		}
	case setRef:
		add(v.set.Name, bold)
		add(guides[model.TabDupes].next, plain)
		field("Recoverable", model.HumanBytes(v.set.Frees))
		for _, it := range v.set.Items {
			heading(it.Detail)
			if it.Keep {
				add("Suggested keeper", good)
			} else {
				add("Removal candidate", faint)
			}
			if m.checks[model.ScreenDupes].ticked[it.ID] {
				add("MOVE TO TRASH", warn)
			} else {
				add("KEEP", good)
			}
			for _, p := range it.Paths {
				add(p, plain)
			}
		}
	case appGroupRef:
		for _, g := range model.AppGroups(m.checks[model.ScreenApps].list(), false) {
			if g.Key != v.key && !(g.Key == "" && v.key == removedKey) {
				continue
			}
			add(g.Name, bold)
			if g.App != nil {
				add(g.App.Bundle, plain)
				field("Source", source(*g.App))
				if m.technical {
					field("ID", g.App.ID)
				}
				add(g.App.Detail, accent)
				if !g.App.Opened.IsZero() {
					field("Last used", g.App.Opened.Format("2 Jan 2006"))
				}
				add(g.App.Reason(), warn)
				field("App size", sizeText(*g.App))
			}
			field("Total", model.HumanBytes(g.Size))
			heading(fmt.Sprintf("LEFTOVERS · %d", len(g.Leftovers)))
			for _, it := range g.Leftovers {
				add(it.Name, faint)
				if m.technical {
					field("ID", it.ID)
				}
				add(sizeText(it), plain)
			}
			break
		}
	}
	return lines
}

func (m Model) panelWidth() int {
	if m.width < 130 || m.confirm != nil || m.tab == model.TabHome {
		return 0
	}
	if sc, ok := m.screens[m.tab].(cleanupScreen); ok && m.checks[sc.cleanupID()].mode != modeList {
		return 0
	}
	return min(68, m.width/3)
}

func (m *Model) pageDetails(direction int) {
	width := m.panelWidth()
	if width == 0 || !m.fitsWindow() {
		return
	}
	rows := m.visibleRows()
	if len(rows) == 0 {
		return
	}
	item := rows[min(m.sel[m.tab], len(rows)-1)].item
	height := m.height - frameLines - 1
	if m.showOutcome() {
		height--
	}
	limit := max(0, len(m.detailLines(item, width-4))-height)
	m.detailOffset = max(0, min(limit, min(limit, m.detailOffset)+direction*(height-1)))
}

func (m Model) inspector(item any, width, height int) []string {
	lines := m.detailLines(item, width)
	title := accent.Bold(true).Render("DETAILS")
	if len(lines) > height-1 {
		start := min(m.detailOffset, len(lines)-height+1)
		title += faint.Render(fmt.Sprintf("  %d–%d/%d  pgup/pgdn", start+1, start+height-1, len(lines)))
		lines = lines[start:]
	}
	return padLines(append([]string{title}, lines...), height)
}

func safety(it model.CleanItem) (string, lipgloss.Style) {
	switch {
	case it.Blocked != "":
		return "PROTECTED", danger
	case it.Busy:
		return "RUNNING", warn
	case it.PreTicked():
		return "SAFE", good
	default:
		return "REVIEW", warn
	}
}

func (m Model) sortColumn() (int, string) {
	mode := m.screens[m.tab].sortModes()[m.sortIdx[m.tab]]
	switch mode {
	case "port":
		return 0, "↑"
	case "process":
		return 3, "↑"
	case "pid":
		return 2, "↑"
	case "connections":
		return 1, "↓"
	case "download", "memory":
		return 2, "↓"
	case "upload":
		return 3, "↓"
	case "cpu":
		return 4, "↓"
	case "name":
		if m.tab == model.TabDisk {
			return 2, "↑"
		}
		return 0, "↑"
	case "unused":
		return 2, "↑"
	case "size":
		if m.tab == model.TabDisk {
			return 0, "↓"
		}
		return 1, "↓"
	case "recoverable":
		return 1, "↓"
	}
	return -1, ""
}
