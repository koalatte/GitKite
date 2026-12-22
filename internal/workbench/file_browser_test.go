package workbench

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func TestDiffBlocks(t *testing.T) {
	for _, tc := range []struct{ added, deleted, green, red int }{
		{0, 0, 0, 0},
		{2, 2, 2, 2},
		{2, 3, 2, 3},
		{80, 0, 5, 0},
		{0, 80, 0, 5},
		{7, 11, 2, 3},
		{1, 900, 1, 4},
		{900, 1, 4, 1},
	} {
		green, red := diffBlocks(tc.added, tc.deleted)
		if green != tc.green || red != tc.red {
			t.Errorf("+%d −%d: got %d green, %d red, want %d green, %d red", tc.added, tc.deleted, green, red, tc.green, tc.red)
		}
	}
}

func TestFolderChangeCounts(t *testing.T) {
	tree := newChangeTree([]history.Change{
		{Path: "src/tests/test.go", Status: "M"},
		{Path: "src/tests/new.go", Status: "A"},
		{Path: "src/docs/readme.md", Status: "M"},
		{Path: "src/docs/unchanged.md", ObjectID: "blob"},
		{Path: "src/assets/logo.png", ObjectID: "image"},
		{Path: "old/deep/name.go", Status: "R", OldPath: "old/previous.go"},
		{Path: "deleted.txt", Status: "D"},
	})
	if tree.hasCollapsed || len(tree.visible) != len(tree.folders)+len(tree.leaves) {
		t.Fatal("change trees should start fully expanded")
	}
	tree.setCollapsed(true)
	if len(tree.visible) != 3 || !tree.hasCollapsed || !maps.Equal(tree.root.changes, map[string]int{"M": 2, "A": 1, "R": 1, "D": 1}) {
		t.Fatalf("initial tree: %d rows, changes %v", len(tree.visible), tree.root.changes)
	}
	check := func(name string, count int, changes map[string]int) {
		t.Helper()
		for _, dir := range tree.folders {
			if dir.name == name {
				if !dir.collapsed || dir.count != count || !maps.Equal(dir.changes, changes) {
					t.Fatalf("folder %s: collapsed=%v files=%d changes=%v", name, dir.collapsed, dir.count, dir.changes)
				}
				return
			}
		}
		t.Fatalf("missing folder %q", name)
	}
	check("src", 5, map[string]int{"M": 2, "A": 1})
	check("tests", 2, map[string]int{"M": 1, "A": 1})
	check("docs", 2, map[string]int{"M": 1})
	check("assets", 1, nil)
	check("old/deep", 1, map[string]int{"R": 1})
}

func TestFileBrowser(t *testing.T) {
	repo := t.TempDir()
	hooks := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + hooks}
		if out, err := exec.CommandContext(t.Context(), "git", append(flags, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-b", "main")
	if err := os.Mkdir(filepath.Join(repo, "docs"), 0755); err != nil {
		t.Fatal(err)
	}
	write("docs/guide.txt", "setup instructions\n")
	write("docs/notes.txt", "previous version\n")
	write("static.txt", "historical text\n@@ -1 +1 @@\n+plain\n")
	write("alpha.txt", "old\n")
	write("gone.txt", "removed\n")
	git("add", "-A")
	git("commit", "-m", "base")
	git("rm", "gone.txt")
	write("docs/notes.txt", "current version\n")
	write("alpha.txt", "updated\n")
	write("Zulu.txt", "added\n")
	git("add", "-A")
	git("commit", "-m", "latest")
	write("static.txt", "working tree\n")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "2 修改")
	waitLabel(t, s, "notes.txt")
	waitLabel(t, s, "1 新增")
	waitLabel(t, s, "1 删除")
	waitLabel(t, s, "gone.txt")
	checkOrder := func(first, last string) {
		t.Helper()
		a, err := s.Locate(first)
		if err != nil {
			t.Fatal(err)
		}
		b, err := s.Locate(last)
		if err != nil || a.Bounds.Y >= b.Bounds.Y {
			t.Fatalf("wrong order: %s %v %s %v %v", first, a.Bounds, last, b.Bounds, err)
		}
	}
	checkOrder("alpha.txt", "Zulu.txt")
	for _, label := range s.Snapshot().Labels {
		if label.Value == "按文件名降序排列" || label.Value == "切换到列表视图" {
			t.Fatalf("expected icon-only control, got %q", label.Value)
		}
	}
	clickLabel(t, s, "按文件名降序排列")
	checkOrder("Zulu.txt", "alpha.txt")
	clickLabel(t, s, "切换到列表视图")
	checkOrder("Zulu.txt", "alpha.txt")
	clickLabel(t, s, "查看全部文件")
	waitLabel(t, s, "static.txt")
	if _, err := s.Locate("gone.txt"); err == nil {
		t.Fatal("deleted path present in snapshot")
	}
	clickLabel(t, s, "按文件名升序排列")
	checkOrder("alpha.txt", "Zulu.txt")
	clickLabel(t, s, "static.txt")
	waitLabel(t, s, "文件快照")
	waitLabel(t, s, "historical text")
	waitLabel(t, s, "+plain")
	clickLabel(t, s, "返回历史")
	if w.diff.source != nil || w.diff.key.file.ObjectID != "" {
		t.Fatal("closed snapshot retained file content")
	}
	clickLabel(t, s, "搜索变更文件")
	if err := s.Type("historical"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "匹配 1 个文件")
	waitLabel(t, s, "static.txt")
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "static.txt")
	if row, err := s.Locate("static.txt"); err != nil || row.Bounds.Y+row.Bounds.Height > 510-28 {
		t.Fatalf("file clipped at minimum size: %v %v", row, err)
	}
	if err := s.Resize(1120, 740); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "查看全部文件")
	waitLabel(t, s, "匹配 0 个文件")
	clickLabel(t, s, "关闭内容搜索")
	waitLabel(t, s, "gone.txt")
	clickLabel(t, s, "切换到树形视图")
	waitLabel(t, s, "notes.txt")
	clickLabel(t, s, "查看全部文件")
	waitLabel(t, s, "docs")
	if _, err := s.Locate("notes.txt"); err == nil {
		t.Fatal("changed file should start folded in snapshot")
	}
	if _, err := s.Locate("guide.txt"); err == nil {
		t.Fatal("snapshot should start folded")
	}
	clickLabel(t, s, "搜索变更文件")
	if err := s.Type("instructions"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "guide.txt")
	clickLabel(t, s, "关闭内容搜索")
	waitLabel(t, s, "docs")
	if _, err := s.Locate("guide.txt"); err == nil {
		t.Fatal("search changed the original folder state")
	}
	clickLabel(t, s, "docs")
	waitLabel(t, s, "guide.txt")
	clickLabel(t, s, "查看全部文件")
	waitLabel(t, s, "notes.txt")
	clickLabel(t, s, "docs")
	clickLabel(t, s, "查看全部文件")
	waitLabel(t, s, "guide.txt")
	clickLabel(t, s, "查看全部文件")
	if _, err := s.Locate("notes.txt"); err == nil {
		t.Fatal("manual fold lost after scope change")
	}
	clickLabel(t, s, "alpha.txt")
	waitLabel(t, s, "+updated")
}

func TestSnapshotSelection(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = t.TempDir()
	commits := []history.Commit{{ID: "old", Subject: "earlier"}, {ID: "new", Subject: "later"}}
	panel := newDetailPanel(w.current.path, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	h := &historyPage{repo: w.current.path, panel: panel, commits: commits, diff: newDiffView()}
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	w.history = func() {
		if ui.Button("switch").Clicked() {
			h.commits = commits[1:]
		}
		panel.view(w, h, false)
	}
	s := openSession(t, w)
	waitLabel(t, s, "没有文件变更")
	panel.snapshot = ui.NewEffectKeyed(func(ctx context.Context, key detailRequest) (*changeTree, error) {
		close(started)
		defer close(done)
		select {
		case <-release:
		case <-t.Context().Done():
			return nil, t.Context().Err()
		}
		if ctx.Err() == nil {
			t.Error("obsolete snapshot still active")
		}
		return newChangeTree([]history.Change{{Path: "obsolete.txt"}}), nil
	})
	clickLabel(t, s, "查看全部文件")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("snapshot did not start")
	}
	clickLabel(t, s, "switch")
	waitLabel(t, s, "读取全部文件失败")
	panel.snapshot = ui.NewEffectKeyed(func(ctx context.Context, key detailRequest) (*changeTree, error) {
		return newChangeTree([]history.Change{{Path: key.id + ".txt"}}), nil
	})
	clickLabel(t, s, "重试")
	waitLabel(t, s, "new.txt")
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("snapshot still running")
	}
	if err := s.Resize(1120, 740); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "new.txt")
	if _, err := s.Locate("obsolete.txt"); err == nil {
		t.Fatal("obsolete snapshot shown")
	}
}
