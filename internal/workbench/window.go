package workbench

import (
	"hash/fnv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/graph"
)

func color(lane int) gfx.Color { return gfx.RGB24(palette[lane%len(palette)]) }
func x(lane int) float32       { return float32(13 + lane*24) }

func drawRow(d *ui.DrawContext, row graph.Row, first, count int, initial string, photo gfx.Bitmap, selected bool) {
	const h = rowHeight
	d.Canvas.Clip(d.Rect)
	defer d.Canvas.Unclip()
	mid := x(row.Lane - first)
	draw := func(lane int, commands ...gfx.PathCommand) {
		path := gfx.NewPath(d.Rect.Width, h, commands...)
		d.Canvas.DrawPath(path, d.Rect, gfx.PathStyle{Stroke: color(lane), StrokeWidth: 2})
	}
	for _, lane := range row.Through {
		if lane >= first && lane < first+count {
			col := x(lane - first)
			draw(lane, gfx.MoveTo(col, 0), gfx.LineTo(col, h))
		}
	}
	if row.Incoming {
		draw(row.Lane, gfx.MoveTo(mid, 0), gfx.LineTo(mid, h/2))
	}
	if row.Outgoing {
		draw(row.Lane, gfx.MoveTo(mid, h/2), gfx.LineTo(mid, h))
	}
	for _, link := range row.Links {
		col := x(link.Lane - first)
		offset := float32(6)
		if col < mid {
			offset = -offset
		}
		end, bend := float32(h), float32(h/2+7)
		if link.Above {
			end, bend = 0, h/2-7
		}
		draw(link.Lane, gfx.MoveTo(mid, h/2), gfx.LineTo(col-offset, h/2), gfx.QuadTo(col, h/2, col, bend), gfx.LineTo(col, end))
	}
	if row.Lane < first || row.Lane >= first+count {
		// Point to a commit outside the visible lanes without drawing a false node.
		edge, step := d.Rect.Width-1, float32(-6)
		if row.Lane < first {
			edge, step = 1, 6
		}
		draw(row.Lane, gfx.MoveTo(edge+step, h/2-4), gfx.LineTo(edge, h/2), gfx.LineTo(edge+step, h/2+4))
		return
	}
	radius := float32(10)
	if row.Merge || photo.Width > 0 {
		radius = 11
	}
	dot := gfx.Rect{X: d.Rect.X + mid - radius, Y: d.Rect.Y + h/2 - radius, Width: 2 * radius, Height: 2 * radius}
	accent := color(row.Lane)
	if row.Merge {
		d.Canvas.Rounded(gfx.Rect{X: dot.X - 1, Y: dot.Y - 1, Width: 24, Height: 24}, 5, accent)
	}
	fill, textColor := canvasBG, ink
	if selected {
		fill, textColor = accent, caption
	}
	d.Canvas.RoundedBorder(dot, radius, 1.5, accent, fill)
	if photo.Width > 0 {
		drawPhoto(d, photo, gfx.Rect{X: dot.X + 1.5, Y: dot.Y + 1.5, Width: dot.Width - 3, Height: dot.Height - 3})
		return
	}
	d.Canvas.LabelCenter(initial, dot, gfx.TextStyle{Size: 10, Weight: 600, Color: textColor})
}

func authorInitial(name string) string {
	initial, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if initial == utf8.RuneError {
		return "?"
	}
	return string(unicode.ToUpper(initial))
}

func authorIcon(name string, photo gfx.Bitmap) {
	if photo.Width > 0 {
		ui.Row().Size(30, 30).Shrink(0).Draw(func(d *ui.DrawContext) { drawPhoto(d, photo, d.Rect) })
		return
	}
	h := fnv.New32a()
	h.Write([]byte(name))
	shade := color(int(h.Sum32()%uint32(len(palette)))).Mix(gfx.RGB24(0xffffff), 0.46)
	ui.Row().Size(30, 30).Shrink(0).Radius(15).Center().Background(shade).Children(func() {
		ui.Text(authorInitial(name)).FontSize(14).Bold().Color(gfx.RGB24(0x1d2734))
	})
}
