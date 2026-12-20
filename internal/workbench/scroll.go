package workbench

import (
	"math"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	wheelSlow    = 110 * time.Millisecond
	wheelFast    = 20 * time.Millisecond
	wheelDamping = 60 // natural frequency in radians per second
)

// Keep only the area's ID. Viva recycles its ScrollState when the list disappears.
type historyWheel struct {
	area       gfx.ID
	start, end float32
	started    time.Duration
	velocity   float64 // logical pixels per second at the last notch
	boost      float32 // extra distance as a fraction of the system step
}

func (w *historyWheel) stop() { *w = historyWheel{area: w.area} }

func (w *historyWheel) scroll(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
	if w.area.IsZero() {
		return page.Wheel(event)
	}
	state := page.View.ScrollState(w.area)
	before := state.Offset
	// Let Viva handle hit testing, popovers, the OS wheel step and list bounds.
	result := page.Wheel(event)
	if state.Offset == before {
		return result
	}
	canvas := page.View.Frame.Surface
	if event.Precise || event.Phase != gfx.ScrollPhaseWheel || event.Pages != 0 ||
		state.Dragging() || canvas.ReduceMotion() || !canvas.HasClock() {
		w.stop()
		return result
	}
	now := canvas.Now()
	delta := state.Offset - before
	if w.start != w.end && delta*(w.end-before) > 0 {
		// Ramp up over several notches. A pause or a reversal starts at 1x.
		gap := now - w.started
		if gap >= wheelSlow {
			w.boost = 0
		} else {
			speed := min(1, float32(wheelSlow-gap)/float32(wheelSlow-wheelFast))
			// Limit carry-over when slowing down. At full speed the extra
			// distance approaches two steps, for a maximum of 3x in total.
			w.boost = min(0.5*w.boost, speed) + speed*speed
		}
		before, w.velocity = w.sample(now)
		w.end = min(state.Max(), max(0, w.end+delta*(1+w.boost)))
	} else {
		w.boost = 0
		w.end = state.Offset
		// Give the first frame immediate movement, even when changing direction.
		before += min(3, max(-3, delta))
		w.velocity = float64(w.end-before) * wheelDamping / 4
	}
	w.start, w.started = before, now
	state.ScrollTo(before)
	return result
}

// Exact critically damped motion. Sampling at the next notch preserves velocity
// without depending on the number of frames presented between inputs.
func (w *historyWheel) sample(now time.Duration) (float32, float64) {
	t := (now - w.started).Seconds()
	distance := float64(w.end - w.start)
	decay := math.Exp(-wheelDamping * t)
	correction := (wheelDamping*distance - w.velocity) * t
	position := float64(w.end) - (distance+correction)*decay
	velocity := (w.velocity + wheelDamping*correction) * decay
	return float32(position), velocity
}

// Advance before ui.List chooses the virtual rows to lay out and hit-test.
func (w *historyWheel) advance(page *ui.Page) {
	if w.start == w.end {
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

// A horizontal scroll moves text inside its cell while adjacent columns stay put.
func scrollingText(text string, width, offset float32, mono bool, fg gfx.Color) {
	ui.Row().Width(0).Grow(1).Clip().Items(ui.Center).Children(func() {
		t := ui.Text(text).Width(width).Shrink(0).MarginLeft(-offset).FontSize(scaled(13)).Color(fg)
		if mono {
			t.Mono().FontSize(scaled(12))
		}
	})
}
