package workbench

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func clickLabel(t *testing.T, s *headless.Session, name string) {
	t.Helper()
	if err := s.ClickLabel(name); err != nil {
		t.Fatal(err)
	}
}

func TestWorkbenchNavigation(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "sample"
	cfg := w.config()
	if cfg.WindowMode != app.WindowCustomTitlebar || cfg.TitlebarHeight != 40 || cfg.Icon.Size == 0 {
		t.Fatal("missing custom window chrome")
	}
	var commits []history.Commit
	var refs history.References
	for i := range 80 {
		id := fmt.Sprintf("id-%d", i)
		commits = append(commits, history.Commit{ID: id, Subject: fmt.Sprintf("change %02d", i), Author: "Ada"})
		refs.Remote = append(refs.Remote, history.Reference{Name: fmt.Sprintf("origin/mobile/task-%d", i), ID: id})
	}
	refs.Local = []history.Reference{{Name: "main", ID: "id-2"}}
	w.nav.setData(navigationData{checkout: history.Checkout{Branch: "main"}, refs: refs})
	w.history = w.historyView(commits, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	clickLabel(t, s, "远端分支")
	clickLabel(t, s, "origin/mobile")
	waitLabel(t, s, "task-3")
	clickLabel(t, s, "origin/mobile/task-3")
	waitLabel(t, s, "id-3")
	waitBranch(t, s, "main")
	clickLabel(t, s, "定位")
	waitLabel(t, s, "id-2")
	if ok, err := s.Driver().ShortcutChord(ui.Primary, 'f'); err != nil || !ok {
		t.Fatalf("search shortcut %v, %v", ok, err)
	}
	if err := s.Type("CHANGE 7"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "change 70")
	waitLabel(t, s, "id-70")
	clickLabel(t, s, "下一条")
	waitLabel(t, s, "id-71")
	clickLabel(t, s, "收起详情")
	if !w.hideDetail {
		t.Fatal("details still open")
	}
	clickLabel(t, s, "展开详情")
	waitLabel(t, s, "id-71")
	clickLabel(t, s, "仓库菜单")
	clickLabel(t, s, "返回主页")
	waitLabel(t, s, "打开本地仓库")
}

func TestFileDiffReturnsToHistory(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		base := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + repo}
		if out, err := exec.CommandContext(t.Context(), "git", append(base, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	git("init", "-b", "main")
	for name, content := range map[string]string{"doc.txt": "real change", "image.bin": string([]byte{0, 1, 2})} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", name)
	}
	git("commit", "-m", "new files")
	commits, err := history.Read(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", "")
	w.current.path = repo
	rows := make([]history.Commit, 80)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprintf("id-%d", i), Subject: fmt.Sprintf("row %d", i)}
	}
	rows[40] = commits[0]
	w.history = w.historyView(rows, func(ctx context.Context, path, id string) (history.Detail, error) {
		if id == commits[0].ID {
			return history.ReadDetail(ctx, path, id)
		}
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	if err := s.Resize(1600, 800); err != nil {
		t.Fatal(err)
	}
	if err := s.Scroll(gfx.ScrollEvent{X: 400, Y: 225, DeltaY: 35 * rowHeight, Precise: true}); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "new files")
	clickLabel(t, s, "new files")
	waitLabel(t, s, "doc.txt")
	before, err := s.Locate("row 41")
	if err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "doc.txt")
	waitLabel(t, s, "+real change")
	clickLabel(t, s, "切换到列表视图")
	if !w.flatFiles {
		t.Fatal("expected flat file list")
	}
	waitLabel(t, s, "+real change")
	clickLabel(t, s, "切换到树形视图")
	waitLabel(t, s, "+real change")
	clickLabel(t, s, "image.bin")
	waitLabel(t, s, "二进制文件，无法显示文本差异")
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "row 41")
	waitLabel(t, s, commits[0].ID)
	after, err := s.Locate("row 41")
	if err != nil || before.Bounds.Y != after.Bounds.Y {
		t.Fatalf("scroll %v -> %v, %v", before.Bounds, after.Bounds, err)
	}
	clickLabel(t, s, "doc.txt")
	waitLabel(t, s, "+real change")
	other := t.TempDir()
	if err := exec.CommandContext(t.Context(), "git", "-C", other, "init", "-b", "second").Run(); err != nil {
		t.Fatal(err)
	}
	handled, err := s.Driver().Drop(gfx.FileDropEvent{Phase: gfx.FileDropDrop, X: 50, Y: 120, Paths: []string{other}})
	if err != nil || !handled {
		t.Fatalf("switch: %v %v", handled, err)
	}
	waitLabel(t, s, "仓库还没有提交")
	waitBranch(t, s, "second")
	for _, label := range s.Snapshot().Labels {
		switch label.Value {
		case "+real change", "doc.txt", "返回历史", commits[0].ID:
			t.Fatalf("old repository still visible: %q", label.Value)
		}
	}
	clickLabel(t, s, "切换到 "+filepath.Base(repo))
	waitLabel(t, s, "+real change")
	clickLabel(t, s, "返回历史")
	waitLabel(t, s, "row 41")
	if d := w.diff; d.raw != "" || d.source != nil || d.lineRuns != nil || d.pairRuns != nil || d.changes != nil || d.mini.strips != nil || d.key.file.Path != "" {
		t.Fatal("closed diff still retains file content or layout")
	}
	restored, err := s.Locate("row 41")
	if err != nil || restored.Bounds.Y != before.Bounds.Y {
		t.Fatalf("tab lost scroll: %v %v", restored, err)
	}
}

func TestRefreshFollowsCommitID(t *testing.T) {
	w := newWorkspace(t.TempDir(), "dev", "")
	w.load = ui.NewEffectKeyed(func(_ context.Context, key request) ([]history.Commit, error) {
		entries := []history.Commit{{ID: "abcdef0001", Subject: "older"}, {ID: "abcdef0002", Subject: "chosen"}}
		if key.sequence > 1 {
			entries = append([]history.Commit{{ID: "abcdef0003", Subject: "inserted"}}, entries...)
		}
		return entries, nil
	})
	w.loadNav = ui.NewEffectKeyed(func(context.Context, request) (navigationData, error) { return navigationData{}, nil })
	s := openSession(t, w)
	waitLabel(t, s, "older")
	clickLabel(t, s, "chosen")
	waitLabel(t, s, "abcdef0002")
	clickLabel(t, s, "刷新")
	waitLabel(t, s, "inserted")
	waitLabel(t, s, "abcdef0002")
}

func TestDiffRejectsStaleResults(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "sample"
	h := &historyPage{repo: "sample", diff: newDiffView(), commits: []history.Commit{{ID: "id", Subject: "topic"}}}
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	h.diff.load = ui.NewEffectKeyed(func(ctx context.Context, k diffRequest) (history.Patch, error) {
		if k.file.Path == "one" {
			close(started)
			defer close(done)
			select {
			case <-release:
			case <-t.Context().Done():
				return history.Patch{}, ctx.Err()
			}
			if ctx.Err() == nil {
				t.Error("previous query was not canceled")
			}
			return history.Patch{}, context.DeadlineExceeded
		}
		return history.Patch{Text: "current patch"}, nil
	})
	h.diff.key = diffRequest{repo: h.repo, id: "id", file: history.Change{Path: "one"}}
	w.history = func() {
		if ui.Button("switch").Clicked() {
			h.openDiff("id", history.Change{Path: "two"})
		}
		h.diffContent(w, 660)
	}
	s := openSession(t, w)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not start")
	}
	clickLabel(t, s, "switch")
	waitLabel(t, s, "current patch")
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not finish")
	}
	if err := s.Resize(1080, 720); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "current patch")
	if h.diff.err != nil {
		t.Fatal(h.diff.err)
	}
}

func TestPatchComparison(t *testing.T) {
	raw := "@@ -10,3 +8,2 @@\n-old\n-extra\n+new\n same\n@@ -12,0 +11 @@\n+end\n"
	src, overflow := parsePatch(raw)
	d := &diffView{raw: raw, source: src, overflow: overflow}
	d.pairRuns, _ = buildSplitRuns(src)
	if d.pairCount() != 4 {
		t.Fatalf("pairCount = %d, want 4", d.pairCount())
	}
	l0, r0 := d.pairAt(0)
	l1, r1 := d.pairAt(1)
	l2, r2 := d.pairAt(2)
	l3, r3 := d.pairAt(3)
	if d.lineText(l0) != "-old" || d.lineText(r0) != "+new" ||
		d.lineText(l1) != "-extra" || r1 != nil ||
		l2.old != 12 || r2.new != 9 ||
		l3 != nil || r3.new != 11 {
		t.Fatalf("unexpected split rows: (%v,%v) (%v,%v) (%v,%v) (%v,%v)", l0, r0, l1, r1, l2, r2, l3, r3)
	}
}
