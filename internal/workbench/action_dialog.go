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
				if err != nil {
					w.messages.Show("请核对操作结果", err.Error(), ui.ToastError)
				} else {
					w.messages.Show(d.draft.Kind+" 已完成", "", ui.ToastSuccess)
				}
				id := h.selected().ID
				if d.draft.Kind == "Pull" || d.draft.Kind == "Pop" {
					id = ""
				}
				ui.After(func() { w.reload(id) })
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
	ui.Modal(&d.open, actions[d.draft.Kind].hint, ui.ModalSpec{Width: 480, NoClose: d.running}, func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Text(d.draft.Repo).Muted().FontSize(12).Ellipsis()
			if d.draft.Kind == "Branch" {
				ui.TextField(&d.draft.Name, "新分支名", "输入新分支名").FillWidth().Disabled(d.running || d.loading)
				if d.preview.Name != d.draft.Name {
					d.preview = history.Preview{}
				}
			}
			switch {
			case d.running:
				ui.Text("正在执行 " + d.draft.Kind + "…")
			case d.loading:
				ui.Text("正在核对仓库状态…")
			case d.err != nil:
				ui.Wrap(d.err.Error()).Color(amber)
			case d.preview.Head != "":
				ui.Text("HEAD  " + d.preview.Branch + "  " + shortID(d.preview.Head)).Color(mint).FontSize(13)
				scrollbars(ui.Scroll(), "操作预览").MaxHeight(210).Children(func() { ui.Wrap(d.preview.Summary).FontSize(13).PadRight(12) })
			}
		})
	}, func() {
		if d.running {
			return
		}
		if ui.Button("取消").Outline().Clicked() {
			d.open = false
		}
		if d.preview.Head == "" {
			if ui.Button("预览").Primary().Disabled(d.loading).Clicked() {
				d.loading = true
				d.err = nil
			}
		} else if ui.Button("确认 " + d.draft.Kind).Primary().Clicked() {
			d.running = true
			w.writing = true
		}
	})
}
