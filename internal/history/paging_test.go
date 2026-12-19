package history

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestInterleavedHistory(t *testing.T) {
	repo, git := testRepo(t)
	t.Setenv("GIT_AUTHOR_DATE", "2024-01-01T00:00:00Z")
	commit := func(subject, date string) {
		t.Helper()
		t.Setenv("GIT_COMMITTER_DATE", "2025-01-01T"+date+":00Z")
		git("commit", "--allow-empty", "-m", subject)
	}
	commit("base", "09:00")
	git("branch", "topic")
	commit("main older", "10:00")
	commit("main latest", "12:00")
	git("switch", "topic")
	commit("topic change", "11:00")
	rows, err := Read(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, c := range rows {
		subjects = append(subjects, c.Subject)
	}
	if !slices.Equal(subjects, []string{"main latest", "topic change", "main older", "base"}) {
		t.Errorf("date order: %v", subjects)
	}
	want := time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC).Local().Format("2006-01-02 15:04")
	if len(rows) == 0 || rows[0].Date != want {
		t.Errorf("expected local commit time %s, got %v", want, rows)
	}
	for _, order := range []Order{DateOrder, TopoOrder} {
		all, err := order.Read(t.Context(), repo)
		if err != nil || len(all) != 4 {
			t.Fatalf("order %d: %v, %v", order, all, err)
		}
		if order == TopoOrder && (all[1].Subject != "main older" || all[2].Subject != "topic change") {
			t.Fatalf("topological grouping: %v", all)
		}
		paged := all[:1:1]
		err = order.Continue(t.Context(), repo, 1, all[0].ID, func(batch []Commit) error {
			paged = append(paged, batch...)
			return nil
		})
		if err != nil || !reflect.DeepEqual(paged, all) {
			t.Errorf("order %d: resumed %v, want %v, %v", order, paged, all, err)
		}
	}
}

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
