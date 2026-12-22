package workbench

import (
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"gitkite/internal/history"
)

func TestPanelDrag(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = t.TempDir()
	var refs history.References
	for i := range 24 {
		refs.Local = append(refs.Local, history.Reference{Name: fmt.Sprintf("local-%d", i), ID: "first"})
		refs.Remote = append(refs.Remote, history.Reference{Name: fmt.Sprintf("remote-%d", i), ID: "second"})
		refs.Tags = append(refs.Tags, history.Reference{Name: fmt.Sprintf("v%d", i), ID: "first"})
	}
	w.nav.setData(navigationData{refs: refs})
	w.history = w.historyView([]history.Commit{{ID: "first", Subject: "initial"}, {ID: "second", Subject: "next commit"}}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{Body: strings.Repeat("description ", 80), Files: []history.Change{{Path: "notes.txt", Status: "M"}}}, nil
	})
	s := openSession(t, w)
	resize := func(width, height int) {
		t.Helper()
		if err := s.Resize(width, height); err != nil {
			t.Fatal(err)
		}
	}
	bounds := func(name string) gfx.Rect {
		t.Helper()
		hit, err := s.Locate(name)
		if err != nil {
			t.Fatal(err)
		}
		return hit.Bounds
	}
	drag := func(label string, dx, dy float32) {
		t.Helper()
		b := bounds(label)
		x, y := b.X+b.Width/2, b.Y+b.Height/2
		if err := s.Press(x, y); err != nil {
			t.Fatal(err)
		}
		if err := s.Move(x+dx, y+dy); err != nil {
			t.Fatal(err)
		}
		if err := s.Release(x+dx, y+dy); err != nil {
			t.Fatal(err)
		}
	}
	resize(1840, 900)
	waitLabel(t, s, "notes.txt")
	if _, err := s.Locate("分支标签水平滚动条"); err == nil {
		t.Fatal("empty references have a scrollbar")
	}
	clickLabel(t, s, "next commit")
	waitLabel(t, s, "second")
	const left, right = "调整左栏宽度", "调整详情宽度"
	drag(left, 620, 0)
	wide := bounds(left).X
	wideGraph := bounds("调整提交图列宽")
	if wide < 840 || bounds(right).X < wide+270 {
		t.Fatalf("three panes: %v %v", wide, bounds(right))
	}
	resize(1100, 820)
	if panel := bounds(right); panel.X < bounds(left).Right()+260 || panel.Right() > 1100-260 {
		t.Fatalf("panes clipped after shrinking: %v", panel)
	}
	resize(1840, 900)
	graph := bounds("调整提交图列宽")
	if bounds(left).X != wide || graph.X != wideGraph.X || graph.Right() > bounds(right).X {
		t.Fatalf("sidebar or columns failed to restore: %v -> %v", wideGraph, graph)
	}
	drag(left, -wide+48, 0)
	if w.nav.visible(1840) {
		t.Fatal("sidebar not collapsed")
	}
	clickLabel(t, s, "展开左栏")
	if got := bounds(left).X; got != wide {
		t.Fatalf("left width lost: %v -> %v", wide, got)
	}
	drag(left, -620, 0)
	drag(right, -320, 0)
	rightX := bounds(right).X
	if 1840-rightX < 780 {
		t.Fatalf("detail still capped: %v", rightX)
	}
	drag(right, 1800-rightX, 0)
	if !w.hideDetail {
		t.Fatal("detail not collapsed")
	}
	clickLabel(t, s, "展开详情")
	if got := bounds(right).X; got != rightX {
		t.Fatalf("detail width lost: %v -> %v", rightX, got)
	}
	checkHeight := func(label string, dy float32) {
		t.Helper()
		before := bounds(label).Y
		drag(label, 0, dy)
		if move := bounds(label).Y - before; move < dy-2 || move > dy+2 {
			t.Fatalf("%s moved %v, want %v (start %v)", label, move, dy, before)
		}
	}
	clickLabel(t, s, "全部展开引用")
	checkHeight("调整本地分支高度", -68)
	checkHeight("调整远端分支高度", -40)
	checkHeight("调整本地分支高度", 80)
	drag("调整本地分支高度", 0, 900)
	if tag := bounds("v0"); tag.Bottom() > 900-28 {
		t.Fatalf("tag clipped at maximum local list height: %v", tag)
	}
	drag("调整本地分支高度", 0, -250)
	if tag := bounds("v0"); tag.Bottom() > 900-28 {
		t.Fatalf("tag clipped: %v", tag)
	}
	checkHeight("调整提交详情与文件高度", -80)
	checkHeight("调整提交详情与文件高度", 160)
	waitLabel(t, s, "notes.txt")
	resize(540, 820)
	checkHeight("调整历史与详情高度", -75)
	clickLabel(t, s, "展开提交详情")
	checkHeight("调整提交详情与文件高度", 60)
	waitLabel(t, s, "notes.txt")
	resize(540, 510)
	if row := bounds("notes.txt"); row.Bottom() > 510-28 {
		t.Fatalf("file clipped: %v", row)
	}
	clickLabel(t, s, "搜索提交信息")
	clickLabel(t, s, "搜索变更文件")
	if row := bounds("notes.txt"); row.Bottom() > 510-28 {
		t.Fatalf("file clipped with both searches: %v", row)
	}
	if err := s.Type("notes"); err != nil {
		t.Fatal(err)
	}
	// The temporary directory has no Git history. Path matches stay visible on fallback.
	waitLabel(t, s, "内容搜索失败")
	if row := bounds("notes.txt"); row.Bottom() > 510-28 {
		t.Fatalf("search result clipped: %v", row)
	}
	clickLabel(t, s, "关闭内容搜索")
	clickLabel(t, s, "关闭提交搜索")
	resize(1840, 900)
	waitLabel(t, s, "second")
}

func TestHistoryDateUsesSearchSpace(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.english = true
	w.current.path = "demo"
	rows := make([]history.Commit, 80)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprint(i), Subject: fmt.Sprintf("row %d", i), Date: "2025-01-02 07:49"}
	}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	// The graph divider can cover the header's center with some system fonts.
	for _, width := range []int{1120, 1440, 1456, 540} {
		if err := s.Resize(width, 740); err != nil {
			t.Fatal(err)
		}
		header, err := s.LocateNode("Commit history header")
		if err != nil {
			t.Fatal(err)
		}
		search, err := s.Locate("Search commits")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, label := range s.Snapshot().Labels {
			if label.Value == "Date" && label.Bounds.Right() > search.Bounds.X {
				t.Error("date header overlaps search")
			}
			if label.Value == rows[0].Date && label.Bounds.X < header.Bounds.Right() {
				found = true
				if gap := header.Bounds.Right() - label.Bounds.Right(); gap < 10 || gap > 26 {
					t.Errorf("width %d: date leaves %g px at right edge", width, gap)
				}
				break
			}
		}
		if !found {
			t.Errorf("width %d: date missing", width)
		}
	}
	// Reproduce a list of short timestamps with the scrollbar visible.
	date := time.Now().Format(isoDate)
	for i := range rows {
		rows[i].Date = date + " 07:49"
	}
	// Proportional digits give 07:49 and the layout sample 12:58 different widths.
	rows[1].Date = date + " 12:58"
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	if err := s.Resize(1120, 740); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "Today  07:49")
	header, err := s.LocateNode("Commit history header")
	if err != nil {
		t.Fatal(err)
	}
	divider, err := s.Locate("Resize date column")
	if err != nil {
		t.Fatal(err)
	}
	// Allow the 68 px column minimum or the measured text plus 4 px of padding.
	snapshot := s.Snapshot()
	for i, label := range snapshot.Texts {
		if label.Value == "Today  12:58" && label.Bounds.X < header.Bounds.Right() {
			span := header.Bounds.Right() - divider.Bounds.Right()
			want := max(68, snapshot.TextWidths[i]+4) + historyRight
			if span < want-1 || span > want+1 {
				t.Errorf("today-only history reserved %g px for time and scrollbar, want %g", span, want)
			}
			return
		}
	}
	t.Fatal("today's timestamp missing from history")
}

func TestColumnDrag(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "demo"
	w.columns.showAuthor, w.columns.showDate = true, true
	w.columns.preferred.date = 180
	rows := make([]history.Commit, 100)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprint(i), Parents: []string{fmt.Sprint(i + 100)}, Subject: fmt.Sprintf("row %03d", i), Author: "Ada", Date: "2025-01-02 03:04", Refs: "origin/test"}
	}
	h := w.newHistoryPage(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	w.history = func() { h.view(w) }
	s := openSession(t, w)
	if err := s.Resize(1900, 900); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"调整分支标签列宽", "调整提交图列宽", "调整作者列宽", "调整时间列宽"} {
		grip, err := s.Locate(label)
		if err != nil {
			t.Fatal(err)
		}
		x, y := grip.Bounds.X+4, grip.Bounds.Y+12
		if err := s.Press(x, y); err != nil {
			t.Fatal(err)
		}
		if err := s.Move(x+32, y); err != nil {
			t.Fatal(err)
		}
		if err := s.Release(x+32, y); err != nil {
			t.Fatal(err)
		}
		next, err := s.Locate(label)
		if err != nil || next.Bounds.X < grip.Bounds.X+20 {
			t.Fatalf("%s %v -> %v (%v)", label, grip.Bounds, next.Bounds, err)
		}
	}
	checkLanes(t, h, 1, 15, 100)
	divider, err := s.Locate("调整时间列宽")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"时间", rows[0].Date} {
		waitLabel(t, s, name)
		for _, label := range s.Snapshot().Labels {
			if label.Value == name {
				if dx := label.Bounds.X - divider.Bounds.Right(); dx < -1 || dx > 1 {
					t.Errorf("%s starts %g px from time column left edge", name, dx)
				}
				break
			}
		}
	}
	widths := w.columns.preferred
	clickLabel(t, s, "新建标签页")
	if w.columns.preferred != (columnWidths{}) {
		t.Fatal("columns shared between tabs")
	}
	clickLabel(t, s, "切换到 demo")
	if w.columns.preferred != widths {
		t.Fatal("column settings lost")
	}
	if err := s.DoubleClickLabel("调整提交图列宽"); err != nil {
		t.Fatal(err)
	}
	checkLanes(t, h, 1, 13, 100)
	if w.columns.preferred.graph != 0 || w.columns.preferred.refs != widths.refs {
		t.Fatal("unexpected reset")
	}
}

func TestQuickBarCentered(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = strings.Repeat("long-project", 12)
	w.nav.setData(navigationData{checkout: history.Checkout{Branch: strings.Repeat("feature/long-name", 10)}})
	w.history = w.historyView([]history.Commit{{ID: "one"}}, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	check := func(width int, first, last string) {
		t.Helper()
		if err := s.Resize(width, 740); err != nil {
			t.Fatal(err)
		}
		left, err := s.LocateNode(first)
		if err != nil {
			t.Fatal(err)
		}
		right, err := s.Locate(last)
		if err != nil {
			t.Fatal(err)
		}
		settings, err := s.Locate("自定义快捷栏")
		if err != nil {
			t.Fatal(err)
		}
		end := right.Bounds.X + right.Bounds.Width
		branch, err := s.Locate("选择分支")
		if err != nil || branch.Bounds.Right() > left.Bounds.X || branch.Bounds.Width < 44 {
			t.Fatalf("width %d: branch %v, first action %v, %v", width, branch.Bounds, left.Bounds, err)
		}
		repo, err := s.Locate("选择仓库")
		if err != nil || repo.Bounds.Right() > branch.Bounds.X || repo.Bounds.Width < 24 {
			t.Fatalf("width %d: repo %v, branch %v, %v", width, repo.Bounds, branch.Bounds, err)
		}
		if delta := left.Bounds.X + end - float32(width); delta < -1 || delta > 1 || end >= settings.Bounds.X {
			t.Errorf("width %d: actions [%g, %g], settings at %g", width, left.Bounds.X, end, settings.Bounds.X)
		}
	}
	for _, width := range []int{1440, 1120, 860, 540} {
		check(width, "后退", "定位")
		check(width, "提交", "分支")
		var end float32
		hits := s.Snapshot().Hits
		for _, label := range []string{"后退", "前进", "拉取", "推送", "提交", "分支", "贮藏", "弹出", "刷新", "定位"} {
			i := slices.IndexFunc(hits, func(button gfx.Hit) bool {
				return button.Label == label && button.Bounds.Y >= titleHeight && button.Bounds.Y < titleHeight+50
			})
			if i < 0 || hits[i].Bounds.X < end {
				t.Fatalf("width %d: missing or misplaced toolbar action %q", width, label)
			}
			end = hits[i].Bounds.Right()
		}
	}
	for i := range w.quick.items {
		w.quick.items[i].Visible = true
	}
	check(540, "后退", "复制编号")
	check(880, "后退", "复制编号")
	w.commit.state = &history.Worktree{Count: 33}
	check(1440, "后退", "复制编号")
	waitLabel(t, s, "提交")
	waitLabel(t, s, "33")
	w.commit.state = nil
	w.quick.items = []quickItem{{"刷新", true}, {"Pull", false}, {"Push", true}}
	check(1120, "刷新", "推送")
}

func TestQuickBarLegacyCommit(t *testing.T) {
	dir := t.TempDir()
	config := []byte(`[{"Name":"Push","Visible":true},{"Name":"Branch","Visible":true},{"Name":"Undo","Visible":false}]`)
	if err := os.WriteFile(filepath.Join(dir, "toolbar.json"), config, 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", filepath.Join(dir, "recent.json"))
	want := []quickItem{{"Push", true}, {"提交", true}, {"Branch", true}, {"Undo", false}}
	if len(w.quick.items) != len(defaultTools) || !slices.Equal(w.quick.items[:len(want)], want) {
		t.Fatalf("legacy settings: %v", w.quick.items)
	}
}

func TestMouseHistoryNavigation(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "demo"
	rows := []history.Commit{
		{ID: "id-a", Subject: "first"}, {ID: "id-b", Subject: "second"},
		{ID: "id-c", Subject: "third"}, {ID: "id-d", Subject: "fourth"},
	}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	// Press over a different row to catch accidental primary clicks.
	hit, err := s.Locate("fourth")
	if err != nil {
		t.Fatal(err)
	}
	press := func(button gfx.PointerButton) {
		t.Helper()
		if err := s.Driver().ClickButton(hit.Bounds.X+5, hit.Bounds.Y+5, button); err != nil {
			t.Fatal(err)
		}
	}
	clickLabel(t, s, "third")
	clickLabel(t, s, "second")
	press(gfx.PointerButtonBack)
	waitLabel(t, s, "id-c")
	clickLabel(t, s, "前进")
	waitLabel(t, s, "id-b")
	clickLabel(t, s, "自定义快捷栏")
	press(gfx.PointerButtonBack)
	clickLabel(t, s, "后退")
	clickLabel(t, s, "前进")
	clickLabel(t, s, "保存")
	if w.quick.items[0].Visible || w.quick.items[1].Visible {
		t.Fatal("navigation buttons still visible")
	}
	waitLabel(t, s, "id-b")
	w.writing = true
	press(gfx.PointerButtonBack)
	w.writing = false
	waitLabel(t, s, "id-b")
	press(gfx.PointerButtonBack)
	waitLabel(t, s, "id-c")
	clickLabel(t, s, "新建标签页")
	press(gfx.PointerButtonForward)
	clickLabel(t, s, "切换到 demo")
	waitLabel(t, s, "id-c")
	press(gfx.PointerButtonBack)
	press(gfx.PointerButtonBack)
	waitLabel(t, s, "id-a")
	press(gfx.PointerButtonForward)
	waitLabel(t, s, "id-c")
	clickLabel(t, s, "fourth")
	press(gfx.PointerButtonForward)
	waitLabel(t, s, "id-d")
}

func TestQuickBarSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "recent.json")
	w := newWorkspace("", "dev", file)
	w.current.path = "demo"
	rows := []history.Commit{{ID: "one", Subject: "first", Body: "details"}, {ID: "two", Subject: "second", Author: "Ada"}}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	clickLabel(t, s, "second")
	waitLabel(t, s, "two")
	clickLabel(t, s, "后退")
	waitLabel(t, s, "one")
	clickLabel(t, s, "前进")
	waitLabel(t, s, "two")
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("details"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "one")
	clickLabel(t, s, "自定义快捷栏")
	clickLabel(t, s, "下移 后退")
	clickLabel(t, s, "拉取")
	clickLabel(t, s, "保存")
	restored := newWorkspace("", "dev", file)
	if restored.quick.items[0].Name != "Redo" || restored.quick.items[2].Visible || restored.quick.items[4].Name != "提交" {
		t.Fatalf("settings: %+v", restored.quick.items)
	}
}

func TestCommitMenuWithoutAvatarPicker(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "demo"
	rows := []history.Commit{{ID: "abc", Subject: "sample", Author: "Ada", Email: "ada@example.org"}}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	if err := s.RightClickLabel("sample"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "复制邮箱")
	for _, label := range []string{"设置作者头像", "移除作者头像"} {
		if _, err := s.Locate(label); err == nil {
			t.Fatalf("commit menu still has %s", label)
		}
	}
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "sample")
	if _, opened := s.Driver().LastOpenFilesRequest(); opened {
		t.Fatal("unexpected avatar file picker")
	}
}

func TestLocalAvatar(t *testing.T) {
	dir := t.TempDir()
	const email = "ada@example.org"
	// Simulate an avatar saved by a version that supported local overrides.
	folder := filepath.Join(dir, "avatars")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, fmt.Sprintf("%x.png", sha256.Sum256([]byte(email))))
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 10, 20))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", filepath.Join(dir, "recent.json"))
	if photo := w.authorPhoto("Ada@example.org"); photo.Width != 0 {
		t.Fatal("legacy local override still active")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("legacy avatar file should be preserved", err)
	}
}

func TestHistoryColumnMenu(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "sample")
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	if err := s.Resize(1440, 820); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "提交图")
	checkDefaults := func() {
		t.Helper()
		for _, name := range []string{"分支 / 标签", "提交图", "提交信息"} {
			waitLabel(t, s, name)
		}
		for _, name := range []string{"调整作者列宽", "调整时间列宽"} {
			if _, err := s.Locate(name); err != nil {
				t.Error(err)
			}
		}
		if _, err := s.Locate("调整 SHA 列宽"); err == nil {
			t.Error("SHA visible by default")
		}
	}
	checkDefaults()
	if _, err := s.Locate("历史列设置"); err == nil {
		t.Fatal("column settings button still visible")
	}
	menu := func(name string) {
		t.Helper()
		header, err := s.LocateNode("提交历史表头")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.RightClick(header.Bounds.X+30, header.Bounds.Y+header.Bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		clickLabel(t, s, name)
	}
	// Check the original three-column layout after hiding both new defaults.
	menu("作者")
	menu("时间")
	for _, name := range []string{"调整作者列宽", "调整时间列宽"} {
		if _, err := s.Locate(name); err == nil {
			t.Errorf("column still visible: %s", name)
		}
	}
	refs, err := s.Locate("调整分支标签列宽")
	if err != nil {
		t.Fatal(err)
	}
	graph, err := s.Locate("调整提交图列宽")
	if err != nil || graph.Bounds.X-refs.Bounds.Right() < 300 {
		t.Errorf("single-lane graph too narrow: %v, %v, %v", refs.Bounds, graph.Bounds, err)
	}
	menu("作者")
	if _, err := s.Locate("调整作者列宽"); err != nil {
		t.Fatal(err)
	}
	menu("时间")
	if err := s.RightClickLabel("调整时间列宽"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "SHA")
	waitLabel(t, s, "SHA")
	search, err := s.Locate("搜索提交信息")
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range s.Snapshot().Labels {
		if label.Value == "SHA" && label.Bounds.Right() > search.Bounds.X {
			t.Fatal("search must be to the right of the last column")
		}
	}
	menu("提交图")
	if _, err := s.Locate("调整提交图列宽"); err == nil {
		t.Fatal("graph divider still visible")
	}
	menu("提交信息")
	menu("作者")
	menu("时间")
	menu("分支 / 标签")
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "SHA")
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("sample"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "1 / 1")
	menu("恢复默认列")
	checkDefaults()
}
