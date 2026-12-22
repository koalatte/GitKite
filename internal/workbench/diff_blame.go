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

func (b *diffBlame) update(w *workspace, d *diffView, width float32, split bool) {
	if !b.enabled {
		return
	}
	// Leave room for the line numbers and code even in narrow panes.
	budget := width - 110 - 80
	if split {
		budget = width/2 - 66 - 60
	}
	b.width = max(0, min(scaled(152), budget))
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

func (d *diffView) gutter(w *workspace, old, new int, unified bool) {
	b := &d.blame
	numberWidth := float32(37)
	if d.key.file.ObjectID != "" {
		numberWidth = 48
	}
	width := numberWidth + b.width
	if unified {
		width += numberWidth + 6
	}
	row := ui.Row().Size(width, 24).Shrink(0).Items(ui.Center)
	// Unified context lines follow the target, deletions follow the base.
	spans, n, label := b.result.new, new, w.tr("新行号 ")
	if new == 0 || d.key.work != nil {
		spans, n, label = b.result.old, old, w.tr("旧行号 ")
	}
	available := n > 0 && !d.key.file.Gitlink && (d.key.work == nil || d.key.staged && d.key.work.Head != "")
	if available {
		row.Hit(ui.ID(), label+lineNumber(n))
		ui.ContextMenu(row, func(menu *ui.MenuItems) {
			if menu.Item(w.tr("逐行追溯")).Checked(b.enabled).Clicked() {
				*b = diffBlame{enabled: !b.enabled}
				ui.CurrentFrame().RequestRelayout()
			}
		})
	}
	row.Children(func() {
		if b.width > 0 {
			text := ""
			if span, ok := spans.At(n); ok {
				text = span.Date.Format("2006/01/02") + "  " + span.Author
				row.Tooltip(text + "  ·  " + shortID(span.ID))
			} else if available && b.load != nil {
				text = "…"
			}
			ui.Row().Size(b.width, 24).PadX(6).Items(ui.Center).Background(paintColors().secondary.WithAlpha(0.09)).Children(func() {
				ui.Text(text).FontSize(scaled(12)).Color(paintColors().secondary).Ellipsis()
			})
		}
		if unified || old > 0 {
			ui.Text(lineNumber(old)).Mono().Width(numberWidth).FontSize(scaled(11)).TextEnd().Muted()
		}
		if unified {
			ui.Column().Width(6)
		}
		if unified || new > 0 {
			ui.Text(lineNumber(new)).Mono().Width(numberWidth).FontSize(scaled(11)).TextEnd().Muted()
		}
	})
}
