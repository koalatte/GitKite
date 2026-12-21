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

type colors struct {
	caption, canvasBG, panelBG, headerBG, rule, selectedBG gfx.Color
	ink, secondary, subtle, blue, mint, red, amber, hover  gfx.Color
	folderFill, folderStroke, bandShadow, windowBorder     gfx.Color
	palette                                                []uint32
}

var darkColors = colors{
	caption:      gfx.RGB24(0x10141c),
	canvasBG:     gfx.RGB24(0x11151d),
	panelBG:      gfx.RGB24(0x171c26),
	headerBG:     gfx.RGB24(0x1d2430),
	rule:         gfx.RGB24(0x2b3443),
	selectedBG:   gfx.RGB24(0x213752),
	ink:          gfx.RGB24(0xe3e9f3),
	secondary:    gfx.RGB24(0xb7c3d5),
	subtle:       gfx.RGB24(0x9aaabf),
	blue:         gfx.RGB24(0x70b4ff),
	mint:         gfx.RGB24(0x5bd9b2),
	red:          gfx.RGB24(0xff8c96),
	amber:        gfx.RGB24(0xedaf69),
	hover:        gfx.RGB24(0x263040),
	folderFill:   gfx.RGB24(0x203b56),
	folderStroke: gfx.RGB24(0x73bded),
	bandShadow:   gfx.RGB24(0x000000).WithAlpha(0.36),
	windowBorder: gfx.RGB24(0x10141c),
	palette:      darkPalette,
}

var lightColors = colors{
	caption: gfx.RGB24(0xe9eef5), canvasBG: gfx.RGB24(0xffffff),
	panelBG: gfx.RGB24(0xf6f8fb), headerBG: gfx.RGB24(0xedf1f7),
	rule: gfx.RGB24(0xced7e3), selectedBG: gfx.RGB24(0xd9eaff),
	ink: gfx.RGB24(0x172236), secondary: gfx.RGB24(0x36465c),
	subtle: gfx.RGB24(0x53647a), blue: gfx.RGB24(0x075eb8),
	mint: gfx.RGB24(0x007654), red: gfx.RGB24(0xb6223b),
	amber: gfx.RGB24(0xc96a00), hover: gfx.RGB24(0xe2eaf3),
	folderFill: gfx.RGB24(0xdcebfb), folderStroke: gfx.RGB24(0x2f7bc9),
	bandShadow:   gfx.RGB24(0x172236).WithAlpha(0.06),
	windowBorder: gfx.RGB24(0xced7e3),
	palette:      lightPalette,
}

func (p preferences) colors() *colors {
	if p.Light {
		return &lightColors
	}
	return &darkColors
}

func paintColors() *colors {
	if ui.PageTheme().Background == lightColors.canvasBG {
		return &lightColors
	}
	return &darkColors
}

func scaled(size float32) float32 { return ui.PageTheme().Metrics.ScaledText(size) }

var darkPalette = []uint32{
	0x17dcf5, 0x278aff, 0xa349ff, 0xe236ff, 0xff3297,
	0xff454f, 0xff782b, 0xffcf29, 0x9bdc39, 0x22d997,
}

var lightPalette = []uint32{
	0x0097b2, 0x1967d2, 0x7c3aed, 0xb423d6, 0xd61f69,
	0xd92d3a, 0xd95814, 0xb58500, 0x5a9e1a, 0x0e9f6e,
}

func (p preferences) theme() gfx.Theme {
	c, t := darkColors, gfx.DarkThemeBlue()
	if p.Light {
		c, t = lightColors, gfx.LightThemeBlue()
		t.Tooltip = gfx.TooltipStyle{Background: c.canvasBG, Text: c.ink, Border: c.rule, BorderSize: 1}
	}
	t.Background, t.Foreground, t.MutedForeground = c.canvasBG, c.ink, c.subtle
	t.Card, t.Popover, t.Border, t.Input = c.panelBG, c.headerBG, c.rule, c.rule
	t.Muted, t.Hover, t.Accent, t.AccentForeground = c.headerBG, c.hover, c.selectedBG, c.ink
	return t.WithPrimary(c.blue, c.canvasBG).WithRadius(5).WithTextScale(float32(p.Scale) / 100)
}

func heading() ui.Box {
	return ui.Row().Height(headerHeight).Shrink(0).Background(paintColors().headerBG).Items(ui.Center).PadX(12).Gap(8)
}

func separator() { ui.Column().Size(1, 17).Shrink(0).Background(paintColors().rule) }

func tool(label string, icon gfx.Icon, compact bool) ui.Box {
	b := ui.Button(label).Ghost().Icon(icon).Height(30).Shrink(0).FontSize(scaled(13)).Color(paintColors().secondary)
	if compact {
		return b.IconOnly().Width(32).Tooltip(label)
	}
	return b.PadX(9)
}
