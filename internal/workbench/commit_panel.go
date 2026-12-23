package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

var commitIcon = glyph(gfx.MoveTo(2, 12), gfx.LineTo(7, 12), gfx.MoveTo(17, 12), gfx.LineTo(22, 12), gfx.MoveTo(17, 12), gfx.CubicTo(17, 18.67, 7, 18.67, 7, 12), gfx.CubicTo(7, 5.33, 17, 5.33, 17, 12))

type statusRequest struct {
	repo    string
	attempt int
	full    bool
}

type commitPanel struct {
	active, confirm                      bool
	message                              string
	amend                                bool
	amendHead, amendBranch, amendMessage string
	empty                                *historyPage
	state                                *history.Worktree
	err                                  error
	attempt                              int
	read                                 *ui.EffectState[*history.Worktree, statusRequest]
	write                                *ui.EffectState[*history.Worktree, history.WorktreeEdit]
	edit                                 history.WorktreeEdit
	staged, unstaged                     ui.ListState
}

func newCommitPanel() commitPanel {
	return commitPanel{
		read: ui.NewEffectKeyed(func(ctx context.Context, key statusRequest) (*history.Worktree, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			if key.full {
				return history.ReadWorktree(ctx, key.repo)
			}
			return history.ReadStatus(ctx, key.repo)
		}),
		write: ui.NewEffectKeyed(func(ctx context.Context, edit history.WorktreeEdit) (*history.Worktree, error) {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			return edit.Execute(ctx)
		}),
	}
}

func (p *commitPanel) reset() {
	p.state, p.err = nil, nil
	p.confirm = false
	p.attempt++
	p.staged, p.unstaged = ui.ListState{}, ui.ListState{}
}

func (h *historyPage) openCommit(w *workspace) {
	h.endComparison()
	h.paging.stopJump()
	h.search.awaitFirst = false
	w.commit.reset()
	w.commit.active = true
	w.hideDetail = false
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) emptyView(w *workspace) {
	if h.released {
		return
	}
	h.bounds = ui.PageBounds()
	w.commit.update(w, h)
	if h.released {
		return
	}
	if !w.writing && !w.commit.confirm && ui.Shortcut(0, "escape") {
		if h.conflict.active() {
			h.closeConflict()
		} else if h.diff.key.id != "" {
			h.closeDiff()
		} else {
			w.commit.active = false
			ui.CurrentFrame().RequestRelayout()
		}
	}
	h.content(w, h.bounds.Width, h.bounds.Width < 840)
}

func (p *commitPanel) update(w *workspace, h *historyPage) {
	if p.edit.Preview != nil {
		ui.Effect(p.write, p.edit)
		if state, err, done := p.write.Take(); done {
			committed := p.edit.Message != "" && err == nil
			amended := p.edit.Amend
			w.writing = false
			p.edit = history.WorktreeEdit{}
			p.state, p.err = state, err
			h.closeDiff()
			if committed {
				p.active = false
				if amended {
					p.amend = false
					p.amendHead, p.amendBranch, p.amendMessage = "", "", ""
					w.messages.Show(w.tr("已修改上次提交"), shortID(state.Head), ui.ToastSuccess)
				} else {
					p.message = ""
					w.messages.Show(w.tr("已提交到 ")+state.Branch, shortID(state.Head), ui.ToastSuccess)
				}
				w.reload(state.Head)
				ui.CurrentFrame().RequestRelayout()
				return
			}
			ui.CurrentFrame().RequestRelayout()
		}
	} else if p.state == nil && p.err == nil && (p.active || w.current.sequence > 0) {
		ui.Effect(p.read, statusRequest{h.repo, p.attempt, p.active})
		if state, err, done := p.read.Take(); done {
			p.state, p.err = state, err
		}
	}
	running := p.edit.Preview != nil
	ui.Modal(&running, w.tr("正在更新工作区"), ui.ModalSpec{Width: 340, NoClose: true}, func() { ui.Spinner() }, nil)
	if p.confirm && p.state != nil {
		p.preview(w)
	}
}

func drawDashedBorder(dc *ui.DrawContext, r gfx.Rect, color gfx.Color) {
	const dash, gap = float32(4), float32(3)
	step := dash + gap
	for x := r.X + 4; x < r.Right()-4; x += step {
		w := min(dash, r.Right()-4-x)
		dc.Canvas.Fill(gfx.Rect{X: x, Y: r.Y, Width: w, Height: 1}, color)
		dc.Canvas.Fill(gfx.Rect{X: x, Y: r.Bottom() - 1, Width: w, Height: 1}, color)
	}
	for y := r.Y + 4; y < r.Bottom()-4; y += step {
		h := min(dash, r.Bottom()-4-y)
		dc.Canvas.Fill(gfx.Rect{X: r.X, Y: y, Width: 1, Height: h}, color)
		dc.Canvas.Fill(gfx.Rect{X: r.Right() - 1, Y: y, Width: 1, Height: h}, color)
	}
}

func (p *commitPanel) conflictCount() int {
	if p.state == nil {
		return 0
	}
	n := 0
	for _, f := range p.state.Unstaged {
		if f.Status == "U" {
			n++
		}
	}
	return n
}

func (p *commitPanel) pendingRow(w *workspace, h *historyPage, c columnWidths) {
	if p.state == nil || p.state.Count == 0 && !p.active {
		return
	}
	colors := paintColors()
	conflicts := p.conflictCount()
	accent := colors.blue
	bg := accent.WithAlpha(0.08)
	borderColor := accent.WithAlpha(0.45)
	if conflicts > 0 {
		accent = colors.red
		bg = accent.WithAlpha(0.10)
		borderColor = accent.WithAlpha(0.55)
	}
	if p.active {
		bg = colors.selectedBG
		borderColor = accent.WithAlpha(0.75)
	}
	ui.Row().FillWidth().Shrink(0).PadX(8).PadY(4).Children(func() {
		row := ui.Button(w.tr("待提交")).Ghost().FillWidth().Height(max(32, w.prefs.rowHeight()+2)).Shrink(0).
			PadLeft(max(2, historyLeft-8)).PadRight(10).Radius(8).Gap(8).Items(ui.Center).
			Background(bg).Draw(func(dc *ui.DrawContext) {
			drawDashedBorder(dc, dc.Rect, borderColor)
		})
		row.Children(func() {
			if c.refs > 0 {
				ui.Text(w.tr("工作区")).Width(c.refs).Color(accent).Bold().FontSize(scaled(12))
			}
			if c.graph > 0 {
				ui.Row().Width(c.graph).Height(22).PadLeft(firstLaneX - 9).Items(ui.Center).Children(func() {
					ui.Row().Size(16, 16).Draw(func(dc *ui.DrawContext) {
						center := dc.Rect.Centered(12, 12)
						dc.Canvas.Rounded(center, 6, accent.WithAlpha(0.28))
						dc.Canvas.Rounded(center.Inset(gfx.All(2)), 4, colors.canvasBG)
						dc.Canvas.Fill(gfx.Rect{X: center.X + 5, Y: center.Y - 1, Width: 2, Height: 3}, colors.canvasBG)
						dc.Canvas.Fill(gfx.Rect{X: center.X + 5, Y: center.Bottom() - 2, Width: 2, Height: 3}, colors.canvasBG)
						dc.Canvas.Fill(gfx.Rect{X: center.X - 1, Y: center.Y + 5, Width: 3, Height: 2}, colors.canvasBG)
						dc.Canvas.Fill(gfx.Rect{X: center.Right() - 2, Y: center.Y + 5, Width: 3, Height: 2}, colors.canvasBG)
					})
				})
			}
			if conflicts > 0 {
				uiIcon(conflictIcon, 14, accent).Shrink(0)
				message := fmt.Sprintf(w.tr("存在冲突 · %d 个文件"), conflicts)
				if p.state.Count > conflicts {
					message = fmt.Sprintf(w.tr("待提交 · %d 个文件（含 %d 处冲突）"), p.state.Count, conflicts)
				}
				ui.Text(message).FontSize(scaled(12.5)).Bold().Color(accent).Ellipsis()
				ui.Spacer()
				ui.Text(w.tr("解决冲突 →")).FontSize(scaled(11)).Mono().Color(accent).Shrink(0)
			} else {
				ui.Text(fmt.Sprintf(w.tr("待提交 · %d 个文件"), p.state.Count)).FontSize(scaled(12.5)).Color(accent).Ellipsis()
				ui.Spacer()
				ui.Text(w.tr("进入提交 →")).FontSize(scaled(11)).Mono().Color(accent).Shrink(0)
			}
		})
		if row.Clicked() {
			h.openCommit(w)
		}
	})
}

func (p *commitPanel) start(w *workspace, edit history.WorktreeEdit) {
	edit.Preview = p.state
	p.edit = edit
	p.confirm = false
	w.writing = true
	ui.CurrentFrame().RequestRelayout()
}

func (p *commitPanel) view(w *workspace, h *historyPage, stacked bool) {
	state := p.state
	heading().PadX(8).Gap(4).Children(func() {
		title := w.tr("工作区")
		if state != nil {
			title = fmt.Sprintf(w.tr("工作区 · %d 个文件   %s"), state.Count, state.Branch)
			if state.Ahead != "" {
				title += "  ↑" + state.Ahead
			}
		}
		ui.Text(title).Bold().FontSize(scaled(13)).Width(0).Grow(1).Ellipsis().OverflowTooltip(title)
		if tool(w.tr("刷新工作区"), refreshIcon, true).Size(26, 26).Clicked() {
			h.openCommit(w)
			state = nil
		}
		if tool(w.tr("关闭提交面板"), closeIcon, true).Size(26, 26).Clicked() {
			h.closeDiff()
			p.active = false
			ui.CurrentFrame().RequestRelayout()
		}
	})
	if p.err != nil || state != nil && state.Blocked != "" {
		w.scrollbars(ui.Scroll(), w.tr("工作区错误")).MaxHeight(45).Children(func() {
			if p.err != nil {
				ui.Wrap(w.errorText(p.err)).FontSize(scaled(12)).PadX(12).PadY(4).Color(paintColors().red)
			}
			if state != nil && state.Blocked != "" {
				ui.Wrap(w.tr(state.Blocked)).Color(paintColors().amber).FontSize(scaled(12)).Pad(8)
			}
		})
	}
	if state == nil {
		if p.err == nil {
			ui.Text(w.tr("正在读取工作区…")).Muted().Pad(12)
		}
		return
	}
	p.group(w, h, state, false)
	ui.Divider()
	p.group(w, h, state, true)
	ui.Divider()
	canAmend := state.Head != "" && state.Blocked == "" && state.Pick == ""
	if canAmend || p.amend {
		ui.Row().FillWidth().PadX(10).PadTop(6).Items(ui.Center).Gap(6).Shrink(0).Children(func() {
			if ui.Checkbox(&p.amend, w.tr("Amend（修改上次提交）")).FontSize(scaled(12)).Disabled(w.writing).Changed() {
				if p.amend && (p.amendHead != state.Head || p.amendBranch != state.Branch) {
					p.amendHead, p.amendBranch, p.amendMessage = state.Head, state.Branch, state.HeadMessage
				}
				ui.CurrentFrame().RequestRelayout()
			}
			if p.amend && (p.amendHead != state.Head || p.amendBranch != state.Branch) {
				ui.Text(w.tr("HEAD 已变更，请重新勾选")).Color(paintColors().amber).FontSize(scaled(11)).Ellipsis()
			}
		})
	}
	form := ui.Column
	if stacked {
		form = ui.Row
	}
	form().FillWidth().Items(ui.Center).Gap(6).Pad(9).Shrink(0).Children(func() {
		draft, label := &p.message, "预览提交"
		ready := len(state.Staged) > 0
		if p.amend {
			draft, label = &p.amendMessage, "预览修改"
			ready = canAmend && p.amendHead == state.Head && p.amendBranch == state.Branch
		}
		ui.Key(label)
		message := ui.TextArea(draft, w.tr("提交说明"), w.tr("提交说明（首行摘要，空行后填写正文）")).FontSize(scaled(13))
		disabled := w.writing || state.Blocked != "" || state.Pick != "" || !ready || strings.TrimSpace(*draft) == ""
		submit := ui.Button(w.tr(label)).Primary().Icon(commitIcon).Height(32).Disabled(disabled)
		if stacked {
			message.Width(0).Grow(1).Height(52)
			submit.Width(140)
		} else {
			message.FillWidth().Height(min(120, max(64, h.bounds.Height-490)))
			submit.FillWidth()
		}
		if submit.Clicked() {
			p.confirm = true
			ui.CurrentFrame().RequestRelayout()
		}
	})
}

func (p *commitPanel) group(w *workspace, h *historyPage, state *history.Worktree, staged bool) {
	files, list, title, action, all := state.Unstaged, &p.unstaged, w.tr("未暂存"), w.tr("暂存"), w.tr("全部暂存")
	icon := plusIcon
	if staged {
		files, list, title, action, all = state.Staged, &p.staged, w.tr("已暂存"), w.tr("取消暂存"), w.tr("全部取消暂存")
		icon = fileIcons["D"].icon
	}
	blocked := w.writing || state.Blocked != ""
	ui.Key(title)
	ui.Column().Height(0).Grow(1).Children(func() {
		ui.Row().Height(29).Shrink(0).Items(ui.Center).PadX(10).Children(func() {
			ui.Text(fmt.Sprintf("%s (%d)", title, len(files))).FontSize(scaled(12)).Color(paintColors().secondary).Bold()
			ui.Spacer()
			if ui.Button(all).Ghost().PadX(6).FontSize(scaled(12)).Height(24).Color(paintColors().blue).Disabled(blocked || len(files) == 0).Clicked() {
				p.start(w, history.WorktreeEdit{Unstage: staged})
			}
		})
		area := ui.List(list, len(files), func(row ui.ListRow) {
			file := files[row.Index]
			row.Element.Height(w.prefs.rowHeight()).Items(ui.Center).PadLeft(10).PadRight(12).Gap(4)
			if h.diff.key.id != "" && h.diff.key.work == state && h.diff.key.staged == staged && h.diff.key.file.Path == file.Path {
				row.Element.Background(paintColors().selectedBG)
			}
			badgeKey := changeStatus(file)
			status := fileIcons[badgeKey]
			if file.Status == "?" {
				badgeKey = "A"
				status = changeIcon{"未跟踪", plusIcon, func() gfx.Color { return paintColors().mint }}
			}
			if file.Status == "U" {
				badgeKey = "U"
				status = changeIcon{"冲突", documentIcon, func() gfx.Color { return paintColors().red }}
			}
			path := file.Path
			if file.OldPath != "" {
				path = file.OldPath + " → " + path
			}
			button := ui.Button(title + " " + file.Path).Ghost().Radius(7).Width(0).Grow(1).PadX(4).Height(26).Gap(7).Tooltip(w.tr(status.label) + " · " + path)
			button.Children(func() {
				drawStatusBadge(badgeKey, status.color())
				ui.Text(path).Width(0).Grow(1).Ellipsis().FontSize(scaled(13)).Color(paintColors().ink)
				if file.Status == "?" || file.Status == "U" {
					ui.Row().Height(18).PadX(5).Radius(5).Center().Background(status.color().WithAlpha(0.14)).Shrink(0).Children(func() {
						ui.Text(w.tr(status.label)).FontSize(scaled(10.5)).Color(status.color())
					})
				}
			})
			if button.Clicked() {
				if file.Status == "U" {
					h.openConflict(w, file.Path)
				} else {
					h.closeConflict()
					h.openDiff(title, file)
					h.diff.key.work, h.diff.key.staged = state, staged
				}
			}
			if tool(action+" "+file.Path, icon, true).Size(24, 24).Color(paintColors().blue).Disabled(blocked).Clicked() {
				p.start(w, history.WorktreeEdit{File: file, Unstage: staged})
			}
		}).Label(title + w.tr("文件")).Grow(1)
		w.scrollbars(area, title+w.tr("文件"))
	})
}

func (p *commitPanel) preview(w *workspace) {
	state := p.state
	message := strings.TrimSpace(p.message)
	title, confirm := "核对提交", "确认提交"
	if p.amend {
		message = strings.TrimSpace(p.amendMessage)
		title, confirm = "修改上次提交", "确认修改"
	}
	ui.Modal(&p.confirm, w.tr(title), ui.ModalSpec{Width: 460}, func() {
		ui.Column().FillWidth().Gap(8).Children(func() {
			from := shortID(state.Head)
			if from == "" {
				from = w.tr("首次提交")
			}
			ui.Text(fmt.Sprintf(w.tr("%s · %s · 已暂存 %d 个文件"), state.Branch, from, len(state.Staged))).Color(paintColors().mint).FontSize(scaled(13)).Ellipsis()
			if p.amend {
				ui.Wrap(w.tr("将替换当前分支的上次提交，提交 ID 可能改变。")).FontSize(scaled(13)).Color(paintColors().amber)
			}
			w.scrollbars(ui.Scroll(), w.tr("提交预览")).MaxHeight(min(360, ui.PageBounds().Height-220)).Children(func() {
				ui.Column().FillWidth().PadRight(12).Gap(6).Children(func() {
					ui.Wrap(message).FontSize(scaled(14))
					ui.Divider()
					for _, file := range state.Staged {
						path := file.Path
						if file.OldPath != "" {
							path = file.OldPath + " → " + path
						}
						ui.Wrap(file.Status + "  " + path).FontSize(scaled(13)).Color(paintColors().secondary)
					}
				})
			})
		})
	}, func() {
		if ui.Button(w.tr("取消")).Outline().Clicked() {
			p.confirm = false
		}
		if ui.Button(w.tr(confirm)).Primary().Clicked() {
			p.start(w, history.WorktreeEdit{Message: message, Amend: p.amend})
		}
	})
}
