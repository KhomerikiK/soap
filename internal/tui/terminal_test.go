package tui

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/KhomerikiK/soap/internal/model"
	"github.com/charmbracelet/colorprofile"
)

func TestTerminalBuildLabelKeepsDiskMetric(t *testing.T) {
	before := buildVersion
	defer func() { buildVersion = before }()
	buildVersion = "v0.0.0-20261106200044-67c775dad642+dirty"
	snap := fullSnapshot()
	snap.DiskFree, snap.DiskTotal = 100*gib, 460*gib
	h := openPorts(t, snap)
	s := checkFrame(t, h, 136, 32)
	if strings.Contains(s, "+dirty") || !strings.Contains(s, "disk 100 GB free") {
		t.Error(strings.Split(s, "\n")[0])
	}
	buildVersion = "v1.2.3"
	if !strings.Contains(h.screen(), "v1.2.3") {
		t.Error("missing release version")
	}
}

func TestTerminalConnectionHeadingsAndRepeatedPeers(t *testing.T) {
	snap := fullSnapshot()
	g := &snap.Groups[0]
	g.Conns = append(g.Conns, g.Conns[0])
	h := newHarness(t, snap)
	h.press("2")
	s := checkFrame(t, h, 136, 32)
	if !strings.Contains(s, "DOWN ↓") || !strings.Contains(s, "UP ") || strings.Contains(s, "↓ ↓") {
		t.Error("ambiguous rate headings")
	}
	if strings.Count(s, "142.250.185.78:443") != 1 || !strings.Contains(s, "×2") {
		t.Error("duplicate endpoint not grouped")
	}
	h.press("s")
	if !strings.Contains(h.screen(), "UP ↓") {
		t.Error("upload sort missing")
	}
}

func TestTerminalScanAnnouncedOnce(t *testing.T) {
	for _, tc := range []struct{ tab, msg string }{{"8", "Looking at your apps…"}, {"7", "Looking for copies…"}, {"4", "Scanning…"}, {"5", "Scanning…"}} {
		h := newHarness(t, fullSnapshot(), junkFixture().deps)
		h.press(tc.tab)
		if s := checkFrame(t, h, 80, 24); strings.Count(s, tc.msg) != 1 || strings.Contains(s, "ITEM ") || strings.Contains(s, "APP ") {
			t.Errorf("duplicate loading state for %s", tc.tab)
		}
	}
}

func TestTerminalLongNotesWrapInTable(t *testing.T) {
	f := junkFixture()
	f.updates[model.ScreenJunk][2].Notes[0].Text = "Trash and iOS backups are hidden: give your terminal Full Disk Access (System Settings › Privacy & Security › Full Disk Access)."
	h := openJunk(t, f)
	for _, w := range []int{80, 136} {
		s := checkFrame(t, h, w, 24)
		if !strings.Contains(s, "Full Disk Access).") || !strings.Contains(s, "App caches") {
			t.Error(s)
		}
	}
}

func TestTerminalShareHasSpaceAfterLabel(t *testing.T) {
	h := openDisk(t, &fakeDisk{}, nil)
	if !strings.Contains(checkFrame(t, h, 136, 32), "Folder share 55.2%") {
		t.Error("folder share runs into value")
	}
}

func TestTerminalLightPaletteAt16Colors(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("SOAP_THEME", "auto")
	h := openPorts(t, fullSnapshot())
	h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	h.send(tea.BackgroundColorMsg{Color: color.White})
	s := h.m.View().Content
	if strings.Contains(s, ";36m") || strings.Contains(s, ";33m") || strings.Contains(s, "38;2;") {
		t.Fatal("low-contrast bright ANSI colors on white")
	}
	if !strings.Contains(s, "44m") {
		t.Fatal("use a dark blue selection background on light terminals")
	}
}

func TestTerminalCategorySummaryAndIndividualPaths(t *testing.T) {
	f := junkFixture()
	item := &f.updates[model.ScreenJunk][0].Items[0]
	item.Paths = []string{home + "/Library/Caches/JetBrains"}
	h := openJunk(t, f)
	s := checkFrame(t, h, 136, 32)
	if !strings.Contains(s, "2 of 3 selected") || strings.Contains(s, "LOCATION") {
		t.Error("category inspector should summarize selection")
	}
	h.press("enter", "j")
	if !strings.Contains(h.screen(), item.Paths[0]) {
		t.Error("individual item should show path")
	}
}

func TestTerminalProjectInspectorShowsDirectory(t *testing.T) {
	f := devFixture()
	item := &f.updates[model.ScreenDev][0].Items[0]
	item.Group = "Projects"
	item.Name = "demo · .venv"
	item.Paths = []string{home + "/Projects/demo/.venv"}
	item.Marker = item.Paths[0] + "/pyvenv.cfg"
	item.Detail = "recreate the virtualenv"
	h := newHarness(t, fullSnapshot(), f.deps)
	h.pump(h.press("5"))
	h.press("enter", "j")
	s := checkFrame(t, h, 160, 32)
	if strings.Contains(s, "pyvenv.cfg") || !strings.Contains(s, "Project     "+home+"/Projects/demo") || !strings.Contains(s, item.Detail) {
		t.Error(s)
	}
}

func TestTerminalSmallSharesRemainProportional(t *testing.T) {
	if got := meter(450, 60<<30, 20); strings.Contains(got, "█") {
		t.Errorf("450 bytes looks like a 3 GB selection: %s", got)
	}
}
