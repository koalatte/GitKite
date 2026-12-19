package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshot(t *testing.T) {
	repo, git := testRepo(t)
	git("commit", "--allow-empty", "-m", "empty root")
	if files, err := Snapshot(t.Context(), repo, "HEAD", nil); err != nil || len(files) != 0 {
		t.Fatalf("empty tree: %v %v", files, err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const special = "-中文 [1].txt"
	write(special, "Historical [text]\n")
	write("blank", "")
	write("binary", "a\x00b")
	write("old", "original\n")
	write("remove", "deleted\n")
	git("add", "-A")
	git("commit", "-m", "base")
	git("mv", "old", "renamed")
	git("rm", "remove")
	git("commit", "-m", "change")
	write(special, "local work\n")
	detail, err := Compare(t.Context(), repo, "HEAD^", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Snapshot(t.Context(), repo, "HEAD", detail.Files)
	if err != nil || len(files) != 4 {
		t.Fatalf("snapshot: %v %v", files, err)
	}
	for _, file := range files {
		if file.Path == "renamed" {
			if file.Status != "R" || file.OldPath != "old" || file.ObjectID != "" {
				t.Fatalf("rename: %+v", file)
			}
			continue
		}
		data, err := ReadSnapshotFile(t.Context(), repo, file)
		if err != nil {
			t.Fatal(err)
		}
		switch file.Path {
		case special:
			if data.Text != "Historical [text]\n" {
				t.Fatalf("file: %+v", data)
			}
		case "blank":
			if data.Text != "" || data.Binary {
				t.Fatalf("empty: %+v", data)
			}
		case "binary":
			if !data.Binary {
				t.Fatal("missed binary file")
			}
		default:
			t.Fatalf("unexpected file: %+v", file)
		}
	}
	paths, err := MatchSnapshot(t.Context(), repo, "HEAD", "[TEXT]")
	if err != nil || !paths[special] || len(paths) != 1 {
		t.Fatalf("matches: %v %v", paths, err)
	}
	paths, err = MatchSnapshot(t.Context(), repo, "HEAD", "local work")
	if err != nil || len(paths) != 0 {
		t.Fatalf("working copy leaked: %v %v", paths, err)
	}
	for _, invalid := range []string{"", "--cached"} {
		if _, err := MatchSnapshot(t.Context(), repo, invalid, "local work"); err == nil {
			t.Fatalf("accepted invalid revision %q", invalid)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Snapshot(ctx, repo, "HEAD", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := Snapshot(t.Context(), repo, "missing-revision", nil); err == nil {
		t.Fatal("missing commit accepted")
	}
}
