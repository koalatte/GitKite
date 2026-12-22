package workbench

import (
	"encoding/json"
	"fmt"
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

// Names are persisted in toolbar.json and also identify Git actions.
var defaultTools = []quickItem{
	{"Undo", true}, {"Redo", true}, {"Pull", true}, {"Push", true},
	{"提交", true}, {"Branch", true}, {"Stash", true}, {"Pop", true},
	{"刷新", true}, {"定位 HEAD", true}, {"复制提交 ID", false},
}
var actions = map[string]struct {
	icon        gfx.Icon
	label, hint string
}{
	"Undo":         {undoIcon, "后退", "返回上次浏览的提交"},
	"Redo":         {redoIcon, "前进", "前进到下次浏览的提交"},
	"Pull":         {pullIcon, "拉取", "拉取上游更新"},
	"Pick":         {commitIcon, "拣选", "Cherry-pick"},
	"PickContinue": {commitIcon, "继续拣选", "继续拣选"},
	"PickSkip":     {commitIcon, "跳过", "跳过当前提交"},
	"PickAbort":    {commitIcon, "中止拣选", "中止拣选"},
	"Push":         {pushIcon, "推送", "推送当前分支"},
	"提交":           {commitIcon, "提交", "工作区与提交"},
	"Branch":       {branchIcon, "分支", "从所选提交新建分支"},
	"Stash":        {transferIcon(false, true), "贮藏", "贮藏已跟踪的变更"},
	"Pop":          {transferIcon(true, true), "弹出", "弹出最近的贮藏"},
	"刷新":           {refreshIcon, "刷新", "刷新仓库  F5"},
	"定位 HEAD":      {locateIcon, "定位", "定位当前检出点"},
	"复制提交 ID":      {copyIcon, "复制编号", "复制完整提交编号"},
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
	hasCommit := slices.ContainsFunc(stored, func(item quickItem) bool { return item.Name == "提交" })
	for _, item := range append(stored, defaultTools...) {
		// Place the previously fixed commit action beside Branch in older layouts.
		if !hasCommit && item.Name == "Branch" && !seen["提交"] {
			q.items = append(q.items, quickItem{"提交", true})
			seen["提交"] = true
		}
		if _, ok := actions[item.Name]; ok && !seen[item.Name] {
			q.items = append(q.items, item)
			seen[item.Name] = true
		}
	}
}
func (q *quickBar) edit() { q.draft = slices.Clone(q.items); q.editing = true }

func (q *quickBar) settings(w *workspace) {
	ui.Modal(&q.editing, w.tr("自定义快捷栏"), ui.ModalSpec{Width: 410}, func() {
		w.scrollbars(ui.Scroll(), w.tr("快捷栏选项")).Height(min(363, ui.PageBounds().Height-190)).Children(func() {
			for i := range q.draft {
				item := &q.draft[i]
				action := actions[item.Name]
				ui.Key(item.Name)
				ui.Row().FillWidth().Height(33).PadRight(14).Gap(6).Items(ui.Center).Children(func() {
					ui.Icon(action.icon).Size(16, 16).Color(paintColors().secondary)
					ui.Checkbox(&item.Visible, w.tr(action.label))
					ui.Spacer()
					if tool(w.tr("上移 ")+w.tr(action.label), pushIcon, true).Disabled(i == 0).Height(26).Clicked() {
						ui.After(func() { q.draft[i], q.draft[i-1] = q.draft[i-1], q.draft[i] })
					}
					if tool(w.tr("下移 ")+w.tr(action.label), pullIcon, true).Disabled(i == len(q.draft)-1).Height(26).Clicked() {
						ui.After(func() { q.draft[i], q.draft[i+1] = q.draft[i+1], q.draft[i] })
					}
				})
			}
		})
	}, func() {
		if ui.Button(w.tr("恢复默认")).Ghost().Clicked() {
			q.draft = slices.Clone(defaultTools)
		}
		if ui.Button(w.tr("取消")).Outline().Clicked() {
			q.editing = false
		}
		if ui.Button(w.tr("保存")).Primary().Clicked() {
			data, _ := json.Marshal(q.draft)
			if q.file != "" && saveConfig(q.file, data) != nil {
				w.messages.Show(w.tr("快捷栏设置保存失败"), w.tr("请检查配置目录权限"), ui.ToastError)
				return
			}
			q.items = q.draft
			q.editing = false
		}
	})
}

func commitBadgeExtra(pendingCount int) float32 {
	if pendingCount <= 0 {
		return 0
	}
	if pendingCount > 99 {
		return 30
	}
	if pendingCount >= 10 {
		return 24
	}
	return 20
}

func (q *quickBar) layout(width float32, pendingCount int) (side, button float32, compact bool) {
	count, dividers := 0, 0
	commitVisible := false
	for _, item := range q.items {
		if !item.Visible {
			continue
		}
		if count > 0 && startsGroup(item.Name) {
			dividers++
		}
		if item.Name == "提交" {
			commitVisible = true
		}
		count++
	}
	// Reserve equal side panels, including the gap and pill container padding.
	const minSide, preferredSide, dockChrome = 130, 292, 10
	extra := float32(0)
	if commitVisible {
		extra = commitBadgeExtra(pendingCount)
	}
	space := width - 2*toolbarPadding - dockChrome - float32(count+1)*toolbarGap
	lines := float32(dividers) * (1 + toolbarGap)
	buttons := float32(max(count, 1))
	compact = width < 880 || space-lines-extra < 2*minSide+buttons*50
	if compact {
		button = min(31, (space-2*minSide)/buttons)
	} else {
		space -= lines + extra
		button = min(60, max(50, (space-2*preferredSide)/buttons))
	}
	side = (space - float32(count)*button) / 2
	return side, button, compact
}

func startsGroup(name string) bool {
	return name == "Pull" || name == "提交" || name == "Stash" || name == "刷新"
}

func (q *quickBar) buttons(w *workspace, h *historyPage, buttonWidth float32, compact bool) {
	hasButton := false
	for _, item := range q.items {
		if !item.Visible {
			continue
		}
		name := item.Name
		if hasButton && !compact && startsGroup(name) {
			separator()
		}
		hasButton = true
		a := actions[name]
		blocked := w.writing || name == "Undo" && h.cursor == 0 || name == "Redo" && h.cursor == len(h.trail)-1
		labelColor, iconColor := paintColors().secondary, paintColors().ink
		if blocked {
			labelColor, iconColor = paintColors().subtle.WithAlpha(0.48), paintColors().subtle.WithAlpha(0.48)
		}
		ui.Key(name)
		c := paintColors()
		pendingCount := 0
		if name == "提交" && w.commit.state != nil && w.commit.state.Count > 0 {
			pendingCount = w.commit.state.Count
		}
		wBtn := buttonWidth
		if !compact && pendingCount > 0 {
			wBtn += commitBadgeExtra(pendingCount)
		}
		button := ui.Button(w.tr(a.label)).Ghost().Radius(7).Disabled(blocked).Tooltip(w.tr(a.hint)).Pad(0).Height(26).Width(wBtn)
		if name == "提交" && w.commit.active {
			button.Background(c.selectedBG)
			labelColor, iconColor = c.blue, c.blue
		}
		button.Children(func() {
			ui.Row().Fill().Center().Gap(4).Children(func() {
				if name == "Pull" && h.action.background && h.action.draft.Kind == "Pull" {
					ui.Spinner().Size(14, 14)
				} else {
					uiIcon(a.icon, 14, iconColor).Shrink(0)
				}
				if !compact {
					ui.Text(w.tr(a.label)).FontSize(scaled(12)).Color(labelColor).Ellipsis()
					if pendingCount > 0 {
						badge := fmt.Sprintf("%d", pendingCount)
						if pendingCount > 99 {
							badge = "99+"
						}
						badgeBG := c.blue
						ui.Row().Height(15).MinWidth(15).PadX(4).Radius(7.5).Center().Background(badgeBG).Shrink(0).Children(func() {
							ui.Text(badge).FontSize(scaled(9.5)).Bold().Color(gfx.RGB24(0xffffff))
						})
					}
				}
			})
		})
		ui.ContextMenu(button, func(m *ui.MenuItems) {
			if m.Item(w.tr("自定义快捷栏")).Icon(settingsIcon).Clicked() {
				q.edit()
			}
		})
		if !button.Clicked() {
			continue
		}
		switch name {
		case "Pull":
			h.action.start(name, h.repo, "")
			h.action.direct(w)
		case "提交":
			h.openCommit(w)
		case "Undo":
			h.moveInTrail(w, -1)
		case "Redo":
			h.moveInTrail(w, 1)
		case "刷新":
			id := h.selected().ID
			ui.After(func() { w.reload(id) })
		case "定位 HEAD":
			w.locateHead(h)
		case "复制提交 ID":
			w.copyText(h.selected().ID)
		default:
			h.action.start(name, h.repo, h.selected().ID)
		}
	}
}
