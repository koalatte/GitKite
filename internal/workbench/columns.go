package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Zero means automatic. Keep preferred widths separate from the clamped
// layout so a temporary resize or a hidden side pane never loses them.
type columnWidths struct{ refs, graph, author, date float32 }
type columnSettings struct {
	preferred     columnWidths
	active        string
	origin, start float32
}

func (settings *columnSettings) layout(width float32, automaticGraph float32) columnWidths {
	pref := settings.preferred
	result := columnWidths{refs: min(158, max(78, width*0.19)), graph: automaticGraph}
	if width >= 445 && width-result.graph-result.refs >= 240 {
		result.date = 106
	}
	if width >= 655 && width-result.graph-result.refs >= 360 {
		result.author = 95
	}
	// Leave room for the message and the search button in every layout.
	remaining := width - 29 - 16 - 92
	if result.date > 0 {
		remaining -= 8
	}
	if result.author > 0 {
		remaining -= 8
	}
	if pref.refs > 0 {
		result.refs = pref.refs
	}
	if pref.graph > 0 {
		result.graph = pref.graph
	}
	if result.date > 0 && pref.date > 0 {
		result.date = pref.date
	}
	if result.author > 0 && pref.author > 0 {
		result.author = pref.author
	}
	overflow := max(0, result.refs+result.graph+result.author+result.date-remaining)
	for _, entry := range []struct {
		value   *float32
		minimum float32
	}{{&result.date, 68}, {&result.author, 55}, {&result.refs, 68}, {&result.graph, 50}} {
		delta := min(overflow, max(0, *entry.value-entry.minimum))
		*entry.value -= delta
		overflow -= delta
	}
	return result
}

func (s *columnSettings) divider(label string, preferred *float32, value, minimum, extra, direction float32) {
	ui.Key(label)
	id := ui.ID()
	grip := ui.Row().Size(8, headerHeight).Shrink(0).HitWith(id, label, gfx.HitOptions{Role: gfx.RoleSlider, Cursor: gfx.PointerCursorResizeHorizontal})
	canvas := ui.CurrentFrame().Surface
	if event, ok := canvas.PointerOn(id); ok {
		switch {
		case event.Kind == gfx.PointerDown && event.Button <= gfx.PointerButtonPrimary && event.ClickCount == 2:
			*preferred = 0
			s.active = ""
			canvas.Consume()
			ui.CurrentFrame().RequestRelayout()
		case event.Kind == gfx.PointerDown && event.Button <= gfx.PointerButtonPrimary:
			s.active, s.origin, s.start = label, event.X, value
			canvas.Consume()
		case event.Kind == gfx.PointerMove && s.active == label:
			*preferred = max(minimum, min(value+extra, s.start+(event.X-s.origin)*direction))
			canvas.Consume()
			ui.CurrentFrame().RequestRelayout()
		case event.Kind == gfx.PointerUp && s.active == label:
			s.active = ""
			canvas.Consume()
		}
	}
	line, thickness := subtle.WithAlpha(0.48), float32(1)
	if canvas.Hovered() == id || s.active == label {
		line, thickness = blue, 2
	}
	grip.Center().Children(func() { ui.Row().Size(thickness, 20).Background(line) })
}

func (s *columnSettings) header(c columnWidths, width float32, search *commitSearch) {
	extra := width - 29 - 16 - 92 - c.refs - c.graph
	if c.author > 0 {
		extra -= c.author + 8
	}
	if c.date > 0 {
		extra -= c.date + 8
	}
	heading().PadLeft(11).PadRight(18).Gap(0).Children(func() {
		ui.Text("分支 / 标签").Width(c.refs).Shrink(0).FontSize(12).Color(secondary)
		s.divider("调整分支标签列宽", &s.preferred.refs, c.refs, 68, extra, 1)
		ui.Text("提交图").Width(c.graph).Shrink(0).FontSize(12).Color(secondary)
		s.divider("调整提交图列宽", &s.preferred.graph, c.graph, 50, extra, 1)
		ui.Text("提交信息").Width(0).Grow(1).Ellipsis().FontSize(12).Color(secondary)
		if tool("搜索提交信息", searchIcon, true).Size(24, 24).Tooltip("搜索提交信息或作者  Ctrl+F").Clicked() {
			search.toggle()
		}
		if c.author > 0 {
			s.divider("调整作者列宽", &s.preferred.author, c.author, 55, extra, -1)
			ui.Text("作者").Width(c.author).Shrink(0).FontSize(12).Color(secondary)
		}
		if c.date > 0 {
			s.divider("调整时间列宽", &s.preferred.date, c.date, 68, extra, -1)
			ui.Text("时间").Width(c.date).Shrink(0).TextEnd().FontSize(12).Color(secondary)
		}
	})
}
