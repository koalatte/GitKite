package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	titleHeight  = 40
	headerHeight = 32
	rowHeight    = 28
	handleWidth  = 6
)

// themeID identifies one of GitKite's four built-in themes.
type themeID string

const (
	themeFrosted    themeID = "frosted"    // 液态空间（深色）
	themeSculptural themeID = "sculptural" // 白金雕塑（深色）
	themePorcelain  themeID = "porcelain"  // 雪瓷朱砂（浅色）
	themePaper      themeID = "paper"      // 暖纸工坊（浅色）
)

var allThemes = []themeID{
	themeFrosted,
	themeSculptural,
	themePorcelain,
	themePaper,
}

func (id themeID) isLight() bool {
	return id == themePorcelain || id == themePaper
}

func (id themeID) valid() bool {
	switch id {
	case themeFrosted, themeSculptural, themePorcelain, themePaper:
		return true
	}
	return false
}

func (id themeID) label() string {
	switch id {
	case themeSculptural:
		return "白金雕塑（深色）"
	case themePorcelain:
		return "雪瓷朱砂（浅色）"
	case themePaper:
		return "暖纸工坊（浅色）"
	default:
		return "液态空间（深色）"
	}
}

type colors struct {
	id    themeID
	light bool

	caption, canvasBG, panelBG, headerBG, codeBG, rule, selectedBG gfx.Color
	ink, secondary, subtle, initialInk                             gfx.Color
	blue, mint, red, amber, renamed, hover                         gfx.Color
	primaryBG, primaryFG, primaryHover                             gfx.Color
	ambientLeft, ambientRight                                      gfx.Color
	diffAddBG, diffDelBG, hatch                                    gfx.Color
	folderFill, folderStroke, bandShadow, windowBorder             gfx.Color
	syntax                                                         syntaxPalette
	palette                                                        []uint32
}

// 液态空间（深色）：丝绒暮色暗底 + 柔和微光层次 + 珊瑚品牌锚点
var frostedPalette = []uint32{
	0xff6e52, 0x6ca8ff, 0xbe8cff, 0x45e0b8, 0xf7c05c,
	0xf77ab4, 0x8ee072, 0x5ccfe6, 0xff9466, 0xa4aac7,
}

// 白金雕塑（深色）：阳极氧化钛灰表面 + 纯净雕塑色
var sculpturalPalette = []uint32{
	0xff6242, 0x0a84ff, 0xbf5af2, 0x30d158, 0xff9f0a,
	0xff375f, 0x64d2ff, 0x5e5ce6, 0xac8e68, 0x98989d,
}

// 雪瓷朱砂（浅色）：暖瓷灰壳托起纯白画布 + 印刷釉色
var porcelainPalette = []uint32{
	0xd9462b, 0x2563c4, 0x7649cc, 0x12876e, 0xbd7610,
	0xc93872, 0x4b872e, 0x0d7ea8, 0xc95b26, 0x6a6d78,
}

// 暖纸工坊（浅色）：柔白米纸画布 + 温润印刷专色
var paperPalette = []uint32{
	0xc9472a, 0x2d689e, 0x7250a1, 0x227d68, 0xb57718,
	0xb04368, 0x548238, 0x2a7a8a, 0xb85c28, 0x6e6c67,
}

// Default aliases kept for existing callers and tests.
var (
	darkPalette  = frostedPalette
	lightPalette = porcelainPalette
)

var frostedColors = colors{
	id:           themeFrosted,
	light:        false,
	caption:      gfx.RGB24(0x111018),
	panelBG:      gfx.RGB24(0x15141e),
	canvasBG:     gfx.RGB24(0x181721),
	headerBG:     gfx.RGB24(0x1e1d29),
	codeBG:       gfx.RGB24(0x12111a),
	rule:         gfx.RGB24(0x2d2c3d),
	selectedBG:   gfx.RGB24(0x2a2433),
	hover:        gfx.RGB24(0x252433),
	ink:          gfx.RGB24(0xf4f3f9),
	secondary:    gfx.RGB24(0xbab8cc),
	subtle:       gfx.RGB24(0x88869e),
	initialInk:   gfx.RGB24(0x12111a),
	blue:         gfx.RGB24(0xff7d63),
	mint:         gfx.RGB24(0x4be3a0),
	red:          gfx.RGB24(0xf76d82),
	amber:        gfx.RGB24(0xf7c05c),
	renamed:      gfx.RGB24(0x7cb6ff),
	primaryBG:    gfx.RGB24(0xf05c40),
	primaryFG:    gfx.RGB24(0xffffff),
	primaryHover: gfx.RGB24(0xff7257),
	ambientLeft:  gfx.RGB24(0xf26449).WithAlpha(0.16),
	ambientRight: gfx.RGB24(0x5c8cf5).WithAlpha(0.11),
	diffAddBG:    gfx.RGB24(0x4be3a0).WithAlpha(0.11),
	diffDelBG:    gfx.RGB24(0xf76d82).WithAlpha(0.12),
	hatch:        gfx.RGB24(0x88869e).WithAlpha(0.22),
	folderFill:   gfx.RGB24(0x2a2233),
	folderStroke: gfx.RGB24(0xff8e78),
	bandShadow:   gfx.RGB24(0x06050c).WithAlpha(0.32),
	windowBorder: gfx.RGB24(0x2d2c3d),
	syntax: syntaxPalette{
		keyword: gfx.RGB24(0xff947d),
		str:     gfx.RGB24(0x82e6b5),
		comment: gfx.RGB24(0x7a7894),
		number:  gfx.RGB24(0xf7cc7d),
		typ:     gfx.RGB24(0x94c1ff),
		prefix:  gfx.RGB24(0x8e8ca6),
	},
	palette: frostedPalette,
}

var sculpturalColors = colors{
	id:           themeSculptural,
	light:        false,
	caption:      gfx.RGB24(0x161618),
	panelBG:      gfx.RGB24(0x1b1b1d),
	canvasBG:     gfx.RGB24(0x202022),
	headerBG:     gfx.RGB24(0x262629),
	codeBG:       gfx.RGB24(0x18181a),
	rule:         gfx.RGB24(0x323236),
	selectedBG:   gfx.RGB24(0x2e2e33),
	hover:        gfx.RGB24(0x2a2a2e),
	ink:          gfx.RGB24(0xf5f5f7),
	secondary:    gfx.RGB24(0xb0b0b5),
	subtle:       gfx.RGB24(0x828287),
	initialInk:   gfx.RGB24(0x141416),
	blue:         gfx.RGB24(0xff7254),
	mint:         gfx.RGB24(0x30d158),
	red:          gfx.RGB24(0xff5a52),
	amber:        gfx.RGB24(0xf5b82e),
	renamed:      gfx.RGB24(0x58a6ff),
	primaryBG:    gfx.RGB24(0xf2f2f5),
	primaryFG:    gfx.RGB24(0x141416),
	primaryHover: gfx.RGB24(0xffffff),
	diffAddBG:    gfx.RGB24(0x30d158).WithAlpha(0.11),
	diffDelBG:    gfx.RGB24(0xff5a52).WithAlpha(0.12),
	hatch:        gfx.RGB24(0x828287).WithAlpha(0.24),
	folderFill:   gfx.RGB24(0x2d2d32),
	folderStroke: gfx.RGB24(0xb8b8be),
	bandShadow:   gfx.RGB24(0x000000).WithAlpha(0.28),
	windowBorder: gfx.RGB24(0x323236),
	syntax: syntaxPalette{
		keyword: gfx.RGB24(0xff856c),
		str:     gfx.RGB24(0x6ee08d),
		comment: gfx.RGB24(0x7c7c82),
		number:  gfx.RGB24(0xffd479),
		typ:     gfx.RGB24(0x70b7ff),
		prefix:  gfx.RGB24(0x8e8e94),
	},
	palette: sculpturalPalette,
}

var porcelainColors = colors{
	id:           themePorcelain,
	light:        true,
	caption:      gfx.RGB24(0xf1f0ec),
	panelBG:      gfx.RGB24(0xf7f6f3),
	canvasBG:     gfx.RGB24(0xffffff),
	headerBG:     gfx.RGB24(0xf5f4f0),
	codeBG:       gfx.RGB24(0xf6f5f1),
	rule:         gfx.RGB24(0xe3e0d9),
	selectedBG:   gfx.RGB24(0xfbece8),
	hover:        gfx.RGB24(0xedeae4),
	ink:          gfx.RGB24(0x1a1816),
	secondary:    gfx.RGB24(0x524e48),
	subtle:       gfx.RGB24(0x7e7971),
	initialInk:   gfx.RGB24(0x1a1816),
	blue:         gfx.RGB24(0xd9462b),
	mint:         gfx.RGB24(0x128051),
	red:          gfx.RGB24(0xc42b40),
	amber:        gfx.RGB24(0xb4690e),
	renamed:      gfx.RGB24(0x2563c4),
	primaryBG:    gfx.RGB24(0x1c1917),
	primaryFG:    gfx.RGB24(0xffffff),
	primaryHover: gfx.RGB24(0x332e2a),
	ambientLeft:  gfx.RGB24(0xd9462b).WithAlpha(0.08),
	ambientRight: gfx.RGB24(0x2563c4).WithAlpha(0.04),
	diffAddBG:    gfx.RGB24(0x128051).WithAlpha(0.085),
	diffDelBG:    gfx.RGB24(0xc42b40).WithAlpha(0.085),
	hatch:        gfx.RGB24(0x9a948a).WithAlpha(0.32),
	folderFill:   gfx.RGB24(0xfae7e2),
	folderStroke: gfx.RGB24(0xd9462b),
	bandShadow:   gfx.RGB24(0x1a1816).WithAlpha(0.05),
	windowBorder: gfx.RGB24(0xdcd8d0),
	syntax: syntaxPalette{
		keyword: gfx.RGB24(0xbd3c24),
		str:     gfx.RGB24(0x167549),
		comment: gfx.RGB24(0x8f8a82),
		number:  gfx.RGB24(0xa6620a),
		typ:     gfx.RGB24(0x2057b0),
		prefix:  gfx.RGB24(0x7e7971),
	},
	palette: porcelainPalette,
}

var paperColors = colors{
	id:           themePaper,
	light:        true,
	caption:      gfx.RGB24(0xebe7de),
	panelBG:      gfx.RGB24(0xf4f0e7),
	canvasBG:     gfx.RGB24(0xfcfaf5),
	headerBG:     gfx.RGB24(0xf0ece2),
	codeBG:       gfx.RGB24(0xf3efe5),
	rule:         gfx.RGB24(0xddd7ca),
	selectedBG:   gfx.RGB24(0xf5e8e2),
	hover:        gfx.RGB24(0xe8e2d5),
	ink:          gfx.RGB24(0x24201b),
	secondary:    gfx.RGB24(0x575046),
	subtle:       gfx.RGB24(0x82796c),
	initialInk:   gfx.RGB24(0x24201b),
	blue:         gfx.RGB24(0xc9472a),
	mint:         gfx.RGB24(0x23784c),
	red:          gfx.RGB24(0xb83742),
	amber:        gfx.RGB24(0xa86b14),
	renamed:      gfx.RGB24(0x2c629e),
	primaryBG:    gfx.RGB24(0xc9472a),
	primaryFG:    gfx.RGB24(0xfcfaf5),
	primaryHover: gfx.RGB24(0xb33b20),
	diffAddBG:    gfx.RGB24(0x23784c).WithAlpha(0.085),
	diffDelBG:    gfx.RGB24(0xb83742).WithAlpha(0.085),
	hatch:        gfx.RGB24(0x9a9080).WithAlpha(0.32),
	folderFill:   gfx.RGB24(0xf2dfd6),
	folderStroke: gfx.RGB24(0xc9472a),
	bandShadow:   gfx.RGB24(0x24201b).WithAlpha(0.05),
	windowBorder: gfx.RGB24(0xd4cdbe),
	syntax: syntaxPalette{
		keyword: gfx.RGB24(0xb33f25),
		str:     gfx.RGB24(0x256e47),
		comment: gfx.RGB24(0x948b7e),
		number:  gfx.RGB24(0x9e650e),
		typ:     gfx.RGB24(0x275c8f),
		prefix:  gfx.RGB24(0x82796c),
	},
	palette: paperPalette,
}

// Default dark and light presets kept as pointers to the primary dark/light themes.
var (
	darkColors  = frostedColors
	lightColors = porcelainColors
)

func colorsForTheme(id themeID) *colors {
	switch id {
	case themeSculptural:
		return &sculpturalColors
	case themePorcelain:
		return &porcelainColors
	case themePaper:
		return &paperColors
	default:
		return &frostedColors
	}
}

func (p preferences) themeID() themeID {
	if p.Theme.valid() && p.Theme.isLight() == p.Light {
		return p.Theme
	}
	if p.Light {
		return themePorcelain
	}
	return themeFrosted
}

func (p preferences) colors() *colors {
	return colorsForTheme(p.themeID())
}

func paintColors() *colors {
	bg := ui.PageTheme().Background
	switch bg {
	case porcelainColors.canvasBG:
		return &porcelainColors
	case paperColors.canvasBG:
		return &paperColors
	case sculpturalColors.canvasBG:
		return &sculpturalColors
	default:
		return &frostedColors
	}
}

func scaled(size float32) float32 { return ui.PageTheme().Metrics.ScaledText(size) }

func (p preferences) theme() gfx.Theme {
	c := p.colors()
	t := gfx.DarkThemeBlue()
	if c.light {
		t = gfx.LightThemeBlue()
	}
	t.Tooltip = gfx.TooltipStyle{
		Background: c.canvasBG,
		Text:       c.ink,
		Border:     c.rule,
		BorderSize: 1,
	}
	t.Background, t.Foreground, t.MutedForeground = c.canvasBG, c.ink, c.subtle
	t.Card, t.Popover, t.Border, t.Input = c.panelBG, c.headerBG, c.rule, c.rule
	t.Muted, t.Hover, t.Accent, t.AccentForeground = c.headerBG, c.hover, c.selectedBG, c.ink
	return t.WithPrimary(c.primaryBG, c.primaryFG).WithRadius(7).WithTextScale(float32(p.Scale) / 100)
}

func drawAmbientGlow(d *ui.DrawContext, c *colors) {
	if c.ambientLeft.Alpha > 0 {
		w := min(d.Rect.Width*0.58, 560)
		d.Canvas.FillGradient(gfx.Rect{X: d.Rect.X, Y: d.Rect.Y, Width: w, Height: d.Rect.Height}, 0, 90, []gfx.GradientStop{
			gfx.Stop(0, c.ambientLeft),
			gfx.Stop(1, gfx.Color{}),
		})
	}
	if c.ambientRight.Alpha > 0 {
		w := min(d.Rect.Width*0.42, 420)
		d.Canvas.FillGradient(gfx.Rect{X: d.Rect.Right() - w, Y: d.Rect.Y, Width: w, Height: d.Rect.Height}, 0, 90, []gfx.GradientStop{
			gfx.Stop(0, gfx.Color{}),
			gfx.Stop(1, c.ambientRight),
		})
	}
}

func heading() ui.Box {
	return ui.Row().Height(headerHeight).Shrink(0).Background(paintColors().headerBG).Items(ui.Center).PadX(12).Gap(8)
}

func separator() { ui.Column().Size(1, 16).Shrink(0).Background(paintColors().rule) }

func tool(label string, icon gfx.Icon, compact bool) ui.Box {
	b := ui.Button(label).Ghost().Icon(icon).Height(30).Shrink(0).Radius(7).FontSize(scaled(13)).Color(paintColors().secondary)
	if compact {
		return b.IconOnly().Width(32).Tooltip(label)
	}
	return b.PadX(9)
}
