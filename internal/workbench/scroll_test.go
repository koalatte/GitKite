package workbench

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func openWheelSession(t *testing.T) (*headless.Session, *gfx.Canvas, func() float32) {
	t.Helper()
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	rows := make([]history.Commit, 150)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprintf("id-%03d", i), Subject: fmt.Sprintf("change %03d", i)}
	}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	canvas := new(gfx.Canvas)
	page := ui.NewPage(w.page())
	s, err := headless.Open(w.windowConfig(page), canvas, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	waitLabel(t, s, "id-000")
	return s, canvas, func() float32 { return page.View.ScrollState(w.wheel.area).Offset }
}

func TestHistoryWheel(t *testing.T) {
	s, canvas, _ := openWheelSession(t)
	rowY := func() float32 {
		t.Helper()
		for _, label := range s.Snapshot().Labels {
			if label.Value == "change 009" {
				return label.Bounds.Y
			}
		}
		t.Fatal("reference row disappeared")
		return 0
	}
	start := rowY()
	offset := func() float32 { return start - rowY() }
	scroll := func(delta float32, precise bool) {
		t.Helper()
		if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 220, DeltaY: delta, Precise: precise}); err != nil {
			t.Fatal(err)
		}
	}
	advance := func(ms time.Duration) {
		t.Helper()
		if err := s.Advance(ms * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	scroll(48, false)
	immediate := offset()
	if immediate <= 0 || immediate >= 48 {
		t.Fatalf("first frame moved %v pixels", immediate)
	}
	advance(32)
	first := offset()
	if first <= immediate || first >= 48 {
		t.Fatalf("expected an intermediate wheel position, got %v", first)
	}
	advance(150)
	if got := offset(); got != 48 {
		t.Fatalf("single notch moved %v pixels", got)
	}
	scroll(48, false)
	advance(32)
	if got := offset(); got <= 48 || got >= 96 {
		t.Fatalf("second slow notch jumped to %v", got)
	}
	advance(150)
	if got := offset(); got != 96 {
		t.Fatalf("two notches moved %v pixels", got)
	}
	waitLabel(t, s, "id-000")
	scroll(48, false)
	advance(32)
	turn := offset()
	scroll(-48, false)
	advance(16)
	if got := offset(); got >= turn {
		t.Fatalf("reversal continued forward from %v to %v", turn, got)
	}
	before := offset()
	scroll(11, true)
	if got := offset(); got != before+11 {
		t.Fatalf("precise input moved from %v to %v", before, got)
	}
	advance(150)
	if got := offset(); got != before+11 {
		t.Fatalf("wheel continued after precise input: %v", got)
	}
	scroll(48, false)
	advance(24)
	stopped := offset()
	clickLabel(t, s, "change 009")
	advance(150)
	waitLabel(t, s, "id-009")
	if got := offset(); got != stopped {
		t.Fatalf("selection moved the list from %v to %v", stopped, got)
	}
	scroll(48, false)
	clickLabel(t, s, "回到顶部")
	advance(150)
	if got := offset(); got != 0 {
		t.Fatalf("wheel overrode return to top: %v", got)
	}
	waitLabel(t, s, "id-009")
	scroll(48, false)
	scroll(-48, false)
	advance(150)
	if got := offset(); got != 0 {
		t.Fatalf("immediate reversal at the top left %v pixels", got)
	}
	scroll(48, false)
	advance(24)
	stopped = offset()
	clickLabel(t, s, "新建标签页")
	advance(150)
	clickLabel(t, s, "切换到 sample")
	advance(150)
	if got := offset(); got != stopped {
		t.Fatalf("tab switch moved the list from %v to %v", stopped, got)
	}
	clickLabel(t, s, "change 009")
	scroll(48, false)
	if err := s.Keys("down"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "id-010")
	stopped = offset()
	advance(150)
	if got := offset(); got != stopped {
		t.Fatalf("wheel continued after keyboard selection: %v -> %v", stopped, got)
	}
	canvas.SetReduceMotion(true)
	scroll(48, false)
	if got := offset(); got != stopped+48 {
		t.Fatalf("reduced motion moved from %v to %v", stopped, got)
	}
}

func TestHistoryWheelAcceleration(t *testing.T) {
	s, _, offset := openWheelSession(t)
	step := func(delta float32, ms int) {
		t.Helper()
		if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 220, DeltaY: delta}); err != nil {
			t.Fatal(err)
		}
		if err := s.Advance(time.Duration(ms) * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	previous := float32(0)
	for _, interval := range []int{180, 65, 30, 15} {
		start := offset()
		for range 5 {
			step(48, interval)
		}
		for range 24 {
			before := offset()
			if err := s.Advance(10 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			if offset() < before {
				t.Fatal("wheel bounced back while settling")
			}
		}
		distance := offset() - start
		t.Logf("5 notches %d ms apart: %.1f px", interval, distance)
		if interval == 180 && distance != 5*48 {
			t.Fatalf("slow scrolling moved %v pixels", distance)
		}
		if distance <= previous || distance > 5*48*3 {
			t.Fatalf("expected bounded acceleration, got %.1f after %.1f", distance, previous)
		}
		previous = distance
	}
	// Receiving another notch at the same instant must not jump the list.
	step(48, 32)
	before := offset()
	step(48, 0)
	if offset() != before {
		t.Fatalf("continued scrolling jumped at the notch: %v -> %v", before, offset())
	}
	if err := s.Advance(200 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	before = offset()
	step(48, 200)
	if offset()-before != 48 {
		t.Fatalf("pause retained acceleration: %v", offset()-before)
	}
	for range 4 {
		step(48, 20)
	}
	turn := offset()
	step(-48, 200)
	if offset() != turn-48 {
		t.Fatalf("reverse notch should start fresh: %v -> %v", turn, offset())
	}
	step(48, 20)
	step(48, 20)
	before = offset()
	if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 220, DeltaY: 12, Precise: true}); err != nil {
		t.Fatal(err)
	}
	step(48, 200)
	if offset() != before+12+48 {
		t.Fatalf("precision input did not clear acceleration: %v -> %v", before, offset())
	}
	step(48, 20)
	step(150*rowHeight, 250)
	waitLabel(t, s, "change 149")
	bottom := offset()
	step(-48, 200)
	if offset() != bottom-48 {
		t.Fatalf("wheel carried momentum past the bottom: %v -> %v", bottom, offset())
	}
	waitLabel(t, s, "id-000")
}
