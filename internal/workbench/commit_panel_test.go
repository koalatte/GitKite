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
	clickLabel(t, s, "提交摘要")
	if err := s.Type("change notes"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "提交说明")
	if err := s.Type("draft body"); err != nil {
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
	if w.commit.summary != "change notes" || w.commit.description != "draft body" {
		t.Fatal("lost draft")
	}
	hook := filepath.Join(os.Getenv("GIT_CONFIG_VALUE_3"), "pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'blocked by hook' >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "预览提交")
	clickLabel(t, s, "确认提交")
	waitLabel(t, s, "blocked by hook")
	if w.commit.summary != "change notes" || w.commit.description != "draft body" || len(w.commit.state.Staged) != 1 {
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
	if err != nil || len(commits) != 2 || commits[0].Subject != "change notes" || commits[0].Body != "draft body\n" || w.commit.summary != "" {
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
	clickLabel(t, s, "全部暂存")
	waitLabel(t, s, "已暂存 (1)")
	clickLabel(t, s, "全部取消暂存")
	waitLabel(t, s, "未暂存 (1)")
	clickLabel(t, s, "全部暂存")
	waitLabel(t, s, "已暂存 (1)")
	clickLabel(t, s, "提交摘要")
	if err := s.Type("initial change"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "预览提交")
	waitLabel(t, s, "首次提交")
	clickLabel(t, s, "确认提交")
	waitLabel(t, s, "已提交到 main")
	waitLabel(t, s, "提交图")
}
