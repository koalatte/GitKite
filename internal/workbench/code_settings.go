package workbench

import (
	"fmt"
	"slices"
	"sync"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	minCodeSize = 10
	maxCodeSize = 28
)

type codeSettings struct {
	Family             string
	Size, Leading, Tab int
}

func (p codeSettings) normalized() codeSettings {
	if p.Size < minCodeSize || p.Size > maxCodeSize {
		p.Size = 13
	}
	if p.Leading != 145 && p.Leading != 175 {
		p.Leading = 160
	}
	if p.Tab != 2 && p.Tab != 8 {
		p.Tab = 4
	}
	if p.Family != "" && p.Family != "@classic" && !slices.Contains(codeFamilies(), p.Family) {
		p.Family = ""
	}
	return p
}

func (p codeSettings) face() gfx.MonoFace {
	switch p.Family {
	case "":
		return gfx.MonoSystem
	case "@classic":
		return gfx.MonoClassic
	default:
		return gfx.MonoFamily(p.Family)
	}
}

type codeLayout struct {
	face                   gfx.MonoFace
	size, cell, rowHeight  float32
	numberSize, numberCell float32
	tab                    int
}

func (p codeSettings) layout() codeLayout {
	face := p.face()
	size := scaled(float32(p.Size))
	cell, height := ui.Canvas().MonoCellSize(size, face)
	numberSize := scaled(float32(p.Size - 1))
	numberCell, _ := ui.Canvas().MonoCellSize(numberSize, face)
	// textview uses at least one full font cell, even with compact spacing.
	return codeLayout{
		face: face, size: size, cell: cell, tab: p.Tab,
		rowHeight:  max(height, size*float32(p.Leading)/100),
		numberSize: numberSize, numberCell: numberCell,
	}
}

var codeFamilies = sync.OnceValue(func() []string {
	return append([]string{"", "@classic"}, app.MonospaceFamilies()...)
})

func (p *codeSettings) shortcuts() {
	switch {
	case ui.Shortcut(ui.Ctrl|ui.Alt, "="):
		p.Size = min(maxCodeSize, p.Size+1)
	case ui.Shortcut(ui.Ctrl|ui.Alt, "-"):
		p.Size = max(minCodeSize, p.Size-1)
	case ui.Shortcut(ui.Ctrl|ui.Alt, "0"):
		p.Size = codeSettings{}.normalized().Size
	}
}

func (w *workspace) codeFamilyName(family string) string {
	switch family {
	case "":
		return w.tr("系统默认等宽")
	case "@classic":
		return w.tr("经典等宽")
	default:
		return family
	}
}

func (w *workspace) codeSettings(p *codeSettings) {
	p.shortcuts()
	c := paintColors()
	compact := ui.PageBounds().Width < 840
	ui.Row().FillWidth().Items(ui.Center).Gap(8).PadBottom(8).Children(func() {
		ui.Text(w.tr("实时预览")).Bold().Shrink(0)
		ui.Spacer()
		if !compact {
			summary := fmt.Sprintf("%d px · %.2f× · Tab %d · %s", p.Size, float32(p.Leading)/100, p.Tab, w.codeFamilyName(p.Family))
			ui.Text(summary).Muted().FontSize(scaled(12)).Ellipsis().OverflowTooltip(summary)
		}
		if ui.Button(w.tr("重置排版")).Outline().Height(28).FontSize(scaled(12)).Shrink(0).Clicked() {
			*p = codeSettings{}.normalized()
		}
	})
	p.preview()
	w.settingRow("代码字号", "Ctrl+Alt+= / − / 0", func(width float32) {
		ui.Row().Shrink(0).Gap(6).Items(ui.Center).Children(func() {
			if !compact {
				for _, size := range []int{12, 14, 16, 18} {
					if codeChoice(fmt.Sprintf("%d px", size), p.Size == size) {
						p.Size = size
					}
				}
			}
			ui.Row().Width(width).Shrink(0).Items(ui.Center).Gap(4).Children(func() {
				if codeSizeButton(w.tr("减小字号"), "−", p.Size <= minCodeSize) {
					p.Size--
				}
				ui.Text(fmt.Sprintf("%d px", p.Size)).Width(0).Grow(1).FontSize(scaled(13)).TextCenter()
				if codeSizeButton(w.tr("增大字号"), "+", p.Size >= maxCodeSize) {
					p.Size++
				}
			})
		})
	})
	w.codeOptions(compact, "行距密度", "同步调整代码和行号的高度。", &p.Leading, []int{145, 160, 175}, "紧凑 1.45×", "标准 1.60×", "舒展 1.75×")
	w.codeOptions(compact, "Tab 缩进宽度", "复制时保留原始制表符。", &p.Tab, []int{2, 4, 8}, "2 空格", "4 空格", "8 空格")
	w.settingRow("代码等宽字体", "用于差异、文件快照与逐行追溯。", func(width float32) {
		ui.Select(&p.Family, codeFamilies(), w.codeFamilyName).Label(w.tr("代码等宽字体")).Width(width).Height(36).Shrink(0).Background(c.canvasBG)
	})
	ui.Divider()
}

func codeSizeButton(label, symbol string, disabled bool) bool {
	button := ui.Button(label).Outline().Size(34, 32).Pad(0).Shrink(0).Tooltip(label).Disabled(disabled)
	button.Items(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(symbol).FontSize(scaled(16))
	})
	return button.Clicked()
}

func (p codeSettings) preview() {
	c := paintColors()
	layout := p.layout()
	ui.Column().FillWidth().Clip().Radius(8).Border(1, c.rule).Background(c.canvasBG).PadY(4).Children(func() {
		for i, line := range []string{" func preview() {", "-\toldValue()", "+\tnewValue()", " }"} {
			color, bg := c.ink, c.canvasBG
			switch line[0] {
			case '-':
				color, bg = c.red, c.diffDelBG
			case '+':
				color, bg = c.mint, c.diffAddBG
			}
			ui.Row().FillWidth().Height(layout.rowHeight).Shrink(0).Background(bg).Items(ui.Center).PadX(10).Gap(10).Children(func() {
				ui.Text(fmt.Sprint(11 + i)).Width(3 * layout.numberCell).Shrink(0).TextEnd().MonoFace(layout.face).FontSize(layout.numberSize).Muted()
				ui.Column().Width(1).FillHeight().Background(c.rule)
				ui.Text(codeFormat{tab: p.Tab}.line(line)).MonoFace(layout.face).FontSize(layout.size).Color(color).Ellipsis()
			})
		}
	})
}

func codeChoice(label string, selected bool) bool {
	button := ui.Button(label).PadX(9).Height(30).FontSize(scaled(12))
	if selected {
		button.Primary()
	} else {
		button.Outline()
	}
	return button.Clicked()
}

func (w *workspace) codeOptions(compact bool, title, hint string, value *int, choices []int, labels ...string) {
	if compact {
		settingSelect(w, title, hint, value, choices, labels...)
		return
	}
	w.settingRow(title, hint, func(float32) {
		ui.Row().Shrink(0).Gap(4).Children(func() {
			for i, choice := range choices {
				if codeChoice(w.tr(labels[i]), *value == choice) {
					*value = choice
				}
			}
		})
	})
}
