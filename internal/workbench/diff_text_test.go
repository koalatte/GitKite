package workbench

import (
	"context"
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
	"gitkite/internal/history"
)

func TestSliceOriginalAndExtractSelection(t *testing.T) {
	t.Run("strip diff prefix and preserve code", func(t *testing.T) {
		if got := sliceOriginal("+fmt.Println(hi)", true, false, 0, len("+fmt.Println(hi)"), false); got != "fmt.Println(hi)" {
			t.Fatalf("got %q", got)
		}
		if got := sliceOriginal("+fmt.Println(hi)", true, false, 5, 12, false); got != "Println" {
			t.Fatalf("got %q", got)
		}
		if got := sliceOriginal("+abc", true, false, 0, 1, false); got != "" {
			t.Fatalf("prefix only should be empty, got %q", got)
		}
	})
	t.Run("reverse whitespace markers", func(t *testing.T) {
		raw := "+\ta b\tc"
		disp := formatPatchLine(raw, true)
		if got := sliceOriginal(raw, true, true, 0, len(disp), false); got != "\ta b\tc" {
			t.Fatalf("full got %q", got)
		}
		start := strings.Index(disp, "a")
		end := strings.Index(disp, "b") + 1
		if got := sliceOriginal(raw, true, true, start, end, false); got != "a b" {
			t.Fatalf("middle got %q", got)
		}
		tabEnd := strings.Index(disp, "a")
		if got := sliceOriginal(raw, true, true, 1, tabEnd, false); got != "\t" {
			t.Fatalf("tab got %q", got)
		}
	})
	t.Run("split skips nil placeholders and triple-click keeps newline", func(t *testing.T) {
		d := &diffView{
			pairs: []patchPair{
				{left: &patchLine{text: " keep", old: 1, new: 1}, right: &patchLine{text: " keep", old: 1, new: 1}},
				{left: nil, right: &patchLine{text: "+added", old: 0, new: 2}},
				{left: &patchLine{text: "-old\t中文", old: 2, new: 0}, right: nil},
				{left: &patchLine{text: " end", old: 3, new: 3}, right: &patchLine{text: " end", old: 3, new: 3}},
			},
		}
		leftSrc := diffCodeSource{d: d, side: diffLeft}
		if got := leftSrc.extractSelection(textview.Point{Line: 0, Byte: 0}, textview.Point{Line: 3, Byte: len(" end")}); got != "keep\nold\t中文\nend" {
			t.Fatalf("left multi-line got %q", got)
		}
		if got := leftSrc.extractSelection(textview.Point{Line: 0, Byte: 0}, textview.Point{Line: 1, Byte: 0}); got != "keep\n" {
			t.Fatalf("triple-click got %q", got)
		}
		rightSrc := diffCodeSource{d: d, side: diffRight}
		if got := rightSrc.allCode(); got != "keep\nadded\nend" {
			t.Fatalf("right allCode got %q", got)
		}
	})
	t.Run("snapshot keeps first char and tab", func(t *testing.T) {
		d := &diffView{source: []patchLine{{text: "\talpha", new: 1}, {text: "+beta", new: 2}}}
		src := diffCodeSource{d: d, side: diffSnapshot}
		disp := src.Line(0)
		if got := src.extractSelection(textview.Point{Line: 0, Byte: 0}, textview.Point{Line: 0, Byte: len(disp)}); got != "\talpha" {
			t.Fatalf("snapshot tab got %q", got)
		}
		if got := src.allCode(); got != "\talpha\n+beta" {
			t.Fatalf("snapshot allCode got %q", got)
		}
	})
}

func TestDiffSelectionAndCopy(t *testing.T) {
	patch := "diff --git a/a.go b/a.go\n@@ -1,2 +1,3 @@\n same\n-old\tval\n+new\tval\n+extra line\n"
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	h := &historyPage{repo: "sample", diff: newDiffView(), commits: []history.Commit{{ID: "id"}}}
	h.diff.load = ui.NewEffectKeyed(func(context.Context, diffRequest) (history.Patch, error) {
		return history.Patch{Text: patch}, nil
	})
	h.diff.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "a.go"}}
	w.history = func() { h.diffContent(w, 960) }
	s := openSession(t, w)
	waitLabel(t, s, "+extra line")
	dragView := func(v *textview.View, fromLine, fromByte, toLine, toByte int) {
		t.Helper()
		p1, ok1 := v.PointOf(textview.Point{Line: fromLine, Byte: fromByte})
		p2, ok2 := v.PointOf(textview.Point{Line: toLine, Byte: toByte})
		if !ok1 || !ok2 {
			t.Fatalf("points not visible: %v %v", ok1, ok2)
		}
		if err := s.Press(p1.X, p1.Y); err != nil {
			t.Fatal(err)
		}
		if err := s.Move(p2.X, p2.Y); err != nil {
			t.Fatal(err)
		}
		if err := s.Release(p2.X, p2.Y); err != nil {
			t.Fatal(err)
		}
	}
	copyKey := func(want string) {
		t.Helper()
		s.Driver().SetClipboard("")
		if ok, err := s.Driver().ShortcutChord(ui.Primary, 'c'); err != nil || !ok {
			t.Fatalf("copy shortcut handled=%v err=%v", ok, err)
		}
		if got := s.Driver().Clipboard(); got != want {
			t.Fatalf("clipboard got %q, want %q", got, want)
		}
	}
	dragView(&h.diff.leftView, 0, 0, 1, len("-old    val"))
	copyKey("same\nold\tval")
	dragView(&h.diff.rightView, 0, 0, 2, len("+extra line"))
	if h.diff.leftView.Has() {
		t.Fatal("selecting right pane should clear left selection")
	}
	copyKey("same\nnew\tval\nextra line")
	clickLabel(t, s, "显示空白字符")
	waitLabel(t, s, "+extra·line")
	dragView(&h.diff.rightView, 1, 0, 2, len("+extra·line"))
	copyKey("new\tval\nextra line")
	p, ok := h.diff.rightView.PointOf(textview.Point{Line: 2, Byte: 2})
	if !ok {
		t.Fatal("right line 2 not visible")
	}
	if err := s.RightClick(p.X, p.Y); err != nil {
		t.Fatal(err)
	}
	s.Driver().SetClipboard("")
	clickLabel(t, s, "复制当前行")
	if got := s.Driver().Clipboard(); got != "extra line" {
		t.Fatalf("copy line got %q", got)
	}
	if err := s.RightClick(p.X, p.Y); err != nil {
		t.Fatal(err)
	}
	s.Driver().SetClipboard("")
	clickLabel(t, s, "复制全部代码")
	if got := s.Driver().Clipboard(); got != "same\nnew\tval\nextra line" {
		t.Fatalf("copy all got %q", got)
	}
	clickLabel(t, s, "单栏对比")
	waitLabel(t, s, "+extra·line")
	dragView(&h.diff.unifiedView, 0, 0, 3, len("+extra·line"))
	copyKey("same\nold\tval\nnew\tval\nextra line")
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if h.diff.unifiedView.Has() {
		t.Fatal("escape should clear selection")
	}
}

func TestSnapshotSelectionAndCopy(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	h := &historyPage{repo: "sample", diff: newDiffView(), commits: []history.Commit{{ID: "id"}}}
	h.diff.load = ui.NewEffectKeyed(func(context.Context, diffRequest) (history.Patch, error) {
		return history.Patch{Text: "first\tline\n+second line\n"}, nil
	})
	h.diff.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "snap.txt", ObjectID: "abc"}}
	w.history = func() { h.diffContent(w, 820) }
	s := openSession(t, w)
	waitLabel(t, s, "first    line")
	p1, ok1 := h.diff.unifiedView.PointOf(textview.Point{Line: 0, Byte: 0})
	p2, ok2 := h.diff.unifiedView.PointOf(textview.Point{Line: 1, Byte: len("+second line")})
	if !ok1 || !ok2 {
		t.Fatal("snapshot points not visible")
	}
	if err := s.Press(p1.X, p1.Y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(p2.X, p2.Y); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(p2.X, p2.Y); err != nil {
		t.Fatal(err)
	}
	s.Driver().SetClipboard("")
	if ok, err := s.Driver().ShortcutChord(ui.Primary, 'c'); err != nil || !ok {
		t.Fatalf("copy shortcut handled=%v err=%v", ok, err)
	}
	if got := s.Driver().Clipboard(); got != "first\tline\n+second line" {
		t.Fatalf("snapshot clipboard got %q", got)
	}
}

func TestDiffSplitDragActiveLineAndSyncScroll(t *testing.T) {
	longLine := strings.Repeat("x", 120)
	patch := "diff --git a/a.go b/a.go\n@@ -1,3 +1,4 @@\n same\n-old " + longLine + "\n+new " + longLine + "\n+tail\n last\n"
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	h := &historyPage{repo: "sample", diff: newDiffView(), commits: []history.Commit{{ID: "id"}}}
	h.diff.load = ui.NewEffectKeyed(func(context.Context, diffRequest) (history.Patch, error) {
		return history.Patch{Text: patch}, nil
	})
	h.diff.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "a.go"}}
	w.history = func() { h.diffContent(w, 960) }
	s := openSession(t, w)
	waitLabel(t, s, "+tail")
	// Drag center splitter right and double-click to reset.
	divider, err := s.Locate("调整对比分隔宽度")
	if err != nil {
		t.Fatal(err)
	}
	cx, cy := divider.Bounds.X+divider.Bounds.Width/2, divider.Bounds.Y+40
	if err := s.Press(cx, cy); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(cx+120, cy); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(cx+120, cy); err != nil {
		t.Fatal(err)
	}
	if h.diff.splitRatio <= 0.55 {
		t.Fatalf("split ratio did not move: %v", h.diff.splitRatio)
	}
	divider, err = s.Locate("调整对比分隔宽度")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DoubleClick(divider.Bounds.X+divider.Bounds.Width/2, cy); err != nil {
		t.Fatal(err)
	}
	if h.diff.splitRatio != 0.5 {
		t.Fatalf("double-click did not reset split ratio: %v", h.diff.splitRatio)
	}
	// Clicking another line moves activeLine and the minimap blue indicator.
	if h.diff.activeLine != 1 {
		t.Fatalf("initial activeLine got %d, want 1", h.diff.activeLine)
	}
	blueBarY := func() float32 {
		t.Helper()
		m, err := s.Locate("差异缩略图")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range s.Snapshot().Primitives {
			if p.Bounds.X == m.Bounds.X+1 && p.Bounds.Width == m.Bounds.Width-1 && p.Bounds.Height == 2 && p.Color == darkColors.blue {
				return p.Bounds.Y
			}
		}
		t.Fatal("missing minimap blue indicator")
		return 0
	}
	yBefore := blueBarY()
	p, ok := h.diff.rightView.PointOf(textview.Point{Line: 3, Byte: 2})
	if !ok {
		t.Fatal("right line 3 not visible")
	}
	if err := s.Click(p.X, p.Y); err != nil {
		t.Fatal(err)
	}
	if h.diff.activeLine != 3 {
		t.Fatalf("clicking line 3 left activeLine at %d", h.diff.activeLine)
	}
	if yAfter := blueBarY(); yAfter <= yBefore {
		t.Fatalf("minimap indicator did not move down: %v -> %v", yBefore, yAfter)
	}
	// Clicking the minimap moves the viewport without dragging activeLine along.
	m, err := s.Locate("差异缩略图")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Click(m.Bounds.X+m.Bounds.Width/2, m.Bounds.Y+4); err != nil {
		t.Fatal(err)
	}
	if h.diff.activeLine != 3 {
		t.Fatalf("clicking minimap changed activeLine to %d, want 3", h.diff.activeLine)
	}
	// Uncheck sync scroll and verify independent horizontal scrollbars.
	clickLabel(t, s, "同步横滚")
	if h.diff.syncScroll {
		t.Fatal("syncScroll should be unchecked")
	}
	leftBar, err := s.Locate("旧版本水平滚动条")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Locate("新版本水平滚动条"); err != nil {
		t.Fatal(err)
	}
	if err := s.Click(leftBar.Bounds.Right()-10, leftBar.Bounds.Y+leftBar.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if h.diff.leftScrollX <= 0 || h.diff.rightScrollX != 0 {
		t.Fatalf("expected independent scroll: left=%v right=%v", h.diff.leftScrollX, h.diff.rightScrollX)
	}
	clickLabel(t, s, "同步横滚")
	if !h.diff.syncScroll || h.diff.scroll.x != h.diff.leftScrollX {
		t.Fatalf("re-enabling sync scroll failed: sync=%t x=%v left=%v", h.diff.syncScroll, h.diff.scroll.x, h.diff.leftScrollX)
	}
}

func TestDiffSyntaxHighlight(t *testing.T) {
	if detectSyntax("web/app/search.tsx") != syntaxSlashComment || detectSyntax("scripts/run.py") != syntaxHashComment {
		t.Fatal("unexpected syntax detection")
	}
	line := `+export const name = "中文"; // note 42`
	spans := appendSyntaxSpans(nil, line, 1, syntaxSlashComment, syntaxColors(&darkColors))
	if len(spans) < 4 {
		t.Fatalf("expected keyword, string, comment spans, got %+v", spans)
	}
	for _, sp := range spans {
		if sp.From < 1 || sp.To > len(line) || sp.From >= sp.To {
			t.Fatalf("invalid span %+v for %q", sp, line)
		}
	}
	py := appendSyntaxSpans(nil, " # comment", 1, syntaxHashComment, syntaxColors(&lightColors))
	if len(py) != 1 || py[0].Color != syntaxColors(&lightColors).comment {
		t.Fatalf("python comment span got %+v", py)
	}
}
