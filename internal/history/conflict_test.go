package history

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func conflictRepo(t *testing.T) (string, func(args ...string) string) {
	t.Helper()
	repo := t.TempDir()
	hooks := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.autocrlf=false", "-c", "core.hooksPath=" + hooks}
		cmd := exec.CommandContext(t.Context(), "git", append(flags, args...)...)
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(data))
		}
		return strings.TrimSpace(string(data))
	}
	git("init", "-b", "main")
	return repo, git
}

func runGitAllowFail(t *testing.T, repo string, args ...string) {
	t.Helper()
	hooks := t.TempDir()
	flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.autocrlf=false", "-c", "core.hooksPath=" + hooks}
	cmd := exec.CommandContext(t.Context(), "git", append(flags, args...)...)
	_ = cmd.Run()
}

func TestConflictMergeResolveAndUndo(t *testing.T) {
	repo, git := conflictRepo(t)
	file := filepath.Join(repo, "app.txt")
	const mid = "m1\nm2\nm3\nm4\nm5\n"
	if err := os.WriteFile(file, []byte("header\nline1\n"+mid+"line2\nfooter\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "app.txt")
	git("commit", "-m", "base")

	git("checkout", "-b", "feature")
	if err := os.WriteFile(file, []byte("header\nfeature1\n"+mid+"feature2\nfooter\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "feature change")

	git("checkout", "main")
	if err := os.WriteFile(file, []byte("header\nmain1\n"+mid+"main2\nfooter\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "main change")

	runGitAllowFail(t, repo, "merge", "feature")

	cf, err := ReadConflict(t.Context(), repo, "app.txt")
	if err != nil {
		t.Fatal(err)
	}
	if cf.Operation != "Merge" || cf.OursTitle != "main" || cf.TheirsTitle != "feature" {
		t.Fatalf("unexpected header: op=%q ours=%q theirs=%q", cf.Operation, cf.OursTitle, cf.TheirsTitle)
	}
	if !cf.Base.Present || cf.SpecialReason != "" {
		t.Fatalf("expected text conflict with base: base=%v special=%q", cf.Base.Present, cf.SpecialReason)
	}
	if cf.ConflictCount() != 2 || cf.Remaining() != 2 {
		t.Fatalf("expected 2 conflicts, got count=%d remaining=%d", cf.ConflictCount(), cf.Remaining())
	}
	if cf.CanSave() {
		t.Fatal("should not save while conflicts remain")
	}

	var idxs []int
	for i := range cf.Segments {
		if cf.Segments[i].IsConflict {
			idxs = append(idxs, i)
		}
	}
	cf.Segments[idxs[0]].Apply(ConflictOurs, "")
	cf.Segments[idxs[0]].Undo()
	if cf.Remaining() != 2 {
		t.Fatalf("undo failed, remaining=%d", cf.Remaining())
	}
	cf.Segments[idxs[0]].Apply(ConflictBoth, "")
	cf.Segments[idxs[1]].Apply(ConflictManual, "custom2\n")
	if cf.Remaining() != 0 || !cf.CanSave() {
		t.Fatalf("expected ready to save, remaining=%d canSave=%v", cf.Remaining(), cf.CanSave())
	}

	// Reject manual text still containing conflict markers.
	cf.Segments[idxs[1]].Apply(ConflictManual, "<<<<<<< ours\nbad\n>>>>>>> theirs\n")
	if cf.CanSave() {
		t.Fatal("must reject manual text with conflict markers")
	}
	cf.Segments[idxs[1]].Undo()

	after, err := ConflictSave{Conflict: cf}.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if after.Count == 0 {
		t.Fatal("expected staged file in worktree after save")
	}
	unmerged := git("ls-files", "-u", "--", "app.txt")
	if unmerged != "" {
		t.Fatalf("index still has unmerged entries: %q", unmerged)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := "header\nmain1\nfeature1\n" + mid + "custom2\nfooter\n"
	if string(data) != want {
		t.Fatalf("got %q, want %q", string(data), want)
	}
}

func TestConflictRejectsStaleWrite(t *testing.T) {
	repo, git := conflictRepo(t)
	file := filepath.Join(repo, "note.txt")
	if err := os.WriteFile(file, []byte("base\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "note.txt")
	git("commit", "-m", "base")

	git("checkout", "-b", "topic")
	if err := os.WriteFile(file, []byte("topic\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "topic")

	git("checkout", "main")
	if err := os.WriteFile(file, []byte("main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "main")

	runGitAllowFail(t, repo, "merge", "topic")

	cf, err := ReadConflict(t.Context(), repo, "note.txt")
	if err != nil {
		t.Fatal(err)
	}
	for i := range cf.Segments {
		if cf.Segments[i].IsConflict {
			cf.Segments[i].Apply(ConflictTheirs, "")
		}
	}
	// External edit invalidates the snapshot.
	if err := os.WriteFile(file, []byte("external edit\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := (ConflictSave{Conflict: cf}).Execute(t.Context()); !errors.Is(err, ErrChanged) {
		t.Fatalf("expected ErrChanged, got %v", err)
	}
	got, _ := os.ReadFile(file)
	if string(got) != "external edit\n" {
		t.Fatalf("stale write overwrote external edit: %q", string(got))
	}
}

func TestConflictModifyDeleteAndCherryPick(t *testing.T) {
	repo, git := conflictRepo(t)
	file := filepath.Join(repo, "doc.txt")
	if err := os.WriteFile(file, []byte("v1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "doc.txt")
	git("commit", "-m", "base")

	git("checkout", "-b", "side")
	git("rm", "doc.txt")
	git("commit", "-m", "delete doc")
	sideID := git("rev-parse", "HEAD")

	git("checkout", "main")
	if err := os.WriteFile(file, []byte("v2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "modify doc")

	runGitAllowFail(t, repo, "cherry-pick", sideID)

	cf, err := ReadConflict(t.Context(), repo, "doc.txt")
	if err != nil {
		t.Fatal(err)
	}
	if cf.Operation != "Cherry-pick" || cf.TheirsTitle != sideID[:8] {
		t.Fatalf("unexpected op/title: %q / %q", cf.Operation, cf.TheirsTitle)
	}
	if cf.SpecialReason == "" || !cf.Ours.Present || cf.Theirs.Present {
		t.Fatalf("expected modify/delete special conflict: %+v", cf.SpecialReason)
	}
	cf.SpecialChoice = SpecialDelete
	if !cf.CanSave() {
		t.Fatal("expected delete choice to be savable")
	}
	if _, err := (ConflictSave{Conflict: cf}).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("expected deleted file, stat err=%v", err)
	}
	if unmerged := git("ls-files", "-u", "--", "doc.txt"); unmerged != "" {
		t.Fatalf("unmerged remains: %q", unmerged)
	}
}

func TestConflictBinary(t *testing.T) {
	repo, git := conflictRepo(t)
	file := filepath.Join(repo, "blob.bin")
	if err := os.WriteFile(file, []byte{0, 1, 2}, 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "blob.bin")
	git("commit", "-m", "base")

	git("checkout", "-b", "other")
	if err := os.WriteFile(file, []byte{0, 3, 4}, 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "other bin")

	git("checkout", "main")
	if err := os.WriteFile(file, []byte{0, 5, 6}, 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "main bin")

	runGitAllowFail(t, repo, "merge", "other")

	cf, err := ReadConflict(t.Context(), repo, "blob.bin")
	if err != nil {
		t.Fatal(err)
	}
	if cf.SpecialReason == "" || !cf.Ours.Binary || !cf.Theirs.Binary {
		t.Fatalf("expected binary special conflict: reason=%q", cf.SpecialReason)
	}
	cf.SpecialChoice = SpecialTheirs
	if _, err := (ConflictSave{Conflict: cf}).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	if len(got) != 3 || got[1] != 3 || got[2] != 4 {
		t.Fatalf("unexpected binary content: %v", got)
	}
}
