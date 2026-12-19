package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	titleHeight  = 40
	headerHeight = 32
	rowHeight    = 32
	handleWidth  = 6
)

var (
	caption    = gfx.RGB24(0x10141c)
	canvasBG   = gfx.RGB24(0x11151d)
	panelBG    = gfx.RGB24(0x171c26)
	headerBG   = gfx.RGB24(0x1d2430)
	rule       = gfx.RGB24(0x2b3443)
	selectedBG = gfx.RGB24(0x213752)
	ink        = gfx.RGB24(0xe3e9f3)
	secondary  = gfx.RGB24(0xb7c3d5)
	subtle     = gfx.RGB24(0x9aaabf)
	blue       = gfx.RGB24(0x70b4ff)
	mint       = gfx.RGB24(0x5bd9b2)
	red        = gfx.RGB24(0xff8c96)
	amber      = gfx.RGB24(0xedaf69)
	palette    = []uint32{
		0x17dcf5, 0x278aff, 0xa349ff, 0xe236ff, 0xff3297,
		0xff454f, 0xff782b, 0xffcf29, 0x9bdc39, 0x22d997,
	}
)

func workbenchTheme() gfx.Theme {
	t := gfx.DarkThemeBlue().WithPrimary(blue, caption).WithRadius(5)
	t.Background, t.Foreground, t.MutedForeground = canvasBG, ink, subtle
	t.Card, t.Popover, t.Border, t.Input = panelBG, headerBG, rule, rule
	t.Muted, t.Hover, t.Accent, t.AccentForeground = headerBG, gfx.RGB24(0x263040), selectedBG, ink
	return t
}

func heading() ui.Box {
	return ui.Row().Height(headerHeight).Shrink(0).Background(headerBG).Items(ui.Center).PadX(12).Gap(8)
}

func separator() { ui.Column().Size(1, 17).Shrink(0).Background(rule) }

func tool(label string, icon gfx.Icon, compact bool) ui.Box {
	b := ui.Button(label).Ghost().Icon(icon).Height(30).Shrink(0).FontSize(13).Color(secondary)
	if compact {
		return b.IconOnly().Width(32).Tooltip(label)
	}
	return b.PadX(9)
}
