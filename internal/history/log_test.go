package history

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testRepo(t *testing.T) (string, func(...string)) {
	t.Helper()
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	git("init", "-b", "main")
	return repo, git
}

func TestReadStashes(t *testing.T) {
	repo, git := testRepo(t)
	if refs, err := ReadStashes(t.Context(), repo); err != nil || len(refs) != 0 {
		t.Fatalf("empty stash: %v, %v", refs, err)
	}
	git("commit", "--allow-empty", "-m", "base")
	for _, name := range []string{"旧草稿", "another: draft"} {
		if err := os.WriteFile(filepath.Join(repo, "notes"), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", "notes")
		git("stash", "push", "-m", name)
	}
	refs, err := ReadStashes(t.Context(), repo)
	if err != nil || len(refs) != 2 {
		t.Fatalf("stash: %v, %v", refs, err)
	}
	for i, name := range []string{"stash@{0}  On main: another: draft", "stash@{1}  On main: 旧草稿"} {
		selector, _, _ := strings.Cut(name, " ")
		id, err := readGit(t.Context(), repo, "rev-parse", "--verify", selector)
		if err != nil || refs[i].Name != name || refs[i].ID != strings.TrimSpace(string(id)) {
			t.Fatalf("%s: %v, %v", selector, refs[i], err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadStashes(ctx, repo); err != context.Canceled {
		t.Fatalf("cancelled: %v", err)
	}
	if _, err := ReadStashes(t.Context(), t.TempDir()); err == nil {
		t.Fatal("expected stash read failure")
	}
}

func TestReadCheckout(t *testing.T) {
	repo, git := testRepo(t)
	check := func(want Checkout) {
		t.Helper()
		got, err := ReadCheckout(t.Context(), repo)
		if err != nil || got != want {
			t.Fatalf("checkout = %+v, %v, want %+v", got, err, want)
		}
	}
	check(Checkout{Branch: "main"})
	git("commit", "--allow-empty", "-m", "base")
	git("switch", "-c", "feature/cache")
	check(Checkout{Branch: "feature/cache"})
	git("switch", "--detach", "HEAD")
	id, err := readGit(t.Context(), repo, "rev-parse", "--short", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	check(Checkout{DetachedID: strings.TrimSpace(string(id))})
	if _, err := ReadCheckout(t.Context(), t.TempDir()); err == nil {
		t.Fatal("expected checkout error outside a repository")
	}
}

func TestReadLocalHistory(t *testing.T) {
	repo, git := testRepo(t)
	rows, err := Read(context.Background(), repo)
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty repository: %v, %v", rows, err)
	}
	git("commit", "--allow-empty", "-m", "根提交 | cache")
	git("commit", "--allow-empty", "-m", "next")
	rows, err = Read(context.Background(), repo)
	if err != nil || len(rows) != 2 || len(rows[0].Parents) != 1 || rows[0].Parents[0] != rows[1].ID || rows[1].Subject != "根提交 | cache" || len(rows[1].Parents) != 0 {
		t.Fatalf("unexpected graph: %v, %v", rows, err)
	}
}

func TestReadDetail(t *testing.T) {
	repo, git := testRepo(t)
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "--", name)
	}
	read := func() Detail {
		t.Helper()
		log, err := Read(t.Context(), repo)
		if err != nil {
			t.Fatal(err)
		}
		d, err := ReadDetail(t.Context(), repo, log[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	write("根 [1].txt", "a\nb\n")
	git("commit", "-m", "base", "-m", "body text")
	if d := read(); d.Body != "body text" || d.Added != 2 || len(d.Files) != 1 || d.Files[0].Path != "根 [1].txt" || d.Files[0].Status != "A" {
		t.Fatalf("root: %+v", d)
	}
	git("switch", "-c", "topic")
	write("topic.txt", "branch\n")
	git("commit", "-m", "topic change")
	git("switch", "main")
	git("mv", "--", "根 [1].txt", "new.txt")
	write("raw.bin", "a\x00b")
	git("commit", "-m", "rename and binary")
	git("merge", "--no-ff", "-m", "join", "topic")
	if d := read(); len(d.Files) != 1 || d.Files[0].Path != "topic.txt" || d.Added != 1 {
		t.Fatalf("merge vs first parent: %+v", d)
	}
	d, err := ReadDetail(t.Context(), repo, "HEAD^1")
	if err != nil || len(d.Files) != 2 || d.Files[0].OldPath != "根 [1].txt" || d.Files[0].Path != "new.txt" || !d.Files[1].Binary {
		t.Fatalf("rename and binary: %+v %v", d, err)
	}
	if d.Files[0].Status != "R" || d.Files[1].Status != "A" {
		t.Fatalf("unexpected file statuses: %+v", d.Files)
	}
	write("new.txt", "b\nc\n")
	git("commit", "-m", "edit")
	if d := read(); d.Added != 1 || d.Deleted != 1 || d.Body != "" {
		t.Fatalf("edit: %+v", d)
	}
	write("new.txt", "b\nc\nextra\n")
	write("empty.txt", "")
	git("rm", "--", "raw.bin")
	git("commit", "-m", "add, append, delete")
	comparison, err := Compare(t.Context(), repo, "HEAD^", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, detail := range []Detail{read(), comparison} {
		files := detail.Files
		if len(files) != 3 || files[0].Status != "A" || files[1].Status != "M" || files[2].Status != "D" || !files[2].Binary {
			t.Fatalf("empty, append-only, binary deletion: %+v", files)
		}
	}
	git("commit", "--allow-empty", "-m", "empty")
	if d := read(); len(d.Files) != 0 {
		t.Fatalf("empty: %+v", d)
	}
	if _, err := ReadDetail(t.Context(), repo, "missing-id"); err == nil {
		t.Fatal("missing commit succeeded")
	}
}

func TestDetailRecordBoundaries(t *testing.T) {
	d, err := parseDetail("body\x00\n2\t1\ta\tb\nc\x00")
	if err != nil || len(d.Files) != 1 || d.Files[0].Path != "a\tb\nc" {
		t.Fatalf("path: %+v %v", d, err)
	}
	if _, err := parseDetail("body\x00\n0\t0\t\x00old\x00"); err == nil {
		t.Fatal("accepted incomplete rename")
	}
}

func TestReadSummariesAndMatchCommitMessages(t *testing.T) {
	repo, git := testRepo(t)
	git("commit", "--allow-empty", "-m", "first", "-m", "alpha [needle].*")
	git("commit", "--allow-empty", "-m", "second", "-m", "plain text")

	full, err := DateOrder.Read(t.Context(), repo)
	if err != nil || len(full) != 2 || full[1].Body == "" {
		t.Fatalf("full read: %+v %v", full, err)
	}
	summaries, err := DateOrder.ReadSummaries(t.Context(), repo)
	if err != nil || len(summaries) != 2 {
		t.Fatalf("summaries: %+v %v", summaries, err)
	}
	for i := range summaries {
		if summaries[i].Body != "" || summaries[i].ID != full[i].ID || summaries[i].Subject != full[i].Subject {
			t.Fatalf("summary[%d] mismatch: got %+v, full %+v", i, summaries[i], full[i])
		}
	}
	var continued []Commit
	if err := DateOrder.ContinueSummaries(t.Context(), repo, 1, summaries[0].ID, func(batch []Commit) error {
		continued = append(continued, batch...)
		return nil
	}); err != nil || len(continued) != 1 || continued[0].ID != summaries[1].ID || continued[0].Body != "" {
		t.Fatalf("continue summaries: %+v %v", continued, err)
	}
	matches, err := MatchCommitMessages(t.Context(), repo, "[NEEDLE].*")
	if err != nil || !matches[summaries[1].ID] || matches[summaries[0].ID] {
		t.Fatalf("match commit messages: %+v %v", matches, err)
	}
}
