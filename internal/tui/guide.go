package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/KhomerikiK/soap/internal/model"
	"github.com/charmbracelet/x/ansi"
)

type guidance struct{ what, why, safe, next string }

var guides = []guidance{
	{"System overview", "Soap brings together live readings and scan results.", "Opening a finding changes nothing.", "Press Enter to review the related screen."},
	{"Listening ports", "Services listen for requests from apps or other devices.", "Check who uses a service before stopping it.", "Stopping a server disconnects its clients."},
	{"Network activity", "Apps connect to remote services to exchange data.", "Review the app and destinations before quitting.", "Quitting closes the app's connections."},
	{"Memory usage", "Apps and their helpers share your Mac's RAM.", "Save work first. Leave system services running.", "Enter expands an app or inspects a process."},
	{"Cleanup", "Apps save temporary files and logs as they run.", "Review selected items and close busy apps first.", "Preview with c. Permanent deletions cannot be undone."},
	{"Developer files", "Tools create dependencies, caches and build products.", "Check for local changes and save work first.", "Removed dependencies or builds may need to be recreated."},
	{"Disk usage", "Folders include the space used by their contents.", "Check the full path and backups before removing files.", "Marked items go to the Trash after confirmation."},
	{"Duplicates", "The scanner found matching file contents.", "Keep at least one copy. Check the paths before selecting.", "The suggested keeper favors locations outside Downloads and Desktop, then older files. The original is unknown."},
	{"Installed apps and leftovers", "Apps leave settings, caches and support files.", "Review shared and name-only matches individually.", "Selected apps and files move to the Trash. Settings may be lost."},
}

func cleanupEffect(it model.CleanItem) string {
	name := strings.ToLower(it.Group + " " + it.Name + " " + strings.Join(it.Paths, " "))
	switch {
	case it.Set != "":
		if it.Keep {
			return "Suggested keeper. Verify its location before moving other copies."
		}
		return "Candidate for removal. Keep a verified copy elsewhere."
	case strings.Contains(name, "node_modules"):
		return "Reinstall JavaScript dependencies before running the project."
	case strings.Contains(name, "deriveddata"):
		return "Xcode will rebuild these files. The next build may take longer."
	case strings.Contains(name, ".venv"):
		return "Recreate the Python environment and reinstall packages."
	case strings.Contains(name, "cache"):
		return "Apps or sites may load more slowly while caches rebuild."
	case it.Marker != "":
		return "Rebuild this project before using its generated files again."
	case it.Method == model.MethodDelete:
		return "Deletion is permanent. These files skip the Trash."
	case it.Method == model.MethodTrash:
		return "Moves to the Trash. Emptying the Trash permanently deletes it."
	}
	return it.How()
}

func (m Model) explain(item any) guidance {
	g := guides[m.tab]
	process := func(name string, id model.ProcessID) {
		info := m.identify(name, id.PID)
		g.what = m.displayName(name, id)
		g.why, g.next = info.role, info.effect
		if reason, protected := model.Protected(id, -1); protected && id.PID > 0 {
			g.safe = "Protected by Soap because " + reason + "."
		} else if p, ok := m.snap.Processes[id.PID]; ok && model.IsSystem(p) {
			g.safe = "Leave macOS services running unless you understand their role."
		}
	}
	switch v := item.(type) {
	case model.AppUsage:
		if v.System {
			g.safe = "Leave this service running until you know which app needs it."
		}
		process(v.Name, v.Main)
	case model.ConnGroup:
		process(v.App, v.Main)
		g.why += fmt.Sprintf(" It has %d active connections.", len(v.Conns))
	case model.Listener:
		g.what = fmt.Sprintf("%s on port %d", m.displayName(v.Process, v.ID), v.Port)
		g.why = service(v) + " " + v.Note
		if v.Container != "" {
			g.what = v.Container + " · Docker"
			g.next = "Only this container stops. Its services become unavailable."
		} else if reason, protected := model.Protected(v.ID, -1); v.ID.PID > 0 && protected {
			g.safe = "Protected by Soap because " + reason + "."
		} else if v.Engine {
			g.safe = model.EngineRefusal(v.Port)
			g.next = "Review the container in Docker."
		}
	case diskRow:
		g.what = v.e.Path
		if hint := folderHint(v.e.Path); v.e.Dir && hint != "" {
			g.why = hint
		}
		if model.InICloudDrive(m.deps.Home, v.e.Path) {
			g.safe = model.ICloudWarning
		}
	case model.CleanItem:
		g.what = projectLabel(v)
		if v.Detail != "" {
			g.why = v.Detail
		}
		if reason := v.Reason(); reason != "" {
			g.safe = reason
		} else if v.PreTicked() {
			g.safe = "Selected by default because this data can be discarded."
		}
		g.next = cleanupEffect(v)
	case groupRef:
		g.what = v.name
		if strings.Contains(strings.ToLower(v.name), "cache") {
			g.why = "Apps keep local copies to speed up future requests."
			g.next = "Apps may download the data again. Review items with Enter."
		}
	case appGroupRef:
		for _, group := range model.AppGroups(m.checks[model.ScreenApps].list(), false) {
			if group.Key == v.key && group.App != nil {
				g.what = group.Name
				g.why = fmt.Sprintf("%s · %s · %d associated files or folders", group.App.Detail, source(*group.App), len(group.Leftovers))
				if reason := group.App.Reason(); reason != "" {
					g.safe = reason
				}
				break
			}
		}
	case setRef:
		g.what = v.set.Name + " · identical copies"
	case string:
		g = guidance{"Cleanup history", "Soap records cleanup results locally.", "Opening history changes nothing.", "Press Enter to review previous actions and available restores."}
	case model.HistoryEntry:
		g = guidance{v.Name, v.Time.Format("2 Jan 2006 15:04") + " · " + string(v.Result), "Review the previous action before restoring.", "Only available Trash items can be put back."}
	case model.Finding:
		g.what = v.Text
		if v.Tab >= 0 {
			g.why = guides[v.Tab].why
			g.next = "Press Enter to review " + guides[v.Tab].what + "."
		}
		if v.Hint != "" {
			g.next = v.Hint
			if v.Key == "info/fda" {
				g.next = "Press P to review Full Disk Access for your terminal."
			}
		}
	case int:
		g = guides[v]
		g.next = "Press Enter to review " + g.what + "."
	}
	return g
}

func source(it model.CleanItem) string {
	if it.AppStore {
		return "Mac App Store"
	}
	return "Unknown source"
}

func (m *Model) openGuide() {
	var item any
	if m.tab == model.TabHome {
		key := m.home.cursor
		for _, f := range m.home.view.findings {
			if f.Key == key {
				item = f
			}
		}
		for _, l := range m.home.view.free {
			if l.Key == key {
				item = l.Tab
			}
		}
		switch key {
		case keyTop:
			item = model.TabMemory
		case keyPorts:
			item = model.TabPorts
		case keyNetwork:
			item = model.TabConnections
		case keyHistory:
			item = keyHistory
		}
	} else if rows := m.visibleRows(); len(rows) > 0 {
		item = rows[min(m.sel[m.tab], len(rows)-1)].item
	}
	g := m.explain(item)
	m.guide = nil
	for i, title := range []string{"What is this?", "Why is it here?", "Is it safe?", "What happens next?"} {
		m.guide = append(m.guide, accent.Bold(true).Render(title), oneLine([]string{g.what, g.why, g.safe, g.next}[i]), "")
	}
	if m.tab != model.TabHome && item != nil {
		m.guide = append(m.guide, m.detailLines(item, min(90, max(30, m.width-4)))...)
	}
	m.overlay, m.offset = guideOverlay, 0
}

func (m Model) guideLines() []string {
	var lines []string
	for _, line := range m.guide {
		for _, s := range strings.Split(ansi.Wrap(line, max(1, m.width-4), ""), "\n") {
			lines = append(lines, "  "+s)
		}
	}
	return lines
}

func projectLabel(it model.CleanItem) string {
	if it.Marker == "" || len(it.Paths) == 0 {
		return it.Name
	}
	kind := filepath.Base(it.Paths[0])
	tech := map[string]string{"node_modules": "Node.js", "target": "Rust", "Pods": "CocoaPods", "build": "Gradle", ".next": "Next.js", ".nuxt": "Nuxt", ".turbo": "Turborepo", ".svelte-kit": "SvelteKit", ".venv": "Python", "venv": "Python", "vendor": "PHP", ".build": "Swift"}[kind]
	if tech == "" {
		return it.Name
	}
	return strings.TrimSuffix(it.Name, " · "+kind) + " · " + tech + " · " + kind
}
