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
	search                    contentSearch
	snapshot                  *ui.EffectState[*changeTree, detailRequest]
	allTree                   *changeTree
	snapshotErr               error
	scroll                    scrollPosition
	load                      *ui.EffectState[history.Detail, detailRequest]
	key                       detailRequest
	data                      history.Detail
	files                     *changeTree
	ready, expanded           bool
	previewWidth, previewFont float32
	previewClipped            bool
	showMetadata              bool
	err                       error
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

func (p *detailPanel) release() {
	if p == nil {
		return
	}
	*p = detailPanel{}
}

func (p *detailPanel) fileAreaHeight() float32 {
	// File heading, two rows of controls, wrapped counts and one file row.
	minimum := float32(143)
	if p.search.open {
		minimum += 38
		if strings.TrimSpace(p.search.query) != "" {
			minimum += 24
		}
	}
	return minimum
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
		p.files, p.allTree, p.snapshot, p.snapshotErr = nil, nil, nil, nil
		p.search.results = nil
		p.search.key.id = ""
	}
	if !p.ready {
		ui.Effect(p.load, p.key)
		if data, err, ready := p.load.Take(); ready {
			p.data, p.err, p.ready = data, err, true
			if err == nil {
				p.files = newChangeTree(data.Files)
				p.snapshot = snapshotLoader(h.repo, data.Files)
			}
		}
	}
	if cmp := h.comparison; cmp != nil {
		title, closeLabel := w.tr("与 HEAD 比较"), w.tr("结束比较")
		name, from := "HEAD  →  "+cmp.name, shortID(base)
		if cmp.stash {
			title, closeLabel = w.tr("贮藏详情"), w.tr("关闭贮藏详情")
			name, from = cmp.name, w.tr("贮藏基准")
		}
		heading().Children(func() {
			ui.Text(title).Bold().FontSize(scaled(13))
			ui.Spacer()
			if tool(closeLabel, closeIcon, true).Height(24).Clicked() {
				h.endComparison()
				ui.CurrentFrame().RequestRelayout()
			}
		})
		ui.Column().Pad(12).Gap(5).Children(func() {
			ui.Text(name).FontSize(scaled(13)).Color(paintColors().blue).Ellipsis().OverflowTooltip(name)
			ui.Text(from + " → " + shortID(id)).Mono().FontSize(scaled(12)).Muted()
		})
	} else {
		cColors := paintColors()
		if !stacked {
			ui.Row().Height(30).Shrink(0).Items(ui.Center).PadLeft(14).PadRight(10).PadTop(6).Gap(6).Children(func() {
				ui.Text(w.tr("提交详情")).FontSize(scaled(11)).Color(cColors.subtle)
				ui.Spacer()
				short := c.ID[:min(len(c.ID), 8)]
				if ui.Button(short).Ghost().Height(22).PadX(8).Radius(6).Background(cColors.codeBG).Border(1, cColors.rule).Tooltip(w.tr("复制提交 ID")).Children(func() {
					ui.Text(short).Mono().FontSize(scaled(11)).Color(cColors.secondary)
				}).Clicked() {
					w.copyText(c.ID)
				}
				if tool(w.tr("复制提交 ID"), copyIcon, true).Size(22, 22).Clicked() {
					w.copyText(c.ID)
				}
			})
		}
		if stacked {
			ui.Row().Height(headerHeight).Shrink(0).Items(ui.Center).PadX(12).Gap(8).Children(func() {
				label, arrow := w.tr("展开提交详情"), nextIcon
				if p.showMetadata {
					label, arrow = w.tr("收起提交详情"), downIcon
				}
				if tool(label, arrow, true).Height(24).Clicked() {
					p.showMetadata = !p.showMetadata
				}
				ui.Text(c.Subject).Width(0).Grow(1).Bold().FontSize(scaled(13)).Ellipsis()
				short := c.ID[:min(len(c.ID), 8)]
				ui.Row().Height(22).PadX(7).Radius(6).Background(cColors.codeBG).Border(1, cColors.rule).Center().Children(func() {
					ui.Text(short).Mono().FontSize(scaled(11)).Color(cColors.secondary)
				})
				if tool(w.tr("复制提交 ID"), copyIcon, true).Height(24).Clicked() {
					w.copyText(c.ID)
				}
			})
		}
		if !stacked || p.showMetadata {
			split := &w.metadataSplit
			maxHeight := ui.PageBounds().Height * 0.52
			if stacked {
				split = &w.compactSplit
				maxHeight = ui.PageBounds().Height * 0.16
			}
			ui.Column().Height(0).Grow(1).Children(func() {
				meta := w.scrollbars(ui.Scroll(), w.tr("提交详情")).MaxHeight(maxHeight).Shrink(1)
				p.scroll.track(meta, w.activation)
				meta.Children(func() { p.metadata(c, h, w) })
				split.divider(meta, w.tr("调整提交详情与文件高度"), minMetadataHeight, p.fileAreaHeight())
				if stacked && split.manual {
					meta.Shrink(1)
				}
				ui.Column().Basis(0).Grow(1).MinHeight(p.fileAreaHeight()).Children(func() { p.changes(w, h) })
			})
			return
		} else {
			ui.Row().PadX(14).Height(34).Gap(10).Items(ui.Center).Children(func() {
				ui.Text(c.Author).FontSize(scaled(13)).Ellipsis()
				ui.Text(w.formatDate(c.Date, "")).Muted().FontSize(scaled(12)).Ellipsis()
			})
		}
	}
	ui.Divider()
	p.changes(w, h)
}

func (p *detailPanel) changes(w *workspace, h *historyPage) {
	switch {
	case !p.ready:
		ui.Text(w.tr("正在读取变更…")).Pad(12).Muted()
	case p.err != nil:
		ui.Row().Pad(12).Gap(8).Items(ui.Center).Children(func() {
			ui.Text(w.tr("读取变更失败")).OverflowTooltip(w.errorText(p.err)).Muted()
			if ui.Button(w.tr("重试")).Outline().Clicked() {
				p.key.attempt++
				p.ready = false
			}
		})
	default:
		p.fileBrowser(w, h)
	}
}

func (p *detailPanel) metadata(c history.Commit, h *historyPage, w *workspace) {
	colors := paintColors()
	accent := colors.blue
	if index, ok := h.positions[c.ID]; ok {
		accent = color(h.rows[index].Lane)
	}
	ui.Column().FillWidth().PadLeft(14).PadRight(14).PadTop(6).PadBottom(12).Gap(10).Children(func() {
		ui.Wrap(c.Subject).Bold().FontSize(scaled(15)).LineHeight(22).Color(colors.ink)
		if p.data.Body != "" {
			p.description(w)
		}
		if c.Refs != "" {
			ui.Flow().FillWidth().Gap(6).LineGap(5).Items(ui.Center).Children(func() {
				for _, raw := range strings.Split(c.Refs, ", ") {
					name := strings.TrimSpace(raw)
					if name == "" {
						continue
					}
					isHead := strings.HasPrefix(name, "HEAD -> ")
					if isHead {
						name = strings.TrimPrefix(name, "HEAD -> ")
					}
					dotColor := accent
					bg := accent.WithAlpha(0.14)
					border := accent.WithAlpha(0.38)
					fg := colors.ink
					if isHead {
						dotColor = colors.blue
						bg = colors.blue.WithAlpha(0.16)
						border = colors.blue.WithAlpha(0.55)
					}
					ui.Row().Height(22).PadX(8).Gap(6).Radius(6).Background(bg).Border(1, border).Items(ui.Center).Children(func() {
						ui.Row().Size(6, 6).Shrink(0).Draw(func(d *ui.DrawContext) {
							d.Canvas.Rounded(d.Rect.Centered(5, 5), 2.5, dotColor)
						})
						ui.Text(name).FontSize(scaled(11.5)).Bold().Color(fg).Ellipsis().OverflowTooltip(raw)
					})
				}
			})
		}
		ui.Row().Gap(9).Items(ui.Center).Children(func() {
			authorIcon(c.Author, w.authorPhoto(c.Email), accent)
			ui.Column().Grow(1).Width(0).Gap(2).Children(func() {
				ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
					ui.Text(c.Author).Width(0).Grow(1).FontSize(scaled(13)).Bold().Color(colors.ink).Ellipsis()
					ui.Text(w.formatDate(c.Date, "")).Mono().FontSize(scaled(11)).Muted().Shrink(0)
				})
				ui.Text(c.Email).FontSize(scaled(11.5)).Muted().Ellipsis()
			})
		})
		ui.Column().FillWidth().Gap(4).Children(func() {
			ui.Text(c.ID).Mono().FontSize(scaled(10)).Color(colors.secondary).Ellipsis().OverflowTooltip(c.ID)
			if len(c.Parents) > 0 {
				ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
					ui.Text(w.tr("父提交")).FontSize(scaled(11.5)).Muted()
					for _, id := range c.Parents[:min(2, len(c.Parents))] {
						if ui.Button(id[:min(8, len(id))]).Ghost().PadX(4).Height(20).Radius(5).FontSize(scaled(11.5)).Color(colors.blue).Tooltip(id).Clicked() {
							h.locate(id, w)
						}
					}
					if len(c.Parents) > 2 {
						ui.Text(fmt.Sprintf("+%d", len(c.Parents)-2)).OverflowTooltip(strings.Join(c.Parents, ", ")).Muted()
					}
				})
			}
		})
	})
}

const (
	previewLines = 4
	bodyFontSize = 13
)

// Measure only when the description or its available width changes.
func (p *detailPanel) measurePreview(d *ui.DrawContext) {
	if d.Rect.Width == p.previewWidth && p.previewFont == scaled(bodyFontSize) {
		return
	}
	p.previewWidth, p.previewFont = d.Rect.Width, scaled(bodyFontSize)
	var lines [previewLines + 1]string
	wrapped := d.Canvas.WrapLines(lines[:0], p.data.Body, p.previewFont, gfx.WeightRegular, p.previewWidth, len(lines))
	clipped := len(wrapped) > previewLines
	if clipped != p.previewClipped {
		p.previewClipped = clipped
		d.Canvas.RequestFrame()
	}
}

func (p *detailPanel) description(w *workspace) {
	c := paintColors()
	ui.Column().FillWidth().Background(c.codeBG).Border(1, c.rule).Radius(8).PadX(12).Children(func() {
		ui.Column().FillWidth().PadY(9).Children(func() {
			text := ui.Wrap(p.data.Body).FillWidth().FontSize(scaled(bodyFontSize)).LineHeight(20).Color(paintColors().secondary).Draw(p.measurePreview)
			if !p.expanded {
				text.MaxLines(previewLines)
			}
		})
		if !p.previewClipped {
			return
		}
		ui.Divider()
		label, icon := w.tr("展开说明"), downIcon
		if p.expanded {
			label, icon = w.tr("收起说明"), upIcon
		}
		if ui.Button(label).Ghost().Icon(icon).FillWidth().Height(29).FontSize(scaled(12)).Gap(4).Color(paintColors().blue).Clicked() {
			p.expanded = !p.expanded
			ui.CurrentFrame().RequestRelayout()
		}
	})
}

const diffBarWidth = 39

func diffBlocks(added, deleted int) (green, red int) {
	total := added + deleted
	if total <= 5 {
		return added, deleted
	}
	green = (added*5 + total/2) / total
	// Keep both kinds of changes visible even when one rounds down to zero.
	if added > 0 && deleted > 0 {
		green = max(1, min(4, green))
	}
	return green, 5 - green
}

func counts(added, deleted int) {
	c := paintColors()
	ui.Text(fmt.Sprintf("+%d", added)).FontSize(scaled(12)).Shrink(0).Color(c.mint)
	ui.Text(fmt.Sprintf("−%d", deleted)).FontSize(scaled(12)).Shrink(0).Color(c.red)
	green, red := diffBlocks(added, deleted)
	ui.Row().Size(diffBarWidth, 9).Shrink(0).Draw(func(dc *ui.DrawContext) {
		block := dc.Rect
		block.Width = 7
		for i := range 5 {
			color := c.rule
			if i < green {
				color = c.mint
			} else if i < green+red {
				color = c.red
			}
			dc.Canvas.Fill(block, color)
			block.X += block.Width + 1
		}
	})
}

type changeIcon struct {
	label string
	icon  gfx.Icon
	color func() gfx.Color
}

const changeIconSize = 14

func statusGlyph(commands ...gfx.PathCommand) gfx.Icon {
	return gfx.Icon{ViewBox: changeIconSize, Stroke: 2, Join: gfx.JoinRound, Commands: commands}
}

var fileIcons = map[string]changeIcon{
	"A": {"新增", statusGlyph(gfx.MoveTo(2, 7), gfx.LineTo(12, 7), gfx.MoveTo(7, 2), gfx.LineTo(7, 12)), func() gfx.Color { return paintColors().mint }},
	"D": {"删除", statusGlyph(gfx.MoveTo(2, 7), gfx.LineTo(12, 7)), func() gfx.Color { return paintColors().red }},
	"M": {"修改", gfx.Icon{ViewBox: changeIconSize, Commands: []gfx.PathCommand{
		gfx.MoveTo(2, 12), gfx.LineTo(2, 9), gfx.LineTo(7.5, 3.5), gfx.LineTo(10.5, 6.5), gfx.LineTo(5, 12), gfx.ClosePath(),
		gfx.MoveTo(8.5, 2.5), gfx.LineTo(9.5, 1.5), gfx.QuadTo(10, 1, 10.5, 1.5), gfx.LineTo(12.5, 3.5),
		gfx.QuadTo(13, 4, 12.5, 4.5), gfx.LineTo(11.5, 5.5), gfx.ClosePath(),
	}}, func() gfx.Color { return paintColors().amber }},
	"R": {"重命名", statusGlyph(gfx.MoveTo(1.5, 7), gfx.LineTo(12, 7), gfx.MoveTo(7.5, 2.5), gfx.LineTo(12, 7), gfx.LineTo(7.5, 11.5)), func() gfx.Color { return paintColors().renamed }},
	"C": {"复制", copyIcon, func() gfx.Color { return paintColors().renamed }},
}

func changeStatus(file history.Change) string {
	if _, ok := fileIcons[file.Status]; ok {
		return file.Status
	}
	return "M"
}

func drawStatusBadge(key string, color gfx.Color) {
	ui.Row().Size(16, 16).Shrink(0).Draw(func(d *ui.DrawContext) {
		d.Canvas.Rounded(d.Rect, 4, color.WithAlpha(0.16))
		d.Canvas.LabelCenter(key, d.Rect, gfx.TextStyle{Size: 10, Weight: 700, Mono: true, Color: color})
	})
}

func (w *workspace) fileRow(file history.Change, flat bool, row ui.Box) {
	key := changeStatus(file)
	status := fileIcons[key]
	if file.ObjectID != "" {
		status = changeIcon{"未修改", documentIcon, func() gfx.Color { return paintColors().subtle }}
		uiIcon(status.icon, changeIconSize, status.color()).Shrink(0)
	} else {
		drawStatusBadge(key, status.color())
	}
	name := path.Base(file.Path)
	tooltip := file.Path
	if file.OldPath != "" {
		tooltip = file.OldPath + " → " + file.Path
	}
	row.Tooltip(w.tr(status.label) + " · " + tooltip)
	if dir, _ := path.Split(file.Path); flat && dir != "" {
		ui.Text(dir).MaxWidth(88).FontSize(scaled(12)).Muted().Ellipsis().OverflowTooltip(tooltip)
	}
	ui.Text(name).Width(0).Grow(1).FontSize(scaled(13)).Ellipsis().Color(paintColors().ink)
	if file.ObjectID != "" {
		return
	}
	if file.Binary {
		ui.Text(w.tr("二进制")).FontSize(scaled(12)).Shrink(0).Muted()
		return
	}
	counts(file.Added, file.Deleted)
}
