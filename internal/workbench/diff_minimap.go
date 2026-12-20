package workbench

import (
	"slices"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Aggregate dense files into at most one strip per vertical pixel. Rebuild
// only when the patch, layout or available height changes.
type miniStrip struct {
	indent, extent int
	added, removed bool
}

type diffMinimap struct {
	strips   []miniStrip
	dragging bool
}

func (m *miniStrip) include(line *patchLine) {
	if line == nil {
		return
	}
	m.added = m.added || line.old == 0
	m.removed = m.removed || line.new == 0
	text := line.text
	if len(text) > 0 {
		text = text[1:]
	}
	if len(text) > m.extent {
		m.extent = min(90, len(text))
		m.indent = min(70, len(text)-len(strings.TrimLeft(text, " \t")))
	}
}

func (d *diffView) minimap(w *workspace, rows int, width float32) {
	key := d.key
	ui.Key("差异缩略图")
	id := ui.ID()
	ui.Column().Width(width).Shrink(0).FillHeight().MaxHeight(float32(rows)*5).Background(paintColors().panelBG).HitWith(id, w.tr("差异缩略图"), gfx.HitOptions{Role: gfx.RoleSlider}).Draw(func(dc *ui.DrawContext) {
		r := dc.Rect
		if r.Height < 1 || key != d.key {
			return
		}
		m := &d.mini
		size := min(rows, int(r.Height))
		if len(m.strips) != size {
			m.strips = make([]miniStrip, size)
			for i := range rows {
				strip := &m.strips[i*size/rows]
				if len(d.pairs) > 0 {
					strip.include(d.pairs[i].left)
					strip.include(d.pairs[i].right)
				} else {
					strip.include(&d.lines[i])
				}
			}
		}
		if e, ok := dc.Canvas.PointerOn(id); ok {
			if e.Kind == gfx.PointerDown && e.Button <= gfx.PointerButtonPrimary {
				m.dragging = true
			}
			if m.dragging && (e.Kind == gfx.PointerDown || e.Kind == gfx.PointerMove) {
				row := max(0, min(rows-1, int((e.Y-r.Y)/r.Height*float32(rows))))
				if len(d.changes) > 0 {
					nearest, _ := slices.BinarySearch(d.changes, row)
					if nearest == len(d.changes) || nearest > 0 && row-d.changes[nearest-1] < d.changes[nearest]-row {
						nearest--
					}
					d.current = nearest
				}
				d.list.ScrollTo(row, ui.ListCenter)
				dc.Canvas.Consume()
				dc.Canvas.RequestFrame()
			}
			if e.Kind == gfx.PointerUp {
				m.dragging = false
			}
		}
		step := r.Height / float32(size)
		scale := (r.Width - 8) / 90
		for i, strip := range m.strips {
			y := r.Y + float32(i)*step
			if strip.added || strip.removed {
				fill := paintColors().mint
				if strip.removed {
					fill = paintColors().red
				}
				dc.Canvas.Fill(gfx.Rect{X: r.X, Y: y, Width: r.Width, Height: step}, fill.WithAlpha(0.15))
				if strip.removed {
					dc.Canvas.Fill(gfx.Rect{X: r.X, Y: y, Width: 3, Height: max(2, step)}, paintColors().red)
				}
				if strip.added {
					dc.Canvas.Fill(gfx.Rect{X: r.Right() - 3, Y: y, Width: 3, Height: max(2, step)}, paintColors().mint)
				}
			}
			if strip.extent > strip.indent {
				dc.Canvas.Fill(gfx.Rect{X: r.X + 4 + float32(strip.indent)*scale, Y: y + step/2, Width: max(1, float32(strip.extent-strip.indent)*scale), Height: min(2, step)}, paintColors().secondary.WithAlpha(0.55))
			}
		}
		first, last := d.list.Visible()
		unit := r.Height / float32(rows)
		if last >= first {
			height := min(r.Height, max(6, float32(last-first+1)*unit))
			top := min(r.Bottom()-height, r.Y+float32(first)*unit)
			viewport := gfx.Rect{X: r.X, Y: top, Width: r.Width, Height: height}
			dc.Canvas.Fill(viewport, paintColors().blue.WithAlpha(0.12))
			upper, _ := viewport.CutTop(1)
			lower, _ := viewport.CutBottom(1)
			dc.Canvas.Fill(upper, paintColors().blue.WithAlpha(0.65))
			dc.Canvas.Fill(lower, paintColors().blue.WithAlpha(0.65))
		}
		if len(d.changes) > 0 {
			y := r.Y + float32(d.changes[d.current])*unit
			dc.Canvas.Fill(gfx.Rect{X: r.X, Y: min(y, r.Bottom()-2), Width: r.Width, Height: 2}, paintColors().blue)
		}
	})
}
