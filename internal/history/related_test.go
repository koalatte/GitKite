package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelatedWorktrees(t *testing.T) {
	repo, git := testRepo(t)
	entries, err := ReadWorktrees(t.Context(), repo)
	if err != nil || len(entries) != 1 || !entries[0].Available || !strings.HasSuffix(entries[0].Label, " · main") {
		t.Fatalf("empty repository: %+v, %v", entries, err)
	}
	git("commit", "--allow-empty", "-m", "base")
	id, err := ResolveHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "开发 [one]")
	git("worktree", "add", "--detach", linked, "HEAD")
	entries, err = ReadWorktrees(t.Context(), linked)
	if err != nil || len(entries) != 2 || !entries[1].Available || entries[1].Label != "开发 [one] · "+id[:8] {
		t.Fatalf("detached checkout: %+v, %v", entries, err)
	}
	if err := os.Rename(linked, linked+"-moved"); err != nil {
		t.Fatal(err)
	}
	entries, err = ReadWorktrees(t.Context(), repo)
	if err != nil || len(entries) != 2 || entries[1].Available {
		t.Fatalf("missing checkout: %+v, %v", entries, err)
	}
}

func TestRelatedSubmoduleIndex(t *testing.T) {
	repo, git := testRepo(t)
	git("commit", "--allow-empty", "-m", "base")
	id, err := ResolveHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	const name = "deps/未检出 [mod]"
	git("update-index", "--add", "--cacheinfo", "160000", id, name)
	path := filepath.Join(repo, name)
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatal(err)
	}
	for _, broken := range []bool{false, true} {
		if broken {
			if err := os.WriteFile(filepath.Join(path, ".git"), []byte("gitdir: ../missing\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		entries, err := ReadSubmodules(t.Context(), filepath.Join(repo, "deps"))
		if err != nil || len(entries) != 1 || entries[0].Label != name || entries[0].Available {
			t.Fatalf("unavailable gitlink (broken=%v): %+v, %v", broken, entries, err)
		}
	}
}

func TestRelatedCancellation(t *testing.T) {
	repo, _ := testRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, read := range []func(context.Context, string) ([]RelatedRepo, error){ReadWorktrees, ReadSubmodules} {
		if rows, err := read(ctx, repo); !errors.Is(err, context.Canceled) || len(rows) != 0 {
			t.Fatalf("cancelled: %+v, %v", rows, err)
		}
	}
}
