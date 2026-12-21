package workbench

import (
	"math"
	"slices"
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
)

// Keep only scroll area IDs. Viva recycles ScrollState when a list disappears.
type historyWheel struct {
	area       gfx.ID
	areas      []gfx.ID
	before     []float32
	start, end float32
	started    time.Duration
}

func (w *historyWheel) register(id gfx.ID) {
	if id.IsZero() || slices.Contains(w.areas, id) {
		return
	}
	if len(w.areas) >= 32 {
		w.areas = w.areas[1:]
	}
	w.areas = append(w.areas, id)
}

func (w *historyWheel) stop() {
	*w = historyWheel{area: w.area, areas: w.areas, before: w.before}
}

func (w *historyWheel) scroll(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
	w.before = w.before[:0]
	for _, id := range w.areas {
		w.before = append(w.before, page.View.ScrollState(id).Offset)
	}
	// Let Viva handle hit testing, popovers, the OS wheel step and bounds.
	result := page.Wheel(event)
	var target gfx.ID
	var prev float32
	for i, id := range w.areas {
		if page.View.ScrollState(id).Offset != w.before[i] {
			target, prev = id, w.before[i]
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
	delta := (state.Offset - prev) * wheelStepScale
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
