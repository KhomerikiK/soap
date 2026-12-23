package tui

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KhomerikiK/soap/internal/actions"
	"github.com/KhomerikiK/soap/internal/model"
)

func TestPermissionsEveryScreen(t *testing.T) {
	for _, tab := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8"} {
		h := newHarness(t, fullSnapshot())
		h.m.deps.Terminal = "Terminal"
		h.press(tab)
		before := checkFrame(t, h, 80, 20)
		h.press("P")
		for _, w := range []int{80, 136} {
			v := checkFrame(t, h, w, 20)
			for _, want := range []string{"Permissions", "Host app  Terminal", "Documents", "Downloads", "Desktop", "Full Disk Access", "App Management", "Automation", "enter", "recheck", "esc"} {
				if !strings.Contains(v, want) {
					t.Fatalf("screen %s missing %q\n%s", tab, want, v)
				}
			}
		}
		h.press("esc")
		if checkFrame(t, h, 80, 20) != before {
			t.Fatalf("screen %s changed", tab)
		}
	}
}

func TestPermissionsModalPriority(t *testing.T) {
	h := openPorts(t, portsSnapshot())
	h.press("/", "P")
	if h.m.filter != "P" || !h.m.editing {
		t.Error("stole filter input")
	}
	h.press("esc", "x", "P")
	if h.m.confirm == nil || h.m.overlay != noOverlay {
		t.Fatal("interrupted confirmation")
	}
}

func TestPermissionsCheckAndSettings(t *testing.T) {
	var checked, opened []string
	h := newHarness(t, fullSnapshot(), func(d *Deps) {
		d.Home = home
		d.Terminal = "iTerm2"
		d.CheckFolder = func(path string) error {
			checked = append(checked, path)
			switch filepath.Base(path) {
			case "Documents":
				return fs.ErrPermission
			case "Desktop":
				return fs.ErrNotExist
			}
			return nil
		}
		d.OpenPrivacy = func(panel string) error { opened = append(opened, panel); return errors.New("unavailable") }
	})
	h.pump(h.press("P"))
	if len(checked)+len(opened) > 0 {
		t.Fatal("unexpected access on opening manager")
	}
	c := h.press("r")
	if h.press("r") != nil {
		t.Fatal("overlapping checks")
	}
	h.pump(c)
	v := checkFrame(t, h, 80, 20)
	for _, want := range []string{"iTerm2", "Denied", "Missing", "Readable", "Trash readable"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %s\n%s", want, v)
		}
	}
	if len(checked) != 4 || strings.Contains(v, "Granted") {
		t.Fatal("folder probe cannot establish Full Disk Access")
	}
	h.pump(h.press("enter"))
	if len(opened) != 1 || opened[0] != "FilesAndFolders" || !strings.Contains(h.screen(), "Privacy & Security") {
		t.Error(h.screen())
	}
	h.press("esc")
	if !strings.Contains(h.screen(), "Limited access") {
		t.Error("no alert")
	}
}

func TestPermissionsRecheckAffectedOnly(t *testing.T) {
	f := junkFixture()
	f.updates[model.ScreenJunk][2].Notes[0].Code = model.NoteNoFullDiskAccess
	h := openJunk(t, f)
	h.m.deps.Home = home
	h.m.deps.CheckFolder = func(string) error { return nil }
	if v := h.screen(); !strings.Contains(v, "[P] Permissions") || strings.Contains(v, "give your terminal") {
		t.Fatal(v)
	}
	h.press("P")
	if !strings.Contains(h.screen(), "other commands") {
		t.Error("scope missing")
	}
	f.updates[model.ScreenJunk][2].Notes = nil
	f.screens = nil
	h.pump(h.press("r"))
	if len(f.screens) != 1 || f.screens[0] != model.ScreenJunk {
		t.Fatal(f.screens)
	}
	h.press("esc")
	if strings.Contains(h.screen(), "Limited access") {
		t.Error("stale warning")
	}
}

func TestPermissionsAutomation(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	h.act.quitErr = actions.ErrAutomationDenied
	h.run(h.press("3", "x", "y"))
	h.press("n", "P")
	if !strings.Contains(h.screen(), "Google Chrome") || len(h.act.terminated) > 0 {
		t.Fatal(h.screen())
	}
}

func TestPermissionsLimitedEveryScreen(t *testing.T) {
	f := junkFixture()
	f.updates[model.ScreenJunk][2].Notes[0].Code = model.NoteNoFullDiskAccess
	h := openJunk(t, f)
	for _, tab := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8"} {
		h.press(tab)
		v := checkFrame(t, h, 80, 20)
		if !strings.Contains(v, "[P] Permissions") || strings.Contains(v, "Give your terminal Full Disk Access") {
			t.Errorf("%s: %s", tab, v)
		}
	}
	h.press("0")
	selectLine(t, h, "info/fda")
	h.press("enter")
	if h.m.overlay != permissionOverlay {
		t.Fatal("Home did not open permissions")
	}
}

func TestPermissionsNoLostSelections(t *testing.T) {
	h := openDisk(t, &fakeDisk{}, nil)
	markRow(t, h, "big.iso")
	h.m.disk.listErr = "permission denied"
	h.m.deps.CheckFolder = func(string) error { return nil }
	h.press("P")
	h.pump(h.press("r"))
	if len(h.m.checks[model.ScreenDisk].items) != 1 || !strings.Contains(h.screen(), "marks kept") {
		t.Fatal(h.screen())
	}
}

func TestPermissionsSettingsNavigation(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	var opened string
	h.m.deps.OpenPrivacy = func(panel string) error { opened = panel; return nil }
	h.press("P")
	for _, panel := range []string{"FilesAndFolders", "FilesAndFolders", "FilesAndFolders", "AllFiles", "AppBundles", "Automation"} {
		h.pump(h.press("enter"))
		if opened != panel {
			t.Fatalf("got %s, want %s", opened, panel)
		}
		h.press("down")
	}
	h.press("P")
	if h.m.overlay != noOverlay {
		t.Fatal("P must close manager")
	}
}

func TestPermissionsAppsAndDuplicates(t *testing.T) {
	a := appsFixture()
	u := &a.updates[model.ScreenApps][0]
	u.Notes = append(u.Notes, model.Note{Access: model.AccessAppManagement, Text: "long instructions"})
	h, _ := openApps(t, a)
	if v := h.screen(); !strings.Contains(v, "Spotlight is off") || strings.Contains(v, "long instructions") {
		t.Error(v)
	}
	h.press("P")
	if !strings.Contains(h.screen(), "Removal restricted") || h.m.permissions.row != appManagement {
		t.Fatal(h.screen())
	}
	h.m.deps.CheckFolder = func(string) error { return nil }
	u.Notes = nil
	h.pump(h.press("r"))
	if len(a.screens) != 2 || strings.Contains(h.screen(), "Removal restricted") {
		t.Fatal(h.screen())
	}
	f := dupesFixture()
	f.updates[model.ScreenDupes][3].Notes[0].Access = model.AccessSkipped
	d := openDupes(t, f)
	if !strings.Contains(d.screen(), "1 file couldn't be read.") {
		t.Error("lost count of skipped files")
	}
	d.m.deps.CheckFolder = func(string) error { return nil }
	d.press("d", "P")
	d.pump(d.press("r"))
	if len(f.screens) != 1 || !strings.Contains(d.screen(), "selections kept") {
		t.Fatal(d.screen())
	}
}

func TestPermissionsHomeHintAndNoLateRescan(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	if !strings.Contains(checkFrame(t, h, 80, 20), "P permissions") {
		t.Error("missing Home shortcut")
	}
	f := junkFixture()
	f.updates[model.ScreenJunk][2].Notes[0].Code = model.NoteNoFullDiskAccess
	h = openJunk(t, f)
	h.m.deps.Home = home
	h.m.deps.CheckFolder = func(string) error { return nil }
	pending := h.press("P", "r")
	h.press("esc", "c")
	h.pump(pending)
	if len(f.screens) != 1 || h.m.confirm == nil {
		t.Error("late check changed cleanup preview")
	}
}
