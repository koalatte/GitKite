package graph

import (
	"fmt"
	"runtime"
	"slices"
	"testing"
	"unsafe"
)

func TestLinkCountAcrossUint16Boundary(t *testing.T) {
	if size := unsafe.Sizeof(Row{}); size > 32 {
		t.Fatalf("row grew to %d bytes", size)
	}
	var layout Layout
	var row, next Row
	for lane := range 65537 {
		layout.appendLink(&row, Link{Lane: lane, Shared: lane%2 == 1})
		if lane >= 65534 && len(layout.Links(row)) != lane+1 {
			t.Fatalf("lost links at count %d", lane+1)
		}
	}
	layout.appendLink(&next, Link{Lane: 1})
	for i, link := range layout.Links(row) {
		if link.Lane != i || link.Shared != (i%2 == 1) {
			t.Fatalf("link %d changed to %+v", i, link)
		}
	}
	if !slices.Equal(layout.Links(next), []Link{{Lane: 1}}) {
		t.Fatal("next row lost its own link")
	}
}

func TestMergeReusesPendingParent(t *testing.T) {
	var layout Layout
	layout.Next("topic", []string{"shared"})
	merge := layout.Next("merge", []string{"main", "shared", "other"})
	links := layout.Links(merge)
	if merge.Lane != 1 || !merge.Outgoing || !merge.Merge || len(links) != 2 || links[0] != (Link{Lane: 0, Shared: true}) || links[1] != (Link{Lane: 2}) {
		t.Fatalf("merge should connect to existing lane 0 and new lane 2: %+v links=%+v", merge, links)
	}
	other := layout.Next("other", []string{"shared"})
	otherLinks := layout.Links(other)
	if other.Lane != 2 || !other.Incoming || other.Outgoing || len(otherLinks) != 1 || otherLinks[0].Lane != 0 {
		t.Fatalf("shared first parent: %+v links=%+v", other, otherLinks)
	}
	if next := layout.Next("next", nil); next.Lane != 2 || len(layout.Through(next)) != 2 {
		t.Fatalf("joined lane unavailable: %+v", next)
	}
	if shared := layout.Next("shared", nil); shared.Lane != 0 || !shared.Incoming || len(layout.Links(shared)) != 0 {
		t.Fatalf("duplicate paths to shared parent: %+v", shared)
	}
}

func TestSharedFirstParentLeavesRoomForMerge(t *testing.T) {
	var layout Layout
	layout.Next("tip", []string{"base"})
	merge := layout.Next("merge", []string{"base", "topic"})
	links := layout.Links(merge)
	if merge.Lane != 1 || merge.Outgoing || len(links) != 2 || links[0] != (Link{Lane: 0, Shared: true}) || links[1] != (Link{Lane: 2}) {
		t.Fatal(merge, links)
	}
	if topic := layout.Next("topic", []string{"base"}); topic.Lane != 2 || !topic.Incoming || topic.Outgoing {
		t.Fatal(topic)
	}
}

func TestBranchJoinsAfterUnrelatedRows(t *testing.T) {
	var layout Layout
	merge := layout.Next("m", []string{"a", "b"})
	if !merge.Merge || len(layout.Links(merge)) != 1 || layout.Links(merge)[0].Lane != 1 {
		t.Fatal(merge)
	}
	a := layout.Next("a", []string{"root"})
	if a.Lane != 0 || !slices.Equal(layout.Through(a), []int{1}) {
		t.Fatal(a, layout.Through(a))
	}
	b := layout.Next("b", []string{"root"})
	if b.Lane != 1 || !b.Incoming || b.Outgoing || !slices.Equal(layout.Links(b), []Link{{Lane: 0, Shared: true}}) {
		t.Fatal(b, layout.Links(b))
	}
	root := layout.Next("root", nil)
	if root.Lane != 0 || !root.Incoming || root.Outgoing || len(layout.Links(root)) != 0 {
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
		expectedThrough = append(expectedThrough, layout.Through(r))
		expectedLinks = append(expectedLinks, layout.Links(r))
	}
	for i, r := range rows {
		if got := layout.Through(r); !slices.Equal(got, expectedThrough[i]) {
			t.Fatalf("row %d Through mutated: got %v want %v", i, got, expectedThrough[i])
		}
		if got := layout.Links(r); !slices.Equal(got, expectedLinks[i]) {
			t.Fatalf("row %d Links mutated: got %v want %v", i, got, expectedLinks[i])
		}
	}
}

func TestCompactThroughOverflowAndWideLanes(t *testing.T) {
	var layout Layout
	var row Row
	want := []int{0, 1, 63, 64, 83, 1024, 65535, 65536, 120000}
	for _, lane := range want {
		layout.appendThrough(&row, lane)
	}
	got := layout.Through(row)
	if !slices.Equal(got, want) {
		t.Fatalf("through mismatch: got %v want %v", got, want)
	}
	var iter []int
	layout.ForEachThrough(row, func(lane int) { iter = append(iter, lane) })
	if !slices.Equal(iter, want) {
		t.Fatalf("ForEachThrough mismatch: got %v want %v", iter, want)
	}
	// 验证分批与一次布局在大宽图（> 84 轨）下完全一致
	const totalCommits = 27154
	const activeLanes = 84
	var full, batched Layout
	var fullRows, batchRows []Row
	buildInput := func(i int) (string, []string) {
		parents := []string{fmt.Sprintf("c%d", i+activeLanes)}
		if i >= activeLanes && i%25 == 0 {
			parents = append(parents, fmt.Sprintf("c%d", i+7))
		}
		return fmt.Sprintf("c%d", i), parents
	}
	for i := range totalCommits {
		id, parents := buildInput(i)
		fullRows = append(fullRows, full.Next(id, parents))
	}
	for start := 0; start < totalCommits; start += 500 {
		for i := start; i < min(start+500, totalCommits); i++ {
			id, parents := buildInput(i)
			batchRows = append(batchRows, batched.Next(id, parents))
		}
	}
	for i := range totalCommits {
		if fullRows[i] != batchRows[i] || len(full.Through(fullRows[i])) != min(i, activeLanes-1) {
			t.Fatalf("row %d lost an active lane or changed layout", i)
		}
		if !slices.Equal(full.Through(fullRows[i]), batched.Through(batchRows[i])) {
			t.Fatalf("row %d through diverged", i)
		}
		if !slices.Equal(full.Links(fullRows[i]), batched.Links(batchRows[i])) {
			t.Fatalf("row %d links diverged", i)
		}
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var bench Layout
	benchRows := make([]Row, 0, totalCommits)
	for i := range totalCommits {
		id, parents := buildInput(i)
		benchRows = append(benchRows, bench.Next(id, parents))
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	heapMiB := float64(int64(after.HeapAlloc)-int64(before.HeapAlloc)) / (1024 * 1024)
	t.Logf("27,154 rows x 84 active lanes graph heap delta = %.2f MiB (target <= 4.00 MiB)", heapMiB)
	runtime.KeepAlive(benchRows)
	runtime.KeepAlive(&bench)
}
