package history

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorktreeAmend(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	read := func() *Worktree {
		t.Helper()
		state, err := ReadWorktree(ctx, repo)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	edit := WorktreeEdit{Preview: read(), Amend: true, Message: "amend"}
	if _, err := edit.Execute(ctx); err == nil {
		t.Fatal("amended unborn HEAD")
	}
	git("commit", "--allow-empty", "-m", "base")
	edit.Preview = read()
	if state, err := edit.Execute(ctx); err != nil || state.HeadMessage != "amend" || state.headParents != "" {
		t.Fatal("amend empty root", state, err)
	}
	git("switch", "-c", "other")
	git("commit", "--allow-empty", "-m", "side")
	git("switch", "main")
	git("commit", "--allow-empty", "-m", "main")
	git("merge", "other", "-m", "merge")
	file := filepath.Join(repo, "note")
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("staged")
	git("add", "--", "note")
	edit.Preview = read()
	write("disk")
	if state, err := edit.Execute(ctx); !errors.Is(err, ErrChanged) || state.Head != edit.Preview.Head {
		t.Fatal(state, err)
	}
	edit.Preview = read()
	after, err := edit.Execute(ctx)
	if err != nil || after.Head == edit.Preview.Head || after.headParents != edit.Preview.headParents || len(strings.Fields(after.headParents)) != 2 {
		t.Fatal(after, err)
	}
	if after.HeadMessage != "amend" || len(after.Staged) != 0 || len(after.Unstaged) != 1 {
		t.Fatal(after)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "disk" {
		t.Fatal(string(data), err)
	}
	if data, err := (Action{Repo: repo}).git(ctx, "show", "HEAD:note"); err != nil || data != "staged" {
		t.Fatal(data, err)
	}
}

func TestWorktreeCommit(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	const name = "-中文 [1].txt"
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() *Worktree {
		t.Helper()
		state, err := ReadWorktree(ctx, repo)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	apply := func(edit WorktreeEdit) *Worktree {
		t.Helper()
		state, err := edit.Execute(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	checkPatch := func(w *Worktree, staged bool, file Change, want string) {
		t.Helper()
		p, err := w.Patch(ctx, file, staged)
		if err != nil || !strings.Contains(p.Text, want) {
			t.Fatalf("%+v %v", p, err)
		}
	}
	write(name, "first")
	w := read()
	if w.Branch != "main" || w.Head != "" || w.Count != 1 {
		t.Fatalf("initial %+v", w)
	}
	checkPatch(w, false, w.Unstaged[0], "+first")
	write(name, "A")
	if _, err := (WorktreeEdit{Preview: w}).Execute(ctx); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	w = apply(WorktreeEdit{Preview: read()})
	checkPatch(w, true, w.Staged[0], "+A")
	w = apply(WorktreeEdit{Preview: w, Unstage: true})
	if len(w.Staged) != 0 || w.Unstaged[0].Status != "?" {
		t.Fatalf("unstage %+v", w)
	}
	write("other", "external")
	w = apply(WorktreeEdit{Preview: read(), File: w.Unstaged[0]})
	if len(w.Staged) != 1 || len(w.Unstaged) != 1 {
		t.Fatalf("single file %+v", w)
	}
	git("add", "--", "other")
	if _, err := (WorktreeEdit{Preview: w, Message: "stale"}).Execute(ctx); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	write(name, "B")
	w = read()
	if w.Count != 2 || len(w.Staged) != 2 || len(w.Unstaged) != 1 {
		t.Fatalf("partial %+v", w)
	}
	checkPatch(w, false, w.Unstaged[0], "+B")
	w = apply(WorktreeEdit{Preview: w, Message: "first commit\n\n中文说明"})
	if w.Head == "" || w.Count != 1 || len(w.Staged) != 0 || w.Unstaged[0].Path != name {
		t.Fatalf("after commit %+v", w)
	}
	for rev, want := range map[string]string{"HEAD:" + name: "A", ":" + name: "A", "HEAD:other": "external"} {
		got, err := readGit(ctx, repo, "show", rev)
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q %v", rev, got, err)
		}
	}
	if disk, err := os.ReadFile(filepath.Join(repo, name)); err != nil || string(disk) != "B" {
		t.Fatalf("disk %q %v", disk, err)
	}
	git("mv", "--", "other", "folder name")
	w = read()
	if len(w.Staged) != 1 || w.Staged[0].OldPath != "other" {
		t.Fatalf("rename %+v", w)
	}
	w = apply(WorktreeEdit{Preview: w, Unstage: true, File: w.Staged[0]})
	if len(w.Staged) != 0 || len(w.Unstaged) != 3 {
		t.Fatalf("rename undone %+v", w)
	}
	w = apply(WorktreeEdit{Preview: w})
	w = apply(WorktreeEdit{Preview: w, Message: "second commit"})
	if w.Count != 0 {
		t.Fatalf("dirty %+v", w)
	}
}

func TestWorktreeRejectsChangedPreview(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	git("commit", "--allow-empty", "-m", "base")
	if err := os.WriteFile(filepath.Join(repo, "note"), []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "note")
	w, err := ReadWorktree(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	edit := WorktreeEdit{Preview: w, Message: "draft"}
	git("switch", "-c", "same-tip")
	if _, err := edit.Execute(ctx); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	git("switch", "main")
	if err := os.WriteFile(filepath.Join(os.Getenv("GIT_CONFIG_VALUE_2"), "pre-commit"), []byte("#!/bin/sh\necho 'hook rejected https://test:password@example.com' >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	after, err := edit.Execute(ctx)
	if err == nil || !strings.Contains(err.Error(), "hook rejected") || strings.Contains(err.Error(), "password") || after.Head != w.Head || len(after.Staged) != 1 {
		t.Fatalf("%+v %v", after, err)
	}
}

func TestWorktreeBlockedAndBinary(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	git("commit", "--allow-empty", "-m", "base")
	if err := os.WriteFile(filepath.Join(repo, "new.bin"), []byte{0, 1, 2}, 0600); err != nil {
		t.Fatal(err)
	}
	w, err := ReadWorktree(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	patch, err := w.Patch(ctx, w.Unstaged[0], false)
	if err != nil || !patch.Binary {
		t.Fatalf("binary: %+v %v", patch, err)
	}
	git("switch", "--detach", "HEAD")
	after, err := (WorktreeEdit{Preview: w}).Execute(ctx)
	if !errors.Is(err, ErrChanged) || after.Blocked == "" || len(after.Staged) > 0 {
		t.Fatalf("detached: %+v %v", after, err)
	}
	git("switch", "main")
	if err := os.WriteFile(filepath.Join(repo, ".git", "MERGE_HEAD"), []byte(w.Head+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	after, err = (WorktreeEdit{Preview: w}).Execute(ctx)
	if !errors.Is(err, ErrChanged) || after.Blocked == "" || len(after.Staged) > 0 {
		t.Fatalf("merge: %+v %v", after, err)
	}
}
