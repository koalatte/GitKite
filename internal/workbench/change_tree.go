package workbench

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type changeNode struct {
	name              string
	sortName          string
	key, depth, count int
	file              *history.Change
	children          []*changeNode
	collapsed         bool
	changes           map[string]int
}

type changeTree struct {
	flat         bool
	descending   bool
	leaves       []*changeNode
	scroll       scrollPosition
	width        float32
	scale        int
	root         changeNode
	visible      []*changeNode
	selected     *changeNode
	state        ui.TreeState
	folders      []*changeNode
	hasCollapsed bool
}

func (n *changeNode) countFile(status string) {
	n.count++
	if status == "" {
		return
	}
	if n.changes == nil {
		n.changes = make(map[string]int)
	}
	n.changes[status]++
}

func newChangeTree(files []history.Change) *changeTree {
	return buildFileTree(files, false)
}

func buildFileTree(files []history.Change, collapsed bool) *changeTree {
	t := &changeTree{}
	// Git paths always use '/', including on Windows. Index only directories
	// so a file replaced by a directory can appear beside its replacement.
	dirs := map[string]*changeNode{"": &t.root}
	for i := range files {
		file := &files[i]
		status := ""
		if file.ObjectID == "" {
			status = changeStatus(*file)
		}
		parent := &t.root
		parent.countFile(status)
		start, depth := 0, 0
		for pos, ch := range file.Path {
			if ch != '/' {
				continue
			}
			prefix := file.Path[:pos]
			dir := dirs[prefix]
			if dir == nil {
				dir = &changeNode{name: file.Path[start:pos], key: len(files) + len(dirs), depth: depth}
				dirs[prefix] = dir
				parent.children = append(parent.children, dir)
			}
			dir.countFile(status)
			parent, start = dir, pos+1
			depth++
		}
		leaf := &changeNode{name: file.Path[start:], sortName: strings.ToLower(file.Path[start:]), key: i, depth: depth, file: file}
		t.leaves = append(t.leaves, leaf)
		parent.children = append(parent.children, leaf)
	}
	t.compactFolders(&t.root, 0)
	t.sort(false)
	t.setCollapsed(collapsed)
	t.state.RowHeight = 28
	t.state.Indent = 14
	t.state.DisplayDepth = func(depth int) int { return min(depth, 7) }
	t.state.Key = func(i int) int { return t.visible[i].key }
	t.state.Label = func(i int) string { return t.visible[i].name }
	t.state.Node = func(i int) ui.TreeNode {
		n := t.visible[i]
		depth := n.depth
		if t.flat {
			depth = 0
		}
		return ui.TreeNode{Depth: depth, Branch: n.file == nil, Expanded: n.file == nil && !n.collapsed, Selected: t.selected == n}
	}
	return t
}

// Keep the nodes (and their selection and collapse state) when changing order.
func (t *changeTree) sort(descending bool) {
	t.descending = descending
	compare := func(a, b *changeNode) int {
		if a.file == nil && b.file != nil {
			return -1
		}
		if b.file == nil && a.file != nil {
			return 1
		}
		order := strings.Compare(a.sortName, b.sortName)
		if order == 0 {
			order = strings.Compare(a.name, b.name)
		}
		if order == 0 && a.file != nil {
			order = strings.Compare(a.file.Path, b.file.Path)
		}
		if descending {
			return -order
		}
		return order
	}
	var sortFolders func(*changeNode)
	sortFolders = func(parent *changeNode) {
		slices.SortFunc(parent.children, compare)
		for _, child := range parent.children {
			if child.file == nil {
				sortFolders(child)
			}
		}
	}
	sortFolders(&t.root)
	slices.SortFunc(t.leaves, compare)
}

// Flatten only chains without sibling files. Keep each file's original Git path.
func (t *changeTree) compactFolders(parent *changeNode, depth int) {
	for _, node := range parent.children {
		node.depth = depth
		if node.file != nil {
			continue
		}
		parts := []string{node.name}
		for len(node.children) == 1 && node.children[0].file == nil {
			child := node.children[0]
			parts = append(parts, child.name)
			node.children = child.children
		}
		node.name = strings.Join(parts, "/")
		node.sortName = strings.ToLower(node.name)
		t.folders = append(t.folders, node)
		t.compactFolders(node, depth+1)
	}
}

func (t *changeTree) setCollapsed(collapsed bool) {
	for _, dir := range t.folders {
		dir.collapsed = collapsed
	}
	t.scroll = scrollPosition{}
	t.rebuild()
}

func (t *changeTree) rebuild() {
	t.visible = t.visible[:0]
	t.width = 0
	if t.flat {
		t.visible = append(t.visible, t.leaves...)
	} else {
		t.hasCollapsed = false
		t.flatten(&t.root)
	}
}

func (t *changeTree) flatten(parent *changeNode) {
	for _, n := range parent.children {
		t.visible = append(t.visible, n)
		if n.collapsed {
			t.hasCollapsed = true
		} else if n.file == nil {
			t.flatten(n)
		}
	}
}

func (t *changeTree) view(w *workspace, open func(history.Change)) {
	t.state.SelectedColor = paintColors().selectedBG
	t.state.RowHeight = w.prefs.rowHeight()
	if t.scale != w.prefs.Scale {
		t.scale, t.width = w.prefs.Scale, 0
	}
	if t.flat != w.flatFiles || t.descending != w.filesDescending {
		if t.descending != w.filesDescending {
			t.sort(w.filesDescending)
		}
		t.flat = w.flatFiles
		t.rebuild()
		t.scroll = scrollPosition{}
		if i := slices.Index(t.visible, t.selected); i >= 0 {
			t.scroll.y = float32(max(0, i-1)) * t.state.RowHeight
		}
	}
	if t.width == 0 {
		for _, node := range t.visible {
			padding := float32(86 + 14*min(node.depth, 7))
			if node.file != nil {
				padding += 49 + changeIconSize
			} else {
				for _, count := range node.changes {
					padding += 23 + ui.CurrentFrame().Surface.TextWidth(strconv.Itoa(count), scaled(12))
				}
			}
			if t.flat {
				dir, _ := path.Split(node.file.Path)
				padding = 97 + changeIconSize + min(88, ui.CurrentFrame().Surface.TextWidth(dir, scaled(12)))
			}
			if file := node.file; file != nil && file.ObjectID == "" && !file.Binary {
				padding += diffBarWidth + 5
			}
			t.width = max(t.width, padding+ui.CurrentFrame().Surface.TextWidth(node.name, scaled(13)))
		}
	}
	area := ui.Tree(&t.state, len(t.visible), t.state.Label, func(i int) {
		n := t.visible[i]
		if n.file != nil {
			pad := float32(24)
			if t.flat {
				pad = 10
			}
			row := ui.Row().Hit(ui.ID(), w.tr("文件 ")+n.file.Path).FillHeight().PadLeft(pad).Gap(5).Items(ui.Center).Grow(1)
			row.Children(func() { w.fileRow(*n.file, t.flat, row) })
			choose := func() { t.selected = n; open(*n.file) }
			if row.Clicked() {
				choose()
			}
			ui.ContextMenu(row, func(m *ui.MenuItems) {
				label := w.tr("查看文件差异")
				if n.file.ObjectID != "" {
					label = w.tr("查看文件内容")
				}
				if m.Item(label).Icon(rightIcon).Clicked() {
					choose()
				}
				m.Separator()
				if m.Item(w.tr("复制相对路径")).Icon(copyIcon).Clicked() {
					w.copyText(n.file.Path)
				}
				if m.Item(w.tr("复制文件名")).Clicked() {
					w.copyText(n.name)
				}
				if n.file.OldPath != "" && m.Item(w.tr("复制原路径")).Clicked() {
					w.copyText(n.file.OldPath)
				}
			})
			return
		}
		ui.Row().Size(16, 14).Shrink(0).Draw(folder)
		name := ui.Text(n.name).FontSize(scaled(13)).Ellipsis().OverflowTooltip(n.name)
		if len(n.changes) == 0 {
			name.Color(paintColors().subtle)
		}
		for _, key := range fileStatusOrder {
			if count := n.changes[key]; count > 0 {
				fileStat(key, strconv.Itoa(count))
			}
		}
		ui.Spacer()
		ui.Text(strconv.Itoa(n.count)).FontSize(scaled(11)).Color(paintColors().subtle).Shrink(0)
	}).Label(w.tr("变更文件")).Grow(1).PadRight(10).PadBottom(10)
	w.scrollbars(area, w.tr("变更文件")).Sideways().MinContentWidth(t.width)
	t.scroll.track(area, w.activation)
	i, ok := t.state.Toggled()
	if !ok {
		i, ok = t.state.Chosen()
	}
	if !ok {
		return
	}
	n := t.visible[i]
	if n.file != nil {
		t.selected = n
		open(*n.file)
		ui.CurrentFrame().RequestRelayout()
		return
	}
	// The current paint still uses the previous row indices.
	ui.After(func() {
		n.collapsed = !n.collapsed
		t.rebuild()
	})
}
