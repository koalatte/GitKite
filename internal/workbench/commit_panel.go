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
		if h.diff.key.id != "" {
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

func (p *commitPanel) pendingRow(w *workspace, h *historyPage, c columnWidths) {
	if p.state == nil || p.state.Count == 0 && !p.active {
		return
	}
	row := ui.Button(w.tr("待提交")).Ghost().FillWidth().Height(w.prefs.rowHeight()).Shrink(0).PadLeft(historyLeft).PadRight(11).Radius(0).Gap(8).Items(ui.Center).Background(paintColors().panelBG)
	if p.active {
		row.Background(paintColors().selectedBG)
	}
	row.Children(func() {
		if c.refs > 0 {
			ui.Text(w.tr("工作区")).Width(c.refs).Color(paintColors().mint).FontSize(scaled(12))
		}
		if c.graph > 0 {
			ui.Row().Width(c.graph).PadLeft(firstLaneX - 9).Children(func() { uiIcon(commitIcon, 18, paintColors().mint) })
		}
		ui.Text(fmt.Sprintf(w.tr("待提交 · %d 个文件"), p.state.Count)).FontSize(scaled(13)).Color(paintColors().secondary).Ellipsis()
		ui.Spacer()
		uiIcon(nextIcon, 14, paintColors().subtle)
	})
	if row.Clicked() {
		h.openCommit(w)
	}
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
			status := fileIcons[changeStatus(file)]
			if file.Status == "?" {
				status = changeIcon{"未跟踪", plusIcon, func() gfx.Color { return paintColors().mint }}
			}
			if file.Status == "U" {
				status = changeIcon{"冲突", documentIcon, func() gfx.Color { return paintColors().red }}
			}
			path := file.Path
			if file.OldPath != "" {
				path = file.OldPath + " → " + path
			}
			button := ui.Button(title + " " + file.Path).Ghost().Width(0).Grow(1).Pad(0).Height(26).Gap(6).Tooltip(w.tr(status.label) + " · " + path)
			button.Children(func() {
				uiIcon(status.icon, 14, status.color()).Shrink(0)
				ui.Text(path).Width(0).Grow(1).Ellipsis().FontSize(scaled(13)).Color(paintColors().ink)
				if file.Status == "?" || file.Status == "U" {
					ui.Text(w.tr(status.label)).FontSize(scaled(11)).Color(status.color())
				}
			})
			if button.Clicked() {
				h.openDiff(title, file)
				h.diff.key.work, h.diff.key.staged = state, staged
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
