package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/KhomerikiK/soap/internal/model"
)

const vmName = "com.apple.Virtualization.VirtualMachine"

type identity struct{ name, role, effect string }

var services = map[string]identity{
	vmName:                            {"Virtual machine", "Runs a guest operating system using macOS virtualization.", "Stopping it can interrupt the guest and lose unsaved work."},
	"com.docker.backend":              {"Docker Desktop · Backend", "Manages the Docker engine and container networking.", "Stopping Docker can stop running containers."},
	"Docker":                          {"Docker Desktop", "Runs containers in a Linux environment.", "Quitting Docker stops running containers."},
	"WindowServer":                    {"macOS · Display Server", "Composes windows and draws your desktop.", "Leave it running. Stopping it can end your login session."},
	"kernel_task":                     {"macOS · Kernel", "Manages system resources for macOS.", "Leave this core system process running."},
	"rapportd":                        {"macOS · Continuity", "Connects nearby Apple devices.", "Stopping it may interrupt Continuity."},
	"node":                            {"Node.js", "Runs JavaScript tools, scripts or a local server.", "Stopping it interrupts the script or server."},
	"postgres":                        {"PostgreSQL · Database", "Serves database requests.", "Stopping it can interrupt database sessions."},
	"Google Chrome Helper (Renderer)": {"Chrome · Renderer", "Draws web content for Chrome.", "A tab may crash or reload."},
	"Google Chrome Helper":            {"Chrome · Helper", "Supports Chrome browser tasks.", "Browser features may restart."},
	"Code Helper (Plugin)":            {"VS Code · Extensions", "Runs editor extensions.", "Extension tasks may be interrupted."},
}

// XPC services often have launchd as their parent. In that case the
// process list cannot establish which app requested the guest.
func (m Model) vmOwner(pid int) string {
	p := m.snap.Processes[pid]
	if p.Name != vmName || p.PPID <= 1 {
		return ""
	}
	parent, ok := m.snap.Processes[p.PPID]
	if !ok || parent.UID != p.UID || parent.StartTime.After(p.StartTime) {
		return ""
	}
	return model.AppPath(parent.Path)
}

func (m Model) identify(name string, pid int) identity {
	if name == vmName {
		if owner := m.vmOwner(pid); owner != "" {
			if model.AppName(owner) == "Docker" {
				return identity{"Docker Desktop · Linux VM", "Runs Docker containers in a Linux virtual machine.", "Stopping the VM interrupts running containers."}
			}
			info := services[vmName]
			info.name = model.AppName(owner) + " · VM"
			return info
		}
	}
	info, ok := services[name]
	if !ok {
		info = identity{name, "Runs an application or background task.", "Stopping it may interrupt work or close connections."}
	}
	if name == "node" {
		for _, l := range m.snap.Listeners {
			if l.PID == pid && l.Project != "" {
				info.name += " · " + l.Project
				break
			}
		}
	}
	return info
}

func (m Model) displayName(name string, id model.ProcessID) string {
	if m.technical && id.Name != "" {
		return id.Name
	}
	return m.identify(name, id.PID).name
}

// Merge only a VM with a known parent in the same bundle group. Keep the
// bundle's main executable as the action target, even if the VM is larger.
func (m Model) memoryApps() []model.AppUsage {
	apps := slices.Clone(m.snap.Apps)
	if !m.opt.RawProcesses {
		owners := map[int]int{}
		for i, a := range apps {
			if a.AppPath != "" {
				for _, pid := range a.PIDs {
					owners[pid] = i
				}
			}
		}
		changed := false
		for i, a := range apps {
			if a.Name != vmName || len(a.PIDs) != 1 || m.vmOwner(a.Main.PID) == "" {
				continue
			}
			j, ok := owners[m.snap.Processes[a.Main.PID].PPID]
			if !ok || i == j || apps[j].AppPath != m.vmOwner(a.Main.PID) {
				continue
			}
			group := &apps[j]
			group.PIDs = append(slices.Clone(group.PIDs), a.Main.PID)
			group.Memory += a.Memory
			group.CPU += a.CPU
			apps[i].PIDs = nil
			changed = true
		}
		if changed {
			apps = slices.DeleteFunc(apps, func(a model.AppUsage) bool { return a.PIDs == nil && a.Name == vmName })
			sort.SliceStable(apps, func(i, j int) bool { return apps[i].Memory > apps[j].Memory })
		}
	}
	return apps
}

func (m Model) members(a model.AppUsage) []model.AppUsage {
	if len(a.PIDs) < 2 {
		return nil
	}
	var ps []model.Process
	for _, pid := range a.PIDs {
		if p, ok := m.snap.Processes[pid]; ok {
			ps = append(ps, p)
		}
	}
	return model.GroupByApp(ps, true)
}

func memoryID(a model.AppUsage) string {
	return fmt.Sprintf("memory:%d:%v", a.Main.PID, a.Main.StartTime)
}

func service(l model.Listener) string {
	if strings.HasPrefix(l.Proto, "udp") {
		return "UDP service"
	}
	switch l.Port {
	case 5432:
		return "PostgreSQL port"
	case 3306:
		return "MySQL port"
	case 6379:
		return "Redis port"
	case 22:
		return "SSH port"
	}
	scheme := ""
	switch l.Port {
	case 80, 3000, 4200, 5173, 8000, 8080:
		scheme = "http"
	case 443, 8443:
		scheme = "https"
	}
	if scheme != "" && (l.Bind == "*" || strings.Contains(l.Bind, "127.0.0.1") || strings.Contains(l.Bind, "::1")) {
		return fmt.Sprintf("Possible web server · %s://localhost:%d", scheme, l.Port)
	}
	return "TCP service"
}

func folderHint(path string) string {
	switch filepath.Base(path) {
	case "Projects":
		return "Development projects and source code"
	case "Downloads":
		return "Files saved from the web"
	case "Library":
		return "App settings, data and caches"
	case "Applications":
		return "Installed apps"
	case "Documents":
		return "Personal documents"
	case ".Trash":
		return "Deleted files awaiting removal"
	case "node_modules":
		return "Node.js dependencies"
	case ".git":
		return "Git history and local configuration"
	case "DerivedData":
		return "Xcode build products"
	case ".venv":
		return "Python environment"
	}
	return ""
}
