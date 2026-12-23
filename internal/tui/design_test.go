package tui

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/KhomerikiK/soap/internal/model"
	"github.com/charmbracelet/colorprofile"
)

func TestDashboardCardsAndBrand(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	for _, w := range []int{100, 129, 130, 160, 200} {
		s := checkFrame(t, h, w, 30)
		for _, want := range []string{"◈ soap", "╭─ CPU", "╭─ Memory", "╭─ Storage", "╭─ Network", "Needs attention", "Reclaimable space", "Top memory", "History", "Ports"} {
			if !strings.Contains(s, want) {
				t.Errorf("%d missing %q", w, want)
			}
		}
	}
}

func TestDetailsFollowCurrentRowAndResize(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	for _, tc := range []struct{ tab, text string }{{"1", "48121"}, {"2", "142.250.185.78"}, {"3", "70000"}} {
		h.press(tc.tab)
		if strings.Contains(checkFrame(t, h, 129, 24), "DETAILS") {
			t.Fatal("narrow split")
		}
		for _, w := range []int{130, 160, 200} {
			s := checkFrame(t, h, w, 24)
			if !strings.Contains(s, "DETAILS") || !strings.Contains(s, tc.text) {
				t.Errorf("tab %s at %d missing details", tc.tab, w)
			}
		}
	}
	h.press("j")
	if s := h.screen(); !strings.Contains(s, "PID") || !strings.Contains(s, "500") || strings.Contains(s, "70000") {
		t.Fatal(s)
	}
}

func TestCleanupInspectors(t *testing.T) {
	fc := devFixture()
	for _, f := range []*fakeCleanup{appsFixture(), dupesFixture()} {
		for k, v := range f.updates {
			fc.updates[k] = v
		}
	}
	h := newHarness(t, fullSnapshot(), fc.deps, (&fakeDisk{}).deps)
	for _, tc := range []struct{ tab, text string }{{"4", "App caches"}, {"5", "Simulators"}, {"6", "/Users/me/Projects"}, {"7", "/Users/me/Movies/Trips"}, {"8", "/Applications/Notion.app"}} {
		h.pump(h.press(tc.tab))
		s := checkFrame(t, h, 160, 30)
		if !strings.Contains(s, "DETAILS") || !strings.Contains(s, tc.text) {
			t.Errorf("tab %s missing %s", tc.tab, tc.text)
		}
	}
}

func TestSelectionAndOutcomePanels(t *testing.T) {
	h := openJunk(t, junkFixture())
	h.press("enter")
	for _, w := range []int{80, 120, 130, 160} {
		s := checkFrame(t, h, w, 24)
		for _, want := range []string{"4.2 GB selected", "SAFE", "RUNNING", "├", "3 items"} {
			if !strings.Contains(s, want) {
				t.Errorf("%d missing %s", w, want)
			}
		}
	}
	h.press("c")
	if s := h.screen(); !strings.Contains(s, "cannot be restored") || !strings.Contains(s, "Permanently delete") {
		t.Error(s)
	}
	h.pump(h.press("y"))
	if s := h.screen(); !strings.Contains(s, "Clean-up complete") || !strings.Contains(s, "3 cleaned") || !strings.Contains(s, "0 failed") {
		t.Error(s)
	}
	h.press("esc")
	if strings.Contains(h.screen(), "Clean-up complete") {
		t.Error("result still present")
	}
}

func TestVisualThemes(t *testing.T) {
	for _, tc := range []struct {
		name string
		bg   color.Color
		want string
	}{
		{"dark", color.White, "38;2;103;232;249"}, {"light", color.Black, "38;2;14;116;144"}, {"auto", color.White, "38;2;14;116;144"}, {"auto", color.Black, "38;2;103;232;249"}, {"native", color.White, "36m"}, {"mono", color.Black, ""},
	} {
		t.Setenv("NO_COLOR", "")
		t.Setenv("SOAP_THEME", tc.name)
		h := openPorts(t, fullSnapshot())
		h.send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
		h.send(tea.BackgroundColorMsg{Color: tc.bg})
		raw := h.m.View().Content
		if !strings.Contains(raw, tc.want) || tc.name == "mono" && strings.Contains(raw, "\x1b[") {
			t.Errorf("wrong %s palette", tc.name)
		}
		h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
		if strings.Contains(h.m.View().Content, "38;2;") {
			t.Fatal("truecolor sent to 16 color terminal")
		}
	}
}

func TestTablePositionSortAndKeys(t *testing.T) {
	h := openPorts(t, fullSnapshot())
	h.press("j")
	s := checkFrame(t, h, 120, 24)
	for _, want := range []string{"PORT ↑", "2 / 3", "[q]", "DOCKER"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s", want)
		}
	}
	h.press("s")
	if !strings.Contains(h.screen(), "PROCESS ↑") {
		t.Error("sort indicator didn't move")
	}
}

func TestBadgesReflectSafety(t *testing.T) {
	f := junkFixture()
	items := f.updates[model.ScreenJunk][0].Items
	items[0].Blocked = "protected by macOS"
	items[2].Safe = false
	h := openJunk(t, f)
	h.press("enter")
	for _, want := range []string{"PROTECTED", "RUNNING", "REVIEW"} {
		if !strings.Contains(h.screen(), want) {
			t.Error(want)
		}
	}
}

func TestLiveSamplesAnimateWithoutChangingReadings(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	h.press("3")
	snap := fullSnapshot()
	snap.Memory.Used = 2 * gib
	snap.Net = model.Rate{Rx: 1024}
	cmd := h.send(snapshotMsg{snap: snap})
	if cmd == nil {
		t.Fatal("no animation scheduled")
	}
	before := h.screen()
	if !strings.Contains(before, "used 2.0 GB") {
		t.Fatal("reading delayed")
	}
	for range 15 {
		if cmd == nil {
			break
		}
		cmd = h.run(cmd)
	}
	if cmd != nil || before == h.screen() {
		t.Fatal("meter did not settle")
	}
}

func TestInspectorPagingAndReturn(t *testing.T) {
	f := junkFixture()
	item := &f.updates[model.ScreenJunk][0].Items[0]
	for i := 0; i < 12; i++ {
		item.Paths = append(item.Paths, fmt.Sprintf("/cache/file-%d", i))
	}
	h := openJunk(t, f)
	h.press("enter", "j")
	checkFrame(t, h, 130, 20)
	initial := h.screen()
	if !strings.Contains(initial, "pgup/pgdn") {
		t.Fatal(initial)
	}
	for range 5 {
		h.send(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	if h.screen() == initial {
		t.Fatal("did not advance")
	}
	h.send(tea.KeyPressMsg{Code: tea.KeyPgUp})
	if h.screen() != initial {
		t.Error("page up should return immediately from the last page")
	}
}

func TestDashboardNavigationAtBreakpoints(t *testing.T) {
	h := launch(t, devFixture())
	for _, w := range []int{100, 129, 130, 159, 160, 200} {
		for _, height := range []int{20, 21, 22, 24, 25, 26, 30, 44} {
			checkFrame(t, h, w, height)
			for _, key := range []string{keyTop, keyNetwork, keyPorts, keyHistory} {
				h.m.home.moved = true
				h.m.home.cursor = key
				h.send(redrawMsg{})
				if !strings.Contains(h.screen(), "❯") {
					t.Errorf("cursor hidden on %s at %d×%d", key, w, height)
				}
			}
		}
	}
}

func TestAllFootersAtBreakpoints(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	for _, w := range []int{80, 99, 100, 104, 120, 129, 130, 159, 160} {
		for _, tab := range "012345678" {
			h.press(string(tab))
			s := checkFrame(t, h, w, 20)
			if !strings.HasSuffix(s, "quit") {
				t.Errorf("missing quit on %c at %d", tab, w)
			}
		}
	}
}

func TestNoColorOverridesTheme(t *testing.T) {
	t.Setenv("SOAP_THEME", "dark")
	t.Setenv("NO_COLOR", "1")
	h := openPorts(t, fullSnapshot())
	h.send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	if strings.Contains(h.m.View().Content, "\x1b") {
		t.Fatal("NO_COLOR ignored")
	}
}

func TestSuccessNoticeExpiresButReportRemains(t *testing.T) {
	h := openJunk(t, junkFixture())
	h.pump(h.press("c", "y"))
	for range 3 {
		h.send(tickMsg{})
	}
	if strings.Contains(h.screen(), "Clean-up complete") {
		t.Fatal("notice did not clear")
	}
	h.press("v")
	if !strings.Contains(h.screen(), "Freed 4.2 GB.") {
		t.Fatal("missing report")
	}
}

func TestCleanupSelectionAcrossScreens(t *testing.T) {
	apps, _ := openApps(t, appsFixture())
	for _, h := range []*harness{apps, openDisk(t, &fakeDisk{}, nil), openDupes(t, dupesFixture())} {
		h.press("space")
		s := checkFrame(t, h, 130, 20)
		if !strings.Contains(s, " selected") || !strings.Contains(s, "█") {
			t.Errorf("missing selection meter on %s", h.m.screens[h.m.tab].name())
		}
	}
}

func TestHeaderNeverHidesRowPosition(t *testing.T) {
	h := openDupes(t, dupesFixture())
	h.press("j")
	if !strings.Contains(checkFrame(t, h, 80, 20), "2 / 7") {
		t.Fatal(h.screen())
	}
}

func TestSelectedRowPaletteAndNetworkHistory(t *testing.T) {
	t.Setenv("SOAP_THEME", "dark")
	t.Setenv("NO_COLOR", "")
	h := openPorts(t, fullSnapshot())
	h.send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	if !strings.Contains(h.m.View().Content, "48;2;22;78;99") {
		t.Fatal("missing selection tint")
	}
	h.press("0")
	snap := fullSnapshot()
	snap.Net = model.Rate{Rx: 1024}
	h.send(snapshotMsg{snap: snap})
	if !strings.Contains(checkFrame(t, h, 100, 24), "▁█") {
		t.Fatal("no live network sparkline")
	}
}

func TestMonoTabFocusAndPortBadges(t *testing.T) {
	t.Setenv("SOAP_THEME", "mono")
	snap := fullSnapshot()
	snap.Listeners[2].System = true
	h := openPorts(t, snap)
	s := checkFrame(t, h, 80, 20)
	if !strings.Contains(s, "[1 Ports]") || !strings.Contains(s, "SYSTEM") {
		t.Fatal(s)
	}
}

func TestTrafficMeterInterpolatesAndSettles(t *testing.T) {
	snap := fullSnapshot()
	h := newHarness(t, snap)
	h.press("2")
	next := fullSnapshot()
	next.Groups[0].Rate = model.Rate{}
	cmd := h.send(snapshotMsg{snap: next})
	if cmd == nil || !strings.Contains(h.screen(), "█") || strings.Contains(h.screen(), "820 KB/s") {
		t.Fatal(h.screen())
	}
	for range 12 {
		if cmd == nil {
			break
		}
		cmd = h.run(cmd)
	}
	if strings.Contains(h.screen(), "█") {
		t.Fatal("activity didn't settle")
	}
}
