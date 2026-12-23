package tui

import (
	"strings"
	"testing"

	"github.com/KhomerikiK/soap/internal/model"
)

func TestGuideEveryScreen(t *testing.T) {
	for _, tab := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8"} {
		h := newHarness(t, fullSnapshot())
		h.press(tab, "?")
		for _, want := range []string{"What is this?", "Why is it here?", "Is it safe?", "What happens next?"} {
			if !strings.Contains(checkFrame(t, h, 80, 20), want) {
				t.Errorf("%s missing %s", tab, want)
			}
		}
		h.press("esc", "t")
		if !strings.Contains(checkFrame(t, h, 80, 20), "Technical") {
			t.Errorf("%s mode invisible", tab)
		}
		h.press("t", "H")
		if !strings.Contains(h.screen(), "switch screen") {
			t.Errorf("%s shortcuts unavailable", tab)
		}
	}
}

func TestGuideUnknownVMAndRawName(t *testing.T) {
	s := fullSnapshot()
	const raw = "com.apple.Virtualization.VirtualMachine"
	s.Apps = []model.AppUsage{{Name: raw, Main: model.ProcessID{Name: raw, PID: 77}, PIDs: []int{77}, System: true}}
	h := newHarness(t, s)
	h.press("3")
	if v := checkFrame(t, h, 150, 32); !strings.Contains(v, "Virtual machine") || strings.Contains(v, "Docker") {
		t.Fatal(v)
	}
	h.press("t")
	if !strings.Contains(h.screen(), raw) {
		t.Fatal(h.screen())
	}
}

func TestGuidePortPreview(t *testing.T) {
	h := openPorts(t, portsSnapshot())
	h.press("?")
	if !strings.Contains(h.screen(), "http://localhost:3000") {
		t.Error(h.screen())
	}
	h.press("esc", "x")
	if !strings.Contains(h.screen(), "server") {
		t.Error("missing stop consequence")
	}
}

func TestGuideExpandVerifiedVM(t *testing.T) {
	s := fullSnapshot()
	p := model.Process{ProcessID: model.ProcessID{PID: 77, Name: "com.docker.backend"}, UID: me, Path: "/Applications/Docker.app/Contents/MacOS/com.docker.backend", Memory: 1 << 30}
	vm := model.Process{ProcessID: model.ProcessID{PID: 78, Name: "com.apple.Virtualization.VirtualMachine"}, UID: me, PPID: 77, Memory: 4 << 30, Path: "/System/Library/Virtualization"}
	s.Processes = map[int]model.Process{77: p, 78: vm}
	s.Apps = model.GroupByApp([]model.Process{vm, p}, false)
	h := newHarness(t, s)
	h.press("3")
	if v := checkFrame(t, h, 140, 32); !strings.Contains(v, "Docker Desktop") || !strings.Contains(v, "5.0 GB") {
		t.Fatal(v)
	}
	h.press("enter", "j", "enter")
	if v := h.screen(); !strings.Contains(v, "Linux VM") || !strings.Contains(v, "78") {
		t.Fatal(v)
	}
	h.press("esc", "x")
	if h.m.confirm == nil || !strings.Contains(h.m.confirm.text, "78") {
		t.Fatal("wrong child target")
	}
}

func TestGuideCleanupContext(t *testing.T) {
	h := openJunk(t, junkFixture())
	h.press("enter", "j", "?")
	if !strings.Contains(h.screen(), "caches rebuild") {
		t.Error("cache consequence missing")
	}
	h.press("esc", "t")
	if !strings.Contains(h.screen(), "junk/caches/JetBrains") {
		t.Error("missing technical identifier")
	}
	a := appsFixture()
	a.updates[model.ScreenApps][0].Items[0].AppStore = true
	apps, _ := openApps(t, a)
	if v := checkFrame(t, apps, 150, 32); !strings.Contains(v, "Mac App Store") || !strings.Contains(v, "LEFTOVERS") {
		t.Error("missing app provenance")
	}
	d := openDupes(t, dupesFixture())
	if v := checkFrame(t, d, 150, 32); !strings.Contains(v, "Suggested keeper") || !strings.Contains(v, "original is unknown") {
		t.Error("missing keeper guidance")
	}
}

func TestGuideDevProjects(t *testing.T) {
	f := junkFixture()
	dev := model.ScreenDev
	f.updates[dev] = []model.ScanUpdate{{Screen: dev, Finder: "Projects", Done: 1, Total: 1, Items: []model.CleanItem{
		{ID: "1", Group: "Projects", Screen: dev, Name: "demo · target", Marker: "Cargo.toml", Paths: []string{"/src/demo/target"}, Size: 30},
		{ID: "2", Group: "Projects", Screen: dev, Name: "other · vendor", Marker: "composer.json", Paths: []string{"/src/other/vendor"}, Size: 20},
		{ID: "3", Group: "Projects", Screen: dev, Name: "demo · node_modules", Marker: "package.json", Paths: []string{"/src/demo/node_modules"}, Size: 10},
	}}}
	h := newHarness(t, fullSnapshot(), f.deps)
	h.pump(h.press("5"))
	h.press("enter")
	s := h.screen()
	if !strings.Contains(s, "demo · Rust") || !strings.Contains(s, "demo · Node.js") || strings.Index(s, "demo · Node.js") > strings.Index(s, "other · PHP") {
		t.Fatal(s)
	}
}

func TestGuideTechnicalFiltersAndConsequences(t *testing.T) {
	h := openPorts(t, portsSnapshot())
	h.press("/", "N", "o", "d", "e", ".", "j", "s", "enter", "t")
	if !strings.Contains(h.screen(), "48121") {
		t.Error("technical mode lost friendly filter")
	}
	d := openDisk(t, &fakeDisk{}, nil)
	d.press("/", "P", "e", "r", "s", "o", "n", "a", "l", "enter", "t")
	if !strings.Contains(d.screen(), home+"/Documents") {
		t.Error("lost folder filter")
	}
	c := openJunk(t, junkFixture())
	c.press("c")
	if !strings.Contains(c.screen(), "caches rebuild") {
		t.Error("preview omitted effect")
	}
}

func TestGuideTabsAndKeyHintsFit(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	for _, w := range []int{80, 83, 84, 93, 94, 100, 108, 120, 125, 130, 160} {
		for _, tab := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8"} {
			h.press(tab)
			s := strings.Split(checkFrame(t, h, w, 20), "\n")
			if !strings.Contains(s[1], "8 Apps") || !strings.Contains(s[19], "quit") {
				t.Errorf("%d %s: %s / %s", w, tab, s[1], s[19])
			}
		}
	}
}

func TestGuideVMParentEvidence(t *testing.T) {
	s := fullSnapshot()
	vm := model.Process{ProcessID: model.ProcessID{PID: 83, Name: "com.apple.Virtualization.VirtualMachine", StartTime: t0}, PPID: 82, UID: me}
	parent := model.Process{ProcessID: model.ProcessID{PID: 82, Name: "GuestHost", StartTime: t0}, Path: "/Applications/GuestHost.app/Contents/MacOS/GuestHost", UID: me}
	for _, valid := range []bool{true, false} {
		if !valid {
			parent.UID++
		}
		s.Processes = map[int]model.Process{82: parent, 83: vm}
		s.Apps = model.GroupByApp([]model.Process{vm, parent}, false)
		h := newHarness(t, s)
		h.press("3")
		rows := h.m.visibleRows()
		if (len(rows) == 1) != valid {
			t.Errorf("valid parent %v gave %d rows", valid, len(rows))
		}
	}
}

func TestGuideNetworkRatesAreNeutral(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	h.press("2")
	r := h.m.visibleRows()[0]
	if r.styles[2].Render("rate") == good.Render("rate") {
		t.Error("traffic is not a health indicator")
	}
	h.press("enter", "t")
	if v := h.screen(); !strings.Contains(v, "PID 70396") || !strings.Contains(v, "ESTABLISHED") {
		t.Fatal(v)
	}
}

func TestGuideProtectedProcessAndTrash(t *testing.T) {
	h := newHarness(t, fullSnapshot())
	h.press("3", "j", "j", "?")
	if !strings.Contains(h.screen(), "Protected") {
		t.Error("missing system protection")
	}
	d := openDupes(t, dupesFixture())
	d.press("j", "j", "space", "c")
	if v := d.screen(); strings.Contains(v, "Candidate for removal") || !strings.Contains(v, "Trash") {
		t.Error("preview must reflect actual selection")
	}
}
