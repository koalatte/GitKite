package history

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReadBlame(t *testing.T) {
	repo, git := testRepo(t)
	name := "-例 [1].txt"
	read := func(id string) (Blame, error) {
		return ReadBlame(t.Context(), repo, id, name, []LineRange{{1, 3}, {5, 5}})
	}
	if _, err := read("HEAD"); err == nil {
		t.Fatal("blame succeeded on an empty repository")
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		git("--literal-pathspecs", "add", "--", name)
	}
	write("one\ntwo\nthree\nfour\nfive")
	git("commit", "-m", "root", "--author=First Author <a@example.invalid>", "--date=2025-07-18T10:00:00+00:00")
	git("switch", "-c", "topic")
	write("one\nchanged\nthree\nfour\nfive")
	git("commit", "-m", "change", "--author=林晓 <b@example.invalid>")
	git("switch", "main")
	git("merge", "--no-ff", "-m", "merge", "topic")
	for _, id := range []string{"HEAD", "HEAD^1"} {
		spans, err := read(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{1, 2, 3, 5} {
			span, ok := spans.At(n)
			want := "First Author"
			if n == 2 && id == "HEAD" {
				want = "林晓"
			}
			if !ok || span.Author != want || len(span.ID) < 40 || want == "First Author" && span.Date.UTC().Format("2006/01/02") != "2025/07/18" {
				t.Fatalf("%s line %d: %+v", id, n, span)
			}
		}
		if _, ok := spans.At(4); ok {
			t.Fatal("omitted line has blame")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadBlame(ctx, repo, "HEAD", name, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
