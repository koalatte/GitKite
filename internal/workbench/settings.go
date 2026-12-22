package workbench

import (
	"fmt"
	"path/filepath"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func (w *workspace) languageFile() string {
	return filepath.Join(filepath.Dir(w.recentFile), "language")
}

func (w *workspace) setLanguage(english bool) {
	code := "zh-CN"
	if english {
		code = "en"
	}
	if w.recentFile != "" {
		if err := saveConfig(w.languageFile(), []byte(code)); err != nil {
			w.messages.Show(w.tr("语言设置保存失败"), err.Error(), ui.ToastError)
			return
		}
	}
	w.english = english
	ui.CurrentFrame().RequestRelayout()
}

var settingsSections = []struct {
	group, label string
	icon         gfx.Icon
}{
	{"用户界面", "外观", paletteIcon},
	{"", "布局", leftIcon},
	{"", "日期与时间", clockIcon},
	{"Git", "环境", openIcon},
	{"", "分支管理", branchIcon},
	{"网络", "头像请求", remoteIcon},
	{"工具", "差异查看器", panelGlyph(12)},
	{"", "快捷栏", settingsIcon},
}

func (w *workspace) openSettings() {
	w.section = "外观"
	w.settingsOpen = true
	w.wheel = historyWheel{}
	ui.CurrentFrame().RequestRelayout()
}

func (w *workspace) settingsView() {
	c := paintColors()
	width := ui.PageBounds().Width
	sidebar := min(float32(224), max(166, width*0.2))
	pad := min(float32(36), max(14, width*0.03))
	leading, _ := ui.TitlebarInsets()
	ui.Part("settings")
	ui.Column().Fill().Background(c.panelBG).Children(func() {
		ui.Row().Height(titleHeight).Shrink(0).Background(c.caption).MovesWindow().Items(ui.Center).PadLeft(leading + 10).Gap(8).Children(func() {
			if tool(w.tr("返回工作台"), backIcon, true).Clicked() {
				w.closeSettings()
			}
			ui.Text(w.tr("设置")).FontSize(scaled(17)).Bold()
		})
		ui.Divider()
		ui.Row().Height(0).Grow(1).FillWidth().Children(func() {
			ui.Column().Width(sidebar).FillHeight().Shrink(0).Background(c.canvasBG).Children(func() {
				ui.Scroll().Fill().Children(w.settingsNavigation)
			})
			ui.Column().Width(1).FillHeight().Background(c.rule)
			ui.Column().Width(0).Grow(1).FillHeight().Children(func() {
				ui.Key(w.section)
				ui.Scroll().ScrollbarSize(8).FillWidth().Height(0).Grow(1).Children(func() {
					ui.Column().FillWidth().PadX(pad).PadY(22).Children(func() {
						ui.Text(w.tr(w.section)).FontSize(scaled(20)).Bold().PadBottom(14)
						w.settingsContent()
					})
				})
				ui.Divider()
				ui.Row().FillWidth().Height(60).Shrink(0).PadX(pad).Items(ui.Center).Children(func() {
					ui.Spacer()
					if ui.Button(w.tr("完成")).Primary().Height(33).Width(92).Clicked() {
						w.closeSettings()
					}
				})
			})
		})
	})
	w.quick.settings(w)
	if !w.quick.editing && ui.Shortcut(0, "escape") {
		w.closeSettings()
	}
}

func (w *workspace) closeSettings() {
	if !w.settingsOpen {
		return
	}
	w.settingsOpen = false
	w.wheel = historyWheel{}
	// The page releases scroll areas while settings are open. Restore the tab's offsets.
	w.activation++
	ui.CurrentFrame().RequestRelayout()
}

func (w *workspace) settingsNavigation() {
	c := paintColors()
	pad, gap, height := float32(18), float32(10), float32(36)
	if ui.PageBounds().Width < 920 {
		pad, gap = 10, 7
	}
	top := float32(19)
	if ui.PageBounds().Height < 600 {
		top, height = 10, 32
	}
	ui.Column().FillWidth().PadX(8).PadY(6).Gap(2).Children(func() {
		for _, section := range settingsSections {
			if section.group != "" {
				ui.Text(w.tr(section.group)).FontSize(scaled(11)).Bold().Muted().PadLeft(pad - 6).PadTop(top).PadBottom(6)
			}
			ui.Key(section.label)
			button := ui.Button(w.tr(section.label)).Ghost().Radius(7).FillWidth().Height(height).PadLeft(pad - 6).PadRight(6).Gap(gap).Items(ui.Center).Justify(ui.Start)
			foreground := c.secondary
			if section.label == w.section {
				button.Background(c.selectedBG)
				foreground = c.ink
			}
			button.Children(func() {
				iconColor := foreground
				if section.label == w.section {
					iconColor = c.blue
				}
				uiIcon(section.icon, 18, iconColor).Shrink(0)
				ui.Text(w.tr(section.label)).FontSize(scaled(13)).Color(foreground).Ellipsis().OverflowTooltip(w.tr(section.label))
			})
			if button.Clicked() {
				w.section = section.label
				ui.CurrentFrame().RequestRelayout()
			}
		}
	})
}

func (w *workspace) settingRow(title, hint string, control func(width float32)) {
	compact := ui.PageBounds().Width < 760
	ui.Key(title)
	ui.Row().FillWidth().MinHeight(62).PadY(9).Gap(14).Items(ui.Center).Children(func() {
		ui.Column().Width(0).Grow(1).Gap(4).Children(func() {
			ui.Wrap(w.tr(title)).Bold().FontSize(scaled(14))
			ui.Wrap(w.tr(hint)).FontSize(scaled(12)).Muted()
		})
		width := float32(198)
		if compact {
			width = 152
		}
		control(width)
	})
}

func settingSelect[T comparable](w *workspace, title, hint string, value *T, choices []T, labels ...string) {
	w.settingRow(title, hint, func(width float32) {
		name := func(val T) string {
			for i, option := range choices {
				if val == option {
					return w.tr(labels[i])
				}
			}
			return ""
		}
		ui.Select(value, choices, name).Label(w.tr(title)).Width(width).Height(36).Shrink(0).Background(paintColors().canvasBG)
	})
}

func (w *workspace) settingSwitch(title, hint string, value *bool) {
	w.settingRow(title, hint, func(float32) {
		ui.Switch(value, "").Label(w.tr(title)).Width(40).Shrink(0).Changed()
	})
}

func (w *workspace) settingsContent() {
	p := w.prefs
	switch w.section {
	case "外观":
		theme := p.themeID()
		settingSelect(w, "主题", "选择工作台的深色或浅色主题。", &theme, allThemes,
			themeFrosted.label(), themeSculptural.label(), themePorcelain.label(), themePaper.label())
		if theme != p.themeID() {
			p.Theme = theme
			p.Light = theme.isLight()
		}
		settingSelect(w, "列表间距", "调整提交历史和文件列表的行高。", &p.Spacing, []int{0, 4, 10}, "紧凑", "标准", "宽松")
		settingSelect(w, "文字缩放", "调整界面文字大小。", &p.Scale, []int{90, 100, 110, 120}, "90%", "100%", "110%", "120%")
		w.languageSetting()
		settingSelect(w, "头像来源", "自动模式会使用 GitHub 和 Gravatar。Gravatar 只接收邮箱的 SHA-256 摘要。", &p.Provider, []avatarProvider{automatic, gravatarOnly, githubOnly}, "自动", "Gravatar", "GitHub")
		online := w.avatars.online
		w.settingSwitch("自动加载作者头像", "从所选服务获取作者头像。", &online)
		if online != w.avatars.online {
			if err := w.avatars.toggleOnline(); err != nil {
				w.messages.Show(w.tr("头像设置保存失败"), err.Error(), ui.ToastError)
			}
			ui.CurrentFrame().RequestRelayout()
		}
		w.settingSwitch("合并显示本地和远端分支", "本地分支与上游指向同一提交时，在提交图中显示为一个标签。", &p.GroupBranches)
	case "布局":
		w.settingSwitch("显示作者列", "在提交历史中显示作者姓名。", &p.ShowAuthor)
		w.settingSwitch("显示时间列", "在提交历史中显示本地日期和时间。", &p.ShowDate)
		w.settingSwitch("显示 SHA 列", "显示提交编号的前 8 位。", &p.ShowSHA)
		settingSelect(w, "变更文件视图", "选择按目录分组或平铺文件路径。", &p.FlatFiles, []bool{false, true}, "目录树", "平铺")
		smooth := !p.NoSmooth
		w.settingSwitch("平滑滚动", "使用鼠标滚轮浏览提交历史时平滑移动。", &smooth)
		p.NoSmooth = !smooth
	case "日期与时间":
		settingSelect(w, "日期格式", "用于提交历史和提交详情。", &p.DateFormat, []string{isoDate, "2006/01/02", "02/01/2006", "01/02/2006"}, "YYYY-MM-DD", "YYYY/MM/DD", "DD/MM/YYYY", "MM/DD/YYYY")
		settingSelect(w, "时间格式", "按本机时区显示提交时间。", &p.TwelveHour, []bool{false, true}, "24 小时制", "12 小时制")
		today := !p.FullDate
		w.settingSwitch("简写当天日期", "在历史列表中用「今天」代替完整日期。", &today)
		p.FullDate = !today
		w.settingRow("预览", "提交详情中的日期与时间。", func(float32) { ui.Text(w.formatDate("2026-12-20 15:04", "")).Bold() })
	case "环境":
		settingSelect(w, "启动时", "未指定仓库路径时打开的页面。", &p.StartHome, []bool{false, true}, "恢复上次会话", "显示主页")
		settingSelect(w, "默认历史顺序", "用于新打开的仓库。可在历史表头右键单独调整。", &p.Order, []history.Order{history.DateOrder, history.TopoOrder}, "时间优先", "拓扑优先")
	case "分支管理":
		w.settingSwitch("合并显示本地和远端分支", "本地分支与上游指向同一提交时，在提交图中显示为一个标签。", &p.GroupBranches)
		settingSelect(w, "远端分支列表", "自动模式在远端分支达到 24 个时按目录分组。", &p.FlatRemotes, []bool{false, true}, "自动", "平铺")
	case "头像请求":
		lookup := !p.NoLookup
		w.settingSwitch("通过 GitHub 提交匹配作者", "允许向 GitHub 发送仓库名和已推送的提交编号，补查缺失的头像。仅在启用联网且来源包含 GitHub 时使用。", &lookup)
		p.NoLookup = !lookup
		w.settingRow("头像缓存", fmt.Sprintf(w.tr("已缓存 %d 条在线查询结果。清空后将按需重新加载。"), len(w.avatars.remote)), func(float32) {
			if ui.Button(w.tr("清空缓存")).Outline().Disabled(len(w.avatars.remote) == 0).Clicked() {
				clear(w.avatars.remote)
				ui.CurrentFrame().RequestRelayout()
			}
		})
	case "差异查看器":
		w.codeSettings(&p.Code)
		settingSelect(w, "对比布局", "自动模式根据可用宽度切换单栏和双栏。", &p.DiffMode, []diffMode{autoDiff, splitDiff, unifiedDiff}, "自动", "双栏对比", "单栏对比")
		w.settingSwitch("显示空白字符", "标出差异中的空格和制表符。", &p.Whitespace)
		minimap := !p.HideMap
		w.settingSwitch("显示缩略图", "在文件右侧显示可点击的变更概览。", &minimap)
		p.HideMap = !minimap
	case "快捷栏":
		w.settingRow("快捷栏按钮", "选择常用的 Git 操作并调整排列顺序。", func(float32) {
			if ui.Button(w.tr("自定义快捷栏")).Outline().Icon(settingsIcon).Clicked() {
				w.quick.edit()
			}
		})
		ui.Divider()
		for _, item := range w.quick.items {
			if item.Visible {
				action := actions[item.Name]
				ui.Row().FillWidth().Height(38).Items(ui.Center).Gap(12).Children(func() {
					ui.Icon(action.icon).Size(17, 17)
					ui.Text(w.tr(action.label)).Bold()
					ui.Text(w.tr(action.hint)).Muted().Ellipsis()
				})
			}
		}
	}
	w.savePreferences(p)
}

func (w *workspace) languageSetting() {
	w.settingRow("界面语言", "切换后立即生效。", func(width float32) {
		ui.Row().Width(width).Shrink(0).Gap(4).Children(func() {
			for _, english := range []bool{false, true} {
				label := "简体中文"
				if english {
					label = "English"
				}
				button := ui.Button(label).Height(34).Width((width - 4) / 2).PadX(2).FontSize(scaled(12))
				if english == w.english {
					button.Background(paintColors().selectedBG).Color(paintColors().blue)
				} else {
					button.Outline()
				}
				if button.Clicked() && english != w.english {
					w.setLanguage(english)
				}
			}
		})
	})
}
