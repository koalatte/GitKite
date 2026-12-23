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

type searchScope uint8

const (
	searchMessage searchScope = iota
	searchUser
	searchID
)

var searchScopes = []searchScope{searchMessage, searchUser, searchID}

func (scope searchScope) label() string {
	return [...]string{"提交信息", "用户", "ID"}[scope]
}

func (scope searchScope) placeholder() string {
	return [...]string{"摘要或正文", "作者姓名或邮箱", "完整或部分提交 ID"}[scope]
}

type commitSearch struct {
	searchBox
	scope, lastScope     searchScope
	jump                 string
	scanned              int
	lastBatch            time.Duration
	scanning, awaitFirst bool
	last                 string
	matches              []int
	matched              []bool
	index                int
	resumeID             string
	bodyKey              commitBodyRequest
	bodyLoad             *ui.EffectState[map[string]bool, commitBodyRequest]
	bodyIDs              map[string]bool
}

const (
	searchBatchLimit  = 4096
	searchBatchBudget = 2 * time.Millisecond
)

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func containsFoldASCII(s, lowerQuery string) bool {
	n := len(lowerQuery)
	if n == 0 {
		return true
	}
	if len(s) < n {
		return false
	}
	first := lowerQuery[0]
	limit := len(s) - n
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != first {
			continue
		}
		matched := true
		for j := 1; j < n; j++ {
			b := s[i+j]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if b != lowerQuery[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func containsFold(text, lowerQuery string) bool {
	if isASCII(text) {
		return containsFoldASCII(text, lowerQuery)
	}
	return strings.Contains(strings.ToLower(text), lowerQuery)
}

func (scope searchScope) matches(c history.Commit, query string) bool {
	switch scope {
	case searchUser:
		return containsFold(c.Author, query) || containsFold(c.Email, query)
	case searchID:
		return containsFoldASCII(c.ID, query)
	default:
		return containsFold(c.Subject, query) || containsFold(c.Body, query)
	}
}

func (s *commitSearch) clearResults() {
	s.bodyLoad = nil
	s.bodyIDs = nil
	s.bodyKey.query = ""
	s.matches = nil
	s.matched = nil
	s.scanned = 0
	s.scanning = false
	s.awaitFirst = false
	s.index = 0
	s.jump = ""
	s.resumeID = ""
}

func (h *historyPage) suspendSearch() {
	s := &h.search
	if !s.open || !s.scanning {
		return
	}
	if h.paging.target == "" {
		h.paging.job = nil
	}
	s.clearResults()
	s.resumeID = h.selected().ID
}

func (s *commitSearch) release() {
	*s = commitSearch{}
}

func (s *commitSearch) scanBatch(commits []history.Commit, lowerQuery string, limit int, budget time.Duration) {
	if s.scanned >= len(commits) {
		return
	}
	start := time.Now()
	end := min(len(commits), s.scanned+limit)
	for i := 0; s.scanned < end; i++ {
		if i&255 == 255 && time.Since(start) >= budget {
			break
		}
		c := commits[s.scanned]
		if s.scope.matches(c, lowerQuery) || s.bodyIDs[c.ID] {
			s.addMatch(s.scanned)
		}
		s.scanned++
	}
}

func (s *commitSearch) addMatch(index int) {
	if index >= len(s.matched) {
		s.matched = append(s.matched, make([]bool, index+1-len(s.matched))...)
	}
	if s.matched[index] {
		return
	}
	s.matched[index] = true
	s.matches = append(s.matches, index)
}

func (h *historyPage) toolbar(w *workspace, width float32) {
	refresh := !w.writing && ui.Shortcut(0, "f5")
	pendingCount := 0
	if w.commit.state != nil {
		pendingCount = w.commit.state.Count
	}
	conflictCount := w.commit.conflictCount()
	side, button, compact := w.quick.layout(width, pendingCount)
	c := paintColors()
	ui.Row().Height(44).Shrink(0).PadX(toolbarPadding).Gap(toolbarGap).Background(c.caption).Items(ui.Center).Children(func() {
		ui.Row().Width(0).Grow(1).Gap(4).Items(ui.Center).Children(func() {
			left := w.tr("展开左栏")
			if w.nav.visible(width) {
				left = w.tr("收起左栏")
			}
			if tool(left, leftIcon, true).Clicked() {
				w.nav.setVisible(width, !w.nav.visible(width))
				ui.CurrentFrame().RequestRelayout()
			}
			selectorsWidth := side - 36
			badgeReserve := float32(0)
			if conflictCount > 0 && selectorsWidth >= 226 {
				badgeReserve = 88
			}
			w.selectors(h, selectorsWidth-badgeReserve)
			if conflictCount > 0 && selectorsWidth >= 226 {
				label := fmt.Sprintf(w.tr("冲突 · %d"), conflictCount)
				badge := ui.Button(label).Ghost().Height(26).PadX(8).Gap(5).Radius(8).Shrink(0).Items(ui.Center).
					Background(c.red.WithAlpha(0.12)).Border(1, c.red.WithAlpha(0.32)).
					Hover(ui.Look{}.Background(c.red.WithAlpha(0.20))).
					Tooltip(w.tr("查看并解决冲突"))
				badge.Children(func() {
					uiIcon(conflictIcon, 13, c.red).Shrink(0)
					ui.Text(label).FontSize(scaled(12)).Bold().Color(c.red).Shrink(0)
				})
				if badge.Clicked() {
					h.openCommit(w)
				}
			}
		})
		ui.Row().Height(34).Shrink(0).Radius(10).PadX(4).Gap(toolbarGap).Background(c.canvasBG).Border(1, c.rule).Items(ui.Center).Children(func() {
			w.quick.buttons(w, h, button, compact)
		})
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

func selector(label, value, hint string, icon gfx.Icon, color gfx.Color, width float32, open *bool, dot bool) ui.Box {
	c := paintColors()
	button := ui.Button(label).Ghost().Size(width, 30).Shrink(0).Radius(8).PadX(6).Gap(5).Items(ui.Center).Tooltip(hint)
	if width < 66 {
		button.PadX(1).Gap(1).Justify(ui.Center)
	}
	if button.Clicked() {
		*open = !*open
	}
	arrow := downIcon
	if *open {
		arrow = upIcon
		button.Background(c.selectedBG)
	}
	return button.Children(func() {
		if width < 44 || width >= 80 {
			if dot {
				dotColor := color
				ui.Row().Size(12, 12).Shrink(0).Draw(func(d *ui.DrawContext) {
					d.Canvas.Rounded(d.Rect.Centered(11, 11), 5.5, dotColor.WithAlpha(0.22))
					d.Canvas.Rounded(d.Rect.Centered(6, 6), 3, dotColor)
				})
			} else {
				uiIcon(icon, 15, color).Shrink(0)
			}
		}
		if width >= 44 {
			ui.Text(value).Width(0).Grow(1).FontSize(scaled(13)).Color(c.ink).Ellipsis()
			uiIcon(arrow, 12, c.subtle).Shrink(0)
		}
	})
}

func (w *workspace) selectors(h *historyPage, width float32) {
	n := &w.nav
	name, head := w.tabName(w.projectTab), n.headLabel(w)
	// Allow for padding, two icons and their gaps. Short names keep the arrow close.
	surface := ui.CurrentFrame().Surface
	repoWidth := min(154, max(80, surface.TextWidth(name, scaled(13))+56))
	branchWidth := min(208, max(80, surface.TextWidth(head, scaled(13))+60))
	const divider = 4 + 1 + 4
	if width < 172 || (n.data.headErr != nil || n.data.checkout.DetachedID != "") && width < branchWidth+divider+80 {
		repoWidth = 28
	} else {
		repoWidth = min(repoWidth, max(80, width-divider-branchWidth))
	}
	repo := selector(w.tr("选择仓库"), name, w.current.path, openIcon, paintColors().secondary, repoWidth, &n.repoMenu, false)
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
	branchWidth = min(branchWidth, width-repoWidth-divider)
	branch := selector(w.tr("选择分支"), head, head, branchIcon, paintColors().blue, branchWidth, &n.branchMenu, true)
	if !n.branchMenu {
		branch.Background(paintColors().canvasBG).Border(1, paintColors().rule)
	}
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

func readCommitMatches(ctx context.Context, key commitBodyRequest) (map[string]bool, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(220 * time.Millisecond):
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return history.MatchCommitMessages(ctx, key.repo, key.query)
}

func (h *historyPage) mergeBodyMatches(ids map[string]bool) {
	s := &h.search
	s.bodyIDs = ids
	// Later batches check bodyIDs as they scan, preserving history order.
	before := len(s.matches)
	for id := range ids {
		if pos, exists := h.positions[id]; exists && pos < s.scanned {
			s.addMatch(pos)
		}
	}
	if len(s.matches) == before {
		return
	}
	current := s.matches[s.index]
	slices.Sort(s.matches)
	if before > 0 {
		s.index, _ = slices.BinarySearch(s.matches, current)
	}
}

func (h *historyPage) updateSearch(query string) {
	s := &h.search
	changed := s.last != query || s.lastScope != s.scope
	if changed || s.resumeID != "" && !s.scanning {
		if changed {
			h.paging.stopJump()
			h.paging.paused = false
			s.clearResults()
		}
		s.last, s.lastScope = query, s.scope
		s.scanning = query != ""
		s.awaitFirst = changed && s.scanning
		if !s.scanning {
			h.paging.job = nil
			return
		}
		if s.scope == searchMessage && h.repo != "" {
			s.bodyKey = commitBodyRequest{repo: h.repo, query: query, sequence: s.bodyKey.sequence + 1}
			s.bodyLoad = ui.NewEffectKeyed(readCommitMatches)
		}
	}
	if query == "" {
		return
	}
	if s.bodyLoad != nil {
		ui.Effect(s.bodyLoad, s.bodyKey)
		if ids, err, ok := s.bodyLoad.Take(); ok {
			s.bodyLoad = nil
			if err == nil {
				h.mergeBodyMatches(ids)
			}
		}
	}
	// Viva may repeat the layout in the same frame. Schedule further batches explicitly.
	canvas := ui.Canvas()
	if s.scanned < len(h.commits) && (s.scanned == 0 || s.lastBatch != canvas.Now()) {
		s.lastBatch = canvas.Now()
		s.scanBatch(h.commits, strings.ToLower(query), searchBatchLimit, searchBatchBudget)
	}
	if s.scanned < len(h.commits) {
		canvas.RequestFrame()
	}
	if s.resumeID != "" {
		if pos, ok := h.positions[s.resumeID]; ok && pos < len(s.matched) && s.matched[pos] {
			s.index, _ = slices.BinarySearch(s.matches, pos)
			s.resumeID = ""
		}
	}
	if !h.paging.more && s.scanned == len(h.commits) && s.bodyLoad == nil {
		s.bodyIDs = nil
		s.matched = nil
		s.resumeID = ""
	}
}

func (s *commitSearch) move(delta int) {
	if n := len(s.matches); n > 0 {
		s.index = (s.index + delta + n) % n
		s.awaitFirst = true
	}
}

func (h *historyPage) searchKey(event gfx.KeyEvent) gfx.EventResult {
	if event.Release || h.released || !h.search.open {
		return gfx.EventResult{}
	}
	switch {
	case event.Key == gfx.KeyEscape && event.Modifiers == 0:
		h.closeSearch()
	case event.Key == gfx.KeyEnter && event.Modifiers == ui.Shift:
		h.search.move(-1)
	case event.Key == gfx.KeyEnter && event.Modifiers == 0:
		h.search.move(1)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (h *historyPage) searchField(w *workspace, width float32) {
	s := &h.search
	ui.Row().Height(38).Shrink(0).PadX(8).Gap(5).Items(ui.Center).Background(paintColors().panelBG).Children(func() {
		ui.Select(&s.scope, searchScopes, func(scope searchScope) string {
			return w.tr(scope.label())
		}).Label(w.tr("搜索范围")).Width(max(98, scaled(98))).Height(30).Shrink(0).FontSize(scaled(13)).Background(paintColors().canvasBG)
		field := ui.TextField(&s.query, w.tr("搜索提交"), w.tr(s.scope.placeholder())).Icon(searchIcon).Width(0).Grow(1).Height(30).FontSize(scaled(13))
		if s.focus || s.scope != s.lastScope {
			s.focus = false
			field.RequestFocus()
		}
		field.OnKey(h.searchKey)
		action := "清除搜索"
		if s.query == "" {
			action = "关闭提交搜索"
		}
		field.Action(closeIcon, w.tr(action))
		if field.ActionClicked() {
			ui.CurrentFrame().RequestRelayout()
			if s.query == "" {
				h.closeSearch()
				return
			}
			s.query = ""
			field.RequestFocus()
		}
		query := strings.TrimSpace(s.query)
		h.updateSearch(query)
		if query == "" {
			return
		}
		stillScanning := s.scanned < len(h.commits) || s.bodyLoad != nil
		n := len(s.matches)
		if (h.paging.more || stillScanning) && (width >= 460 || n == 0) {
			progress := w.tr("搜索中…")
			if !stillScanning && (h.paging.paused || h.paging.err != nil) {
				progress = w.tr("部分历史")
			}
			ui.Text(progress).FontSize(scaled(12)).Color(paintColors().subtle)
		}
		if n == 0 {
			if !h.paging.more && !stillScanning {
				ui.Text(w.tr("无结果")).FontSize(scaled(12)).Color(paintColors().subtle)
			}
			return
		}
		if width >= 360 {
			ui.Text(fmt.Sprintf("%d / %d", s.index+1, n)).FontSize(scaled(12)).Color(paintColors().secondary)
		}
		if tool(w.tr("上一条"), upIcon, true).Size(24, 24).Tooltip(w.tr("上一条  Shift+Enter")).Clicked() {
			s.move(-1)
		}
		if tool(w.tr("下一条"), downIcon, true).Size(24, 24).Tooltip(w.tr("下一条  Enter")).Clicked() {
			s.move(1)
		}
		if s.awaitFirst {
			s.awaitFirst = false
			s.resumeID = ""
			s.jump = h.commits[s.matches[s.index]].ID
		}
	})
}

func (h *historyPage) closeSearch() {
	if h.search.scanning && h.paging.target == "" {
		h.paging.job = nil
	}
	h.search.release()
}
