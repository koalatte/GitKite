package workbench

import (
	_ "embed"
	"image"
	"image/draw"
	"math"
	"sync"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/app/iconpng"
	"github.com/vivaui/viva/gfx"
)

func glyph(commands ...gfx.PathCommand) gfx.Icon {
	return gfx.Icon{ViewBox: 24, Stroke: 1.8, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: commands}
}

func gearGlyph() gfx.Icon {
	var teeth []gfx.PathCommand
	for i := 0; i < 8; i++ {
		for j, radius := range []float64{8, 10.5, 10.5, 8} {
			angle := float64(i)*math.Pi/4 + []float64{-0.23, -0.14, 0.14, 0.23}[j]
			x, y := 12+float32(radius*math.Cos(angle)), 12+float32(radius*math.Sin(angle))
			if i == 0 && j == 0 {
				teeth = append(teeth, gfx.MoveTo(x, y))
			} else {
				teeth = append(teeth, gfx.LineTo(x, y))
			}
		}
	}
	return glyph(append(teeth, gfx.ClosePath(), gfx.MoveTo(15.5, 12), gfx.CubicTo(15.5, 16.7, 8.5, 16.7, 8.5, 12), gfx.CubicTo(8.5, 7.3, 15.5, 7.3, 15.5, 12), gfx.ClosePath())...)
}

var (
	gearIcon     = gearGlyph()
	conflictIcon = glyph(gfx.MoveTo(12, 3), gfx.LineTo(22, 20), gfx.LineTo(2, 20), gfx.ClosePath(), gfx.MoveTo(12, 9.5), gfx.LineTo(12, 14), gfx.MoveTo(12, 17), gfx.LineTo(12, 17.2))
	clockIcon    = glyph(gfx.MoveTo(22, 12), gfx.CubicTo(22, 25.3, 2, 25.3, 2, 12), gfx.CubicTo(2, -1.3, 22, -1.3, 22, 12), gfx.ClosePath(), gfx.MoveTo(12, 6), gfx.LineTo(12, 12), gfx.LineTo(16, 15))
	paletteIcon  = glyph(gfx.MoveTo(12, 2), gfx.CubicTo(0, 2, -2, 21, 12, 22), gfx.QuadTo(15, 22, 14, 19), gfx.QuadTo(12, 15, 17, 15), gfx.CubicTo(26, 15, 22, 2, 12, 2), gfx.ClosePath(), gfx.MoveTo(6, 12), gfx.LineTo(6.6, 12), gfx.MoveTo(8, 7.5), gfx.LineTo(8.6, 7.5), gfx.MoveTo(13, 6.5), gfx.LineTo(13.6, 6.5), gfx.MoveTo(17, 9.5), gfx.LineTo(17.6, 9.5))
)

func panelGlyph(x float32) gfx.Icon {
	return glyph(gfx.MoveTo(4, 3), gfx.LineTo(20, 3), gfx.QuadTo(22, 3, 22, 5), gfx.LineTo(22, 19), gfx.QuadTo(22, 21, 20, 21), gfx.LineTo(4, 21), gfx.QuadTo(2, 21, 2, 19), gfx.LineTo(2, 5), gfx.QuadTo(2, 3, 4, 3), gfx.ClosePath(), gfx.MoveTo(x, 3), gfx.LineTo(x, 21))
}

var (
	paragraphIcon   = glyph(gfx.MoveTo(20, 4), gfx.LineTo(10, 4), gfx.CubicTo(2, 4, 2, 14, 10, 14), gfx.LineTo(12, 14), gfx.MoveTo(12, 4), gfx.LineTo(12, 21), gfx.MoveTo(17, 4), gfx.LineTo(17, 21))
	expandAllIcon   = glyph(gfx.MoveTo(6, 9), gfx.LineTo(12, 3), gfx.LineTo(18, 9), gfx.MoveTo(6, 15), gfx.LineTo(12, 21), gfx.LineTo(18, 15))
	collapseAllIcon = glyph(gfx.MoveTo(6, 3), gfx.LineTo(12, 9), gfx.LineTo(18, 3), gfx.MoveTo(6, 21), gfx.LineTo(12, 15), gfx.LineTo(18, 21))

	documentIcon  = glyph(gfx.MoveTo(5, 2), gfx.LineTo(14, 2), gfx.LineTo(20, 8), gfx.LineTo(20, 22), gfx.LineTo(5, 22), gfx.ClosePath(), gfx.MoveTo(14, 2), gfx.LineTo(14, 8), gfx.LineTo(20, 8))
	backToTopIcon = glyph(gfx.MoveTo(4, 4), gfx.LineTo(20, 4), gfx.MoveTo(12, 21), gfx.LineTo(12, 8), gfx.MoveTo(7, 13), gfx.LineTo(12, 8), gfx.LineTo(17, 13))
	listIcon      = glyph(gfx.MoveTo(3, 5), gfx.LineTo(4, 5), gfx.MoveTo(8, 5), gfx.LineTo(21, 5), gfx.MoveTo(3, 12), gfx.LineTo(4, 12), gfx.MoveTo(8, 12), gfx.LineTo(21, 12), gfx.MoveTo(3, 19), gfx.LineTo(4, 19), gfx.MoveTo(8, 19), gfx.LineTo(21, 19))
	treeIcon      = glyph(gfx.MoveTo(3, 3), gfx.LineTo(9, 3), gfx.LineTo(9, 8), gfx.LineTo(3, 8), gfx.ClosePath(), gfx.MoveTo(6, 8), gfx.LineTo(6, 19), gfx.LineTo(13, 19), gfx.MoveTo(6, 11), gfx.LineTo(13, 11), gfx.MoveTo(13, 9), gfx.LineTo(21, 9), gfx.LineTo(21, 13), gfx.LineTo(13, 13), gfx.ClosePath(), gfx.MoveTo(13, 17), gfx.LineTo(21, 17), gfx.LineTo(21, 21), gfx.LineTo(13, 21), gfx.ClosePath())
	plusIcon      = glyph(gfx.MoveTo(4, 12), gfx.LineTo(20, 12), gfx.MoveTo(12, 4), gfx.LineTo(12, 20))
	leftIcon      = panelGlyph(9)
	rightIcon     = panelGlyph(15)
	downIcon      = glyph(gfx.MoveTo(6, 9), gfx.LineTo(12, 15), gfx.LineTo(18, 9))
	upIcon        = glyph(gfx.MoveTo(6, 15), gfx.LineTo(12, 9), gfx.LineTo(18, 15))
	nextIcon      = glyph(gfx.MoveTo(9, 6), gfx.LineTo(15, 12), gfx.LineTo(9, 18))
	backIcon      = glyph(gfx.MoveTo(21, 12), gfx.LineTo(3, 12), gfx.MoveTo(10, 5), gfx.LineTo(3, 12), gfx.LineTo(10, 19))
	closeIcon     = glyph(gfx.MoveTo(6, 6), gfx.LineTo(18, 18), gfx.MoveTo(18, 6), gfx.LineTo(6, 18))
	homeIcon      = glyph(gfx.MoveTo(2, 11), gfx.LineTo(12, 2), gfx.LineTo(22, 11), gfx.MoveTo(4, 10), gfx.LineTo(4, 21), gfx.LineTo(10, 21), gfx.LineTo(10, 14), gfx.LineTo(14, 14), gfx.LineTo(14, 21), gfx.LineTo(20, 21), gfx.LineTo(20, 10))
	openIcon      = glyph(gfx.MoveTo(2, 19), gfx.LineTo(2, 4), gfx.LineTo(10, 4), gfx.LineTo(13, 7), gfx.LineTo(20, 7), gfx.LineTo(20, 11), gfx.MoveTo(2, 20), gfx.LineTo(6, 11), gfx.LineTo(23, 11), gfx.LineTo(19, 20), gfx.ClosePath())
	copyIcon      = glyph(gfx.MoveTo(9, 9), gfx.LineTo(21, 9), gfx.LineTo(21, 21), gfx.LineTo(9, 21), gfx.ClosePath(), gfx.MoveTo(5, 15), gfx.LineTo(3, 15), gfx.LineTo(3, 3), gfx.LineTo(15, 3), gfx.LineTo(15, 5))
	branchIcon    = glyph(gfx.MoveTo(6, 3), gfx.LineTo(6, 15), gfx.MoveTo(6, 15), gfx.CubicTo(6, 11, 18, 15, 18, 9), gfx.MoveTo(18, 3), gfx.CubicTo(22, 3, 22, 9, 18, 9), gfx.CubicTo(14, 9, 14, 3, 18, 3), gfx.MoveTo(6, 15), gfx.CubicTo(10, 15, 10, 21, 6, 21), gfx.CubicTo(2, 21, 2, 15, 6, 15))
	tagIcon       = glyph(gfx.MoveTo(3, 3), gfx.LineTo(12, 3), gfx.LineTo(22, 13), gfx.LineTo(13, 22), gfx.LineTo(3, 12), gfx.ClosePath(), gfx.MoveTo(8, 8), gfx.LineTo(9, 9))
	remoteIcon    = glyph(gfx.MoveTo(6, 19), gfx.CubicTo(0, 19, 0, 10, 5, 10), gfx.CubicTo(6, 1, 18, 2, 18, 10), gfx.CubicTo(24, 10, 24, 19, 18, 19), gfx.ClosePath())
	searchIcon    = glyph(gfx.MoveTo(17, 10), gfx.CubicTo(17, 19.5, 3, 19.5, 3, 10), gfx.CubicTo(3, 0.5, 17, 0.5, 17, 10), gfx.MoveTo(15, 15), gfx.LineTo(21, 21))
	refreshIcon   = glyph(gfx.MoveTo(21, 9), gfx.CubicTo(17, -1, 3, 2, 3, 12), gfx.CubicTo(3, 22, 17, 25, 21, 15), gfx.MoveTo(21, 3), gfx.LineTo(21, 9), gfx.LineTo(15, 9))
	locateIcon    = glyph(gfx.MoveTo(19, 12), gfx.CubicTo(19, 21.5, 5, 21.5, 5, 12), gfx.CubicTo(5, 2.5, 19, 2.5, 19, 12), gfx.MoveTo(12, 2), gfx.LineTo(12, 6), gfx.MoveTo(12, 18), gfx.LineTo(12, 22), gfx.MoveTo(2, 12), gfx.LineTo(6, 12), gfx.MoveTo(18, 12), gfx.LineTo(22, 12), gfx.MoveTo(12, 11), gfx.LineTo(12, 13))
)

//go:embed icons/gitkite_coral.png
var kitePNG []byte

var kiteIcons = sync.OnceValues(func() (app.WindowIcon, gfx.Icon) {
	window, err := iconpng.Decode(kitePNG)
	if err != nil {
		panic(err)
	}
	// The window uses straight RGBA. Viva's canvas expects premultiplied BGRA.
	bounds := image.Rect(0, 0, window.Size, window.Size)
	source := &image.NRGBA{Pix: window.RGBA, Stride: 4 * window.Size, Rect: bounds}
	pixels := image.NewRGBA(bounds)
	draw.Draw(pixels, bounds, source, image.Point{}, draw.Src)
	logo := bitmap(pixels)
	return window, gfx.Icon{ViewBox: 1, ViewHeight: 1, Bitmap: &logo}
})
