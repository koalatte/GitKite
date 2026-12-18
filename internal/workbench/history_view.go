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
	repo                          string
	diff                          *diffView
	offset                        float32
	resume                        bool
	commits                       []history.Commit
	rows                          []graph.Row
	positions                     map[string]int
	list                          ui.ListState
	panel                         *detailPanel
	lanes, first, previous, count int
	initialLanes                  int
	bounds                        gfx.Rect
	search                        commitSearch
}

func (w *workspace) historyView(commits []history.Commit, read detailReader) func() {
	h := &historyPage{
		repo: w.current.path, diff: newDiffView(), commits: commits,
		rows: make([]graph.Row, len(commits)), positions: make(map[string]int, len(commits)),
		panel: newDetailPanel(w.current.path, read), previous: -1,
	}
	var layout graph.Layout
	for i, c := range commits {
		h.positions[c.ID] = i
		row := layout.Next(c.ID, c.Parents)
		h.rows[i] = row
		h.lanes = max(h.lanes, row.Lane+1)
		for _, edge := range row.Links {
			h.lanes = max(h.lanes, edge.Lane+1)
		}
	}
	// Keep the column stable while scrolling. Expand it only for an explicit
	// pan or selection outside the compact initial range.
	for _, row := range h.rows[:min(32, len(h.rows))] {
		h.initialLanes = max(h.initialLanes, row.Lane+1)
		for _, edge := range row.Links {
			h.initialLanes = max(h.initialLanes, edge.Lane+1)
		}
	}
	h.list.Label = func(i int) string { return commits[i].Subject }
	return func() { h.view(w) }
}

func (h *historyPage) selected() history.Commit { return h.commits[max(0, h.list.Selected())] }

func (h *historyPage) locate(id string, w *workspace) {
	pos, ok := h.positions[id]
	if !ok {
		w.messages.Show("目标超出已加载范围", "", ui.ToastInfo)
		return
	}
	h.closeDiff()
	h.resume = false
	h.list.Select(pos)
	h.list.ScrollTo(pos, ui.ListCenter)
	w.nav.message, w.nav.browsing = "", ""
	ui.CurrentFrame().RequestRelayout()
}

func (h *historyPage) view(w *workspace) {
	bounds := ui.PageBounds()
	if bounds != h.bounds {
		h.bounds = bounds
		ui.CurrentFrame().RequestRelayout()
	}
	width := bounds.Width
	if h.diff.key.id != "" && ui.Shortcut(0, "escape") {
		h.closeDiff()
	}
	h.toolbar(w, width)
	ui.Divider()
	ui.Row().Height(0).Grow(1).Children(func() {
		if w.nav.visible(width) {
			side := min(w.leftSplit.Pos, width-342)
			ui.Column().Width(side).FillHeight().Shrink(0).Background(panelBG).Children(func() { w.sidebar(&h.list, h.positions, h.selected().ID) })
			ui.Splitter(&w.leftSplit).SplitterThickness(handleWidth).Mins(172, 336).Maxs(360, 0)
			width -= side + handleWidth
		}
		ui.Part("history")
		ui.Column().Width(0).Grow(1).FillHeight().Children(func() { h.content(w, width) })
	})
	h.statusbar(w)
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
			if h.diff.key.id != "" && h.diff.key.id != h.selected().ID {
				h.closeDiff()
				h.resume = false
			}
			if h.diff.key.id != "" {
				h.diffContent(listWidth)
			} else {
				h.historyList(w, listWidth)
			}
		})
		if w.hideDetail {
			return
		}
		if stacked {
			ui.Divider()
			ui.Column().Height(ui.PageBounds().Height * 0.44).Background(panelBG).Shrink(0).Children(func() { h.panel.view(w, h, true) })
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
	if h.previous != h.list.Selected() || h.count > count {
		lane := h.rows[selected].Lane
		h.first = min(lane, max(h.first, lane-count+1))
		h.previous = h.list.Selected()
	}
	h.count = count
	h.first = min(h.first, h.lanes-count)
	graphWidth := max(float32(50), x(count-1)+12)
	author := width >= 655
	date := width >= 445
	heading().PadX(8).Gap(8).Children(func() {
		ui.Text("提交图").Width(graphWidth).FontSize(12).Color(secondary)
		ui.Text("提交信息").Grow(1).FontSize(12).Color(secondary)
		if author {
			ui.Text("作者").Width(95).FontSize(12).Color(secondary)
		}
		if date {
			ui.Text("时间").Width(106).TextEnd().FontSize(12).Color(secondary)
		}
	})
	today := time.Now().Format("2006-01-02")
	area := ui.List(&h.list, len(h.commits), func(r ui.ListRow) {
		active := r.Index == selected
		r.Element.Height(rowHeight).PadRight(8).Gap(8).Items(ui.Center)
		if active {
			r.Element.Background(selectedBG)
		}
		row, c := h.rows[r.Index], h.commits[r.Index]
		stripe := ui.Row().Size(3, rowHeight).Shrink(0)
		if active {
			stripe.Background(blue)
		}
		ui.Row().Size(graphWidth-3, rowHeight).Shrink(0).Draw(func(d *ui.DrawContext) { drawRow(d, row, h.first, count, authorInitial(c.Author), active) })
		if c.Refs != "" && width >= 420 {
			referenceBadge(c.Refs, color(row.Lane), width)
		}
		ui.Text(c.Subject).Width(0).Grow(1).Ellipsis().FontSize(13)
		if author {
			ui.Text(c.Author).Width(95).Shrink(0).Ellipsis().FontSize(12).Muted()
		}
		if date {
			ui.Text(strings.Replace(c.Date, today+" ", "今天  ", 1)).Width(106).Shrink(0).TextEnd().FontSize(12).Muted()
		}
		ui.ContextMenu(r.Element, func(menu *ui.MenuItems) {
			if menu.Item("复制提交 ID").Icon(copyIcon).Clicked() {
				w.copyText(c.ID)
			}
			if menu.Item("复制提交说明").Clicked() {
				w.copyText(c.Subject)
			}
			if menu.Item("查看提交详情").Icon(rightIcon).Clicked() {
				w.hideDetail = false
				h.locate(c.ID, w)
			}
		})
	}).Label("提交历史").Grow(1)
	if h.resume {
		area.ScrollState().ScrollTo(h.offset)
		h.resume = false
		ui.CurrentFrame().RequestRelayout()
	} else {
		h.offset = area.ScrollState().Offset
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
	switch {
	case strings.HasPrefix(name, "HEAD -> "):
		name = strings.TrimPrefix(name, "HEAD -> ")
		accent = mint
	case strings.HasPrefix(name, "tag: "):
		name = strings.TrimPrefix(name, "tag: ")
		symbol = tagIcon
	case strings.HasPrefix(name, "origin/"):
		name = strings.TrimPrefix(name, "origin/")
		symbol = remoteIcon
	}
	ui.Row().MaxWidth(min(174, width*0.22)).Height(21).PadX(6).Gap(4).Radius(4).Background(accent.WithAlpha(0.14)).Items(ui.Center).Children(func() {
		ui.Icon(symbol).Size(12, 12).Shrink(0).Color(accent)
		ui.Text(name).FontSize(12).Color(accent).Ellipsis().OverflowTooltip(refs)
		if more {
			ui.Text(fmt.Sprintf("+%d", 1+strings.Count(others, ", "))).FontSize(11).Shrink(0).Color(accent)
		}
	})
}

func (h *historyPage) statusbar(w *workspace) {
	ui.Divider()
	ui.Row().Height(28).Shrink(0).PadX(12).Items(ui.Center).Gap(7).Background(headerBG).Children(func() {
		ui.Text(fmt.Sprintf("已加载 %d 条提交", len(h.commits))).FontSize(12).Color(secondary)
		if h.bounds.Width >= 780 {
			separator()
			ui.Text(w.current.path).FontSize(12).Muted().Ellipsis().Width(0).Grow(1)
		} else {
			ui.Spacer()
		}
		if h.diff.key.id != "" {
			ui.Text("Esc  返回历史").Muted().FontSize(12)
		} else if h.count < h.lanes {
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
