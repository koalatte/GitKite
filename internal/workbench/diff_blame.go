package workbench

import (
	"context"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type blameResult struct {
	old, new history.Blame
}

type diffBlame struct {
	enabled bool
	width   float32
	load    *ui.EffectState[blameResult, diffRequest]
	result  blameResult
}

func readDiffBlame(ctx context.Context, key diffRequest, source []patchLine, overflow *diffOverflow) (blameResult, error) {
	base, oldPath := key.base, key.file.OldPath
	if key.work != nil {
		base = key.work.Head
	} else if base == "" {
		base = key.id + "^1"
	}
	if oldPath == "" {
		oldPath = key.file.Path
	}
	var result blameResult
	var err error
	if ranges := blameRanges(source, overflow, true); len(ranges) > 0 {
		result.old, err = history.ReadBlame(ctx, key.repo, base, oldPath, ranges)
		if err != nil {
			return blameResult{}, err
		}
	}
	if key.work != nil {
		return result, nil
	}
	if ranges := blameRanges(source, overflow, false); len(ranges) > 0 {
		result.new, err = history.ReadBlame(ctx, key.repo, key.id, key.file.Path, ranges)
	}
	return result, err
}

func blameRanges(source []patchLine, overflow *diffOverflow, old bool) []history.LineRange {
	var ranges []history.LineRange
	for i, line := range source {
		var n int
		if old {
			if line.old == lineOverflowSentinel && overflow != nil {
				n = overflow.old[i]
			} else {
				n = int(line.old)
			}
		} else {
			if line.new == lineOverflowSentinel && overflow != nil {
				n = overflow.new[i]
			} else {
				n = int(line.new)
			}
		}
		if n == 0 {
			continue
		}
		last := len(ranges) - 1
		if last >= 0 && ranges[last].Last+1 == n {
			ranges[last].Last = n
		} else {
			ranges = append(ranges, history.LineRange{First: n, Last: n})
		}
	}
	return ranges
}

func (b *diffBlame) update(w *workspace, d *diffView, budget float32) {
	if !b.enabled {
		return
	}
	b.width = min(24*d.layout.cell, budget)
	if b.width < 12 {
		b.width = 0
	}
	if b.result.old != nil || b.result.new != nil {
		return
	}
	if b.load == nil {
		source := d.source
		overflow := d.overflow
		b.load = ui.NewEffectKeyed(func(ctx context.Context, key diffRequest) (blameResult, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return readDiffBlame(ctx, key, source, overflow)
		})
	}
	ui.Effect(b.load, d.key)
	if result, err, ok := b.load.Take(); ok {
		b.load = nil
		if err != nil {
			w.messages.Show(w.tr("逐行追溯失败"), w.errorText(err), ui.ToastError)
		}
		if err != nil || result.old == nil && result.new == nil {
			*b = diffBlame{}
		} else {
			b.result = result
		}
		ui.CurrentFrame().RequestRelayout()
	}
}
