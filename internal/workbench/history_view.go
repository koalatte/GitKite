package workbench

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/graph"
	"gitkite/internal/history"
)

type historyPage struct {
	paging                        historyPaging
	layout                        graph.Layout
	measured                      int
	repo                          string
	diff                          *diffView
	scroll                        scrollPosition
	subjectWidth                  float32
	photoKeys                     []string
	commits                       []history.Commit
	rows                          []graph.Row
	positions                     map[string]int
	children                      map[string][]string
	comparison                    *comparison
	list                          ui.ListState
	panel                         *detailPanel
	lanes, first, previous, count int
	laneDragging                  bool
	laneGrab                      float32
	initialLanes                  int
	bounds                        gfx.Rect
	search                        commitSearch
	trail                         []string
	cursor                        int
	action                        actionDialog
}

func (w *workspace) historyView(commits []history.Commit, read detailReader) func() {
	h := &historyPage{
		trail:    []string{commits[0].ID},
		action:   newActionDialog(),
		children: make(map[string][]string),
		repo:     w.current.path, diff: newDiffView(),
		positions: make(map[string]int, len(commits)),
		panel:     newDetailPanel(w.current.path, read), previous: -1,
	}
	h.appendCommits(commits, &w.avatars)
	h.paging.more = len(commits) == history.PageSize
	if h.paging.more {
		h.paging.count = ui.NewEffectKeyed(countHistory)
	}
	// Keep the column stable while scrolling. Expand it only for an explicit
	// pan or selection outside the compact initial range.
	for _, row := range h.rows[:min(32, len(h.rows))] {
		h.initialLanes = max(h.initialLanes, row.Lane+1)
		for _, edge := range row.Links {
			h.initialLanes = max(h.initialLanes, edge.Lane+1)
		}
	}
	h.list.Label = func(i int) string { return h.commits[i].Subject }
	return func() { h.view(w) }
}

func (h *historyPage) appendCommits(commits []history.Commit, avatars *avatarBook) {
	for _, c := range commits {
		h.photoKeys = append(h.photoKeys, avatars.path(c.Email))
		h.positions[c.ID] = len(h.rows)
		for _, parent := range c.Parents {
			h.children[parent] = append(h.children[parent], c.ID)
		}
		row := h.layout.Next(c.ID, c.Parents)
		h.rows = append(h.rows, row)
		h.lanes = max(h.lanes, row.Lane+1)
		for _, edge := range row.Links {
			h.lanes = max(h.lanes, edge.Lane+1)
		}
	}
	h.commits = append(h.commits, commits...)
}

func (h *historyPage) selected() history.Commit { return h.commits[max(0, h.list.Selected())] }

func (h *historyPage) locate(id string, w *workspace) {
	h.paging.stopJump()
	h.search.awaitFirst = false
	pos, ok := h.positions[id]
	if !ok {
		if id != "" && h.paging.more {
			h.endComparison()
			h.paging.target, h.paging.from = id, h.selected().ID
			h.paging.paused = false
			w.nav.message = ""
			ui.CurrentFrame().RequestRelayout()
			return
		}
		w.messages.Show("目标超出已加载范围", "", ui.ToastInfo)
		return
	}
	h.endComparison()
	h.scroll = scrollPosition{activation: w.activation}
	h.list.Select(pos)
	h.list.ScrollTo(pos, ui.ListCenter)
	w.nav.message, w.nav.browsing = "", ""
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) view(w *workspace) {
	h.updatePaging(w)
	bounds := ui.PageBounds()
	if bounds != h.bounds {
		h.bounds = bounds
		ui.CurrentFrame().RequestRelayout()
	}
	width := bounds.Width
	if !w.writing && ui.Shortcut(ui.Primary, "f") {
		h.closeDiff()
		h.search.open, h.search.focus = true, true
	}
	if !w.writing && ui.Shortcut(ui.Primary|ui.Shift, "f") {
		w.hideDetail = false
		h.panel.search.open, h.panel.search.focus = true, true
	}
	if (h.diff.key.id != "" || h.comparison != nil) && ui.Shortcut(0, "escape") {
		if h.diff.key.id != "" {
			h.closeDiff()
		} else {
			h.endComparison()
		}
	}
	if id := h.selected().ID; h.trail[h.cursor] != id {
		h.trail = append(h.trail[:h.cursor+1], id)
		if len(h.trail) > 200 {
			h.trail = h.trail[1:]
		}
		h.cursor = len(h.trail) - 1
	}
	h.toolbar(w, width)
	ui.Divider()
	ui.Row().Height(0).Grow(1).Children(func() {
		if w.nav.visible(width) {
			side := min(w.leftSplit.Pos, width-342)
			ui.Column().Width(side).FillHeight().Shrink(0).Background(panelBG).Children(func() { w.sidebar(h) })
			ui.Splitter(&w.leftSplit).SplitterThickness(handleWidth).Mins(172, 336).Maxs(360, 0)
			width -= side + handleWidth
		}
		ui.Part("history")
		ui.Column().Width(0).Grow(1).FillHeight().Children(func() { h.content(w, width) })
	})
	h.statusbar(w)
	h.action.view(w, h)
}

func (h *historyPage) content(w *workspace, width float32) {
	stacked := width < 840
	split := ui.Row
	if stacked {
		split = ui.Column
	}
	listWidth := width
	if !stacked && !w.hideDetail {
		span := width - handleWidth
		listWidth = max(460, span-520, min(span-288, w.rightSplit.Ratio*span))
	}
	split().Grow(1).Children(func() {
		ui.Column().Basis(0).Grow(1).Background(canvasBG).Children(func() {
			if h.comparison == nil && h.diff.key.id != "" && h.diff.key.id != h.selected().ID {
				h.closeDiff()
				h.scroll = scrollPosition{activation: w.activation}
			}
			if h.diff.key.id != "" {
				h.diffContent(listWidth, w.activation)
			} else {
				h.historyList(w, listWidth)
			}
		})
		if h.comparison != nil && h.comparison.selection != h.selected().ID {
			h.endComparison()
		}
		if w.hideDetail {
			return
		}
		if stacked {
			ui.Divider()
			ui.Column().Height(h.panel.stackedHeight(ui.PageBounds().Height)).Background(panelBG).Shrink(0).Children(func() { h.panel.view(w, h, true) })
		} else {
			ui.Splitter(&w.rightSplit).SplitterThickness(handleWidth).Mins(460, 288).Maxs(0, 520)
			ui.Column().Width(width - listWidth - handleWidth).Shrink(0).Background(panelBG).Children(func() { h.panel.view(w, h, false) })
		}
	})
}

func (h *historyPage) historyList(w *workspace, width float32) {
	selected := max(0, h.list.Selected())
	count := min(h.lanes, max(4, min(10, int(h.bounds.Width/120), int(width/75))))
	if h.first == 0 && h.rows[selected].Lane < max(4, h.initialLanes) {
		count = min(count, max(4, h.initialLanes))
	}
	columns := w.columns.layout(width, max(50, x(count-1)+14))
	if w.columns.preferred.graph > 0 || columns.graph < x(count-1)+14 {
		count = min(h.lanes, max(1, int((columns.graph-3)/24)))
	}
	if h.previous != h.list.Selected() || h.count > count {
		lane := h.rows[selected].Lane
		h.first = min(lane, max(h.first, lane-count+1))
		h.previous = h.list.Selected()
	}
	h.count = count
	h.first = min(h.first, h.lanes-count)
	if h.measured < len(h.commits) {
		for _, c := range h.commits[h.measured:] {
			length := ui.CurrentFrame().Surface.TextWidth(c.Subject, 13) + 6
			h.subjectWidth = max(h.subjectWidth, length)
		}
		h.measured = len(h.commits)
	}
	content := columns.refs + columns.graph + h.subjectWidth + 45
	if columns.author > 0 {
		content += columns.author + 8
	}
	if columns.date > 0 {
		content += columns.date + 8
	}
	if h.search.open {
		h.searchField(w)
	}
	w.columns.header(columns, width, &h.search)
	ui.Column().Height(0).Grow(1).Children(func() {
		h.historyRows(w, columns, width, content, selected, count)
	})
}

func (h *historyPage) historyRows(w *workspace, columns columnWidths, width, content float32, selected, count int) {
	today := time.Now().Format("2006-01-02")
	area := ui.List(&h.list, len(h.commits), func(r ui.ListRow) {
		active := r.Index == selected
		r.Element.Height(rowHeight).Width(width).MarginLeft(h.scroll.x).MarginRight(-h.scroll.x).PadRight(18).Gap(8).Items(ui.Center)
		if active {
			r.Element.Background(selectedBG)
		}
		row, c := h.rows[r.Index], h.commits[r.Index]
		stripe := ui.Row().Size(3, rowHeight).Shrink(0)
		if active {
			stripe.Background(blue)
		}
		photo := w.avatars.photo(h.photoKeys[r.Index], c.Email)
		accent := color(row.Lane)
		ui.Row().Height(rowHeight).Shrink(0).Gap(8).Items(ui.Center).Draw(func(d *ui.DrawContext) {
			drawLaneBand(d, accent)
		}).Children(func() {
			if c.Refs != "" {
				referenceBadge(c.Refs, accent, columns.refs)
			} else {
				ui.Row().Width(columns.refs).Shrink(0)
			}
			ui.Row().Size(columns.graph, rowHeight).Shrink(0).Draw(func(d *ui.DrawContext) {
				drawRow(d, row, h.first, count, c.Author, photo, active)
			})
		})
		scrollingText(c.Subject, h.subjectWidth, h.scroll.x, false, ink)
		if columns.author > 0 {
			ui.Text(c.Author).Width(columns.author).Shrink(0).Ellipsis().FontSize(12).Muted()
		}
		if columns.date > 0 {
			ui.Text(strings.Replace(c.Date, today+" ", "今天  ", 1)).Width(columns.date).Shrink(0).TextEnd().FontSize(12).Muted()
		}
		ui.ContextMenu(r.Element, func(menu *ui.MenuItems) { h.commitMenu(w, menu, c) })
	}).Label("提交历史").Grow(1)
	scrollbars(area, "提交历史").Sideways().MinContentWidth(content)
	if content > width {
		area.PadBottom(10)
	}
	h.scroll.track(area, w.activation)
	state := area.ScrollState()
	if state.Offset >= rowHeight {
		button := ui.Button("回到顶部").Absolute().Self(ui.Center).Top(8).
			Icon(backToTopIcon).Height(28).PadX(12).Gap(5).FontSize(13).Radius(14).
			Background(gfx.RGB24(0x0969c7)).Color(gfx.RGB24(0xffffff)).Shadow(gfx.ShadowSM).
			Hover(ui.Look{}.Background(gfx.RGB24(0x1379dc))).Pressed(ui.Look{}.Background(gfx.RGB24(0x0858a6)))
		if button.Clicked() {
			h.paging.stopJump()
			h.search.awaitFirst = false
			state.ScrollTo(0)
			h.scroll.y = 0
			ui.CurrentFrame().RequestRelayout()
		}
	}
	nearEnd := state.Viewport > 0 && state.Offset+state.Viewport >= float32(len(h.commits)-20)*rowHeight
	if nearEnd && !h.paging.nearEnd {
		h.paging.paused = false
	}
	h.paging.nearEnd = nearEnd
	if h.list.Changed() {
		h.paging.stopJump()
		h.search.awaitFirst = false
	}
	h.finishJump(w)
	if h.search.jump != "" {
		h.locate(h.search.jump, w)
		h.search.jump = ""
	}
	if area.Shortcut(ui.Primary, "c") {
		w.copyText(h.selected().ID)
	}
	if w.restoreID != "" {
		h.locate(w.restoreID, w)
		w.restoreID = ""
	}
}

func referenceBadge(refs string, accent gfx.Color, width float32) {
	name, others, more := strings.Cut(refs, ", ")
	symbol := branchIcon
	iconColor := accent.Mix(ink, 0.5)
	foreground := accent.Mix(ink, 0.8)
	switch {
	case strings.HasPrefix(name, "HEAD -> "):
		name = strings.TrimPrefix(name, "HEAD -> ")
		iconColor = mint
	case strings.HasPrefix(name, "tag: "):
		name = strings.TrimPrefix(name, "tag: ")
		symbol = tagIcon
	case strings.HasPrefix(name, "origin/"):
		name = strings.TrimPrefix(name, "origin/")
		symbol = remoteIcon
	}
	ui.Row().Width(width).Height(22).Shrink(0).PadX(6).Gap(4).Radius(3).Background(accent.WithAlpha(0.2)).Items(ui.Center).Children(func() {
		ui.Icon(symbol).Size(12, 12).Shrink(0).Color(iconColor)
		ui.Text(name).Width(0).Grow(1).FontSize(12).Color(foreground).Ellipsis().OverflowTooltip(refs)
		if more {
			ui.Text(fmt.Sprintf("+%d", 1+strings.Count(others, ", "))).FontSize(11).Shrink(0).Color(foreground)
		}
	})
}

func (h *historyPage) statusbar(w *workspace) {
	ui.Divider()
	ui.Row().Height(28).Shrink(0).PadX(12).Items(ui.Center).Gap(7).Background(headerBG).Children(func() {
		ui.Text(h.paging.progress(len(h.commits))).FontSize(12).Color(secondary).Shrink(0)
		h.pageControls(w)
		if h.bounds.Width >= 780 {
			separator()
			ui.Text(w.current.path).FontSize(12).Muted().Ellipsis().Width(0).Grow(1)
		} else {
			ui.Spacer()
		}
		if h.diff.key.id != "" {
			ui.Text("Esc  返回历史").Muted().FontSize(12)
		} else if h.count < h.lanes {
			h.laneBar()
			ui.Text(fmt.Sprintf("轨道 %d–%d / %d", h.first+1, h.first+h.count, h.lanes)).FontSize(12).Muted()
			if ui.Button("左移").Ghost().Disabled(h.first == 0).Height(24).PadX(6).FontSize(12).Clicked() {
				h.first = max(0, h.first-h.count+1)
			}
			if ui.Button("右移").Ghost().Disabled(h.first == h.lanes-h.count).Height(24).PadX(6).FontSize(12).Clicked() {
				h.first = min(h.lanes-h.count, h.first+h.count-1)
			}
		}
	})
}

// A discrete scrollbar keeps the thumb and the lane range tied to the same
// position. Each track click pages once, independent of repaint timing.
func (h *historyPage) laneBar() {
	id := ui.ID()
	ui.Row().Size(min(190, h.bounds.Width/5), 12).Shrink(0).HitWith(id, "提交图水平滚动条", gfx.HitOptions{Role: gfx.RoleSlider}).Draw(func(d *ui.DrawContext) {
		bar := d.Rect
		total := h.lanes - h.count
		thumb := max(float32(18), bar.Width*float32(h.count)/float32(h.lanes))
		step := (bar.Width - thumb) / float32(total)
		left := bar.X + step*float32(h.first)
		if e, ok := d.Canvas.PointerOn(id); ok {
			switch {
			case e.Kind == gfx.PointerDown && e.Button <= gfx.PointerButtonPrimary:
				switch {
				case e.X < left:
					h.first = max(0, h.first-h.count)
				case e.X > left+thumb:
					h.first = min(total, h.first+h.count)
				default:
					h.laneDragging = true
					h.laneGrab = e.X - left
				}
				d.Canvas.Consume()
			case e.Kind == gfx.PointerMove && h.laneDragging:
				h.first = max(0, min(total, int((e.X-bar.X-h.laneGrab)/step+0.5)))
				d.Canvas.Consume()
			case e.Kind == gfx.PointerUp:
				h.laneDragging = false
				d.Canvas.Consume()
			}
		}
		shade := subtle
		if h.laneDragging || d.Canvas.Hovered() == id {
			shade = blue
		}
		d.Canvas.Rounded(gfx.Rect{X: bar.X, Y: bar.Y + 4, Width: bar.Width, Height: 4}, 2, rule)
		d.Canvas.Rounded(gfx.Rect{X: left, Y: bar.Y + 2, Width: thumb, Height: 8}, 4, shade)
	})
}
