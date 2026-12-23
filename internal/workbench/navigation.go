package workbench

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type navigationData struct {
	gitDir, pick           string
	detachedID             string
	checkout               history.Checkout
	refs                   history.References
	stashes                []history.Reference
	worktrees, modules     []history.RelatedRepo
	worktreeErr, moduleErr error
	stashErr               error
	headErr, refsErr       error
}

func readNavigation(ctx context.Context, key request) (navigationData, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var data navigationData
	data.checkout, data.headErr = history.ReadCheckout(ctx, key.path)
	if data.checkout.DetachedID != "" {
		data.detachedID, data.headErr = history.ResolveHead(ctx, key.path)
	}
	data.refs, data.refsErr = history.ReadReferences(ctx, key.path)
	data.stashes, data.stashErr = history.ReadStashes(ctx, key.path)
	data.gitDir, _ = history.GitDir(ctx, key.path)
	data.pick = history.PickHead(data.gitDir)
	data.worktrees, data.worktreeErr = history.ReadWorktrees(ctx, key.path)
	data.modules, data.moduleErr = history.ReadSubmodules(ctx, key.path)
	return data, nil
}

func (w *workspace) watchCheckout() {
	data := &w.nav.data
	if w.writing || w.loading || w.problem != "" || w.commit.confirm || !w.nav.ready || data.headErr != nil || data.gitDir == "" {
		return
	}
	ui.Effect(w.watch, history.CheckoutWatch{Repo: w.current.path, Dir: data.gitDir, Branch: data.checkout.Branch, DetachedID: data.detachedID, Pick: data.pick})
	if id, err, done := w.watch.Take(); done && err == nil {
		w.reload(id)
		ui.CurrentFrame().RequestRelayout()
	}
}

type refRow struct {
	history.Reference
	label  string
	count  int
	nested bool
}

type refGroup struct {
	icon           gfx.Icon
	scroll         scrollPosition
	width          float32
	rows           []refRow
	expanded       map[string]bool
	hasClosedDir   bool
	resized        bool
	title          string
	readErr        error
	related        map[string]history.RelatedRepo
	refs, matching []history.Reference
	list           ui.ListState
	split          heightSplit
	collapsed      bool
	beforeSearch   bool
}

const (
	localGroup = iota
	remoteGroup
	tagGroup
	stashGroup
	worktreeGroup
	moduleGroup
	groupCount
)

type navigation struct {
	repoMenu, branchMenu            bool
	data                            navigationData
	ready                           bool
	groups                          [groupCount]refGroup
	query, filtered                 string
	hidden, narrowOpen, flatRemotes bool
	browsing, message               string
	opening                         *ui.EffectState[string, request]
	openActivation                  int
	groupScroll                     scrollPosition
}

// A checkout may disappear between loading its row and clicking it. Validate
// outside the paint, and discard the intent if the user switches tabs.
func (w *workspace) updateRelatedOpen() bool {
	n := &w.nav
	if n.opening == nil {
		return false
	}
	if w.writing || n.openActivation != w.activation {
		n.opening = nil
		return false
	}
	ui.Effect(n.opening, w.current)
	path, err, done := n.opening.Take()
	if !done {
		return false
	}
	n.opening = nil
	if err != nil {
		w.messages.Show(w.tr("无法打开仓库"), w.errorText(err), ui.ToastError)
		return false
	}
	w.open(path)
	ui.CurrentFrame().RequestRelayout()
	return true
}

func relatedGroup(title string, icon gfx.Icon, entries []history.RelatedRepo, err error) refGroup {
	g := refGroup{title: title, icon: icon, collapsed: true, readErr: err, related: make(map[string]history.RelatedRepo)}
	for _, entry := range entries {
		g.refs = append(g.refs, history.Reference{Name: entry.Label, ID: entry.Path})
		g.related[entry.Path] = entry
	}
	return g
}

func (n *navigation) setData(data navigationData) {
	n.data, n.ready = data, true
	n.groups = [groupCount]refGroup{
		localGroup:    {title: "本地分支", icon: branchIcon, refs: data.refs.Local},
		remoteGroup:   {title: "远端分支", icon: remoteIcon, refs: data.refs.Remote, collapsed: true},
		tagGroup:      {title: "标签", icon: tagIcon, refs: data.refs.Tags, collapsed: true},
		stashGroup:    {title: "贮藏", icon: actions["Stash"].icon, refs: data.stashes, collapsed: true, readErr: data.stashErr},
		worktreeGroup: relatedGroup("工作树", openIcon, data.worktrees, data.worktreeErr),
		moduleGroup:   relatedGroup("子模块", treeIcon, data.modules, data.moduleErr),
	}
	for i := range n.groups {
		group := &n.groups[i]
		group.list.Label = func(j int) string { return group.rows[j].Name }
	}
	n.filter()
}

func (n *navigation) filter() {
	wasSearching := strings.TrimSpace(n.filtered) != ""
	n.filtered = n.query
	query := strings.ToLower(strings.TrimSpace(n.query))
	pathQuery := filepath.ToSlash(query)
	for i := range n.groups {
		group := &n.groups[i]
		group.matching = group.matching[:0]
		for _, ref := range group.refs {
			if query == "" || strings.Contains(strings.ToLower(ref.Name), query) ||
				group.related != nil && strings.Contains(strings.ToLower(filepath.ToSlash(ref.ID)), pathQuery) {
				group.matching = append(group.matching, ref)
			}
		}
		group.rebuild(i == remoteGroup && !n.flatRemotes && query == "")
		group.scroll = scrollPosition{}
		group.list.Select(-1)
		group.list.ScrollTo(0, ui.ListStart)
		if !wasSearching && query != "" {
			group.beforeSearch = group.collapsed
		}
		if wasSearching && query == "" {
			group.collapsed = group.beforeSearch
		} else if query != "" && len(group.matching) > 0 {
			group.collapsed = false
		}
	}
}

func (n *navigation) canExpand() bool {
	for i := range n.groups {
		group := &n.groups[i]
		if group.collapsed && len(group.matching) > 0 || group.hasClosedDir {
			return true
		}
	}
	return false
}

func (n *navigation) setCollapsed(collapsed bool) {
	for i := range n.groups {
		n.groups[i].collapsed = collapsed
	}
	remote := &n.groups[remoteGroup]
	remote.expanded = make(map[string]bool)
	if !collapsed {
		for _, ref := range remote.refs {
			dir := ref.Name[:strings.LastIndex(ref.Name, "/")+1]
			remote.expanded[dir] = true
		}
	}
	remote.rebuild(!n.flatRemotes && strings.TrimSpace(n.query) == "")
	ui.CurrentFrame().RequestRelayout()
}

// Keep the Git sort order within each directory. Search always shows full names.
func (g *refGroup) rebuild(grouped bool) {
	g.hasClosedDir = false
	g.width = 0
	g.rows = g.rows[:0]
	if !grouped || len(g.matching) < 24 {
		for _, ref := range g.matching {
			g.rows = append(g.rows, refRow{Reference: ref, label: ref.Name})
		}
		return
	}
	if g.expanded == nil {
		g.expanded = make(map[string]bool)
	}
	buckets := make(map[string][]history.Reference)
	var dirs []string
	for _, ref := range g.matching {
		dir := ref.Name[:strings.LastIndex(ref.Name, "/")+1]
		if len(buckets[dir]) == 0 {
			dirs = append(dirs, dir)
		}
		buckets[dir] = append(buckets[dir], ref)
	}
	for _, dir := range dirs {
		items := buckets[dir]
		nested := len(items) > 1 && dir != ""
		if nested {
			g.rows = append(g.rows, refRow{Reference: history.Reference{Name: dir}, label: strings.TrimSuffix(dir, "/"), count: len(items)})
			if !g.expanded[dir] {
				g.hasClosedDir = true
				continue
			}
		}
		for _, ref := range items {
			label := ref.Name
			if nested {
				label = strings.TrimPrefix(label, dir)
			}
			g.rows = append(g.rows, refRow{Reference: ref, label: label, nested: nested})
		}
	}
}

const sidebarBreakpoint = 1080

func (n *navigation) visible(width float32) bool {
	if width < sidebarBreakpoint {
		return n.narrowOpen
	}
	return !n.hidden
}

func (n *navigation) setVisible(width float32, visible bool) {
	if width < sidebarBreakpoint {
		n.narrowOpen = visible
	} else {
		n.hidden = !visible
	}
}

func (n *navigation) headLabel(w *workspace) string {
	switch {
	case n.data.headErr != nil:
		return w.tr("分支信息读取失败")
	case n.data.checkout.DetachedID != "":
		return w.tr("分离 HEAD  ") + n.data.checkout.DetachedID
	case n.ready:
		return n.data.checkout.Branch
	default:
		return w.tr("读取分支…")
	}
}

func (n *navigation) headID(commits []history.Commit) string {
	if !n.ready || n.data.headErr != nil {
		return ""
	}
	if short := n.data.checkout.DetachedID; short != "" {
		if n.data.detachedID != "" {
			return n.data.detachedID
		}
		for _, c := range commits {
			if strings.HasPrefix(c.ID, short) {
				return c.ID
			}
		}
		return ""
	}
	for _, ref := range n.data.refs.Local {
		if ref.Name == n.data.checkout.Branch {
			return ref.ID
		}
	}
	return ""
}

func (w *workspace) locateHead(h *historyPage) {
	n := &w.nav
	if !n.ready {
		w.messages.Show(w.tr("正在读取当前分支，请稍后重试"), "", ui.ToastInfo)
		return
	}
	id := n.headID(h.commits)
	if id == "" {
		w.messages.Show(w.tr("无法获取 HEAD 提交，请刷新仓库"), "", ui.ToastInfo)
		return
	}
	h.locate(id, w)
	branch := n.data.checkout.Branch
	if branch == "" {
		return
	}
	if !strings.Contains(strings.ToLower(branch), strings.ToLower(strings.TrimSpace(n.query))) {
		n.query = ""
		n.filter()
	}
	g := &n.groups[localGroup]
	g.collapsed = false
	for i, row := range g.rows {
		if row.Name == branch {
			g.scroll = scrollPosition{}
			g.list.ScrollTo(i, ui.ListCenter)
			if h.paging.target == id {
				h.paging.reference = g.title + branch
			} else if h.selected().ID == id {
				n.browsing = g.title + branch
			}
			break
		}
	}
}

func (w *workspace) sidebar(h *historyPage, width float32) {
	n := &w.nav
	ui.Row().PadX(8).PadY(10).Items(ui.Center).Gap(2).Children(func() {
		placeholder := w.tr("搜索引用")
		if width < 208 {
			placeholder = w.tr("搜索")
		}
		field := ui.TextField(&n.query, w.tr("筛选引用"), placeholder).Width(0).Grow(1).Height(31).Tooltip(w.tr("搜索分支、标签、贮藏、工作树和子模块"))
		if width >= 184 {
			field.Icon(searchIcon)
		}
		expand := n.canExpand()
		label, icon := "全部折叠引用", collapseAllIcon
		if expand {
			label, icon = "全部展开引用", expandAllIcon
		}
		if tool(w.tr(label), icon, true).Size(25, 27).Disabled(!n.ready).Clicked() {
			n.setCollapsed(!expand)
		}
		if tool(w.tr("定位当前分支"), locateIcon, true).Size(25, 27).Disabled(!n.ready || n.data.headErr != nil).Clicked() {
			w.locateHead(h)
		}
	})
	if !n.ready {
		ui.Text(w.tr("正在读取引用…")).Pad(12).Muted()
		return
	}
	if n.data.refsErr != nil {
		ui.Text(w.tr("引用读取失败")).Pad(12).Muted()
		return
	}
	if n.query != n.filtered {
		n.message = ""
		n.filter()
		ui.CurrentFrame().RequestRelayout()
	}
	if n.message != "" {
		ui.Wrap(w.tr(n.message)).PadX(10).PadY(6).FontSize(scaled(12)).Color(paintColors().amber)
	}
	// Allow the group stack to scroll when six headers and a usable row
	// per open list no longer fit. Each list keeps its own virtual scroll.
	stack := w.scrollbars(ui.Scroll(), w.tr("筛选引用")).Height(0).Grow(1)
	n.groupScroll.track(stack, w.activation)
	minimum, _ := n.groupHeights(0)
	stack.Children(func() {
		ui.Column().Height(0).Grow(1).MinHeight(minimum).Children(func() {
			w.sidebarGroups(h, width, 0)
		})
	})
}

func (n *navigation) groupHeights(start int) (minimum, content float32) {
	for i := start; i < len(n.groups); i++ {
		g := &n.groups[i]
		minimum += headerHeight
		if g.collapsed || len(g.rows) == 0 {
			continue
		}
		minimum += 40 // One row plus room for a horizontal scrollbar.
		if i+1 < len(n.groups) {
			minimum += handleWidth
		}
		content += float32(len(g.rows)-1) * 29
		if g.split.manual {
			content = max(content, g.split.state.Pos)
		}
	}
	return minimum, content
}

func (w *workspace) sidebarGroups(h *historyPage, width float32, start int) {
	n := &w.nav
	for i := start; i < len(n.groups); i++ {
		g := &n.groups[i]
		ui.Key(g.title)
		arrow := downIcon
		if g.collapsed {
			arrow = nextIcon
		}
		header := ui.Button(w.tr(g.title)).Ghost().Height(headerHeight).FillWidth().PadX(10).Gap(6).Items(ui.Center)
		if i == stashGroup {
			header.Tooltip(w.tr("贮藏 (Stashes)"))
		} else if i == worktreeGroup {
			header.Tooltip("Worktrees")
		} else if i == moduleGroup {
			header.Tooltip("Submodules")
		}
		if header.Children(func() {
			uiIcon(arrow, 13, paintColors().subtle)
			uiIcon(g.icon, 15, paintColors().secondary)
			ui.Text(w.tr(g.title)).Bold().FontSize(scaled(13)).Ellipsis()
			ui.Spacer()
			if g.readErr != nil {
				ui.Text(w.tr("读取失败")).FontSize(scaled(12)).Color(paintColors().amber).OverflowTooltip(w.errorText(g.readErr))
			} else {
				ui.Text(strconv.Itoa(len(g.matching))).FontSize(scaled(12)).Muted()
			}
		}).Clicked() {
			g.collapsed = !g.collapsed
			ui.CurrentFrame().RequestRelayout()
		}
		if g.collapsed || len(g.matching) == 0 {
			continue
		}
		// The splitter owns just the list and the remaining groups. Headers
		// and the filter must not count towards the space it can distribute.
		ui.Key(g.title + "分区")
		ui.Column().Height(0).Grow(1).Children(func() {
			box := w.refList(h, width, i)
			if i+1 == len(n.groups) {
				return
			}
			minimum, content := n.groupHeights(i + 1)
			g.split.divider(box, w.tr("调整")+w.tr(g.title)+w.tr("高度"), 29, minimum)
			rest := ui.Column().Height(0).Grow(1).MinHeight(minimum)
			if !g.split.manual {
				rest.MaxHeight(minimum + content)
			}
			rest.Children(func() { w.sidebarGroups(h, width, i+1) })
		})
		return
	}
}

func (h *historyPage) switchBranch(ref history.Reference, remote bool) {
	h.action.start("Switch", h.repo, ref.ID)
	h.action.draft.Name = ref.Name
	if remote {
		h.action.draft.Upstream = ref.Name
		_, h.action.draft.Name, _ = strings.Cut(ref.Name, "/")
	}
}

func (w *workspace) locateRef(h *historyPage, group *refGroup, ref history.Reference) {
	if _, ok := h.positions[ref.ID]; ok {
		h.locate(ref.ID, w)
		w.nav.browsing = group.title + ref.Name
	} else if h.paging.more {
		h.locate(ref.ID, w)
		h.paging.reference = group.title + ref.Name
	} else {
		w.nav.message = "目标超出已加载范围"
	}
}

func (w *workspace) refList(h *historyPage, width float32, i int) ui.Box {
	n := &w.nav
	g := &n.groups[i]
	selectedID := h.selected().ID
	ui.Key(g.title + "列表")
	if g.width == 0 {
		for _, ref := range g.rows {
			padding := float32(56)
			if ref.nested {
				padding += 16
			}
			if ref.count > 0 || i == localGroup && ref.Name == n.data.checkout.Branch {
				padding += 44
			}
			g.width = max(g.width, ui.CurrentFrame().Surface.TextWidth(ref.label, scaled(13))+padding)
		}
	}
	box := ui.List(&g.list, len(g.rows), func(row ui.ListRow) {
		ref := g.rows[row.Index]
		c := paintColors()
		row.Element.Height(29).Items(ui.Center).PadX(6)
		if entry, ok := g.related[ref.ID]; ok {
			w.relatedRow(row, g, entry)
			return
		}
		if ref.count > 0 {
			ui.Row().Width(0).Grow(1).Height(25).PadX(8).Gap(7).Radius(7).Items(ui.Center).Children(func() {
				arrow := nextIcon
				if g.expanded[ref.Name] {
					arrow = downIcon
				}
				uiIcon(arrow, 13, c.subtle)
				ui.Row().Size(15, 13).Shrink(0).Draw(folder)
				ui.Text(ref.label).FontSize(scaled(13)).Width(0).Grow(1).Ellipsis()
				ui.Text(strconv.Itoa(ref.count)).FontSize(scaled(11)).Muted()
			})
			if row.Element.Clicked() {
				ui.After(func() {
					g.expanded[ref.Name] = !g.expanded[ref.Name]
					g.rebuild(true)
					g.resized = true
				})
			}
			return
		}
		if i == stashGroup {
			w.stashRow(h, row, ref, g)
			return
		}
		selected := ref.ID == selectedID && n.browsing == g.title+ref.Name && (h.comparison == nil || !h.comparison.stash)
		active := i == localGroup && ref.Name == n.data.checkout.Branch
		draft := h.action.draft
		switching := h.action.background && draft.Kind == "Switch" &&
			(i == localGroup && draft.Upstream == "" && draft.Name == ref.Name || i == remoteGroup && draft.Upstream == ref.Name)
		padLeft := float32(8)
		if ref.nested {
			padLeft = 22
		}
		pill := ui.Row().Width(0).Grow(1).Height(25).Radius(7).PadLeft(padLeft).PadRight(6).Gap(7).Items(ui.Center)
		if selected {
			pill.Background(c.selectedBG).Border(1, c.blue.WithAlpha(0.38))
		} else if active {
			pill.Background(c.blue.WithAlpha(0.08)).Border(1, c.blue.WithAlpha(0.24))
		}
		locate := func() { w.locateRef(h, g, ref.Reference) }
		pill.Children(func() {
			if switching {
				ui.Spinner().Size(13, 13).Shrink(0)
			} else if active {
				ui.Text("✓").Width(12).Bold().Color(c.blue)
			} else {
				icon := g.icon
				if i == remoteGroup {
					icon = branchIcon
				}
				uiIcon(icon, 13, c.subtle)
			}
			name := ui.Text(ref.label).Width(0).Grow(1).FontSize(scaled(13)).Ellipsis().Color(c.secondary).OverflowTooltip(ref.Name)
			if active {
				name.Color(c.ink).Bold()
				ui.Row().Height(16).PadX(5).Radius(8).Center().Shrink(0).Background(c.blue.WithAlpha(0.18)).Children(func() {
					ui.Text("HEAD").Mono().Color(c.blue).FontSize(scaled(9.5)).Bold()
				})
			} else if switching {
				name.Color(c.blue)
				ui.Text(w.tr("正在切换…")).FontSize(scaled(11)).Color(c.blue).Shrink(0)
			} else if selected {
				name.Color(c.ink)
			}
		})
		ui.ContextMenu(row.Element, func(menu *ui.MenuItems) {
			if i == localGroup || i == remoteGroup {
				if menu.Item(w.tr("切换分支")).Icon(branchIcon).Disabled(active || w.writing).Clicked() {
					h.switchBranch(ref.Reference, i == remoteGroup)
				}
			}
			if menu.Item(w.tr("定位提交")).Icon(locateIcon).Clicked() {
				locate()
			}
			h.compareMenu(w, menu, ref.ID, ref.Name)
			if menu.Item(w.tr("查看提交详情")).Icon(rightIcon).Clicked() {
				w.hideDetail = false
				locate()
			}
			menu.Separator()
			if menu.Item(w.tr("复制引用名")).Icon(copyIcon).Clicked() {
				w.copyText(ref.Name)
			}
			w.copyIDs(menu, ref.ID)
		})
		if row.Element.DoubleClicked() && !active && !w.writing && (i == localGroup || i == remoteGroup) {
			h.switchBranch(ref.Reference, i == remoteGroup)
			h.action.direct(w)
		} else if row.Element.Clicked() || row.Selected() && g.list.Changed() {
			locate()
		}
	}).Label(w.tr(g.title) + w.tr("列表")).Height(0).Grow(1).MaxHeight(float32(len(g.rows) * 29))
	w.scrollbars(box, w.tr(g.title)).Sideways().MinContentWidth(g.width)
	if g.width > width {
		box.PadBottom(10).MaxHeight(float32(len(g.rows)*29 + 10))
	}
	g.scroll.track(box, w.activation)
	if i == remoteGroup {
		box.Grow(2)
	}
	if g.resized {
		g.resized = false
		ui.CurrentFrame().RequestRelayout()
	}
	return box
}

func (w *workspace) relatedRow(row ui.ListRow, g *refGroup, entry history.RelatedRepo) {
	c := paintColors()
	row.Element.Tooltip(entry.Path)
	pill := ui.Row().Width(0).Grow(1).Height(25).PadX(8).Gap(7).Radius(7).Items(ui.Center)
	if entry.Current {
		pill.Background(c.blue.WithAlpha(0.08)).Border(1, c.blue.WithAlpha(0.24))
	}
	pill.Children(func() {
		if entry.Current {
			ui.Text("✓").Width(12).Bold().Color(c.blue)
		} else {
			uiIcon(g.icon, 13, c.subtle)
		}
		name := ui.Text(entry.Label).FontSize(scaled(13)).Width(0).Grow(1).Ellipsis().Color(c.secondary)
		if entry.Current {
			name.Color(c.ink).Bold()
		} else if !entry.Available {
			name.Muted()
			ui.Text(w.tr("未检出")).FontSize(scaled(11)).Muted().Shrink(0)
		}
	})
	ui.ContextMenu(row.Element, func(menu *ui.MenuItems) {
		if menu.Item(w.tr("复制仓库路径")).Icon(copyIcon).Clicked() {
			w.copyText(entry.Path)
		}
	})
	if entry.Available && !entry.Current && !w.writing && row.Element.Clicked() {
		w.nav.openActivation = w.activation
		w.nav.opening = ui.NewEffect[string, request](func(ctx context.Context) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			return entry.Path, entry.CheckOpen(ctx)
		})
		ui.CurrentFrame().RequestRelayout()
	}
}

func (w *workspace) stashRow(h *historyPage, row ui.ListRow, ref refRow, g *refGroup) {
	c := paintColors()
	pill := ui.Row().Width(0).Grow(1).Height(25).Radius(7).PadX(8).Gap(7).Items(ui.Center)
	if cmp := h.comparison; cmp != nil && cmp.stash && cmp.name == ref.Name && cmp.target == ref.ID {
		pill.Background(c.selectedBG).Border(1, c.blue.WithAlpha(0.35))
	}
	pill.Children(func() {
		uiIcon(g.icon, 13, c.subtle)
		ui.Text(ref.Name).FontSize(scaled(13)).Color(c.secondary).Ellipsis().OverflowTooltip(ref.Name)
	})
	preview := func() {
		w.commit.active = false
		h.paging.stopJump()
		h.search.awaitFirst = false
		h.closeDiff()
		// An empty base uses the commit reader's first-parent comparison.
		h.comparison = &comparison{stash: true, target: ref.ID, name: ref.Name, selection: h.selected().ID}
		w.hideDetail = false
		w.nav.message = ""
		ui.CurrentFrame().RequestRelayout()
	}
	ui.ContextMenu(row.Element, func(menu *ui.MenuItems) {
		if menu.Item(w.tr("查看贮藏详情")).Icon(rightIcon).Clicked() {
			preview()
		}
		w.copyIDs(menu, ref.ID)
	})
	if row.Element.Clicked() || row.Selected() && g.list.Changed() {
		preview()
	}
}
