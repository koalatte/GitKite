package workbench

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/vivaui/viva/ui"
)

func (w *workspace) view() {
	w.wheel.advance(ui.CurrentPage())
	if !w.writing && w.clone == nil && !w.settingsOpen {
		switch {
		case ui.Shortcut(ui.Primary, "t"):
			w.newTab()
		case ui.Shortcut(ui.Primary, "w"):
			w.closeTab(w.projectTab)
		case ui.Shortcut(ui.Ctrl, "tab"):
			w.cycle(1)
		case ui.Shortcut(ui.Ctrl|ui.Shift, "tab"):
			w.cycle(-1)
		}
		if ui.Shortcut(ui.Primary, "o") {
			w.choose()
		}
	}
	if w.choosing != nil {
		w.updateChoice()
	}
	if w.initialize != nil {
		w.updateInit()
	}
	if w.loading {
		w.update()
	}
	if w.avatars.online && w.prefs.lookupGitHub() && !w.authorsReady && w.current.sequence > 0 && w.history != nil {
		ui.Effect(w.loadAuthors, w.current)
		if authors, _, done := w.loadAuthors.Take(); done {
			w.authors, w.authorsReady = authors, true
		}
	}
	if !w.nav.ready && w.current.sequence > 0 && w.current.path != "" && w.problem == "" {
		ui.Effect(w.loadNav, w.current)
		if data, err, ready := w.loadNav.Take(); ready {
			if err != nil {
				data = navigationData{headErr: err, refsErr: err}
			}
			w.nav.setData(data)
		}
	}
	w.watchCheckout()
	if w.settingsOpen {
		w.settingsView()
		ui.Toasts(&w.messages)
		return
	}
	ui.Column().Fill().Background(paintColors().caption).Children(func() {
		w.titlebar()
		if w.notice != "" {
			ui.Row().PadX(24).PadY(6).Children(func() {
				ui.Text(w.notice).Color(paintColors().red).Ellipsis()
			})
		}
		ui.KeyInt(w.id)
		ui.Column().Height(0).Grow(1).FillWidth().Children(func() {
			if w.current.path != "" && w.history == nil && w.problem == "" {
				ui.Row().Height(44).Shrink(0).PadX(toolbarPadding).Gap(4).Background(paintColors().caption).Items(ui.Center).Children(func() {
					w.selectors(nil, 286)
				})
			}
			switch {
			case w.current.path == "":
				w.home()
			case w.history != nil:
				w.history()
			case w.commit.active && w.commit.empty != nil:
				w.commit.empty.emptyView(w)
			default:
				w.status()
			}
		})
	})
	w.cloneView()
	ui.Toasts(&w.messages)
}

func (w *workspace) home() {
	wide := ui.PageBounds().Width >= 840
	ui.Row().Grow(1).FillWidth().Children(func() {
		if wide {
			c := paintColors()
			ui.Column().Width(min(410, ui.PageBounds().Width*0.34)).FillHeight().Background(c.panelBG).Draw(func(d *ui.DrawContext) {
				drawAmbientGlow(d, c)
			}).Justify(ui.Center).Items(ui.Center).Gap(18).Children(func() {
				ui.Row().Size(144, 144).Draw(logo)
				ui.Text("GitKite").FontSize(scaled(30)).Bold()
				version, _, _ := strings.Cut(w.version, "+")
				if version != "" && version[0] >= '0' && version[0] <= '9' {
					version = "v" + version
				}
				ui.Text(version).FontSize(scaled(13)).Muted()
			})
		}
		ui.Column().Width(0).Grow(1).FillHeight().PadX(24).Justify(ui.Center).Items(ui.Center).Children(func() {
			ui.Column().FillWidth().MaxWidth(684).MaxHeight(ui.PageBounds().Height - 76).Gap(14).Children(func() {
				ui.Text(w.tr("仓库")).FontSize(scaled(24)).Bold()
				ui.Row().Gap(14).Items(ui.Center).Children(func() {
					if ui.Button(w.tr("打开本地仓库")).Primary().Icon(openIcon).Height(38).PadX(18).Clicked() {
						w.choose()
					}
					if ui.Button(w.tr("克隆仓库")).Outline().Icon(pullIcon).Height(38).PadX(18).Clicked() {
						w.startClone()
					}
				})
				shortcut := "Ctrl + O"
				if runtime.GOOS == "darwin" {
					shortcut = "⌘ + O"
				}
				ui.Text(shortcut + w.tr("  ·  或拖入仓库文件夹")).Muted().FontSize(scaled(13))
				ui.Row().Items(ui.Center).Height(32).Children(func() {
					ui.Text(w.tr("最近打开")).FontSize(scaled(15)).Bold()
					ui.Spacer()
					if len(w.recent) > 0 && ui.Button(w.tr("清空记录")).Ghost().Color(paintColors().subtle).FontSize(scaled(12)).Clicked() {
						w.setRecent(nil)
					}
				})
				ui.Divider()
				if len(w.recent) == 0 {
					ui.Row().Height(96).Items(ui.Center).Gap(12).Children(func() {
						ui.Row().Size(23, 20).Draw(folder)
						ui.Text(w.tr("打开过的仓库会显示在这里")).Muted()
					})
					return
				}
				w.scrollbars(ui.Scroll(), w.tr("最近打开")).Height(min(float32(len(w.recent)*62), ui.PageBounds().Height-292)).Children(func() {
					ui.Column().FillWidth().Children(func() {
						for i, path := range w.recent {
							w.recentRow(i, path)
						}
					})
				})
			})
		})
	})
}

func (w *workspace) recentRow(index int, path string) {
	ui.Row().FillWidth().Height(62).Items(ui.Center).Gap(6).Children(func() {
		open := ui.Button(path).Ghost().Width(0).Grow(1).Height(62).PadX(10).Gap(14).Items(ui.Center).Children(func() {
			ui.Row().Size(22, 20).Shrink(0).Draw(folder)
			ui.Column().Width(0).Grow(1).Gap(3).Children(func() {
				ui.Text(filepath.Base(path)).Bold().Ellipsis()
				ui.Text(path).Muted().FontSize(scaled(12)).Ellipsis()
			})
		})
		if tool(w.tr("移除记录 ")+path, closeIcon, true).Color(paintColors().subtle).Tooltip(w.tr("从最近打开中移除")).Clicked() {
			w.setRecent(slices.Delete(slices.Clone(w.recent), index, index+1))
		}
		arrow := tool(w.tr("打开 ")+path, nextIcon, true).Color(paintColors().subtle).Tooltip(w.tr("打开仓库"))
		if open.Clicked() || arrow.Clicked() {
			ui.After(func() { w.open(path) })
		}
	})
}

func (w *workspace) status() {
	ui.Column().Grow(1).Items(ui.Center).Justify(ui.Center).Pad(30).Gap(16).Children(func() {
		if w.initialize != nil {
			running := true
			ui.Modal(&running, w.tr("正在初始化仓库…"), ui.ModalSpec{Width: 340, NoClose: true}, func() { ui.Spinner() }, nil)
			return
		}
		if w.loading {
			ui.Spinner()
			ui.Text(w.tr("正在读取仓库…"))
			return
		}
		ui.Row().Size(52, 46).Draw(folder)
		ui.Text(w.current.path).FontSize(scaled(13)).MaxWidth(ui.PageBounds().Width - 80).Muted().Ellipsis()
		action := w.tr("刷新")
		if w.offerInit {
			ui.Text(w.tr("此文件夹不是 Git 仓库")).FontSize(scaled(22)).Bold()
			ui.Wrap(w.tr("是否在此目录初始化 Git 仓库？已有文件会保留。")).MaxWidth(440)
			ui.Row().Gap(12).Children(func() {
				if ui.Button(w.tr("否")).Outline().Clicked() {
					tab := w.projectTab
					ui.After(func() { w.closeTab(tab) })
				}
				if ui.Button(w.tr("是，初始化仓库")).Primary().Clicked() {
					w.startInit()
				}
			})
			if ui.Button(w.tr("重试")).Ghost().Clicked() {
				w.reload("")
			}
			return
		}
		if w.problem != "" {
			ui.Text(w.tr("无法打开仓库")).FontSize(scaled(22)).Bold()
			ui.Wrap(w.tr("请选择已有的 Git 仓库，或检查目录和 Git 安装。")).MaxWidth(440)
			ui.Wrap(w.problem).MaxWidth(520).Muted()
			action = w.tr("重试")
		} else {
			ui.Text(w.tr("仓库还没有提交")).FontSize(scaled(22)).Bold()
			if ui.Button(w.tr("创建首次提交")).Primary().Clicked() {
				w.commit.empty.openCommit(w)
			}
		}
		ui.Row().Gap(12).Children(func() {
			if ui.Button(action).Outline().Clicked() {
				w.reload(w.restoreID)
			}
			if ui.Button(w.tr("选择其他仓库")).Primary().Clicked() {
				w.choose()
			}
		})
	})
}
