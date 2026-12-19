package workbench

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type navigationData struct {
	detachedID       string
	checkout         history.Checkout
	refs             history.References
	headErr, refsErr error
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
	return data, nil
}

type refRow struct {
	history.Reference
	label  string
	count  int
	nested bool
}

type refGroup struct {
	scroll         scrollPosition
	width          float32
	rows           []refRow
	expanded       map[string]bool
	resized        bool
	title          string
	refs, matching []history.Reference
	list           ui.ListState
	split          heightSplit
	collapsed      bool
}

type navigation struct {
	data               navigationData
	ready              bool
	groups             [3]refGroup
	query, filtered    string
	hidden, narrowOpen bool
	browsing, message  string
}

func (n *navigation) setData(data navigationData) {
	n.data, n.ready = data, true
	n.groups = [3]refGroup{
		{title: "本地分支", refs: data.refs.Local},
		{title: "远端分支", refs: data.refs.Remote},
		{title: "标签", refs: data.refs.Tags},
	}
	for i := range n.groups {
		group := &n.groups[i]
		group.list.Label = func(j int) string { return group.rows[j].Name }
	}
	n.filter()
}

func (n *navigation) filter() {
	n.filtered = n.query
	query := strings.ToLower(strings.TrimSpace(n.query))
	for i := range n.groups {
		group := &n.groups[i]
		group.matching = group.matching[:0]
		for _, ref := range group.refs {
			if query == "" || strings.Contains(strings.ToLower(ref.Name), query) {
				group.matching = append(group.matching, ref)
			}
		}
		group.rebuild(i == 1 && query == "")
		group.scroll = scrollPosition{}
		group.list.Select(-1)
		group.list.ScrollTo(0, ui.ListStart)
		if query != "" && len(group.matching) > 0 {
			group.collapsed = false
		}
	}
}

// Keep the Git sort order within each directory. Search always shows full names.
func (g *refGroup) rebuild(grouped bool) {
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

func (n *navigation) headLabel() string {
	switch {
	case n.data.headErr != nil:
		return "分支信息读取失败"
	case n.data.checkout.DetachedID != "":
		return "分离 HEAD  " + n.data.checkout.DetachedID
	case n.ready:
		return "当前分支  " + n.data.checkout.Branch
	default:
		return "读取分支…"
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

func (w *workspace) sidebar(h *historyPage, width float32) {
	n := &w.nav
	ui.Row().Pad(10).Children(func() {
		ui.TextField(&n.query, "筛选引用", "搜索分支或标签").Icon(searchIcon).FillWidth().Height(31)
	})
	if !n.ready {
		ui.Text("正在读取引用…").Pad(12).Muted()
		return
	}
	if n.data.refsErr != nil {
		ui.Text("引用读取失败").Pad(12).Muted()
		return
	}
	if n.query != n.filtered {
		n.message = ""
		n.filter()
		ui.CurrentFrame().RequestRelayout()
	}
	if n.message != "" {
		ui.Wrap(n.message).PadX(10).PadY(6).FontSize(12).Color(amber)
	}
	w.sidebarGroups(h, width, 0)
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
		if ui.Button(g.title).Ghost().Height(32).FillWidth().PadX(10).Gap(6).Items(ui.Center).Children(func() {
			ui.Icon(arrow).Size(13, 13).Color(subtle)
			ui.Icon([]gfx.Icon{branchIcon, remoteIcon, tagIcon}[i]).Size(15, 15).Color(secondary)
			ui.Text(g.title).Bold().FontSize(13)
			ui.Spacer()
			ui.Text(strconv.Itoa(len(g.matching))).FontSize(12).Muted()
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
			minimum := float32(0)
			content := float32(0)
			for j := i + 1; j < len(n.groups); j++ {
				next := &n.groups[j]
				minimum += headerHeight
				if !next.collapsed && len(next.rows) > 0 {
					minimum += 40 + handleWidth
					content += float32(len(next.rows)-1) * 29
					if next.split.manual {
						content = max(content, next.split.state.Pos)
					}
				}
			}
			g.split.divider(box, "调整"+g.title+"高度", 29, minimum)
			rest := ui.Column().Height(0).Grow(1).MinHeight(minimum)
			if !g.split.manual {
				rest.MaxHeight(minimum + content)
			}
			rest.Children(func() { w.sidebarGroups(h, width, i+1) })
		})
		return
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
			if ref.count > 0 || i == 0 && ref.Name == n.data.checkout.Branch {
				padding += 44
			}
			g.width = max(g.width, ui.CurrentFrame().Surface.TextWidth(ref.label, 13)+padding)
		}
	}
	box := ui.List(&g.list, len(g.rows), func(row ui.ListRow) {
		ref := g.rows[row.Index]
		row.Element.Height(29).Items(ui.Center).PadX(14).Gap(7)
		if ref.count > 0 {
			arrow := nextIcon
			if g.expanded[ref.Name] {
				arrow = downIcon
			}
			ui.Icon(arrow).Size(13, 13).Color(subtle)
			ui.Row().Size(15, 13).Shrink(0).Draw(folder)
			ui.Text(ref.label).FontSize(13).Width(0).Grow(1).Ellipsis()
			ui.Text(strconv.Itoa(ref.count)).FontSize(11).Muted()
			if row.Element.Clicked() {
				ui.After(func() {
					g.expanded[ref.Name] = !g.expanded[ref.Name]
					g.rebuild(true)
					g.resized = true
				})
			}
			return
		}
		if ref.nested {
			row.Element.PadLeft(30)
		}
		if ref.ID == selectedID && n.browsing == g.title+ref.Name {
			row.Element.Background(selectedBG)
		}
		active := i == 0 && ref.Name == n.data.checkout.Branch
		if active {
			ui.Text("✓").Width(12).Color(mint)
		} else {
			ui.Icon([]gfx.Icon{branchIcon, branchIcon, tagIcon}[i]).Size(13, 13).Color(subtle)
		}
		name := ui.Text(ref.label).Width(0).Grow(1).FontSize(13).Ellipsis().Color(secondary).OverflowTooltip(ref.Name)
		locate := func() {
			if _, ok := h.positions[ref.ID]; ok {
				h.locate(ref.ID, w)
				n.browsing = g.title + ref.Name
			} else if h.paging.more {
				h.locate(ref.ID, w)
				h.paging.reference = g.title + ref.Name
			} else {
				n.message = "目标超出已加载范围"
			}
		}
		ui.ContextMenu(row.Element, func(menu *ui.MenuItems) {
			if menu.Item("定位提交").Icon(locateIcon).Clicked() {
				locate()
			}
			h.compareMenu(w, menu, ref.ID, ref.Name)
			if menu.Item("查看提交详情").Icon(rightIcon).Clicked() {
				w.hideDetail = false
				locate()
			}
			menu.Separator()
			if menu.Item("复制引用名").Icon(copyIcon).Clicked() {
				w.copyText(ref.Name)
			}
			w.copyIDs(menu, ref.ID)
		})
		if active {
			name.Color(mint)
			ui.Text("HEAD").Color(mint).FontSize(10).Bold()
		}
		if row.Element.Clicked() || row.Selected() && g.list.Changed() {
			locate()
		}
	}).Label(g.title + "列表").Height(0).Grow(1).MaxHeight(float32(len(g.rows) * 29))
	scrollbars(box, g.title).Sideways().MinContentWidth(g.width)
	if g.width > width {
		box.PadBottom(10).MaxHeight(float32(len(g.rows)*29 + 10))
	}
	g.scroll.track(box, w.activation)
	if i == 1 {
		box.Grow(2)
	}
	if g.resized {
		g.resized = false
		ui.CurrentFrame().RequestRelayout()
	}
	return box
}
