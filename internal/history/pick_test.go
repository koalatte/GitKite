package history

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPickRecovery(t *testing.T) {
	for _, kind := range []string{"PickContinue", "PickSkip", "PickAbort"} {
		t.Run(kind, func(t *testing.T) {
			isolateActions(t)
			repo, git := testRepo(t)
			ctx := t.Context()
			write := func(file, value string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(repo, file), []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			commit := func(file, value string) string {
				t.Helper()
				write(file, value)
				git("add", "--", file)
				git("commit", "-m", value)
				id, err := ResolveHead(ctx, repo)
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			commit("note", "base")
			git("switch", "-c", "source")
			first := commit("first", "first change")
			conflict := commit("note", "other version")
			last := commit("last", "last change")
			git("switch", "main")
			head := commit("note", "main version")
			a := Action{Repo: repo, Kind: "Pick", Selected: first + " " + conflict + " " + last}
			p, err := a.Preview(ctx)
			if err != nil {
				t.Fatal(err)
			}
			write("note", "external")
			if err := p.Execute(ctx); !errors.Is(err, ErrChanged) {
				t.Fatal(err)
			}
			write("note", "main version")
			if err := p.Execute(ctx); !errors.Is(err, ErrPickPaused) {
				t.Fatal(err)
			}
			w, err := ReadWorktree(ctx, repo)
			if err != nil || w.Pick != conflict || len(w.Unstaged) != 1 || w.Unstaged[0].Status != "U" {
				t.Fatal(w, err)
			}
			a = Action{Repo: repo, Kind: kind, Selected: w.Pick}
			if kind == "PickAbort" {
				preview, err := a.Preview(ctx)
				if err != nil || !strings.Contains(preview.Summary, "last change") {
					t.Fatal(preview.Summary, err)
				}
				dir, err := GitDir(ctx, repo)
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, "sequencer", "todo")
				todo, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("pick "+last+" last change\n"), 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := a.Preview(ctx); !errors.Is(err, ErrChanged) {
					t.Fatal("mismatched sequencer item", err)
				}
				if err := preview.Execute(ctx); !errors.Is(err, ErrChanged) || PickHead(dir) != conflict {
					t.Fatal("aborted a different sequence", err)
				}
				if err := os.WriteFile(path, todo, 0600); err != nil {
					t.Fatal(err)
				}
			}
			want := "main version"
			if kind == "PickContinue" {
				if _, err := a.Preview(ctx); err == nil {
					t.Fatal("unmerged index allowed")
				}
				want = "resolved"
				write("note", want)
				w, err = ReadWorktree(ctx, repo)
				if err != nil {
					t.Fatal(err)
				}
				w, err = (WorktreeEdit{Preview: w, File: w.Unstaged[0]}).Execute(ctx)
				if err != nil || len(w.Staged) != 1 {
					t.Fatal(w, err)
				}
				if _, err := (WorktreeEdit{Preview: w, Message: "wrong"}).Execute(ctx); !errors.Is(err, ErrPickPaused) {
					t.Fatal(err)
				}
			}
			executeAction(t, a)
			after, err := ReadWorktree(ctx, repo)
			if err != nil || after.Branch != "main" || after.Count != 0 || after.Pick != "" || after.Blocked != "" || (after.Head == head) != (kind == "PickAbort") {
				t.Fatal(after, err)
			}
			if data, err := os.ReadFile(filepath.Join(repo, "note")); err != nil || string(data) != want {
				t.Fatal(string(data), err)
			}
			for _, name := range []string{"first", "last"} {
				_, err := os.Stat(filepath.Join(repo, name))
				if os.IsNotExist(err) != (kind == "PickAbort") {
					t.Fatal(name, err)
				}
			}
		})
	}
}

func TestPickMerge(t *testing.T) {
	isolateActions(t)
	repo, git := testRepo(t)
	ctx := t.Context()
	git("commit", "--allow-empty", "-m", "base")
	for _, branch := range []string{"a", "b"} {
		git("switch", "-c", branch, "main")
		if err := os.WriteFile(filepath.Join(repo, branch), []byte(branch), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", branch)
		git("commit", "-m", branch)
	}
	git("merge", "a", "-m", "merge")
	merge, err := ResolveHead(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	git("switch", "main")
	a := Action{Repo: repo, Kind: "Pick", Selected: merge}
	if _, err := a.Preview(ctx); err == nil {
		t.Fatal("missing mainline accepted")
	}
	a.Mainline = 2
	p, err := a.Preview(ctx)
	if err != nil || !strings.Contains(p.Summary, "A  b") {
		t.Fatal(p.Summary, err)
	}
	if err := p.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "b")); err != nil || string(data) != "b" {
		t.Fatal(string(data), err)
	}
	if _, err := os.Stat(filepath.Join(repo, "a")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
