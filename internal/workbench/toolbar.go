package workbench

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/ui"
)

type searchBox struct {
	open, focus bool
	query       string
}

func (s *searchBox) toggle() {
	s.open = !s.open
	s.focus = s.open
	if !s.open {
		s.query = ""
	}
	ui.CurrentFrame().RequestRelayout()
}

type commitSearch struct {
	searchBox
	jump                 string
	scanned              int
	scanning, awaitFirst bool
	last                 string
	matches              []int
	index                int
}

func (h *historyPage) toolbar(w *workspace, width float32) {
	refresh := !w.writing && ui.Shortcut(0, "f5")
	ui.Row().Height(50).Shrink(0).PadX(8).Gap(3).Background(panelBG).Items(ui.Center).Children(func() {
		// Equal flexible sides keep the actions centered even with more controls on the right.
		ui.Row().Width(0).Grow(1).Gap(4).Items(ui.Center).Children(func() {
			left := "展开左栏"
			if w.nav.visible(width) {
				left = "收起左栏"
			}
			if tool(left, leftIcon, true).Clicked() {
				w.nav.setVisible(width, !w.nav.visible(width))
				ui.CurrentFrame().RequestRelayout()
			}
			separator()
			button := tool("提交", commitIcon, width < 975).Tooltip("工作区与提交")
			if w.commit.active {
				button.Color(blue).Background(selectedBG)
			}
			if button.Clicked() {
				h.openCommit(w)
			}
		})
		w.quick.buttons(w, h, width)
		ui.Row().Width(0).Grow(1).Gap(4).Items(ui.Center).Justify(ui.End).Children(func() {
			if tool("自定义快捷栏", settingsIcon, true).Clicked() {
				w.quick.edit()
			}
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
	})
	w.quick.settings(w)
	if refresh {
		id := h.selected().ID
		ui.After(func() { w.reload(id) })
	}
}

func (h *historyPage) searchField(w *workspace) {
	s := &h.search
	ui.Row().Height(38).Shrink(0).PadX(8).Gap(5).Items(ui.Center).Background(panelBG).Children(func() {
		field := ui.TextField(&s.query, "搜索提交", "提交信息、作者或 ID").Icon(searchIcon).Width(0).Grow(1).Height(30).FontSize(13)
		if s.focus {
			s.focus = false
			field.RequestFocus()
		}
		next, prev := field.Shortcut(0, "enter"), field.Shortcut(ui.Shift, "enter")
		if field.Shortcut(0, "escape") || tool("关闭提交搜索", closeIcon, true).Size(24, 24).Clicked() {
			s.toggle()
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
			h.paging.stopJump()
			h.paging.paused = false
			s.scanned = 0
			s.scanning = strings.TrimSpace(s.query) != ""
			s.awaitFirst = s.scanning
			s.index = 0
			s.matches = s.matches[:0]
			ui.CurrentFrame().RequestRelayout()
		}
		query := strings.ToLower(strings.TrimSpace(s.query))
		if query == "" {
			return
		}
		for ; s.scanned < len(h.commits); s.scanned++ {
			c := h.commits[s.scanned]
			if strings.Contains(strings.ToLower(c.Subject+" "+c.Body+" "+c.Author+" "+c.Email+" "+c.ID+" "+c.Refs), query) {
				s.matches = append(s.matches, s.scanned)
			}
		}
		if h.paging.more {
			progress := "搜索中…"
			if h.paging.paused || h.paging.err != nil {
				progress = "部分历史"
			}
			ui.Text(progress).FontSize(12).Color(subtle)
		}
		n := len(s.matches)
		if n == 0 {
			if !h.paging.more {
				ui.Text("无结果").FontSize(12).Color(subtle)
			}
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
		if next || prev || s.awaitFirst {
			s.awaitFirst = false
			s.jump = h.commits[s.matches[s.index]].ID
		}
	})
}
