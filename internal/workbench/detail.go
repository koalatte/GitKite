package workbench

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type detailReader func(context.Context, string, string) (history.Detail, error)
type detailRequest struct {
	base    string
	id      string
	attempt int
}

type detailPanel struct {
	search          contentSearch
	scroll          scrollPosition
	load            *ui.EffectState[history.Detail, detailRequest]
	key             detailRequest
	data            history.Detail
	files           *changeTree
	ready, expanded bool
	previewWidth    float32
	previewClipped  bool
	showMetadata    bool
	err             error
}

func newDetailPanel(repo string, read detailReader) *detailPanel {
	// Each history view owns its repository and effect. Viva cancels obsolete requests.
	p := &detailPanel{search: newContentSearch(repo)}
	p.load = ui.NewEffectKeyed(func(ctx context.Context, key detailRequest) (history.Detail, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if key.base != "" {
			return history.Compare(ctx, repo, key.base, key.id)
		}
		return read(ctx, repo, key.id)
	})
	return p
}

func (p *detailPanel) view(w *workspace, h *historyPage, stacked bool) {
	c := h.selected()
	id, base := c.ID, ""
	if cmp := h.comparison; cmp != nil {
		id, base = cmp.target, cmp.base
	}
	changed := p.key.id != id || p.key.base != base
	if changed {
		p.key = detailRequest{id: id, base: base}
		p.scroll = scrollPosition{}
		p.expanded, p.ready = false, false
		p.previewWidth, p.previewClipped = 0, false
		p.showMetadata = false
		p.data, p.err = history.Detail{}, nil
		p.files = nil
		p.search.key.id = ""
	}
	if !p.ready {
		ui.Effect(p.load, p.key)
		if data, err, ready := p.load.Take(); ready {
			p.data, p.err, p.ready = data, err, true
			if err == nil && len(data.Files) > 0 {
				p.files = newChangeTree(data.Files)
			}
		}
	}
	if cmp := h.comparison; cmp != nil {
		heading().Children(func() {
			ui.Text("与 HEAD 比较").Bold().FontSize(13)
			ui.Spacer()
			if tool("结束比较", closeIcon, true).Height(24).Clicked() {
				h.endComparison()
				ui.CurrentFrame().RequestRelayout()
			}
		})
		ui.Column().Pad(12).Gap(5).Children(func() {
			ui.Text("HEAD  →  " + cmp.name).FontSize(13).Color(blue).Ellipsis()
			ui.Text(shortID(base) + " → " + shortID(id)).Mono().FontSize(12).Muted()
		})
	} else {
		height := ui.PageBounds().Height
		maxHeight := min(height*0.52, height-258)
		if !stacked {
			heading().Children(func() {
				ui.Text("提交详情").Bold().FontSize(13).Color(secondary)
				ui.Spacer()
				ui.Text(c.ID[:min(len(c.ID), 8)]).Mono().FontSize(12).Color(blue)
				if tool("复制提交 ID", copyIcon, true).Height(25).Clicked() {
					w.copyText(c.ID)
				}
			})
		}
		if stacked {
			maxHeight = height * 0.16
			heading().Children(func() {
				label, arrow := "展开提交详情", nextIcon
				if p.showMetadata {
					label, arrow = "收起提交详情", downIcon
				}
				if tool(label, arrow, true).Height(24).Clicked() {
					p.showMetadata = !p.showMetadata
				}
				ui.Text(c.Subject).Width(0).Grow(1).Bold().FontSize(13).Ellipsis()
				ui.Text(c.ID[:min(len(c.ID), 8)]).Mono().FontSize(12).Color(blue)
				if tool("复制提交 ID", copyIcon, true).Height(24).Clicked() {
					w.copyText(c.ID)
				}
			})
		}
		if !stacked || p.showMetadata {
			meta := ui.Scroll().MaxHeight(maxHeight).Shrink(0)
			scrollbars(meta, "提交详情")
			p.scroll.track(meta, w.activation)
			meta.Children(func() { p.metadata(c, h, w) })
		} else {
			ui.Row().PadX(14).Height(34).Gap(10).Items(ui.Center).Children(func() {
				ui.Text(c.Author).FontSize(13).Ellipsis()
				ui.Text(c.Date).Muted().FontSize(12).Ellipsis()
			})
		}
	}
	ui.Divider()
	switch {
	case !p.ready:
		ui.Text("正在读取变更…").Pad(12).Muted()
	case p.err != nil:
		ui.Row().Pad(12).Gap(8).Items(ui.Center).Children(func() {
			ui.Text("读取变更失败").OverflowTooltip(p.err.Error()).Muted()
			if ui.Button("重试").Outline().Clicked() {
				p.key.attempt++
				p.ready = false
			}
		})
	case len(p.data.Files) == 0:
		ui.Text("没有文件变更").Pad(12).Muted()
	default:
		heading().Children(func() {
			ui.Text(fmt.Sprintf("更改了 %d 个文件", len(p.data.Files))).FontSize(13).Color(secondary).Bold().Ellipsis()
			ui.Spacer()
			counts(p.data.Added, p.data.Deleted)
			label, icon := "切换到列表视图", listIcon
			if w.flatFiles {
				label, icon = "切换到树形视图", treeIcon
			}
			if tool(label, icon, true).Size(26, 26).Clicked() {
				w.flatFiles = !w.flatFiles
				ui.CurrentFrame().RequestRelayout()
			}
			if tool("搜索变更文件", searchIcon, true).Size(24, 24).Tooltip("搜索路径和增删行  Ctrl+Shift+F").Clicked() {
				p.search.toggle()
			}
		})
		if tree := p.searchedFiles(); tree != nil {
			tree.view(w, func(file history.Change) {
				if tree != p.files {
					p.files.selectPath(file.Path)
				}
				h.openDiff(id, file)
			})
		}
	}
}

func (p *detailPanel) metadata(c history.Commit, h *historyPage, w *workspace) {
	ui.Column().FillWidth().Pad(14).Gap(9).Children(func() {
		ui.Wrap(c.Subject).Bold().FontSize(15).LineHeight(22).Color(ink)
		if p.data.Body != "" {
			p.description()
		}
		if c.Refs != "" {
			ui.Text(c.Refs).Ellipsis().Color(blue).FontSize(12)
		}
		ui.Row().Gap(9).Items(ui.Center).Children(func() {
			authorIcon(c.Author, w.avatars.images[w.avatars.path(c.Email)])
			ui.Column().Grow(1).Width(0).Gap(2).Children(func() {
				ui.Text(c.Author).FontSize(13).Bold().Ellipsis()
				ui.Text(c.Email).FontSize(12).Muted().Ellipsis()
			})
		})
		ui.Text(c.Date).FontSize(12).Muted()
		ui.Text(c.ID).Mono().FontSize(11).Color(secondary).Ellipsis()
		if len(c.Parents) > 0 {
			ui.Row().Gap(4).Items(ui.Center).Children(func() {
				ui.Text("父提交").FontSize(12).Muted()
				for _, id := range c.Parents[:min(2, len(c.Parents))] {
					if ui.Button(id[:min(8, len(id))]).Ghost().PadX(5).Height(23).FontSize(12).Color(blue).Tooltip(id).Clicked() {
						h.locate(id, w)
					}
				}
				if len(c.Parents) > 2 {
					ui.Text(fmt.Sprintf("+%d", len(c.Parents)-2)).OverflowTooltip(strings.Join(c.Parents, ", ")).Muted()
				}
			})
		}
	})
}

const (
	previewLines = 4
	bodyFontSize = 13
)

// Measure only when the description or its available width changes.
func (p *detailPanel) measurePreview(d *ui.DrawContext) {
	if d.Rect.Width == p.previewWidth {
		return
	}
	p.previewWidth = d.Rect.Width
	var lines [previewLines + 1]string
	wrapped := d.Canvas.WrapLines(lines[:0], p.data.Body, bodyFontSize, gfx.WeightRegular, p.previewWidth, len(lines))
	clipped := len(wrapped) > previewLines
	if clipped != p.previewClipped {
		p.previewClipped = clipped
		d.Canvas.RequestFrame()
	}
}

func (p *detailPanel) description() {
	ui.Column().FillWidth().Background(canvasBG).Radius(5).PadX(12).Children(func() {
		ui.Column().FillWidth().PadY(9).Children(func() {
			text := ui.Wrap(p.data.Body).FillWidth().FontSize(bodyFontSize).LineHeight(20).Color(secondary).Draw(p.measurePreview)
			if !p.expanded {
				text.MaxLines(previewLines)
			}
		})
		if !p.previewClipped {
			return
		}
		ui.Divider()
		label, icon := "展开说明", downIcon
		if p.expanded {
			label, icon = "收起说明", upIcon
		}
		if ui.Button(label).Ghost().Icon(icon).FillWidth().Height(29).FontSize(12).Gap(4).Color(blue).Clicked() {
			p.expanded = !p.expanded
			ui.CurrentFrame().RequestRelayout()
		}
	})
}

func counts(added, deleted int) {
	ui.Text(fmt.Sprintf("+%d", added)).FontSize(12).Shrink(0).Color(mint)
	ui.Text(fmt.Sprintf("−%d", deleted)).FontSize(12).Shrink(0).Color(red)
}

type changeIcon struct {
	label string
	icon  gfx.Icon
	color gfx.Color
}

const changeIconSize = 14

func statusGlyph(commands ...gfx.PathCommand) gfx.Icon {
	return gfx.Icon{ViewBox: changeIconSize, Stroke: 2, Join: gfx.JoinRound, Commands: commands}
}

var fileIcons = map[string]changeIcon{
	"A": {"新增", statusGlyph(gfx.MoveTo(2, 7), gfx.LineTo(12, 7), gfx.MoveTo(7, 2), gfx.LineTo(7, 12)), mint},
	"D": {"删除", statusGlyph(gfx.MoveTo(2, 7), gfx.LineTo(12, 7)), red},
	"M": {"修改", gfx.Icon{ViewBox: changeIconSize, Commands: []gfx.PathCommand{
		gfx.MoveTo(2, 12), gfx.LineTo(2, 9), gfx.LineTo(7.5, 3.5), gfx.LineTo(10.5, 6.5), gfx.LineTo(5, 12), gfx.ClosePath(),
		gfx.MoveTo(8.5, 2.5), gfx.LineTo(9.5, 1.5), gfx.QuadTo(10, 1, 10.5, 1.5), gfx.LineTo(12.5, 3.5),
		gfx.QuadTo(13, 4, 12.5, 4.5), gfx.LineTo(11.5, 5.5), gfx.ClosePath(),
	}}, amber},
	"R": {"重命名", statusGlyph(gfx.MoveTo(1.5, 7), gfx.LineTo(12, 7), gfx.MoveTo(7.5, 2.5), gfx.LineTo(12, 7), gfx.LineTo(7.5, 11.5)), blue},
	"C": {"复制", copyIcon, blue},
}

func fileRow(file history.Change, flat bool, row ui.Box) {
	status, ok := fileIcons[file.Status]
	if !ok {
		status = fileIcons["M"]
	}
	ui.Icon(status.icon).Size(changeIconSize, changeIconSize).Shrink(0).Color(status.color)
	name := path.Base(file.Path)
	tooltip := file.Path
	if file.OldPath != "" {
		tooltip = file.OldPath + " → " + file.Path
	}
	row.Tooltip(status.label + " · " + tooltip)
	if dir, _ := path.Split(file.Path); flat && dir != "" {
		ui.Text(dir).MaxWidth(88).FontSize(12).Muted().Ellipsis().OverflowTooltip(tooltip)
	}
	ui.Text(name).Width(0).Grow(1).FontSize(13).Ellipsis().Color(ink)
	if file.Binary {
		ui.Text("二进制").FontSize(12).Shrink(0).Muted()
		return
	}
	counts(file.Added, file.Deleted)
}
