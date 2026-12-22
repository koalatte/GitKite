package workbench

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

const (
	toolbarPadding = 8
	toolbarGap     = 3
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

type commitBodyRequest struct {
	repo, query string
	sequence    uint64
}

type commitSearch struct {
	searchBox
	jump                 string
	scanned              int
	scanning, awaitFirst bool
	last                 string
	matches              []int
	matchedSet           map[int]bool
	index                int
	bodyKey              commitBodyRequest
	bodyLoad             *ui.EffectState[map[string]bool, commitBodyRequest]
	bodyIDs              map[string]bool
	bodyReady            bool
}

func matchesCommit(c history.Commit, query string) bool {
	return strings.Contains(strings.ToLower(c.Subject), query) ||
		strings.Contains(strings.ToLower(c.Author), query) ||
		strings.Contains(strings.ToLower(c.Email), query) ||
		strings.Contains(strings.ToLower(c.ID), query) ||
		strings.Contains(strings.ToLower(c.Refs), query) ||
		c.Body != "" && strings.Contains(strings.ToLower(c.Body), query)
}

func (s *commitSearch) clearBody() {
	s.bodyLoad = nil
	s.bodyIDs = nil
	s.bodyReady = false
	s.bodyKey.query = ""
	clear(s.matchedSet)
}

func (s *commitSearch) release() {
	*s = commitSearch{}
}

func (s *commitSearch) addMatch(index int) {
	if s.matchedSet == nil {
		s.matchedSet = make(map[int]bool)
	}
	if s.matchedSet[index] {
		return
	}
	s.matchedSet[index] = true
	s.matches = append(s.matches, index)
}

func (h *historyPage) toolbar(w *workspace, width float32) {
	refresh := !w.writing && ui.Shortcut(0, "f5")
	side, button, compact := w.quick.layout(width)
	ui.Row().Height(50).Shrink(0).PadX(toolbarPadding).Gap(toolbarGap).Background(paintColors().panelBG).Items(ui.Center).Children(func() {
		ui.Row().Width(0).Grow(1).Gap(4).Items(ui.Center).Children(func() {
			left := w.tr("展开左栏")
			if w.nav.visible(width) {
				left = w.tr("收起左栏")
			}
			if tool(left, leftIcon, true).Clicked() {
				w.nav.setVisible(width, !w.nav.visible(width))
				ui.CurrentFrame().RequestRelayout()
			}
			w.selectors(h, side-36)
		})
		w.quick.buttons(w, h, button, compact)
		ui.Row().Width(0).Grow(1).Gap(4).Items(ui.Center).Justify(ui.End).Children(func() {
			if tool(w.tr("自定义快捷栏"), settingsIcon, true).Clicked() {
				w.quick.edit()
			}
			separator()
			right := w.tr("收起详情")
			if w.hideDetail {
				right = w.tr("展开详情")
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

func selector(label, value, hint string, icon gfx.Icon, color gfx.Color, width float32, open *bool) ui.Box {
	button := ui.Button(label).Ghost().Size(width, 32).Shrink(0).PadX(6).Gap(5).Items(ui.Center).Tooltip(hint)
	if width < 66 {
		button.PadX(1).Gap(1).Justify(ui.Center)
	}
	if button.Clicked() {
		*open = !*open
	}
	arrow := downIcon
	if *open {
		arrow = upIcon
		button.Background(paintColors().selectedBG)
	}
	return button.Children(func() {
		if width < 44 || width >= 80 {
			uiIcon(icon, 16, color).Shrink(0)
		}
		if width >= 44 {
			ui.Text(value).Width(0).Grow(1).FontSize(scaled(13)).Color(paintColors().ink).Ellipsis()
			uiIcon(arrow, 12, paintColors().subtle).Shrink(0)
		}
	})
}

func (w *workspace) selectors(h *historyPage, width float32) {
	n := &w.nav
	name, head := w.tabName(w.projectTab), n.headLabel(w)
	// Allow for padding, two icons and their gaps. Short names keep the arrow close.
	surface := ui.CurrentFrame().Surface
	repoWidth := min(154, max(80, surface.TextWidth(name, scaled(13))+56))
	branchWidth := min(204, max(80, surface.TextWidth(head, scaled(13))+56))
	const divider = 4 + 1 + 4
	if width < 172 || (n.data.headErr != nil || n.data.checkout.DetachedID != "") && width < branchWidth+divider+80 {
		repoWidth = 28
	} else {
		repoWidth = min(repoWidth, max(80, width-divider-branchWidth))
	}
	repo := selector(w.tr("选择仓库"), name, w.current.path, openIcon, paintColors().secondary, repoWidth, &n.repoMenu)
	ui.Menu(repo, &n.repoMenu, func(m *ui.MenuItems) {
		w.tabItems(m)
		m.Separator()
		w.openRepositoryItem(m)
		var closed []string
		for _, path := range w.recent {
			if !slices.ContainsFunc(w.tabs, func(tab *projectTab) bool { return samePath(tab.current.path, path) }) {
				closed = append(closed, path)
			}
		}
		w.recentRepositories(m, closed)
	})
	separator()
	branchWidth = min(branchWidth, width-repoWidth-divider)
	branch := selector(w.tr("选择分支"), head, head, branchIcon, paintColors().mint, branchWidth, &n.branchMenu)
	ui.Menu(branch, &n.branchMenu, func(m *ui.MenuItems) {
		m.WidthRange(224, 380)
		m.RowHeight(30)
		switch {
		case !n.ready || n.data.refsErr != nil || h == nil:
			m.Label(head)
			if n.data.refsErr != nil {
				m.Label(w.tr("引用读取失败"))
			}
			return
		case n.data.headErr != nil:
			m.Label(head)
		case n.data.checkout.DetachedID != "":
			if m.Item(head).Icon(locateIcon).Clicked() {
				w.locateHead(h)
			}
		}
		if len(n.data.refs.Local)+len(n.data.refs.Remote) == 0 {
			m.Label(w.tr("暂无分支"))
			return
		}
		m.Sub(w.tr("切换分支"), func(sub *ui.MenuItems) {
			w.branchItems(h, sub, true)
		}).Icon(branchIcon).Disabled(w.writing || n.data.headErr != nil)
		m.Separator()
		w.branchItems(h, m, false)
	})
}

func (w *workspace) branchItems(h *historyPage, m *ui.MenuItems, switching bool) {
	m.WidthRange(224, 380)
	for _, index := range []int{localGroup, remoteGroup} {
		group := &w.nav.groups[index]
		if len(group.refs) == 0 {
			continue
		}
		m.Label(w.tr(group.title))
		for _, ref := range group.refs {
			active := index == localGroup && ref.Name == w.nav.data.checkout.Branch
			item := m.Item(ref.Name).Disabled(switching && (active || w.writing))
			if active {
				item.Checked(true)
			} else {
				item.Icon(group.icon)
			}
			if !item.Clicked() {
				continue
			}
			if switching {
				h.switchBranch(ref, index == remoteGroup)
			} else {
				w.locateRef(h, group, ref)
			}
		}
	}
}

func (h *historyPage) searchField(w *workspace) {
	s := &h.search
	ui.Row().Height(38).Shrink(0).PadX(8).Gap(5).Items(ui.Center).Background(paintColors().panelBG).Children(func() {
		field := ui.TextField(&s.query, w.tr("搜索提交"), w.tr("提交信息、作者或 ID")).Icon(searchIcon).Width(0).Grow(1).Height(30).FontSize(scaled(13))
		if s.focus {
			s.focus = false
			field.RequestFocus()
		}
		next, prev := field.Shortcut(0, "enter"), field.Shortcut(ui.Shift, "enter")
		if field.Shortcut(0, "escape") || tool(w.tr("关闭提交搜索"), closeIcon, true).Size(24, 24).Clicked() {
			s.toggle()
		}
		if s.query != "" {
			field.Action(closeIcon, w.tr("清除搜索"))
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
			clear(s.matchedSet)
			s.bodyIDs = nil
			s.bodyReady = false
			s.bodyKey = commitBodyRequest{repo: h.repo, query: strings.TrimSpace(s.query), sequence: s.bodyKey.sequence + 1}
			ui.CurrentFrame().RequestRelayout()
		}
		query := strings.ToLower(strings.TrimSpace(s.query))
		if query == "" {
			return
		}
		for ; s.scanned < len(h.commits); s.scanned++ {
			c := h.commits[s.scanned]
			if matchesCommit(c, query) || s.bodyIDs[c.ID] {
				s.addMatch(s.scanned)
			}
		}
		if s.bodyKey.query != "" && !s.bodyReady && h.repo != "" {
			if s.bodyLoad == nil {
				s.bodyLoad = ui.NewEffectKeyed(func(ctx context.Context, key commitBodyRequest) (map[string]bool, error) {
					select {
					case <-ctx.Done():
						return nil, ctx.Err()
					case <-time.After(220 * time.Millisecond):
					}
					ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
					defer cancel()
					return history.MatchCommitMessages(ctx, key.repo, key.query)
				})
			}
			ui.Effect(s.bodyLoad, s.bodyKey)
			if ids, err, ok := s.bodyLoad.Take(); ok {
				s.bodyReady = true
				if err == nil && len(ids) > 0 {
					s.bodyIDs = ids
					added := false
					for id := range ids {
						if pos, exists := h.positions[id]; exists && !s.matchedSet[pos] {
							s.addMatch(pos)
							added = true
						}
					}
					if added {
						slices.Sort(s.matches)
						ui.CurrentFrame().RequestRelayout()
					}
				}
			}
		}
		if h.paging.more {
			progress := w.tr("搜索中…")
			if h.paging.paused || h.paging.err != nil {
				progress = w.tr("部分历史")
			}
			ui.Text(progress).FontSize(scaled(12)).Color(paintColors().subtle)
		}
		n := len(s.matches)
		if n == 0 {
			if !h.paging.more {
				ui.Text(w.tr("无结果")).FontSize(scaled(12)).Color(paintColors().subtle)
			}
			return
		}
		ui.Text(fmt.Sprintf("%d / %d", s.index+1, n)).FontSize(scaled(12)).Color(paintColors().secondary)
		if tool(w.tr("上一条"), backIcon, true).Clicked() {
			prev = true
		}
		if tool(w.tr("下一条"), nextIcon, true).Clicked() {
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
