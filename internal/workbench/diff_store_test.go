package workbench

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/ui/textview"
)

func TestEmptySnapshotPreview(t *testing.T) {
	repo, git := menuRepo(t)
	for name, text := range map[string]string{"empty.txt": "", "other.txt": "other contents"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", "--", "empty.txt", "other.txt")
	git("commit", "-m", "add files")
	git("commit", "--allow-empty", "-m", "unchanged files")
	w := newWorkspace(repo, "dev", "")
	s := openSession(t, w)
	waitLabel(t, s, "查看全部文件")
	clickLabel(t, s, "查看全部文件")
	waitLabel(t, s, "empty.txt")
	clickLabel(t, s, "empty.txt")
	waitLabel(t, s, "空文件")
	clickLabel(t, s, "other.txt")
	waitLabel(t, s, "other contents")
	if err := s.Keys("escape"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "提交图")
}

func TestDiffStoreCompressionAndEdgeCases(t *testing.T) {
	measurePatch := func(name string, lines int, body string) float64 {
		runtime.GC()
		var before, after, released runtime.MemStats
		runtime.ReadMemStats(&before)
		var b strings.Builder
		b.Grow(64 + lines*len(body))
		fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", lines)
		for range lines {
			b.WriteString(body)
		}
		raw := b.String()

		start := time.Now()
		d := &diffView{raw: raw}
		d.source, d.overflow = parsePatch(raw)
		d.display(splitDiff)
		elapsed := time.Since(start)
		d.display(unifiedDiff)
		if d.unifiedCount() != lines {
			t.Fatalf("%s: got %d unified rows, want %d", name, d.unifiedCount(), lines)
		}
		d.display(splitDiff)
		runtime.GC()
		runtime.ReadMemStats(&after)
		heapMiB := float64(int64(after.HeapAlloc)-int64(before.HeapAlloc)) / (1024 * 1024)
		pairRuns := len(d.pairRuns)
		rowCount := d.pairCount()
		if rowCount != lines {
			t.Fatalf("%s: got %d split rows, want %d", name, rowCount, lines)
		}
		d.release()
		runtime.GC()
		runtime.ReadMemStats(&released)
		afterReleaseMiB := float64(int64(released.HeapAlloc)-int64(before.HeapAlloc)) / (1024 * 1024)
		t.Logf("%s: parse+align=%v pairRuns=%d heapWithRaw=%.2f MiB afterReleaseDelta=%.2f MiB",
			name, elapsed, pairRuns, heapMiB, afterReleaseMiB)
		return heapMiB
	}

	raw120k := measurePatch("120k +sample", 120000, "+sample\n")
	if raw120k > 4.0 {
		t.Fatalf("120k +sample split heap %.2f MiB exceeds 4.00 MiB target", raw120k)
	}
	_ = measurePatch("524260 +", 524260, "+\n")

	// 超大起始行号（超过 math.MaxInt32）、中文、Tab、CRLF
	raw := "@@ -3000000000,2 +5000000000,2 @@\r\n-旧\t行\r\n+新\t行\r\n 保留\r\n"
	d := &diffView{raw: raw}
	d.source, d.overflow = parsePatch(raw)
	d.display(splitDiff)
	if d.pairCount() != 2 {
		t.Fatalf("expected 2 split rows, got %d", d.pairCount())
	}
	l0, r0 := d.pairAt(0)
	if d.lineText(l0) != "-旧\t行" || d.lineText(r0) != "+新\t行" {
		t.Fatalf("CRLF/UTF-8/Tab mismatch: %q / %q", d.lineText(l0), d.lineText(r0))
	}
	if d.oldLineNumber(0+1) != 3000000000 || d.newLineNumber(0+2) != 5000000000 {
		t.Fatalf("large line numbers lost: old=%d new=%d", d.oldLineNumber(1), d.newLineNumber(2))
	}
	oldRanges := blameRanges(d.source, d.overflow, true)
	newRanges := blameRanges(d.source, d.overflow, false)
	if len(oldRanges) != 1 || oldRanges[0].First != 3000000000 || oldRanges[0].Last != 3000000001 {
		t.Fatalf("blame old ranges mismatch: %+v", oldRanges)
	}
	if len(newRanges) != 1 || newRanges[0].First != 5000000000 || newRanges[0].Last != 5000000001 {
		t.Fatalf("blame new ranges mismatch: %+v", newRanges)
	}
	rightSrc := diffCodeSource{d: d, side: diffRight}
	if got := rightSrc.extractSelection(textview.Point{Line: 0, Byte: 0}, textview.Point{Line: 1, Byte: len(" 保留")}); got != "新\t行\n保留" {
		t.Fatalf("extractSelection mismatch: %q", got)
	}
	// 单栏视图共享同一份 source 与 raw
	d.display(unifiedDiff)
	if d.unifiedCount() != 3 || d.unifiedLineAt(0) != &d.source[1] || d.unifiedLineAt(1) != &d.source[2] {
		t.Fatalf("unified view did not share parsed source")
	}
}
