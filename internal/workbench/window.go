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

func drawLaneBand(d *ui.DrawContext, accent gfx.Color) {
	band := d.Rect.Centered(d.Rect.Width, 22)
	edge, body := band.CutRight(2)
	end, rest := body.CutRight(26)
	shadow, _ := rest.CutRight(12)
	d.Canvas.Fill(body, accent.WithAlpha(0.085))
	d.Canvas.FillGradient(shadow, 0, 90, []gfx.GradientStop{
		gfx.Stop(0, gfx.Color{}), gfx.Stop(1, gfx.RGB24(0x000000).WithAlpha(0.36)),
	})
	d.Canvas.Fill(end, accent.WithAlpha(0.045))
	d.Canvas.Fill(edge, accent)
}

func drawRow(d *ui.DrawContext, row graph.Row, first, count int, author string, photo gfx.Bitmap, selected bool) {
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
		edge, step := d.Rect.Width-5, float32(-5)
		if row.Lane < first {
			edge, step = 1, 6
		}
		draw(row.Lane, gfx.MoveTo(edge+step, h/2-4), gfx.LineTo(edge, h/2), gfx.LineTo(edge+step, h/2+4))
		return
	}
	dot := gfx.Rect{X: d.Rect.X + mid - 11, Y: d.Rect.Y + h/2 - 11, Width: 22, Height: 22}
	accent := color(row.Lane)
	if selected {
		d.Canvas.Rounded(dot.Inset(gfx.All(-2)), 13, ink)
	}
	if row.Merge {
		d.Canvas.Rounded(dot.Inset(gfx.All(-1)), 5, accent)
	}
	if photo.Width > 0 {
		d.Canvas.Rounded(dot, 11, accent)
		drawPhoto(d, photo, dot.Inset(gfx.All(2)))
		return
	}
	d.Canvas.RoundedBorder(dot, 11, 2, accent, authorShade(author))
	d.Canvas.LabelCenter(authorInitial(author), dot, gfx.TextStyle{Size: 11, Weight: 700, Color: caption})
}

func authorInitial(name string) string {
	initial, _ := utf8.DecodeRuneInString(strings.TrimSpace(name))
	if initial == utf8.RuneError {
		return "?"
	}
	return string(unicode.ToUpper(initial))
}

func authorShade(name string) gfx.Color {
	h := fnv.New32a()
	h.Write([]byte(name))
	return color(int(h.Sum32()%uint32(len(palette)))).Mix(gfx.RGB24(0xffffff), 0.46)
}

func authorIcon(name string, photo gfx.Bitmap) {
	if photo.Width > 0 {
		ui.Row().Size(30, 30).Shrink(0).Draw(func(d *ui.DrawContext) { drawPhoto(d, photo, d.Rect) })
		return
	}
	ui.Row().Size(30, 30).Shrink(0).Radius(15).Center().Background(authorShade(name)).Children(func() {
		ui.Text(authorInitial(name)).FontSize(14).Bold().Color(caption)
	})
}
