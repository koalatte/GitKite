package workbench

import (
	"context"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func makeTestCommits(prefix string, n int) []history.Commit {
	rows := make([]history.Commit, n)
	for i := range rows {
		c := history.Commit{
			ID:      fmt.Sprintf("%s-%04d", prefix, i),
			Subject: fmt.Sprintf("%s commit %d", prefix, i),
			Author:  "Alice",
			Email:   "alice@example.invalid",
			Date:    "2026-12-22 10:00",
		}
		if i > 0 {
			c.Parents = []string{fmt.Sprintf("%s-%04d", prefix, i-1)}
		}
		rows[i] = c
	}
	return rows
}

func assertHistoryReleased(t *testing.T, label string, h *historyPage, p *detailPanel, d *diffView) {
	t.Helper()
	if !h.released {
		t.Fatalf("%s: historyPage.released is false", label)
	}
	if h.commits != nil || h.rows != nil || h.positions != nil || h.children != nil {
		t.Fatalf("%s: history data retained (commits=%d rows=%d pos=%d children=%d)",
			label, len(h.commits), len(h.rows), len(h.positions), len(h.children))
	}
	if h.formattedDates != nil || h.badges != nil || h.authorPool != nil || h.emailPool != nil || h.trail != nil {
		t.Fatalf("%s: history caches retained", label)
	}
	if h.search.matches != nil || h.search.matched != nil || h.search.bodyIDs != nil || h.search.bodyLoad != nil {
		t.Fatalf("%s: search caches retained", label)
	}
	if h.paging.job != nil || h.paging.count != nil {
		t.Fatalf("%s: paging state retained", label)
	}
	if h.list.Label != nil {
		t.Fatalf("%s: list Label closure retained", label)
	}
	if h.panel != nil || h.diff != nil {
		t.Fatalf("%s: panel or diff pointer retained on historyPage", label)
	}
	if p != nil && (p.files != nil || p.allTree != nil || p.snapshot != nil || p.load != nil || p.search.load != nil || p.search.results != nil) {
		t.Fatalf("%s: detailPanel retained data", label)
	}
	if d != nil && (d.raw != "" || d.source != nil || d.lineRuns != nil || d.pairRuns != nil || d.changes != nil || d.load != nil || d.blame.load != nil || d.reclaim != nil) {
		t.Fatalf("%s: diffView retained data", label)
	}
}

func TestCloseTabReleasesHistoryPage(t *testing.T) {
	t.Run("close last tab with stale callback", func(t *testing.T) {
		w := newWorkspace("", "dev", "")
		w.current.path = "repo-last"
		rows := makeTestCommits("last", 500)
		w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) {
			return history.Detail{}, nil
		})
		s := openSession(t, w)
		waitLabel(t, s, "last commit 0")
		if ok, err := s.Driver().ShortcutChord(ui.Primary, 'f'); err != nil || !ok {
			t.Fatalf("search shortcut: %v %v", ok, err)
		}
		if err := s.Type("commit 1"); err != nil {
			t.Fatal(err)
		}
		waitLabel(t, s, "last commit 1")

		// 保留旧绘制闭包、historyPage、detailPanel 和 diffView 引用
		staleView := w.history
		stalePage := w.hist
		stalePanel := stalePage.panel
		staleDiff := stalePage.diff
		staleDiff.raw = "+sample"
		staleDiff.source = parseSnapshot(staleDiff.raw)
		staleDiff.lineRuns, _ = buildUnifiedRuns(staleDiff.source)
		staleDiff.pairRuns, _ = buildSplitRuns(staleDiff.source)
		staleDiff.load = newPatchLoader()
		staleLabel := stalePage.list.Label

		clickLabel(t, s, "关闭 repo-last")
		waitLabel(t, s, "打开本地仓库")

		assertHistoryReleased(t, "last", stalePage, stalePanel, staleDiff)
		// 即使旧回调被再次调用也不能 panic
		staleView()
		if got := staleLabel(0); got != "" {
			t.Fatalf("stale list label returned %q", got)
		}
	})

	t.Run("close background tab keeps active tab intact", func(t *testing.T) {
		w := newWorkspace("", "dev", "")
		w.current.path = "repo-a"
		rowsA := makeTestCommits("alpha", 120)
		w.history = w.historyView(rowsA, func(context.Context, string, string) (history.Detail, error) {
			return history.Detail{}, nil
		})
		pageA := w.hist
		w.commit.message = "keep draft"

		w.newTab()
		w.current.path = "repo-b"
		rowsB := makeTestCommits("beta", 80)
		w.history = w.historyView(rowsB, func(context.Context, string, string) (history.Detail, error) {
			return history.Detail{}, nil
		})
		tabB := w.projectTab
		pageB := w.hist
		panelB := pageB.panel
		diffB := pageB.diff
		s := openSession(t, w)
		waitLabel(t, s, "beta commit 0")

		// 切回 repo-a，选中第 3 条提交并检查草稿保留，然后关闭后台的 repo-b
		clickLabel(t, s, "切换到 repo-a")
		waitLabel(t, s, "alpha commit 0")
		clickLabel(t, s, "alpha commit 3")
		waitLabel(t, s, "alpha-0003")
		if w.hist.list.Selected() != 3 || w.commit.message != "keep draft" {
			t.Fatalf("active tab lost state: sel=%d draft=%q", w.hist.list.Selected(), w.commit.message)
		}
		clickLabel(t, s, "关闭 repo-b")
		waitLabel(t, s, "alpha commit 0")

		assertHistoryReleased(t, "background", pageB, panelB, diffB)
		if tabB.history != nil || tabB.hist != nil || tabB.diff != nil {
			t.Fatalf("closed background tab still holds pointers")
		}
		if w.hist != pageA || w.hist.list.Selected() != 3 || w.commit.message != "keep draft" {
			t.Fatalf("closing background tab altered active tab")
		}
	})

	t.Run("close other tabs keeps target tab and discards stale load", func(t *testing.T) {
		w := newWorkspace("", "dev", "")
		w.current.path = "repo-keep"
		rowsKeep := makeTestCommits("keep", 60)
		w.history = w.historyView(rowsKeep, func(context.Context, string, string) (history.Detail, error) {
			return history.Detail{}, nil
		})
		tabKeep := w.projectTab
		pageKeep := w.hist
		w.commit.message = "draft-keep"

		w.newTab()
		w.current.path = "repo-other-1"
		w.history = w.historyView(makeTestCommits("other1", 40), func(context.Context, string, string) (history.Detail, error) {
			return history.Detail{}, nil
		})
		page1 := w.hist
		panel1 := page1.panel
		diff1 := page1.diff

		w.newTab()
		w.current.path = "repo-other-2"
		w.history = w.historyView(makeTestCommits("other2", 40), func(context.Context, string, string) (history.Detail, error) {
			return history.Detail{}, nil
		})
		page2 := w.hist
		panel2 := page2.panel
		diff2 := page2.diff

		started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
		w.load = ui.NewEffectKeyed(func(ctx context.Context, key request) ([]history.Commit, error) {
			if key.path == "repo-other-2" {
				close(started)
				defer close(done)
				select {
				case <-release:
				case <-t.Context().Done():
					return nil, ctx.Err()
				}
				return makeTestCommits("stale", 10), nil
			}
			return makeTestCommits("fresh", 10), nil
		})
		w.loading = true
		s := openSession(t, w)
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("stale load did not start")
		}

		w.closeOtherTabs(tabKeep)
		close(release)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("stale load did not finish")
		}
		waitLabel(t, s, "keep commit 0")
		clickLabel(t, s, "keep commit 2")
		waitLabel(t, s, "keep-0002")

		assertHistoryReleased(t, "other-1", page1, panel1, diff1)
		assertHistoryReleased(t, "other-2", page2, panel2, diff2)
		if w.hist != pageKeep || w.hist.list.Selected() != 2 || w.commit.message != "draft-keep" {
			t.Fatalf("closeOtherTabs corrupted kept tab: same=%t sel=%d draft=%q", w.hist == pageKeep, w.hist.list.Selected(), w.commit.message)
		}
	})
}

func TestReloadReleasesOldHistoryPage(t *testing.T) {
	t.Run("ten consecutive reloads only retain current page", func(t *testing.T) {
		w := newWorkspace("", "dev", "")
		w.current.path = "repo-reload"
		var round uint64
		w.load = ui.NewEffectKeyed(func(context.Context, request) ([]history.Commit, error) {
			round++
			return makeTestCommits(fmt.Sprintf("r%d", round), 30), nil
		})
		w.setHistory(makeTestCommits("r0", 30))
		s := openSession(t, w)
		waitLabel(t, s, "r0 commit 0")

		type held struct {
			page  *historyPage
			panel *detailPanel
			diff  *diffView
			view  func()
		}
		var olds []held
		for i := 1; i <= 10; i++ {
			olds = append(olds, held{
				page:  w.hist,
				panel: w.hist.panel,
				diff:  w.hist.diff,
				view:  w.history,
			})
			w.reload(fmt.Sprintf("r%d-0005", i-1))
			paint(t, s)
			waitLabel(t, s, fmt.Sprintf("r%d commit 0", i))
		}
		for i, o := range olds {
			assertHistoryReleased(t, fmt.Sprintf("reload-%d", i), o.page, o.panel, o.diff)
			o.view()
		}
		if w.hist == nil || w.hist.released || len(w.hist.commits) != 30 {
			t.Fatalf("current page invalid after 10 reloads")
		}
	})

	t.Run("reload preserves reachable selection and discards stale success or error", func(t *testing.T) {
		w := newWorkspace("", "dev", "")
		w.current.path = "repo-race"
		started1, release1, done1 := make(chan struct{}), make(chan struct{}), make(chan struct{})
		w.load = ui.NewEffectKeyed(func(ctx context.Context, key request) ([]history.Commit, error) {
			if key.sequence == 1 {
				close(started1)
				defer close(done1)
				select {
				case <-release1:
				case <-t.Context().Done():
					return nil, ctx.Err()
				}
				return makeTestCommits("stale", 10), nil
			}
			return makeTestCommits("fresh", 15), nil
		})
		w.setHistory(makeTestCommits("init", 15))
		initial := w.hist
		w.reload("fresh-0007")
		s := openSession(t, w)
		select {
		case <-started1:
		case <-time.After(3 * time.Second):
			t.Fatal("first reload did not start")
		}
		// 再次刷新，seq=2 先返回；旧请求 seq=1 后返回也不能覆盖
		w.reload("fresh-0007")
		paint(t, s)
		waitLabel(t, s, "fresh-0007")
		close(release1)
		select {
		case <-done1:
		case <-time.After(3 * time.Second):
			t.Fatal("stale reload did not finish")
		}
		waitLabel(t, s, "fresh commit 0")
		assertHistoryReleased(t, "initial", initial, nil, nil)
		if got := w.hist.selected().ID; got != "fresh-0007" {
			t.Fatalf("selected %q, want fresh-0007", got)
		}
	})

	t.Run("empty repository and failure retry release old page", func(t *testing.T) {
		w := newWorkspace("", "dev", "")
		w.current.path = "repo-empty"
		failNext := true
		returnEmpty := true
		w.load = ui.NewEffectKeyed(func(context.Context, request) ([]history.Commit, error) {
			if failNext {
				failNext = false
				return nil, context.DeadlineExceeded
			}
			if returnEmpty {
				return nil, nil
			}
			return makeTestCommits("nonempty", 5), nil
		})
		w.setHistory(makeTestCommits("old", 10))
		oldPage := w.hist
		oldPanel := oldPage.panel
		oldDiff := oldPage.diff

		s := openSession(t, w)
		waitLabel(t, s, "old commit 0")

		// 失败刷新：旧页释放，错误可重试
		w.reload("old-0002")
		paint(t, s)
		waitLabel(t, s, "读取超时，请检查仓库路径后重试。")
		assertHistoryReleased(t, "old-before-error", oldPage, oldPanel, oldDiff)

		// 重试得到空仓库：创建 empty page
		clickLabel(t, s, "重试")
		waitLabel(t, s, "创建首次提交")
		if w.commit.empty == nil || w.hist != nil {
			t.Fatalf("expected empty page, got empty=%v hist=%v", w.commit.empty, w.hist)
		}
		emptyPage := w.commit.empty

		// 再次刷新转为非空仓库：释放 empty page
		returnEmpty = false
		w.reload("")
		paint(t, s)
		waitLabel(t, s, "nonempty commit 0")
		assertHistoryReleased(t, "empty-page", emptyPage, nil, nil)
	})

	t.Run("normal tab switch does not release history page", func(t *testing.T) {
		w := newWorkspace("", "dev", "")
		w.current.path = "repo-1"
		w.setHistory(makeTestCommits("one", 10))
		page1 := w.hist
		w.newTab()
		w.current.path = "repo-2"
		w.setHistory(makeTestCommits("two", 10))
		page2 := w.hist
		s := openSession(t, w)
		waitLabel(t, s, "two commit 0")
		clickLabel(t, s, "切换到 repo-1")
		waitLabel(t, s, "one commit 0")
		clickLabel(t, s, "切换到 repo-2")
		waitLabel(t, s, "two commit 0")
		if page1.released || page2.released {
			t.Fatalf("normal tab switch released history page: p1=%v p2=%v", page1.released, page2.released)
		}
	})
}

func TestCloseFullHistoryHeapRelease(t *testing.T) {
	const total = 27154
	rows := make([]history.Commit, total)
	for i := range total {
		c := history.Commit{
			ID:      fmt.Sprintf("%040x", i+1),
			Subject: fmt.Sprintf("chore: update module %d component", i),
			Author:  "Developer Name",
			Email:   "dev@example.invalid",
			Date:    "2026-12-22 10:00",
		}
		if i+1 < total {
			c.Parents = []string{fmt.Sprintf("%040x", i+2)}
		}
		rows[i] = c
	}
	var heldViews []func()
	w := newWorkspace("", "dev", "")
	w.load = ui.NewEffectKeyed(func(context.Context, request) ([]history.Commit, error) {
		cloned := make([]history.Commit, len(rows))
		copy(cloned, rows)
		return cloned, nil
	})
	w.open("full-repo-1")
	s := openSession(t, w)
	var beforeHeap, afterHeap uint64
	for round := 1; round <= 4; round++ {
		if round > 1 {
			w.open(fmt.Sprintf("full-repo-%d", round))
			if err := s.Resize(1120+round, 740); err != nil {
				t.Fatal(err)
			}
		}
		waitLabel(t, s, "chore: update module 0")
		heldViews = append(heldViews, w.history)
		if round == 1 {
			runtime.GC()
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			beforeHeap = ms.HeapAlloc
		}
		clickLabel(t, s, fmt.Sprintf("关闭 full-repo-%d", round))
		waitLabel(t, s, "打开本地仓库")
	}
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	afterHeap = ms.HeapAlloc
	t.Logf("4x close 27,154-commit history (old closures still held): peakSample=%.2f MiB afterCloseHeap=%.2f MiB",
		float64(beforeHeap)/(1024*1024), float64(afterHeap)/(1024*1024))
	for _, fn := range heldViews {
		fn()
	}
	runtime.KeepAlive(heldViews)
}
