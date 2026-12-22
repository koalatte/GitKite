package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

// Zero means automatic. Keep preferred widths separate from the clamped
// layout so a temporary resize or a hidden side pane never loses them.
type columnWidths struct{ refs, graph, author, date, sha float32 }

type columnHandle struct {
	preferred                        *float32
	value, minimum, extra, direction float32
	handlers                         ui.Handlers
	prepared                         bool
}

type columnSettings struct {
	preferred                        columnWidths
	handles                          [5]columnHandle
	active                           string
	origin, start                    float32
	hideRefs, hideGraph, hideMessage bool
	showAuthor, showDate, showSHA    bool
}

const (
	headerButton = 26
	headerGap    = 4
	historyLeft  = 11
	historyRight = 12
)

func (c columnWidths) occupied() float32 {
	total := float32(historyLeft + historyRight)
	for _, w := range []float32{c.refs, c.graph, c.author, c.date, c.sha} {
		if w > 0 {
			total += w + 8
		}
	}
	return total
}

func (s *columnSettings) minimumMessage() float32 {
	if s.hideMessage {
		return 0
	}
	return 90
}

func (s *columnSettings) layout(width, dateWidth float32) columnWidths {
	var c columnWidths
	if !s.hideRefs {
		c.refs = min(158, max(78, width*0.19))
	}
	if s.showDate {
		c.date = max(68, dateWidth)
	}
	if s.showAuthor {
		c.author = 95
	}
	if s.showSHA {
		c.sha = 70
	}
	if !s.hideGraph {
		c.graph = min(320, max(96, (width-c.author-c.date-c.sha)*0.4))
	}
	for _, col := range []struct {
		width *float32
		pref  float32
	}{
		{&c.refs, s.preferred.refs}, {&c.graph, s.preferred.graph}, {&c.author, s.preferred.author}, {&c.date, s.preferred.date}, {&c.sha, s.preferred.sha},
	} {
		if *col.width > 0 && col.pref > 0 {
			*col.width = col.pref
		}
	}
	// Give the subject and timestamp room before clipping the automatic graph.
	if s.preferred.graph == 0 && c.graph > 0 && c.date > 0 && !s.hideMessage {
		shortage := max(0, c.occupied()+175-width)
		c.graph = max(78, c.graph-shortage)
	}
	overflow := c.occupied() + s.minimumMessage() - width
	for _, entry := range []struct {
		value   *float32
		minimum float32
	}{
		{&c.author, 55}, {&c.refs, 60}, {&c.date, 68}, {&c.graph, 44}, {&c.sha, 58},
	} {
		if overflow <= 0 {
			break
		}
		delta := min(overflow, max(0, *entry.value-entry.minimum))
		*entry.value -= delta
		overflow -= delta
	}
	for _, col := range []*float32{&c.author, &c.date, &c.refs} {
		if overflow > 0 && *col > 0 {
			overflow -= *col + 8
			*col = 0
		}
	}
	return c
}

func (s *columnSettings) divider(slot int, label string, preferred *float32, value, minimum, extra, direction float32, menu func(*ui.MenuItems)) {
	h := &s.handles[slot]
	h.preferred = preferred
	h.value, h.minimum, h.extra, h.direction = value, minimum, extra, direction
	if !h.prepared {
		h.prepared = true
		h.handlers = ui.Handlers{
			Role:   gfx.RoleSlider,
			Cursor: gfx.PointerCursorResizeHorizontal,
			Pointer: func(e gfx.PointerEvent) gfx.EventResult {
				switch e.Kind {
				case gfx.PointerDown:
					if e.Button > gfx.PointerButtonPrimary {
						return gfx.EventResult{}
					}
					if e.ClickCount == 2 {
						*h.preferred = 0
						s.active = ""
						return gfx.EventResult{Handled: true, Repaint: true}
					}
					s.active, s.origin, s.start = label, e.X, h.value
					return gfx.EventResult{Handled: true, Repaint: true}
				case gfx.PointerMove:
					if s.active != label {
						return gfx.EventResult{}
					}
					next := max(h.minimum, min(h.value+h.extra, s.start+(e.X-s.origin)*h.direction))
					changed := next != *h.preferred
					if changed {
						*h.preferred = next
					}
					return gfx.EventResult{Handled: true, Repaint: changed}
				case gfx.PointerUp:
					if s.active != label {
						return gfx.EventResult{}
					}
					s.active = ""
					return gfx.EventResult{Handled: true, Repaint: true}
				}
				return gfx.EventResult{}
			},
		}
	}
	ui.Key(label)
	grip := ui.Control(label, &h.handlers).Size(8, headerHeight).Shrink(0)
	id := grip.N().ID
	c := paintColors()
	active := s.active == label
	grip.Draw(func(dc *ui.DrawContext) {
		progress := float32(1)
		if !active {
			target := float32(0)
			if dc.Canvas.Hovered() == id {
				target = 1
			}
			progress = dc.Canvas.Animate(id, 0, target, gfx.DefaultMotion())
		}
		if progress <= 0.01 {
			return
		}
		thickness := 1.5 * progress
		dc.Canvas.Rounded(dc.Rect.Centered(thickness, 16), thickness/2, c.blue.WithAlpha(0.8*progress))
	})
	ui.ContextMenu(grip, menu)
}

func (h *historyPage) header(w *workspace, c columnWidths, width float32) {
	s := &w.columns
	options := func(menu *ui.MenuItems) {
		s.options(w, menu)
		menu.Separator()
		for _, item := range []struct {
			label string
			order history.Order
		}{{w.tr("时间优先"), history.DateOrder}, {w.tr("拓扑优先"), history.TopoOrder}} {
			active := w.current.order == item.order
			if menu.Item(item.label).Checked(active).Disabled(w.writing).Clicked() && !active {
				id := h.selected().ID
				ui.After(func() {
					w.current.order = item.order
					w.reload(id)
				})
			}
		}
	}
	extra := width - c.occupied() - s.minimumMessage()
	// The search button shares the last heading's space, never the rows below.
	labels := c
	switch {
	case c.sha > 0:
		labels.sha -= headerGap + headerButton
	case c.date > 0:
		labels.date -= headerGap + headerButton
	case c.author > 0:
		labels.author -= headerGap + headerButton
	}
	ui.Key("提交历史表头")
	header := ui.Row().Height(headerHeight).Shrink(0).Background(paintColors().canvasBG).Items(ui.Center).PadLeft(historyLeft).PadRight(historyRight).Gap(0).
		HitWith(ui.ID(), w.tr("提交历史表头"), gfx.HitOptions{Role: gfx.RoleColumnHeader}).
		Draw(func(dc *ui.DrawContext) {
			dc.Canvas.Fill(gfx.Rect{X: dc.Rect.X, Y: dc.Rect.Bottom() - 1, Width: dc.Rect.Width, Height: 1}, paintColors().rule.WithAlpha(0.65))
		})
	header.Children(func() {
		if c.refs > 0 {
			ui.Text(w.tr("分支 / 标签")).Width(c.refs).Shrink(0).FontSize(scaled(12)).Color(paintColors().secondary).Ellipsis()
			s.divider(0, w.tr("调整分支标签列宽"), &s.preferred.refs, c.refs, 60, extra, 1, options)
		}
		if c.graph > 0 {
			ui.Text(w.tr("提交图")).Width(c.graph).Shrink(0).FontSize(scaled(12)).Color(paintColors().secondary)
			s.divider(1, w.tr("调整提交图列宽"), &s.preferred.graph, c.graph, 44, extra, 1, options)
		}
		if s.hideMessage {
			ui.Spacer()
		} else {
			ui.Text(w.tr("提交信息")).Width(0).Grow(1).Ellipsis().FontSize(scaled(12)).Color(paintColors().secondary)
		}
		if c.author > 0 {
			s.divider(2, w.tr("调整作者列宽"), &s.preferred.author, c.author, 55, extra, -1, options)
			ui.Text(w.tr("作者")).Width(labels.author).Shrink(0).FontSize(scaled(12)).Color(paintColors().secondary).Ellipsis()
		}
		if c.date > 0 {
			s.divider(3, w.tr("调整时间列宽"), &s.preferred.date, c.date, 68, extra, -1, options)
			ui.Text(w.tr("时间")).Width(labels.date).Shrink(0).FontSize(scaled(12)).Color(paintColors().secondary).Ellipsis()
		}
		if c.sha > 0 {
			s.divider(4, w.tr("调整 SHA 列宽"), &s.preferred.sha, c.sha, 58, extra, -1, options)
			ui.Text("SHA").Width(labels.sha).Shrink(0).FontSize(scaled(12)).Color(paintColors().secondary).Ellipsis()
		}
		ui.Row().Width(headerGap).Shrink(0)
		if tool(w.tr("搜索提交信息"), searchIcon, true).Size(headerButton, headerButton).Tooltip(w.tr("搜索提交  Ctrl+F")).Clicked() {
			if h.search.open {
				h.closeSearch()
				ui.CurrentFrame().RequestRelayout()
			} else {
				h.search.toggle()
			}
		}
	})
	ui.ContextMenu(header, options)
}

func (s *columnSettings) options(w *workspace, menu *ui.MenuItems) {
	columns := []struct {
		label   string
		flag    *bool
		visible bool
	}{
		{w.tr("分支 / 标签"), &s.hideRefs, !s.hideRefs}, {w.tr("提交图"), &s.hideGraph, !s.hideGraph},
		{w.tr("提交信息"), &s.hideMessage, !s.hideMessage}, {w.tr("作者"), &s.showAuthor, s.showAuthor},
		{w.tr("时间"), &s.showDate, s.showDate}, {"SHA", &s.showSHA, s.showSHA},
	}
	count := 0
	for _, col := range columns {
		if col.visible {
			count++
		}
	}
	for _, col := range columns {
		if menu.Item(col.label).Checked(col.visible).Disabled(col.visible && count == 1).Clicked() {
			*col.flag = !*col.flag
			ui.CurrentFrame().RequestRelayout()
		}
	}
	menu.Separator()
	if menu.Item(w.tr("恢复默认列")).Clicked() {
		*s = w.prefs.defaultColumns()
		ui.CurrentFrame().RequestRelayout()
	}
}
