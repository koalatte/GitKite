package history

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateActions(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_COUNT", "4")
	t.Setenv("GIT_CONFIG_KEY_0", "user.name")
	t.Setenv("GIT_CONFIG_VALUE_0", "GitKite")
	t.Setenv("GIT_CONFIG_KEY_1", "user.email")
	t.Setenv("GIT_CONFIG_VALUE_1", "test@example.invalid")
	t.Setenv("GIT_CONFIG_KEY_2", "core.hooksPath")
	t.Setenv("GIT_CONFIG_VALUE_2", t.TempDir())
	t.Setenv("GIT_CONFIG_KEY_3", "commit.gpgSign")
	t.Setenv("GIT_CONFIG_VALUE_3", "false")
}

func executeAction(t *testing.T, a Action) {
	t.Helper()
	p, err := a.Preview(t.Context())
	if err != nil {
		t.Fatalf("%s preview: %v", a.Kind, err)
	}
	if err := p.Execute(t.Context()); err != nil {
		t.Fatalf("%s: %v", a.Kind, err)
	}
}

func TestQuickActions(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	file := filepath.Join(repo, "a[1].txt")
	write := func(text string) {
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("base")
	git("add", "-A")
	git("commit", "-m", "base")
	rows, err := Read(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	id := rows[0].ID
	executeAction(t, Action{Repo: repo, Kind: "Branch", Selected: id, Name: "feature/test"})
	write("staged")
	git("add", "-A")
	write("edited")
	a := Action{Repo: repo, Kind: "Stash"}
	p, err := a.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	write("another edit")
	if err := p.Execute(ctx); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	check := func(work, index string) {
		t.Helper()
		disk, err := os.ReadFile(file)
		if err != nil || string(disk) != work {
			t.Fatalf("work %s %v", disk, err)
		}
		for rev, want := range map[string]string{"HEAD": id, "refs/heads/feature/test": id, ":a[1].txt": index} {
			got, err := a.git(ctx, "show", "-s", "--format=%H", rev, "--")
			if err != nil || got != want {
				t.Fatalf("%s = %q, %v", rev, got, err)
			}
		}
	}
	check("another edit", "staged")
	executeAction(t, a)
	check("base", "base")
	executeAction(t, Action{Repo: repo, Kind: "Pop"})
	check("another edit", "staged")
}

func TestSwitchBranch(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	git("commit", "--allow-empty", "-m", "first")
	git("remote", "add", "origin", repo)
	git("update-ref", "refs/remotes/origin/feature/dev", "HEAD")
	git("branch", "other")
	first, err := ResolveHead(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	remote := Action{Repo: repo, Kind: "Switch", Name: "feature/dev", Upstream: "origin/feature/dev", Selected: first}
	check := func(branch, want string) {
		t.Helper()
		checkout, err := ReadCheckout(ctx, repo)
		if err != nil || checkout.Branch != branch {
			t.Fatalf("checkout %v, %v", checkout, err)
		}
		if id, err := ResolveHead(ctx, repo); err != nil || id != want {
			t.Fatalf("HEAD %v, %v", id, err)
		}
	}
	executeAction(t, remote)
	check("feature/dev", first)
	if got, err := remote.git(ctx, "rev-parse", "--symbolic-full-name", "@{upstream}"); err != nil || got != "refs/remotes/origin/feature/dev" {
		t.Fatal(got, err)
	}
	git("commit", "--allow-empty", "-m", "local progress")
	progress, err := ResolveHead(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	main := Action{Repo: repo, Kind: "Switch", Name: "main", Selected: first}
	executeAction(t, main)
	check("main", first)
	if _, err := main.Preview(ctx); err == nil {
		t.Fatal("already checked out")
	}
	conflict := remote
	conflict.Name = "other"
	if _, err := conflict.Preview(ctx); err == nil || !strings.Contains(err.Error(), "已存在") {
		t.Fatalf("collision: %v", err)
	}
	executeAction(t, remote)
	check("feature/dev", progress)
	p, err := main.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	git("branch", "-f", "main", progress)
	if err := p.Execute(ctx); !errors.Is(err, ErrChanged) {
		t.Fatalf("moved branch: %v", err)
	}
	check("feature/dev", progress)
}

func TestSwitchProtectsWorktree(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	const name = "笔记 [1].txt"
	file := filepath.Join(repo, name)
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("commit", "--allow-empty", "-m", "base")
	git("switch", "-c", "topic")
	write("topic")
	git("add", "--", name)
	git("commit", "-m", "add note")
	id, err := ResolveHead(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	git("switch", "main")
	a := Action{Repo: repo, Kind: "Switch", Name: "topic", Selected: id}
	preview, err := a.Preview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	write("untracked")
	if err := preview.Execute(ctx); !errors.Is(err, ErrChanged) {
		t.Fatal("untracked collision", err)
	}
	checkConflict := func(disk, staged string) {
		t.Helper()
		if _, err := a.Preview(ctx); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("missing conflict path: %v", err)
		}
		if current, err := ReadCheckout(ctx, repo); err != nil || current.Branch != "main" {
			t.Fatal(current, err)
		}
		if data, err := os.ReadFile(file); err != nil || string(data) != disk {
			t.Fatal(string(data), err)
		}
		if got, err := a.git(ctx, "ls-files", "--stage", "-z"); err != nil || got != staged {
			t.Fatalf("index: %q %v", got, err)
		}
	}
	checkConflict("untracked", "")
	blocked, err := a.Preview(ctx)
	if err == nil || !blocked.StashBeforeSwitch {
		t.Fatal("missing stash choice", err)
	}
	extra := filepath.Join(repo, "new-draft")
	if err := os.WriteFile(extra, []byte("later"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := blocked.StashAndSwitch(ctx); !errors.Is(err, ErrChanged) {
		t.Fatal("stashed a file added after confirmation", err)
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	checkConflict("untracked", "")
	git("add", "--", name)
	index, err := a.git(ctx, "ls-files", "--stage", "-z")
	if err != nil || index == "" {
		t.Fatal(index, err)
	}
	write("working")
	checkConflict("working", index)
	git("commit", "-m", "local note")
	checkConflict("working", index)
	git("stash", "push", "-m", "save edits")
	linked := filepath.Join(t.TempDir(), "linked")
	git("worktree", "add", linked, "topic")
	if _, err := a.Preview(ctx); err == nil || !strings.Contains(err.Error(), "linked") {
		t.Fatal("branch in another worktree", err)
	}
}

func TestQuickSync(t *testing.T) {
	isolateActions(t)
	remote, r := testRepo(t)
	r("commit", "--allow-empty", "-m", "base")
	repo, g := testRepo(t)
	g("remote", "add", "origin", remote)
	g("fetch", "origin")
	g("switch", "-C", "main", "--track", "origin/main")
	r("commit", "--allow-empty", "-m", "upstream")
	executeAction(t, Action{Repo: repo, Kind: "Pull"})
	r("switch", "-c", "other")
	g("commit", "--allow-empty", "-m", "local")
	if _, err := (Action{Repo: repo, Kind: "Pull"}).Preview(t.Context()); !errors.Is(err, ErrUpToDate) {
		t.Fatal("local branch ahead", err)
	}
	a := Action{Repo: repo, Kind: "Push"}
	executeAction(t, a)
	local, err := a.git(t.Context(), "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	a.Repo = remote
	got, err := a.git(t.Context(), "rev-parse", "refs/heads/main")
	if err != nil || got != local {
		t.Fatalf("remote = %s, %v", got, err)
	}
	r("switch", "main")
	r("commit", "--allow-empty", "-m", "remote change")
	g("commit", "--allow-empty", "-m", "local change")
	before, err := ResolveHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	p, err := (Action{Repo: repo, Kind: "Pull"}).Preview(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Execute(t.Context()); err == nil || !strings.Contains(err.Error(), "无法快进") {
		t.Fatal(err)
	}
	if head, err := ResolveHead(t.Context(), repo); err != nil || head != before {
		t.Fatal(head, err)
	}
}

func TestMatchChanges(t *testing.T) {
	repo, git := testRepo(t)
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(repo, "demo.txt"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-m", "title", "-m", "body")
	}
	write("[Token].*")
	write("different")
	rows, err := Read(t.Context(), repo)
	if err != nil || rows[0].Body != "body\n" {
		t.Fatal(rows, err)
	}
	for _, pair := range [][2]string{{"", rows[1].ID}, {"", rows[0].ID}, {rows[1].ID, rows[0].ID}} {
		found, err := MatchChanges(t.Context(), repo, pair[0], pair[1], "[token].*")
		if err != nil || !found["demo.txt"] {
			t.Fatal(found, err)
		}
	}
}
