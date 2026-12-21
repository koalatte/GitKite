package workbench

import (
	"path/filepath"
	"slices"

	"github.com/vivaui/viva/ui"
)

func (w *workspace) copyText(value string) {
	if err := ui.SetClipboardText(value); err != nil {
		w.messages.Show(w.tr("无法访问剪贴板"), "", ui.ToastError)
		return
	}
	w.messages.Show(w.tr("已复制到剪贴板"), "", ui.ToastSuccess)
}

func (w *workspace) tabName(tab *projectTab) string {
	if tab.current.path == "" {
		return w.tr("新标签页")
	}
	return filepath.Base(tab.current.path)
}

func (w *workspace) titlebar() {
	leading, trailing := ui.TitlebarInsets()
	available := ui.PageBounds().Width - leading - trailing
	ui.Row().Height(titleHeight).Shrink(0).PadLeft(leading + 8).PadRight(trailing + 6).Items(ui.Center).Gap(4).Background(paintColors().caption).Children(func() {
		repo := ui.Button(w.tr("仓库菜单")).Ghost().Height(32).PadX(5).Gap(6).Items(ui.Center).Tooltip(w.tr("仓库菜单")).Children(func() {
			ui.Row().Size(26, 26).Draw(logo)
			if available >= 650 {
				ui.Text("GitKite").Bold().FontSize(scaled(14))
			}
			ui.Icon(downIcon).Size(12, 12).Color(paintColors().subtle)
		})
		if repo.Clicked() {
			w.repoMenu = !w.repoMenu
		}
		ui.Menu(repo, &w.repoMenu, w.repositories)
		budget := available - 198
		if available >= 650 {
			budget -= 62
		}
		if w.current.path != "" && w.history == nil {
			budget -= 40
		}
		count := min(len(w.tabs), max(1, int(budget/128)))
		if count < len(w.tabs) {
			budget -= 36
		}
		start := max(0, slices.Index(w.tabs, w.projectTab)-count+1)
		for _, tab := range w.tabs[start : start+count] {
			w.tabButton(tab, min(184, budget/float32(count)-4))
		}
		if tool(w.tr("新建标签页"), plusIcon, true).Tooltip(w.tr("新建标签页  Ctrl+T")).Clicked() {
			ui.After(w.newTab)
		}
		if count < len(w.tabs) {
			all := tool(w.tr("所有标签页"), downIcon, true)
			if all.Clicked() {
				w.tabMenu = !w.tabMenu
			}
			ui.Menu(all, &w.tabMenu, w.tabItems)
		}
		ui.Row().Grow(1).FillHeight().MovesWindow()
		if tool(w.tr("设置"), gearIcon, true).Disabled(w.writing || w.choosing != nil).Clicked() {
			w.openSettings()
		}
		if w.current.path != "" && w.history == nil && tool(w.tr("返回主页"), homeIcon, true).Clicked() {
			ui.After(w.newTab)
		}
	})
}

func (w *workspace) tabItems(m *ui.MenuItems) {
	for _, tab := range w.tabs {
		if m.Item(w.tabName(tab)).Description(tab.current.path).Checked(tab == w.projectTab).Clicked() {
			ui.After(func() { w.activate(tab) })
		}
	}
}

func (w *workspace) tabButton(tab *projectTab, width float32) {
	ui.KeyInt(tab.id)
	active := w.projectTab == tab
	box := ui.Column().Width(width).Height(titleHeight).Shrink(0)
	fg, line := paintColors().secondary, paintColors().rule
	if active {
		box.Background(paintColors().headerBG)
		fg, line = paintColors().ink, paintColors().blue
	}
	box.Children(func() {
		ui.Row().Height(titleHeight - 2).Items(ui.Center).PadRight(4).Children(func() {
			name := w.tabName(tab)
			button := ui.Button(w.tr("切换到 ") + name).Ghost().Height(34).Width(0).Grow(1).PadX(9).Gap(7).Items(ui.Center).Tooltip(tab.current.path).Children(func() {
				icon := openIcon
				if tab.current.path == "" {
					icon = homeIcon
				}
				ui.Icon(icon).Size(15, 15).Shrink(0).Color(fg)
				ui.Text(name).FontSize(scaled(13)).Ellipsis().Color(fg)
			})
			if button.Clicked() {
				ui.After(func() { w.activate(tab) })
			}
			ui.ContextMenu(button, func(m *ui.MenuItems) {
				if tab.current.path != "" && m.Item(w.tr("复制仓库路径")).Icon(copyIcon).Clicked() {
					w.copyText(tab.current.path)
				}
				if m.Item(w.tr("关闭标签页")).Icon(closeIcon).Clicked() {
					ui.After(func() { w.closeTab(tab) })
				}
				if m.Item(w.tr("关闭其他标签页")).Disabled(len(w.tabs) == 1).Clicked() {
					ui.After(func() { w.closeOtherTabs(tab) })
				}
			})
			if tool(w.tr("关闭 ")+name, closeIcon, true).Size(24, 24).Clicked() {
				ui.After(func() { w.closeTab(tab) })
			}
		})
		ui.Row().FillWidth().Height(2).Background(line)
	})
}

func (w *workspace) repositories(m *ui.MenuItems) {
	w.openRepositoryItem(m)
	if w.current.path != "" && m.Item(w.tr("复制仓库路径")).Icon(copyIcon).Description(w.current.path).Clicked() {
		w.copyText(w.current.path)
	}
	if w.current.path != "" && m.Item(w.tr("返回主页")).Icon(homeIcon).Clicked() {
		ui.After(w.newTab)
	}
	if m.Item(w.tr("设置")).Icon(gearIcon).Disabled(w.writing || w.choosing != nil).Clicked() {
		w.openSettings()
	}
	w.recentRepositories(m, w.recent)
}

func (w *workspace) openRepositoryItem(m *ui.MenuItems) {
	m.WidthRange(240, 390)
	if m.Item(w.tr("打开本地仓库")).Icon(openIcon).Keys(ui.Primary, "o").Clicked() {
		ui.After(w.choose)
	}
	if m.Item(w.tr("克隆仓库")).Icon(pullIcon).Clicked() {
		ui.After(w.startClone)
	}
}

func (w *workspace) recentRepositories(m *ui.MenuItems, paths []string) {
	if len(paths) > 0 {
		m.Separator()
		m.Label(w.tr("最近打开"))
		for _, path := range paths {
			if m.Item(filepath.Base(path)).Description(path).Checked(samePath(path, w.current.path)).Clicked() {
				ui.After(func() { w.open(path) })
			}
		}
	}
}
