package workbench

import "github.com/vivaui/viva/ui"

func (w *workspace) settingsView() {
	ui.Modal(&w.settingsOpen, "设置", ui.ModalSpec{Width: 480}, func() {
		ui.Column().FillWidth().Gap(14).Children(func() {
			ui.Text("作者头像").Bold().Color(blue).FontSize(13)
			online := w.avatars.online
			if ui.Switch(&online, "自动加载作者头像").Changed() {
				if err := w.avatars.toggleOnline(); err != nil {
					w.messages.Show("头像设置保存失败", err.Error(), ui.ToastError)
				}
				ui.CurrentFrame().RequestRelayout()
			}
			ui.Wrap("优先显示本地头像。联网时使用 GitHub 账号或 Gravatar 邮箱哈希，缺图时可通过 GitHub 仓库名和已推送的提交 ID 匹配作者。").FontSize(13).Muted()
		})
	}, func() {
		if ui.Button("完成").Primary().Clicked() {
			w.settingsOpen = false
		}
	})
}
