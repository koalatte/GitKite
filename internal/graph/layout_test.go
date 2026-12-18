package graph

import "testing"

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
	if b.Lane != 1 || !b.Incoming {
		t.Fatal(b)
	}
	root := layout.Next("root", nil)
	if root.Outgoing || len(root.Links) != 1 || !root.Links[0].Above || root.Links[0].Lane != 1 {
		t.Fatal(root)
	}
	if next := layout.Next("unrelated", nil); next.Lane != 0 || next.Incoming {
		t.Fatal(next)
	}
}
