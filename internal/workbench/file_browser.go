package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

// Capture the immutable change set so a later selection cannot affect this read.
func snapshotLoader(repo string, changes []history.Change) *ui.EffectState[*changeTree, detailRequest] {
	return ui.NewEffectKeyed(func(ctx context.Context, key detailRequest) (*changeTree, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		files, err := history.Snapshot(ctx, repo, key.id, changes)
		if err != nil {
			return nil, err
		}
		return buildFileTree(files, true), nil
	})
}

func (p *detailPanel) fileBrowser(w *workspace, h *historyPage) {
	c := paintColors()
	ui.Row().Height(headerHeight).Shrink(0).Items(ui.Center).PadX(14).Gap(8).Children(func() {
		title := fmt.Sprintf(w.tr("更改了 %d 个文件"), len(p.data.Files))
		if len(p.data.Files) == 0 {
			title = w.tr("没有文件变更")
		}
		ui.Text(title).FontSize(scaled(12.5)).Color(c.ink).Bold().Ellipsis()
		counts(p.data.Added, p.data.Deleted)
		ui.Spacer()
		if tool(w.tr("搜索变更文件"), searchIcon, true).Size(24, 24).Tooltip(w.tr("搜索文件路径和内容  Ctrl+Shift+F")).Clicked() {
			p.search.toggle()
		}
	})
	if len(p.files.root.changes) > 0 {
		p.fileStats(w)
	}
	p.fileControls(w)
	ui.Row().FillWidth().Height(1).Background(c.rule.WithAlpha(0.55))
	source := p.files
	if w.allFiles {
		source = p.snapshotTree(w)
		if source == nil {
			return
		}
	}
	tree := p.searchedFiles(w, source, w.allFiles)
	if tree == nil || len(tree.leaves) == 0 {
		return
	}
	tree.view(w, func(file history.Change) {
		if tree != source {
			source.selectPath(file.Path)
		}
		if w.allFiles && file.ObjectID == "" {
			p.files.selectPath(file.Path)
		} else if !w.allFiles && p.allTree != nil {
			p.allTree.selectPath(file.Path)
		}
		h.openDiff(p.key.id, file)
	})
}

func (p *detailPanel) snapshotTree(w *workspace) *changeTree {
	if p.allTree == nil && p.snapshotErr == nil {
		ui.Effect(p.snapshot, p.key)
		if tree, err, ok := p.snapshot.Take(); ok {
			p.allTree, p.snapshotErr = tree, err
			if tree != nil && p.files.selected != nil {
				tree.selectPath(p.files.selected.file.Path)
			}
		}
	}
	switch {
	case p.snapshotErr != nil:
		ui.Row().Pad(10).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(w.tr("读取全部文件失败")).Muted().OverflowTooltip(w.errorText(p.snapshotErr))
			if ui.Button(w.tr("重试")).Outline().Clicked() {
				p.snapshotErr = nil
				p.key.attempt++
				ui.CurrentFrame().RequestRelayout()
			}
		})
	case p.allTree == nil:
		ui.Text(w.tr("正在读取全部文件…")).Pad(12).Muted()
	case len(p.allTree.leaves) == 0:
		ui.Text(w.tr("该提交没有文件")).Pad(12).Muted()
	default:
		return p.allTree
	}
	return nil
}

var fileStatusOrder = []string{"M", "A", "D", "R", "C"}

func fileStat(key, label string) {
	status := fileIcons[key]
	ui.Row().Height(18).Shrink(0).Gap(3).Items(ui.Center).Children(func() {
		uiIcon(status.icon, changeIconSize, status.color()).Shrink(0)
		ui.Text(label).FontSize(scaled(12)).Color(paintColors().secondary)
	})
}

func (p *detailPanel) fileStats(w *workspace) {
	ui.Flow().FillWidth().Shrink(0).PadX(12).PadY(5).Gap(10).LineGap(3).Items(ui.Center).Children(func() {
		for _, key := range fileStatusOrder {
			n := p.files.root.changes[key]
			if n == 0 {
				continue
			}
			fileStat(key, fmt.Sprintf("%d %s", n, w.tr(fileIcons[key].label)))
		}
	})
}

func fileOrderIcon(descending bool) gfx.Icon {
	a, z := float32(2), float32(14)
	if descending {
		a, z = z, a
	}
	return glyph(
		gfx.MoveTo(6, 3), gfx.LineTo(6, 21), gfx.MoveTo(2, 17), gfx.LineTo(6, 21), gfx.LineTo(10, 17),
		gfx.MoveTo(13, a+8), gfx.LineTo(16.5, a), gfx.LineTo(20, a+8), gfx.MoveTo(14, a+5.5), gfx.LineTo(19, a+5.5),
		gfx.MoveTo(13, z), gfx.LineTo(20, z), gfx.LineTo(13, z+8), gfx.LineTo(20, z+8),
	)
}

var ascendingIcon, descendingIcon = fileOrderIcon(false), fileOrderIcon(true)

func (p *detailPanel) folderControl(w *workspace) {
	tree := p.files
	if w.allFiles {
		tree = p.allTree
	}
	if strings.TrimSpace(p.search.query) != "" {
		if p.search.key.id != p.key.id || !p.search.ready || p.search.key.all != w.allFiles {
			return
		}
		tree = p.search.results
	}
	if w.flatFiles || tree == nil || len(tree.folders) == 0 {
		return
	}
	label := w.tr("全部折叠")
	if tree.hasCollapsed {
		label = w.tr("全部展开")
	}
	c := paintColors()
	if ui.Button(label).Ghost().Radius(6).Background(c.codeBG).Border(1, c.rule).Color(c.secondary).FontSize(scaled(11.5)).PadX(8).Height(24).Clicked() {
		tree.setCollapsed(!tree.hasCollapsed)
		ui.CurrentFrame().RequestRelayout()
	}
}

func (p *detailPanel) fileControls(w *workspace) {
	c := paintColors()
	ui.Row().Height(32).Shrink(0).PadX(12).Gap(6).Items(ui.Center).Children(func() {
		order, sortLabel := ascendingIcon, w.tr("按文件名降序排列")
		if w.filesDescending {
			order, sortLabel = descendingIcon, w.tr("按文件名升序排列")
		}
		if tool(sortLabel, order, true).Size(28, 24).Radius(6).Background(c.codeBG).Border(1, c.rule).Clicked() {
			w.filesDescending = !w.filesDescending
			ui.CurrentFrame().RequestRelayout()
		}
		icon, label := treeIcon, w.tr("切换到列表视图")
		if w.flatFiles {
			icon, label = listIcon, w.tr("切换到树形视图")
		}
		if tool(label, icon, true).Size(28, 24).Radius(6).Background(c.selectedBG).Border(1, c.blue.WithAlpha(0.3)).Color(c.blue).Clicked() {
			w.flatFiles = !w.flatFiles
			ui.CurrentFrame().RequestRelayout()
		}
		p.folderControl(w)
		ui.Spacer()
		if ui.Checkbox(&w.allFiles, w.tr("查看全部文件")).FontSize(scaled(11.5)).Tooltip(w.tr("显示所选提交中存在的全部文件")).Changed() {
			p.search.key.id = ""
			ui.CurrentFrame().RequestRelayout()
		}
	})
}
