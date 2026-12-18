package workbench

import (
	"path/filepath"

	"github.com/vivaui/viva/ui"
)

func (w *workspace) copyText(value string) {
	if err := ui.SetClipboardText(value); err != nil {
		w.messages.Show("无法访问剪贴板", "", ui.ToastError)
		return
	}
	w.messages.Show("已复制到剪贴板", "", ui.ToastSuccess)
}

func (w *workspace) titlebar() {
	leading, trailing := ui.TitlebarInsets()
	width := ui.PageBounds().Width
	ui.Row().Height(titleHeight).Shrink(0).PadLeft(leading + 12).PadRight(trailing + 8).Items(ui.Center).Gap(7).Background(caption).Children(func() {
		ui.Row().Size(22, 22).Draw(logo)
		if width >= 680 || w.current.path == "" {
			ui.Text("GitKite").FontSize(15).Bold().Shrink(0)
		}
		if path := w.current.path; path != "" {
			separator()
			repo := ui.Button("仓库菜单").Ghost().Height(30).PadX(7).Gap(7).MaxWidth(width * 0.26).Items(ui.Center).Tooltip(path).Children(func() {
				ui.Icon(openIcon).Size(16, 16).Color(secondary)
				ui.Text(filepath.Base(path)).Bold().FontSize(13).Ellipsis()
				ui.Icon(downIcon).Size(13, 13).Color(subtle)
			})
			if repo.Clicked() {
				w.repoMenu = !w.repoMenu
			}
			ui.Menu(repo, &w.repoMenu, w.repositories)
			if w.problem == "" {
				ui.Icon(branchIcon).Size(16, 16).Color(mint)
				ui.Text(w.nav.headLabel()).MaxWidth(width * 0.28).FontSize(13).Color(mint).Ellipsis()
			}
		}
		ui.Row().Grow(1).FillHeight().MovesWindow()
		if w.current.path != "" && w.history == nil {
			if tool("返回主页", homeIcon, width < 780).Clicked() {
				w.goHome()
			}
		}
	})
}

func (w *workspace) repositories(m *ui.MenuItems) {
	m.WidthRange(240, 390)
	if m.Item("打开仓库").Icon(openIcon).Keys(ui.Primary, "o").Clicked() {
		w.choose()
	}
	if m.Item("复制仓库路径").Icon(copyIcon).Description(w.current.path).Clicked() {
		w.copyText(w.current.path)
	}
	if m.Item("返回主页").Icon(homeIcon).Clicked() {
		w.goHome()
	}
	if len(w.recent) > 0 {
		m.Separator()
		m.Label("最近打开")
		for _, path := range w.recent {
			if m.Item(filepath.Base(path)).Description(path).Checked(path == w.current.path).Clicked() {
				w.open(path)
			}
		}
	}
}

func (w *workspace) goHome() {
	w.current.path = ""
	w.loading, w.history = false, nil
	w.problem, w.notice = "", ""
	w.repoMenu = false
}
