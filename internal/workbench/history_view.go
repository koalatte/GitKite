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
	released                      bool
	paging                        historyPaging
	layout                        graph.Layout
	repo                          string
	diff                          *diffView
	scroll                        scrollPosition
	lastRowHeight                 float32
	commits                       []history.Commit
	multipleDays                  bool
	rows                          []graph.Row
	positions                     map[string]int
	children                      map[string][]string
	comparison                    *comparison
	list                          ui.ListState
	panel                         *detailPanel
	lanes, first, previous, count int
	laneBar                       columnScrollbar
	bounds                        gfx.Rect
	search                        commitSearch
	trail                         []string
	cursor                        int
	action                        actionDialog
	todayCache                    string
	todayChecked                  time.Time
	dateWidthKey                  dateFormatKey
	dateWidthCache                float32
	formattedDates                map[int]cachedDates
	dateCacheKey                  dateFormatKey
	badges                        map[int]referenceBadge
	badgeGroupKey                 badgeCacheKey
	authorPool                    map[string]string
	emailPool                     map[string]string
}

type dateFormatKey struct {
	scale        int
	english      bool
	format       string
	twelveHour   bool
	fullDate     bool
	multipleDays bool
	today        string
}

type cachedDates struct {
	short, full string
	valid       bool
}

type badgeCacheKey struct {
	groupBranches bool
	navReady      bool
	upstreams     int
}

func (w *workspace) historyView(commits []history.Commit, read detailReader) func() {
	h := w.newHistoryPage(commits, read)
	w.hist = h
	return func() { h.view(w) }
}

func (h *historyPage) release() {
	if h == nil || h.released {
		return
	}
	h.paging = historyPaging{}
	if h.diff != nil {
		h.diff.release()
	}
	if h.panel != nil {
		h.panel.release()
	}
	h.search.release()
	h.action = actionDialog{}
	*h = historyPage{released: true}
}

func (w *workspace) newHistoryPage(commits []history.Commit, read detailReader) *historyPage {
	h := &historyPage{
		trail:    []string{commits[0].ID},
		action:   newActionDialog(),
		children: make(map[string][]string),
		repo:     w.current.path, diff: w.newDiff(),
		positions: make(map[string]int, len(commits)),
		panel:     newDetailPanel(w.current.path, read), previous: -1,
	}
	h.appendCommits(commits)
	h.paging.more = len(commits) == history.PageSize
	if h.paging.more {
		h.paging.count = ui.NewEffectKeyed(countHistory)
	}
	h.list.Label = func(i int) string {
		if h.released || i < 0 || i >= len(h.commits) {
			return ""
		}
		return h.commits[i].Subject
	}
	h.list.Selection = &ui.Selection{}
	return h
}

func (h *historyPage) intern(pool *map[string]string, value string) string {
	if value == "" {
		return ""
	}
	if *pool == nil {
		*pool = make(map[string]string, 64)
	}
	if cached, ok := (*pool)[value]; ok {
		return cached
	}
	(*pool)[value] = value
	return value
}

func (h *historyPage) appendCommits(commits []history.Commit) {
	h.commits = append(h.commits, commits...)
	base := len(h.commits) - len(commits)
	for i, c := range commits {
		c.Author = h.intern(&h.authorPool, c.Author)
		c.Email = h.intern(&h.emailPool, c.Email)
		h.commits[base+i] = c
		if !h.multipleDays && len(c.Date) >= len(isoDate) {
			h.multipleDays = !strings.HasPrefix(h.commits[0].Date, c.Date[:len(isoDate)])
		}
		h.positions[c.ID] = len(h.rows)
		for _, parent := range c.Parents {
			h.children[parent] = append(h.children[parent], c.ID)
		}
		row := h.layout.Next(c.ID, c.Parents)
		h.rows = append(h.rows, row)
		h.lanes = max(h.lanes, row.Lane+1)
		h.layout.ForEachLink(row, func(edge graph.Link) {
			h.lanes = max(h.lanes, edge.Lane+1)
		})
	}
}

func (h *historyPage) selected() history.Commit {
	if len(h.commits) == 0 {
		return history.Commit{}
	}
	return h.commits[max(0, h.list.Selected())]
}

func (h *historyPage) locate(id string, w *workspace) {
	w.wheel.stop()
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
		w.messages.Show(w.tr("目标超出已加载范围"), "", ui.ToastInfo)
		return
	}
	w.commit.active = false
	h.endComparison()
	h.scroll = scrollPosition{activation: w.activation}
	h.list.Select(pos)
	h.list.Selection.Clear()
	h.list.Selection.Add(pos)
	h.list.ScrollTo(pos, ui.ListCenter)
	w.nav.message, w.nav.browsing = "", ""
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) moveInTrail(w *workspace, delta int) {
	next := h.cursor + delta
	if w.writing || next < 0 || next >= len(h.trail) {
		return
	}
	h.cursor = next
	h.locate(h.trail[next], w)
}

func (h *historyPage) view(w *workspace) {
	if h.released {
		return
	}
	w.commit.update(w, h)
	if h.released {
		return
	}
	h.updatePaging(w)
	bounds := ui.PageBounds()
	if bounds != h.bounds {
		h.diff.keepVisibleChange()
		h.bounds = bounds
		ui.CurrentFrame().RequestRelayout()
	}
	width := bounds.Width
	// Register both before conditional shortcuts so their Viva IDs stay stable.
	back := ui.Shortcut(0, "mouse_back")
	forward := ui.Shortcut(0, "mouse_forward")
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
	if back {
		h.moveInTrail(w, -1)
	} else if forward {
		h.moveInTrail(w, 1)
	}
	h.toolbar(w, width)
	stacked := width < 840
	framePad := float32(6)
	if stacked {
		framePad = 0
	}
	bodyWidth := max(0, width-2*framePad)
	c := paintColors()
	ui.Row().Height(0).Grow(1).PadX(framePad).Background(c.caption).Children(func() {
		if w.nav.visible(width) {
			// Viva requires a non-empty interval to clamp the nested splitter.
			remaining := float32(minHistoryWidth + 1)
			if !stacked && !w.hideDetail {
				remaining += handleWidth + minDetailWidth
			}
			side := min(w.leftSplit.Pos, bodyWidth-handleWidth-remaining)
			sideKey := struct {
				tabID, act          int
				seq                 uint64
				side                float32
				ready               bool
				query, msg, browse  string
				selected, branch    string
				detached, pick      string
				flat, writing, en   bool
				theme               themeID
				scale, spacing      int
				stashErr, refsErr   bool
				switching, hasStash bool
				cmpTarget, cmpName  string
				local, remote, tags int
				stashes             int
				localOpen           bool
				remoteOpen          bool
				tagsOpen            bool
				stashOpen           bool
				draftName, draftUp  string
			}{
				tabID: w.id, act: w.activation, seq: w.current.sequence,
				side: side, ready: w.nav.ready,
				query: w.nav.query, msg: w.nav.message, browse: w.nav.browsing,
				selected: w.navSelectedKey(h), branch: w.nav.data.checkout.Branch,
				detached: w.nav.data.checkout.DetachedID, pick: w.nav.data.pick,
				flat: w.nav.flatRemotes, writing: w.writing, en: w.english,
				theme: w.prefs.themeID(), scale: w.prefs.Scale, spacing: w.prefs.Spacing,
				stashErr: w.nav.data.stashErr != nil, refsErr: w.nav.data.refsErr != nil,
				switching: h.action.background && h.action.draft.Kind == "Switch",
				hasStash:  h.comparison != nil && h.comparison.stash,
				local:     len(w.nav.data.refs.Local), remote: len(w.nav.data.refs.Remote),
				tags: len(w.nav.data.refs.Tags), stashes: len(w.nav.data.stashes),
				localOpen:  !w.nav.groups[localGroup].collapsed,
				remoteOpen: !w.nav.groups[remoteGroup].collapsed,
				tagsOpen:   !w.nav.groups[tagGroup].collapsed,
				stashOpen:  !w.nav.groups[stashGroup].collapsed,
				draftName:  h.action.draft.Name,
				draftUp:    h.action.draft.Upstream,
			}
			if h.comparison != nil && h.comparison.stash {
				sideKey.cmpTarget, sideKey.cmpName = h.comparison.target, h.comparison.name
			}
			ui.MemoOn(sideKey, func() {
				sideCard := ui.Column().Width(side).FillHeight().Shrink(0).Radius(12).Clip().Background(paintColors().panelBG).Border(1, paintColors().rule)
				sideCard.Children(func() { w.sidebar(h, side-2) })
			})
			w.leftSplit.divider(w.tr("调整左栏宽度"), side, bodyWidth-handleWidth, minSidebarWidth, remaining,
				func(x float32) bool { return x <= minSidebarWidth },
				func() { w.nav.setVisible(bounds.Width, false) })
			bodyWidth -= side + handleWidth
		}
		ui.Part("history")
		ui.Column().Width(0).Grow(1).FillHeight().Children(func() { h.content(w, bodyWidth, stacked) })
	})
	h.statusbar(w)
	h.action.view(w, h)
}

func (h *historyPage) content(w *workspace, width float32, stacked bool) {
	if h.released || h.diff == nil {
		return
	}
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
		c := paintColors()
		list := ui.Column().Background(c.canvasBG)
		innerListWidth := listWidth
		if !stacked {
			list.Radius(12).Clip().Border(1, c.rule)
			innerListWidth = max(0, listWidth-2)
		}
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
			diffID, diffSeq := h.diff.key.id, h.diff.key.seq
			if diffID != w.diffWheelID || diffSeq != w.diffWheelSeq {
				w.diffWheelID, w.diffWheelSeq = diffID, diffSeq
				w.wheel.stop()
			}
			if diffID != "" {
				h.diffContent(w, innerListWidth)
			} else if len(h.commits) == 0 {
				ui.Column().Grow(1).Center().Children(func() { ui.Text(w.tr("仓库还没有提交")).Muted() })
			} else {
				h.historyList(w, innerListWidth)
			}
		})
		if h.comparison != nil && h.comparison.selection != h.selected().ID {
			h.endComparison()
		}
		if w.hideDetail {
			return
		}
		if stacked {
			minList := float32(headerHeight + w.prefs.rowHeight() + 12)
			if h.search.open {
				minList += 38
			}
			minPanel := float32(238)
			if w.commit.active {
				if w.commit.amend || w.commit.state != nil && w.commit.state.Head != "" {
					minPanel += 32
				}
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
			ui.Splitter(&w.stackSplit).Label(w.tr("调整历史与详情高度")).SplitterThickness(handleWidth).Mins(minList, minPanel)
		} else {
			w.rightSplit.divider(w.tr("调整详情宽度"), listWidth, width-handleWidth, minHistoryWidth, minDetailWidth,
				func(x float32) bool { return x >= h.bounds.Width-minDetailWidth },
				func() {
					if len(h.commits) > 0 {
						w.hideDetail = true
					}
				})
		}
		detailBox := ui.Column().Basis(0).Grow(1).Background(c.panelBG)
		if !stacked {
			detailBox.Radius(12).Clip().Border(1, c.rule)
		}
		detailBox.Children(func() {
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

func (h *historyPage) todayString() string {
	now := time.Now()
	if h.todayCache == "" || now.Sub(h.todayChecked) >= 10*time.Second {
		h.todayCache = now.Format(isoDate)
		h.todayChecked = now
	}
	return h.todayCache
}

const dateCacheLimit = 2048

func (h *historyPage) cachedDate(w *workspace, index int, key dateFormatKey) (string, string) {
	if h.dateCacheKey != key || h.formattedDates == nil {
		h.dateCacheKey = key
		h.formattedDates = make(map[int]cachedDates, 128)
	} else if len(h.formattedDates) >= dateCacheLimit {
		clear(h.formattedDates)
	}
	entry, ok := h.formattedDates[index]
	if !ok || !entry.valid {
		raw := h.commits[index].Date
		entry = cachedDates{
			short: w.formatDate(raw, key.today),
			full:  w.formatDate(raw, ""),
			valid: true,
		}
		h.formattedDates[index] = entry
	}
	return entry.short, entry.full
}

func (h *historyPage) cachedBadge(w *workspace, index int, refs string) referenceBadge {
	key := badgeCacheKey{
		groupBranches: w.prefs.GroupBranches,
		navReady:      w.nav.ready,
		upstreams:     len(w.nav.data.refs.Upstreams),
	}
	if h.badgeGroupKey != key || h.badges == nil {
		h.badgeGroupKey = key
		h.badges = make(map[int]referenceBadge, 64)
	}
	if b, ok := h.badges[index]; ok {
		return b
	}
	b := w.badge(refs)
	h.badges[index] = b
	return b
}

func (h *historyPage) historyList(w *workspace, width float32) {
	selected := max(0, h.list.Selected())
	today := h.todayString()
	key := dateFormatKey{
		scale:        w.prefs.Scale,
		english:      w.english,
		format:       w.prefs.DateFormat,
		twelveHour:   w.prefs.TwelveHour,
		fullDate:     w.prefs.FullDate,
		multipleDays: h.multipleDays,
		today:        today,
	}
	var dateWidth float32
	if w.columns.showDate && w.columns.preferred.date == 0 {
		if h.dateWidthKey != key {
			// Use all loaded dates so scrolling never shifts the columns.
			shortDay := ""
			if !h.multipleDays && len(h.commits) > 0 && strings.HasPrefix(h.commits[0].Date, today) {
				shortDay = today
			}
			sample := w.formatDate(today+" 12:58", shortDay)
			h.dateWidthCache = ui.CurrentFrame().Surface.TextWidth(sample, scaled(12)) + 4
			h.dateWidthKey = key
		}
		dateWidth = h.dateWidthCache
	}
	columns := w.columns.layout(width, dateWidth)
	count := min(h.lanes, 1+max(0, int(columns.graph-minGraphWidth)/lanePitch))
	if h.previous != h.list.Selected() || h.count > count {
		lane := h.rows[selected].Lane
		h.first = min(lane, max(h.first, lane-count+1))
		h.previous = h.list.Selected()
	}
	h.count = count
	h.first = min(h.first, h.lanes-count)
	if h.search.open {
		h.searchField(w, width)
	}
	h.header(w, columns, width)
	w.commit.pendingRow(w, h, columns)
	ui.Column().Height(0).Grow(1).Children(func() {
		h.historyRows(w, columns, width, selected, count, key)
	})
	if columns.graph > 0 && count < h.lanes {
		left := float32(historyLeft)
		if columns.refs > 0 {
			left += columns.refs + 8
		}
		ui.Row().Height(12).PadLeft(left).Shrink(0).Children(func() {
			h.laneBar.view(w.tr("提交图水平滚动条"), columns.graph, &h.first, count, h.lanes)
		})
	}
}

func (h *historyPage) historyRows(w *workspace, columns columnWidths, width float32, selected, count int, dateKey dateFormatKey) {
	rowHeight := w.prefs.rowHeight()
	if h.lastRowHeight > 0 && h.lastRowHeight != rowHeight {
		h.scroll.y *= rowHeight / h.lastRowHeight
	}
	h.lastRowHeight = rowHeight
	area := ui.List(&h.list, len(h.commits), func(r ui.ListRow) {
		if h.released || r.Index < 0 || r.Index >= len(h.commits) {
			return
		}
		active := !w.commit.active && (r.Selected() || h.list.Selection.Len() == 0 && r.Index == selected)
		if w.commit.active && r.Element.Clicked() {
			w.commit.active = false
			ui.CurrentFrame().RequestRelayout()
		}
		r.Element.Height(rowHeight).Width(width).PadLeft(historyLeft).PadRight(historyRight).Gap(8).Items(ui.Center)
		if active {
			r.Element.Background(paintColors().selectedBG)
			if h.comparison != nil && h.comparison.stash && r.Element.Clicked() {
				h.endComparison()
			}
		}
		row, c := h.rows[r.Index], h.commits[r.Index]
		if columns.refs+columns.graph > 0 {
			accent := color(row.Lane)
			ui.Row().Height(rowHeight).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
				if columns.refs > 0 && c.Refs != "" {
					h.cachedBadge(w, r.Index, c.Refs).view(c.Refs, accent, columns.refs)
				} else if columns.refs > 0 {
					ui.Row().Width(columns.refs).Shrink(0)
				}
				if columns.graph == 0 {
					return
				}
				var photo gfx.Bitmap
				if !row.Merge {
					photo = w.authorPhoto(c.Email)
				}
				ui.Row().Size(columns.graph, rowHeight).Shrink(0).Draw(func(d *ui.DrawContext) {
					if h.released {
						return
					}
					drawLaneBand(d, accent, row.Lane-h.first, count, columns.refs > 0 && c.Refs != "")
					drawRow(d, &h.layout, row, h.first, count, c.Author, photo, active)
				})
			})
		}
		if w.columns.hideMessage {
			ui.Spacer()
		} else {
			ui.Text(c.Subject).Width(0).Grow(1).FontSize(scaled(13)).Color(paintColors().ink).Ellipsis().OverflowTooltip(c.Subject)
		}
		if columns.author > 0 {
			ui.Text(c.Author).Width(columns.author).Shrink(0).Ellipsis().FontSize(scaled(12)).Muted()
		}
		if columns.date > 0 {
			shortDate, fullDate := h.cachedDate(w, r.Index, dateKey)
			ui.Text(shortDate).Width(columns.date).Shrink(0).FontSize(scaled(12)).Muted().Ellipsis().OverflowTooltip(fullDate)
		}
		if columns.sha > 0 {
			ui.Text(shortID(c.ID)).Width(columns.sha).Shrink(0).Mono().FontSize(scaled(12)).Color(paintColors().blue).OverflowTooltip(c.ID)
		}
		ui.ContextMenu(r.Element, func(menu *ui.MenuItems) { h.commitMenu(w, menu, c) })
	}).Label(w.tr("提交历史")).Grow(1)
	w.scrollbars(area, w.tr("提交历史"))
	h.scroll.track(area, w.activation)
	state := area.ScrollState()
	barColor := paintColors().blue
	if !w.commit.active && len(h.commits) > 0 {
		selectedRow := selected
		barID := state.ID
		const slotSelectedBar uint8 = 42
		area.Draw(func(dc *ui.DrawContext) {
			animated := dc.Canvas.Animate(barID, slotSelectedBar, float32(selectedRow), gfx.DefaultMotion())
			y := dc.Rect.Y + animated*rowHeight - state.Offset
			top, bottom := max(dc.Rect.Y, y), min(dc.Rect.Bottom(), y+rowHeight)
			if bottom > top {
				dc.Canvas.Fill(gfx.Rect{X: dc.Rect.X, Y: top, Width: 3, Height: bottom - top}, barColor)
			}
		})
	}
	if state.Offset >= rowHeight {
		c := paintColors()
		button := ui.Button(w.tr("回到顶部")).Absolute().Self(ui.Center).Top(8).
			Icon(backToTopIcon).Height(28).PadX(12).Gap(5).FontSize(scaled(13)).Radius(14).
			Background(c.primaryBG).Color(c.primaryFG).Shadow(gfx.ShadowSM).
			Hover(ui.Look{}.Background(c.primaryHover)).Pressed(ui.Look{}.Background(c.primaryBG))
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
	name, more    string
	symbol        gfx.Icon
	head, grouped bool
}

// Git decorations share a row only when the refs point to this exact commit.
func (w *workspace) badge(refs string) referenceBadge {
	if !w.prefs.GroupBranches || !strings.Contains(refs, ", ") {
		return parseBadge(refs)
	}
	names := strings.Split(refs, ", ")
	present := make(map[string]bool, len(names))
	for _, name := range names {
		present[name] = true
	}
	var grouped referenceBadge
	count := 0
	for _, name := range names {
		local := strings.TrimPrefix(name, "HEAD -> ")
		remote := w.nav.data.refs.Upstreams[local]
		if remote == "" || remote == name || !present[remote] {
			continue
		}
		if count == 0 {
			grouped = parseBadge(name)
			grouped.grouped = true
		}
		delete(present, remote)
		count++
	}
	if count == 0 || strings.HasPrefix(names[0], "HEAD -> ") && !grouped.head {
		return parseBadge(refs)
	}
	if extra := len(names) - count - 1; extra > 0 {
		grouped.more = fmt.Sprintf("+%d", extra)
	}
	return grouped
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

func (b referenceBadge) view(refs string, accent gfx.Color, width float32) {
	c := paintColors()
	foreground := accent.Mix(c.ink, 0.82)
	iconColor := accent.Mix(c.ink, 0.45)
	bg := accent.WithAlpha(0.16)
	if c.light {
		bg = accent.WithAlpha(0.11)
	}
	border := accent.WithAlpha(0.36)
	if b.head {
		bg = c.blue
		foreground = gfx.RGB24(0xffffff)
		iconColor = gfx.RGB24(0xffffff)
		border = c.blue
	}
	ui.Row().Width(width).Height(22).Shrink(0).PadX(6).Gap(4).Radius(6).Background(bg).Border(1, border).Items(ui.Center).Children(func() {
		uiIcon(b.symbol, 12, iconColor).Shrink(0)
		ui.Text(b.name).Width(0).Grow(1).FontSize(scaled(12)).Color(foreground).Ellipsis().OverflowTooltip(refs)
		if b.grouped {
			uiIcon(remoteIcon, 13, iconColor).Shrink(0).Tooltip(refs)
		}
		if b.more != "" {
			ui.Text(b.more).FontSize(scaled(11)).Shrink(0).Color(foreground)
		}
	})
}

func (w *workspace) navSelectedKey(h *historyPage) string {
	if h == nil || len(h.commits) == 0 {
		return ""
	}
	return h.selected().ID
}

func (h *historyPage) statusbar(w *workspace) {
	statusKey := struct {
		progress, path, pick string
		wide, inDiff         bool
		english              bool
		theme                themeID
		scale                int
		more, paused, hasErr bool
		loading, nearEnd     bool
		scanning, searchOpen bool
		writing              bool
		target               string
		count, total         int
		first, visibleLanes  int
		lanes                int
	}{
		progress: h.paging.progress(w, len(h.commits)),
		path:     w.current.path, pick: w.nav.data.pick,
		wide: h.bounds.Width >= 780, inDiff: h.diff.key.id != "",
		english: w.english, theme: w.prefs.themeID(), scale: w.prefs.Scale,
		more: h.paging.more, paused: h.paging.paused, hasErr: h.paging.err != nil,
		loading: h.paging.job != nil, nearEnd: h.paging.nearEnd,
		scanning: h.search.scanning, searchOpen: h.search.open,
		writing: w.writing,
		target:  h.paging.target, count: len(h.commits), total: h.paging.total,
		first: h.first, visibleLanes: h.count, lanes: h.lanes,
	}
	ui.MemoOn(statusKey, func() {
		ui.Row().Height(28).Shrink(0).PadX(12).Items(ui.Center).Gap(7).Background(paintColors().caption).Children(func() {
			if w.nav.data.pick != "" {
				h.pickControls(w)
				return
			}
			ui.Text(statusKey.progress).FontSize(scaled(12)).Color(paintColors().secondary).Shrink(0)
			h.pageControls(w)
			if statusKey.wide {
				separator()
				ui.Text(w.current.path).FontSize(scaled(12)).Muted().Ellipsis().Width(0).Grow(1)
			} else {
				ui.Spacer()
			}
			if statusKey.inDiff {
				ui.Text(w.tr("Esc  返回历史")).Muted().FontSize(scaled(12))
			}
		})
	})
}

// The graph scrolls in whole lanes.
type columnScrollbar struct {
	dragging       bool
	grab           float32
	offset         *int
	visible, total int
	bar            gfx.Rect
	handlers       ui.Handlers
	prepared       bool
}

func (s *columnScrollbar) prepare() {
	if s.prepared {
		return
	}
	s.prepared = true
	s.handlers = ui.Handlers{
		Role: gfx.RoleSlider,
		Pointer: func(e gfx.PointerEvent) gfx.EventResult {
			bar := s.bar
			limit := s.total - s.visible
			if limit <= 0 || s.offset == nil || bar.Width <= 0 {
				return gfx.EventResult{}
			}
			thumb := max(float32(18), bar.Width*float32(s.visible)/float32(s.total))
			step := (bar.Width - thumb) / float32(limit)
			left := bar.X + step*float32(*s.offset)
			switch e.Kind {
			case gfx.PointerDown:
				if e.Button > gfx.PointerButtonPrimary {
					return gfx.EventResult{}
				}
				switch {
				case e.X < left:
					*s.offset = max(0, *s.offset-s.visible)
				case e.X > left+thumb:
					*s.offset = min(limit, *s.offset+s.visible)
				default:
					s.dragging = true
					s.grab = e.X - left
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			case gfx.PointerMove:
				if !s.dragging {
					return gfx.EventResult{}
				}
				next := max(0, min(limit, int((e.X-bar.X-s.grab)/step+0.5)))
				changed := next != *s.offset
				*s.offset = next
				return gfx.EventResult{Handled: true, Repaint: changed}
			case gfx.PointerUp:
				if !s.dragging {
					return gfx.EventResult{}
				}
				s.dragging = false
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		},
	}
}

func (s *columnScrollbar) view(label string, width float32, offset *int, visible, total int) {
	s.prepare()
	s.offset, s.visible, s.total = offset, visible, total
	ui.Key(label)
	c := paintColors()
	dragging := s.dragging
	ctrl := ui.Control(label, &s.handlers).Size(width, 12).Shrink(0)
	id := ctrl.N().ID
	ctrl.Draw(func(d *ui.DrawContext) {
		if s.offset == nil {
			return
		}
		s.bar = d.Rect
		bar := d.Rect
		limit := total - visible
		thumb := max(float32(18), bar.Width*float32(visible)/float32(total))
		step := (bar.Width - thumb) / float32(limit)
		left := bar.X + step*float32(*offset)
		progress := float32(1)
		if !dragging {
			target := float32(0)
			if d.Canvas.Hovered() == id {
				target = 1
			}
			progress = d.Canvas.Animate(id, 0, target, gfx.DefaultMotion())
		}
		shade := c.subtle.Mix(c.blue, progress)
		d.Canvas.Rounded(gfx.Rect{X: bar.X, Y: bar.Y + 4, Width: bar.Width, Height: 4}, 2, c.rule)
		d.Canvas.Rounded(gfx.Rect{X: left, Y: bar.Y + 2, Width: thumb, Height: 8}, 4, shade)
	})
}
