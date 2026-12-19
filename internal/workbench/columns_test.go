package workbench

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gitkite/internal/history"
)

func TestColumnDrag(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "demo"
	rows := make([]history.Commit, 100)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprint(i), Parents: []string{fmt.Sprint(i + 100)}, Subject: fmt.Sprintf("row %03d", i), Author: "Ada", Refs: "origin/test"}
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
