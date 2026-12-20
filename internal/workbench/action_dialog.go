package workbench

import (
	"context"
	"errors"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type actionDialog struct {
	open, loading, running bool
	draft                  history.Action
	preview                history.Preview
	err                    error
	read                   *ui.EffectState[history.Preview, history.Action]
	write                  *ui.EffectState[struct{}, history.Preview]
}

func newActionDialog() actionDialog {
	return actionDialog{
		read: ui.NewEffectKeyed(func(ctx context.Context, a history.Action) (history.Preview, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return a.Preview(ctx)
		}),
		write: ui.NewEffectKeyed(func(ctx context.Context, p history.Preview) (struct{}, error) {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			return struct{}{}, p.Execute(ctx)
		}),
	}
}

func (d *actionDialog) start(kind, repo, id string) {
	d.draft = history.Action{Repo: repo, Selected: id, Kind: kind}
	d.open, d.loading = true, kind != "Branch"
	d.preview, d.err = history.Preview{}, nil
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
	if d.running {
		d.open = true
		ui.Effect(d.write, d.preview)
		if _, err, ok := d.write.Take(); ok {
			d.running = false
			w.writing = false
			if errors.Is(err, history.ErrChanged) {
				d.preview = history.Preview{}
				d.err = err
			} else {
				d.open = false
				id := h.selected().ID
				if err != nil {
					w.messages.Show(w.tr("请核对操作结果"), w.errorText(err), ui.ToastError)
				} else if switching {
					id = d.preview.Target
					w.messages.Show(w.tr("已切换到 ")+d.preview.Name, "", ui.ToastSuccess)
				} else if d.draft.Kind == "Branch" {
					w.messages.Show(w.tr("已创建分支 ")+d.preview.Name, "", ui.ToastSuccess)
				} else {
					w.messages.Show(w.tr(action.label)+w.tr("已完成"), "", ui.ToastSuccess)
				}
				if d.draft.Kind == "Pull" || d.draft.Kind == "Pop" {
					id = ""
				}
				// Effect completion can arrive without a pointer event to run ui.After.
				w.reload(id)
				ui.CurrentFrame().RequestRelayout()
				return
			}
		}
	}
	if d.open && d.loading {
		ui.Effect(d.read, d.draft)
		if preview, err, ok := d.read.Take(); ok {
			d.loading, d.err = false, err
			if err == nil {
				d.preview = preview
			}
		}
	}
	ui.Modal(&d.open, title, ui.ModalSpec{Width: 480, NoClose: d.running}, func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Text(d.draft.Repo).Muted().FontSize(scaled(12)).Ellipsis()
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
			if ui.Button(w.tr("预览")).Primary().Disabled(d.loading).Clicked() {
				d.loading = true
				d.err = nil
			}
		} else if ui.Button(confirm).Primary().Clicked() {
			d.running = true
			w.writing = true
		}
	})
}
