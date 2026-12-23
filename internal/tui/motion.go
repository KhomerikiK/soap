package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/KhomerikiK/soap/internal/engine"
	"github.com/KhomerikiK/soap/internal/model"
)

// Only interpolate the graphical bars. Numbers and action targets always
// reflect the most recent snapshot.
const meterFrames = 6

type meterFrame struct{ generation int }
type motion struct {
	generation, remaining int
	from, to              float64
	rates                 []float64
	previousTraffic       map[string]float64
}

func (a motion) share() float64 {
	t := float64(a.remaining) / meterFrames
	return a.to + (a.from-a.to)*t*t
}
func (a motion) next() tea.Cmd {
	if a.remaining == 0 {
		return nil
	}
	return tea.Tick(time.Second/30, func(time.Time) tea.Msg { return meterFrame{a.generation} })
}
func (m *Model) sample(s engine.Snapshot) {
	a := &m.motion
	a.rates = append(a.rates, s.Net.Rx+s.Net.Tx)
	if len(a.rates) > cpuKept {
		a.rates = a.rates[1:]
	}
	a.generation++
	a.from = a.share()
	a.remaining = 0
	a.previousTraffic = nil
	a.to = 0
	if s.Memory.Total > 0 && s.MemoryErr == nil {
		a.to = float64(s.Memory.Used) / float64(s.Memory.Total)
		if m.have && a.from != a.to && (m.tab == model.TabHome || m.tab == model.TabMemory) && !m.paused && m.overlay == noOverlay && m.confirm == nil {
			a.remaining = meterFrames
		}
	}
	if m.tab == model.TabConnections && m.have && !m.paused && m.overlay == noOverlay && m.confirm == nil {
		peak := peakTraffic(m.snap.Groups)
		a.previousTraffic = make(map[string]float64, len(m.snap.Groups))
		for _, g := range m.snap.Groups {
			a.previousTraffic[groupID(g)] = (g.Rate.Rx + g.Rate.Tx) / peak
		}
		if len(a.previousTraffic) > 0 {
			a.remaining = meterFrames
		}
	}
}

func peakTraffic(groups []model.ConnGroup) float64 {
	peak := 1.0
	for _, g := range groups {
		peak = max(peak, g.Rate.Rx+g.Rate.Tx)
	}
	return peak
}

func (a motion) traffic(g model.ConnGroup, peak float64) float64 {
	target := (g.Rate.Rx + g.Rate.Tx) / peak
	if prev, ok := a.previousTraffic[groupID(g)]; ok && a.remaining > 0 {
		t := float64(a.remaining) / meterFrames
		return target + (prev-target)*t*t
	}
	return target
}

func rateGraph(history []float64, width int) string {
	history = history[max(0, len(history)-width):]
	high := 1.0
	for _, v := range history {
		high = max(high, v)
	}
	values := make([]float64, len(history))
	for i, v := range history {
		values[i] = v / high * 100
	}
	return sparkline(values)
}
