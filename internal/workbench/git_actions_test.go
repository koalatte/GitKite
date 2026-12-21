package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"gitkite/internal/history"
)

func waitAction(t *testing.T, s *headless.Session, w *workspace) {
	t.Helper()
	if err := s.WaitFor(func(app.Snapshot) bool { return !w.writing }, 15*time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestExternalCheckout(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "shared tip")
	git("branch", "topic")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	git("switch", "topic")
	waitBranch(t, s, "topic")
	git("switch", "--detach", "HEAD")
	checkout, err := history.ReadCheckout(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	waitBranch(t, s, "分离 HEAD  "+checkout.DetachedID)
}

func TestDoubleClickSwitch(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "shared tip")
	git("branch", "topic")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	waitLabel(t, s, "本地分支")
	if err := s.DoubleClickLabel("topic"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "正在切换…")
	if !w.writing || w.nav.data.checkout.Branch != "main" {
		t.Fatal("HEAD changed before Git confirmed the switch")
	}
	waitAction(t, s, w)
	waitBranch(t, s, "topic")
	for _, label := range s.Snapshot().Labels {
		if label.Value == "正在切换…" {
			t.Fatal("switch progress still visible")
		}
	}
}

func TestSwitchStashChoice(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "base")
	git("switch", "-c", "topic")
	file := filepath.Join(repo, "note")
	write := func(value string) {
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("topic version")
	git("add", "note")
	git("commit", "-m", "add file")
	git("switch", "main")
	write("untracked")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	waitLabel(t, s, "本地分支")
	attempt := func() {
		if err := s.DoubleClickLabel("topic"); err != nil {
			t.Fatal(err)
		}
		if err := s.WaitFor(func(app.Snapshot) bool { _, err := s.Locate("贮藏并切换"); return err == nil }, 5*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	attempt()
	clickLabel(t, s, "取消")
	if data, err := os.ReadFile(file); err != nil || string(data) != "untracked" {
		t.Fatal(string(data), err)
	}
	attempt()
	write("changed")
	clickLabel(t, s, "贮藏并切换")
	waitLabel(t, s, "仓库状态已变化")
	if stashes, err := history.ReadStashes(t.Context(), repo); err != nil || len(stashes) != 0 {
		t.Fatal(stashes, err)
	}
	clickLabel(t, s, "预览")
	waitLabel(t, s, "贮藏并切换")
	clickLabel(t, s, "贮藏并切换")
	waitAction(t, s, w)
	waitBranch(t, s, "topic")
	if data, err := os.ReadFile(file); err != nil || string(data) != "topic version" {
		t.Fatal(string(data), err)
	}
	if stashes, err := history.ReadStashes(t.Context(), repo); err != nil || len(stashes) != 1 {
		t.Fatal(stashes, err)
	}
	git("switch", "main")
	git("stash", "pop", "--index")
	if data, err := os.ReadFile(file); err != nil || string(data) != "changed" {
		t.Fatal(string(data), err)
	}
}

func TestPullWithoutDialog(t *testing.T) {
	remote, upstream := menuRepo(t)
	upstream("commit", "--allow-empty", "-m", "base")
	repo, git := menuRepo(t)
	git("remote", "add", "origin", remote)
	git("fetch", "origin")
	git("switch", "-C", "main", "--track", "origin/main")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "拉取")
	waitBranch(t, s, "main")
	clickLabel(t, s, "拉取")
	if _, err := s.LocateNode("预览"); err == nil {
		t.Fatal("pull opened a preview")
	}
	waitLabel(t, s, "当前分支与上游已同步")
	upstream("commit", "--allow-empty", "-m", "upstream change")
	clickLabel(t, s, "拉取")
	waitAction(t, s, w)
	waitLabel(t, s, "upstream change")
	waitBranch(t, s, "main")
	head, err := history.ResolveHead(t.Context(), repo)
	if err != nil || head != w.nav.headID(nil) {
		t.Fatal(head, err)
	}
}

func TestCherryPickMenu(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "base")
	git("switch", "-c", "topic")
	file := filepath.Join(repo, "note")
	if err := os.WriteFile(file, []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "note")
	git("commit", "-m", "source change")
	if err := os.WriteFile(file, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "next change")
	git("switch", "main")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	waitLabel(t, s, "source change")
	clickLabel(t, s, "next change")
	if err := s.Driver().KeyDown(gfx.KeyShiftLeft, ""); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "source change")
	if err := s.Driver().KeyUp(gfx.KeyShiftLeft, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RightClickLabel("source change"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "Cherry-pick")
	waitLabel(t, s, "确认拣选")
	clickLabel(t, s, "确认拣选")
	waitAction(t, s, w)
	waitLabel(t, s, "拣选已完成")
	if data, err := os.ReadFile(file); err != nil || string(data) != "second" {
		t.Fatal(string(data), err)
	}
	got, err := history.ResolveHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	tip, err := history.Read(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, commit := range tip {
		if commit.ID == got && commit.Subject == "next change" {
			return
		}
	}
	t.Fatal("missing second pick at HEAD", got)
}

func TestCherryPickRestart(t *testing.T) {
	repo, git := menuRepo(t)
	file := filepath.Join(repo, "note")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("base")
	git("add", "--", "note")
	git("commit", "-m", "base")
	git("switch", "-c", "topic")
	write("incoming")
	git("commit", "-am", "incoming change")
	git("switch", "main")
	write("local")
	git("commit", "-am", "local change")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "incoming change")
	if err := s.RightClickLabel("incoming change"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "Cherry-pick")
	waitLabel(t, s, "确认拣选")
	clickLabel(t, s, "确认拣选")
	waitAction(t, s, w)
	waitLabel(t, s, "冲突")
	w = newWorkspace(repo, "dev", "")
	s = openSession(t, w)
	waitLabel(t, s, "继续拣选")
	write("resolved")
	clickLabel(t, s, "提交")
	waitLabel(t, s, "未暂存 (1)")
	clickLabel(t, s, "暂存 note")
	waitLabel(t, s, "已暂存 (1)")
	clickLabel(t, s, "继续拣选")
	waitLabel(t, s, "确认继续拣选")
	clickLabel(t, s, "确认继续拣选")
	waitAction(t, s, w)
	waitLabel(t, s, "继续拣选已完成")
	state, err := history.ReadWorktree(t.Context(), repo)
	if err != nil || state.HeadMessage != "incoming change" || state.Pick != "" || state.Count != 0 {
		t.Fatal(state, err)
	}
}

func TestCherryPickMainline(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "base")
	for _, name := range []string{"one", "two"} {
		git("switch", "-c", name, "main")
		if err := os.WriteFile(filepath.Join(repo, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", name)
		git("commit", "-m", "add "+name)
	}
	git("merge", "one", "-m", "merge topic")
	parent, err := history.ResolveHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	git("switch", "main")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "merge topic")
	if err := s.RightClickLabel("merge topic"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "Cherry-pick")
	waitLabel(t, s, "请选择主线父提交")
	clickLabel(t, s, "主线父提交")
	commits, err := history.Read(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range commits {
		if c.ID == parent {
			clickLabel(t, s, "主线父提交 1  "+shortID(c.Parents[0]))
		}
	}
	waitLabel(t, s, "确认拣选")
	waitLabel(t, s, "A  one")
}
