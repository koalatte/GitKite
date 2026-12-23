package workbench

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func TestCommitSearchScope(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "search-scope"
	rows := makeTestCommits("scope", 8)
	rows[1].Subject = "message abcdef"
	rows[2].Author = "Abcdef"
	rows[3].Email = "abcdef@example.invalid"
	rows[4].ID = "abcdef1234567890"
	rows[5].Refs = "abcdef"
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	if err := s.Resize(540, 640); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("ABCDEF"); err != nil {
		t.Fatal(err)
	}
	check := func(want ...int) {
		t.Helper()
		if err := s.WaitFor(func(app.Snapshot) bool {
			return slices.Equal(w.hist.search.matches, want) && w.hist.selected().ID == rows[want[0]].ID
		}, time.Second); err != nil {
			t.Fatalf("want %v, got %v selected %s", want, w.hist.search.matches, w.hist.selected().ID)
		}
	}
	check(1)
	clickLabel(t, s, "搜索范围")
	clickLabel(t, s, "用户")
	check(2, 3)
	if w.hist.search.bodyLoad != nil || w.hist.search.bodyIDs != nil {
		t.Fatal("user search retained message query")
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "2 / 2")
	if err := s.Keys("shift+enter"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "1 / 2")
	if err := s.Keys("shift+enter"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "2 / 2")
	old := w.hist
	clickLabel(t, s, "新建标签页")
	waitLabel(t, s, "打开本地仓库")
	if old.search.matches != nil || old.search.matched != nil || old.search.bodyLoad != nil {
		t.Fatal("background tab retained search results")
	}
	if err := s.Keys("ctrl+tab"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "2 / 2")
	if w.hist.selected().ID != rows[3].ID {
		t.Fatal("reactivation changed selection")
	}
	clickLabel(t, s, "搜索范围")
	clickLabel(t, s, "ID")
	check(4)
	if w.hist.search.bodyLoad != nil {
		t.Fatal("ID search started a message query")
	}
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	if w.hist.search.open || w.hist.search.matches != nil {
		t.Fatal("Esc should close and release search")
	}
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("abcdef"); err != nil {
		t.Fatal(err)
	}
	check(1)
}

func TestSearchLateBodyMatches(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "token in subject")
	git("commit", "--allow-empty", "-m", "newer commit", "-m", "token in body")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "newer commit")
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("token"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "2 / 2")
	if w.hist.selected().Subject != "token in subject" || !slices.Equal(w.hist.search.matches, []int{0, 1}) {
		t.Fatal("late body match moved the selection or duplicated the subject match")
	}
	clickLabel(t, s, "下一条")
	waitLabel(t, s, "1 / 2")
	if w.hist.selected().Subject != "newer commit" {
		t.Fatal("next did not wrap to the body match")
	}
	clickLabel(t, s, "上一条")
	waitLabel(t, s, "2 / 2")
	if w.hist.selected().Subject != "token in subject" {
		t.Fatal("previous did not wrap to the subject match")
	}
}

func TestSearchProgressWithoutInput(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = t.TempDir()
	rows := makeTestCommits("item", 100000)
	for i := range rows {
		rows[i].Parents = nil
	}
	rows[len(rows)-1].Subject = "only last matches"
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("only last"); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(func(app.Snapshot) bool {
		return w.hist.selected().ID == rows[len(rows)-1].ID
	}, 3*time.Second); err != nil {
		t.Fatalf("scanned %d of %d", w.hist.search.scanned, len(rows))
	}
}

func TestSearchBatchPerformanceAndRelease(t *testing.T) {
	const total = 27154
	commits := make([]history.Commit, total)
	for i := range total {
		commits[i] = history.Commit{
			ID:      fmt.Sprintf("%040x", i+1),
			Subject: fmt.Sprintf("chore: update module %d component", i),
			Author:  "Developer Name",
			Email:   "dev@example.invalid",
			Date:    "2026-12-22 10:00",
		}
	}

	for _, q := range []string{"a", "zzqq_unmatched_zz"} {
		var fullScan commitSearch
		start := time.Now()
		fullScan.scanBatch(commits, q, len(commits), time.Hour)
		full := time.Since(start)
		// 开发机以单批 P95 ≤ 4ms 为目标；慢速托管 runner 按同机整段同步扫描耗时缩放，
		// 仍要求单批不接近整段扫描耗时。
		budget := max(4*time.Millisecond, full/2)
		var s commitSearch
		var times []time.Duration
		for range 9 {
			s.clearResults()
			for s.scanned < len(commits) {
				start := time.Now()
				s.scanBatch(commits, q, searchBatchLimit, searchBatchBudget)
				times = append(times, time.Since(start))
			}
		}
		slices.Sort(times)
		p95 := times[(len(times)*95+99)/100-1]
		t.Logf("query=%q commits=%d batches=%d matches=%d batchP95=%v fullScan=%v budget=%v", q, total, len(times), len(s.matches), p95, full, budget)
		if p95 > budget {
			t.Fatalf("query=%q batch P95 %v exceeds %v budget (full scan %v)", q, p95, budget, full)
		}
	}

	// 验证零分配 ASCII 大小写不敏感匹配等价性
	c := history.Commit{Subject: "Fix: Handle UTF-8 中文", Author: "Alice", Email: "alice@ex.com", ID: "ABCDEF", Refs: "HEAD -> main"}
	for _, tc := range []struct {
		scope searchScope
		q     string
		want  bool
	}{
		{searchMessage, "fix:", true},
		{searchMessage, "utf-8", true},
		{searchUser, "alice", true},
		{searchID, "abcdef", true},
		{searchMessage, "head ->", false},
		{searchMessage, "中文", true},
		{searchMessage, "missing", false},
	} {
		if got := tc.scope.matches(c, tc.q); got != tc.want {
			t.Fatalf("%s matches(%q) = %v, want %v", tc.scope.label(), tc.q, got, tc.want)
		}
	}
	if !searchUser.matches(history.Commit{Author: "İpek"}, "ipek") || !searchUser.matches(history.Commit{Author: "Kevin"}, "kevin") {
		t.Fatal("Unicode author did not match lower-case query")
	}

	// 验证清空、Esc、切库取消释放缓存且保留历史与选择，以及反向跳转和相同词重搜
	w := newWorkspace("", "dev", "")
	w.current.path = "repo-search"
	rows := makeTestCommits("srch", 100)
	rows[10].Subject = "alpha hit one"
	rows[40].Subject = "alpha hit two"
	rows[70].Subject = "no match here"
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	waitLabel(t, s, "srch commit 0")
	clickLabel(t, s, "srch commit 5")
	waitLabel(t, s, "srch-0005")

	// 打开搜索并输入，验证命中与反向跳转
	if ok, err := s.Driver().ShortcutChord(ui.Primary, 'f'); err != nil || !ok {
		t.Fatalf("ctrl+f failed: %v %v", ok, err)
	}
	if err := s.Type("alpha hit"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "1 / 2")
	clickLabel(t, s, "上一条")
	waitLabel(t, s, "2 / 2")
	waitLabel(t, s, "srch-0040")

	// 无命中词
	w.hist.search.query = "zzqq_unmatched_zz"
	waitLabel(t, s, "无结果")

	// 相同词重搜不会重复扫描
	scanned := w.hist.search.scanned
	waitLabel(t, s, "无结果")
	if w.hist.search.scanned != scanned {
		t.Fatalf("same query rescanned: %d -> %d", scanned, w.hist.search.scanned)
	}

	// 输入框只留一个操作，先清空关键词，再收起搜索。
	selectedBefore := w.hist.selected().ID
	if _, err := s.Locate("关闭提交搜索"); err == nil {
		t.Fatal("both clear and close actions are visible")
	}
	clickLabel(t, s, "清除搜索")
	if !w.hist.search.open || w.hist.search.query != "" || w.hist.search.matches != nil || w.hist.search.bodyLoad != nil {
		t.Fatal("clear should release matches and keep the field open")
	}
	if _, err := s.Locate("清除搜索"); err == nil {
		t.Fatal("an empty search still shows the clear action")
	}
	clickLabel(t, s, "关闭提交搜索")
	if w.hist.search.open {
		t.Fatal("empty field action did not close search")
	}
	waitLabel(t, s, "srch commit 0")
	if w.hist.search.matches != nil || w.hist.search.matched != nil || w.hist.search.bodyIDs != nil || w.hist.search.bodyLoad != nil {
		t.Fatalf("closing search retained caches")
	}
	if w.hist.selected().ID != selectedBefore || len(w.hist.commits) != len(rows) {
		t.Fatalf("closing search altered selection or history")
	}
}
