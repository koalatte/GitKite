package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadPatch(t *testing.T) {
	repo, git := testRepo(t)
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		git("--literal-pathspecs", "add", "--", name)
	}
	name := "-根 [1].txt"
	write(name, "old line\n")
	write("-根 1.txt", "unrelated\n")
	git("commit", "-m", "root")
	check := func(file Change, want string) {
		t.Helper()
		patch, err := ReadPatch(t.Context(), repo, "HEAD", file)
		if err != nil || patch.Truncated || !strings.Contains(patch.Text, want) || strings.Contains(patch.Text, "unrelated") {
			t.Fatalf("patch: %v %v", patch, err)
		}
	}
	check(Change{Path: name}, "+old line")
	git("mv", "--", name, "new.txt")
	git("commit", "-m", "rename")
	check(Change{OldPath: name, Path: "new.txt"}, "rename to new.txt")
	full, err := (PatchOptions{Full: true}).Read(t.Context(), repo, "HEAD^", "HEAD", Change{OldPath: name, Path: "new.txt"})
	if err != nil || !strings.Contains(full.Text, " old line") {
		t.Fatalf("renamed text: %+v %v", full, err)
	}
	git("switch", "-c", "feature")
	write("new.txt", "changed\n")
	git("commit", "-m", "feature")
	git("switch", "main")
	git("merge", "--no-ff", "-m", "merge", "feature")
	check(Change{Path: "new.txt"}, "+changed")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadPatch(ctx, repo, "HEAD", Change{Path: "new.txt"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	write("large.txt", strings.Repeat("a", maxPreviewBytes+1))
	git("commit", "-m", "large")
	patch, err := ReadPatch(t.Context(), repo, "HEAD", Change{Path: "large.txt"})
	if err != nil || !patch.Truncated || len(patch.Text) != maxPreviewBytes {
		t.Fatalf("%d, %v, %v", len(patch.Text), patch.Truncated, err)
	}
}
