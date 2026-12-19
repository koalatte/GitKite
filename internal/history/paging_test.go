package history

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestContinueHistory(t *testing.T) {
	repo, git := testRepo(t)
	if total, err := Count(t.Context(), repo); err != nil || total != 0 {
		t.Fatalf("empty repository count: %d, %v", total, err)
	}
	git("commit", "--allow-empty", "-m", "root")
	git("switch", "-c", "side")
	git("commit", "--allow-empty", "-m", "side change")
	git("switch", "main")
	git("commit", "--allow-empty", "-m", "main change")
	git("merge", "--no-ff", "-m", "merge", "side")
	all, err := Read(t.Context(), repo)
	if err != nil || len(all) != 4 {
		t.Fatal(all, err)
	}
	if total, err := Count(t.Context(), repo); err != nil || total != len(all) {
		t.Fatalf("count across shared history: %d, %v", total, err)
	}
	rows := all[:1:1]
	err = Continue(t.Context(), repo, 1, rows[0].ID, func(page []Commit) error { rows = append(rows, page...); return nil })
	if err != nil || !reflect.DeepEqual(rows, all) {
		t.Fatalf("resumed merge history: %+v, %v", rows, err)
	}
	reject := func([]Commit) error { t.Fatal("published unexpected batch"); return nil }
	if err := Continue(t.Context(), repo, len(all), all[len(all)-1].ID, reject); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Count(ctx, repo); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled count: %v", err)
	}
	if err := Continue(ctx, repo, 1, all[0].ID, reject); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	git("commit", "--allow-empty", "-m", "new tip")
	if err := Continue(t.Context(), repo, 1, all[0].ID, reject); !errors.Is(err, ErrHistoryChanged) {
		t.Fatalf("shifted history: %v", err)
	}
}
