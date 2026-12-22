package workbench

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/graph"
)

const (
	lanePitch     = 22
	firstLaneX    = 26
	minGraphWidth = firstLaneX + 14
)

func color(lane int) gfx.Color {
	p := paintColors().palette
	return gfx.RGB24(p[lane%len(p)])
}

func selectedRingColor(accent gfx.Color) gfx.Color {
	c := paintColors()
	if c.light {
		return accent.Mix(c.ink, 0.42)
	}
	return c.ink
}

func x(lane int) float32 { return float32(firstLaneX + lane*lanePitch) }

func drawLaneBand(d *ui.DrawContext, accent gfx.Color, lane, count int, hasRef bool) {
	band := d.Rect.Centered(d.Rect.Width, 22)
	if hasRef && lane >= 0 && lane < count {
		// Bridge the column gap before drawing the tracks and node on top.
		d.Canvas.Fill(gfx.Rect{X: band.X - 8, Y: band.Y + 11, Width: x(lane) + 8, Height: 1}, accent.WithAlpha(0.45))
	}
	_, band = band.CutLeft(x(max(0, min(lane, count-1))) - 11)
	edge, body := band.CutRight(2)
	end, rest := body.CutRight(26)
	shadow, _ := rest.CutRight(12)
	d.Canvas.Fill(body, accent.WithAlpha(0.055))
	d.Canvas.FillGradient(shadow, 0, 90, []gfx.GradientStop{
		gfx.Stop(0, gfx.Color{}), gfx.Stop(1, paintColors().bandShadow),
	})
	d.Canvas.Fill(end, accent.WithAlpha(0.03))
	d.Canvas.Fill(edge, accent)
}

func drawRow(d *ui.DrawContext, layout *graph.Layout, row graph.Row, first, count int, author string, photo gfx.Bitmap, selected bool) {
	h := d.Rect.Height
	d.Canvas.Clip(d.Rect)
	defer d.Canvas.Unclip()
	// Keep off-screen bends outside the extra space before the first lane.
	position := func(lane int) float32 {
		if lane < first {
			return -lanePitch
		}
		if lane >= first+count {
			return d.Rect.Width + lanePitch
		}
		return x(lane - first)
	}
	mid := position(row.Lane)
	draw := func(lane int, commands ...gfx.PathCommand) {
		path := gfx.NewPath(d.Rect.Width, h, commands...)
		d.Canvas.DrawPath(path, d.Rect, gfx.PathStyle{Stroke: color(lane), StrokeWidth: 2})
	}
	drawVertical := func(lane int, col, y0, y1 float32) {
		d.Canvas.Fill(gfx.Rect{X: d.Rect.X + col - 1, Y: d.Rect.Y + y0, Width: 2, Height: y1 - y0}, color(lane))
	}
	layout.ForEachThrough(row, func(lane int) {
		if lane >= first && lane < first+count {
			drawVertical(lane, x(lane-first), 0, h)
		}
	})
	visible := row.Lane >= first && row.Lane < first+count
	if visible && row.Incoming {
		drawVertical(row.Lane, mid, 0, h/2)
	}
	if visible && row.Outgoing {
		drawVertical(row.Lane, mid, h/2, h)
	}
	layout.ForEachLink(row, func(link graph.Link) {
		col := position(link.Lane)
		offset := float32(8)
		if col < mid {
			offset = -offset
		}
		path := []gfx.PathCommand{gfx.MoveTo(mid, h/2), gfx.LineTo(col-offset, h/2), gfx.QuadTo(col, h/2, col, h/2+8)}
		draw(link.Lane, path...)
		if !link.Shared {
			drawVertical(link.Lane, col, h/2+8, h)
		}
	})
	if !visible {
		// Point to a commit outside the visible lanes without drawing a false node.
		edge, step := d.Rect.Width-5, float32(-5)
		if row.Lane < first {
			edge, step = 1, 6
		}
		draw(row.Lane, gfx.MoveTo(edge+step, h/2-4), gfx.LineTo(edge, h/2), gfx.LineTo(edge+step, h/2+4))
		return
	}
	accent := color(row.Lane)
	radius := float32(11)
	if row.Merge {
		radius = 6
	}
	dot := gfx.Rect{X: d.Rect.X + mid - radius, Y: d.Rect.Y + h/2 - radius, Width: 2 * radius, Height: 2 * radius}
	if selected {
		d.Canvas.Rounded(dot.Inset(gfx.All(-2)), radius+2, selectedRingColor(accent))
	}
	d.Canvas.Rounded(dot, radius, accent)
	if row.Merge {
		return
	}
	if photo.Width > 0 {
		drawPhoto(d, photo, dot.Inset(gfx.All(2)))
		return
	}
	d.Canvas.Rounded(dot.Inset(gfx.All(2)), radius-2, initialBackground(accent))
	d.Canvas.LabelCenter(authorInitial(author), dot, gfx.TextStyle{Size: 11, Weight: 700, Color: paintColors().initialInk})
}

func authorInitial(name string) string {
	initial, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if initial == utf8.RuneError {
		return "?"
	}
	return string(unicode.ToUpper(initial))
}

func initialBackground(accent gfx.Color) gfx.Color {
	return accent.Mix(gfx.RGB24(0xffffff), 0.35)
}

func authorIcon(name string, photo gfx.Bitmap, accent gfx.Color) {
	if photo.Width > 0 {
		ui.Row().Size(30, 30).Shrink(0).Draw(func(d *ui.DrawContext) { drawPhoto(d, photo, d.Rect) })
		return
	}
	ui.Row().Size(30, 30).Shrink(0).Radius(15).Center().Background(initialBackground(accent)).Children(func() {
		ui.Text(authorInitial(name)).FontSize(scaled(14)).Bold().Color(paintColors().initialInk)
	})
}
