package workbench

import (
	"path/filepath"

	"github.com/vivaui/viva/ui"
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

func (w *workspace) settingsView() {
	ui.Modal(&w.settingsOpen, w.tr("设置"), ui.ModalSpec{Width: 480}, func() {
		ui.Column().FillWidth().Gap(14).Children(func() {
			ui.Row().FillWidth().Items(ui.Center).Gap(8).Children(func() {
				ui.Text(w.tr("界面语言")).Bold().Color(blue).FontSize(13)
				ui.Spacer()
				for _, english := range []bool{false, true} {
					label := "简体中文"
					if english {
						label = "English"
					}
					button := ui.Button(label).Height(32).Width(96)
					if english == w.english {
						button.Primary()
					} else {
						button.Outline()
					}
					if button.Clicked() && english != w.english {
						w.setLanguage(english)
					}
				}
			})
			ui.Divider()
			ui.Text(w.tr("作者头像")).Bold().Color(blue).FontSize(13)
			w.avatarSwitch = w.avatars.online
			if ui.Switch(&w.avatarSwitch, w.tr("自动加载作者头像")).Changed() {
				if err := w.avatars.toggleOnline(); err != nil {
					w.messages.Show(w.tr("头像设置保存失败"), err.Error(), ui.ToastError)
				}
				ui.CurrentFrame().RequestRelayout()
			}
			ui.Wrap(w.tr("优先显示本地头像。联网时使用 GitHub 账号或 Gravatar 邮箱哈希，缺图时可通过 GitHub 仓库名和已推送的提交 ID 匹配作者。")).FontSize(13).Muted()
		})
	}, func() {
		if ui.Button(w.tr("完成")).Primary().Clicked() {
			w.settingsOpen = false
		}
	})
}
