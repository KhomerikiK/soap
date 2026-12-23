package tui

import (
	"errors"
	"io/fs"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/KhomerikiK/soap/internal/model"
)

const (
	documents = iota
	downloads
	desktop
	fullDisk
	appManagement
	automation
)

var accessRows = []struct{ name, panel, description string }{
	{"Documents", "FilesAndFolders", "Disk and Duplicates may skip documents in this folder."},
	{"Downloads", "FilesAndFolders", "Disk and Duplicates may miss downloaded files."},
	{"Desktop", "FilesAndFolders", "Disk and Duplicates may skip files saved on your desktop."},
	{"Full Disk Access", "AllFiles", "Cleanup and Apps may miss Trash, iOS backups or app data."},
	{"App Management", "AppBundles", "Optional for removing protected apps. You can also use Finder."},
	{"Automation", "Automation", "macOS asks per app when you request a normal quit."},
}

type permissionState struct {
	row                  int
	folders              [4]string
	automation, feedback string
	checking, opening    bool
}

type permissionCheckMsg struct{ folders [4]string }
type privacyOpenedMsg struct{ text string }

type accessIssues struct {
	trash, appData, management, disk, dupes, denied, automation bool
}

func (a accessIssues) limited() bool { return a != (accessIssues{}) }

func (m Model) accessIssues() accessIssues {
	var a accessIssues
	for _, cs := range m.checks {
		for _, ns := range cs.notes {
			for _, n := range ns {
				if n.Code == model.NoteNoFullDiskAccess {
					a.trash = true
				}
				switch n.Access {
				case model.AccessAppData:
					a.appData = true
				case model.AccessAppManagement:
					a.management = true
				case model.AccessSkipped:
					a.dupes = true
				}
			}
		}
	}
	a.disk = m.disk.listErr != "" || (m.disk.tree != nil && m.disk.tree.Progress().Unreadable > 0)
	for _, status := range m.permissions.folders {
		if status == "Denied" {
			a.denied = true
		}
	}
	a.automation = m.permissions.automation != ""
	return a
}

func (m *Model) openPermissions() {
	m.overlay, m.offset = permissionOverlay, 0
	p := &m.permissions
	p.row = documents
	a := m.accessIssues()
	switch {
	case a.automation:
		p.row = automation
	case a.trash || a.appData:
		p.row = fullDisk
	case a.management:
		p.row = appManagement
	default:
		for i, v := range p.folders {
			if v == "Denied" {
				p.row = i
				break
			}
		}
	}
}

func (m Model) permissionKey(key string) (tea.Model, tea.Cmd) {
	p := &m.permissions
	switch key {
	case "esc", "P", "q":
		m.overlay = noOverlay
	case "j", "down":
		p.row = min(p.row+1, len(accessRows)-1)
	case "k", "up":
		p.row = max(0, p.row-1)
	case "enter":
		if p.opening || p.checking || !m.fitsWindow() {
			return m, nil
		}
		open := m.deps.OpenPrivacy
		panel := accessRows[p.row].panel
		if open == nil {
			p.feedback = "Open System Settings › Privacy & Security manually."
			return m, nil
		}
		p.opening = true
		p.feedback = ""
		return m, func() tea.Msg {
			if err := open(panel); err != nil {
				return privacyOpenedMsg{"Open System Settings › Privacy & Security manually."}
			}
			return privacyOpenedMsg{"After changes, recheck. If still blocked, quit and reopen the terminal."}
		}
	case "r":
		check, home := m.deps.CheckFolder, m.deps.Home
		if p.checking || p.opening || !m.fitsWindow() {
			return m, nil
		}
		if check == nil || home == "" {
			p.feedback = "Folder checks unavailable."
			return m, nil
		}
		if m.cleaning() {
			p.feedback = "Wait for cleanup to finish before rechecking."
			return m, nil
		}
		p.checking = true
		p.feedback = ""
		return m, func() tea.Msg {
			var msg permissionCheckMsg
			for i, name := range []string{"Documents", "Downloads", "Desktop", ".Trash"} {
				err := check(filepath.Join(home, name))
				switch {
				case err == nil:
					msg.folders[i] = "Readable"
				case errors.Is(err, fs.ErrPermission):
					msg.folders[i] = "Denied"
				case errors.Is(err, fs.ErrNotExist):
					msg.folders[i] = "Missing"
				default:
					msg.folders[i] = "Unavailable"
				}
			}
			return msg
		}
	}
	return m, nil
}

// Use fresh finder results for protected app data and removal restrictions.
// Never clear Disk marks or duplicate selections to refresh a permission.
func (m Model) finishPermissionCheck(msg permissionCheckMsg) (tea.Model, tea.Cmd) {
	p := &m.permissions
	p.folders, p.checking = msg.folders, false
	p.feedback = "Folders checked. If access stays blocked, quit and reopen the terminal."
	if m.overlay != permissionOverlay || m.cleaning() || m.confirm != nil {
		return m, nil
	}
	a := m.accessIssues()
	var cmds []tea.Cmd
	refresh := func(s model.Screen, needed bool) {
		cs := m.checks[s]
		if !needed || !cs.started || cs.scanning || cs.mode != modeList {
			return
		}
		if s == model.ScreenDupes {
			for _, selected := range cs.ticked {
				if selected {
					p.feedback = "Duplicates selections kept. Rescan manually when ready."
					return
				}
			}
		}
		cmds = append(cmds, m.startScan(s))
	}
	refresh(model.ScreenJunk, a.trash || msg.folders[fullDisk] == "Denied")
	refresh(model.ScreenApps, a.appData || a.management)
	refresh(model.ScreenDupes, a.dupes)
	if a.disk && !m.disk.walking && m.disk.measuring == 0 && m.checks[model.ScreenDisk].mode == modeList {
		if len(m.checks[model.ScreenDisk].items) == 0 {
			cmds = append(cmds, m.startWalk())
		} else {
			p.feedback = "Disk marks kept. Rescan Disk manually when ready."
		}
	}
	return m, tea.Batch(cmds...)
}

func (m Model) permissionLines() []string {
	p, a := m.permissions, m.accessIssues()
	host := m.deps.Terminal
	if host == "" {
		host = "Unknown terminal"
	}
	lines := []string{" " + accent.Bold(true).Render("Permissions") + "    " + faint.Render("Host app  ") + bold.Render(host), ""}
	for i, r := range accessRows {
		status, style := "Not checked", faint
		switch i {
		case documents, downloads, desktop:
			if s := p.folders[i]; s != "" {
				status = s
				if s == "Denied" {
					style = warn
				} else if s == "Readable" {
					style = good
				}
			}
		case fullDisk:
			switch {
			case a.trash || p.folders[i] == "Denied":
				status, style = "Trash inaccessible", warn
			case a.appData:
				status, style = "App data hidden", warn
			case p.folders[i] == "Readable":
				status = "Trash readable"
			case p.folders[i] != "":
				status = "Trash · " + p.folders[i]
			default:
				status = "Optional"
			}
		case appManagement:
			status = "Optional"
			if a.management {
				status, style = "Removal restricted", warn
			}
		case automation:
			status = "On request"
			if a.automation {
				status, style = "Last denied · "+oneLine(p.automation), warn
			}
		}
		line := "   " + fit(r.name, 24) + style.Render(status)
		if i == p.row {
			line = selected.Render(fit(" ❯ "+fit(r.name, 24)+status, m.width))
		}
		lines = append(lines, line)
	}
	r := accessRows[p.row]
	path := r.name
	if r.panel == "FilesAndFolders" {
		path = "Files & Folders"
	}
	detail := r.description
	if p.row <= desktop && (a.disk || a.dupes) {
		switch {
		case a.disk && a.dupes:
			detail = "Disk and Duplicates skipped files. Check access and file ownership."
		case a.disk:
			detail = "Disk could not read some folders. Check access and file ownership."
		case a.dupes:
			detail = "Duplicates skipped files. Check folder access and file ownership."
		}
	}
	scope := "Administrator approval is separate. Cleanup never uses sudo."
	if p.row == fullDisk {
		scope = "Full Disk Access also covers other commands run in this terminal."
	}
	feedback := p.feedback
	switch {
	case p.checking:
		feedback = "Checking folders…"
	case p.opening:
		feedback = "Opening System Settings…"
	case feedback == "":
		feedback = "If access stays blocked after a change, quit and reopen the terminal."
	}
	lines = append(lines, "", " "+accent.Render("Privacy & Security › "+path), " "+detail, " "+warn.Render(scope), " "+faint.Render("Recheck may prompt for folders and refresh incomplete scans."), " "+feedback)
	return lines
}
