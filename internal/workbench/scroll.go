package workbench

import (
	"math"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	// Viva maps Windows' default 3 lines to 3 * 16 = 48 logical pixels, which
	// is less than two history rows. Scale discrete wheel notches to ~96px
	// (~3.4 history rows / 4 code lines), matching VS Code and Gitnuro.
	wheelStepScale = float32(2.0)
	wheelDuration  = 160 * time.Millisecond
	// Adaptive scroll areas (code diff/snapshot) scale notches to ~22.5% of the
	// viewport (~8-10 code lines on large monitors) with mild burst acceleration.
	wheelAdaptiveRatio = float32(0.225)
	wheelBurstWindow   = 180 * time.Millisecond
	wheelBurstStep     = float32(0.20)
	wheelMaxStreak     = 4
)

type wheelArea struct {
	id       gfx.ID
	adaptive bool
}

// Keep only scroll area IDs. Viva recycles ScrollState when a list disappears.
type historyWheel struct {
	area       gfx.ID
	areas      []wheelArea
	before     []float32
	start, end float32
	started    time.Duration
	lastWheel  time.Duration
	lastDir    float32
	streak     int
	hasWheel   bool
}

func (w *historyWheel) registerArea(id gfx.ID, adaptive bool) {
	if id.IsZero() {
		return
	}
	for i := range w.areas {
		if w.areas[i].id == id {
			w.areas[i].adaptive = adaptive
			return
		}
	}
	if len(w.areas) >= 32 {
		w.areas = w.areas[1:]
	}
	w.areas = append(w.areas, wheelArea{id: id, adaptive: adaptive})
}

func (w *historyWheel) register(id gfx.ID) {
	w.registerArea(id, false)
}

func (w *historyWheel) registerAdaptive(id gfx.ID) {
	w.registerArea(id, true)
}

func (w *historyWheel) stop() {
	*w = historyWheel{area: w.area, areas: w.areas, before: w.before}
}

func (w *historyWheel) scroll(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
	w.before = w.before[:0]
	for _, entry := range w.areas {
		w.before = append(w.before, page.View.ScrollState(entry.id).Offset)
	}
	// Let Viva handle hit testing, popovers, the OS wheel step and bounds.
	result := page.Wheel(event)
	var target gfx.ID
	var adaptive bool
	var prev float32
	for i, entry := range w.areas {
		if page.View.ScrollState(entry.id).Offset != w.before[i] {
			target, adaptive, prev = entry.id, entry.adaptive, w.before[i]
			break
		}
	}
	if target.IsZero() {
		if !w.area.IsZero() && w.start != w.end && event.DeltaY*(w.end-w.start) < 0 {
			w.stop()
		}
		return result
	}
	state := page.View.ScrollState(target)
	canvas := page.View.Frame.Surface
	if event.Precise || event.Phase != gfx.ScrollPhaseWheel || event.Pages != 0 ||
		state.Dragging() || canvas.ReduceMotion() || !canvas.HasClock() {
		w.area = target
		w.stop()
		return result
	}
	now := canvas.Now()
	raw := state.Offset - prev
	delta := raw * wheelStepScale
	if adaptive {
		if target == w.area && w.hasWheel && now-w.lastWheel < wheelBurstWindow && raw*w.lastDir > 0 {
			w.streak = min(w.streak+1, wheelMaxStreak)
		} else {
			w.streak = 0
		}
		w.hasWheel = true
		w.lastWheel = now
		w.lastDir = raw
		mag := float32(math.Abs(float64(raw)))
		step := mag * wheelStepScale
		if state.Viewport > 0 {
			step = max(step, state.Viewport*wheelAdaptiveRatio)
		}
		// Apply mild burst boost only to regular wheel notches so large jumps stay exact.
		if mag <= 192 {
			step *= 1 + float32(w.streak)*wheelBurstStep
		}
		if raw < 0 {
			delta = -step
		} else {
			delta = step
		}
	}
	if target == w.area && w.start != w.end && delta*(w.end-prev) > 0 {
		// Continue smoothly from the current animated position and stack target.
		prev = w.sample(now)
		w.end = min(state.Max(), max(0, w.end+delta))
		w.start, w.started = prev, now
	} else {
		w.area = target
		w.end = min(state.Max(), max(0, prev+delta))
		w.start, w.started = prev, now-8*time.Millisecond
	}
	state.ScrollTo(w.sample(now))
	return result
}

// Ease-out cubic curve matching VS Code's crisp, non-bouncing wheel damping.
func (w *historyWheel) sample(now time.Duration) float32 {
	if now <= w.started {
		return w.start
	}
	t := min(1, float64(now-w.started)/float64(wheelDuration))
	inv := 1 - t
	eased := 1 - inv*inv*inv
	return w.start + float32(float64(w.end-w.start)*eased)
}

// Advance before lists choose the virtual rows to lay out and hit-test.
func (w *historyWheel) advance(page *ui.Page) {
	if w.area.IsZero() || w.start == w.end {
		return
	}
	state := page.View.ScrollState(w.area)
	canvas := page.View.Frame.Surface
	now := canvas.Now()
	position := w.sample(now)
	if now-w.started >= wheelDuration || math.Abs(float64(w.end-position)) < 0.25 || canvas.ReduceMotion() || position >= state.Max() {
		state.ScrollTo(min(w.end, state.Max()))
		w.stop()
		return
	}
	state.ScrollTo(position)
	canvas.RequestFrame()
}

func (w *workspace) scrollbars(area ui.Box, label string) ui.Box {
	w.wheel.register(area.ScrollState().ID)
	return area.AlwaysScrollbars().ScrollbarSize(10).ScrollbarLabels(label+w.tr("垂直滚动条"), label+w.tr("水平滚动条"))
}

func (w *workspace) diffScrollbars(area ui.Box, label string) ui.Box {
	w.wheel.registerAdaptive(area.ScrollState().ID)
	return area.AlwaysScrollbars().ScrollbarSize(10).ScrollbarLabels(label+w.tr("垂直滚动条"), label+w.tr("水平滚动条"))
}

// Viva releases scroll areas when their view disappears. Store only the offsets.
type scrollPosition struct {
	x, y       float32
	activation int
}

func (p *scrollPosition) track(area ui.Box, activation int) {
	state := area.ScrollState()
	if p.activation != activation {
		p.activation = activation
		state.ScrollTo(p.y)
		state.ScrollToX(p.x)
		ui.CurrentFrame().RequestRelayout()
		return
	}
	if p.x != state.OffsetX {
		ui.CurrentFrame().RequestRelayout()
	}
	p.x, p.y = state.OffsetX, state.Offset
}
