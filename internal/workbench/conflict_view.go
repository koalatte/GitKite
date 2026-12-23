package workbench

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
	"gitkite/internal/history"
)

const (
	conflictBridgeWidth float32 = 42
	conflictGutterWidth float32 = 38
	conflictLineHeight  float32 = 22
	conflictCodePadX    float32 = 8
)

type conflictRequest struct {
	repo    string
	path    string
	attempt int
}

type conflictView struct {
	path        string
	attempt     int
	file        *history.ConflictFile
	err         error
	stale       bool
	showBase    bool
	saving      bool
	activeBlock int
	manualDraft map[int]string
	read        *ui.EffectState[*history.ConflictFile, conflictRequest]
	save        *ui.EffectState[*history.Worktree, history.ConflictSave]
	scroll      scrollPosition
}

func newConflictView() *conflictView {
	return &conflictView{
		manualDraft: make(map[int]string),
		read: ui.NewEffectKeyed(func(ctx context.Context, req conflictRequest) (*history.ConflictFile, error) {
			ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			return history.ReadConflict(ctx, req.repo, req.path)
		}),
		save: ui.NewEffectKeyed(func(ctx context.Context, s history.ConflictSave) (*history.Worktree, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return s.Execute(ctx)
		}),
	}
}

func (c *conflictView) active() bool {
	return c != nil && c.path != ""
}

func (c *conflictView) release() {
	if c == nil {
		return
	}
	c.path = ""
	c.file = nil
	c.err = nil
	c.stale = false
	c.saving = false
	c.manualDraft = nil
}

func (h *historyPage) openConflict(w *workspace, path string) {
	if h.conflict == nil {
		h.conflict = newConflictView()
	}
	h.closeDiff()
	c := h.conflict
	c.path = path
	c.attempt++
	c.file = nil
	c.err = nil
	c.stale = false
	c.saving = false
	c.activeBlock = 0
	c.manualDraft = make(map[int]string)
	w.wheel.stop()
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) closeConflict() {
	if h.conflict == nil {
		return
	}
	h.conflict.path = ""
	h.conflict.file = nil
	h.conflict.err = nil
	h.conflict.stale = false
	h.conflict.saving = false
	h.conflict.manualDraft = make(map[int]string)
	ui.CurrentFrame().RequestRelayout()
}

func (c *conflictView) conflictIndices() []int {
	if c.file == nil {
		return nil
	}
	var out []int
	for i := range c.file.Segments {
		if c.file.Segments[i].IsConflict {
			out = append(out, i)
		}
	}
	return out
}

func (c *conflictView) stepConflict(delta int) {
	indices := c.conflictIndices()
	if len(indices) == 0 {
		return
	}
	pos := 0
	for i, idx := range indices {
		if idx == c.activeBlock {
			pos = i
			break
		}
	}
	pos = (pos + delta + len(indices)) % len(indices)
	c.activeBlock = indices[pos]
	ui.CurrentFrame().RequestRelayout()
}

func (c *conflictView) update(w *workspace, h *historyPage) {
	if !c.active() {
		return
	}
	if c.saving && c.file != nil {
		ui.Effect(c.save, history.ConflictSave{Conflict: c.file})
		if after, err, done := c.save.Take(); done {
			c.saving = false
			w.writing = false
			if err != nil {
				c.err = err
				if err == history.ErrChanged {
					c.stale = true
				}
				w.messages.Show(w.tr("冲突保存失败"), w.errorText(err), ui.ToastError)
				ui.CurrentFrame().RequestRelayout()
				return
			}
			w.commit.state = after
			w.commit.err = nil
			w.messages.Show(w.tr("已暂存冲突解决结果"), c.path, ui.ToastSuccess)
			h.closeConflict()
			ui.CurrentFrame().RequestRelayout()
			return
		}
		return
	}
	if c.file == nil && c.err == nil {
		ui.Effect(c.read, conflictRequest{repo: h.repo, path: c.path, attempt: c.attempt})
		if cf, err, done := c.read.Take(); done {
			c.file, c.err = cf, err
			if cf != nil {
				for i := range cf.Segments {
					if cf.Segments[i].IsConflict {
						c.activeBlock = i
						break
					}
				}
			}
			ui.CurrentFrame().RequestRelayout()
		}
	}
}

func (c *conflictView) view(w *workspace, h *historyPage) {
	c.update(w, h)
	colors := paintColors()
	ui.Column().Grow(1).Background(colors.canvasBG).Children(func() {
		c.toolbar(w, h)
		if c.err != nil {
			ui.Row().FillWidth().PadX(12).PadY(8).Gap(8).Items(ui.Center).Background(colors.amber.WithAlpha(0.10)).Shrink(0).Children(func() {
				msg := w.errorText(c.err)
				if c.stale {
					msg = w.tr("文件或仓库状态已变化，已拒绝覆盖。请刷新冲突后重新解决。")
				}
				ui.Wrap(msg).FontSize(scaled(12)).Color(colors.amber).Width(0).Grow(1)
				if ui.Button(w.tr("刷新冲突")).Outline().Height(26).FontSize(scaled(12)).Clicked() {
					h.openConflict(w, c.path)
				}
			})
		}
		if c.file == nil {
			if c.err == nil {
				ui.Column().Grow(1).Center().Children(func() {
					ui.Text(w.tr("正在读取冲突…")).Muted()
				})
			}
			return
		}
		cf := c.file
		if cf.SpecialReason != "" {
			c.specialBody(w, cf)
		} else {
			c.threeWayHeader(w, cf)
			c.textBody(w, cf)
		}
		c.footer(w, cf)
	})
}

func (c *conflictView) toolbar(w *workspace, h *historyPage) {
	colors := paintColors()
	if !c.saving && c.file != nil && c.file.SpecialReason == "" {
		if ui.Shortcut(0, "f7") {
			c.stepConflict(1)
		}
		if ui.Shortcut(ui.Shift, "f7") {
			c.stepConflict(-1)
		}
	}
	heading().PadX(10).Gap(6).Children(func() {
		if tool(w.tr("返回工作区  Esc"), backIcon, true).Size(26, 26).Clicked() {
			h.closeConflict()
			return
		}
		ui.Text(c.path).Bold().FontSize(scaled(13)).Width(0).Grow(1).Ellipsis().OverflowTooltip(c.path)
		if c.file != nil {
			ui.Row().Height(20).PadX(7).Radius(5).Center().Background(colors.blue.WithAlpha(0.12)).Shrink(0).Children(func() {
				ui.Text(c.file.Operation).FontSize(scaled(11)).Color(colors.blue).Bold()
			})
			if c.file.Base.Present && c.file.SpecialReason == "" {
				label := w.tr("显示共同祖先")
				if c.showBase {
					label = w.tr("隐藏共同祖先")
				}
				if ui.Button(label).Ghost().Height(24).PadX(6).FontSize(scaled(11.5)).Clicked() {
					c.showBase = !c.showBase
					ui.CurrentFrame().RequestRelayout()
				}
			}
			if c.file.SpecialReason == "" && c.file.ConflictCount() > 1 {
				if tool(w.tr("上一处冲突  Shift+F7"), backIcon, true).Size(24, 24).Clicked() {
					c.stepConflict(-1)
				}
				if tool(w.tr("下一处冲突  F7"), nextIcon, true).Size(24, 24).Clicked() {
					c.stepConflict(1)
				}
			}
		}
		if tool(w.tr("刷新冲突"), refreshIcon, true).Size(26, 26).Disabled(c.saving).Clicked() {
			h.openConflict(w, c.path)
			return
		}
		canSave := c.file != nil && c.file.CanSave() && !c.saving && !c.stale && !w.writing
		if ui.Button(w.tr("保存并暂存")).Primary().Height(26).PadX(10).FontSize(scaled(12)).Disabled(!canSave).Clicked() {
			c.saving = true
			c.err = nil
			w.writing = true
			ui.CurrentFrame().RequestRelayout()
		}
	})
}

func (c *conflictView) threeWayHeader(w *workspace, cf *history.ConflictFile) {
	colors := paintColors()
	oursTint := colors.renamed
	theirsTint := colors.mint
	ui.Column().FillWidth().Shrink(0).Children(func() {
		ui.Row().FillWidth().Height(32).Background(colors.headerBG).Items(ui.Center).Children(func() {
			ui.Row().Width(0).Grow(1).Height(32).PadX(12).Items(ui.Center).Gap(7).Background(oursTint.WithAlpha(0.10)).Children(func() {
				ui.Text(w.tr("左侧（阶段 2）")).FontSize(scaled(11)).Bold().Color(oursTint).Shrink(0)
				ui.Text("· " + cf.OursTitle).FontSize(scaled(12)).Color(colors.ink).Ellipsis()
			})
			ui.Row().Width(conflictBridgeWidth).Height(32).Shrink(0).Center().Background(colors.panelBG).Draw(func(d *ui.DrawContext) {
				d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.55))
				d.Canvas.Fill(gfx.Rect{X: d.Rect.X + d.Rect.Width - 1, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.55))
			}).Children(func() {
				ui.Text("→").FontSize(scaled(11)).Color(colors.subtle)
			})
			ui.Row().Width(0).Grow(1).Height(32).PadX(12).Items(ui.Center).Gap(7).Background(colors.headerBG).Children(func() {
				ui.Text(w.tr("结果")).FontSize(scaled(11)).Bold().Color(colors.ink).Shrink(0)
				ui.Text(w.tr("可编辑")).FontSize(scaled(11)).Color(colors.subtle).Ellipsis()
			})
			ui.Row().Width(conflictBridgeWidth).Height(32).Shrink(0).Center().Background(colors.panelBG).Draw(func(d *ui.DrawContext) {
				d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.55))
				d.Canvas.Fill(gfx.Rect{X: d.Rect.X + d.Rect.Width - 1, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.55))
			}).Children(func() {
				ui.Text("←").FontSize(scaled(11)).Color(colors.subtle)
			})
			ui.Row().Width(0).Grow(1).Height(32).PadX(12).Items(ui.Center).Gap(7).Background(theirsTint.WithAlpha(0.10)).Children(func() {
				ui.Text(w.tr("右侧（阶段 3）")).FontSize(scaled(11)).Bold().Color(theirsTint).Shrink(0)
				ui.Text("· " + cf.TheirsTitle).FontSize(scaled(12)).Color(colors.ink).Ellipsis()
			})
		})
		ui.Row().FillWidth().Height(1).Background(colors.rule)
	})
}

func splitConflictLines(raw string) []string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func expandConflictTabs(line string) string {
	if !strings.ContainsRune(line, '\t') {
		return line
	}
	var b strings.Builder
	col := 0
	for _, r := range line {
		if r == '\t' {
			spaces := 4 - (col % 4)
			for range spaces {
				b.WriteByte(' ')
			}
			col += spaces
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

func conflictCodePane(lines []string, startLine int, bg, numColor gfx.Color, lineH float32, syntax syntaxKind, p syntaxPalette, c *colors, face gfx.MonoFace, fontSize float32) {
	if len(lines) == 0 {
		lines = []string{""}
	}
	displayLines := make([]string, len(lines))
	for i, l := range lines {
		displayLines[i] = expandConflictTabs(l)
	}
	height := float32(len(displayLines)) * lineH
	ui.Row().FillWidth().Height(height).Draw(func(d *ui.DrawContext) {
		d.Canvas.Fill(d.Rect, bg)
		d.Canvas.Clip(d.Rect)
		defer d.Canvas.Unclip()

		gutterW := conflictGutterWidth
		ruleX := d.Rect.X + gutterW
		d.Canvas.Fill(gfx.Rect{X: ruleX, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, c.rule.WithAlpha(0.42))

		numStyle := gfx.TextStyle{Size: max(10.5, fontSize-1), Mono: true, MonoFace: face, Color: numColor}
		baseStyle := gfx.TextStyle{Size: fontSize, Mono: true, MonoFace: face, Color: c.ink}
		cellW, _ := d.Canvas.MonoCellSize(fontSize, face)
		if cellW <= 0 {
			cellW = fontSize * 0.6
		}
		codeStartX := ruleX + 1 + conflictCodePadX
		availW := max(0, d.Rect.X+d.Rect.Width-codeStartX-4)

		var spanBuf []textview.Span
		for i, text := range displayLines {
			y := d.Rect.Y + float32(i)*lineH
			if startLine > 0 {
				numRect := gfx.Rect{X: d.Rect.X, Y: y, Width: gutterW - 7, Height: lineH}
				d.Canvas.LabelAligned(strconv.Itoa(startLine+i), numRect, numStyle, gfx.AlignEnd)
			}
			if text == "" {
				continue
			}
			if syntax == syntaxNone {
				d.Canvas.Label(text, gfx.Rect{X: codeStartX, Y: y, Width: availW, Height: lineH}, baseStyle)
				continue
			}
			spanBuf = appendSyntaxSpans(spanBuf[:0], text, 0, syntax, p)
			if len(spanBuf) == 0 {
				d.Canvas.Label(text, gfx.Rect{X: codeStartX, Y: y, Width: availW, Height: lineH}, baseStyle)
				continue
			}
			pos := 0
			for _, sp := range spanBuf {
				if sp.From > pos {
					seg := text[pos:sp.From]
					x := codeStartX + float32(pos)*cellW
					d.Canvas.Label(seg, gfx.Rect{X: x, Y: y, Width: max(0, d.Rect.X+d.Rect.Width-x), Height: lineH}, baseStyle)
				}
				if sp.To > sp.From && sp.To <= len(text) {
					seg := text[sp.From:sp.To]
					x := codeStartX + float32(sp.From)*cellW
					st := baseStyle
					st.Color = sp.Color
					st.Italic = sp.Italic
					d.Canvas.Label(seg, gfx.Rect{X: x, Y: y, Width: max(0, d.Rect.X+d.Rect.Width-x), Height: lineH}, st)
					pos = sp.To
				}
			}
			if pos < len(text) {
				seg := text[pos:]
				x := codeStartX + float32(pos)*cellW
				d.Canvas.Label(seg, gfx.Rect{X: x, Y: y, Width: max(0, d.Rect.X+d.Rect.Width-x), Height: lineH}, baseStyle)
			}
		}
	})
}

func drawBridgeBackground(d *ui.DrawContext, c *colors, fillColor, strokeColor gfx.Color) {
	d.Canvas.Fill(d.Rect, c.panelBG)
	d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, c.rule.WithAlpha(0.45))
	d.Canvas.Fill(gfx.Rect{X: d.Rect.X + d.Rect.Width - 1, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, c.rule.WithAlpha(0.45))
	w := d.Rect.Width
	h := d.Rect.Height
	if w <= 4 || h <= 4 {
		return
	}
	y1 := float32(1)
	y2 := h - 1
	ribbon := gfx.NewPath(w, h,
		gfx.MoveTo(0, y1),
		gfx.CubicTo(w*0.38, y1, w*0.62, y1, w, y1),
		gfx.LineTo(w, y2),
		gfx.CubicTo(w*0.62, y2, w*0.38, y2, 0, y2),
		gfx.ClosePath(),
	)
	d.Canvas.DrawPath(ribbon, d.Rect, gfx.PathStyle{Fill: fillColor})
	topEdge := gfx.NewPath(w, h, gfx.MoveTo(0, y1), gfx.CubicTo(w*0.38, y1, w*0.62, y1, w, y1))
	d.Canvas.DrawPath(topEdge, d.Rect, gfx.PathStyle{Stroke: strokeColor, StrokeWidth: 1})
	botEdge := gfx.NewPath(w, h, gfx.MoveTo(0, y2), gfx.CubicTo(w*0.38, y2, w*0.62, y2, w, y2))
	d.Canvas.DrawPath(botEdge, d.Rect, gfx.PathStyle{Stroke: strokeColor, StrokeWidth: 1})
}

func (c *conflictView) textBody(w *workspace, cf *history.ConflictFile) {
	colors := paintColors()
	syntax := detectSyntax(c.path)
	palette := syntaxColors(colors)
	fontSize := scaled(12)
	lineH := scaled(conflictLineHeight)
	face := w.prefs.Code.face()
	oursTint := colors.renamed
	theirsTint := colors.mint

	scroll := w.scrollbars(ui.Scroll(), w.tr("冲突内容")).Height(0).Grow(1)
	c.scroll.track(scroll, w.activation)
	scroll.Children(func() {
		ui.Column().FillWidth().Background(colors.codeBG).Children(func() {
			lineOurs, lineRes, lineTheirs := 1, 1, 1
			blockNum := 0
			for i := range cf.Segments {
				seg := &cf.Segments[i]
				if !seg.IsConflict {
					lines := splitConflictLines(seg.Text)
					if len(lines) == 0 {
						continue
					}
					numColor := colors.subtle.WithAlpha(0.75)
					ui.Row().FillWidth().Items(ui.Stretch).Children(func() {
						ui.Column().Width(0).Grow(1).Background(colors.codeBG).Children(func() {
							conflictCodePane(lines, lineOurs, colors.codeBG, numColor, lineH, syntax, palette, colors, face, fontSize)
						})
						ui.Row().Width(conflictBridgeWidth).Shrink(0).Background(colors.panelBG).Draw(func(d *ui.DrawContext) {
							d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.35))
							d.Canvas.Fill(gfx.Rect{X: d.Rect.X + d.Rect.Width - 1, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.35))
						})
						ui.Column().Width(0).Grow(1).Background(colors.codeBG).Children(func() {
							conflictCodePane(lines, lineRes, colors.codeBG, numColor, lineH, syntax, palette, colors, face, fontSize)
						})
						ui.Row().Width(conflictBridgeWidth).Shrink(0).Background(colors.panelBG).Draw(func(d *ui.DrawContext) {
							d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.35))
							d.Canvas.Fill(gfx.Rect{X: d.Rect.X + d.Rect.Width - 1, Y: d.Rect.Y, Width: 1, Height: d.Rect.Height}, colors.rule.WithAlpha(0.35))
						})
						ui.Column().Width(0).Grow(1).Background(colors.codeBG).Children(func() {
							conflictCodePane(lines, lineTheirs, colors.codeBG, numColor, lineH, syntax, palette, colors, face, fontSize)
						})
					})
					lineOurs += len(lines)
					lineRes += len(lines)
					lineTheirs += len(lines)
					continue
				}

				blockNum++
				idx := i
				isActive := c.activeBlock == idx
				isOpen := seg.Choice == history.ConflictUnresolved

				oursLines := splitConflictLines(seg.Ours)
				theirsLines := splitConflictLines(seg.Theirs)
				resLines := splitConflictLines(seg.ResolvedText())

				oursStart, resStart, theirsStart := lineOurs, lineRes, lineTheirs
				lineOurs += max(1, len(oursLines))
				lineTheirs += max(1, len(theirsLines))
				if len(resLines) > 0 {
					lineRes += len(resLines)
				} else {
					lineRes++
				}

				borderColor := colors.rule.WithAlpha(0.75)
				if isOpen && isActive {
					borderColor = colors.amber.WithAlpha(0.75)
				} else if !isOpen {
					borderColor = colors.mint.WithAlpha(0.42)
				}

				// Bridge colors track resolution state just like IDEA merge ribbons.
				leftFill, leftStroke := oursTint.WithAlpha(0.20), oursTint.WithAlpha(0.55)
				rightFill, rightStroke := theirsTint.WithAlpha(0.20), theirsTint.WithAlpha(0.55)
				if !isOpen {
					switch seg.Choice {
					case history.ConflictOurs:
						leftFill, leftStroke = colors.mint.WithAlpha(0.18), colors.mint.WithAlpha(0.50)
						rightFill, rightStroke = colors.subtle.WithAlpha(0.08), colors.subtle.WithAlpha(0.26)
					case history.ConflictTheirs:
						leftFill, leftStroke = colors.subtle.WithAlpha(0.08), colors.subtle.WithAlpha(0.26)
						rightFill, rightStroke = colors.mint.WithAlpha(0.18), colors.mint.WithAlpha(0.50)
					case history.ConflictBoth:
						leftFill, leftStroke = colors.mint.WithAlpha(0.16), colors.mint.WithAlpha(0.45)
						rightFill, rightStroke = colors.mint.WithAlpha(0.16), colors.mint.WithAlpha(0.45)
					default:
						leftFill, leftStroke = colors.subtle.WithAlpha(0.10), colors.subtle.WithAlpha(0.30)
						rightFill, rightStroke = colors.subtle.WithAlpha(0.10), colors.subtle.WithAlpha(0.30)
					}
				}

				minBlockH := max(lineH*float32(max(len(oursLines), len(theirsLines), 2))+8, 56)
				oursBG := oursTint.WithAlpha(0.10)
				theirsBG := theirsTint.WithAlpha(0.10)
				midBG := colors.amber.WithAlpha(0.09)
				if !isOpen {
					midBG = colors.mint.WithAlpha(0.08)
				}

				ui.Column().FillWidth().Children(func() {
					ui.Row().FillWidth().Height(1).Background(borderColor)
					if c.showBase && seg.HasBase {
						baseLines := splitConflictLines(seg.Base)
						ui.Column().FillWidth().Background(colors.subtle.WithAlpha(0.09)).Children(func() {
							ui.Row().FillWidth().PadX(12).PadY(3).Gap(8).Items(ui.Center).Children(func() {
								ui.Text(w.tr("共同祖先（阶段 1）")).FontSize(scaled(10.5)).Color(colors.subtle).Bold()
							})
							conflictCodePane(baseLines, 0, colors.subtle.WithAlpha(0.05), colors.subtle, lineH, syntax, palette, colors, face, fontSize)
							ui.Row().FillWidth().Height(1).Background(colors.rule.WithAlpha(0.5))
						})
					}

					ui.Row().FillWidth().Items(ui.Stretch).MinHeight(minBlockH).Children(func() {
						// Left pane: current branch (stage 2)
						ui.Column().Width(0).Grow(1).Background(oursBG).Justify(ui.Center).Children(func() {
							conflictCodePane(oursLines, oursStart, oursBG, oursTint.WithAlpha(0.85), lineH, syntax, palette, colors, face, fontSize)
						})

						// Left-to-center Bezier bridge gutter with » action button
						ui.Column().Width(conflictBridgeWidth).Shrink(0).Center().Draw(func(d *ui.DrawContext) {
							drawBridgeBackground(d, colors, leftFill, leftStroke)
						}).Children(func() {
							btnBorder := oursTint.WithAlpha(0.55)
							btnColor := oursTint
							if seg.Choice == history.ConflictOurs || seg.Choice == history.ConflictBoth {
								btnBorder = colors.mint.WithAlpha(0.65)
								btnColor = colors.mint
							}
							if ui.Button(w.tr("采用左侧")).Ghost().Size(26, 22).Pad(0).Radius(5).Background(colors.panelBG).Border(1, btnBorder).Tooltip(w.tr("采用左侧")).Children(func() {
								ui.Text("»").FontSize(scaled(13)).Bold().Color(btnColor)
							}).Clicked() {
								c.activeBlock = idx
								seg.Apply(history.ConflictOurs, "")
								ui.CurrentFrame().RequestRelayout()
							}
						})

						// Center pane: editable merged result
						ui.Column().Width(0).Grow(1).Background(midBG).Justify(ui.Center).Children(func() {
							if seg.Choice == history.ConflictManual {
								draft := c.manualDraft[idx]
								ui.Column().FillWidth().Pad(8).Gap(4).Children(func() {
									if ui.TextArea(&draft, w.tr("编辑合并结果"), "").FontSize(scaled(12)).FillWidth().Height(max(62, float32(strings.Count(draft, "\n")+2)*18)).Changed() {
										c.manualDraft[idx] = draft
										seg.Manual = draft
									}
									ui.Row().FillWidth().Items(ui.Center).Gap(6).Children(func() {
										ui.Text(w.tr("手工编辑")).FontSize(scaled(10.5)).Color(colors.blue)
										ui.Spacer()
										if ui.Button(w.tr("撤销")).Ghost().Height(20).PadX(5).FontSize(scaled(11)).Color(colors.secondary).Clicked() {
											c.activeBlock = idx
											seg.Undo()
											delete(c.manualDraft, idx)
											ui.CurrentFrame().RequestRelayout()
										}
									})
								})
							} else if isOpen {
								ui.Column().FillWidth().PadX(10).PadY(8).Gap(5).Center().Children(func() {
									ui.Text(fmt.Sprintf(w.tr("冲突 #%d"), blockNum) + " · " + w.tr("未解决")).FontSize(scaled(11)).Color(colors.amber).Bold()
									ui.Row().Gap(6).Items(ui.Center).Children(func() {
										if ui.Button(w.tr("依次保留双方")).Outline().Height(22).PadX(7).FontSize(scaled(11)).Clicked() {
											c.activeBlock = idx
											seg.Apply(history.ConflictBoth, "")
											ui.CurrentFrame().RequestRelayout()
										}
										if ui.Button(w.tr("手工编辑")).Outline().Height(22).PadX(7).FontSize(scaled(11)).Clicked() {
											c.activeBlock = idx
											initial := seg.Ours
											c.manualDraft[idx] = initial
											seg.Apply(history.ConflictManual, initial)
											ui.CurrentFrame().RequestRelayout()
										}
									})
								})
							} else {
								statusText := w.tr("已采用左侧")
								switch seg.Choice {
								case history.ConflictTheirs:
									statusText = w.tr("已采用右侧")
								case history.ConflictBoth:
									statusText = w.tr("已保留双方")
								}
								conflictCodePane(resLines, resStart, midBG, colors.mint.WithAlpha(0.85), lineH, syntax, palette, colors, face, fontSize)
								ui.Row().FillWidth().PadX(8).PadY(3).Gap(6).Items(ui.Center).Children(func() {
									ui.Text(statusText).FontSize(scaled(10.5)).Color(colors.mint)
									ui.Spacer()
									if ui.Button(w.tr("手工编辑")).Ghost().Height(20).PadX(5).FontSize(scaled(11)).Color(colors.secondary).Clicked() {
										c.activeBlock = idx
										initial := seg.ResolvedText()
										c.manualDraft[idx] = initial
										seg.Apply(history.ConflictManual, initial)
										ui.CurrentFrame().RequestRelayout()
									}
									if ui.Button(w.tr("撤销")).Ghost().Height(20).PadX(5).FontSize(scaled(11)).Color(colors.secondary).Clicked() {
										c.activeBlock = idx
										seg.Undo()
										delete(c.manualDraft, idx)
										ui.CurrentFrame().RequestRelayout()
									}
								})
							}
						})

						// Right-to-center Bezier bridge gutter with « action button
						ui.Column().Width(conflictBridgeWidth).Shrink(0).Center().Draw(func(d *ui.DrawContext) {
							drawBridgeBackground(d, colors, rightFill, rightStroke)
						}).Children(func() {
							btnBorder := theirsTint.WithAlpha(0.55)
							btnColor := theirsTint
							if seg.Choice == history.ConflictTheirs || seg.Choice == history.ConflictBoth {
								btnBorder = colors.mint.WithAlpha(0.65)
								btnColor = colors.mint
							}
							if ui.Button(w.tr("采用右侧")).Ghost().Size(26, 22).Pad(0).Radius(5).Background(colors.panelBG).Border(1, btnBorder).Tooltip(w.tr("采用右侧")).Children(func() {
								ui.Text("«").FontSize(scaled(13)).Bold().Color(btnColor)
							}).Clicked() {
								c.activeBlock = idx
								seg.Apply(history.ConflictTheirs, "")
								ui.CurrentFrame().RequestRelayout()
							}
						})

						// Right pane: incoming branch (stage 3)
						ui.Column().Width(0).Grow(1).Background(theirsBG).Justify(ui.Center).Children(func() {
							conflictCodePane(theirsLines, theirsStart, theirsBG, theirsTint.WithAlpha(0.85), lineH, syntax, palette, colors, face, fontSize)
						})
					})
					ui.Row().FillWidth().Height(1).Background(borderColor)
				})
			}
		})
	})
}

func (c *conflictView) specialBody(w *workspace, cf *history.ConflictFile) {
	colors := paintColors()
	oursTint := colors.renamed
	theirsTint := colors.mint
	syntax := detectSyntax(c.path)
	palette := syntaxColors(colors)
	fontSize := scaled(12)
	lineH := scaled(conflictLineHeight)
	face := w.prefs.Code.face()

	// Subtle top summary strip matching the three-way merge header tone.
	statusText, statusColor := w.tr("未选择"), colors.amber
	switch cf.SpecialChoice {
	case history.SpecialOurs:
		statusText, statusColor = w.tr("已保留左侧"), colors.mint
	case history.SpecialTheirs:
		statusText, statusColor = w.tr("已保留右侧"), colors.mint
	case history.SpecialDelete:
		statusText, statusColor = w.tr("已接受删除"), colors.red
	}
	ui.Column().Grow(1).Background(colors.codeBG).Children(func() {
		ui.Row().FillWidth().PadX(16).PadY(10).Gap(10).Items(ui.Center).Background(statusColor.WithAlpha(0.08)).Shrink(0).Children(func() {
			ui.Text(w.tr(cf.SpecialReason)).Bold().FontSize(scaled(13)).Color(colors.ink)
			ui.Spacer()
			ui.Row().Height(22).PadX(8).Radius(5).Center().Background(statusColor.WithAlpha(0.16)).Children(func() {
				ui.Text(statusText).FontSize(scaled(11)).Bold().Color(statusColor)
			})
		})
		ui.Row().FillWidth().Height(1).Background(colors.rule.WithAlpha(0.75))

		// Side-by-side symmetric cards with real content preview and matching footer action bars.
		bothPresent := cf.Ours.Present && cf.Theirs.Present
		ui.Row().FillWidth().Grow(1).Pad(16).Gap(14).Items(ui.Stretch).Children(func() {
			oursAction := w.tr("保留左侧")
			oursSelected := cf.SpecialChoice == history.SpecialOurs
			oursDanger := false
			oursClick := func() {
				cf.SpecialChoice = history.SpecialOurs
				ui.CurrentFrame().RequestRelayout()
			}
			if !cf.Ours.Present {
				oursAction = w.tr("接受删除")
				oursSelected = cf.SpecialChoice == history.SpecialDelete
				oursDanger = true
				oursClick = func() {
					cf.SpecialChoice = history.SpecialDelete
					ui.CurrentFrame().RequestRelayout()
				}
			}
			c.stageCard(w, w.tr("左侧（阶段 2）")+" · "+cf.OursTitle, cf.Ours, oursTint, oursSelected, oursDanger, oursAction, oursClick, syntax, palette, face, fontSize, lineH)

			theirsAction := w.tr("保留右侧")
			theirsSelected := cf.SpecialChoice == history.SpecialTheirs
			theirsDanger := false
			theirsClick := func() {
				cf.SpecialChoice = history.SpecialTheirs
				ui.CurrentFrame().RequestRelayout()
			}
			if !cf.Theirs.Present {
				theirsAction = w.tr("接受删除")
				theirsSelected = cf.SpecialChoice == history.SpecialDelete
				theirsDanger = true
				theirsClick = func() {
					cf.SpecialChoice = history.SpecialDelete
					ui.CurrentFrame().RequestRelayout()
				}
			}
			c.stageCard(w, w.tr("右侧（阶段 3）")+" · "+cf.TheirsTitle, cf.Theirs, theirsTint, theirsSelected, theirsDanger, theirsAction, theirsClick, syntax, palette, face, fontSize, lineH)
		})

		// Show extra delete bar only when both sides exist (otherwise accept-delete sits directly on the deleted side's card).
		if bothPresent {
			ui.Row().FillWidth().Height(1).Background(colors.rule.WithAlpha(0.55))
			ui.Row().FillWidth().PadX(16).PadY(10).Gap(10).Items(ui.Center).Background(colors.panelBG).Shrink(0).Children(func() {
				if cf.SpecialChoice == history.SpecialDelete {
					ui.Text(w.tr("已接受删除")).FontSize(scaled(12)).Color(colors.red).Bold()
				} else {
					ui.Text(w.tr("也可直接接受删除该文件")).FontSize(scaled(12)).Muted()
				}
				ui.Spacer()
				btn := ui.Button(w.tr("接受删除")).Outline().Height(28).PadX(12).FontSize(scaled(12)).Color(colors.red)
				if cf.SpecialChoice == history.SpecialDelete {
					btn = btn.Background(colors.red.WithAlpha(0.14)).Border(1, colors.red.WithAlpha(0.75))
				}
				if btn.Clicked() {
					cf.SpecialChoice = history.SpecialDelete
					ui.CurrentFrame().RequestRelayout()
				}
			})
		}
	})
}

func (c *conflictView) stageCard(w *workspace, title string, stage history.ConflictStage, tint gfx.Color, selected, danger bool, actionLabel string, onSelect func(), syntax syntaxKind, palette syntaxPalette, face gfx.MonoFace, fontSize, lineH float32) {
	colors := paintColors()
	border := colors.rule.WithAlpha(0.85)
	if selected {
		if danger {
			border = colors.red.WithAlpha(0.85)
		} else {
			border = colors.mint.WithAlpha(0.85)
		}
	}
	headerBG := tint.WithAlpha(0.11)
	if selected {
		if danger {
			headerBG = colors.red.WithAlpha(0.12)
		} else {
			headerBG = colors.mint.WithAlpha(0.12)
		}
	}

	ui.Column().Width(0).Grow(1).Clip().Radius(10).Border(1, border).Background(colors.panelBG).Children(func() {
		// Card header
		ui.Row().FillWidth().Height(36).PadX(12).Gap(8).Items(ui.Center).Background(headerBG).Shrink(0).Children(func() {
			ui.Text(title).Bold().FontSize(scaled(12)).Color(colors.ink).Width(0).Grow(1).Ellipsis()
			if !stage.Present {
				ui.Row().Height(20).PadX(6).Radius(4).Center().Background(colors.red.WithAlpha(0.14)).Shrink(0).Children(func() {
					ui.Text(w.tr("已删除")).FontSize(scaled(10.5)).Color(colors.red)
				})
			} else if stage.Mode == "160000" {
				ui.Row().Height(20).PadX(6).Radius(4).Center().Background(tint.WithAlpha(0.16)).Shrink(0).Children(func() {
					ui.Text("Submodule").FontSize(scaled(10.5)).Color(tint)
				})
			} else if stage.Binary {
				ui.Row().Height(20).PadX(6).Radius(4).Center().Background(tint.WithAlpha(0.16)).Shrink(0).Children(func() {
					ui.Text(w.tr("二进制文件")).FontSize(scaled(10.5)).Color(tint)
				})
			} else {
				ui.Text(fmt.Sprintf("%d B", len(stage.Content))).FontSize(scaled(11)).Mono().Muted().Shrink(0)
			}
		})
		ui.Row().FillWidth().Height(1).Background(colors.rule.WithAlpha(0.65))

		// Card preview body
		if !stage.Present {
			ui.Column().FillWidth().Grow(1).MinHeight(120).Center().Pad(16).Gap(6).Background(colors.codeBG.WithAlpha(0.75)).Children(func() {
				ui.Text(w.tr("该侧已删除")).FontSize(scaled(13)).Color(colors.subtle).Bold()
			})
		} else if stage.Mode == "160000" {
			ui.Column().FillWidth().Grow(1).MinHeight(120).Center().Pad(16).Gap(6).Background(colors.codeBG).Children(func() {
				ui.Text(w.tr("子模块提交 ") + stage.OID[:min(8, len(stage.OID))]).Mono().FontSize(scaled(12.5)).Color(colors.ink)
			})
		} else if stage.Binary {
			ui.Column().FillWidth().Grow(1).MinHeight(120).Center().Pad(16).Gap(6).Background(colors.codeBG).Children(func() {
				ui.Text(w.tr("二进制文件")).FontSize(scaled(13)).Color(colors.subtle)
				ui.Text(fmt.Sprintf("%d B · %s", len(stage.Content), stage.OID[:min(8, len(stage.OID))])).Mono().FontSize(scaled(11.5)).Muted()
			})
		} else {
			lines := splitConflictLines(string(stage.Content))
			preview := w.scrollbars(ui.Scroll(), title).FillWidth().Grow(1).MinHeight(120).Background(colors.codeBG)
			preview.Children(func() {
				conflictCodePane(lines, 1, colors.codeBG, tint.WithAlpha(0.82), lineH, syntax, palette, colors, face, fontSize)
			})
		}

		// Symmetric card footer action bar
		ui.Row().FillWidth().Height(1).Background(colors.rule.WithAlpha(0.55))
		ui.Row().FillWidth().Height(44).PadX(12).Gap(8).Items(ui.Center).Background(colors.panelBG).Shrink(0).Children(func() {
			if selected {
				cColor := colors.mint
				if danger {
					cColor = colors.red
				}
				ui.Text("✓ " + actionLabel).FontSize(scaled(11.5)).Color(cColor).Bold()
			}
			ui.Spacer()
			btn := ui.Button(actionLabel).Outline().Height(26).PadX(12).FontSize(scaled(12))
			if danger {
				btn = btn.Color(colors.red)
				if selected {
					btn = btn.Background(colors.red.WithAlpha(0.14)).Border(1, colors.red.WithAlpha(0.75))
				}
			} else if selected {
				btn = btn.Primary()
			}
			if btn.Clicked() {
				onSelect()
			}
		})
	})
}

func (c *conflictView) footer(w *workspace, cf *history.ConflictFile) {
	colors := paintColors()
	remaining := cf.Remaining()
	ui.Column().FillWidth().Shrink(0).Children(func() {
		ui.Row().FillWidth().Height(1).Background(colors.rule.WithAlpha(0.75))
		ui.Row().FillWidth().Height(28).PadX(12).Gap(8).Items(ui.Center).Background(colors.panelBG).Children(func() {
			if remaining > 0 {
				ui.Text(fmt.Sprintf(w.tr("剩余 %d 处未解决冲突"), remaining)).FontSize(scaled(12)).Color(colors.amber).Bold()
			} else if cf.CanSave() {
				ui.Text(w.tr("全部冲突已解决，可保存并暂存")).FontSize(scaled(12)).Color(colors.mint).Bold()
			} else {
				ui.Text(w.tr("结果中仍包含冲突标记，请先清理")).FontSize(scaled(12)).Color(colors.red).Bold()
			}
			ui.Spacer()
			if c.showBase && cf.Base.Present {
				ui.Text(w.tr("共同祖先（阶段 1）：") + cf.Base.OID[:min(8, len(cf.Base.OID))]).FontSize(scaled(11)).Mono().Muted()
			}
		})
	})
}
