package workbench

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type diffRequest struct {
	repo, id string
	file     history.Change
	seq      uint64
}

type diffView struct {
	key       diffRequest
	load      *ui.EffectState[history.Patch, diffRequest]
	lines     []patchLine
	pairs     []patchPair
	truncated bool
	err       error
	list      ui.ListState
}

func newDiffView() *diffView {
	return &diffView{load: ui.NewEffectKeyed(func(ctx context.Context, key diffRequest) (history.Patch, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return history.ReadPatch(ctx, key.repo, key.id, key.file)
	})}
}

func (h *historyPage) openDiff(id string, file history.Change) {
	d := h.diff
	d.key = diffRequest{repo: h.repo, id: id, file: file, seq: d.key.seq + 1}
	d.lines, d.err, d.truncated = nil, nil, false
	d.pairs = nil
	d.list = ui.ListState{}
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) closeDiff() {
	if h.diff.key.id == "" {
		return
	}
	h.diff.key.id = ""
	h.resume = true
	ui.CurrentFrame().RequestRelayout()
}

type patchLine struct {
	text     string
	old, new int
}

func patchLines(text string) []patchLine {
	var lines []patchLine
	var oldLine, newLine int
	inHunk := false
	for raw := range strings.Lines(text) {
		raw = strings.TrimRight(raw, "\r\n")
		line := patchLine{text: strings.ReplaceAll(raw, "\t", "    ")}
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
			if raw[0] == '-' || raw[0] == ' ' {
				line.old = oldLine
				oldLine++
			}
			if raw[0] == '+' || raw[0] == ' ' {
				line.new = newLine
				newLine++
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// Pair adjacent deletions and insertions within a hunk. The unified view
// keeps the original Git order. Each pair points into the same parsed slice.
type patchPair struct{ left, right *patchLine }

func alignPatch(lines []patchLine) []patchPair {
	var pairs []patchPair
	for i := 0; i < len(lines); {
		line := &lines[i]
		if (line.old == 0) == (line.new == 0) {
			pairs = append(pairs, patchPair{line, line})
			i++
			continue
		}
		start := i
		for i < len(lines) && lines[i].old != 0 && lines[i].new == 0 {
			i++
		}
		pivot := i
		for i < len(lines) && lines[i].old == 0 && lines[i].new != 0 {
			i++
		}
		for j := 0; j < max(pivot-start, i-pivot); j++ {
			var pair patchPair
			if start+j < pivot {
				pair.left = &lines[start+j]
			}
			if pivot+j < i {
				pair.right = &lines[pivot+j]
			}
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

func lineNumber(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (h *historyPage) diffContent(width float32) {
	d := h.diff
	c := h.selected()
	heading().Children(func() {
		if tool("返回历史", backIcon, false).Height(26).Tooltip("返回历史  Esc").Clicked() {
			h.closeDiff()
		}
		ui.Text(d.key.file.Path).Width(0).Grow(1).FontSize(13).Ellipsis()
	})
	from := "空树"
	if len(c.Parents) > 0 {
		from = c.Parents[0][:min(8, len(c.Parents[0]))]
	}
	ui.Row().PadX(12).Height(30).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(fmt.Sprintf("%s → %s", from, c.ID[:min(8, len(c.ID))])).FontSize(12).Mono().Color(secondary)
		ui.Spacer()
		if d.truncated {
			ui.Text("预览已截断").FontSize(12).Color(amber)
		}
	})
	if d.key.file.Binary {
		ui.Text("二进制文件，无法显示文本差异").Pad(16).Muted()
		return
	}
	ui.Effect(d.load, d.key)
	if patch, err, ok := d.load.Take(); ok {
		d.err = err
		if err == nil {
			d.lines = patchLines(patch.Text)
			d.pairs = alignPatch(d.lines)
			d.truncated = patch.Truncated
		}
	}
	if d.err != nil {
		ui.Row().Pad(12).Items(ui.Center).Gap(8).Children(func() {
			ui.Text("读取差异失败").Muted().OverflowTooltip(d.err.Error())
			if ui.Button("重试").Outline().Clicked() {
				h.openDiff(c.ID, d.key.file)
			}
		})
		return
	}
	if d.lines == nil {
		ui.Text("正在读取差异…").Pad(12).Muted()
		return
	}
	split := width >= 780
	n := len(d.lines)
	if split {
		n = len(d.pairs)
	}
	ui.List(&d.list, n, func(row ui.ListRow) {
		row.Element.Height(24).Items(ui.Center)
		if !split {
			patchCell(&d.lines[row.Index], false, false)
			return
		}
		pair := d.pairs[row.Index]
		if pair.left == pair.right && pair.left.old == 0 {
			patchCell(pair.left, false, false)
			return
		}
		patchCell(pair.left, true, true)
		ui.Column().Size(1, 24).Background(rule)
		patchCell(pair.right, true, false)
	}).Label("文件差异").Grow(1)
}

func patchCell(line *patchLine, split, left bool) {
	cell := ui.Row().Width(0).Grow(1).Height(24).PadX(6).Gap(6).Items(ui.Center)
	if line == nil {
		return
	}
	fg := ink
	switch {
	case line.old == 0 && line.new > 0:
		fg = mint
		cell.Background(mint.WithAlpha(0.10))
	case line.new == 0 && line.old > 0:
		fg = red
		cell.Background(red.WithAlpha(0.10))
	case line.new == 0 && line.old == 0:
		fg = blue
		cell.Background(headerBG)
	}
	cell.Children(func() {
		if !split || left {
			ui.Text(lineNumber(line.old)).Mono().Width(37).FontSize(11).TextEnd().Muted()
		}
		if !split || !left {
			ui.Text(lineNumber(line.new)).Mono().Width(37).FontSize(11).TextEnd().Muted()
		}
		ui.Text(line.text).Mono().FontSize(12).Color(fg).Width(0).Grow(1).Ellipsis()
	})
}
