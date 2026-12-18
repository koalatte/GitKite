package workbench

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type detailReader func(context.Context, string, string) (history.Detail, error)
type detailRequest struct {
	id      string
	attempt int
}

type detailPanel struct {
	load            *ui.EffectState[history.Detail, detailRequest]
	key             detailRequest
	data            history.Detail
	files           *changeTree
	ready, expanded bool
	showMetadata    bool
	err             error
}

func newDetailPanel(repo string, read detailReader) *detailPanel {
	// Each history view owns its repository and effect. Viva cancels obsolete requests.
	p := &detailPanel{}
	p.load = ui.NewEffectKeyed(func(ctx context.Context, key detailRequest) (history.Detail, error) {
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return read(ctx, repo, key.id)
	})
	return p
}

func (p *detailPanel) view(w *workspace, h *historyPage, stacked bool) {
	c := h.selected()
	changed := p.key.id != c.ID
	if changed {
		p.key = detailRequest{id: c.ID}
		p.expanded, p.ready = false, false
		p.showMetadata = false
		p.data, p.err = history.Detail{}, nil
		p.files = nil
	}
	ui.Effect(p.load, p.key)
	if data, err, ready := p.load.Take(); ready {
		p.data, p.err, p.ready = data, err, true
		if err == nil && len(data.Files) > 0 {
			p.files = newChangeTree(data.Files)
		}
	}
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
		if changed {
			meta.ScrollState().ScrollTo(0)
		}
		meta.Children(func() { p.metadata(c, h, w) })
	} else {
		ui.Row().PadX(14).Height(34).Gap(10).Items(ui.Center).Children(func() {
			ui.Text(c.Author).FontSize(13).Ellipsis()
			ui.Text(c.Date).Muted().FontSize(12).Ellipsis()
		})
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
			ui.Text(fmt.Sprintf("更改了 %d 个文件", len(p.data.Files))).FontSize(13).Color(secondary).Bold()
			ui.Spacer()
			counts(p.data.Added, p.data.Deleted)
		})
		p.files.view(func(file history.Change) { h.openDiff(c.ID, file) })
	}
}

func (p *detailPanel) metadata(c history.Commit, h *historyPage, w *workspace) {
	ui.Column().FillWidth().Pad(14).Gap(9).Children(func() {
		ui.Wrap(c.Subject).Bold().FontSize(15)
		if body := p.data.Body; body != "" {
			message := ui.Wrap(body).FontSize(13).Muted()
			if !p.expanded {
				message.MaxLines(5)
			}
			if utf8.RuneCountInString(body) > 80 || strings.Count(body, "\n") >= 5 {
				label := "展开说明"
				if p.expanded {
					label = "收起说明"
				}
				if ui.Button(label).Ghost().Height(24).Self(ui.Start).Clicked() {
					p.expanded = !p.expanded
				}
			}
		}
		if c.Refs != "" {
			ui.Text(c.Refs).Ellipsis().Color(blue).FontSize(12)
		}
		ui.Row().Gap(9).Items(ui.Center).Children(func() {
			authorIcon(c.Author)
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

func counts(added, deleted int) {
	ui.Text(fmt.Sprintf("+%d", added)).FontSize(12).Shrink(0).Color(mint)
	ui.Text(fmt.Sprintf("−%d", deleted)).FontSize(12).Shrink(0).Color(red)
}

func fileRow(file history.Change) {
	name := path.Base(file.Path)
	tooltip := file.Path
	if file.OldPath != "" {
		tooltip = file.OldPath + " → " + file.Path
		name = "→ " + name
	}
	ext := strings.TrimPrefix(path.Ext(file.Path), ".")
	if len(ext) == 0 || len(ext) > 4 {
		ext = "≡"
	}
	ui.Text(strings.ToUpper(ext)).FontSize(10).Shrink(0).Color(blue)
	ui.Text(name).Width(0).Grow(1).FontSize(13).Ellipsis().OverflowTooltip(tooltip).Color(ink)
	if file.Binary {
		ui.Text("二进制").FontSize(12).Shrink(0).Muted()
		return
	}
	counts(file.Added, file.Deleted)
}
