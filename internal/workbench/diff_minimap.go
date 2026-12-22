package workbench

import (
	"slices"
	"strings"
	"sync/atomic"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var nextMinimapBitmapID atomic.Uint64

// Aggregate dense files into at most one strip per vertical pixel. Rebuild
// only when the patch, layout or available height changes.
type miniStrip struct {
	indent, extent int
	added, removed bool
}

type diffMinimap struct {
	strips     []miniStrip
	stripRows  int
	bitmap     gfx.Bitmap
	bmpW, bmpH int
	bmpScale   float32
	bmpTheme   *colors
	bmpID      uint64
	bmpVersion uint32
	dragging   bool
	handlers   ui.Handlers
	prepared   bool
	rect       gfx.Rect
	rows       int
	d          *diffView
}

func blendBGRA(pix []byte, idx int, c gfx.Color) {
	if c.Alpha <= 0 {
		return
	}
	a := min(float32(1), c.Alpha)
	inv := 1 - a
	dstB := float32(pix[idx]) / 255
	dstG := float32(pix[idx+1]) / 255
	dstR := float32(pix[idx+2]) / 255
	pix[idx] = byte(min(255, max(0, (c.Blue*a+dstB*inv)*255+0.5)))
	pix[idx+1] = byte(min(255, max(0, (c.Green*a+dstG*inv)*255+0.5)))
	pix[idx+2] = byte(min(255, max(0, (c.Red*a+dstR*inv)*255+0.5)))
	pix[idx+3] = 255
}

func fillBGRARect(pix []byte, stride, w, h, x0, y0, x1, y1 int, c gfx.Color) {
	if c.Alpha <= 0 {
		return
	}
	x0, x1 = max(0, x0), min(w, x1)
	y0, y1 = max(0, y0), min(h, y1)
	for y := y0; y < y1; y++ {
		row := y * stride
		for x := x0; x < x1; x++ {
			blendBGRA(pix, row+x*4, c)
		}
	}
}

func (m *diffMinimap) rebuildBitmap(pw, ph int, scale float32, c *colors) {
	if pw < 1 || ph < 1 {
		m.bitmap = gfx.Bitmap{}
		m.bmpW, m.bmpH = 0, 0
		return
	}
	stride := pw * 4
	pix := m.bitmap.Pix
	if cap(pix) < stride*ph {
		pix = make([]byte, stride*ph)
	} else {
		pix = pix[:stride*ph]
	}
	bgB := byte(min(255, max(0, c.panelBG.Blue*255+0.5)))
	bgG := byte(min(255, max(0, c.panelBG.Green*255+0.5)))
	bgR := byte(min(255, max(0, c.panelBG.Red*255+0.5)))
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = bgB, bgG, bgR, 255
	}
	borderW := max(1, int(scale+0.5))
	fillBGRARect(pix, stride, pw, ph, 0, 0, borderW, ph, c.rule)
	size := len(m.strips)
	if size > 0 {
		bodyX := float32(borderW)
		bodyW := max(1, float32(pw-borderW))
		step := float32(ph) / float32(size)
		barScale := max(0, bodyW-8*scale) / 90
		edgeW := max(1, int(3*scale+0.5))
		minEdgeH := max(1, int(2*scale+0.5))
		codeH := max(1, int(min(2*scale, step)+0.5))
		padX := 4 * scale
		codeColor := c.secondary.WithAlpha(0.55)
		redTint := c.red.WithAlpha(0.15)
		mintTint := c.mint.WithAlpha(0.15)
		for i, strip := range m.strips {
			y0 := int(float32(i) * step)
			y1 := max(y0+1, int(float32(i+1)*step))
			if strip.added || strip.removed {
				fill := mintTint
				if strip.removed {
					fill = redTint
				}
				fillBGRARect(pix, stride, pw, ph, borderW, y0, pw, y1, fill)
				if strip.removed {
					fillBGRARect(pix, stride, pw, ph, borderW, y0, borderW+edgeW, max(y1, y0+minEdgeH), c.red)
				}
				if strip.added {
					fillBGRARect(pix, stride, pw, ph, pw-edgeW, y0, pw, max(y1, y0+minEdgeH), c.mint)
				}
			}
			if strip.extent > strip.indent {
				cx0 := int(bodyX + padX + float32(strip.indent)*barScale)
				cx1 := max(cx0+1, int(bodyX+padX+float32(strip.extent)*barScale))
				cy0 := int(float32(i)*step + step/2)
				fillBGRARect(pix, stride, pw, ph, cx0, cy0, cx1, cy0+codeH, codeColor)
			}
		}
	}
	if m.bmpID == 0 {
		m.bmpID = nextMinimapBitmapID.Add(1)
	}
	m.bmpVersion++
	m.bmpW, m.bmpH, m.bmpScale, m.bmpTheme = pw, ph, scale, c
	m.bitmap = gfx.Bitmap{
		Pix:     pix,
		Width:   pw,
		Height:  ph,
		Stride:  stride,
		ID:      m.bmpID,
		Version: m.bmpVersion,
	}
}

func (m *diffMinimap) prepare() {
	if m.prepared {
		return
	}
	m.prepared = true
	m.handlers = ui.Handlers{
		Role: gfx.RoleSlider,
		Pointer: func(e gfx.PointerEvent) gfx.EventResult {
			r, d, rows := m.rect, m.d, m.rows
			if d == nil || rows <= 0 || r.Height < 1 {
				return gfx.EventResult{}
			}
			jump := func(y float32) {
				row := max(0, min(rows-1, int((y-r.Y)/r.Height*float32(rows))))
				if len(d.changes) > 0 {
					nearest, _ := slices.BinarySearch(d.changes, row)
					if nearest == len(d.changes) || nearest > 0 && row-d.changes[nearest-1] < d.changes[nearest]-row {
						nearest--
					}
					d.current = nearest
				}
				d.scrollTo(row)
			}
			switch e.Kind {
			case gfx.PointerDown:
				if e.Button > gfx.PointerButtonPrimary {
					return gfx.EventResult{}
				}
				m.dragging = true
				jump(e.Y)
				return gfx.EventResult{Handled: true, Repaint: true}
			case gfx.PointerMove:
				if !m.dragging {
					return gfx.EventResult{}
				}
				jump(e.Y)
				return gfx.EventResult{Handled: true, Repaint: true}
			case gfx.PointerUp:
				if !m.dragging {
					return gfx.EventResult{}
				}
				m.dragging = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		},
	}
}

func (m *miniStrip) include(d *diffView, line *patchLine) {
	if line == nil {
		return
	}
	m.added = m.added || line.old == 0
	m.removed = m.removed || line.new == 0
	text := d.lineText(line)
	if len(text) > 0 {
		text = text[1:]
	}
	if len(text) > m.extent {
		m.extent = min(90, len(text))
		m.indent = min(70, len(text)-len(strings.TrimLeft(text, " \t")))
	}
}

func minimapSliderColor(light, hovered, dragging bool) gfx.Color {
	if light {
		alpha := float32(0.14)
		if dragging {
			alpha = 0.28
		} else if hovered {
			alpha = 0.21
		}
		return gfx.RGB24(0x646464).WithAlpha(alpha)
	}
	alpha := float32(0.20)
	if dragging {
		alpha = 0.36
	} else if hovered {
		alpha = 0.28
	}
	return gfx.RGB24(0x797979).WithAlpha(alpha)
}

func minimapCursorColor(light bool) gfx.Color {
	if light {
		return gfx.RGB24(0x007acc)
	}
	return gfx.RGB24(0x3794ff)
}

func (d *diffView) minimap(w *workspace, rows int, width float32) {
	key := d.key
	m := &d.mini
	m.prepare()
	m.d, m.rows = d, rows
	ui.Key("差异缩略图")
	dragging := m.dragging
	ctrl := ui.Control(w.tr("差异缩略图"), &m.handlers).Width(width).Shrink(0).FillHeight().MaxHeight(float32(rows) * 10).Background(paintColors().panelBG)
	id := ctrl.N().ID
	ctrl.Draw(func(dc *ui.DrawContext) {
		r := dc.Rect
		m.rect = r
		if r.Height < 1 || key != d.key {
			return
		}
		c := paintColors()
		borderW := float32(1)
		body := gfx.Rect{X: r.X + borderW, Y: r.Y, Width: max(0, r.Width-borderW), Height: r.Height}
		size := min(rows, int(r.Height))
		rebuilt := false
		if len(m.strips) != size || m.stripRows != rows {
			m.strips = make([]miniStrip, size)
			m.stripRows = rows
			for i := range rows {
				strip := &m.strips[i*size/rows]
				if d.displayed == splitDiff {
					left, right := d.pairAt(i)
					strip.include(d, left)
					strip.include(d, right)
				} else {
					strip.include(d, d.unifiedLineAt(i))
				}
			}
			rebuilt = true
		}
		scale := max(float32(1), dc.Canvas.PixelScale())
		pw := max(1, int(r.Width*scale+0.5))
		ph := max(1, int(r.Height*scale+0.5))
		if rebuilt || m.bmpW != pw || m.bmpH != ph || m.bmpScale != scale || m.bmpTheme != c {
			m.rebuildBitmap(pw, ph, scale, c)
		}
		if m.bitmap.Width > 0 {
			dc.Canvas.DrawBitmap(m.bitmap, r)
		}
		first, last := d.visibleRange()
		unit := body.Height / float32(rows)
		if last >= first {
			height := min(body.Height, max(10, float32(last-first+1)*unit))
			top := min(body.Bottom()-height, body.Y+float32(first)*unit)
			viewport := gfx.Rect{X: body.X, Y: top, Width: body.Width, Height: height}
			hovered := dc.Canvas.Hovered() == id
			dc.Canvas.Fill(viewport, minimapSliderColor(c.light, hovered, dragging))
		}
		if d.activeLine >= 0 && d.activeLine < rows {
			y := body.Y + float32(d.activeLine)*unit
			dc.Canvas.Fill(gfx.Rect{X: body.X, Y: min(y, body.Bottom()-2), Width: body.Width, Height: 2}, minimapCursorColor(c.light))
		}
	})
}
