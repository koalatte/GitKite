package workbench

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/graph"
	"gitkite/internal/history"
)

func pagedRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	git := func(input string, args ...string) {
		t.Helper()
		flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + t.TempDir()}
		cmd := exec.CommandContext(t.Context(), "git", append(flags, args...)...)
		cmd.Stdin = strings.NewReader(input)
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
	}
	git("", "init", "-b", "main")
	var input strings.Builder
	for i := 1; i <= 1010; i++ {
		message := fmt.Sprintf("change-%04d", i)
		fmt.Fprintf(&input, "commit refs/heads/topic\ncommitter Ada <test@example.invalid> %d +0000\ndata %d\n%s\n\n", 1700000000+i, len(message), message)
	}
	git(input.String(), "fast-import", "--quiet")
	git("", "branch", "main", "topic~1009")
	git("", "tag", "older-tag", "topic~500")
	return repo
}

func TestLocateBeyondFirstPage(t *testing.T) {
	w := newWorkspace(pagedRepo(t), "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "共 1,010 条提交 · 已展示 500 条")
	waitBranch(t, s, "main")
	clickLabel(t, s, "标签")
	clickLabel(t, s, "older-tag")
	waitLabel(t, s, "change-0510")
	clickLabel(t, s, "定位")
	waitLabel(t, s, "change-0001")
	waitLabel(t, s, "共 1,010 条提交 · 已展示 1,010 条")
	clickLabel(t, s, "刷新")
	waitLabel(t, s, "change-0001")
	// History and the sidebar reload independently.
	waitBranch(t, s, "main")
	clickLabel(t, s, "标签")
	clickLabel(t, s, "older-tag")
	waitLabel(t, s, "change-0510")
	// The current worktree is also a non-empty, initially collapsed group.
	clickLabel(t, s, "全部展开引用")
	clickLabel(t, s, "全部折叠引用")
	clickLabel(t, s, "定位当前分支")
	waitLabel(t, s, "change-0001")
	if w.nav.browsing != "本地分支main" {
		t.Fatalf("HEAD reference: %q", w.nav.browsing)
	}
}

func TestHistoryOrderKeepsSelection(t *testing.T) {
	repo, git := menuRepo(t)
	commit := func(name, date string) {
		t.Helper()
		t.Setenv("GIT_COMMITTER_DATE", "2025-02-01T"+date+":00Z")
		git("commit", "--allow-empty", "-m", name)
	}
	commit("base", "09:00")
	git("branch", "side")
	commit("older main", "10:00")
	commit("newer main", "12:00")
	git("switch", "side")
	commit("side change", "11:00")
	selected, err := history.ResolveHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "side change")
	check := func(order history.Order, second, third string) {
		t.Helper()
		waitLabel(t, s, selected)
		a, err := s.Locate(second)
		if err != nil {
			t.Fatal(err)
		}
		b, err := s.Locate(third)
		if err != nil || b.Bounds.Y-a.Bounds.Y != 28 || w.current.order != order {
			t.Fatalf("order %d: %s %v, %s %v, %v", w.current.order, second, a.Bounds, third, b.Bounds, err)
		}
	}
	clickLabel(t, s, "side change")
	check(history.DateOrder, "side change", "older main")
	if err := s.RightClickLabel("调整提交图列宽"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "拓扑优先")
	check(history.TopoOrder, "older main", "side change")
	clickLabel(t, s, "刷新")
	check(history.TopoOrder, "older main", "side change")
	if err := s.RightClickLabel("提交历史表头"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "时间优先")
	check(history.DateOrder, "side change", "older main")
}

func TestPagedGraphMatchesWholeHistory(t *testing.T) {
	commits := []history.Commit{
		{ID: "merge", Parents: []string{"a", "b"}}, {ID: "a", Parents: []string{"root"}},
		{ID: "unrelated"}, {ID: "b", Parents: []string{"root"}}, {ID: "root"},
	}
	var layout graph.Layout
	var expected []graph.Row
	for _, c := range commits {
		expected = append(expected, layout.Next(c.ID, c.Parents))
	}
	for split := 1; split < len(commits); split++ {
		h := historyPage{positions: map[string]int{}, children: map[string][]string{}}
		h.appendCommits(commits[:split])
		h.appendCommits(commits[split:])
		if !reflect.DeepEqual(h.rows, expected) || !reflect.DeepEqual(h.commits, commits) || !reflect.DeepEqual(h.children["root"], []string{"a", "b"}) {
			t.Fatalf("split %d: %+v", split, h.rows)
		}
	}
}

func TestSwitchCancelsPage(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "previous"
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	job := &pageJob{activation: w.activation}
	job.load = ui.NewEffect[struct{}, int](func(ctx context.Context) (struct{}, error) {
		close(started)
		defer close(done)
		select {
		case <-release:
		case <-t.Context().Done():
			return struct{}{}, ctx.Err()
		}
		if ctx.Err() == nil {
			t.Error("page request still running after tab switch")
		}
		return struct{}{}, context.DeadlineExceeded
	})
	h := historyPage{paging: historyPaging{more: true, job: job}}
	w.history = func() { h.updatePaging(w) }
	s := openSession(t, w)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("page did not start")
	}
	clickLabel(t, s, "新建标签页")
	waitLabel(t, s, "打开本地仓库")
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("page did not return")
	}
	waitLabel(t, s, "打开本地仓库")
	if h.paging.err != nil || w.current.path != "" {
		t.Fatal("obsolete request applied")
	}
}

func TestSearchBeyondFirstPage(t *testing.T) {
	w := newWorkspace(pagedRepo(t), "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "共 1,010 条提交 · 已展示 500 条")
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("change-0003"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "1 / 1")
	waitLabel(t, s, "共 1,010 条提交 · 已展示 1,010 条")
	waitLabel(t, s, "change-0003")
}

func TestCommitCountFallback(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "demo"
	h := &historyPage{commits: make([]history.Commit, history.PageSize), diff: newDiffView()}
	h.paging.more = true
	h.paging.count = ui.NewEffectKeyed(func(context.Context, request) (int, error) {
		return 0, context.DeadlineExceeded
	})
	w.history = func() {
		h.updatePaging(w)
		h.statusbar(w)
	}
	s := openSession(t, w)
	waitLabel(t, s, "总数暂不可用 · 已展示 500 条")
	if !h.paging.more || h.paging.err != nil {
		t.Fatal("count failure blocked paging")
	}
	h.paging.more = false
	if got := h.paging.progress(w, 1010); got != "共 1,010 条提交 · 已展示 1,010 条" {
		t.Fatalf("final count after failure: %s", got)
	}
}

func TestScrollBeyondFirstPage(t *testing.T) {
	w := newWorkspace(pagedRepo(t), "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "共 1,010 条提交 · 已展示 500 条")
	if _, err := s.Locate("加载更多"); err == nil {
		t.Fatal("manual paging button still present")
	}
	bar, err := s.Locate("提交历史垂直滚动条")
	if err != nil {
		t.Fatal(err)
	}
	x, y := bar.Bounds.X+5, bar.Bounds.Y+4
	if err := s.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(x, y+bar.Bounds.Height); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(x, y+bar.Bounds.Height); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "共 1,010 条提交 · 已展示 1,000 条")
	waitLabel(t, s, "change-0511")
	if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 220, DeltaY: 500 * rowHeight, Precise: true}); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "共 1,010 条提交 · 已展示 1,010 条")
}

func TestSearchMatchesCommitBodyWithoutCachingBody(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "older subject", "-m", "hidden-body-token")
	git("commit", "--allow-empty", "-m", "latest subject")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "latest subject")
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("HIDDEN-BODY-TOKEN"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "1 / 1")
	waitLabel(t, s, "hidden-body-token")
}
