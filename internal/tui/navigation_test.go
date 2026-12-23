package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/KhomerikiK/soap/internal/model"
)

func TestPreviewIncludesTicksOutsideFilter(t *testing.T) {
	h := openJunk(t, junkFixture())
	h.press("/", "t", "r", "i", "v", "y", "enter", "c")
	for _, name := range []string{"trivy", "PhpStorm", "DiagnosticReports"} {
		if !strings.Contains(h.screen(), name) {
			t.Errorf("missing %s from preview", name)
		}
	}
}

func TestPreviewScrollsWithoutChangingQueue(t *testing.T) {
	f := junkFixture()
	u := &f.updates[model.ScreenJunk][0]
	for i := 0; i < 30; i++ {
		item := u.Items[0]
		item.ID = fmt.Sprintf("extra-%02d", i)
		item.Name = item.ID
		item.Size = 1
		u.Items = append(u.Items, item)
	}
	h := openJunk(t, f)
	h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	h.press("c")
	if strings.Contains(h.screen(), "extra-29") {
		t.Fatal("expected another page")
	}
	for range 35 {
		h.press("j")
	}
	if s := h.screen(); !strings.Contains(s, "extra-29") || !strings.Contains(s, "25–33 of 33") {
		t.Fatal(s)
	}
	for range 35 {
		h.press("up")
	}
	if !strings.Contains(h.screen(), "PhpStorm") {
		t.Fatal("cannot return to top")
	}
	h.pump(h.press("y"))
	if len(f.cleaned) != 1 || len(f.cleaned[0]) != 33 {
		t.Fatal("queue changed")
	}
}

func TestRequireExplicitVisibleConfirmation(t *testing.T) {
	for _, key := range []string{"enter", "small width", "small height"} {
		t.Run(key, func(t *testing.T) {
			h := openJunk(t, junkFixture())
			h.press("c")
			input := "y"
			switch key {
			case "small width":
				h.send(tea.WindowSizeMsg{Width: 79, Height: 20})
			case "small height":
				h.send(tea.WindowSizeMsg{Width: 80, Height: 19})
			default:
				input = "enter"
			}
			if h.press(input) != nil {
				t.Fatal("started hidden or implicit clean")
			}
			h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
			if !strings.Contains(h.screen(), "Delete 3") {
				t.Fatal("lost confirmation")
			}
			h.press("esc")
			if !strings.Contains(h.screen(), "Cancelled") {
				t.Fatal("cannot cancel")
			}
		})
	}
}

func TestDelayedPromptsWaitForPreview(t *testing.T) {
	h := openJunk(t, junkFixture())
	h.press("c")
	h.send(stillRunningMsg{label: "server"})
	h.send(automationDeniedMsg{label: "editor"})
	for _, want := range []string{"Delete 3", "server", "editor", "App caches"} {
		if !strings.Contains(h.screen(), want) {
			t.Fatalf("expected %s: %s", want, h.screen())
		}
		h.press("esc")
	}
}

func TestSmallHelpScrolls(t *testing.T) {
	h := openPorts(t, portsSnapshot())
	h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	h.press("H")
	for range 25 {
		h.press("down")
	}
	if s := h.screen(); !strings.Contains(s, "quit soap") || !strings.Contains(s, "esc close") {
		t.Fatal(s)
	}
	for range 25 {
		h.press("k")
	}
	if !strings.Contains(h.screen(), "switch screen") {
		t.Fatal("cannot scroll back")
	}
}

func TestCompactFooter(t *testing.T) {
	for _, tab := range []string{"4", "5", "7", "8"} {
		h := newHarness(t, portsSnapshot())
		h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
		h.press(tab)
		lines := strings.Split(h.screen(), "\n")
		footer := lines[len(lines)-1]
		for _, want := range []string{"q quit", "r rescan", "c ", "h history"} {
			if !strings.Contains(footer, want) {
				t.Errorf("tab %s missing %s in %s", tab, want, footer)
			}
		}
	}
}

func TestDupesKMovesUpWithoutTicking(t *testing.T) {
	h := openDupes(t, dupesFixture())
	h.press("j", "k", "c")
	if h.m.sel[h.m.tab] != 0 || !strings.Contains(h.screen(), "Nothing is selected") {
		t.Fatal(h.screen())
	}
}

func TestFullCleanReportIsReadable(t *testing.T) {
	f := junkFixture()
	f.outcome = func(it model.CleanItem) model.CleanResult {
		return model.CleanResult{Item: it, Result: "failed", Message: strings.Repeat("long error ", 65) + "reason-" + it.Name}
	}
	h := openJunk(t, f)
	h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	h.pump(h.press("c", "y"))
	if !strings.Contains(h.screen(), "v results") {
		t.Error("missing result hint")
	}
	h.press("v")
	for range 40 {
		h.press("j")
	}
	if !strings.Contains(h.screen(), "reason-DiagnosticReports") {
		t.Fatal(h.screen())
	}
	h.press("esc")
	if !strings.Contains(h.screen(), "App caches") {
		t.Fatal("failed to return to list")
	}
}

func TestDelayedHistoryDoesNotHidePreview(t *testing.T) {
	h := openJunk(t, junkFixture())
	load := h.press("h")
	h.press("c")
	h.run(load)
	if s := h.screen(); !strings.Contains(s, "trivy") || !strings.Contains(s, "Delete 3") {
		t.Fatal(s)
	}
}

func TestProcessPromptWaitsForFilterInput(t *testing.T) {
	h := openPorts(t, portsSnapshot())
	h.press("/")
	h.send(stillRunningMsg{label: "server"})
	if cmd := h.press("y"); cmd != nil || !strings.Contains(h.screen(), "/y") {
		t.Fatal("filter input answered a prompt")
	}
	h.press("enter")
	if !strings.Contains(h.screen(), "Force kill it?") {
		t.Fatal(h.screen())
	}
	if h.press("enter") != nil {
		t.Fatal("enter approved a force kill")
	}
}

func TestAllTabsShowQuitAtMinimumWidth(t *testing.T) {
	h := newHarness(t, portsSnapshot())
	h.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	for _, tab := range "012345678" {
		h.press(string(tab))
		if !strings.HasSuffix(h.screen(), "q quit") {
			t.Errorf("tab %c: %s", tab, h.m.keyLine())
		}
	}
}
