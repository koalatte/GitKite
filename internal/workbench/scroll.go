package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func scrollbars(area ui.Box, label string) ui.Box {
	return area.AlwaysScrollbars().ScrollbarSize(10).ScrollbarLabels(label+"垂直滚动条", label+"水平滚动条")
}

// Viva releases scroll areas when their view disappears. Store only the offsets.
type scrollPosition struct {
	x, y       float32
	activation int
}

func (p *scrollPosition) track(area ui.Box, activation int) {
	state := area.ScrollState()
	if p.activation != activation {
		p.activation = activation
		state.ScrollTo(p.y)
		state.ScrollToX(p.x)
		ui.CurrentFrame().RequestRelayout()
		return
	}
	if p.x != state.OffsetX {
		ui.CurrentFrame().RequestRelayout()
	}
	p.x, p.y = state.OffsetX, state.Offset
}

// A horizontal scroll moves text inside its cell while adjacent columns stay put.
func scrollingText(text string, width, offset float32, mono bool, fg gfx.Color) {
	ui.Row().Width(0).Grow(1).Clip().Items(ui.Center).Children(func() {
		t := ui.Text(text).Width(width).Shrink(0).MarginLeft(-offset).FontSize(13).Color(fg)
		if mono {
			t.Mono().FontSize(12)
		}
	})
}
