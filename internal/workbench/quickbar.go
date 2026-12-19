package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

var (
	settingsIcon = glyph(gfx.MoveTo(3, 6), gfx.LineTo(10, 6), gfx.MoveTo(15, 6), gfx.LineTo(21, 6), gfx.MoveTo(12, 4), gfx.LineTo(12, 8), gfx.MoveTo(3, 12), gfx.LineTo(5, 12), gfx.MoveTo(10, 12), gfx.LineTo(21, 12), gfx.MoveTo(7, 10), gfx.LineTo(7, 14), gfx.MoveTo(3, 18), gfx.LineTo(14, 18), gfx.MoveTo(19, 18), gfx.LineTo(21, 18), gfx.MoveTo(16, 16), gfx.LineTo(16, 20))
	undoIcon     = glyph(gfx.MoveTo(3, 4), gfx.LineTo(3, 10), gfx.LineTo(9, 10), gfx.MoveTo(3, 10), gfx.CubicTo(8, -1, 22, 4, 20, 14), gfx.QuadTo(18, 23, 7, 19))
	redoIcon     = glyph(gfx.MoveTo(21, 4), gfx.LineTo(21, 10), gfx.LineTo(15, 10), gfx.MoveTo(21, 10), gfx.CubicTo(16, -1, 2, 4, 4, 14), gfx.QuadTo(6, 23, 17, 19))
	pullIcon     = transferIcon(false, false)
	pushIcon     = transferIcon(true, false)
)

func transferIcon(up, tray bool) gfx.Icon {
	start, end, bend := float32(3), float32(15), float32(10)
	if up {
		start, end, bend = 15, 3, 8
	}
	commands := []gfx.PathCommand{gfx.MoveTo(12, start), gfx.LineTo(12, end), gfx.MoveTo(7, bend), gfx.LineTo(12, end), gfx.LineTo(17, bend)}
	if tray {
		return glyph(append(commands, gfx.MoveTo(4, 12), gfx.LineTo(2, 16), gfx.LineTo(2, 21), gfx.LineTo(22, 21), gfx.LineTo(22, 16), gfx.LineTo(20, 12))...)
	}
	return glyph(append(commands, gfx.MoveTo(4, 20), gfx.LineTo(20, 20))...)
}

type quickItem struct {
	Name    string
	Visible bool
}
type quickBar struct {
	file         string
	items, draft []quickItem
	editing      bool
}

var defaultTools = []quickItem{
	{"Undo", true}, {"Redo", true}, {"Pull", true}, {"Push", true}, {"Branch", true}, {"Stash", true}, {"Pop", true},
	{"刷新", true}, {"定位 HEAD", true}, {"复制提交 ID", false}, {"打开仓库", false},
}
var actions = map[string]struct {
	icon gfx.Icon
	hint string
}{
	"Undo": {undoIcon, "返回上次浏览的提交"}, "Redo": {redoIcon, "前进到下次浏览的提交"},
	"Pull": {pullIcon, "拉取上游更新"}, "Push": {pushIcon, "推送当前分支"}, "Branch": {branchIcon, "从所选提交新建分支"},
	"Stash": {transferIcon(false, true), "贮藏已跟踪的变更"}, "Pop": {transferIcon(true, true), "弹出最近的贮藏"},
	"刷新": {refreshIcon, "刷新仓库  F5"}, "定位 HEAD": {locateIcon, "定位 HEAD"}, "复制提交 ID": {copyIcon, "复制提交 ID"}, "打开仓库": {openIcon, "打开仓库  Ctrl+O"},
}

func (q *quickBar) load(file string) {
	if file != "" {
		q.file = filepath.Join(filepath.Dir(file), "toolbar.json")
	}
	var stored []quickItem
	if data, err := os.ReadFile(q.file); err == nil {
		if json.Unmarshal(data, &stored) != nil {
			stored = nil
		}
	}
	seen := map[string]bool{}
	for _, item := range append(stored, defaultTools...) {
		if _, ok := actions[item.Name]; ok && !seen[item.Name] {
			q.items = append(q.items, item)
			seen[item.Name] = true
		}
	}
}
func (q *quickBar) edit() { q.draft = slices.Clone(q.items); q.editing = true }

func (q *quickBar) settings(w *workspace) {
	ui.Modal(&q.editing, "自定义快捷栏", ui.ModalSpec{Width: 410}, func() {
		scrollbars(ui.Scroll(), "快捷栏选项").Height(min(363, ui.PageBounds().Height-190)).Children(func() {
			for i := range q.draft {
				item := &q.draft[i]
				ui.Key(item.Name)
				ui.Row().FillWidth().Height(33).PadRight(14).Gap(6).Items(ui.Center).Children(func() {
					ui.Icon(actions[item.Name].icon).Size(16, 16).Color(secondary)
					ui.Checkbox(&item.Visible, item.Name)
					ui.Spacer()
					if tool("上移 "+item.Name, pushIcon, true).Disabled(i == 0).Height(26).Clicked() {
						ui.After(func() { q.draft[i], q.draft[i-1] = q.draft[i-1], q.draft[i] })
					}
					if tool("下移 "+item.Name, pullIcon, true).Disabled(i == len(q.draft)-1).Height(26).Clicked() {
						ui.After(func() { q.draft[i], q.draft[i+1] = q.draft[i+1], q.draft[i] })
					}
				})
			}
		})
	}, func() {
		if ui.Button("恢复默认").Ghost().Clicked() {
			q.draft = slices.Clone(defaultTools)
		}
		if ui.Button("取消").Outline().Clicked() {
			q.editing = false
		}
		if ui.Button("保存").Primary().Clicked() {
			data, _ := json.Marshal(q.draft)
			if q.file != "" && saveConfig(q.file, data) != nil {
				w.messages.Show("快捷栏设置保存失败", "请检查配置目录权限", ui.ToastError)
				return
			}
			q.items = q.draft
			q.editing = false
		}
	})
}

func (q *quickBar) buttons(w *workspace, h *historyPage, width float32) {
	compact := width < 880
	hasButton := false
	for _, item := range q.items {
		if !item.Visible {
			continue
		}
		name := item.Name
		if hasButton && !compact && (name == "Pull" || name == "Stash" || name == "刷新") {
			separator()
		}
		hasButton = true
		a := actions[name]
		blocked := name == "Undo" && h.cursor == 0 || name == "Redo" && h.cursor == len(h.trail)-1
		labelColor, iconColor := secondary, ink
		if blocked {
			labelColor, iconColor = subtle.WithAlpha(0.48), subtle.WithAlpha(0.48)
		}
		ui.Key(name)
		button := ui.Button(name).Ghost().Disabled(blocked).Tooltip(a.hint).Pad(0).Height(44).Width(60)
		if compact {
			button.Width(31)
		}
		button.Children(func() {
			ui.Column().Fill().Center().Gap(3).Children(func() {
				if !compact {
					ui.Text(name).FontSize(11).Color(labelColor).Ellipsis()
				}
				ui.Icon(a.icon).Size(17, 17).Color(iconColor)
			})
		})
		ui.ContextMenu(button, func(m *ui.MenuItems) {
			if m.Item("自定义快捷栏").Icon(settingsIcon).Clicked() {
				q.edit()
			}
		})
		if !button.Clicked() {
			continue
		}
		switch name {
		case "Undo", "Redo":
			if name == "Undo" {
				h.cursor--
			} else {
				h.cursor++
			}
			h.locate(h.trail[h.cursor], w)
		case "刷新":
			id := h.selected().ID
			ui.After(func() { w.reload(id) })
		case "定位 HEAD":
			if !w.nav.ready {
				w.messages.Show("正在读取当前分支，请稍后重试", "", ui.ToastInfo)
			} else if head := w.nav.headID(h.commits); head != "" {
				h.locate(head, w)
			} else {
				w.messages.Show("无法获取 HEAD 提交，请刷新仓库", "", ui.ToastInfo)
			}
		case "复制提交 ID":
			w.copyText(h.selected().ID)
		case "打开仓库":
			ui.After(w.choose)
		default:
			h.action.start(name, h.repo, h.selected().ID)
		}
	}
}
