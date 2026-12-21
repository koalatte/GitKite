package graph

import (
	"fmt"
	"slices"
	"testing"
)

func TestMergeReusesPendingParent(t *testing.T) {
	var layout Layout
	layout.Next("topic", []string{"shared"})
	merge := layout.Next("merge", []string{"main", "shared", "other"})
	if merge.Lane != 1 || !merge.Outgoing || !merge.Merge || len(merge.Links) != 2 || merge.Links[0] != (Link{Lane: 0, Shared: true}) || merge.Links[1] != (Link{Lane: 2}) {
		t.Fatalf("merge should connect to existing lane 0 and new lane 2: %+v", merge)
	}
	other := layout.Next("other", []string{"shared"})
	if other.Lane != 2 || !other.Incoming || other.Outgoing || len(other.Links) != 1 || other.Links[0].Lane != 0 {
		t.Fatalf("shared first parent: %+v", other)
	}
	if next := layout.Next("next", nil); next.Lane != 2 || len(next.Through) != 2 {
		t.Fatalf("joined lane unavailable: %+v", next)
	}
	if shared := layout.Next("shared", nil); shared.Lane != 0 || !shared.Incoming || len(shared.Links) != 0 {
		t.Fatalf("duplicate paths to shared parent: %+v", shared)
	}
}

func TestSharedFirstParentLeavesRoomForMerge(t *testing.T) {
	var layout Layout
	layout.Next("tip", []string{"base"})
	merge := layout.Next("merge", []string{"base", "topic"})
	if merge.Lane != 1 || merge.Outgoing || len(merge.Links) != 2 || merge.Links[0] != (Link{Lane: 0, Shared: true}) || merge.Links[1] != (Link{Lane: 2}) {
		t.Fatal(merge)
	}
	if topic := layout.Next("topic", []string{"base"}); topic.Lane != 2 || !topic.Incoming || topic.Outgoing {
		t.Fatal(topic)
	}
}

func TestBranchJoinsAfterUnrelatedRows(t *testing.T) {
	var layout Layout
	merge := layout.Next("m", []string{"a", "b"})
	if !merge.Merge || len(merge.Links) != 1 || merge.Links[0].Lane != 1 {
		t.Fatal(merge)
	}
	a := layout.Next("a", []string{"root"})
	if a.Lane != 0 || len(a.Through) != 1 || a.Through[0] != 1 {
		t.Fatal(a)
	}
	b := layout.Next("b", []string{"root"})
	if b.Lane != 1 || !b.Incoming || b.Outgoing || len(b.Links) != 1 || b.Links[0] != (Link{Lane: 0, Shared: true}) {
		t.Fatal(b)
	}
	root := layout.Next("root", nil)
	if root.Lane != 0 || !root.Incoming || root.Outgoing || len(root.Links) != 0 {
		t.Fatal(root)
	}
	if next := layout.Next("unrelated", nil); next.Lane != 0 || next.Incoming {
		t.Fatal(next)
	}
}

func TestSlabIsolationAcrossManyRows(t *testing.T) {
	var layout Layout
	var rows []Row
	var expectedThrough [][]int
	var expectedLinks [][]Link
	for i := range 200 {
		id := fmt.Sprintf("c%d", i)
		parents := []string{fmt.Sprintf("p%d", i)}
		if i%3 == 0 {
			parents = append(parents, fmt.Sprintf("s%d", i), fmt.Sprintf("t%d", i))
		}
		r := layout.Next(id, parents)
		rows = append(rows, r)
		expectedThrough = append(expectedThrough, slices.Clone(r.Through))
		expectedLinks = append(expectedLinks, slices.Clone(r.Links))
	}
	for i, r := range rows {
		if !slices.Equal(r.Through, expectedThrough[i]) {
			t.Fatalf("row %d Through mutated: got %v want %v", i, r.Through, expectedThrough[i])
		}
		if !slices.Equal(r.Links, expectedLinks[i]) {
			t.Fatalf("row %d Links mutated: got %v want %v", i, r.Links, expectedLinks[i])
		}
	}
}
