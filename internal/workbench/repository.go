package workbench

import (
	"context"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func (w *workspace) startInit() {
	w.writing = true
	w.initialize = ui.NewEffectKeyed(func(ctx context.Context, dir string) (struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return struct{}{}, history.Init(ctx, dir)
	})
}

func (w *workspace) updateInit() {
	ui.Effect(w.initialize, w.current.path)
	if _, err, done := w.initialize.Take(); done {
		w.writing = false
		w.initialize = nil
		w.reload("")
		if err != nil {
			w.messages.Show(w.tr("初始化失败"), w.errorText(err), ui.ToastError)
		}
		ui.CurrentFrame().RequestRelayout()
	}
}

type cloneDialog struct {
	open                bool
	source, destination string
	err                 error
	run                 *ui.EffectState[struct{}, string]
	cancel              context.CancelFunc
}

func (w *workspace) startClone() {
	if !w.writing && w.choosing == nil && w.clone == nil {
		w.clone = &cloneDialog{open: true}
	}
}

func (w *workspace) cloneView() {
	d := w.clone
	if d == nil {
		return
	}
	if d.run != nil {
		ui.Effect(d.run, d.destination)
		if _, err, done := d.run.Take(); done {
			if d.cancel != nil {
				d.cancel()
			}
			w.writing = false
			d.run, d.cancel, d.err = nil, nil, err
			ui.CurrentFrame().RequestRelayout()
			if err == context.Canceled {
				d.err = nil
			}
			if err == nil {
				w.clone = nil
				w.open(d.destination)
				if w.problem != "" {
					w.reload("")
				}
				return
			}
		}
	}
	running := d.run != nil
	busy := running || w.choosing != nil
	ui.Modal(&d.open, w.tr("克隆仓库"), ui.ModalSpec{Width: 490, NoClose: busy}, func() {
		ui.Column().FillWidth().Gap(10).Children(func() {
			ui.Text(w.tr("仓库地址")).Bold().FontSize(scaled(13))
			ui.TextField(&d.source, w.tr("仓库地址"), w.tr("HTTPS、SSH 或本地仓库路径")).FillWidth().Disabled(busy)
			ui.Text(w.tr("目标目录")).Bold().FontSize(scaled(13))
			ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
				ui.TextField(&d.destination, w.tr("目标目录"), w.tr("新目录或已有空目录")).Width(0).Grow(1).Disabled(busy)
				if ui.Button(w.tr("浏览")).Icon(openIcon).Outline().Disabled(busy).Clicked() {
					w.choose()
				}
			})
			if running {
				ui.Row().Gap(8).Items(ui.Center).Children(func() { ui.Spinner(); ui.Text(w.tr("正在克隆仓库…")).Muted() })
			} else if d.err != nil {
				ui.Wrap(w.errorText(d.err)).Color(paintColors().amber).FontSize(scaled(13))
			}
		})
	}, func() {
		if ui.Button(w.tr("取消")).Outline().Disabled(w.choosing != nil || running && d.cancel == nil).Clicked() {
			if running {
				d.cancel()
				d.cancel = nil
			} else {
				d.open = false
			}
		}
		source := strings.TrimSpace(d.source)
		if ui.Button(w.tr("克隆")).Primary().Disabled(busy || source == "" || strings.TrimSpace(d.destination) == "").Clicked() {
			ctx, cancel := context.WithCancel(context.Background())
			d.cancel = cancel
			d.run = ui.NewEffectKeyed(func(effect context.Context, destination string) (struct{}, error) {
				stop := context.AfterFunc(effect, cancel)
				defer stop()
				return struct{}{}, history.Clone(ctx, source, destination)
			})
			w.writing = true
			ui.CurrentFrame().RequestRelayout()
		}
	})
	if d.run != nil {
		d.open = true
	} else if !d.open {
		w.clone = nil
	}
}
