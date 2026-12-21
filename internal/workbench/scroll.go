package workbench

import (
	"math"
	"slices"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	wheelSlow     = 165 * time.Millisecond
	wheelFast     = 25 * time.Millisecond
	wheelDamping  = 40 // base natural frequency in radians per second
	wheelMaxBoost = 5  // extra step multiplier; 1 + 5 = 6x max
)

// Keep only scroll area IDs. Viva recycles ScrollState when a list disappears.
type historyWheel struct {
	area       gfx.ID
	areas      []gfx.ID
	before     []float32
	start, end float32
	started    time.Duration
	velocity   float64 // logical pixels per second at the last notch
	omega      float64 // damping frequency used for the current segment
	boost      float32 // extra distance as a fraction of the system step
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
	delta := state.Offset - prev
	if target == w.area && w.start != w.end && delta*(w.end-prev) > 0 {
		// Ramp up over several notches. A pause or a reversal starts at 1x.
		gap := now - w.started
		if gap >= wheelSlow {
			w.boost = 0
		} else {
			speed := min(1, float32(wheelSlow-gap)/float32(wheelSlow-wheelFast))
			// Build up smoothly on sustained flicks while capping carry-over.
			w.boost = min(wheelMaxBoost, min(0.65*w.boost, 3*speed)+2.2*speed*speed)
		}
		prev, w.velocity = w.sample(now)
		w.omega = wheelDamping * (1 + 0.12*float64(w.boost))
		w.end = min(state.Max(), max(0, w.end+delta*(1+w.boost)))
	} else {
		w.area = target
		w.boost = 0
		w.omega = wheelDamping
		w.end = state.Offset
		// Move roughly a quarter step on the first frame so input feels immediate.
		kick := min(float32(16), max(float32(4), float32(math.Abs(float64(delta)))*0.25))
		if delta < 0 {
			kick = -kick
		}
		if math.Abs(float64(kick)) > math.Abs(float64(delta)) {
			kick = delta
		}
		prev += kick
		w.velocity = float64(w.end-prev) * w.omega / 4
	}
	w.start, w.started = prev, now
	state.ScrollTo(prev)
	return result
}

// Exact critically damped motion. Sampling at the next notch preserves velocity
// without depending on the number of frames presented between inputs.
func (w *historyWheel) sample(now time.Duration) (float32, float64) {
	omega := w.omega
	if omega <= 0 {
		omega = wheelDamping
	}
	t := (now - w.started).Seconds()
	distance := float64(w.end - w.start)
	decay := math.Exp(-omega * t)
	correction := (omega*distance - w.velocity) * t
	position := float64(w.end) - (distance+correction)*decay
	velocity := (w.velocity + omega*correction) * decay
	return float32(position), velocity
}

// Advance before lists choose the virtual rows to lay out and hit-test.
func (w *historyWheel) advance(page *ui.Page) {
	if w.area.IsZero() || w.start == w.end {
		return
	}
	state := page.View.ScrollState(w.area)
	canvas := page.View.Frame.Surface
	position, _ := w.sample(canvas.Now())
	if math.Abs(float64(w.end-position)) < 0.25 || canvas.ReduceMotion() || position >= state.Max() {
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
