package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCIVersion(t *testing.T) {
	t.Setenv("GITHUB_REF_TYPE", "branch")
	t.Setenv("GITHUB_REF_NAME", "v1.2.3")
	t.Setenv("GITHUB_SHA", "abcdef0123456789")
	if version, err := ciVersion(t.Context()); err != nil || version != "git-abcdef0123" {
		t.Fatalf("branch version = %q, %v", version, err)
	}
	t.Setenv("GITHUB_SHA", "short")
	if _, err := ciVersion(t.Context()); err == nil {
		t.Fatal("accepted a truncated SHA")
	}

	repo := t.TempDir()
	t.Chdir(repo)
	git := func(args ...string) {
		t.Helper()
		base := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + repo}
		if out, err := exec.CommandContext(t.Context(), "git", append(base, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "base")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	t.Setenv("GITHUB_REF_TYPE", "tag")
	if version, err := ciVersion(t.Context()); err != nil || version != "1.2.3" {
		t.Fatalf("release version = %q, %v", version, err)
	}
	git("commit", "--allow-empty", "-m", "local only")
	if _, err := ciVersion(t.Context()); err == nil {
		t.Fatal("accepted release outside origin/main")
	}
}

func TestChecksumFile(t *testing.T) {
	app := filepath.Join(t.TempDir(), "gitkite")
	if err := os.WriteFile(app, []byte("abc"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeChecksum(app); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(app + ".sha256")
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  gitkite\n"
	if err != nil || string(data) != want {
		t.Fatalf("checksum = %q, %v, want %q", data, err, want)
	}
}
