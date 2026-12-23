package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/KhomerikiK/soap/internal/engine"
	"github.com/KhomerikiK/soap/internal/model"
)

const (
	minWidth  = 80
	minHeight = 20
	// frameLines is everything around a screen's body: status, tabs, two rules, message, keys.
	frameLines = 6
	// cpuKept is how many CPU samples the frame keeps (2 minutes); the status bar shows cpuShown.
	cpuKept  = 60
	cpuShown = 8
)

// laterScreens are placeholders for the parts not built yet, shown dimmed in the tab line. Every
// planned screen is built; startup items and security checks may come back here later.
var laterScreens []string

// screen is one tab. Screens hold no state; everything they need is on the Model.
type screen interface {
	name() string
	columns(width int) []column
	sortModes() []string
	hints() []hint
	problem(m *Model) string    // a source error that replaces the table; "" when fine
	preamble(m *Model) []string // lines above the column titles
	rows(m *Model) []row
	empty(m *Model) string // shown when there are no rows
	key(m *Model, key string, r *row) (tea.Cmd, bool)
}

// shower is a screen that reacts to being opened.
type shower interface {
	onShow(m *Model) tea.Cmd
}

// drawer is a screen that draws its whole body, as Home draws its box. The frame leaves out its
// two rules for it, so the body is height − 4 lines.
type drawer interface {
	draw(m *Model, width, height int) []string
}

type hint struct{ key, desc string }

type overlayKind int

const (
	noOverlay overlayKind = iota
	helpOverlay
	guideOverlay
	permissionOverlay
	resultsOverlay
)

type confirmation struct {
	text    string // the action and its consequences
	detail  string // secondary context in the confirmation panel
	danger  bool
	preview bool    // allow navigation through the cleanup queue
	yes     tea.Cmd // what runs on y
	// working is shown on the message line while yes runs, so slow actions don't look frozen.
	working string
	// cancel, when set, runs when the answer is no.
	cancel func(m *Model)
}

// Model is the root Bubble Tea model: the frame around the screens.
type Model struct {
	permissions  permissionState
	technical    bool
	guide        []string
	detailOffset int
	theme        theme
	motion       motion
	deps         Deps
	screens      []screen
	tab          int
	width        int
	height       int

	snap    engine.Snapshot
	have    bool
	opt     engine.Options
	paused  bool
	cpuHist []float64

	collecting bool // a collect is running; only one is ever in flight
	again      bool // a refresh was asked for while one was running

	sel          []int // selected row per screen
	sortIdx      []int // sort mode per screen
	filter       string
	editing      bool // typing a filter
	overlay      overlayKind
	offset       int
	lastReport   string
	successTicks int
	outcome      string
	expanded     map[string]bool // Connections groups that are open

	msg         string
	msgStyle    lipgloss.Style
	confirm     *confirmation
	pending     []*confirmation
	dbHintShown bool

	checks map[model.Screen]*checkState // every clean-up screen: Junk, Dev, Disk, Dupes and Apps
	disk   *diskState
	home   *homeState
}

// New builds the TUI.
func New(deps Deps) Model {
	if deps.Interval == 0 {
		deps.Interval = 2 * time.Second
	}
	// In the order of model.TabHome to model.TabApps: key 0 opens Home.
	screens := []screen{homeScreen{}, portsScreen{}, connsScreen{}, memoryScreen{}, junkScreen, devScreen, diskScreen{}, dupesScreen{}, appsScreen{}}
	return Model{
		theme:      terminalTheme(),
		deps:       deps,
		screens:    screens,
		sel:        make([]int, len(screens)),
		sortIdx:    make([]int, len(screens)),
		expanded:   map[string]bool{},
		collecting: true, // Init starts the first collect
		checks: map[model.Screen]*checkState{
			model.ScreenJunk: newCheckState(), model.ScreenDev: newCheckState(), model.ScreenDisk: newCheckState(),
			model.ScreenDupes: newCheckState(), model.ScreenApps: newCheckState(),
		},
		disk: &diskState{},
		home: &homeState{},
	}
}

type (
	tickMsg     struct{}
	snapshotMsg struct{ snap engine.Snapshot }
	redrawMsg   struct{}
	resultMsg   struct {
		quitAccepted string
		text         string
		err          bool // shown as an error
		warn         bool // shown as a warning
		quiet        bool // shown faint, for results that aren't good or bad news
	}
)

// Redraw returns a message that makes the TUI draw again, for background lookups that finish
// between refreshes.
func Redraw() tea.Msg { return redrawMsg{} }

// Init starts the first read, the refresh timer, the Junk, Dev and Apps scans and reading the
// history. Scans keep their state in pointers, so starting them here on a copy of the Model sticks.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.collect(), m.tick(), m.startLightScans(), m.readHistory(), m.theme.probe())
}

func (m Model) tick() tea.Cmd {
	return tea.Tick(m.deps.Interval, func(time.Time) tea.Msg { return tickMsg{} })
}

// collect reads a snapshot in the background with the current options. Use refresh instead,
// except in Init.
func (m Model) collect() tea.Cmd {
	collect, opt := m.deps.Collect, m.opt
	return func() tea.Msg { return snapshotMsg{snap: collect(context.Background(), opt)} }
}

// refresh starts a collect unless one is already running; then it runs once more when that one
// finishes. Only one collect is ever in flight, so a slow source can't pile up collects and
// snapshots can't arrive out of order.
func (m *Model) refresh() tea.Cmd {
	if m.collecting {
		m.again = true
		return nil
	}
	m.collecting = true
	return m.collect()
}

// Update handles one message. While Home is open it then builds what Home shows, so its numbers
// follow the data as it arrives and View only draws.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	nm := next.(Model)
	// Follow-up questions must wait until the user finishes the current interaction.
	if nm.confirm == nil && !nm.editing && nm.overlay == noOverlay && len(nm.pending) > 0 {
		nm.confirm, nm.pending = nm.pending[0], nm.pending[1:]
	}
	if nm.tab == model.TabHome {
		nm.refreshHome()
	}
	cmd = tea.Batch(cmd, nm.spin())
	return nm, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case permissionCheckMsg:
		return m.finishPermissionCheck(msg)
	case privacyOpenedMsg:
		m.permissions.opening = false
		m.permissions.feedback = msg.text
		return m, nil
	case tea.BackgroundColorMsg, tea.ColorProfileMsg:
		m.theme.update(msg)
	case meterFrame:
		if msg.generation == m.motion.generation && m.motion.remaining > 0 {
			m.motion.remaining--
			return m, m.motion.next()
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tickMsg:
		if m.successTicks > 0 {
			m.successTicks--
			if m.successTicks == 0 && m.msg == m.lastReport {
				m.msg = ""
			}
		}
		if m.paused {
			return m, m.tick()
		}
		cmd := m.refresh()
		return m, tea.Batch(cmd, m.tick())
	case snapshotMsg:
		m.collecting = false
		m.sample(msg.snap)
		m.snap, m.have = msg.snap, true
		m.cpuHist = append(m.cpuHist, msg.snap.CPU)
		if len(m.cpuHist) > cpuKept {
			m.cpuHist = m.cpuHist[len(m.cpuHist)-cpuKept:]
		}
		m.clampSelection()
		if m.again {
			m.again = false
			cmd := m.refresh()
			return m, tea.Batch(cmd, m.motion.next())
		}
		return m, m.motion.next()
	case resultMsg:
		if msg.quitAccepted != "" && msg.quitAccepted == m.permissions.automation {
			m.permissions.automation = ""
		}
		switch {
		case msg.err:
			m.setMsg(msg.text, danger)
		case msg.warn:
			m.setMsg(msg.text, warn)
		case msg.quiet:
			m.setMsg(msg.text, faint)
		default:
			m.setMsg(msg.text, good)
		}
		cmd := m.refresh()
		return m, cmd
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	case spinMsg:
		m.home.spinning = false
		m.home.frame++
	default:
		if next, cmd, ok := m.handleChecklist(msg); ok {
			return next, cmd
		}
		return m.handleFlow(msg)
	}
	return m, nil
}

func (m Model) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	switch {
	case key == "ctrl+c":
		m.stopBackground()
		return m, tea.Quit
	case m.overlay == permissionOverlay:
		return m.permissionKey(key)
	case m.overlay != noOverlay:
		switch key {
		case "H":
			m.overlay, m.offset = helpOverlay, 0
		case "pgdown":
			m.offset = min(m.offset+max(1, m.height-frameLines-1), m.maxOffset())
		case "pgup":
			m.offset = max(0, m.offset-max(1, m.height-frameLines-1))
		case "down", "j":
			m.offset = min(m.offset+1, m.maxOffset())
		case "up", "k":
			m.offset = max(0, min(m.offset, m.maxOffset())-1)
		default:
			m.overlay = noOverlay
		}
		return m, nil
	case m.confirm != nil:
		if m.confirm.preview {
			switch key {
			case "down", "j":
				m.move(1)
			case "up", "k":
				m.move(-1)
			}
		}
		return m.answer(key)
	case m.editing:
		m.editFilter(k)
		return m, nil
	}
	if key == "esc" && m.showOutcome() {
		m.msg = ""
		return m, nil
	}
	switch key {
	case "pgdown":
		m.pageDetails(1)
		return m, nil
	case "pgup":
		m.pageDetails(-1)
		return m, nil
	default:
		m.detailOffset = 0
	}
	if o, ok := m.screens[m.tab].(keyOwner); ok && o.ownsKey(&m, key) {
		return m.screenKey(key)
	}
	switch key {
	case "q":
		for _, cs := range m.checks {
			if cs.mode == modeCleaning {
				m.setMsg("A clean-up is running. Press esc to stop it after the current item.", warn)
				return m, nil
			}
		}
		m.stopBackground()
		return m, tea.Quit
	case "j", "down":
		m.move(1)
	case "k", "up":
		m.move(-1)
	case "/":
		m.editing, m.filter = true, ""
		m.resetSelection()
	case "esc":
		if e, ok := m.screens[m.tab].(escaper); ok && e.esc(&m) {
			return m, nil
		}
		m.filter = ""
		m.resetSelection()
	case "s":
		modes := m.screens[m.tab].sortModes()
		m.sortIdx[m.tab] = (m.sortIdx[m.tab] + 1) % len(modes)
	case "p":
		if _, ok := m.screens[m.tab].(cleanupScreen); ok {
			return m, nil // pausing is for the live screens
		}
		m.paused = !m.paused
		if !m.paused {
			m.msg = ""
			cmd := m.refresh()
			return m, cmd
		}
		m.setMsg("Paused. Press p to resume.", warn)
	case "P":
		m.openPermissions()
	case "?":
		m.openGuide()
	case "t":
		m.technical = !m.technical
	case "H":
		m.overlay, m.offset = helpOverlay, 0
	case "v":
		if m.lastReport != "" {
			m.overlay, m.offset = resultsOverlay, 0
		} else {
			m.setMsg("No clean-up results yet.", faint)
		}
	default:
		if len(key) == 1 && key[0] >= '0' && int(key[0]-'0') < len(m.screens) {
			cmd := m.switchTab(int(key[0] - '0'))
			return m, cmd
		}
		return m.screenKey(key)
	}
	return m, nil
}

// keyOwner is a screen that takes a key the frame would otherwise use, such as j on Home.
type keyOwner interface {
	ownsKey(m *Model, key string) bool
}

// screenKey passes a key to the current screen, with the selected row.
func (m Model) screenKey(key string) (tea.Model, tea.Cmd) {
	rows := m.visibleRows()
	var r *row
	if i := m.sel[m.tab]; i < len(rows) {
		r = &rows[i]
	}
	cmd, _ := m.screens[m.tab].key(&m, key, r)
	return m, cmd
}

// stopBackground stops the jobs that keep running on other tabs, when soap quits.
func (m *Model) stopBackground() {
	if m.disk.cancel != nil {
		m.disk.cancel()
	}
	for _, cs := range m.checks { // a scan nobody reads would hold scan.Run's lock; cancelling ends it
		if cs.cancel != nil {
			cs.cancel()
		}
	}
}

// switchTab opens tab i. Scans keep running on the tab you leave, as the Disk walk does.
func (m *Model) switchTab(i int) tea.Cmd {
	m.tab = i
	m.msg = ""
	m.filter, m.editing = "", false
	if s, ok := m.screens[i].(shower); ok {
		return s.onShow(m)
	}
	return nil
}

func (m Model) answer(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y":
		if !m.fitsWindow() || !m.have {
			return m, nil
		}
		if _, ok := m.confirmationPanel(); !ok {
			return m, nil
		}
		cmd := m.confirm.yes
		working := m.confirm.working
		m.confirm = nil
		m.msg = ""
		if working != "" {
			m.setMsg(working, faint)
		}
		return m, cmd
	case "n", "esc":
		cancel := m.confirm.cancel
		m.confirm = nil
		m.setMsg("Cancelled.", faint)
		if cancel != nil {
			cancel(&m)
		}
	}
	return m, nil
}

func (m *Model) editFilter(k tea.KeyPressMsg) {
	switch k.String() {
	case "esc":
		m.filter, m.editing = "", false
	case "enter":
		m.editing = false
	case "backspace":
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	default:
		m.filter += k.Text
	}
	m.resetSelection()
}

func (m *Model) setMsg(text string, style lipgloss.Style) { m.msg, m.msgStyle = oneLine(text), style }

// oneLine collapses all whitespace, including newlines from command output, so a message always
// stays on its own line.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (m *Model) move(delta int) {
	rows := m.visibleRows()
	m.sel[m.tab] = max(0, min(m.sel[m.tab]+delta, len(rows)-1))
	if _, ok := m.screens[m.tab].(diskScreen); ok {
		m.disk.selPath = m.selectedDiskPath(rows)
	}
}

func (m *Model) resetSelection() {
	m.sel[m.tab] = 0
	if _, ok := m.screens[m.tab].(diskScreen); ok {
		m.disk.selPath = ""
	}
}

func (m *Model) clampSelection() {
	n := len(m.visibleRows())
	m.sel[m.tab] = max(0, min(m.sel[m.tab], n-1))
}

// visibleRows is the current screen's rows after the filter. On Disk it re-anchors the selection
// (it changes m.sel and selPath); that's safe from the draw because disk is a pointer and sel a slice.
func (m *Model) visibleRows() []row {
	rows := m.screens[m.tab].rows(m)
	if m.filter != "" {
		f := strings.ToLower(m.filter)
		var out []row
		for _, r := range rows {
			if strings.Contains(strings.ToLower(r.search()), f) {
				out = append(out, r)
			}
		}
		rows = out
	}
	if _, ok := m.screens[m.tab].(diskScreen); ok {
		m.anchorSelection(rows)
	}
	return rows
}

// View draws the frame and the current screen.
func (m Model) View() tea.View {
	v := tea.NewView(m.theme.paint(m.render()))
	v.AltScreen = true
	v.WindowTitle = "soap"
	return v
}

func (m Model) fitsWindow() bool {
	return m.width >= minWidth && m.height >= minHeight
}

func (m Model) render() string {
	if !m.fitsWindow() {
		return fmt.Sprintf("Make the window at least %d×%d. It's %d×%d now.", minWidth, minHeight, m.width, m.height)
	}
	lines := []string{m.statusLine(), m.tabLine()}
	rule := faint.Render(strings.Repeat("─", m.width))
	footer := []string{rule, m.messageLine(), m.keyLine()}
	if m.confirm != nil {
		footer, _ = m.confirmationPanel()
	} else if m.showOutcome() {
		footer = []string{rule, " " + m.msgStyle.Bold(true).Render(m.outcome), m.messageLine(), m.keyLine()}
	}
	if d, ok := m.screens[m.tab].(drawer); ok && m.have && m.overlay == noOverlay {
		if m.confirm == nil {
			footer = footer[1:]
		}
		h := m.height - len(lines) - len(footer)
		lines = append(lines, padLines(d.draw(&m, m.width, h), h)...)
	} else {
		lines = append(lines, rule)
		lines = append(lines, m.body(m.height-len(lines)-len(footer))...)
	}
	lines = append(lines, footer...)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.width, "")
	}
	return strings.Join(lines, "\n")
}

func (m Model) body(h int) []string {
	var lines []string
	switch {
	case m.overlay != noOverlay:
		lines = m.overlayLines()
		lines = lines[min(m.offset, max(0, len(lines)-h)):]
	case !m.have:
		lines = []string{" Reading system data…"}
	default:
		lines = m.screenLines(h)
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return lines[:h]
}

func (m Model) screenLines(h int) []string {
	s := m.screens[m.tab]
	if p := s.problem(&m); p != "" {
		return []string{" " + danger.Render(oneLine(p)), faint.Render(fmt.Sprintf(" macOS %s. The other screens keep working.", m.deps.MacOS))}
	}
	panel := m.panelWidth()
	m.width -= panel
	lines := s.preamble(&m)
	rows := m.visibleRows()
	cols := s.columns(m.width)
	showSort := true
	if cleanup, ok := s.(cleanupScreen); ok {
		switch m.checks[cleanup.cleanupID()].mode {
		case modeList:
			id := cleanup.cleanupID()
			cs := m.checks[id]
			if cs.scanning && len(rows) == 0 && m.filter == "" {
				return lines
			}
			if id == model.ScreenJunk || id == model.ScreenDev || len(cs.ticked) > 0 {
				if summary := m.selectionSummary(cs, id); summary != "" {
					lines = append(lines, summary)
				}
			}
		case modePreview, modeCleaning:
			showSort = false
			if cs := m.checks[cleanup.cleanupID()]; cs.mode == modePreview && len(cs.queue) > 0 {
				current := cs.queue[min(m.sel[m.tab], len(cs.queue)-1)]
				effect := cleanupEffect(current)
				if current.Set != "" {
					effect = "Selected copy moves to the Trash. At least one copy must stay."
				}
				lines = append(lines, notice(effect, m.width, warn)...)
			}
			cols = []column{{"ITEM", 0}, {"SIZE", 11}, {"METHOD", min(36, m.width/3)}}
		case modeHistory:
			showSort = false
			cols = []column{{"WHEN / ITEM", 0}, {"SIZE", 11}, {"STATUS", min(36, m.width/3)}}
		}
	}
	if showSort && len(lines) > 0 {
		info := m.sortFilterInfo()
		if ansi.StringWidth(lines[0]+info) <= m.width-12 {
			lines[0] += faint.Render(info)
		} else {
			lines = append(lines, faint.Render(" "+strings.TrimSpace(info)))
		}
	}
	// Reserve space for the header and selectable rows even if several
	// finders return long diagnostics at once.
	if len(lines) > h-4 {
		lines = append(lines[:h-5], faint.Render(fmt.Sprintf(" … %d more lines · enlarge the window", len(lines)-h+5)))
	}
	ws := widths(cols, m.width-1)
	titles := make([]string, len(cols))
	for i, c := range cols {
		titles[i] = c.title
	}
	if showSort {
		if idx, arrow := m.sortColumn(); idx >= 0 {
			label := titles[idx] + " " + arrow
			if ansi.StringWidth(label) > ws[idx] {
				label = ansi.Truncate(titles[idx], ws[idx]-1, "") + arrow
			}
			titles[idx] = label
		}
	}
	lines = append(lines, faint.Bold(true).Render(renderCells(titles, nil, cols, ws, false)))
	if len(rows) == 0 {
		empty := s.empty(&m)
		if m.filter != "" {
			empty = fmt.Sprintf("No rows match “%s”.", m.filter)
		}
		return append(lines, faint.Render(" "+empty))
	}
	room := max(h-len(lines), 1)
	sel := min(m.sel[m.tab], len(rows)-1)
	start := max(0, sel-room+1)
	if m.confirm != nil && m.confirm.preview {
		lines[0] += faint.Render(fmt.Sprintf("   %d–%d of %d", start+1, min(start+room, len(rows)), len(rows)))
	}
	if showSort {
		pos := fmt.Sprintf("%d / %d", sel+1, len(rows))
		if gap := m.width - ansi.StringWidth(lines[0]) - len(pos) - 1; gap >= 2 {
			lines[0] += strings.Repeat(" ", gap) + faint.Render(pos)
		} else {
			lines[0] = fit(lines[0], m.width-len(pos)-2) + " " + faint.Render(pos)
		}
	}
	for i := start; i < len(rows) && i < start+room; i++ {
		lines = append(lines, rows[i].render(cols, ws, i == sel, m.width))
	}
	if panel > 0 {
		lines = padLines(lines, h)
		details := m.inspector(rows[sel].item, panel-4, h)
		for i := range lines {
			lines[i] = fit(lines[i], m.width) + faint.Render(" │ ") + fit(details[i], panel-4) + " "
		}
	}
	return lines
}

func (m Model) sortFilterInfo() string {
	modes := m.screens[m.tab].sortModes()
	info := "   sort: " + modes[m.sortIdx[m.tab]]
	if m.filter != "" {
		info += "   filter: " + m.filter
	}
	return info
}

func (m Model) statusLine() string {
	sep := faint.Render(" │ ")
	parts := []string{accent.Bold(true).Render(" ◈ soap")}
	if m.have && (m.tab != model.TabHome || m.width < 100 || m.overlay != noOverlay) {
		s := m.snap
		parts = append(parts, fmt.Sprintf("CPU %s %3.0f%%", accent.Render(sparkline(m.cpuHist[max(0, len(m.cpuHist)-cpuShown):])), s.CPU))
		if s.MemoryErr == nil {
			parts = append(parts, fmt.Sprintf("mem %s/%s %s", model.HumanBytes(s.Memory.Used), model.HumanBytes(s.Memory.Total),
				pressureStyle(s.Memory.Pressure).Render(s.Memory.Pressure.String())))
		}
		parts = append(parts, fmt.Sprintf("↓ %s  ↑ %s", model.HumanRate(s.Net.Rx), model.HumanRate(s.Net.Tx)))
		if s.DiskTotal > 0 {
			style := good
			if s.DiskFree < 60<<30 {
				style = warn
			}
			parts = append(parts, "disk "+style.Render(model.HumanBytes(s.DiskFree)+" free"))
		}
	}
	if d := m.disk; d.walking && d.tree != nil {
		parts = append(parts, faint.Render("walking "+model.HumanCount(d.tree.Progress().Files)+" files"))
	}
	if m.checks[model.ScreenDupes].scanning {
		parts = append(parts, faint.Render("finding copies"))
	}
	if m.tab == model.TabHome && m.width >= 100 {
		parts = append(parts, faint.Render("System overview"))
	}
	state := good.Bold(true).Render("● Live") + " " + faint.Render(m.deps.Interval.String())
	if m.paused {
		state = warn.Bold(true).Render("Ⅱ paused")
	}
	if m.overlay == noOverlay && m.accessIssues().limited() {
		state = warn.Bold(true).Render("Limited access · [P] Permissions") + "  " + state
	}
	if m.technical {
		state = accent.Bold(true).Render("Technical") + "  " + state
	}
	if buildVersion != "" && ansi.StringWidth(buildVersion) <= 16 && m.width >= 100 && ansi.StringWidth(state)+45 < m.width {
		state += "   " + faint.Render(buildVersion)
	}
	// Drop entire low-priority fields before the refresh indicator gets clipped.
	avail := m.width - ansi.StringWidth(state) - 1
	for len(parts) > 1 && ansi.StringWidth(strings.Join(parts, sep)) > avail-2 {
		parts = parts[:len(parts)-1]
	}
	return fit(strings.Join(parts, sep), avail) + state
}

func (m Model) tabLine() string {
	var b strings.Builder
	b.WriteString(" ")
	for i, s := range m.screens {
		name := s.name()
		if m.width < 94 {
			switch i {
			case model.TabDev:
				name = "Dev"
			case model.TabDupes:
				name = "Dupes"
			case model.TabConnections:
				if m.width < 84 {
					name = "Net"
				}
			}
		}
		if i > 0 && m.width >= 100 {
			b.WriteString(strings.Repeat(" ", min(4, (m.width-93)/8)))
		}
		label := fmt.Sprintf(" %d %s ", i, name)
		if i == m.tab {
			if m.theme.mode == "mono" {
				label = "[" + strings.TrimSpace(label) + "]"
			}
			b.WriteString(activeTab.Render(label))
		} else {
			b.WriteString(faint.Render(fmt.Sprintf(" %d ", i)) + name + " ")
		}
	}
	for i, n := range laterScreens {
		b.WriteString(faint.Render(fmt.Sprintf(" %d %s ", len(m.screens)+i, n)))
	}
	return b.String()
}

func (m Model) messageLine() string {
	switch {
	case m.overlay != noOverlay:
		return ""
	case m.editing:
		return " /" + m.filter + "▏"
	case m.msg == m.lastReport && ansi.StringWidth(m.msg)+1 > m.width:
		prefix := " " + accent.Render("v results") + "  "
		return prefix + m.msgStyle.Render(ansi.Truncate(m.msg, m.width-ansi.StringWidth(prefix), "…"))
	}
	if m.msg == "" && m.tab != model.TabHome {
		return faint.Render(" ? explain    t friendly / technical    P permissions    H keys")
	}
	if m.msg == "" && m.tab == model.TabHome && m.have {
		var safe uint64
		for _, line := range m.home.view.free {
			safe += line.Safe
		}
		if safe > 0 {
			return " " + good.Bold(true).Render(model.HumanBytes(safe)+" safe to clean") + faint.Render("  ·  Cleanup + Developer  ·  Enter review  t technical")
		}
	}
	return " " + m.msgStyle.Render(m.msg)
}

func (m Model) showOutcome() bool {
	return m.outcome != "" && m.msg == m.lastReport && m.overlay == noOverlay && !m.editing && m.confirm == nil
}

func (m Model) keyLine() string {
	if m.overlay == permissionOverlay {
		return " j/k move   enter open Settings   r recheck   esc back"
	}
	if m.overlay != noOverlay {
		return " j/k scroll   pgup/pgdn page   H keys   esc close"
	}
	if m.editing {
		return " " + accent.Render("enter") + " apply   " + accent.Render("esc") + " clear   " + accent.Render("⌫") + " delete character"
	}
	var parts []string
	hints := m.screens[m.tab].hints()
	if mh, ok := m.screens[m.tab].(modalHints); ok {
		hints = mh.hintsFor(&m)
	}
	if m.showOutcome() {
		hints = []hint{{"v", "results"}, {"esc", "dismiss"}, {"q", "quit"}}
		if _, ok := m.screens[m.tab].(cleanupScreen); ok {
			hints = append([]hint{{"h", "history"}}, hints...)
		}
	}
	for _, h := range hints {
		key := h.key
		if m.width >= 100 {
			key = "[" + key + "]"
		}
		parts = append(parts, accent.Bold(true).Render(key)+" "+faint.Render(h.desc))
	}
	if len(parts) > 1 && hints[len(hints)-1].key == "q" {
		right := parts[len(parts)-1]
		for _, sep := range []string{"   ", "  ", " "} {
			left := " " + strings.Join(parts[:len(parts)-1], sep)
			if gap := m.width - ansi.StringWidth(left+right); gap >= 1 {
				return left + strings.Repeat(" ", gap) + right
			}
		}
	}
	for _, sep := range []string{"   ", "  "} {
		line := " " + strings.Join(parts, sep)
		if ansi.StringWidth(line) <= m.width {
			return line
		}
	}
	return " " + strings.Join(parts, " ")
}

func (m Model) overlayLines() []string {
	if m.overlay == permissionOverlay {
		return m.permissionLines()
	}
	if m.overlay == resultsOverlay {
		return append([]string{" " + accent.Render("Last clean-up"), ""}, strings.Split(ansi.Wrap(m.lastReport, max(1, m.width), ""), "\n")...)
	}
	if m.overlay == guideOverlay {
		return m.guideLines()
	}
	return helpLines()
}

func (m Model) maxOffset() int {
	return max(0, len(m.overlayLines())-max(1, m.height-frameLines))
}

func helpLines() []string {
	keys := []hint{
		{"0-8", "switch screen"}, {"r", "scan again, on Home scan Cleanup, Developer and Apps again"},
		{"?", "explain the selected item and its consequences"}, {"P", "permissions and access checks"},
		{"t", "toggle friendly and technical views"},
		{"pgup/pgdn", "scroll details in wide windows"},
		{"j/k ↓/↑", "move"},
		{"/", "filter rows (esc clears)"},
		{"s", "change the sort"},
		{"p", "pause or resume refresh"},
		{"x / X", "kill or quit the selected row; X forces it"},
		{"enter", "open the selected line's tab (Home); expand an app (Network, Memory)"},
		{"l", "show loopback connections (Network)"},
		{"g", "group by app or list processes (Memory)"},
		{"space", "select or deselect items, mark files on Disk"},
		{"d / D", "select all but the keeper in one or all sets (Duplicates)"},
		{"a", "select safe items only (Cleanup, Developer)"},
		{"f", "show the selected app or file in Finder (Apps)"},
		{"c", "clean what's selected or marked, after a preview"},
		{"h", "history; u puts a trashed item back"},
		{"v", "view the last clean-up results"},
		{"y / n", "confirm or cancel; j/k scrolls the preview"},

		{"⌫", "go up a folder; enter opens one (Disk)"},
		{".", "show or hide hidden files (Disk)"},
		{"esc", "stop a walk or a scan (Disk, Duplicates)"},
		{"q", "quit soap"},
	}
	lines := []string{" " + accent.Render("Keys"), ""}
	for _, k := range keys {
		lines = append(lines, "   "+accent.Render(fit(k.key, 10))+" "+k.desc)
	}
	return lines
}

func sparkline(vals []float64) string {
	bars := []rune("▁▂▃▄▅▆▇█")
	var b strings.Builder
	for _, v := range vals {
		i := int(v/100*float64(len(bars)-1) + 0.5)
		b.WriteRune(bars[max(0, min(i, len(bars)-1))])
	}
	return b.String()
}

func pressureStyle(p model.Pressure) lipgloss.Style {
	switch p {
	case model.PressureNormal:
		return good
	case model.PressureWarning:
		return warn
	case model.PressureCritical:
		return danger
	}
	return faint
}
