package workbench

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func waitBlameLabel(t *testing.T, s *headless.Session, date, author string) {
	t.Helper()
	prefix := date + "  "
	want := prefix + author
	var gutter app.Label
	// A tooltip from the previous toggle may still contain the same author.
	err := s.WaitFor(func(snapshot app.Snapshot) bool {
		for _, label := range snapshot.Labels {
			visible, clipped := strings.CutSuffix(label.Value, "…")
			matchesPrefix := clipped && strings.HasPrefix(visible, prefix) && strings.HasPrefix(want, visible)
			if label.Value == want || matchesPrefix {
				gutter = label
				return true
			}
		}
		return false
	}, 3*time.Second)
	if err != nil {
		t.Fatalf("waiting for blame label %q: %v", want, err)
	}
	if gutter.Value == want {
		return
	}
	// Wider fonts truncate the author in the gutter. Hover to check the full name.
	if err := s.Move(gutter.Bounds.X+2, gutter.Bounds.Y+gutter.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, want)
	if err := s.Move(0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestDiffBlame(t *testing.T) {
	repo, git := menuRepo(t)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", name)
	}
	contextLines := strings.Repeat("unchanged line\n", 12)
	write("old.txt", "before\nremoved\n"+contextLines+"end\n")
	git("commit", "-m", "base", "--author=Root Author <a@example.invalid>", "--date=2025-11-10T12:00:00")
	git("mv", "old.txt", "new.txt")
	write("new.txt", "after\n"+contextLines+"finish\n")
	git("commit", "-m", "rename", "--author=陈星 <b@example.invalid>", "--date=2026-02-03T12:00:00")
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	if err := s.Resize(1640, 820); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "new.txt")
	clickLabel(t, s, "文件 new.txt")
	waitLabel(t, s, "+finish")
	toggle := func(label string) {
		t.Helper()
		if err := s.RightClickLabel(label); err != nil {
			t.Fatal(err)
		}
		clickLabel(t, s, "逐行追溯")
	}
	toggle("旧行号 2")
	waitBlameLabel(t, s, "2025/11/10", "Root Author")
	waitLabel(t, s, "2026/02/03  陈星")
	if w.diff.displayed != splitDiff {
		t.Fatal("expected both columns in split mode")
	}
	check := func(column history.Blame, line int, want string) {
		t.Helper()
		span, _ := column.At(line)
		if span.Author != want {
			t.Fatalf("line %d: got %q, want %q", line, span.Author, want)
		}
	}
	check(w.diff.blame.result.old, 15, "Root Author")
	check(w.diff.blame.result.new, 14, "陈星")
	check(w.diff.blame.result.new, 8, "")
	toggle("新行号 1")
	if w.diff.blame.enabled || w.diff.blame.result.old != nil || w.diff.blame.result.new != nil {
		t.Fatal("right gutter should close both columns")
	}
	toggle("新行号 1")
	waitBlameLabel(t, s, "2025/11/10", "Root Author")
	waitLabel(t, s, "2026/02/03  陈星")
	check(w.diff.blame.result.old, 2, "Root Author")
	clickLabel(t, s, "单栏对比")
	clickLabel(t, s, "显示全文")
	waitLabel(t, s, "2026/02/03  陈星")
	check(w.diff.blame.result.new, 8, "Root Author")
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if w.diff.blame.result.new != nil || w.diff.blame.load != nil || w.diff.blame.enabled {
		t.Fatal("closed diff retained blame")
	}
}

func TestDiffBlameRejectsStaleResults(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	h := &historyPage{repo: "sample", diff: newDiffView(), commits: []history.Commit{{ID: "id"}}}
	d := h.diff
	d.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "one"}}
	d.load = ui.NewEffectKeyed(func(ctx context.Context, key diffRequest) (history.Patch, error) {
		return history.Patch{Text: "@@ -0,0 +1 @@\n+" + key.file.Path}, nil
	})
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	d.blame.enabled = true
	d.blame.load = ui.NewEffectKeyed(func(ctx context.Context, key diffRequest) (blameResult, error) {
		close(started)
		defer close(done)
		select {
		case <-release:
		case <-t.Context().Done():
		}
		if ctx.Err() == nil {
			t.Error("stale blame still running")
		}
		return blameResult{}, context.DeadlineExceeded
	})
	w.history = func() {
		if ui.Button("switch").Clicked() {
			h.openDiff("id", history.Change{Path: "two"})
			d.blame.enabled = true
			d.blame.load = ui.NewEffectKeyed(func(context.Context, diffRequest) (blameResult, error) {
				return blameResult{new: history.Blame{{
					LineRange: history.LineRange{First: 1, Last: 1},
					Author:    "Latest Author",
					Date:      time.Date(2026, 2, 3, 12, 0, 0, 0, time.UTC),
				}}}, nil
			})
		}
		h.diffContent(w, 660)
	}
	s := openSession(t, w)
	waitLabel(t, s, "+one")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("blame did not start")
	}
	clickLabel(t, s, "switch")
	waitBlameLabel(t, s, "2026/02/03", "Latest Author")
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("blame did not finish")
	}
	clickLabel(t, s, "显示空白字符")
	waitBlameLabel(t, s, "2026/02/03", "Latest Author")
	waitLabel(t, s, "+two")
	if span, ok := d.blame.result.new.At(1); !ok || span.Author != "Latest Author" {
		t.Fatalf("unexpected blame after stale result: %+v", span)
	}
}

func TestDiffControls(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	h := &historyPage{repo: "sample", diff: newDiffView(), commits: []history.Commit{{ID: "id"}}}
	h.diff.load = ui.NewEffectKeyed(func(context.Context, diffRequest) (history.Patch, error) {
		return history.Patch{Text: "diff --git a/file b/file\nindex aaa..bbb 100644\n--- a/file\n+++ b/file\n@@ -1,2 +1,2 @@\n same\n-old\n+new\n@@ -22 +22 @@\n-end\n+last\n"}, nil
	})
	h.diff.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "file"}}
	w.history = func() { h.diffContent(w, 820) }
	s := openSession(t, w)
	waitLabel(t, s, "+last")
	for _, label := range s.Snapshot().Labels {
		switch label.Value {
		case "双栏对比", "单栏对比", "改动附近", "显示全文", "返回历史":
			t.Fatalf("unexpected text on diff button: %s", label.Value)
		}
		if strings.Contains(label.Value, "diff --git") || strings.HasPrefix(label.Value, "@@") {
			t.Fatalf("patch header visible: %s", label.Value)
		}
	}
	y := func(text string) float32 {
		t.Helper()
		for _, l := range s.Snapshot().Labels {
			if l.Value == text {
				return l.Bounds.Y
			}
		}
		t.Fatalf("missing %s", text)
		return 0
	}
	if y("-old") != y("+new") {
		t.Fatal("expected aligned replacement")
	}
	clickLabel(t, s, "单栏对比")
	if h.diff.unifiedCount() == 0 || len(h.diff.source) <= 5 || h.diff.unifiedLineAt(0) != &h.diff.source[5] {
		t.Fatal("unified view should share the parsed context line")
	}
	if y("-old") >= y("+new") {
		t.Fatal("expected unified order")
	}
	if y(" same") >= y("-old") {
		t.Fatal("missing preceding context")
	}
	if _, err := s.Locate("差异缩略图"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "隐藏缩略图")
	if _, err := s.Locate("差异缩略图"); err == nil {
		t.Fatal("minimap still visible")
	}
	clickLabel(t, s, "显示缩略图")
	clickLabel(t, s, "下一处变更")
	waitLabel(t, s, "2 / 2")
	clickLabel(t, s, "上一处变更")
	waitLabel(t, s, "1 / 2")
	if err := s.Keys("f7"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "2 / 2")
	clickLabel(t, s, "双栏对比")
	if y("-old") != y("+new") {
		t.Fatal("split lost")
	}
}

func TestFullDiffNavigation(t *testing.T) {
	repo, git := menuRepo(t)
	lines := make([]string, 180)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %03d", i+1)
	}
	commit := func(msg string) {
		if err := os.WriteFile(filepath.Join(repo, "long.txt"), []byte(strings.Join(lines, "\n")), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", "long.txt")
		git("commit", "-m", msg)
	}
	commit("initial")
	lines[14], lines[154] = "first edit", "second edit"
	commit("updates")
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	if err := s.Resize(1440, 820); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "long.txt")
	clickLabel(t, s, "long.txt")
	waitLabel(t, s, "+second edit")
	waitLabel(t, s, "line 012")
	absent := func(text string) {
		t.Helper()
		for _, l := range s.Snapshot().Labels {
			if strings.Contains(l.Value, text) {
				t.Fatalf("unexpected %q", text)
			}
		}
	}
	absent("line 011")
	clickLabel(t, s, "显示全文")
	waitLabel(t, s, "+first edit")
	waitLabel(t, s, "line 011")
	absent("+second edit")
	clickLabel(t, s, "下一处变更")
	waitLabel(t, s, "+second edit")
	absent("+first edit")
	clickLabel(t, s, "单栏对比")
	waitLabel(t, s, "+second edit")
	clickLabel(t, s, "显示空白字符")
	waitLabel(t, s, "+second·edit")
	clickLabel(t, s, "隐藏空白字符")
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "+second edit")
	if err := s.Resize(1440, 820); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "上一处变更")
	waitLabel(t, s, "+first edit")
	m, err := s.Locate("差异缩略图")
	if err != nil {
		t.Fatal(err)
	}
	x, y := m.Bounds.X+5, m.Bounds.Y+m.Bounds.Height/2
	if err := s.Click(x, y); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "line 090")
	if err := s.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(x, m.Bounds.Bottom()-2); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(x, m.Bounds.Bottom()-2); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "line 180")
	clickLabel(t, s, "改动附近")
	waitLabel(t, s, "+second edit")
	waitLabel(t, s, "2 / 2")
	absent("line 180")
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "显示全文")
	waitLabel(t, s, "+second edit")
	// The minimum window fits only two rows above the selected deletion.
	// Navigate to line 151 in the full file using the map.
	m, err = s.Locate("差异缩略图")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Click(m.Bounds.X+4, m.Bounds.Y+151.0/182*m.Bounds.Height); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "line 151")
	clickLabel(t, s, "上一处变更")
	waitLabel(t, s, "+first edit")
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if d := w.diff; d.raw != "" || d.source != nil || d.load != nil || d.lineRuns != nil || d.pairRuns != nil || !d.key.options.Full || d.mode != unifiedDiff {
		t.Fatal("closing should release the patch and keep preview options")
	}
	clickLabel(t, s, "long.txt")
	waitLabel(t, s, "+first edit")
}
