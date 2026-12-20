package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryCreation(t *testing.T) {
	isolateActions(t)
	ctx := t.Context()
	dir := t.TempDir()
	if _, err := Read(ctx, dir); !errors.Is(err, ErrNotRepository) {
		t.Fatal(err)
	}
	if err := Init(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if err := Init(ctx, dir); err == nil {
		t.Fatal("reinitialized an existing repository")
	}
	child := filepath.Join(dir, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Init(ctx, child); err == nil {
		t.Fatal("created nested repository")
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{broken, filepath.Join(dir, "missing")} {
		if _, err := Read(ctx, path); err == nil || errors.Is(err, ErrNotRepository) {
			t.Fatal(path, err)
		}
	}
	source, git := testRepo(t)
	git("commit", "--allow-empty", "-m", "root")
	dst := filepath.Join(t.TempDir(), "目标 repo")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := Clone(cancelled, source, dst); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := Clone(ctx, source, dst); err != nil {
		t.Fatal(err)
	}
	if err := Clone(ctx, dir, dst); err == nil {
		t.Fatal("overwrote nonempty destination")
	}
	original, err := ResolveHead(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := ResolveHead(ctx, dst); err != nil || id != original {
		t.Fatal(id, err)
	}
}
