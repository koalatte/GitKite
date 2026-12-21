package workbench

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func TestTabsAndScrollbars(t *testing.T) {
	w := newWorkspace("", "dev", "")
	w.current.path = "demo"
	rows := make([]history.Commit, 100)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprintf("row-%d", i), Subject: fmt.Sprintf("%03d ", i) + strings.Repeat("large", 70), Refs: "origin/feature/" + strings.Repeat("branch", 12)}
	}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	bar, err := s.Locate("提交历史垂直滚动条")
	if err != nil {
		t.Fatal(err)
	}
	start := bar.Bounds
	if err := s.Press(start.X+5, start.Y+5); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(start.X+5, start.Y+115); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(start.X+5, start.Y+115); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Locate(rows[0].Subject); err == nil {
		t.Fatal("vertical drag did not move list")
	}
	subject := func() (string, float32, float32) {
		t.Helper()
		for _, label := range s.Snapshot().Labels {
			if strings.Contains(label.Value, "largelarge") && label.Bounds.Y > 140 && label.Bounds.Y < 310 {
				return label.Value, label.Bounds.X, label.Bounds.Y
			}
		}
		t.Fatal("no visible subject")
		return "", 0, 0
	}
	if _, err := s.Locate("提交历史水平滚动条"); err == nil {
		t.Fatal("long messages should be ellipsized, not scrolled")
	}
	branchX := func() float32 {
		t.Helper()
		for _, label := range s.Snapshot().Labels {
			if strings.HasPrefix(label.Value, "feature/") {
				return label.Bounds.X
			}
		}
		t.Fatal("no visible branch")
		return 0
	}
	name, x, y := subject()
	if _, err := s.Locate("分支标签水平滚动条"); err == nil {
		t.Fatal("long branch names should be ellipsized, not scrolled")
	}
	branch := branchX()
	clickLabel(t, s, "新建标签页")
	waitLabel(t, s, "打开本地仓库")
	clickLabel(t, s, "切换到 demo")
	if got, next, top := subject(); got != name || next != x || top != y || branchX() != branch {
		t.Fatalf("lost offsets %v %v -> %v %v", x, y, next, top)
	}
	if err := s.Keys("ctrl+tab"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "打开本地仓库")
	if ok, err := s.Driver().ShortcutChord(ui.Primary, 'w'); err != nil || !ok {
		t.Fatal("close shortcut", err)
	}
	if len(w.tabs) != 1 || w.current.path != "demo" {
		t.Fatal("lost tab")
	}
	clickLabel(t, s, "关闭 demo")
	waitLabel(t, s, "打开本地仓库")
}

func menuRepo(t *testing.T) (string, func(...string)) {
	t.Helper()
	t.Setenv("GIT_CONFIG_COUNT", "4")
	for i, entry := range [][2]string{{"user.name", "GitKite"}, {"user.email", "test@example.invalid"}, {"commit.gpgSign", "false"}, {"core.hooksPath", t.TempDir()}} {
		t.Setenv(fmt.Sprintf("GIT_CONFIG_KEY_%d", i), entry[0])
		t.Setenv(fmt.Sprintf("GIT_CONFIG_VALUE_%d", i), entry[1])
	}
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + repo}
		if out, err := exec.CommandContext(t.Context(), "git", append(flags, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-b", "main")
	return repo, git
}

func TestToolbarSelectors(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "base commit")
	git("branch", "topic")
	git("update-ref", "refs/remotes/origin/topic", "HEAD")
	git("commit", "--allow-empty", "-m", "new commit")
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	for _, label := range s.Snapshot().Labels {
		if label.Bounds.Y < titleHeight && strings.Contains(label.Value, "main") {
			t.Fatalf("checkout in title bar: %q", label.Value)
		}
	}
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	waitBranch(t, s, "main")
	clickLabel(t, s, "选择分支")
	clickLabel(t, s, "origin/topic")
	if w.nav.browsing != "远端分支origin/topic" {
		t.Fatalf("browsing %q", w.nav.browsing)
	}
	waitBranch(t, s, "main")
	if err := s.Resize(1440, 820); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, w.nav.data.refs.Remote[0].ID)
	clickLabel(t, s, "选择分支")
	clickLabel(t, s, "切换分支")
	clickLabel(t, s, "topic")
	waitLabel(t, s, "切换到本地分支 topic")
	clickLabel(t, s, "取消")
	if current, err := history.ReadCheckout(t.Context(), repo); err != nil || current.Branch != "main" {
		t.Fatal(current, err)
	}
	other, otherGit := menuRepo(t)
	otherGit("branch", "-m", "trunk")
	if err := s.Driver().QueueOpenDirectory(other, nil); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "选择仓库")
	clickLabel(t, s, "打开本地仓库")
	waitBranch(t, s, "trunk")
	waitLabel(t, s, "创建首次提交")
	// Open repositories stay accessible even after clearing recent history.
	w.setRecent(nil)
	clickLabel(t, s, "选择仓库")
	clickLabel(t, s, filepath.Base(repo))
	waitBranch(t, s, "main")
	if w.current.path != repo || len(w.tabs) != 2 || len(w.recent) != 0 || w.nav.browsing != "远端分支origin/topic" {
		t.Fatalf("return to %q: %d tabs, browsing %q", w.current.path, len(w.tabs), w.nav.browsing)
	}
	closed := w.projectTab
	clickLabel(t, s, "关闭 "+filepath.Base(repo))
	waitBranch(t, s, "trunk")
	if closed.history != nil || closed.diff != nil || closed.nav.ready || closed.commit.state != nil {
		t.Fatal("closed tab retained repository data")
	}
}

func TestSwitchBranchMenu(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "first commit")
	git("branch", "previous")
	git("remote", "add", "origin", repo)
	git("update-ref", "refs/remotes/origin/feature/dev", "HEAD")
	git("commit", "--allow-empty", "-m", "main tip")
	git("tag", "v1")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	menu := func(name string) {
		t.Helper()
		if err := s.RightClickLabel(name); err != nil {
			t.Fatal(err)
		}
	}
	clickLabel(t, s, "标签")
	menu("v1")
	if _, err := s.Locate("切换分支"); err == nil {
		t.Fatal("tag has switch action")
	}
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	menu("previous")
	clickLabel(t, s, "切换分支")
	waitLabel(t, s, "切换到本地分支 previous")
	clickLabel(t, s, "取消")
	if current, err := history.ReadCheckout(t.Context(), repo); err != nil || current.Branch != "main" {
		t.Fatal(current, err)
	}
	clickLabel(t, s, "远端分支")
	menu("origin/feature/dev")
	clickLabel(t, s, "切换分支")
	waitLabel(t, s, "创建并切换到本地分支 feature/dev")
	clickLabel(t, s, "确认切换")
	waitBranch(t, s, "feature/dev")
	waitLabel(t, s, w.nav.headID(nil))
	menu("main")
	clickLabel(t, s, "切换分支")
	waitLabel(t, s, "切换到本地分支 main")
	clickLabel(t, s, "确认切换")
	waitBranch(t, s, "main")
	waitLabel(t, s, w.nav.headID(nil))
}

func TestComparisonMenu(t *testing.T) {
	repo, git := menuRepo(t)
	for _, value := range []string{"initial", "changed"} {
		if err := os.WriteFile(filepath.Join(repo, "example[1].txt"), []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-m", value)
		if value == "initial" {
			git("branch", "base")
		}
	}
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	waitLabel(t, s, "initial")
	waitLabel(t, s, "example[1].txt")
	clickLabel(t, s, "搜索变更文件")
	if err := s.Type("changed"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "匹配 1 个文件")
	if err := s.Type("-missing"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "匹配 0 个文件")
	clickLabel(t, s, "关闭内容搜索")
	waitLabel(t, s, "example[1].txt")
	if err := s.RightClickLabel("changed"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "跳转到父提交")
	for _, ref := range w.nav.data.refs.Local {
		if ref.Name == "base" {
			waitLabel(t, s, ref.ID)
		}
	}
	if err := s.RightClickLabel("initial"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "跳转到子提交")
	waitLabel(t, s, w.nav.headID(nil))
	if err := s.RightClickLabel("base"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "与 HEAD 比较")
	waitLabel(t, s, "HEAD  →  base")
	// A tooltip from the previous selection can still contain the filename.
	waitLabel(t, s, "更改了 1 个文件")
	waitLabel(t, s, "example[1].txt")
	if err := s.RightClickLabel("文件 example[1].txt"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "查看文件差异")
	waitLabel(t, s, "+initial")
	waitLabel(t, s, "-changed")
	clickLabel(t, s, "结束比较")
	waitLabel(t, s, "提交图")
	waitLabel(t, s, w.nav.headID(nil))
	clickLabel(t, s, "分支")
	clickLabel(t, s, "新分支名")
	if err := s.Type("review"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "预览")
	waitLabel(t, s, "创建分支 review")
	clickLabel(t, s, "确认创建")
	waitBranch(t, s, "main")
	waitLabel(t, s, "已创建分支 review")
	waitLabel(t, s, "review")
}
