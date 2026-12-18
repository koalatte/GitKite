package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func folder(d *ui.DrawContext) {
	p := gfx.NewPath(32, 28, gfx.MoveTo(2, 22), gfx.LineTo(2, 6), gfx.QuadTo(2, 3, 5, 3), gfx.LineTo(12, 3), gfx.LineTo(16, 7), gfx.LineTo(26, 7), gfx.QuadTo(30, 7, 30, 11), gfx.LineTo(30, 22), gfx.QuadTo(30, 25, 27, 25), gfx.LineTo(5, 25), gfx.QuadTo(2, 25, 2, 22), gfx.ClosePath(), gfx.MoveTo(2, 12), gfx.LineTo(30, 12))
	d.Canvas.DrawPath(p, d.Rect, gfx.PathStyle{Fill: gfx.RGB24(0x203b56), Stroke: gfx.RGB24(0x73bded), StrokeWidth: 1.5})
}

func logo(d *ui.DrawContext) { drawKite(d.Canvas, d.Rect) }

func drawKite(canvas *gfx.Canvas, rect gfx.Rect) {
	for i, color := range kiteColors {
		a, b, c := kitePoints[i], kitePoints[(i+1)%4], kitePoints[4]
		shape := gfx.NewPath(100, 100, gfx.MoveTo(float32(a[0]), float32(a[1])), gfx.LineTo(float32(b[0]), float32(b[1])), gfx.LineTo(float32(c[0]), float32(c[1])), gfx.ClosePath())
		canvas.DrawPath(shape, rect, gfx.PathStyle{Fill: gfx.RGB24(color)})
	}
}

func kiteScene(d *ui.DrawContext) {
	line := func(color uint32, path ...gfx.PathCommand) {
		d.Canvas.DrawPath(gfx.NewPath(340, 188, path...), d.Rect, gfx.PathStyle{Stroke: gfx.RGB24(color), StrokeWidth: 2})
	}
	line(0x8f8bee, gfx.MoveTo(8, 149), gfx.LineTo(70, 149), gfx.CubicTo(110, 149, 95, 118, 136, 118))
	line(0x58caf2, gfx.MoveTo(40, 91), gfx.LineTo(65, 91), gfx.CubicTo(101, 91, 92, 118, 136, 118), gfx.QuadTo(165, 118, 180, 100))
	for _, p := range [][2]float32{{40, 91}, {70, 149}, {136, 118}} {
		d.Canvas.RoundedBorder(gfx.Rect{X: d.Rect.X + p[0] - 5, Y: d.Rect.Y + p[1] - 5, Width: 10, Height: 10}, 5, 2, gfx.RGB24(0x98e7ff), gfx.RGB24(0x192e47))
	}
	for _, p := range [][2]float32{{104, 42}, {278, 102}, {268, 37}, {217, 147}, {148, 69}, {49, 55}, {305, 66}} {
		d.Canvas.Rounded(gfx.Rect{X: d.Rect.X + p[0], Y: d.Rect.Y + p[1], Width: 3, Height: 3}, 1.5, gfx.RGB24(0x699eca))
	}
	drawKite(d.Canvas, gfx.Rect{X: d.Rect.X + 144, Y: d.Rect.Y + 14, Width: 96, Height: 96})
}
