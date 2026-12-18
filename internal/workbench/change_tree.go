package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type changeNode struct {
	name              string
	key, depth, count int
	file              *history.Change
	children          []*changeNode
	collapsed         bool
}

type changeTree struct {
	root     changeNode
	visible  []*changeNode
	selected *changeNode
	state    ui.TreeState
}

func newChangeTree(files []history.Change) *changeTree {
	t := &changeTree{}
	// Git paths always use '/', including on Windows. Index only directories
	// so a file replaced by a directory can appear beside its replacement.
	dirs := map[string]*changeNode{"": &t.root}
	for i := range files {
		file := &files[i]
		parent := &t.root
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
			dir.count++
			parent, start = dir, pos+1
			depth++
		}
		leaf := &changeNode{name: file.Path[start:], key: i, depth: depth, file: file}
		parent.children = append(parent.children, leaf)
	}
	for _, dir := range dirs {
		slices.SortFunc(dir.children, func(a, b *changeNode) int {
			if a.file == nil && b.file != nil {
				return -1
			}
			if b.file == nil && a.file != nil {
				return 1
			}
			return strings.Compare(a.name, b.name)
		})
	}
	compactFolders(&t.root, 0)
	t.flatten(&t.root)
	t.state.RowHeight = 28
	t.state.Indent = 14
	t.state.DisplayDepth = func(depth int) int { return min(depth, 7) }
	t.state.Key = func(i int) int { return t.visible[i].key }
	t.state.Label = func(i int) string { return t.visible[i].name }
	t.state.SelectedColor = selectedBG
	t.state.Node = func(i int) ui.TreeNode {
		n := t.visible[i]
		return ui.TreeNode{Depth: n.depth, Branch: n.file == nil, Expanded: n.file == nil && !n.collapsed, Selected: t.selected == n}
	}
	return t
}

// Flatten only chains without sibling files. Keep each file's original Git path.
func compactFolders(parent *changeNode, depth int) {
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
		compactFolders(node, depth+1)
	}
}

func (t *changeTree) flatten(parent *changeNode) {
	for _, n := range parent.children {
		t.visible = append(t.visible, n)
		if !n.collapsed && n.file == nil {
			t.flatten(n)
		}
	}
}

func (t *changeTree) view(open func(history.Change)) {
	ui.Tree(&t.state, len(t.visible), t.state.Label, func(i int) {
		n := t.visible[i]
		if n.file != nil {
			ui.Row().PadLeft(24).Gap(5).Items(ui.Center).Grow(1).Children(func() { fileRow(*n.file) })
			return
		}
		ui.Row().Size(16, 14).Shrink(0).Draw(folder)
		ui.Text(n.name).FontSize(13).Width(0).Grow(1).Ellipsis()
		ui.Text(strconv.Itoa(n.count)).FontSize(12).Muted().Shrink(0)
	}).Label("变更文件").Grow(1)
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
		t.visible = t.visible[:0]
		t.flatten(&t.root)
	})
}
