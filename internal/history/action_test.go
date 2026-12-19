package history

import (
	"errors"
	"os"
	"path/filepath"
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
