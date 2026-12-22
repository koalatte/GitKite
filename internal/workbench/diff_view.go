package workbench

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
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
	reclaim            func()
	recenter           bool
	recenterWait       bool
	mini               diffMinimap
	blame              diffBlame
	hideMap            bool
	whitespace         bool
	mode, displayed    diffMode
	changes            []int
	current            int
	raw                string
	source             []patchLine
	overflow           *diffOverflow
	scroll             scrollPosition
	lineWidth          float32
	maxLineColumnCount int
	layout             codeLayout
	format             codeFormat
	numberWidth        float32
	numberDigits       int
	key                diffRequest
	load               *ui.EffectState[history.Patch, diffRequest]
	lineRuns           []lineRun
	pairRuns           []pairRun
	truncated          bool
	binary             bool
	err                error
	leftView           textview.View
	rightView          textview.View
	unifiedView        textview.View
	leftGutter         diffGutter
	rightGutter        diffGutter
	unifiedGutter      diffGutter
	leftSel, rightSel  textview.Selection
	unifiedSel         textview.Selection
	activeLine         int
	splitRatio         float32
	splitDrag          diffSplitHandle
	syncScroll         bool
	leftScrollX        float32
	rightScrollX       float32
	scrollOffset       float32
	viewportHeight     float32
	scrollTarget       int
	rowCount           int
	hBar               diffHScrollbar
	leftHBar           diffHScrollbar
	rightHBar          diffHScrollbar
	hatch              hatchCache
	spans              diffSpanCache
}

func newDiffView() *diffView {
	return &diffView{scrollTarget: -1, activeLine: -1, splitRatio: 0.5, syncScroll: true}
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

func (d *diffView) clearContent() bool {
	// Small previews can wait for normal GC. Large layouts also warrant
	// returning idle heap pages after a file switch or close.
	reclaim := len(d.source) >= 8192
	d.recenter, d.recenterWait = false, false
	d.raw = ""
	d.lineRuns, d.err, d.truncated, d.binary = nil, nil, false, false
	d.source, d.changes, d.overflow = nil, nil, nil
	d.mini = diffMinimap{}
	d.blame = diffBlame{}
	d.pairRuns = nil
	d.leftView, d.rightView, d.unifiedView = textview.View{}, textview.View{}, textview.View{}
	d.leftGutter, d.rightGutter, d.unifiedGutter = diffGutter{}, diffGutter{}, diffGutter{}
	d.leftSel, d.rightSel, d.unifiedSel = textview.Selection{}, textview.Selection{}, textview.Selection{}
	d.activeLine = -1
	d.leftScrollX, d.rightScrollX = 0, 0
	d.scrollOffset, d.viewportHeight, d.scrollTarget, d.rowCount = 0, 0, -1, 0
	d.hBar, d.leftHBar, d.rightHBar = diffHScrollbar{}, diffHScrollbar{}, diffHScrollbar{}
	d.hatch = hatchCache{}
	d.spans = diffSpanCache{}
	d.scroll = scrollPosition{}
	d.lineWidth, d.numberWidth = 0, 0
	d.maxLineColumnCount, d.numberDigits = 0, 0
	d.layout, d.format = codeLayout{}, codeFormat{}
	return reclaim
}

func (d *diffView) resetContent() {
	if d.clearContent() && d.reclaim != nil {
		d.reclaim()
	}
	ui.CurrentFrame().RequestRelayout()
}

func (d *diffView) release() {
	if d == nil {
		return
	}
	reclaim := d.reclaim
	large := d.clearContent()
	*d = diffView{}
	if large && reclaim != nil {
		reclaim()
	}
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
	d.lineRuns = nil
	d.pairRuns = nil
	d.changes = nil
	if mode == splitDiff {
		d.pairRuns, d.changes = buildSplitRuns(d.source)
	} else {
		d.lineRuns, d.changes = buildUnifiedRuns(d.source)
	}
	d.leftView.Selection.Clear()
	d.rightView.Selection.Clear()
	d.unifiedView.Selection.Clear()
	d.leftSel, d.rightSel, d.unifiedSel = textview.Selection{}, textview.Selection{}, textview.Selection{}
	if d.current >= len(d.changes) {
		d.current = 0
	}
	if len(d.changes) > 0 {
		d.activeLine = d.changes[d.current]
		d.scrollTo(d.changes[d.current])
	} else {
		d.activeLine = -1
	}
}

func (d *diffView) scrollTo(row int) {
	d.scrollTarget = row
}

func (d *diffView) visibleRange() (int, int) {
	if d.rowCount == 0 || d.viewportHeight <= 0 {
		return 0, -1
	}
	first := max(0, int(d.scrollOffset/d.layout.rowHeight))
	end := int(math.Ceil(float64((d.scrollOffset + d.viewportHeight) / d.layout.rowHeight)))
	last := min(d.rowCount-1, end-1)
	return first, last
}

func (d *diffView) keepVisibleChange() {
	if d.key.id == "" || len(d.changes) == 0 {
		return
	}
	first, last := d.visibleRange()
	row := d.changes[d.current]
	if first <= row && row <= last {
		d.recenter, d.recenterWait = true, true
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
		d.activeLine = d.changes[d.current]
		d.scrollTo(d.changes[d.current])
		ui.CurrentFrame().RequestRelayout()
	}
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
				d.raw = patch.Text
				if snapshot {
					d.source = parseSnapshot(patch.Text)
					d.overflow = nil
				} else {
					d.source, d.overflow = parsePatch(patch.Text)
					if !strings.HasPrefix(patch.Text, "diff ") && !strings.Contains(patch.Text, "@@ ") {
						for i := range d.source {
							d.source[i].old, d.source[i].new = int32(i+1), int32(i+1)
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
	split := !snapshot && mode == splitDiff
	n := d.unifiedCount()
	if snapshot {
		n = len(d.source)
	} else if split {
		n = d.pairCount()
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
	next := w.prefs
	next.Code.shortcuts()
	if next.Code != w.prefs.Code {
		w.savePreferences(next)
	}
	d.measureCode(w.prefs.Code.layout(), snapshot, split)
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

func (d *diffView) measureCode(layout codeLayout, snapshot, split bool) {
	format := codeFormat{tab: layout.tab, whitespace: d.whitespace && !snapshot, snapshot: snapshot}
	if d.layout == layout && d.format == format {
		return
	}
	if d.layout.rowHeight > 0 && d.layout.rowHeight != layout.rowHeight {
		// Keep the same line at the top when returning from settings.
		d.scroll.y = d.scroll.y / d.layout.rowHeight * layout.rowHeight
		d.scroll.activation = -1
	}
	if d.format != format {
		d.spans = diffSpanCache{}
		if split {
			diffCodeSource{d: d, side: diffLeft, format: d.format}.reformat(&d.leftView.Selection, format)
			diffCodeSource{d: d, side: diffRight, format: d.format}.reformat(&d.rightView.Selection, format)
			d.leftSel, d.rightSel = d.leftView.Selection, d.rightView.Selection
		} else {
			side := diffUnified
			if snapshot {
				side = diffSnapshot
			}
			diffCodeSource{d: d, side: side, format: d.format}.reformat(&d.unifiedView.Selection, format)
			d.unifiedSel = d.unifiedView.Selection
		}
	}
	if d.layout.cell > 0 && d.layout.cell != layout.cell {
		ratio := layout.cell / d.layout.cell
		d.scroll.x *= ratio
		d.leftScrollX *= ratio
		d.rightScrollX *= ratio
	}
	if d.format.tab != format.tab {
		d.measureColumns(format)
	}
	d.layout, d.format = layout, format
	d.lineWidth = float32(d.maxLineColumnCount)*layout.cell + 16
}

// Spaces and their markers occupy the same cells. Count raw columns once
// per tab width, without allocating expanded lines for an entire patch.
func (d *diffView) measureColumns(format codeFormat) {
	maxNumber, maxColumns := 0, 0
	for i := range d.source {
		line := &d.source[i]
		if !format.snapshot && line.old == 0 && line.new == 0 {
			continue
		}
		maxNumber = max(maxNumber, d.oldLineNumber(i), d.newLineNumber(i))
		columns := 0
		for _, r := range d.lineText(line) {
			if r == '\t' {
				columns += format.tab
			} else if r != '\r' {
				columns += text.CellWidth(r)
			}
		}
		maxColumns = max(maxColumns, columns)
	}
	d.maxLineColumnCount = maxColumns
	d.numberDigits = max(3, len(lineNumber(maxNumber)))
}

func (d *diffView) renderRows(w *workspace, n int, width float32, split, snapshot bool) {
	splitSpan := max(2*minDiffPaneWidth, width-10-diffSplitWidth)
	if d.splitRatio <= 0 {
		d.splitRatio = 0.5
	}
	minRatio := max(float32(0.2), minDiffPaneWidth/splitSpan)
	ratio := max(minRatio, min(1-minRatio, d.splitRatio))
	leftTotal := splitSpan * ratio
	rightTotal := splitSpan - leftTotal
	paneWidth := width - 10
	if split {
		paneWidth = min(leftTotal, rightTotal)
	}
	// Reserve space for code even when a split is dragged to its minimum.
	available := paneWidth - 60 - diffGutterPadL - diffGutterPadR - 1
	if !split && !snapshot {
		available = (available - 6) / 2
	}
	d.numberWidth = min(float32(d.numberDigits)*d.layout.numberCell+2, max(0, available))
	d.blame.update(w, d, paneWidth-d.numberGutterWidth(!split && !snapshot)-60)
	d.rowCount = n
	if d.recenter && len(d.changes) > 0 {
		if d.recenterWait {
			d.recenterWait = false
			ui.CurrentFrame().RequestRelayout()
		} else {
			d.recenter = false
			d.scrollTo(d.changes[d.current])
		}
	}
	area := ui.Scroll().Label(w.tr("文件差异")).Grow(1)
	w.diffScrollbars(area, w.tr("文件差异"))
	state := area.ScrollState()
	totalHeight := float32(n) * d.layout.rowHeight
	if d.scroll.activation != w.activation {
		d.scroll.activation = w.activation
		state.Content = max(state.Content, totalHeight)
		state.ScrollTo(d.scroll.y)
		area.N().Scroll = state.Offset
		ui.CurrentFrame().RequestRelayout()
	}
	if d.scrollTarget >= 0 {
		viewport := state.Viewport
		if viewport <= 0 {
			viewport = d.viewportHeight
		}
		if viewport > 0 {
			targetRow := max(0, min(n-1, d.scrollTarget))
			d.scrollTarget = -1
			state.Content = max(state.Content, totalHeight)
			target := float32(targetRow)*d.layout.rowHeight - (viewport-d.layout.rowHeight)/2
			state.ScrollTo(min(max(0, target), max(0, totalHeight-viewport)))
			area.N().Scroll = state.Offset
		}
		ui.CurrentFrame().RequestRelayout()
	}
	d.scrollOffset = state.Offset
	d.scroll.y = state.Offset
	if state.Viewport > 0 {
		d.viewportHeight = state.Viewport
	}
	viewport := d.viewportHeight
	if viewport <= 0 {
		viewport = max(d.layout.rowHeight, ui.PageBounds().Height)
	}
	first := max(0, int(d.scrollOffset/d.layout.rowHeight)-2)
	last := min(n-1, int((d.scrollOffset+viewport)/d.layout.rowHeight)+2)
	d.syncSplitSelection(split)
	contentWidth := d.lineWidth + 2*diffCodePadX
	if !split {
		codeWidth := max(40, width-d.numberGutterWidth(!snapshot)-d.blame.width-10)
		d.scroll.x = min(d.scroll.x, max(0, contentWidth-codeWidth))
		area.Children(func() {
			ui.Row().FillWidth().Height(totalHeight).PadRight(10).Children(func() {
				side := diffUnified
				if snapshot {
					side = diffSnapshot
				}
				d.gutterColumn(w, &d.unifiedGutter, first, last, side)
				d.codePane(w, &d.unifiedView, side, w.tr("文件差异"), codeWidth, d.scroll.x, first, last)
			})
		})
		d.hBar.view(w.tr("文件差异")+w.tr("水平滚动条"), width, contentWidth, codeWidth, &d.scroll.x)
		return
	}
	gutterWidth := d.numberGutterWidth(false) + d.blame.width
	leftCodeWidth := max(40, leftTotal-gutterWidth)
	rightCodeWidth := max(40, rightTotal-gutterWidth)
	leftScrollX, rightScrollX := d.scroll.x, d.scroll.x
	if d.syncScroll {
		maxSync := max(0, contentWidth-min(leftCodeWidth, rightCodeWidth))
		d.scroll.x = min(d.scroll.x, maxSync)
		leftScrollX, rightScrollX = d.scroll.x, d.scroll.x
	} else {
		d.leftScrollX = min(d.leftScrollX, max(0, contentWidth-leftCodeWidth))
		d.rightScrollX = min(d.rightScrollX, max(0, contentWidth-rightCodeWidth))
		leftScrollX, rightScrollX = d.leftScrollX, d.rightScrollX
	}
	area.Children(func() {
		ui.Row().FillWidth().Height(totalHeight).PadRight(10).Children(func() {
			ui.Row().Width(leftTotal).Shrink(0).FillHeight().Children(func() {
				d.gutterColumn(w, &d.leftGutter, first, last, diffLeft)
				d.codePane(w, &d.leftView, diffLeft, w.tr("旧版本"), leftCodeWidth, leftScrollX, first, last)
			})
			d.splitDrag.view(w.tr("调整对比分隔宽度"), splitSpan, totalHeight, &d.splitRatio)
			ui.Row().Width(rightTotal).Shrink(0).FillHeight().Children(func() {
				d.gutterColumn(w, &d.rightGutter, first, last, diffRight)
				d.codePane(w, &d.rightView, diffRight, w.tr("新版本"), rightCodeWidth, rightScrollX, first, last)
			})
		})
	})
	wasSync := d.syncScroll
	ui.Row().Width(width).Height(24).Shrink(0).PadX(6).Gap(8).Items(ui.Center).Background(paintColors().panelBG).Children(func() {
		ui.Row().Width(0).Grow(1).FillHeight().Items(ui.Center).Gap(6).Children(func() {
			if d.syncScroll {
				d.hBar.view(w.tr("文件差异")+w.tr("水平滚动条"), max(40, width-112), contentWidth, min(leftCodeWidth, rightCodeWidth), &d.scroll.x)
			} else {
				ui.Row().Width(max(40, leftTotal-6)).Shrink(0).FillHeight().Items(ui.Center).Children(func() {
					d.leftHBar.view(w.tr("旧版本")+w.tr("水平滚动条"), max(40, leftTotal-6), contentWidth, leftCodeWidth, &d.leftScrollX)
				})
				ui.Row().Width(0).Grow(1).FillHeight().Items(ui.Center).Children(func() {
					d.rightHBar.view(w.tr("新版本")+w.tr("水平滚动条"), max(40, rightTotal-104), contentWidth, rightCodeWidth, &d.rightScrollX)
				})
			}
		})
		if ui.Checkbox(&d.syncScroll, w.tr("同步横滚")).FontSize(scaled(11)).Shrink(0).Changed() && wasSync != d.syncScroll {
			if d.syncScroll {
				d.scroll.x = d.leftScrollX
			} else {
				d.leftScrollX, d.rightScrollX = d.scroll.x, d.scroll.x
			}
			ui.CurrentFrame().RequestRelayout()
		}
	})
}
