package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"gitkite/internal/history"
)

func TestCommitPanel(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "initial change")
	path := filepath.Join(repo, "note.txt")
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("stage me")
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	waitLabel(t, s, "待提交 · 1 个文件")
	clickLabel(t, s, "待提交")
	waitLabel(t, s, "未暂存 (1)")
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	first, err := s.Locate("未暂存 note.txt")
	if err != nil {
		t.Fatal(err)
	}
	if first.Bounds.Height < 26 {
		t.Fatalf("clipped file: %+v", first.Bounds)
	}
	if err := s.Resize(1440, 820); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "未暂存 note.txt")
	waitLabel(t, s, "+stage me")
	clickLabel(t, s, "暂存 note.txt")
	waitLabel(t, s, "已暂存 (1)")
	clickLabel(t, s, "已暂存 note.txt")
	waitLabel(t, s, "+stage me")
	clickLabel(t, s, "返回历史")
	if w.diff.key.work != nil || w.diff.source != nil {
		t.Fatal("closed diff retained the worktree or patch")
	}
	if _, err := s.LocateNode("提交摘要"); err == nil {
		t.Fatal("unexpected second message field")
	}
	clickLabel(t, s, "提交说明")
	const draft = "change notes\n\ndraft body"
	if err := s.Type(draft); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "initial change")
	waitLabel(t, s, "提交详情")
	clickLabel(t, s, "提交")
	waitLabel(t, s, "已暂存 (1)")
	clickLabel(t, s, "预览提交")
	waitLabel(t, s, "核对提交")
	write("worktree only")
	clickLabel(t, s, "确认提交")
	waitLabel(t, s, "仓库状态已变化")
	if w.commit.message != draft {
		t.Fatal("lost draft")
	}
	hook := filepath.Join(os.Getenv("GIT_CONFIG_VALUE_3"), "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'blocked by hook' >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "预览提交")
	clickLabel(t, s, "确认提交")
	waitLabel(t, s, "blocked by hook")
	if w.commit.message != draft || len(w.commit.state.Staged) != 1 {
		t.Fatal("hook failure lost draft or staged file")
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "预览提交")
	clickLabel(t, s, "确认提交")
	waitLabel(t, s, "已提交到 main")
	waitLabel(t, s, "提交详情")
	commits, err := history.Read(t.Context(), repo)
	if err != nil || len(commits) != 2 || commits[0].Subject != "change notes" || commits[0].Body != "draft body\n" || w.commit.message != "" {
		t.Fatalf("%+v %v", commits, err)
	}
	waitLabel(t, s, "待提交 · 1 个文件")
}

func TestInitialCommitPanel(t *testing.T) {
	repo, _ := menuRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "file"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "创建首次提交")
	clickLabel(t, s, "创建首次提交")
	waitLabel(t, s, "未暂存 (1)")
	if _, err := s.Locate("Amend（修改上次提交）"); err == nil {
		t.Fatal("amend available before first commit")
	}
	clickLabel(t, s, "全部暂存")
	waitLabel(t, s, "已暂存 (1)")
	clickLabel(t, s, "全部取消暂存")
	waitLabel(t, s, "未暂存 (1)")
	clickLabel(t, s, "全部暂存")
	waitLabel(t, s, "已暂存 (1)")
	clickLabel(t, s, "提交说明")
	if err := s.Type("initial change"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "预览提交")
	waitLabel(t, s, "首次提交")
	clickLabel(t, s, "确认提交")
	waitLabel(t, s, "已提交到 main")
	waitLabel(t, s, "提交图")
}

func TestAmendPanel(t *testing.T) {
	repo, git := menuRepo(t)
	file := filepath.Join(repo, "note")
	if err := os.WriteFile(file, []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "note")
	git("commit", "-m", "first line", "-m", "full body")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "提交详情")
	clickLabel(t, s, "提交")
	waitLabel(t, s, "未暂存 (0)")
	clickLabel(t, s, "提交说明")
	if err := s.Type("new draft"); err != nil {
		t.Fatal(err)
	}
	const label = "Amend（修改上次提交）"
	clickLabel(t, s, label)
	if w.commit.amendMessage != "first line\n\nfull body" {
		t.Fatal(w.commit.amendMessage)
	}
	clickLabel(t, s, "提交说明")
	if handled, err := s.Driver().Shortcut('a'); err != nil || !handled {
		t.Fatal(handled, err)
	}
	if err := s.Type("amended"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, label)
	if w.commit.message != "new draft" || w.commit.amend {
		t.Fatal("draft not restored")
	}
	clickLabel(t, s, label)
	clickLabel(t, s, "预览修改")
	waitLabel(t, s, "将替换当前分支")
	clickLabel(t, s, "确认修改")
	waitAction(t, s, w)
	waitLabel(t, s, "已修改上次提交")
	rows, err := history.Read(t.Context(), repo)
	if err != nil || len(rows) != 1 || rows[0].Subject != "amended" || w.commit.amend || w.commit.message != "new draft" {
		t.Fatal(rows, err)
	}
}
