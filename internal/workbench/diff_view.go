package workbench

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type diffRequest struct {
	options  history.PatchOptions
	work     *history.Worktree
	staged   bool
	base     string
	repo, id string
	file     history.Change
	seq      uint64
}

type diffView struct {
	reclaim         func()
	recenter        bool
	mini            diffMinimap
	blame           diffBlame
	hideMap         bool
	whitespace      bool
	mode, displayed diffMode
	changes         []int
	current         int
	source          []patchLine
	scroll          scrollPosition
	lineWidth       float32
	measuredScale   int
	key             diffRequest
	load            *ui.EffectState[history.Patch, diffRequest]
	lines           []*patchLine
	pairs           []patchPair
	truncated       bool
	binary          bool
	err             error
	list            ui.ListState
}

func newDiffView() *diffView {
	return &diffView{}
}

func newPatchLoader() *ui.EffectState[history.Patch, diffRequest] {
	return ui.NewEffectKeyed(func(ctx context.Context, key diffRequest) (history.Patch, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if key.work != nil {
			return key.options.WorktreePatch(ctx, key.work, key.file, key.staged)
		}
		if key.file.ObjectID != "" {
			return history.ReadSnapshotFile(ctx, key.repo, key.file)
		}
		return key.options.Read(ctx, key.repo, key.base, key.id, key.file)
	})
}

func (h *historyPage) openDiff(id string, file history.Change) {
	d := h.diff
	d.key = diffRequest{repo: h.repo, id: id, file: file, seq: d.key.seq + 1, options: d.key.options}
	if h.comparison != nil {
		d.key.base = h.comparison.base
	}
	d.current = 0
	d.resetContent()
}

func (d *diffView) resetContent() {
	// Small previews can wait for normal GC. Large layouts also warrant
	// returning idle heap pages after a file switch or close.
	if d.reclaim != nil && len(d.source) >= 8192 {
		d.reclaim()
	}
	d.recenter = false
	d.lines, d.err, d.truncated, d.binary = nil, nil, false, false
	d.source, d.changes = nil, nil
	d.mini = diffMinimap{}
	d.blame = diffBlame{}
	d.pairs = nil
	d.list = ui.ListState{}
	d.scroll = scrollPosition{}
	d.lineWidth, d.measuredScale = 0, 0
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) closeDiff() {
	d := h.diff
	if d.key.id == "" {
		return
	}
	// The effect also holds its last request, including the worktree snapshot.
	d.load = nil
	d.key = diffRequest{seq: d.key.seq, options: d.key.options}
	d.current = 0
	d.resetContent()
	h.scroll.activation = 0
}

type patchLine struct {
	text     string
	old, new int
}

type diffMode int

const (
	autoDiff diffMode = iota
	splitDiff
	unifiedDiff
)

// Keep hunk boundaries until replacements have been paired. The Git headers
// themselves never enter the list or its horizontal width calculation.
func (d *diffView) display(mode diffMode) {
	d.mini = diffMinimap{}
	d.displayed = mode
	d.lines = nil
	d.pairs = nil
	d.changes = nil
	changed := false
	if mode == splitDiff {
		pairs := alignPatch(d.source)
		d.pairs = pairs[:0]
		for _, pair := range pairs {
			if pair.left == pair.right && pair.left.old == 0 {
				changed = false
				continue
			}
			edit := pair.left != pair.right
			if edit && !changed {
				d.changes = append(d.changes, len(d.pairs))
			}
			d.pairs = append(d.pairs, pair)
			changed = edit
		}
	} else {
		d.lines = make([]*patchLine, 0, len(d.source))
		for i := range d.source {
			line := &d.source[i]
			edit := (line.old == 0) != (line.new == 0)
			if edit && !changed {
				d.changes = append(d.changes, len(d.lines))
			}
			if edit || line.old > 0 {
				d.lines = append(d.lines, line)
			}
			changed = edit
		}
	}
	if d.current >= len(d.changes) {
		d.current = 0
	}
	if len(d.changes) > 0 {
		d.list.ScrollTo(d.changes[d.current], ui.ListCenter)
	}
}

func (d *diffView) keepVisibleChange() {
	if d.key.id == "" || len(d.changes) == 0 {
		return
	}
	first, last := d.list.Visible()
	row := d.changes[d.current]
	if first <= row && row <= last {
		d.recenter = true
	}
}

func (d *diffView) controls(w *workspace, width float32, mode diffMode) {
	ui.Spacer()
	for _, option := range []struct {
		label string
		icon  gfx.Icon
		mode  diffMode
	}{
		{w.tr("双栏对比"), panelGlyph(12), splitDiff}, {w.tr("单栏对比"), listIcon, unifiedDiff},
	} {
		button := tool(option.label, option.icon, true).Size(26, 26)
		if mode == option.mode {
			button.Background(paintColors().selectedBG).Color(paintColors().blue)
		}
		if button.Clicked() {
			d.mode = option.mode
			ui.CurrentFrame().RequestRelayout()
		}
	}
	separator()
	for _, full := range []bool{false, true} {
		label, icon := w.tr("改动附近"), collapseAllIcon
		if full {
			label, icon = w.tr("显示全文"), documentIcon
		}
		button := tool(label, icon, true).Size(26, 26)
		if full == d.key.options.Full {
			button.Background(paintColors().selectedBG).Color(paintColors().blue)
		}
		if button.Clicked() && full != d.key.options.Full {
			d.key.options.Full = full
			d.key.seq++
			blame := d.blame.enabled
			d.resetContent()
			d.blame.enabled = blame
		}
	}
	spaceLabel := w.tr("显示空白字符")
	if d.whitespace {
		spaceLabel = w.tr("隐藏空白字符")
	}
	spaceButton := tool(spaceLabel, paragraphIcon, true).Size(26, 26)
	if d.whitespace {
		spaceButton.Color(paintColors().blue).Background(paintColors().selectedBG)
	}
	if spaceButton.Clicked() {
		d.whitespace = !d.whitespace
		ui.CurrentFrame().RequestRelayout()
	}
	mapLabel := w.tr("隐藏缩略图")
	if d.hideMap {
		mapLabel = w.tr("显示缩略图")
	}
	mapButton := tool(mapLabel, rightIcon, true).Size(26, 26)
	if !d.hideMap {
		mapButton.Color(paintColors().blue).Background(paintColors().selectedBG)
	}
	if mapButton.Clicked() {
		d.hideMap = !d.hideMap
		ui.CurrentFrame().RequestRelayout()
	}
	separator()
	n := len(d.changes)
	prev := tool(w.tr("上一处变更"), upIcon, true).Size(24, 24).Tooltip(w.tr("上一处变更  Shift+F7")).Disabled(n == 0).Clicked() || ui.Shortcut(ui.Shift, "f7")
	if n > 0 && width >= 330 {
		ui.Text(fmt.Sprintf("%d / %d", d.current+1, n)).FontSize(scaled(12)).Muted()
	}
	next := tool(w.tr("下一处变更"), downIcon, true).Size(24, 24).Tooltip(w.tr("下一处变更  F7")).Disabled(n == 0).Clicked() || ui.Shortcut(0, "f7")
	if n > 0 && (prev || next) {
		step := 1
		if prev {
			step = -1
		}
		d.current = (d.current + n + step) % n
		d.list.ScrollTo(d.changes[d.current], ui.ListCenter)
		ui.CurrentFrame().RequestRelayout()
	}
}

func patchLines(text string) []patchLine {
	lines := make([]patchLine, 0, strings.Count(text, "\n")+1)
	var oldLine, newLine int
	inHunk := false
	for raw := range strings.Lines(text) {
		raw = strings.TrimRight(raw, "\r\n")
		line := patchLine{text: raw}
		if strings.HasPrefix(raw, "diff ") {
			inHunk = false
		}
		if strings.HasPrefix(raw, "\\ ") {
			continue
		}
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
	pairs := make([]patchPair, 0, len(lines))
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

func (h *historyPage) diffContent(w *workspace, width float32) {
	d := h.diff
	c := h.selected()
	heading().Children(func() {
		ui.Text(d.key.file.Path).Width(0).Grow(1).FontSize(scaled(13)).Ellipsis().OverflowTooltip(d.key.file.Path)
		if d.truncated {
			ui.Text(w.tr("预览已截断")).FontSize(scaled(12)).Color(paintColors().amber)
		}
		if tool(w.tr("返回历史"), backIcon, true).Size(26, 26).Tooltip(w.tr("返回历史  Esc")).Clicked() {
			h.closeDiff()
		}
	})
	if d.key.id == "" {
		return
	}
	from := w.tr("空树")
	if len(c.Parents) > 0 {
		from = c.Parents[0][:min(8, len(c.Parents[0]))]
	}
	if d.key.base != "" {
		from = shortID(d.key.base)
	} else if h.comparison != nil && h.comparison.stash {
		from = w.tr("贮藏基准")
	}
	snapshot := d.key.file.ObjectID != ""
	mode := d.mode
	if mode == autoDiff {
		mode = unifiedDiff
		if width >= 780 {
			mode = splitDiff
		}
	}
	if !snapshot && d.source != nil && mode != d.displayed {
		d.display(mode)
	}
	ui.Row().PadX(8).Height(34).Shrink(0).Gap(4).Background(paintColors().panelBG).Items(ui.Center).Children(func() {
		label := fmt.Sprintf("%s → %s", from, shortID(d.key.id))
		if d.key.work != nil {
			label = w.tr("索引 → 工作区")
			if d.key.staged {
				label = w.tr("HEAD → 索引")
				if d.key.work.Head == "" {
					label = w.tr("空树 → 索引")
				}
			}
		}
		if snapshot {
			label = w.tr("文件快照 · ") + shortID(d.key.id)
		}
		if snapshot || width >= 480 {
			ui.Text(label).FontSize(scaled(12)).Mono().Color(paintColors().secondary).Ellipsis().OverflowTooltip(label)
		}
		if !snapshot && !d.key.file.Binary && !d.binary {
			d.controls(w, width, mode)
		}
	})
	if d.key.file.Binary {
		ui.Text(w.tr("二进制文件，无法显示文本差异")).Pad(16).Muted()
		return
	}
	if d.source == nil && d.err == nil && !d.binary {
		if d.load == nil {
			d.load = newPatchLoader()
		}
		ui.Effect(d.load, d.key)
		if patch, err, ok := d.load.Take(); ok {
			d.err = err
			d.binary = patch.Binary
			if err == nil && !d.binary {
				if snapshot {
					d.source = make([]patchLine, 0, strings.Count(patch.Text, "\n")+1)
					for line := range strings.Lines(patch.Text) {
						text := strings.ReplaceAll(strings.TrimRight(line, "\r\n"), "\t", "    ")
						d.source = append(d.source, patchLine{text: text, new: len(d.source) + 1})
					}
				} else {
					d.source = patchLines(patch.Text)
					if !strings.HasPrefix(patch.Text, "diff ") && !strings.Contains(patch.Text, "@@ ") {
						for i := range d.source {
							d.source[i].old, d.source[i].new = i+1, i+1
						}
					}
					d.display(mode)
					ui.CurrentFrame().RequestRelayout()
				}
				d.truncated = patch.Truncated
			}
		}
	}
	if d.binary {
		ui.Text(w.tr("二进制文件，无法显示文本内容")).Pad(16).Muted()
		return
	}
	if d.err != nil {
		ui.Row().Pad(12).Items(ui.Center).Gap(8).Children(func() {
			label := w.tr("读取差异失败")
			if snapshot {
				label = w.tr("读取文件失败")
			}
			ui.Text(label).Muted().OverflowTooltip(w.errorText(d.err))
			if ui.Button(w.tr("重试")).Outline().Clicked() {
				d.key.seq++
				d.resetContent()
			}
		})
		return
	}
	if d.source == nil {
		ui.Text(w.tr("正在读取预览…")).Pad(12).Muted()
		return
	}
	if d.measuredScale != w.prefs.Scale {
		d.measuredScale = w.prefs.Scale
		d.lineWidth = 0
		for _, line := range d.source {
			if line.old == 0 && line.new == 0 {
				continue
			}
			text := strings.ReplaceAll(line.text, "\t", "    ")
			d.lineWidth = max(d.lineWidth, ui.CurrentFrame().Surface.TextWidthStyle(text, gfx.TextStyle{Size: scaled(12), Mono: true})+6)
		}
	}
	split := !snapshot && mode == splitDiff
	n := len(d.lines)
	if snapshot {
		n = len(d.source)
	} else if split {
		n = len(d.pairs)
	}
	if n == 0 {
		text := w.tr("空文件")
		if !snapshot {
			text = w.tr("没有文本行变更")
			if d.key.file.OldPath != "" {
				text = d.key.file.OldPath + " → " + d.key.file.Path
			}
		}
		ui.Text(text).Pad(16).Muted()
		return
	}
	mapWidth := float32(0)
	if !d.hideMap && !snapshot {
		mapWidth = min(70, width*0.08)
	}
	ui.Row().Height(0).Grow(1).Children(func() {
		ui.Column().Width(0).Grow(1).Children(func() { d.renderRows(w, n, width-mapWidth, split, snapshot) })
		if mapWidth > 0 {
			d.minimap(w, n, mapWidth)
		}
	})
}

func (d *diffView) renderRows(w *workspace, n int, width float32, split, snapshot bool) {
	d.blame.update(w, d, width, split)
	area := ui.List(&d.list, n, func(row ui.ListRow) {
		row.Element.Height(24).Width(width).MarginLeft(d.scroll.x).MarginRight(-d.scroll.x).PadRight(11).Items(ui.Center)
		if len(d.changes) > 0 && row.Index == d.changes[d.current] {
			row.Element.Draw(func(dc *ui.DrawContext) {
				bar, _ := dc.Rect.CutLeft(3)
				dc.Canvas.Fill(bar, paintColors().blue)
			})
		}
		if snapshot {
			d.gutter(w, 0, row.Index+1, false)
			ui.Column().Width(10)
			text := d.source[row.Index].text
			if d.key.file.Gitlink {
				text = w.tr("子模块提交 ") + d.key.file.ObjectID
			}
			scrollingText(text, d.lineWidth, d.scroll.x, true, paintColors().ink)
			return
		}
		if !split {
			d.patchCell(w, d.lines[row.Index], false, false)
			return
		}
		pair := d.pairs[row.Index]
		d.patchCell(w, pair.left, true, true)
		ui.Column().Size(1, 24).Background(paintColors().rule)
		d.patchCell(w, pair.right, true, false)
	}).Label(w.tr("文件差异")).Grow(1)
	content := d.lineWidth + 110 + d.blame.width
	if split {
		content = d.lineWidth + width/2 + 66 + d.blame.width
	}
	w.scrollbars(area, w.tr("文件差异")).Sideways().MinContentWidth(content)
	if content > width {
		area.PadBottom(10)
	}
	d.scroll.track(area, w.activation)
	if d.recenter && len(d.changes) > 0 {
		d.recenter = false
		d.list.ScrollTo(d.changes[d.current], ui.ListCenter)
		ui.CurrentFrame().RequestRelayout()
	}
}

func (d *diffView) patchCell(w *workspace, line *patchLine, split, left bool) {
	cell := ui.Row().Width(0).Grow(1).Height(24).PadX(6).Gap(6).Items(ui.Center)
	if line == nil {
		return
	}
	fg := paintColors().ink
	switch {
	case line.old == 0 && line.new > 0:
		fg = paintColors().mint
		cell.Background(paintColors().mint.WithAlpha(0.10))
	case line.new == 0 && line.old > 0:
		fg = paintColors().red
		cell.Background(paintColors().red.WithAlpha(0.10))
	}
	cell.Children(func() {
		old, new := line.old, line.new
		if split && left {
			new = 0
		} else if split {
			old = 0
		}
		d.gutter(w, old, new, !split)
		text := line.text
		if d.whitespace && len(text) > 0 {
			text = text[:1] + whitespaceMarks.Replace(text[1:])
		} else {
			text = strings.ReplaceAll(text, "\t", "    ")
		}
		scrollingText(text, d.lineWidth, d.scroll.x, true, fg)
	})
}

var whitespaceMarks = strings.NewReplacer(" ", "·", "\t", "→   ")
