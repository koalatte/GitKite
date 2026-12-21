package workbench

import (
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

const diffRowHeight = float32(24)

type diffSide uint8

const (
	diffUnified diffSide = iota
	diffSnapshot
	diffLeft
	diffRight
)

type diffCodeSource struct {
	d          *diffView
	side       diffSide
	whitespace bool
	gitlink    string
}

func (s diffCodeSource) First() int { return 0 }

func (s diffCodeSource) Count() int {
	switch s.side {
	case diffSnapshot:
		return len(s.d.source)
	case diffLeft, diffRight:
		return len(s.d.pairs)
	default:
		return len(s.d.lines)
	}
}

func (s diffCodeSource) patchLine(n int) *patchLine {
	if n < 0 || n >= s.Count() {
		return nil
	}
	switch s.side {
	case diffSnapshot:
		return &s.d.source[n]
	case diffLeft:
		return s.d.pairs[n].left
	case diffRight:
		return s.d.pairs[n].right
	default:
		return s.d.lines[n]
	}
}

func (s diffCodeSource) Line(n int) string {
	if s.side == diffSnapshot && s.gitlink != "" {
		return s.gitlink
	}
	line := s.patchLine(n)
	if line == nil {
		return ""
	}
	if s.side == diffSnapshot {
		return strings.ReplaceAll(line.text, "\t", "    ")
	}
	return formatPatchLine(line.text, s.whitespace)
}

func formatPatchLine(raw string, whitespace bool) string {
	if whitespace && len(raw) > 0 {
		return raw[:1] + whitespaceMarks.Replace(raw[1:])
	}
	return strings.ReplaceAll(raw, "\t", "    ")
}

func (s diffCodeSource) rawCode(n int) (string, bool) {
	if s.side == diffSnapshot && s.gitlink != "" {
		return s.gitlink, true
	}
	line := s.patchLine(n)
	if line == nil {
		return "", false
	}
	if s.side == diffSnapshot {
		return line.text, true
	}
	if len(line.text) == 0 {
		return "", true
	}
	return line.text[1:], true
}

func (s diffCodeSource) extractSelection(from, to textview.Point) string {
	if !from.Less(to) {
		return ""
	}
	hasPrefix := s.side != diffSnapshot
	if from.Line == to.Line {
		line := s.patchLine(from.Line)
		if line == nil {
			return ""
		}
		return sliceOriginal(line.text, hasPrefix, s.whitespace, from.Byte, to.Byte, false)
	}
	var out []string
	for n := from.Line; n < to.Line; n++ {
		line := s.patchLine(n)
		if line == nil {
			continue
		}
		if n == from.Line {
			out = append(out, sliceOriginal(line.text, hasPrefix, s.whitespace, from.Byte, 0, true))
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
		out = append(out, sliceOriginal(line.text, hasPrefix, s.whitespace, 0, to.Byte, false))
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

// sliceOriginal maps byte offsets in the displayed line back to the original
// line text, stripping the diff prefix and reversing whitespace markers.
func sliceOriginal(raw string, hasPrefix, whitespace bool, dispFrom, dispTo int, toEnd bool) string {
	if hasPrefix {
		if len(raw) <= 1 {
			return ""
		}
		if !toEnd && dispTo <= 1 {
			return ""
		}
		raw = raw[1:]
		dispFrom = max(0, dispFrom-1)
		if !toEnd {
			dispTo = max(0, dispTo-1)
		}
	}
	if dispFrom == 0 && toEnd {
		return raw
	}
	start, end := len(raw), len(raw)
	startSet := false
	disp := 0
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRuneInString(raw[i:])
		width := size
		switch r {
		case '\t':
			if whitespace {
				width = len("→   ")
			} else {
				width = 4
			}
		case ' ':
			if whitespace {
				width = len("·")
			}
		}
		nextDisp := disp + width
		if !startSet && nextDisp > dispFrom {
			start = i
			startSet = true
		}
		if !toEnd && nextDisp >= dispTo {
			end = i + size
			if dispTo <= disp {
				end = i
			}
			break
		}
		disp = nextDisp
		i += size
	}
	if !startSet {
		return ""
	}
	if toEnd {
		end = len(raw)
	}
	if start >= end {
		return ""
	}
	return raw[start:end]
}

func (d *diffView) syncSplitSelection() {
	if d.leftView.Selection != d.leftSel {
		d.leftSel = d.leftView.Selection
		if d.leftView.Selection != (textview.Selection{}) {
			d.rightView.Selection.Clear()
			d.rightSel = textview.Selection{}
		}
	} else if d.rightView.Selection != d.rightSel {
		d.rightSel = d.rightView.Selection
		if d.rightView.Selection != (textview.Selection{}) {
			d.leftView.Selection.Clear()
			d.leftSel = textview.Selection{}
		}
	}
}

func (d *diffView) codePane(w *workspace, view *textview.View, side diffSide, label string, codeWidth float32) {
	gitlink := ""
	if side == diffSnapshot && d.key.file.Gitlink {
		gitlink = w.tr("子模块提交 ") + d.key.file.ObjectID
	}
	src := diffCodeSource{d: d, side: side, whitespace: d.whitespace, gitlink: gitlink}
	contentWidth := max(codeWidth, d.lineWidth+12)
	c := paintColors()
	font := gfx.TextStyle{Size: scaled(12), Mono: true, Color: c.ink}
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
	ui.Row().Width(0).Grow(1).FillHeight().Clip().Children(func() {
		ui.Column().Width(contentWidth).MarginLeft(-d.scroll.x).FillHeight().Children(func() {
			view.Declare(textview.Spec{
				Label:      label,
				Source:     src,
				Font:       font,
				LineHeight: diffRowHeight,
				PadX:       6,
				Selection:  c.selectedBG,
				LineBackground: func(n int) gfx.Color {
					return lineTint(src.patchLine(n), side == diffSnapshot, c)
				},
				Spans: func(n int, text string, dst []textview.Span) []textview.Span {
					if side == diffSnapshot {
						return dst
					}
					if fg, ok := lineForeground(src.patchLine(n), c); ok {
						return append(dst, textview.Span{From: 0, To: len(text), Color: fg})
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

func lineTint(line *patchLine, snapshot bool, c *colors) gfx.Color {
	if line == nil || snapshot {
		return gfx.Color{}
	}
	switch {
	case line.old == 0 && line.new > 0:
		return c.mint.WithAlpha(0.10)
	case line.new == 0 && line.old > 0:
		return c.red.WithAlpha(0.10)
	}
	return gfx.Color{}
}

func lineForeground(line *patchLine, c *colors) (gfx.Color, bool) {
	if line == nil {
		return gfx.Color{}, false
	}
	switch {
	case line.old == 0 && line.new > 0:
		return c.mint, true
	case line.new == 0 && line.old > 0:
		return c.red, true
	}
	return gfx.Color{}, false
}

func (d *diffView) gutterColumn(w *workspace, first, last int, side diffSide, showChangeBar bool) {
	snapshot := side == diffSnapshot
	unified := side == diffUnified
	left := side == diffLeft
	split := side == diffLeft || side == diffRight
	width := d.gutterWidth(snapshot, unified) + 6
	src := diffCodeSource{d: d, side: side}
	c := paintColors()
	ui.Column().Width(width).Shrink(0).FillHeight().Children(func() {
		if first > last {
			return
		}
		ui.Column().FillWidth().MarginTop(float32(first) * diffRowHeight).Children(func() {
			for i := first; i <= last; i++ {
				line := src.patchLine(i)
				row := ui.Row().FillWidth().Height(diffRowHeight).Shrink(0).PadLeft(6).Items(ui.Center)
				if bg := lineTint(line, snapshot, c); bg.Alpha > 0 {
					row.Background(bg)
				}
				if showChangeBar && len(d.changes) > 0 && i == d.changes[d.current] {
					row.Draw(func(dc *ui.DrawContext) {
						bar, _ := dc.Rect.CutLeft(3)
						dc.Canvas.Fill(bar, paintColors().blue)
					})
				}
				row.Children(func() {
					if snapshot {
						d.gutter(w, 0, i+1, false)
						return
					}
					if line == nil {
						return
					}
					oldNum, newNum := line.old, line.new
					if split && left {
						newNum = 0
					} else if split {
						oldNum = 0
					}
					d.gutter(w, oldNum, newNum, !split)
				})
			}
		})
	})
}

func (d *diffView) gutterWidth(snapshot, unified bool) float32 {
	numberWidth := float32(37)
	if snapshot {
		numberWidth = 48
	}
	width := numberWidth + d.blame.width
	if unified {
		width += numberWidth + 6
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
