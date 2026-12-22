package workbench

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

const maxCachedSpanLines = 4096

type diffSpanCache struct {
	syntax     syntaxKind
	whitespace bool
	theme      *colors
	entries    map[*patchLine][]textview.Span
}

func (c *diffSpanCache) ensure(syntax syntaxKind, whitespace bool, theme *colors) {
	if c.entries != nil && c.syntax == syntax && c.whitespace == whitespace && c.theme == theme {
		return
	}
	c.syntax = syntax
	c.whitespace = whitespace
	c.theme = theme
	c.entries = make(map[*patchLine][]textview.Span)
}

func (c *diffSpanCache) spansFor(line *patchLine, text string, start int, palette syntaxPalette) []textview.Span {
	if line == nil || c.syntax == syntaxNone || start >= len(text) {
		return nil
	}
	if cached, ok := c.entries[line]; ok {
		return cached
	}
	computed := appendSyntaxSpans(nil, text, start, c.syntax, palette)
	if len(c.entries) < maxCachedSpanLines {
		c.entries[line] = computed
	}
	return computed
}

type hatchCache struct {
	width, height float32
	path          gfx.Path
}

func (h *hatchCache) get(width, height float32) gfx.Path {
	const pitch = float32(10)
	cw := float32(math.Ceil(float64(width/pitch))) * pitch
	ch := float32(math.Ceil(float64(height/pitch))) * pitch
	if h.width >= cw && h.height >= ch && h.width > 0 && h.height > 0 {
		return h.path
	}
	cw = max(cw, h.width)
	ch = max(ch, h.height)
	cmds := make([]gfx.PathCommand, 0, int((cw+ch)/pitch+2)*2)
	for x := -ch; x < cw+ch; x += pitch {
		cmds = append(cmds, gfx.MoveTo(x, ch), gfx.LineTo(x+ch, 0))
	}
	h.width, h.height = cw, ch
	h.path = gfx.NewPath(cw, ch, cmds...)
	return h.path
}

const (
	diffCodePadX     = float32(10)
	diffGutterPadL   = float32(6)
	diffGutterPadR   = float32(8)
	diffSplitWidth   = float32(6)
	minDiffPaneWidth = float32(140)
)

type diffSplitHandle struct {
	dragging     bool
	startPointer float32
	startRatio   float32
	span         float32
	ratio        *float32
	handlers     ui.Handlers
	prepared     bool
}

func (s *diffSplitHandle) prepare() {
	if s.prepared {
		return
	}
	s.prepared = true
	s.handlers = ui.Handlers{
		Role:   gfx.RoleSlider,
		Cursor: gfx.PointerCursorResizeHorizontal,
		Pointer: func(e gfx.PointerEvent) gfx.EventResult {
			if s.ratio == nil || s.span <= 0 {
				return gfx.EventResult{}
			}
			switch e.Kind {
			case gfx.PointerDown:
				if e.Button > gfx.PointerButtonPrimary {
					return gfx.EventResult{}
				}
				if e.ClickCount == 2 {
					*s.ratio = 0.5
					s.dragging = false
					return gfx.EventResult{Handled: true, Repaint: true}
				}
				s.dragging = true
				s.startPointer = e.X
				s.startRatio = *s.ratio
				return gfx.EventResult{Handled: true, Repaint: true}
			case gfx.PointerMove:
				if !s.dragging {
					return gfx.EventResult{}
				}
				minRatio := float32(0.2)
				if s.span > 2*minDiffPaneWidth {
					minRatio = max(minRatio, minDiffPaneWidth/s.span)
				}
				maxRatio := 1 - minRatio
				next := max(minRatio, min(maxRatio, s.startRatio+(e.X-s.startPointer)/s.span))
				changed := next != *s.ratio
				*s.ratio = next
				return gfx.EventResult{Handled: true, Repaint: changed}
			case gfx.PointerUp:
				if !s.dragging {
					return gfx.EventResult{}
				}
				s.dragging = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		},
	}
}

func (s *diffSplitHandle) view(label string, span, height float32, ratio *float32) {
	s.prepare()
	s.span, s.ratio = span, ratio
	ui.Key(label)
	c := paintColors()
	dragging := s.dragging
	ctrl := ui.Control(label, &s.handlers).Size(diffSplitWidth, height).Shrink(0)
	id := ctrl.N().ID
	ctrl.Draw(func(dc *ui.DrawContext) {
		progress := float32(1)
		if !dragging {
			target := float32(0)
			if dc.Canvas.Hovered() == id {
				target = 1
			}
			progress = dc.Canvas.Animate(id, 0, target, gfx.DefaultMotion())
		}
		thickness := 1 + 2*progress
		line := c.rule.Mix(c.blue, progress)
		dc.Canvas.Fill(dc.Rect.Centered(thickness, dc.Rect.Height), line)
	})
}

type diffSide uint8

const (
	diffUnified diffSide = iota
	diffSnapshot
	diffLeft
	diffRight
)

type diffCodeSource struct {
	d       *diffView
	side    diffSide
	format  codeFormat
	gitlink string
}

func (s diffCodeSource) First() int { return 0 }

func (s diffCodeSource) Count() int {
	switch s.side {
	case diffSnapshot:
		return len(s.d.source)
	case diffLeft, diffRight:
		return s.d.pairCount()
	default:
		return s.d.unifiedCount()
	}
}

func (s diffCodeSource) sourceIndex(n int) int {
	if n < 0 || n >= s.Count() {
		return -1
	}
	switch s.side {
	case diffSnapshot:
		return n
	case diffLeft:
		l, _ := s.d.pairIndicesAt(n)
		return l
	case diffRight:
		_, r := s.d.pairIndicesAt(n)
		return r
	default:
		return s.d.unifiedIndexAt(n)
	}
}

func (s diffCodeSource) patchLine(n int) *patchLine {
	idx := s.sourceIndex(n)
	if idx < 0 || idx >= len(s.d.source) {
		return nil
	}
	return &s.d.source[idx]
}

func (s diffCodeSource) Line(n int) string {
	if s.side == diffSnapshot && s.gitlink != "" {
		return s.gitlink
	}
	line := s.patchLine(n)
	if line == nil {
		return ""
	}
	return s.format.line(s.d.lineText(line))
}

// The prefix is one display byte in a patch and never part of the copied code.
// Snapshots have neither a prefix nor whitespace markers.
type codeFormat struct {
	tab        int
	whitespace bool
	snapshot   bool
}

func (f codeFormat) tabWidth() int {
	if f.tab == 0 {
		return 4
	}
	return f.tab
}

func (f codeFormat) line(raw string) string {
	if f.whitespace && len(raw) > 0 {
		return raw[:1] + whitespaceMarks[f.tabWidth()].Replace(raw[1:])
	}
	return strings.ReplaceAll(raw, "\t", "        "[:f.tabWidth()])
}

var whitespaceMarks = map[int]*strings.Replacer{
	2: strings.NewReplacer(" ", "·", "\t", "→ "),
	4: strings.NewReplacer(" ", "·", "\t", "→   "),
	8: strings.NewReplacer(" ", "·", "\t", "→       "),
}

func (s diffCodeSource) rawCode(n int) (string, bool) {
	if s.side == diffSnapshot && s.gitlink != "" {
		return s.gitlink, true
	}
	line := s.patchLine(n)
	if line == nil {
		return "", false
	}
	raw := s.d.lineText(line)
	if s.side == diffSnapshot {
		return raw, true
	}
	if len(raw) == 0 {
		return "", true
	}
	return raw[1:], true
}

func (s diffCodeSource) extractSelection(from, to textview.Point) string {
	if !from.Less(to) {
		return ""
	}
	if from.Line == to.Line {
		line := s.patchLine(from.Line)
		if line == nil {
			return ""
		}
		return s.format.sliceOriginal(s.d.lineText(line), from.Byte, to.Byte, false)
	}
	var out []string
	for n := from.Line; n < to.Line; n++ {
		line := s.patchLine(n)
		if line == nil {
			continue
		}
		if n == from.Line {
			out = append(out, s.format.sliceOriginal(s.d.lineText(line), from.Byte, 0, true))
		} else {
			code, _ := s.rawCode(n)
			out = append(out, code)
		}
	}
	if to.Byte == 0 {
		if len(out) == 0 {
			return ""
		}
		return strings.Join(out, "\n") + "\n"
	}
	if line := s.patchLine(to.Line); line != nil {
		out = append(out, s.format.sliceOriginal(s.d.lineText(line), 0, to.Byte, false))
	}
	return strings.Join(out, "\n")
}

func (s diffCodeSource) allCode() string {
	var out []string
	for n := range s.Count() {
		if code, ok := s.rawCode(n); ok {
			out = append(out, code)
		}
	}
	return strings.Join(out, "\n")
}

func (f codeFormat) displayBytes(r rune, size int) int {
	switch r {
	case '\t':
		if f.whitespace {
			return f.tabWidth() + len("→") - 1
		}
		return f.tabWidth()
	case ' ':
		if f.whitespace {
			return len("·")
		}
	}
	return size
}

// A partial selection of an expanded tab still copies the original tab.
func (f codeFormat) rawOffset(raw string, offset int, end bool) int {
	if offset <= 0 {
		return 0
	}
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRuneInString(raw[i:])
		width := size
		if i > 0 || f.snapshot {
			width = f.displayBytes(r, size)
		}
		if offset < width {
			if end {
				return i + size
			}
			return i
		}
		offset -= width
		i += size
		if offset == 0 {
			return i
		}
	}
	return len(raw)
}

func (f codeFormat) sliceOriginal(raw string, from, to int, toEnd bool) string {
	start := f.rawOffset(raw, from, false)
	if !f.snapshot {
		start = max(1, start)
	}
	end := len(raw)
	if !toEnd {
		end = f.rawOffset(raw, to, true)
	}
	if start >= end {
		return ""
	}
	return raw[start:end]
}

// A selection lives in display bytes. Move its endpoints through the raw line
// before replacing the tab expansion or toggling whitespace markers.
func (s diffCodeSource) reformat(selection *textview.Selection, next codeFormat) {
	from, to, ok := selection.Range(s)
	if !ok {
		return
	}
	remap := func(pt textview.Point, end bool) textview.Point {
		if pt.Byte > 0 {
			if line := s.patchLine(pt.Line); line != nil {
				raw := s.d.lineText(line)
				offset := s.format.rawOffset(raw, pt.Byte, end)
				pt.Byte = len(next.line(raw[:offset]))
			}
		}
		return pt
	}
	from, to = remap(from, false), remap(to, true)
	s.format = next
	selection.Begin(from, s.Line(from.Line), 1)
	selection.Extend(to, s.Line(to.Line))
}

func (d *diffView) syncActiveLine(view *textview.View, prev *textview.Selection) {
	if view.Selection == *prev {
		return
	}
	oldFirst, oldLast, oldOK := prev.Lines()
	*prev = view.Selection
	if first, last, ok := view.Selection.Lines(); ok {
		next := first
		if oldOK && first == oldFirst && last != oldLast {
			next = last
		}
		d.activeLine = next
		d.syncChangeIndex(next)
	}
}

func (d *diffView) syncChangeIndex(line int) {
	for i, ch := range d.changes {
		if ch == line {
			d.current = i
			return
		}
	}
}

func (d *diffView) syncSplitSelection(split bool) {
	if !split {
		d.syncActiveLine(&d.unifiedView, &d.unifiedSel)
		return
	}
	if d.leftView.Selection != d.leftSel {
		d.syncActiveLine(&d.leftView, &d.leftSel)
		if d.leftView.Selection != (textview.Selection{}) {
			d.rightView.Selection.Clear()
			d.rightSel = textview.Selection{}
		}
	} else if d.rightView.Selection != d.rightSel {
		d.syncActiveLine(&d.rightView, &d.rightSel)
		if d.rightView.Selection != (textview.Selection{}) {
			d.leftView.Selection.Clear()
			d.leftSel = textview.Selection{}
		}
	}
}

func (d *diffView) codePane(w *workspace, view *textview.View, side diffSide, label string, codeWidth, scrollX float32, first, last int) {
	gitlink := ""
	if side == diffSnapshot && d.key.file.Gitlink {
		gitlink = w.tr("子模块提交 ") + d.key.file.ObjectID
	}
	src := diffCodeSource{d: d, side: side, format: d.format, gitlink: gitlink}
	contentWidth := max(codeWidth, d.lineWidth+2*diffCodePadX)
	c := paintColors()
	activeLine := d.activeLine
	syntax := detectSyntax(d.key.file.Path)
	if side == diffSnapshot && d.key.file.Gitlink {
		syntax = syntaxNone
	}
	palette := syntaxColors(c)
	d.spans.ensure(syntax, d.format.whitespace, c)
	font := gfx.TextStyle{Size: d.layout.size, Mono: true, MonoFace: d.layout.face, Color: c.ink}
	clipboard := ui.CurrentPage().Clipboard()
	copiedMsg := w.tr("已复制到剪贴板")
	copyFailedMsg := w.tr("无法访问剪贴板")
	writeClipboard := func(text string) {
		if clipboard == nil || clipboard.SetClipboardText(text) != nil {
			w.messages.Show(copyFailedMsg, "", ui.ToastError)
			return
		}
		w.messages.Show(copiedMsg, "", ui.ToastSuccess)
	}
	copySelection := func() {
		from, to, ok := view.Selection.Range(src)
		if !ok {
			return
		}
		if text := src.extractSelection(from, to); text != "" {
			writeClipboard(text)
		}
	}
	hatchColor := c.hatch
	pane := ui.Row().Width(0).Grow(1).FillHeight().Clip()
	pane.Draw(func(dc *ui.DrawContext) {
		if side == diffLeft || side == diffRight {
			drawPlaceholderHatches(dc.Canvas, dc.Rect, &d.hatch, src, first, last, hatchColor, c.panelBG.Mix(c.canvasBG, 0.25))
		}
		if activeLine >= first && activeLine <= last {
			ay := dc.Rect.Y + float32(activeLine)*d.layout.rowHeight
			edge := c.blue.WithAlpha(0.45)
			dc.Canvas.Fill(gfx.Rect{X: dc.Rect.X, Y: ay, Width: dc.Rect.Width, Height: 1}, edge)
			dc.Canvas.Fill(gfx.Rect{X: dc.Rect.X, Y: ay + d.layout.rowHeight - 1, Width: dc.Rect.Width, Height: 1}, edge)
		}
	})
	pane.Children(func() {
		ui.Column().Width(contentWidth).MarginLeft(-scrollX).FillHeight().Children(func() {
			view.Declare(textview.Spec{
				Label:      label,
				Source:     src,
				Font:       font,
				LineHeight: d.layout.rowHeight,
				PadX:       diffCodePadX,
				Selection:  c.selectedBG,
				LineBackground: func(n int) gfx.Color {
					line := src.patchLine(n)
					if line == nil && side != diffSnapshot {
						// Hatched placeholder is painted on the clipped pane underneath.
						return gfx.Color{}
					}
					return diffRowBackground(line, side == diffSnapshot, n == activeLine, c)
				},
				Spans: func(n int, text string, dst []textview.Span) []textview.Span {
					line := src.patchLine(n)
					if side == diffSnapshot {
						if cached := d.spans.spansFor(line, text, 0, palette); len(cached) > 0 {
							return append(dst, cached...)
						}
						return dst
					}
					if syntax == syntaxNone {
						if fg, ok := lineForeground(line, c); ok {
							return append(dst, textview.Span{From: 0, To: len(text), Color: fg})
						}
						return dst
					}
					if len(text) > 0 {
						prefixColor := palette.prefix
						if fg, ok := lineForeground(line, c); ok {
							prefixColor = fg.WithAlpha(0.85)
						}
						dst = append(dst, textview.Span{From: 0, To: 1, Color: prefixColor})
						if cached := d.spans.spansFor(line, text, 1, palette); len(cached) > 0 {
							dst = append(dst, cached...)
						}
					}
					return dst
				},
				Copy: func(string) {
					copySelection()
				},
				Menu: func(m *ui.MenuItems) {
					if m.Item(w.tr("复制")).Icon(copyIcon).Keys(ui.Primary, "c").Disabled(!view.Has()).Clicked() {
						ui.After(copySelection)
					}
					lineIdx, hasLine := view.MenuLine()
					var lineCode string
					if hasLine {
						lineCode, hasLine = src.rawCode(lineIdx)
					}
					if m.Item(w.tr("复制当前行")).Disabled(!hasLine).Clicked() {
						ui.After(func() { writeClipboard(lineCode) })
					}
					m.Separator()
					if m.Item(w.tr("全选")).Keys(ui.Primary, "a").Clicked() {
						view.SelectAll()
					}
					if m.Item(w.tr("复制全部代码")).Disabled(src.Count() == 0).Clicked() {
						text := src.allCode()
						ui.After(func() { writeClipboard(text) })
					}
				},
			}).Fill()
		})
	})
}

// drawPlaceholderHatches paints VS Code-style 45-degree diagonal hatching over
// contiguous nil placeholder runs in the visible range using a cached path.
func drawPlaceholderHatches(canvas *gfx.Canvas, rect gfx.Rect, cache *hatchCache, src diffCodeSource, first, last int, stripe, base gfx.Color) {
	if first > last || rect.Width <= 0 {
		return
	}
	for i := first; i <= last; {
		if src.patchLine(i) != nil {
			i++
			continue
		}
		start := i
		for i <= last && src.patchLine(i) == nil {
			i++
		}
		y0 := rect.Y + float32(start)*src.d.layout.rowHeight
		h := float32(i-start) * src.d.layout.rowHeight
		band := gfx.Rect{X: rect.X, Y: y0, Width: rect.Width, Height: h}
		canvas.Fill(band, base)
		canvas.Clip(band)
		path := cache.get(band.Width, band.Height)
		drawBounds := gfx.Rect{X: band.X, Y: band.Y, Width: cache.width, Height: cache.height}
		canvas.DrawPath(path, drawBounds, gfx.PathStyle{Stroke: stripe, StrokeWidth: 1})
		canvas.Unclip()
	}
}

func diffRowBackground(line *patchLine, snapshot, active bool, c *colors) gfx.Color {
	if line == nil && !snapshot {
		return c.panelBG.Mix(c.canvasBG, 0.25)
	}
	if bg := lineTint(line, snapshot, c); bg.Alpha > 0 {
		if active {
			return bg.Mix(c.blue.WithAlpha(0.18), 0.35)
		}
		return bg
	}
	if active {
		return c.blue.WithAlpha(0.08)
	}
	return gfx.Color{}
}

func lineTint(line *patchLine, snapshot bool, c *colors) gfx.Color {
	if line == nil || snapshot {
		return gfx.Color{}
	}
	switch {
	case line.old == 0 && line.new != 0:
		return c.diffAddBG
	case line.new == 0 && line.old != 0:
		return c.diffDelBG
	}
	return gfx.Color{}
}

func lineForeground(line *patchLine, c *colors) (gfx.Color, bool) {
	if line == nil {
		return gfx.Color{}, false
	}
	switch {
	case line.old == 0 && line.new != 0:
		return c.mint, true
	case line.new == 0 && line.old != 0:
		return c.red, true
	}
	return gfx.Color{}, false
}

// diffGutter renders all visible line numbers, blame annotations, and semantic
// edge bars inside a single ui.Control so scrolling rebuilds zero row nodes.
type diffGutter struct {
	d        *diffView
	side     diffSide
	rect     gfx.Rect
	first    int
	last     int
	menuOpen bool
	menuAt   gfx.Point
	handlers ui.Handlers
	prepared bool
}

func (g *diffGutter) prepare() {
	if g.prepared {
		return
	}
	g.prepared = true
	g.handlers = ui.Handlers{
		Role: gfx.RoleGroup,
		Pointer: func(e gfx.PointerEvent) gfx.EventResult {
			d := g.d
			if d == nil || g.rect.Height <= 0 {
				return gfx.EventResult{}
			}
			row := int((e.Y - g.rect.Y) / d.layout.rowHeight)
			if e.Kind != gfx.PointerDown {
				return gfx.EventResult{}
			}
			if e.Button == gfx.PointerButtonSecondary {
				g.menuAt = gfx.Point{X: e.X, Y: e.Y}
				g.menuOpen = true
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if e.Button <= gfx.PointerButtonPrimary && row >= 0 && row < d.rowCount {
				d.activeLine = row
				d.syncChangeIndex(row)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		},
	}
}

func (d *diffView) gutterColumn(w *workspace, g *diffGutter, first, last int, side diffSide) {
	g.prepare()
	g.d, g.side, g.first, g.last = d, side, first, last
	snapshot := side == diffSnapshot
	unified := side == diffUnified
	left := side == diffLeft
	split := side == diffLeft || side == diffRight
	width := d.numberGutterWidth(unified) + d.blame.width
	src := diffCodeSource{d: d, side: side}
	c := paintColors()
	numberWidth := d.numberWidth
	blameW := d.blame.width
	oldLabelPrefix, newLabelPrefix := w.tr("旧行号 "), w.tr("新行号 ")
	blameLabel := w.tr("逐行追溯")
	blameLoading := d.blame.load != nil
	activeLine := d.activeLine
	b := &d.blame
	hasBlameWork := d.key.work != nil
	isGitlink := d.key.file.Gitlink
	allowBlame := !isGitlink && (d.key.work == nil || d.key.staged && d.key.work.Head != "")
	ctrlLabel := w.tr("文件差异") + " gutter"
	if left {
		ctrlLabel = w.tr("旧版本") + " gutter"
	} else if side == diffRight {
		ctrlLabel = w.tr("新版本") + " gutter"
	}
	ctrl := ui.Control(ctrlLabel, &g.handlers).Width(width).Shrink(0).FillHeight().Background(c.panelBG)
	ctrl.Draw(func(dc *ui.DrawContext) {
		g.rect = dc.Rect
		parts := g.handlers.Parts()
		partIdx := 0
		numStyle := gfx.TextStyle{Size: d.layout.numberSize, Mono: true, MonoFace: d.layout.face, Color: c.subtle}
		blameStyle := gfx.TextStyle{Size: d.layout.size, Mono: true, MonoFace: d.layout.face, Color: c.secondary}
		for i := first; i <= last; i++ {
			y := dc.Rect.Y + float32(i)*d.layout.rowHeight
			rowRect := gfx.Rect{X: dc.Rect.X, Y: y, Width: dc.Rect.Width - 1, Height: d.layout.rowHeight}
			lineIdx := src.sourceIndex(i)
			var line *patchLine
			if lineIdx >= 0 && lineIdx < len(d.source) {
				line = &d.source[lineIdx]
			}
			active := i == activeLine
			isAdded := !snapshot && line != nil && line.old == 0 && line.new != 0
			isRemoved := !snapshot && line != nil && line.new == 0 && line.old != 0
			if bg := diffRowBackground(line, snapshot, active, c); bg.Alpha > 0 {
				dc.Canvas.Fill(rowRect, bg)
			}
			// 行号区使用更鲜明的语义色底块，与逐行追溯列形成柔和层次
			numAreaX := rowRect.X + diffGutterPadL + blameW
			numAreaW := max(0, rowRect.Right()-numAreaX)
			if isAdded {
				dc.Canvas.Fill(gfx.Rect{X: numAreaX, Y: y, Width: numAreaW, Height: d.layout.rowHeight}, c.mint.WithAlpha(0.14))
			} else if isRemoved {
				dc.Canvas.Fill(gfx.Rect{X: numAreaX, Y: y, Width: numAreaW, Height: d.layout.rowHeight}, c.red.WithAlpha(0.14))
			}
			if active || isAdded || isRemoved {
				barColor, barWidth := c.blue, float32(3)
				if !active {
					barWidth = 2
					if isAdded {
						barColor = c.mint
					} else {
						barColor = c.red
					}
				}
				dc.Canvas.Fill(gfx.Rect{X: rowRect.X, Y: rowRect.Y, Width: barWidth, Height: d.layout.rowHeight}, barColor)
			}
			if active {
				edge := c.blue.WithAlpha(0.45)
				dc.Canvas.Fill(gfx.Rect{X: rowRect.X, Y: y, Width: rowRect.Width, Height: 1}, edge)
				dc.Canvas.Fill(gfx.Rect{X: rowRect.X, Y: y + d.layout.rowHeight - 1, Width: rowRect.Width, Height: 1}, edge)
			}
			if !snapshot && line == nil {
				continue
			}
			oldNum, newNum := 0, i+1
			if !snapshot {
				oldNum, newNum = d.oldLineNumber(lineIdx), d.newLineNumber(lineIdx)
				if split && left {
					newNum = 0
				} else if split {
					oldNum = 0
				}
			}
			spans, n, labelPrefix := b.result.new, newNum, newLabelPrefix
			if newNum == 0 || hasBlameWork {
				spans, n, labelPrefix = b.result.old, oldNum, oldLabelPrefix
			}
			if allowBlame && n > 0 {
				dc.Canvas.HitWithOptions(parts.At(partIdx), rowRect, labelPrefix+lineNumber(n), gfx.HitOptions{Role: gfx.RoleButton, SkipTab: true})
				partIdx++
			}
			x := rowRect.X + diffGutterPadL
			if blameW > 0 {
				blameRect := gfx.Rect{X: x, Y: y, Width: blameW, Height: d.layout.rowHeight}
				dc.Canvas.Fill(blameRect, c.secondary.WithAlpha(0.09))
				text := ""
				if span, ok := spans.At(n); ok {
					text = span.Date.Format("2006/01/02") + "  " + span.Author
				} else if allowBlame && n > 0 && blameLoading {
					text = "…"
				}
				if text != "" {
					dc.Canvas.Clip(blameRect)
					dc.Canvas.Label(text, gfx.Rect{X: x + 6, Y: y, Width: blameW - 10, Height: d.layout.rowHeight}, blameStyle)
					dc.Canvas.Unclip()
				}
				x += blameW
			}
			rowNumStyle := numStyle
			if isAdded {
				rowNumStyle.Color = c.mint
			} else if isRemoved {
				rowNumStyle.Color = c.red
			}
			if unified || oldNum > 0 {
				if oldNum > 0 {
					dc.Canvas.LabelAligned(lineNumber(oldNum), gfx.Rect{X: x, Y: y, Width: numberWidth, Height: d.layout.rowHeight}, rowNumStyle, gfx.AlignEnd)
				}
				x += numberWidth
			}
			if unified {
				x += 6
			}
			if unified || newNum > 0 {
				if newNum > 0 {
					dc.Canvas.LabelAligned(lineNumber(newNum), gfx.Rect{X: x, Y: y, Width: numberWidth, Height: d.layout.rowHeight}, rowNumStyle, gfx.AlignEnd)
				}
			}
		}
		dc.Canvas.Fill(gfx.Rect{X: dc.Rect.Right() - 1, Y: dc.Rect.Y, Width: 1, Height: dc.Rect.Height}, c.rule)
	})
	if allowBlame {
		ui.ContextMenuAt(ctrl, &g.menuOpen, g.menuAt, func(menu *ui.MenuItems) {
			if menu.Item(blameLabel).Checked(b.enabled).Clicked() {
				*b = diffBlame{enabled: !b.enabled}
				ui.CurrentFrame().RequestRelayout()
			}
		})
	}
}

func (d *diffView) numberGutterWidth(unified bool) float32 {
	width := d.numberWidth + diffGutterPadL + diffGutterPadR + 1
	if unified {
		width += d.numberWidth + 6
	}
	return width
}

type diffHScrollbar struct {
	dragging bool
	grab     float32
	content  float32
	viewport float32
	offset   *float32
	bar      gfx.Rect
	handlers ui.Handlers
	prepared bool
}

func (s *diffHScrollbar) prepare() {
	if s.prepared {
		return
	}
	s.prepared = true
	s.handlers = ui.Handlers{
		Role: gfx.RoleSlider,
		Pointer: func(e gfx.PointerEvent) gfx.EventResult {
			bar := s.bar
			maxOffset := max(0, s.content-s.viewport)
			if maxOffset <= 0 || s.offset == nil || bar.Width <= 0 {
				return gfx.EventResult{}
			}
			thumb := max(float32(24), bar.Width*s.viewport/s.content)
			span := max(1, bar.Width-thumb)
			left := bar.X + span*(*s.offset/maxOffset)
			switch e.Kind {
			case gfx.PointerDown:
				if e.Button > gfx.PointerButtonPrimary {
					return gfx.EventResult{}
				}
				switch {
				case e.X < left:
					*s.offset = max(0, *s.offset-bar.Width*0.8)
				case e.X > left+thumb:
					*s.offset = min(maxOffset, *s.offset+bar.Width*0.8)
				default:
					s.dragging = true
					s.grab = e.X - left
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			case gfx.PointerMove:
				if !s.dragging {
					return gfx.EventResult{}
				}
				next := max(0, min(maxOffset, (e.X-bar.X-s.grab)/span*maxOffset))
				changed := next != *s.offset
				*s.offset = next
				return gfx.EventResult{Handled: true, Repaint: changed}
			case gfx.PointerUp:
				if !s.dragging {
					return gfx.EventResult{}
				}
				s.dragging = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		},
	}
}

func (s *diffHScrollbar) view(label string, width, content, viewport float32, offset *float32) {
	maxOffset := max(0, content-viewport)
	*offset = min(max(0, *offset), maxOffset)
	if maxOffset <= 0 {
		return
	}
	s.prepare()
	s.content, s.viewport, s.offset = content, viewport, offset
	ui.Key(label)
	c := paintColors()
	dragging := s.dragging
	ctrl := ui.Control(label, &s.handlers).Size(width, 12).Shrink(0)
	id := ctrl.N().ID
	ctrl.Draw(func(dc *ui.DrawContext) {
		s.bar = dc.Rect
		bar := dc.Rect
		thumb := max(float32(24), bar.Width*viewport/content)
		span := max(1, bar.Width-thumb)
		left := bar.X + span*(*offset/maxOffset)
		progress := float32(1)
		if !dragging {
			target := float32(0)
			if dc.Canvas.Hovered() == id {
				target = 1
			}
			progress = dc.Canvas.Animate(id, 0, target, gfx.DefaultMotion())
		}
		shade := c.subtle.Mix(c.blue, progress)
		dc.Canvas.Rounded(gfx.Rect{X: bar.X, Y: bar.Y + 4, Width: bar.Width, Height: 4}, 2, c.rule)
		dc.Canvas.Rounded(gfx.Rect{X: left, Y: bar.Y + 2, Width: thumb, Height: 8}, 4, shade)
	})
}
