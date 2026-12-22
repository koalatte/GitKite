package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var folderPath = gfx.NewPath(32, 28, gfx.MoveTo(2, 22), gfx.LineTo(2, 6), gfx.QuadTo(2, 3, 5, 3), gfx.LineTo(12, 3), gfx.LineTo(16, 7), gfx.LineTo(26, 7), gfx.QuadTo(30, 7, 30, 11), gfx.LineTo(30, 22), gfx.QuadTo(30, 25, 27, 25), gfx.LineTo(5, 25), gfx.QuadTo(2, 25, 2, 22), gfx.ClosePath(), gfx.MoveTo(2, 12), gfx.LineTo(30, 12))

func folder(d *ui.DrawContext) {
	c := paintColors()
	d.Canvas.DrawPath(folderPath, d.Rect, gfx.PathStyle{Fill: c.folderFill, Stroke: c.folderStroke, StrokeWidth: 1.5})
}

func logo(d *ui.DrawContext) {
	_, icon := kiteIcons()
	d.Canvas.DrawIcon(icon, d.Rect, paintColors().ink)
}
