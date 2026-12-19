package workbench

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestColumnDrag(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "demo"
	w.columns.preferred.date = 180
	rows := make([]history.Commit, 100)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprint(i), Parents: []string{fmt.Sprint(i + 100)}, Subject: fmt.Sprintf("row %03d", i), Author: "Ada", Date: "2025-01-02 03:04", Refs: "origin/test"}
	}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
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
	waitLabel(t, s, "轨道 1–11 / 100")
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
	waitLabel(t, s, "轨道 1–10 / 100")
	if w.columns.preferred.graph != 0 || w.columns.preferred.refs != widths.refs {
		t.Fatal("unexpected reset")
	}
}

func TestQuickBarCentered(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "demo"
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
		if delta := left.Bounds.X + end - float32(width); delta < -1 || delta > 1 || end >= settings.Bounds.X {
			t.Errorf("width %d: actions [%g, %g], settings at %g", width, left.Bounds.X, end, settings.Bounds.X)
		}
	}
	check(1440, "Undo", "定位 HEAD")
	check(860, "Undo", "定位 HEAD")
	for i := range w.quick.items {
		w.quick.items[i].Visible = true
	}
	check(540, "Undo", "打开仓库")
	check(880, "Undo", "打开仓库")
	w.quick.items = []quickItem{{"刷新", true}, {"Pull", false}, {"Push", true}}
	check(1120, "刷新", "Push")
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
	clickLabel(t, s, "Undo")
	waitLabel(t, s, "one")
	clickLabel(t, s, "Redo")
	waitLabel(t, s, "two")
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("details"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "one")
	clickLabel(t, s, "自定义快捷栏")
	clickLabel(t, s, "下移 Undo")
	clickLabel(t, s, "Pull")
	clickLabel(t, s, "保存")
	restored := newWorkspace("", "dev", file)
	if restored.quick.items[0].Name != "Redo" || restored.quick.items[2].Visible {
		t.Fatalf("settings: %+v", restored.quick.items)
	}
}

func TestLocalAvatar(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "input.png")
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
	a := avatarBook{dir: filepath.Join(dir, "avatars")}
	a.load()
	if err := a.set("Ada@example.org", path); err != nil {
		t.Fatal(err)
	}
	a.load()
	if a.images[a.path("ada@example.org")].Width != 80 {
		t.Fatal("missing photo")
	}
	if err := a.set("ada@example.org", ""); err != nil {
		t.Fatal(err)
	}
	a.load()
	if len(a.images) != 0 {
		t.Fatal("photo still stored")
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
	checkHeader := func(columns ...string) {
		t.Helper()
		settings, err := s.Locate("历史列设置")
		if err != nil {
			t.Fatal(err)
		}
		search, err := s.Locate("搜索提交信息")
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range columns {
			waitLabel(t, s, name)
			for _, label := range s.Snapshot().Labels {
				if label.Value == name && (settings.Bounds.Right() > label.Bounds.X || search.Bounds.X <= label.Bounds.X) {
					t.Fatalf("header order: settings %v, %s %v, search %v", settings.Bounds, name, label.Bounds, search.Bounds)
				}
			}
		}
	}
	checkHeader("分支 / 标签", "时间")
	menu := func(name string) {
		t.Helper()
		clickLabel(t, s, "历史列设置")
		clickLabel(t, s, name)
	}
	menu("SHA")
	waitLabel(t, s, "SHA")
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
	checkHeader("SHA")
	clickLabel(t, s, "搜索提交信息")
	if err := s.Type("sample"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "1 / 1")
	menu("恢复默认列")
	waitLabel(t, s, "提交图")
}
