package workbench

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/ui"
)

type commitSearch struct {
	query, last string
	matches     []int
	index       int
}

func (h *historyPage) toolbar(w *workspace, width float32) {
	compact := width < 890
	refresh := ui.Shortcut(0, "f5")
	ui.Row().Height(44).Shrink(0).PadX(8).Gap(5).Background(panelBG).Items(ui.Center).Children(func() {
		left := "展开左栏"
		if w.nav.visible(width) {
			left = "收起左栏"
		}
		if tool(left, leftIcon, true).Clicked() {
			if width < sidebarBreakpoint {
				w.nav.narrowOpen = !w.nav.narrowOpen
			} else {
				w.nav.hidden = !w.nav.hidden
			}
			ui.CurrentFrame().RequestRelayout()
		}
		separator()
		if width >= 760 {
			ui.Text("提交历史").FontSize(14).Bold().PadX(8)
			separator()
		}
		if tool("刷新", refreshIcon, compact).Tooltip("刷新仓库  F5").Clicked() {
			refresh = true
		}
		if tool("定位 HEAD", locateIcon, compact).Clicked() {
			h.locate(w.nav.headID(h.commits), w)
		}
		ui.Spacer()
		h.searchField(w, width)
		separator()
		right := "收起详情"
		if w.hideDetail {
			right = "展开详情"
		}
		if tool(right, rightIcon, true).Clicked() {
			w.hideDetail = !w.hideDetail
			ui.CurrentFrame().RequestRelayout()
		}
	})
	if refresh {
		id := h.selected().ID
		ui.After(func() { w.open(w.current.path); w.restoreID = id })
	}
}

func (h *historyPage) searchField(w *workspace, width float32) {
	s := &h.search
	field := ui.TextField(&s.query, "搜索提交", "搜索提交、作者或 ID").Icon(searchIcon).Width(min(310, width*0.32)).Height(30).FontSize(13)
	if ui.Shortcut(ui.Primary, "f") {
		field.RequestFocus()
	}
	next, prev := field.Shortcut(0, "enter"), field.Shortcut(ui.Shift, "enter")
	if field.Shortcut(0, "escape") {
		s.query = ""
	}
	if s.query != "" {
		field.Action(closeIcon, "清除搜索")
		if field.ActionClicked() {
			s.query = ""
		}
	}
	changed := s.last != s.query
	if changed {
		s.last = s.query
		s.index = 0
		s.matches = s.matches[:0]
		if query := strings.ToLower(strings.TrimSpace(s.query)); query != "" {
			for i, c := range h.commits {
				if strings.Contains(strings.ToLower(c.Subject+" "+c.Author+" "+c.Email+" "+c.ID+" "+c.Refs), query) {
					s.matches = append(s.matches, i)
				}
			}
		}
		ui.CurrentFrame().RequestRelayout()
	}
	if s.query == "" {
		return
	}
	n := len(s.matches)
	if n == 0 {
		ui.Text("无结果").FontSize(12).Color(subtle)
		return
	}
	ui.Text(fmt.Sprintf("%d / %d", s.index+1, n)).FontSize(12).Color(secondary)
	if tool("上一条", backIcon, true).Clicked() {
		prev = true
	}
	if tool("下一条", nextIcon, true).Clicked() {
		next = true
	}
	if next {
		s.index = (s.index + 1) % n
	}
	if prev {
		s.index = (s.index + n - 1) % n
	}
	if next || prev || changed {
		h.locate(h.commits[s.matches[s.index]].ID, w)
	}
}
