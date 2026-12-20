package workbench

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type historyPaging struct {
	total                   int
	count                   *ui.EffectState[int, request]
	more, nearEnd, paused   bool
	target, from, reference string
	job                     *pageJob
	err                     error
}

func countHistory(ctx context.Context, key request) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return history.Count(ctx, key.path)
}

func formatCount(n int) string {
	digits := strconv.Itoa(n)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "," + digits[i:]
	}
	return digits
}

func (p *historyPaging) progress(w *workspace, shown int) string {
	total := w.tr("总数暂不可用")
	switch {
	case !p.more:
		total = fmt.Sprintf(w.tr("共 %s 条提交"), formatCount(shown))
	case p.count != nil:
		total = w.tr("正在统计提交…")
	case p.total >= shown:
		total = fmt.Sprintf(w.tr("共 %s 条提交"), formatCount(p.total))
	}
	return total + fmt.Sprintf(w.tr(" · 已展示 %s 条"), formatCount(shown))
}

// Each run owns its delivery channel. Removing its effect on tab switch,
// cancellation or refresh also releases a Git process waiting on the UI.
type pageJob struct {
	load       *ui.EffectState[struct{}, int]
	batches    chan []history.Commit
	resume     chan struct{}
	activation int
}

func (h *historyPage) startPages(w *workspace) {
	p := &h.paging
	p.paused, p.err = false, nil
	key, offset, last := w.current, len(h.commits), h.commits[len(h.commits)-1].ID
	wake := ui.CurrentPage().GetInvalidator()
	job := &pageJob{activation: w.activation, batches: make(chan []history.Commit, 1), resume: make(chan struct{}, 1)}
	job.load = ui.NewEffect[struct{}, int](func(ctx context.Context) (struct{}, error) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		err := key.order.Continue(ctx, key.path, offset, last, func(batch []history.Commit) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case job.batches <- batch:
			}
			if wake != nil {
				wake.Invalidate()
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-job.resume:
				return nil
			}
		})
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return struct{}{}, err
	})
	p.job = job
	ui.CurrentFrame().RequestRelayout()
}

func (p *historyPaging) stopJump() {
	if p.target != "" {
		p.job = nil
		p.target, p.from, p.reference = "", "", ""
	}
}

func (h *historyPage) updatePaging(w *workspace) {
	p := &h.paging
	if p.more && p.count != nil {
		ui.Effect(p.count, w.current)
		if total, err, ready := p.count.Take(); ready {
			p.count = nil
			if err == nil {
				p.total = total
			}
		}
	}
	if p.job == nil && p.total == len(h.commits) && p.total > 0 {
		p.more = false
	}
	if p.target != "" && h.selected().ID != p.from {
		p.stopJump()
	}
	job := p.job
	if job == nil {
		return
	}
	if job.activation != w.activation {
		p.job = nil
		return
	}
	ui.Effect(job.load, w.activation)
	if _, err, done := job.load.Take(); done {
		p.job = nil
		p.err = err
		if err == nil {
			p.more = false
		} else {
			message := w.tr("读取历史失败，可在状态栏重试")
			if errors.Is(err, history.ErrHistoryChanged) {
				message = w.errorText(err)
			}
			w.messages.Show(message, "", ui.ToastError)
		}
		ui.CurrentFrame().RequestRelayout()
		return
	}
	select {
	case batch := <-job.batches:
		for _, c := range batch {
			if _, exists := h.positions[c.ID]; exists {
				p.job = nil
				p.err = history.ErrHistoryChanged
				w.messages.Show(w.errorText(p.err), "", ui.ToastError)
				return
			}
		}
		h.appendCommits(batch, &w.avatars)
		_, found := h.positions[p.target]
		if len(batch) == history.PageSize && (found || p.target == "" && !h.search.scanning) {
			p.job = nil
		} else {
			job.resume <- struct{}{}
		}
		ui.CurrentFrame().RequestRelayout()
	default:
	}
}

// Viva clamps Select to the last declared list length. Resolve jumps only
// after declaring the list with its new rows.
func (h *historyPage) finishJump(w *workspace) {
	p := &h.paging
	if p.target == "" {
		return
	}
	if _, ok := h.positions[p.target]; ok {
		// A short last page still needs Git's exit status to confirm EOF.
		if p.job != nil {
			return
		}
		ref := p.reference
		h.locate(p.target, w)
		w.nav.browsing = ref
	} else if !p.more {
		p.stopJump()
		w.messages.Show(w.tr("历史中找不到目标提交，请刷新仓库"), "", ui.ToastInfo)
	}
}

func (h *historyPage) pageControls(w *workspace) {
	p := &h.paging
	if !p.more {
		return
	}
	if !h.search.open && h.search.scanning {
		h.search.scanning = false
		h.search.last = ""
		if p.target == "" {
			p.job = nil
		}
	}
	if p.job == nil && !p.paused && p.err == nil && (p.target != "" || h.search.scanning || p.nearEnd && h.diff.key.id == "") {
		h.startPages(w)
	}
	var label string
	switch {
	case p.job != nil && (p.target != "" || h.search.scanning):
		label = w.tr("取消加载")
	case errors.Is(p.err, history.ErrHistoryChanged):
		label = w.tr("刷新历史")
	case p.err != nil:
		label = w.tr("重试加载")
	default:
		return
	}
	if ui.Button(label).Ghost().Height(24).PadX(5).FontSize(scaled(12)).Color(paintColors().blue).Clicked() {
		switch {
		case p.job != nil:
			p.job = nil
			p.stopJump()
			p.paused = true
			h.search.awaitFirst = false
		case errors.Is(p.err, history.ErrHistoryChanged):
			id := h.selected().ID
			ui.After(func() { w.reload(id) })
		default:
			h.startPages(w)
		}
	}
}
