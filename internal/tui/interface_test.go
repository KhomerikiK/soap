package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/KhomerikiK/soap/internal/model"
)

func checkFrame(t *testing.T, h *harness, w, height int) string {
	t.Helper()
	h.send(tea.WindowSizeMsg{Width: w, Height: height})
	s := h.screen()
	lines := strings.Split(s, "\n")
	if len(lines) != height {
		t.Fatalf("got %d lines, want %d\n%s", len(lines), height, s)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > w {
			t.Fatalf("overflow: %s", line)
		}
		if strings.HasPrefix(line, "❯") && ansi.StringWidth(line) != w {
			t.Errorf("short selection: %q", line)
		}
	}
	return s
}

func TestResponsiveDashboardAndLiveTables(t *testing.T) {
	h := newHarness(t, fullSnapshot(), junkFixture().deps)
	h.pump(h.press("4"))
	for _, w := range []int{80, 84, 120, 160} {
		for _, tc := range []struct {
			tab  string
			want []string
		}{
			{"0", []string{"● Live", "4.2 GB safe to clean", "Needs attention", "System"}},
			{"1", []string{"❯", "DOCKER →", "3000"}},
			{"2", []string{"❯", "ACTIVITY", "█", "820 KB/s"}},
			{"3", []string{"❯", "SHARE", "█", "░", "Memory pressure"}},
			{"4", []string{"❯", "█", "░", "4.2 GB selected"}},
		} {
			h.press(tc.tab)
			s := checkFrame(t, h, w, 20)
			for _, want := range tc.want {
				if !strings.Contains(s, want) {
					t.Errorf("tab %s at %d missing %q", tc.tab, w, want)
				}
			}
		}
	}
	h.press("1", "p")
	if s := checkFrame(t, h, 80, 20); strings.Contains(s, "● Live") || !strings.Contains(s, "paused") {
		t.Fatal(s)
	}
}

func TestCleanupVisuals(t *testing.T) {
	fc := junkFixture()
	fc.updates[model.ScreenDev][0].Items = []model.CleanItem{{ID: "dev/build", Group: "Simulators", Screen: model.ScreenDev, Name: "build", Size: gib}}
	h := newHarness(t, fullSnapshot(), fc.deps)
	h.pump(h.press("5"))
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "█") {
		t.Error("dev category lacks a meter")
	}
	h = openDisk(t, &fakeDisk{}, nil)
	h.pump(h.press("enter"))
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "~ › Projects") || !strings.Contains(s, "░") {
		t.Error("missing breadcrumb or share track")
	}
	h = openDupes(t, dupesFixture())
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "[KEEP]") || !strings.Contains(s, "╰") {
		t.Error("missing keep badge or group guide")
	}
	fc = appsFixture()
	old := appItem("apps/studio", "Studio", "not opened in 65 days", 2*gib, t0)
	old.UnusedDays = 30
	scan := &fc.updates[model.ScreenApps][0]
	scan.Items = append(scan.Items, old)
	h, _ = openApps(t, fc)
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "Unused · 65 days") || !strings.Contains(s, "Quit Docker first") || !strings.Contains(s, "SIZE") {
		t.Fatal(s)
	}
}

func TestScanProgressAnimates(t *testing.T) {
	h := newHarness(t, portsSnapshot(), junkFixture().deps)
	h.press("4")
	cs := h.m.checks[model.ScreenJunk]
	cs.done, cs.total = 1, 3
	first := h.screen()
	h.send(spinMsg{})
	if !strings.Contains(first, "⠋") || !strings.Contains(first, "█") || !strings.Contains(h.screen(), "⠙") || !h.m.home.spinning {
		t.Fatal(first)
	}
}

func TestConfirmationPanelKeepsConsequencesAndControlsVisible(t *testing.T) {
	h := openJunk(t, junkFixture())
	h.press("c")
	for _, w := range []int{80, 132} {
		s := checkFrame(t, h, w, 20)
		for _, want := range []string{"╭─ Confirm clean-up", "Delete 3 for good?", "[y] yes", "[n] no", "DiagnosticReports", "METHOD"} {
			if !strings.Contains(s, want) {
				t.Errorf("missing %q at %d", want, w)
			}
		}
	}
	h.press("n", "1", "j", "j", "x")
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "╭─ Confirm action") || !strings.Contains(s, "sudo will ask for your password.") {
		t.Fatal(s)
	}
}

func TestDiskAndDupesPreviewUseActionColumns(t *testing.T) {
	for _, h := range []*harness{openDisk(t, &fakeDisk{}, nil), openDupes(t, dupesFixture())} {
		h.press("space", "c")
		if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "METHOD") || !strings.Contains(s, "to the Trash") {
			t.Error(s)
		}
	}
}

func TestLongBreadcrumbKeepsCurrentFolder(t *testing.T) {
	h := openDisk(t, &fakeDisk{}, nil)
	h.m.disk.dir = home + strings.Repeat("/workspace", 12) + "/Current"
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "› Current") {
		t.Fatal(s)
	}
}

func TestLongConfirmationCannotHideControls(t *testing.T) {
	h := openPorts(t, fullSnapshot())
	h.m.askContainer(strings.Repeat("a", 1600), 3000, true)
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "[n] no") {
		t.Fatal("missing cancel key")
	}
	if h.press("y") != nil {
		t.Fatal("accepted a truncated prompt")
	}
}

func TestScanStatesOnOtherCleanupTabs(t *testing.T) {
	for _, tab := range []string{"7", "8"} {
		h := newHarness(t, fullSnapshot(), junkFixture().deps)
		h.press(tab)
		if !strings.Contains(h.screen(), "⠋") {
			t.Errorf("missing spinner on %s", tab)
		}
	}
}

func TestMeterProportions(t *testing.T) {
	for _, tc := range []struct {
		size, total float64
		want        string
	}{{1, 4, "█░░░"}, {3, 4, "███░"}, {0, 4, "░░░░"}, {7, 4, "████"}} {
		if got := meter(tc.size, tc.total, 4); got != tc.want {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
}

func TestNarrowScreenSummaries(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	h.press("3")
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "grouped by app") {
		t.Error("missing memory grouping")
	}
	h.press("/")
	if !strings.Contains(h.screen(), "enter apply") {
		t.Error("no filter keys")
	}
	h = openDupes(t, dupesFixture())
	if !strings.Contains(checkFrame(t, h, 80, 20), "3 × 4.0 GB · recoverable up to 8.0 GB") {
		t.Error("missing per-set total")
	}
}

func TestScanningAndCleaningProgress(t *testing.T) {
	h := openJunk(t, junkFixture())
	h.press("c")
	h.run(h.press("y"))
	if s := checkFrame(t, h, 80, 20); !strings.Contains(s, "0/3") || !strings.Contains(s, "░") {
		t.Fatal(s)
	}
	h.press("esc")
}

func TestCompactScreenUsesNeutralBackground(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("SOAP_THEME", "native")
	h := newHarness(t, fullSnapshot())
	for _, tab := range "012345678" {
		h.press(string(tab))
		checkFrame(t, h, 80, 20)
		raw := h.m.View().Content
		if strings.Contains(raw, "\x1b[48;") || strings.Contains(raw, "\x1b[100m") {
			t.Errorf("tab %c forces a background", tab)
		}
		if !strings.Contains(raw, "\x1b[7m") && tab >= '1' && tab <= '3' {
			t.Errorf("tab %c lacks reversed selection", tab)
		}
	}
}
