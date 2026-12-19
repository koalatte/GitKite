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
	refWidth, refOffset           int
	photoKeys                     []string
	commits                       []history.Commit
	rows                          []graph.Row
	positions                     map[string]int
	children                      map[string][]string
	comparison                    *comparison
	list                          ui.ListState
	panel                         *detailPanel
	lanes, first, previous, count int
	refBar, laneBar               columnScrollbar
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

func (h *historyPage) selected() history.Commit {
	if len(h.commits) == 0 {
		return history.Commit{}
	}
	return h.commits[max(0, h.list.Selected())]
}

func (h *historyPage) locate(id string, w *workspace) {
	h.paging.stopJump()
	h.search.awaitFirst = false
	pos, ok := h.positions[id]
	if !ok {
		if id != "" && h.paging.more {
			w.commit.active = false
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
	w.commit.active = false
	h.endComparison()
	h.scroll = scrollPosition{activation: w.activation}
	h.list.Select(pos)
	h.list.ScrollTo(pos, ui.ListCenter)
	w.nav.message, w.nav.browsing = "", ""
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) view(w *workspace) {
	w.commit.update(w, h)
	h.updatePaging(w)
	bounds := ui.PageBounds()
	if bounds != h.bounds {
		h.diff.keepVisibleChange()
		h.bounds = bounds
		ui.CurrentFrame().RequestRelayout()
	}
	width := bounds.Width
	if !w.writing && ui.Shortcut(ui.Primary, "f") {
		h.closeDiff()
		h.search.open, h.search.focus = true, true
	}
	if !w.writing && ui.Shortcut(ui.Primary|ui.Shift, "f") {
		if w.commit.active {
			h.closeDiff()
			w.commit.active = false
		}
		w.hideDetail = false
		h.panel.search.open, h.panel.search.focus = true, true
	}
	if !w.writing && !w.commit.confirm && (h.diff.key.id != "" || h.comparison != nil || w.commit.active) && ui.Shortcut(0, "escape") {
		if h.diff.key.id != "" {
			h.closeDiff()
		} else if w.commit.active {
			w.commit.active = false
			ui.CurrentFrame().RequestRelayout()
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
	stacked := width < 840
	ui.Row().Height(0).Grow(1).Children(func() {
		if w.nav.visible(width) {
			// Viva requires a non-empty interval to clamp the nested splitter.
			remaining := float32(minHistoryWidth + 1)
			if !stacked && !w.hideDetail {
				remaining += handleWidth + minDetailWidth
			}
			side := min(w.leftSplit.Pos, width-handleWidth-remaining)
			ui.Column().Width(side).FillHeight().Shrink(0).Background(panelBG).Children(func() { w.sidebar(h, side) })
			w.leftSplit.divider("调整左栏宽度", minSidebarWidth, remaining,
				func(x float32) bool { return x <= minSidebarWidth },
				func() { w.nav.setVisible(bounds.Width, false) })
			width -= side + handleWidth
		}
		ui.Part("history")
		ui.Column().Width(0).Grow(1).FillHeight().Children(func() { h.content(w, width, stacked) })
	})
	h.statusbar(w)
	h.action.view(w, h)
}

func (h *historyPage) content(w *workspace, width float32, stacked bool) {
	split := ui.Row
	if stacked {
		split = ui.Column
	}
	listWidth := width
	if !stacked && !w.hideDetail {
		span := width - handleWidth
		listWidth = max(minHistoryWidth, min(span-minDetailWidth, w.rightSplit.Ratio*span))
	}
	split().Grow(1).Children(func() {
		list := ui.Column().Background(canvasBG)
		if w.hideDetail {
			list.Basis(0).Grow(1)
		} else if !stacked {
			list.Width(listWidth).Shrink(0)
		}
		list.Children(func() {
			if !w.commit.active && h.comparison == nil && h.diff.key.id != "" && h.diff.key.id != h.selected().ID {
				h.closeDiff()
				h.scroll = scrollPosition{activation: w.activation}
			}
			if h.diff.key.id != "" {
				h.diffContent(listWidth, w.activation)
			} else if len(h.commits) == 0 {
				ui.Column().Grow(1).Center().Children(func() { ui.Text("仓库还没有提交").Muted() })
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
			minList := float32(headerHeight + rowHeight + 12)
			if h.search.open {
				minList += 38
			}
			minPanel := float32(238)
			if w.commit.active {
				if w.commit.err != nil || w.commit.state != nil && w.commit.state.Blocked != "" {
					minPanel += 45
				}
				minPanel = min(minPanel, h.bounds.Height-titleHeight-50-28-3-handleWidth-minList-1)
				if h.diff.key.id != "" {
					minList = 100
				}
			} else if h.panel != nil {
				minPanel = headerHeight + minMetadataHeight + handleWidth + h.panel.fileAreaHeight() + 1
			}
			ui.Splitter(&w.stackSplit).Label("调整历史与详情高度").SplitterThickness(handleWidth).Mins(minList, minPanel)
		} else {
			w.rightSplit.divider("调整详情宽度", minHistoryWidth, minDetailWidth,
				func(x float32) bool { return x >= h.bounds.Width-minDetailWidth },
				func() {
					if len(h.commits) > 0 {
						w.hideDetail = true
					}
				})
		}
		ui.Column().Basis(0).Grow(1).Background(panelBG).Children(func() {
			if w.commit.active {
				w.commit.view(w, h, stacked)
				return
			}
			if len(h.commits) > 0 {
				h.panel.view(w, h, stacked)
			}
		})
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
	for _, c := range h.commits[h.measured:] {
		if c.Refs != "" {
			badge := parseBadge(c.Refs)
			h.refWidth = max(h.refWidth, int(badge.width())+1)
		}
	}
	h.measured = len(h.commits)
	h.refOffset = min(h.refOffset, max(0, h.refWidth-int(columns.refs)))
	if h.search.open {
		h.searchField(w)
	}
	w.columns.header(columns, width, &h.search)
	w.commit.pendingRow(w, h, columns)
	ui.Column().Height(0).Grow(1).Children(func() {
		h.historyRows(w, columns, width, selected, count)
	})
	if columns.refs > 0 && h.refWidth > int(columns.refs) || columns.graph > 0 && count < h.lanes {
		ui.Row().Height(12).PadLeft(historyLeft).Gap(8).Shrink(0).Children(func() {
			if columns.refs > 0 {
				h.refBar.view("分支标签水平滚动条", columns.refs, &h.refOffset, int(columns.refs), h.refWidth)
			}
			if columns.graph > 0 {
				h.laneBar.view("提交图水平滚动条", columns.graph, &h.first, count, h.lanes)
			}
		})
	}
}

func (h *historyPage) historyRows(w *workspace, columns columnWidths, width float32, selected, count int) {
	today := time.Now().Format("2006-01-02")
	area := ui.List(&h.list, len(h.commits), func(r ui.ListRow) {
		active := r.Index == selected && !w.commit.active
		if w.commit.active && r.Element.Clicked() {
			w.commit.active = false
			ui.CurrentFrame().RequestRelayout()
		}
		r.Element.Height(rowHeight).Width(width).PadLeft(historyLeft).PadRight(historyRight).Gap(8).Items(ui.Center)
		if active {
			r.Element.Background(selectedBG)
			if h.comparison != nil && h.comparison.stash && r.Element.Clicked() {
				h.endComparison()
			}
		}
		row, c := h.rows[r.Index], h.commits[r.Index]
		if active {
			ui.Row().Absolute().Left(0).Top(0).Size(3, rowHeight).Background(blue)
		}
		if columns.refs+columns.graph > 0 {
			accent := color(row.Lane)
			ui.Row().Height(rowHeight).Shrink(0).Gap(8).Items(ui.Center).Draw(func(d *ui.DrawContext) {
				drawLaneBand(d, accent)
			}).Children(func() {
				if columns.refs > 0 && c.Refs != "" {
					parseBadge(c.Refs).view(c.Refs, accent, columns.refs, float32(h.refOffset))
				} else if columns.refs > 0 {
					ui.Row().Width(columns.refs).Shrink(0)
				}
				if columns.graph == 0 {
					return
				}
				photo := w.avatars.photo(h.photoKeys[r.Index], c.Email)
				ui.Row().Size(columns.graph, rowHeight).Shrink(0).Draw(func(d *ui.DrawContext) {
					drawRow(d, row, h.first, count, c.Author, photo, active)
				})
			})
		}
		if w.columns.hideMessage {
			ui.Spacer()
		} else {
			ui.Text(c.Subject).Width(0).Grow(1).FontSize(13).Color(ink).Ellipsis().OverflowTooltip(c.Subject)
		}
		if columns.author > 0 {
			ui.Text(c.Author).Width(columns.author).Shrink(0).Ellipsis().FontSize(12).Muted()
		}
		if columns.date > 0 {
			ui.Text(strings.Replace(c.Date, today+" ", "今天  ", 1)).Width(columns.date).Shrink(0).FontSize(12).Muted()
		}
		if columns.sha > 0 {
			ui.Text(shortID(c.ID)).Width(columns.sha).Shrink(0).Mono().FontSize(12).Color(blue).OverflowTooltip(c.ID)
		}
		ui.ContextMenu(r.Element, func(menu *ui.MenuItems) { h.commitMenu(w, menu, c) })
	}).Label("提交历史").Grow(1)
	scrollbars(area, "提交历史")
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
		w.commit.active = false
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
		showCommit := w.commit.active
		h.locate(w.restoreID, w)
		w.commit.active = showCommit
		w.restoreID = ""
	}
}

type referenceBadge struct {
	name, more string
	symbol     gfx.Icon
	head       bool
}

func parseBadge(refs string) referenceBadge {
	name, others, more := strings.Cut(refs, ", ")
	b := referenceBadge{name: name, symbol: branchIcon}
	switch {
	case strings.HasPrefix(name, "HEAD -> "):
		b.name = strings.TrimPrefix(name, "HEAD -> ")
		b.head = true
	case strings.HasPrefix(name, "tag: "):
		b.name = strings.TrimPrefix(name, "tag: ")
		b.symbol = tagIcon
	case strings.HasPrefix(name, "origin/"):
		b.name = strings.TrimPrefix(name, "origin/")
		b.symbol = remoteIcon
	}
	if more {
		b.more = fmt.Sprintf("+%d", 1+strings.Count(others, ", "))
	}
	return b
}

func (b referenceBadge) width() float32 {
	width := 28 + ui.Canvas().TextWidth(b.name, 12) // padding, icon and gap
	if b.more != "" {
		width += 4 + ui.Canvas().TextWidth(b.more, 11)
	}
	return width
}

func (b referenceBadge) view(refs string, accent gfx.Color, width, offset float32) {
	foreground := accent.Mix(ink, 0.8)
	iconColor := accent.Mix(ink, 0.5)
	if b.head {
		iconColor = mint
	}
	ui.Row().Width(width).Height(22).Shrink(0).PadX(6).Gap(4).Radius(3).Background(accent.WithAlpha(0.2)).Items(ui.Center).Children(func() {
		ui.Icon(b.symbol).Size(12, 12).Shrink(0).Color(iconColor)
		shift := min(offset, max(0, b.width()-width))
		ui.Row().Width(0).Grow(1).Clip().Items(ui.Center).Children(func() {
			ui.Text(b.name).Width(0).Grow(1).MarginLeft(-shift).FontSize(12).Color(foreground).Ellipsis().OverflowTooltip(refs)
		})
		if b.more != "" {
			ui.Text(b.more).FontSize(11).Shrink(0).Color(foreground)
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
		} else if !w.columns.hideGraph && h.count < h.lanes {
			ui.Text(fmt.Sprintf("轨道 %d–%d / %d", h.first+1, h.first+h.count, h.lanes)).FontSize(12).Muted()
		}
	})
}

// Reference names scroll in pixels, the graph in whole lanes.
type columnScrollbar struct {
	dragging bool
	grab     float32
}

func (s *columnScrollbar) view(label string, width float32, offset *int, visible, total int) {
	ui.Key(label)
	track := ui.Row().Size(width, 12).Shrink(0)
	if visible >= total {
		return
	}
	id := ui.ID()
	track.HitWith(id, label, gfx.HitOptions{Role: gfx.RoleSlider}).Draw(func(d *ui.DrawContext) {
		bar := d.Rect
		limit := total - visible
		thumb := max(float32(18), bar.Width*float32(visible)/float32(total))
		step := (bar.Width - thumb) / float32(limit)
		left := bar.X + step*float32(*offset)
		if e, ok := d.Canvas.PointerOn(id); ok {
			switch {
			case e.Kind == gfx.PointerDown && e.Button <= gfx.PointerButtonPrimary:
				switch {
				case e.X < left:
					*offset = max(0, *offset-visible)
				case e.X > left+thumb:
					*offset = min(limit, *offset+visible)
				default:
					s.dragging = true
					s.grab = e.X - left
				}
				d.Canvas.Consume()
			case e.Kind == gfx.PointerMove && s.dragging:
				*offset = max(0, min(limit, int((e.X-bar.X-s.grab)/step+0.5)))
				d.Canvas.Consume()
			case e.Kind == gfx.PointerUp:
				s.dragging = false
				d.Canvas.Consume()
			}
		}
		shade := subtle
		if s.dragging || d.Canvas.Hovered() == id {
			shade = blue
		}
		d.Canvas.Rounded(gfx.Rect{X: bar.X, Y: bar.Y + 4, Width: bar.Width, Height: 4}, 2, rule)
		d.Canvas.Rounded(gfx.Rect{X: left, Y: bar.Y + 2, Width: thumb, Height: 8}, 4, shade)
	})
}
