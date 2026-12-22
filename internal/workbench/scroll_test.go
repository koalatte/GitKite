package workbench

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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
	if immediate <= 0 || immediate >= 96 {
		t.Fatalf("first frame moved %v pixels", immediate)
	}
	advance(32)
	first := offset()
	if first <= immediate || first >= 96 {
		t.Fatalf("expected an intermediate wheel position, got %v", first)
	}
	advance(200)
	if got := offset(); got != 96 {
		t.Fatalf("single notch moved %v pixels", got)
	}
	scroll(48, false)
	advance(32)
	if got := offset(); got <= 96 || got >= 192 {
		t.Fatalf("second slow notch jumped to %v", got)
	}
	advance(200)
	if got := offset(); got != 192 {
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
	advance(200)
	if got := offset(); got != before+11 {
		t.Fatalf("wheel continued after precise input: %v", got)
	}
	scroll(48, false)
	advance(24)
	stopped := offset()
	clickLabel(t, s, "change 015")
	advance(280)
	waitLabel(t, s, "id-015")
	if got := offset(); got != stopped {
		t.Fatalf("selection moved the list from %v to %v", stopped, got)
	}
	scroll(48, false)
	clickLabel(t, s, "回到顶部")
	advance(280)
	if got := offset(); got != 0 {
		t.Fatalf("wheel overrode return to top: %v", got)
	}
	waitLabel(t, s, "id-015")
	scroll(48, false)
	scroll(-48, false)
	advance(280)
	if got := offset(); got != 0 {
		t.Fatalf("immediate reversal at the top left %v pixels", got)
	}
	scroll(48, false)
	advance(24)
	stopped = offset()
	clickLabel(t, s, "新建标签页")
	advance(280)
	clickLabel(t, s, "切换到 sample")
	advance(280)
	if got := offset(); got != stopped {
		t.Fatalf("tab switch moved the list from %v to %v", stopped, got)
	}
	clickLabel(t, s, "change 015")
	scroll(48, false)
	if err := s.Keys("down"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "id-016")
	stopped = offset()
	advance(280)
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
	// Verify VS Code-style stacking: repeated discrete notches stack N*96px
	// over a 160ms ease-out window without bouncing or runaway overshoot.
	const notch = float32(48) * wheelStepScale
	for _, interval := range []int{180, 65, 30, 15} {
		start := offset()
		for range 5 {
			step(48, interval)
		}
		for range 20 {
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
		if distance != 5*notch {
			t.Fatalf("expected exact stacked distance %.0f, got %.1f", 5*notch, distance)
		}
	}
	// Receiving another notch at the same instant must not jump the list.
	step(48, 32)
	before := offset()
	step(48, 0)
	if offset() != before {
		t.Fatalf("continued scrolling jumped at the notch: %v -> %v", before, offset())
	}
	if err := s.Advance(320 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	before = offset()
	step(48, 320)
	if offset()-before != notch {
		t.Fatalf("pause retained acceleration: %v", offset()-before)
	}
	for range 4 {
		step(48, 20)
	}
	turn := offset()
	step(-48, 320)
	if offset() != turn-notch {
		t.Fatalf("reverse notch should start fresh: %v -> %v", turn, offset())
	}
	step(48, 20)
	step(48, 20)
	before = offset()
	if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 220, DeltaY: 12, Precise: true}); err != nil {
		t.Fatal(err)
	}
	step(48, 320)
	if offset() != before+12+notch {
		t.Fatalf("precision input did not clear acceleration: %v -> %v", before, offset())
	}
	step(48, 20)
	step(150*rowHeight, 360)
	waitLabel(t, s, "change 149")
	bottom := offset()
	step(-48, 320)
	if offset() != bottom-notch {
		t.Fatalf("wheel carried momentum past the bottom: %v -> %v", bottom, offset())
	}
	waitLabel(t, s, "id-000")
}

func TestSmoothScrollAcrossPanels(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	var refs []history.Reference
	for i := range 60 {
		refs = append(refs, history.Reference{Name: fmt.Sprintf("branch-%02d", i), ID: "id-000"})
	}
	w.nav.setData(navigationData{refs: history.References{Local: refs}})
	w.history = w.historyView([]history.Commit{{ID: "id-000", Subject: "head"}, {ID: "id-001", Subject: "second"}}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	if err := s.Resize(1280, 740); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "branch-05")
	hit, err := s.Locate("branch-05")
	if err != nil {
		t.Fatal(err)
	}
	labelY := func() float32 {
		t.Helper()
		for _, label := range s.Snapshot().Labels {
			if label.Value == "branch-05" {
				return label.Bounds.Y
			}
		}
		t.Fatal("branch-05 label disappeared")
		return 0
	}
	startY := labelY()
	if err := s.Scroll(gfx.ScrollEvent{X: hit.Bounds.X + 4, Y: hit.Bounds.Y + 4, DeltaY: 48}); err != nil {
		t.Fatal(err)
	}
	after := func() float32 {
		return startY - labelY()
	}
	immediate := after()
	if immediate <= 0 || immediate >= 48*wheelStepScale {
		t.Fatalf("sidebar first frame moved %v pixels, expected smooth scroll", immediate)
	}
	if err := s.Advance(200 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := after(); got != 48*wheelStepScale {
		t.Fatalf("sidebar scroll settled at %v, want %v", got, 48*wheelStepScale)
	}
}

func TestDiffSmoothScrollAdaptiveAndBurst(t *testing.T) {
	repo, git := menuRepo(t)
	lines := make([]string, 220)
	for i := range lines {
		lines[i] = fmt.Sprintf("const value%03d = %d // sample line", i+1, i)
	}
	write := func(msg string) {
		t.Helper()
		body := ""
		for _, line := range lines {
			body += line + "\n"
		}
		if err := os.WriteFile(filepath.Join(repo, "sample.ts"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", "sample.ts")
		git("commit", "-m", msg)
	}
	write("init")
	lines[1] = "const value002 = 999 // updated"
	lines[200] = "const value201 = 888 // updated"
	write("edit")

	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	if err := s.Resize(1440, 1080); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "sample.ts")
	clickLabel(t, s, "sample.ts")
	waitLabel(t, s, "+const value002 = 999 // updated")
	clickLabel(t, s, "显示全文")
	waitLabel(t, s, "const value020 = 19 // sample line")

	scrollAt := func(delta float32, precise bool) {
		t.Helper()
		if err := s.Scroll(gfx.ScrollEvent{X: 520, Y: 420, DeltaY: delta, Precise: precise}); err != nil {
			t.Fatal(err)
		}
	}
	advance := func(ms time.Duration) {
		t.Helper()
		if err := s.Advance(ms * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}

	// Ensure diff starts at top and capture viewport and initial minimap bitmap version.
	w.diff.scrollTo(0)
	advance(40)
	startOffset := w.diff.scrollOffset
	viewport := w.diff.viewportHeight
	if viewport < 700 {
		t.Fatalf("expected large viewport height, got %v", viewport)
	}
	wantSingle := max(float32(48)*wheelStepScale, viewport*wheelAdaptiveRatio)
	initBmpVersion := w.diff.mini.bmpVersion
	if initBmpVersion == 0 {
		t.Fatal("expected minimap bitmap cache to be built")
	}
	if len(w.diff.spans.entries) == 0 {
		t.Fatal("expected syntax span cache to be populated")
	}

	// First discrete notch must animate smoothly (not cleared by history_view.go)
	// and settle at the viewport-adaptive distance (~8-10 code lines on large screens).
	scrollAt(48, false)
	immediate := w.diff.scrollOffset - startOffset
	if immediate <= 0 || immediate >= wantSingle {
		t.Fatalf("diff first frame moved %v px (want strictly between 0 and %v)", immediate, wantSingle)
	}
	advance(200)
	singleMoved := w.diff.scrollOffset - startOffset
	if diff := singleMoved - wantSingle; diff < -1 || diff > 1 {
		t.Fatalf("single notch moved %.2f px, want %.2f px (%.2f rows)", singleMoved, wantSingle, wantSingle/w.diff.layout.rowHeight)
	}
	t.Logf("viewport=%.1f px, single notch=%.1f px (%.2f code rows)", viewport, singleMoved, singleMoved/w.diff.layout.rowHeight)

	// Scrolling must reuse the cached minimap bitmap without rebuilding it.
	if w.diff.mini.bmpVersion != initBmpVersion {
		t.Fatalf("minimap bitmap rebuilt during scroll: %d -> %d", initBmpVersion, w.diff.mini.bmpVersion)
	}

	// Four rapid same-direction notches must apply mild burst acceleration (1.0 + 1.2 + 1.4 + 1.6 = 5.2x).
	burstStart := w.diff.scrollOffset
	for range 4 {
		scrollAt(48, false)
		advance(40)
	}
	prevOffset := w.diff.scrollOffset
	for range 20 {
		advance(10)
		if w.diff.scrollOffset < prevOffset-0.01 {
			t.Fatal("diff scroll bounced backward while settling")
		}
		prevOffset = w.diff.scrollOffset
	}
	burstMoved := w.diff.scrollOffset - burstStart
	wantBurst := wantSingle * (1.0 + 1.2 + 1.4 + 1.6)
	if diff := burstMoved - wantBurst; diff < -1 || diff > 1 {
		t.Fatalf("4 rapid notches moved %.2f px, want %.2f px", burstMoved, wantBurst)
	}
	t.Logf("4 rapid notches moved %.1f px (%.2fx single notch)", burstMoved, burstMoved/wantSingle)

	// After pausing past wheelBurstWindow, the next notch resets to 1.0x.
	advance(220)
	afterPause := w.diff.scrollOffset
	scrollAt(48, false)
	advance(200)
	if diff := (w.diff.scrollOffset - afterPause) - wantSingle; diff < -1 || diff > 1 {
		t.Fatalf("post-pause notch moved %.2f px, want %.2f px", w.diff.scrollOffset-afterPause, wantSingle)
	}

	// Reverse notch immediately reverses direction with fresh 1.0x step.
	beforeReverse := w.diff.scrollOffset
	scrollAt(-48, false)
	advance(200)
	if diff := (beforeReverse - w.diff.scrollOffset) - wantSingle; diff < -1 || diff > 1 {
		t.Fatalf("reverse notch moved %.2f px, want %.2f px", beforeReverse-w.diff.scrollOffset, wantSingle)
	}

	// Precise trackpad input remains 1:1 and clears acceleration.
	beforePrecise := w.diff.scrollOffset
	scrollAt(17, true)
	advance(20)
	if diff := (w.diff.scrollOffset - beforePrecise) - 17; diff < -0.5 || diff > 0.5 {
		t.Fatalf("precise scroll moved %.2f px, want 17 px", w.diff.scrollOffset-beforePrecise)
	}
}

func TestDiffHatchAndSpanCache(t *testing.T) {
	var hatch hatchCache
	p1 := hatch.get(300, 100)
	p2 := hatch.get(280, 90)
	if hatch.width != 300 || hatch.height != 100 {
		t.Fatalf("expected cache retained at 300x100, got %.0fx%.0f", hatch.width, hatch.height)
	}
	if !reflect.DeepEqual(p1, p2) {
		t.Fatal("expected smaller placeholder band to reuse cached path")
	}
	_ = hatch.get(340, 120)
	if hatch.width < 340 || hatch.height < 120 {
		t.Fatalf("expected cache grown to cover 340x120, got %.0fx%.0f", hatch.width, hatch.height)
	}

	var sc diffSpanCache
	palette := syntaxColors(&darkColors)
	text := "+const foo = 42"
	line := &patchLine{start: 0, end: uint32(len(text)), new: 1}
	sc.ensure(syntaxSlashComment, false, &darkColors)
	s1 := sc.spansFor(line, text, 1, palette)
	if len(s1) == 0 || len(sc.entries) != 1 {
		t.Fatalf("expected cached syntax spans, got %d entries", len(sc.entries))
	}
	sc.ensure(syntaxSlashComment, true, &darkColors)
	if len(sc.entries) != 0 {
		t.Fatal("toggling whitespace should invalidate span cache")
	}
	sc.spansFor(line, text, 1, palette)
	sc.ensure(syntaxSlashComment, true, &lightColors)
	if len(sc.entries) != 0 {
		t.Fatal("switching theme should invalidate span cache")
	}
}
