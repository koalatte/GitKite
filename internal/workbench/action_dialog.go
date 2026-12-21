package workbench

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type actionDialog struct {
	open, loading, running bool
	background             bool
	parents                []string
	lastMainline           int
	draft                  history.Action
	preview                history.Preview
	err                    error
	read                   *ui.EffectState[history.Preview, history.Action]
	write                  *ui.EffectState[actionResult, actionRequest]
}

type actionRequest struct {
	preview history.Preview
	current request
}

type actionResult struct {
	head    string
	commits []history.Commit
	nav     navigationData
}

func executeAction(ctx context.Context, key actionRequest) (actionResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	p := key.preview
	var err error
	if p.StashBeforeSwitch {
		err = p.StashAndSwitch(ctx)
	} else {
		err = p.Execute(ctx)
	}
	var result actionResult
	if strings.HasPrefix(p.Kind, "Pick") {
		result.head, _ = history.ResolveHead(ctx, p.Repo)
	}
	if err == nil && (p.Kind == "Pull" || p.Kind == "Switch") {
		// Retain the current frame until the new graph and refs can be shown together.
		read, stop := context.WithTimeout(ctx, 15*time.Second)
		defer stop()
		if commits, readErr := key.current.order.ReadSummaries(read, p.Repo); readErr == nil {
			nav, navErr := readNavigation(read, key.current)
			if navErr == nil && nav.headErr == nil && nav.refsErr == nil && read.Err() == nil {
				result.nav, result.commits = nav, commits
			}
		}
	}
	return result, err
}

func newActionDialog() actionDialog {
	return actionDialog{
		read: ui.NewEffectKeyed(func(ctx context.Context, a history.Action) (history.Preview, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return a.Preview(ctx)
		}),
		write: ui.NewEffectKeyed(executeAction),
	}
}

func (d *actionDialog) start(kind, repo, id string) {
	d.background = false
	d.parents = nil
	d.lastMainline = 0
	d.draft = history.Action{Repo: repo, Selected: id, Kind: kind}
	d.open, d.loading = true, kind != "Branch"
	d.preview, d.err = history.Preview{}, nil
}

func (d *actionDialog) direct(w *workspace) {
	d.draft.ExpectedBranch = w.nav.data.checkout.Branch
	d.draft.ExpectedHead = w.nav.headID(nil)
	if d.draft.ExpectedHead == "" {
		d.open, d.loading = false, false
		w.messages.Show(w.tr("正在读取当前分支，请稍后重试"), "", ui.ToastInfo)
		return
	}
	d.background, w.writing = true, true
	ui.CurrentFrame().RequestRelayout()
}

func (d *actionDialog) view(w *workspace, h *historyPage) {
	switching := d.draft.Kind == "Switch"
	action := actions[d.draft.Kind]
	title, confirm := w.tr(action.hint), w.tr("确认")+w.tr(action.label)
	if switching {
		title, confirm = w.tr("切换分支"), w.tr("确认切换")
	} else if d.draft.Kind == "Branch" {
		confirm = w.tr("确认创建")
	}
	if d.open && d.loading {
		ui.Effect(d.read, d.draft)
		if preview, err, ok := d.read.Take(); ok {
			d.loading, d.err = false, err
			ui.CurrentFrame().RequestRelayout()
			if err == nil || preview.StashBeforeSwitch {
				d.preview = preview
			}
			if d.background {
				if err == nil {
					d.running = true
				} else {
					d.background, w.writing = false, false
					if !switching {
						d.open = false
						if errors.Is(err, history.ErrUpToDate) {
							w.messages.Show(w.errorText(err), "", ui.ToastInfo)
						} else {
							w.messages.Show(w.tr("拉取失败"), w.errorText(err), ui.ToastError)
						}
					}
				}
			}
		}
	}
	if d.running {
		d.open = true
		ui.Effect(d.write, actionRequest{d.preview, w.current})
		if result, err, ok := d.write.Take(); ok {
			d.running, d.background = false, false
			w.writing = false
			if errors.Is(err, history.ErrChanged) && d.draft.Kind != "Pull" {
				d.preview = history.Preview{}
				d.err = err
			} else {
				d.open = false
				id := h.selected().ID
				if errors.Is(err, history.ErrPickPaused) {
					w.commit.active = true
					w.hideDetail = false
					w.messages.Show(w.errorText(err), "", ui.ToastInfo)
				} else if err != nil {
					w.messages.Show(w.tr("请核对操作结果"), w.errorText(err), ui.ToastError)
				} else if switching {
					id = d.preview.Target
					var note string
					if d.preview.StashBeforeSwitch {
						note = w.tr("变更已贮藏，可通过“弹出”恢复")
					}
					w.messages.Show(w.tr("已切换到 ")+d.preview.Name, note, ui.ToastSuccess)
				} else if d.draft.Kind == "Branch" {
					w.messages.Show(w.tr("已创建分支 ")+d.preview.Name, "", ui.ToastSuccess)
				} else {
					w.messages.Show(w.tr(action.label)+w.tr("已完成"), "", ui.ToastSuccess)
				}
				if strings.HasPrefix(d.draft.Kind, "Pick") {
					id = result.head
					if err == nil {
						w.commit.active = false
					}
				} else if d.draft.Kind == "Pull" && err == nil {
					id = d.preview.Target
				} else if d.draft.Kind == "Pop" {
					id = ""
				}
				// Effect completion can arrive without a pointer event to run ui.After.
				w.reload(id)
				if len(result.commits) > 0 {
					w.loading = false
					w.setHistory(result.commits)
					w.nav.setData(result.nav)
				}
				ui.CurrentFrame().RequestRelayout()
				return
			}
		}
	}
	if d.background || !d.open {
		return
	}
	if d.preview.StashBeforeSwitch {
		confirm = w.tr("贮藏并切换")
	}
	ui.Modal(&d.open, title, ui.ModalSpec{Width: 480, NoClose: d.running}, func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Text(d.draft.Repo).Muted().FontSize(scaled(12)).Ellipsis()
			if len(d.parents) > 1 {
				d.mainline(w)
			}
			if d.draft.Kind == "Branch" || d.draft.Upstream != "" {
				label := w.tr("新分支名")
				if d.draft.Upstream != "" {
					label = w.tr("本地分支名")
					ui.Text(w.tr("远端分支  ") + d.draft.Upstream).Ellipsis().OverflowTooltip(d.draft.Upstream).FontSize(scaled(13))
				}
				before := d.draft.Name
				ui.TextField(&d.draft.Name, label, w.tr("输入")+label).FillWidth().Disabled(d.running || d.loading)
				if before != d.draft.Name || d.preview.Head != "" && d.preview.Name != d.draft.Name {
					d.preview = history.Preview{}
					d.err = nil
				}
			}
			switch {
			case d.running:
				ui.Text(w.tr("正在执行 ") + title + "…")
			case d.loading:
				ui.Text(w.tr("正在核对仓库状态…"))
			case d.err != nil:
				w.scrollbars(ui.Scroll(), w.tr("操作错误")).MaxHeight(180).Children(func() { ui.Wrap(w.errorText(d.err)).Color(paintColors().amber).PadRight(12) })
				if d.preview.StashBeforeSwitch {
					ui.Wrap(w.tr("将暂存、未暂存和未跟踪文件一起贮藏，保留贮藏记录。切换到 ") + d.preview.Name).FontSize(scaled(13))
				}
			case d.preview.Head != "":
				ui.Text("HEAD  " + d.preview.Branch + "  " + shortID(d.preview.Head)).Color(paintColors().mint).FontSize(scaled(13))
				w.scrollbars(ui.Scroll(), w.tr("操作预览")).MaxHeight(210).Children(func() { ui.Wrap(d.preview.Describe(w.tr)).FontSize(scaled(13)).PadRight(12) })
			}
		})
	}, func() {
		if d.running {
			return
		}
		if ui.Button(w.tr("取消")).Outline().Clicked() {
			d.open = false
		}
		if d.preview.Head == "" {
			if ui.Button(w.tr("预览")).Primary().Disabled(d.loading || len(d.parents) > 1 && d.draft.Mainline == 0).Clicked() {
				d.loading = true
				d.err = nil
			}
		} else if ui.Button(confirm).Primary().Clicked() {
			d.running = true
			w.writing = true
		}
	})
}
