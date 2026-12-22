package workbench

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

const lineOverflowSentinel int32 = -1

// patchLine stores byte offsets into the shared raw patch text and compact line
// numbers so large diffs keep zero per-line string headers or heap pointers.
type patchLine struct {
	start uint32
	end   uint32
	old   int32
	new   int32
}

type diffOverflow struct {
	old map[int]int
	new map[int]int
}

func (o *diffOverflow) setOld(idx, line int) {
	if o.old == nil {
		o.old = make(map[int]int)
	}
	o.old[idx] = line
}

func (o *diffOverflow) setNew(idx, line int) {
	if o.new == nil {
		o.new = make(map[int]int)
	}
	o.new[idx] = line
}

// lineRun encodes a contiguous slice of source indices for unified diff rows.
type lineRun struct {
	rowStart int32
	rowLen   int32
	srcStart int32
}

// pairRun encodes a contiguous run of aligned split diff rows. left/right < 0
// represents empty placeholder rows on that side.
type pairRun struct {
	rowStart int32
	rowLen   int32
	left     int32
	right    int32
}

func (r pairRun) canExtend(left, right int32) bool {
	if left < 0 {
		if r.left >= 0 {
			return false
		}
	} else if r.left < 0 || r.left+r.rowLen != left {
		return false
	}
	if right < 0 {
		if r.right >= 0 {
			return false
		}
	} else if r.right < 0 || r.right+r.rowLen != right {
		return false
	}
	return true
}

func appendPairRun(runs []pairRun, left, right int32) []pairRun {
	n := len(runs)
	if n > 0 && runs[n-1].canExtend(left, right) {
		runs[n-1].rowLen++
		return runs
	}
	var start int32
	if n > 0 {
		start = runs[n-1].rowStart + runs[n-1].rowLen
	}
	return append(runs, pairRun{rowStart: start, rowLen: 1, left: left, right: right})
}

func appendLineRun(runs []lineRun, src int32) []lineRun {
	n := len(runs)
	if n > 0 && runs[n-1].srcStart+runs[n-1].rowLen == src {
		runs[n-1].rowLen++
		return runs
	}
	var start int32
	if n > 0 {
		start = runs[n-1].rowStart + runs[n-1].rowLen
	}
	return append(runs, lineRun{rowStart: start, rowLen: 1, srcStart: src})
}

func parsePatch(text string) (source []patchLine, overflow *diffOverflow) {
	source = make([]patchLine, 0, strings.Count(text, "\n")+1)
	var oldLine, newLine int
	inHunk := false
	for off := 0; off < len(text); {
		nl := strings.IndexByte(text[off:], '\n')
		var lineEnd, nextOff int
		if nl < 0 {
			lineEnd = len(text)
			nextOff = len(text)
		} else {
			lineEnd = off + nl
			nextOff = lineEnd + 1
		}
		if lineEnd > off && text[lineEnd-1] == '\r' {
			lineEnd--
		}
		raw := text[off:lineEnd]
		off = nextOff
		if strings.HasPrefix(raw, "diff ") {
			inHunk = false
		}
		if strings.HasPrefix(raw, "\\ ") {
			continue
		}
		line := patchLine{start: uint32(lineEnd - len(raw)), end: uint32(lineEnd)}
		if strings.HasPrefix(raw, "@@ ") {
			fields := strings.Fields(raw)
			if len(fields) >= 3 {
				oldStart, _, _ := strings.Cut(fields[1][1:], ",")
				newStart, _, _ := strings.Cut(fields[2][1:], ",")
				oldLine, _ = strconv.Atoi(oldStart)
				newLine, _ = strconv.Atoi(newStart)
				inHunk = true
			}
		} else if inHunk && len(raw) > 0 {
			idx := len(source)
			if raw[0] == '-' || raw[0] == ' ' {
				if oldLine > math.MaxInt32 || oldLine < 0 {
					line.old = lineOverflowSentinel
					if overflow == nil {
						overflow = &diffOverflow{}
					}
					overflow.setOld(idx, oldLine)
				} else {
					line.old = int32(oldLine)
				}
				oldLine++
			}
			if raw[0] == '+' || raw[0] == ' ' {
				if newLine > math.MaxInt32 || newLine < 0 {
					line.new = lineOverflowSentinel
					if overflow == nil {
						overflow = &diffOverflow{}
					}
					overflow.setNew(idx, newLine)
				} else {
					line.new = int32(newLine)
				}
				newLine++
			}
		}
		source = append(source, line)
	}
	return source, overflow
}

func parseSnapshot(text string) []patchLine {
	if text == "" {
		// A nil source means the preview is still loading.
		return []patchLine{}
	}
	source := make([]patchLine, 0, strings.Count(text, "\n")+1)
	for off := 0; off < len(text); {
		nl := strings.IndexByte(text[off:], '\n')
		var lineEnd, nextOff int
		if nl < 0 {
			lineEnd = len(text)
			nextOff = len(text)
		} else {
			lineEnd = off + nl
			nextOff = lineEnd + 1
		}
		start := off
		if lineEnd > start && text[lineEnd-1] == '\r' {
			lineEnd--
		}
		off = nextOff
		source = append(source, patchLine{
			start: uint32(start),
			end:   uint32(lineEnd),
			new:   int32(len(source) + 1),
		})
	}
	return source
}

// buildSplitRuns pairs adjacent deletions and insertions within each hunk,
// omitting hunk headers and returning compact run-length pairs plus change starts.
func buildSplitRuns(source []patchLine) (runs []pairRun, changes []int) {
	changed := false
	rowCount := 0
	for i := 0; i < len(source); {
		line := &source[i]
		isOld := line.old != 0
		isNew := line.new != 0
		if isOld == isNew {
			if !isOld {
				// hunk header / diff header
				changed = false
				i++
				continue
			}
			runs = appendPairRun(runs, int32(i), int32(i))
			rowCount++
			changed = false
			i++
			continue
		}
		start := i
		for i < len(source) && source[i].old != 0 && source[i].new == 0 {
			i++
		}
		pivot := i
		for i < len(source) && source[i].old == 0 && source[i].new != 0 {
			i++
		}
		total := max(pivot-start, i-pivot)
		if !changed && total > 0 {
			changes = append(changes, rowCount)
		}
		for j := range total {
			l, r := int32(-1), int32(-1)
			if start+j < pivot {
				l = int32(start + j)
			}
			if pivot+j < i {
				r = int32(pivot + j)
			}
			runs = appendPairRun(runs, l, r)
			rowCount++
		}
		changed = true
	}
	return runs, changes
}

func buildUnifiedRuns(source []patchLine) (runs []lineRun, changes []int) {
	changed := false
	rowCount := 0
	for i := range source {
		line := &source[i]
		edit := (line.old != 0) != (line.new != 0)
		if edit && !changed {
			changes = append(changes, rowCount)
		}
		if edit || line.old != 0 {
			runs = appendLineRun(runs, int32(i))
			rowCount++
		}
		changed = edit
	}
	return runs, changes
}

func (d *diffView) lineText(line *patchLine) string {
	if line == nil || int(line.end) > len(d.raw) || line.start > line.end {
		return ""
	}
	return d.raw[line.start:line.end]
}

func (d *diffView) oldLineNumber(idx int) int {
	if idx < 0 || idx >= len(d.source) {
		return 0
	}
	v := d.source[idx].old
	if v == lineOverflowSentinel && d.overflow != nil {
		return d.overflow.old[idx]
	}
	return int(v)
}

func (d *diffView) newLineNumber(idx int) int {
	if idx < 0 || idx >= len(d.source) {
		return 0
	}
	v := d.source[idx].new
	if v == lineOverflowSentinel && d.overflow != nil {
		return d.overflow.new[idx]
	}
	return int(v)
}

func (d *diffView) pairCount() int {
	if n := len(d.pairRuns); n > 0 {
		last := d.pairRuns[n-1]
		return int(last.rowStart + last.rowLen)
	}
	return 0
}

func (d *diffView) unifiedCount() int {
	if n := len(d.lineRuns); n > 0 {
		last := d.lineRuns[n-1]
		return int(last.rowStart + last.rowLen)
	}
	return 0
}

func (d *diffView) pairIndicesAt(row int) (leftIdx, rightIdx int) {
	runs := d.pairRuns
	if len(runs) == 0 || row < 0 {
		return -1, -1
	}
	i := sort.Search(len(runs), func(i int) bool {
		return int(runs[i].rowStart+runs[i].rowLen) > row
	})
	if i >= len(runs) {
		return -1, -1
	}
	r := runs[i]
	delta := int32(row) - r.rowStart
	leftIdx, rightIdx = -1, -1
	if r.left >= 0 {
		leftIdx = int(r.left + delta)
	}
	if r.right >= 0 {
		rightIdx = int(r.right + delta)
	}
	return leftIdx, rightIdx
}

func (d *diffView) unifiedIndexAt(row int) int {
	runs := d.lineRuns
	if len(runs) == 0 || row < 0 {
		return -1
	}
	i := sort.Search(len(runs), func(i int) bool {
		return int(runs[i].rowStart+runs[i].rowLen) > row
	})
	if i >= len(runs) {
		return -1
	}
	r := runs[i]
	return int(r.srcStart + int32(row) - r.rowStart)
}

func (d *diffView) pairAt(row int) (left, right *patchLine) {
	l, r := d.pairIndicesAt(row)
	if l >= 0 && l < len(d.source) {
		left = &d.source[l]
	}
	if r >= 0 && r < len(d.source) {
		right = &d.source[r]
	}
	return left, right
}

func (d *diffView) unifiedLineAt(row int) *patchLine {
	idx := d.unifiedIndexAt(row)
	if idx >= 0 && idx < len(d.source) {
		return &d.source[idx]
	}
	return nil
}
