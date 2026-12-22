package workbench

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
	"gitkite/internal/history"
)

func TestCodeSettingsSizeButtons(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.settingsOpen, w.section = true, "差异查看器"
	s := openSession(t, w)
	for _, size := range [][2]int{{1440, 820}, {540, 510}} {
		if err := s.Resize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			label, symbol string
			want          int
		}{{"减小字号", "−", 12}, {"增大字号", "+", 13}} {
			button, ok := s.AccessByRole(gfx.RoleButton, tc.label)
			if !ok {
				t.Fatalf("missing accessible button %s", tc.label)
			}
			bounds := button.Bounds
			found := false
			for _, l := range s.Snapshot().Labels {
				if l.Value == tc.symbol && l.Bounds.X >= bounds.X && l.Bounds.Right() <= bounds.Right() {
					dx := l.Bounds.X + l.Bounds.Width/2 - bounds.X - bounds.Width/2
					dy := l.Bounds.Y + l.Bounds.Height/2 - bounds.Y - bounds.Height/2
					found = dx >= -1 && dx <= 1 && dy >= -1 && dy <= 1
				}
			}
			if !found {
				t.Fatalf("%v button %s missing centered symbol %q at %+v", size, tc.label, tc.symbol, bounds)
			}
			if err := s.Move(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			if err := s.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			waitLabel(t, s, tc.label)
			clickLabel(t, s, tc.label)
			if w.prefs.Code.Size != tc.want {
				t.Fatalf("after %s size=%d", tc.label, w.prefs.Code.Size)
			}
		}
	}
}

func TestCodeSettingsPreviewAndReload(t *testing.T) {
	file := filepath.Join(t.TempDir(), "recent.json")
	w := newWorkspace("", "test", file)
	s := openSession(t, w)
	for _, label := range []string{"设置", "差异查看器", "16 px", "舒展 1.75×", "8 空格", "代码等宽字体", "经典等宽"} {
		clickLabel(t, s, label)
	}
	want := codeSettings{Size: 16, Leading: 175, Tab: 8, Family: "@classic"}
	if got := newWorkspace("", "test", file).prefs.Code; got != want {
		t.Fatalf("restored %+v, want %+v", got, want)
	}
	added := codeLabel(t, s, "+        newValue()", 16)
	removed := codeLabel(t, s, "-        oldValue()", 16)
	if gap := added.Bounds.Y - removed.Bounds.Y; gap != 28 {
		t.Fatalf("preview row spacing %v", gap)
	}
	for _, key := range []rune{'=', '-', '0'} {
		if ok, err := s.Driver().ShortcutChord(ui.Ctrl|ui.Alt, key); err != nil || !ok {
			t.Fatalf("shortcut %c: %v, %v", key, ok, err)
		}
		switch key {
		case '=':
			want.Size++
		case '-':
			want.Size--
		case '0':
			want.Size = 13
		}
		if w.prefs.Code != want {
			t.Fatalf("after %c got %+v, want %+v", key, w.prefs.Code, want)
		}
	}
	clickLabel(t, s, "显示空白字符")
	clickLabel(t, s, "重置排版")
	if got := loadPreferences(file); got.Code != loadPreferences("").Code || !got.Whitespace {
		t.Fatalf("reset: %+v", got)
	}
	waitLabel(t, s, "+    newValue()")
}

func codeLabel(t *testing.T, s *headless.Session, value string, size float32) app.Label {
	t.Helper()
	for _, l := range s.Snapshot().Labels {
		if l.Value == value && l.Mono && l.MonoFace == gfx.MonoClassic && l.FontSize == size {
			return l
		}
	}
	t.Fatalf("missing classic monospace %q at %v px", value, size)
	return app.Label{}
}

func TestCodeSettingsLegacyAndInvalid(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "recent.json")
	for _, raw := range []string{
		`{"Light":true,"DiffMode":2,"Whitespace":true}`,
		`{"Light":true,"DiffMode":2,"Whitespace":true,"Code":{"Size":29,"Tab":3,"Leading":0,"Family":"@missing"}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		p := loadPreferences(file)
		if !p.Light || p.DiffMode != unifiedDiff || !p.Whitespace || p.Code != (codeSettings{Size: 13, Leading: 160, Tab: 4}) {
			t.Fatalf("legacy settings: %+v", p)
		}
	}
}

func TestCodeSettingsNarrowEnglish(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.english = true
	w.settingsOpen, w.section = true, "差异查看器"
	w.prefs.Scale = 120
	w.theme = w.prefs.theme()
	s := openSession(t, w)
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "Live preview")
	for _, name := range []string{"Reset typography", "Decrease font size", "Increase font size", "Line spacing"} {
		ctrl, err := s.Locate(name)
		if err != nil || ctrl.Bounds.X < 167 || ctrl.Bounds.Right() > 540 || ctrl.Bounds.Width < 25 {
			t.Fatalf("%s bounds %+v: %v", name, ctrl.Bounds, err)
		}
	}
	clickLabel(t, s, "Increase font size")
	clickLabel(t, s, "Line spacing")
	clickLabel(t, s, "Compact 1.45×")
	if w.prefs.Code.Size != 14 || w.prefs.Code.Leading != 145 {
		t.Fatalf("code settings: %+v", w.prefs.Code)
	}
	if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 320, DeltaY: 235, Precise: true}); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "Tab width")
	clickLabel(t, s, "2 spaces")
	clickLabel(t, s, "Code font")
	clickLabel(t, s, "Classic monospace")
	if w.prefs.Code.Tab != 2 || w.prefs.Code.Family != "@classic" {
		t.Fatalf("code settings: %+v", w.prefs.Code)
	}
}

func selectCodeAndCopy(t *testing.T, s *headless.Session, view *textview.View, line, from, to int, want string) {
	t.Helper()
	start, ok1 := view.PointOf(textview.Point{Line: line, Byte: from})
	end, ok2 := view.PointOf(textview.Point{Line: line, Byte: to})
	if !ok1 || !ok2 {
		t.Fatal("code row not visible")
	}
	if err := s.Press(start.X, start.Y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(end.X, end.Y); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(end.X, end.Y); err != nil {
		t.Fatal(err)
	}
	s.Driver().SetClipboard("")
	if ok, err := s.Driver().ShortcutChord(ui.Primary, 'c'); err != nil || !ok {
		t.Fatalf("copy: %v %v", ok, err)
	}
	if got := s.Driver().Clipboard(); got != want {
		t.Fatalf("clipboard %q, want %q (displayed %q)", got, want, view.Text())
	}
}

func TestCodeFontDiffAndSnapshot(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.prefs.Code = codeSettings{Family: "@classic", Size: 16, Leading: 175, Tab: 8}
	w.prefs.Whitespace = true
	d := w.newDiff()
	h := &historyPage{repo: "sample", diff: d, commits: []history.Commit{{ID: "id"}}}
	d.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "sample.go"}}
	d.load = ui.NewEffectKeyed(func(_ context.Context, key diffRequest) (history.Patch, error) {
		if key.file.ObjectID != "" {
			return history.Patch{Text: "\tA B\t中\nsecond\n"}, nil
		}
		return history.Patch{Text: "@@ -12345,2 +12345,2 @@\n first\n-\told\n+\tnew\n"}, nil
	})
	d.blame.enabled = true
	d.blame.result.new = history.Blame{{LineRange: history.LineRange{First: 12346, Last: 12346}, Author: "Ada", Date: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}}
	w.history = func() {
		if ui.Button("snapshot").Clicked() {
			h.openDiff("id", history.Change{Path: "sample.go", ObjectID: "abc"})
		}
		h.diffContent(w, ui.PageBounds().Width)
	}
	s := openSession(t, w)
	waitLabel(t, s, "+→       new")
	codeLabel(t, s, "+→       new", 16)
	codeLabel(t, s, "12346", 15)
	codeLabel(t, s, "2026/01/02  Ada", 16)
	row, ok := d.rightView.RowRect(1)
	hit, err := s.Locate("新行号 12346")
	if !ok || err != nil || hit.Bounds.Y != row.Y || hit.Bounds.Height != 28 || row.Height != 28 {
		t.Fatalf("row %+v gutter %+v, %v", row, hit.Bounds, err)
	}
	selectCodeAndCopy(t, s, &d.leftView, 1, 1, len("-→       old"), "\told")
	selectCodeAndCopy(t, s, &d.rightView, 1, 1, len("+→       ne"), "\tne")
	oldWidth := d.lineWidth
	for _, label := range []string{"设置", "差异查看器", "2 空格", "完成"} {
		clickLabel(t, s, label)
	}
	waitLabel(t, s, "+→ new")
	if got := d.rightView.Text(); got != "→ ne" || d.lineWidth >= oldWidth {
		t.Fatalf("selection %q, width %.1f -> %.1f", got, oldWidth, d.lineWidth)
	}
	clickLabel(t, s, "隐藏空白字符")
	if got := d.rightView.Text(); got != "  ne" {
		t.Fatalf("selection after hiding markers %q", got)
	}
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "+  new")
	if d.displayed != unifiedDiff {
		t.Fatal("expected narrow unified diff")
	}
	codeLabel(t, s, "+  new", 16)
	selectCodeAndCopy(t, s, &d.unifiedView, 2, 2, 5, "\tne")
	clickLabel(t, s, "双栏对比")
	for _, view := range []*textview.View{&d.leftView, &d.rightView} {
		start, visible := view.PointOf(textview.Point{Line: 1, Byte: 1})
		if !visible || start.X < 0 || start.X >= 540 {
			t.Fatalf("narrow split code out of view: %+v", start)
		}
	}
	selectCodeAndCopy(t, s, &d.rightView, 1, 1, 3, "\t")
	clickLabel(t, s, "显示空白字符")
	clickLabel(t, s, "snapshot")
	waitLabel(t, s, "  A B  中")
	codeLabel(t, s, "  A B  中", 16)
	selectCodeAndCopy(t, s, &d.unifiedView, 0, 0, len("  A B  中"), "\tA B\t中")
	selectCodeAndCopy(t, s, &d.unifiedView, 0, 2, 5, "A B")
}

func TestCodeFontScrollAfterSettings(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	d := w.newDiff()
	h := &historyPage{repo: "sample", diff: d, commits: []history.Commit{{ID: "id"}}}
	d.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "sample.go"}}
	d.load = ui.NewEffectKeyed(func(context.Context, diffRequest) (history.Patch, error) {
		return history.Patch{Text: "@@ -1,100 +1,101 @@\n" + strings.Repeat(" same\n", 50) + "+target\n" + strings.Repeat(" same\n", 50)}, nil
	})
	w.history = func() { h.diffContent(w, ui.PageBounds().Width) }
	s := openSession(t, w)
	waitLabel(t, s, "+target")
	first, _ := d.visibleRange()
	if first <= 0 {
		t.Fatal("expected an initial scroll to the change")
	}
	for _, label := range []string{"设置", "差异查看器", "18 px", "舒展 1.75×", "完成"} {
		clickLabel(t, s, label)
	}
	waitLabel(t, s, "+target")
	after, last := d.visibleRange()
	if after != first || last < 50 {
		t.Fatalf("first %d, after %d..%d", first, after, last)
	}
	row, ok := d.rightView.RowRect(50)
	hit, err := s.Locate("新行号 51")
	if err != nil || !ok || row.Height != 31.5 || hit.Bounds.Y != row.Y {
		t.Fatalf("row %+v, gutter %+v, %v", row, hit.Bounds, err)
	}
	clickLabel(t, s, "新行号 50")
	if d.activeLine != 49 {
		t.Fatalf("clicked row 49, got %d", d.activeLine)
	}
	if ok, err := s.Driver().ShortcutChord(ui.Ctrl|ui.Alt, '='); err != nil || !ok {
		t.Fatalf("zoom in diff: %v, %v", ok, err)
	}
	if d.layout.size != 19 || w.prefs.Code.Size != 19 {
		t.Fatalf("shortcut did not update diff: %+v", d.layout)
	}
}

func TestCodeSettingsSaveFailure(t *testing.T) {
	dir := t.TempDir()
	w := newWorkspace("", "test", filepath.Join(dir, "recent.json"))
	if err := os.Mkdir(filepath.Join(dir, "settings.json"), 0700); err != nil {
		t.Fatal(err)
	}
	w.settingsOpen, w.section = true, "差异查看器"
	s := openSession(t, w)
	before := w.prefs.Code
	clickLabel(t, s, "增大字号")
	waitLabel(t, s, "设置保存失败")
	if w.prefs.Code != before {
		t.Fatalf("unsaved settings applied: %+v", w.prefs.Code)
	}
}
