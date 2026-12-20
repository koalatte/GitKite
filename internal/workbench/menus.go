package workbench

import (
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type comparison struct {
	base, target, name, selection string
	stash                         bool
}

func shortID(id string) string { return id[:min(8, len(id))] }

func (h *historyPage) endComparison() {
	h.closeDiff()
	h.comparison = nil
}

func (h *historyPage) compareMenu(w *workspace, m *ui.MenuItems, target, name string) {
	head := w.nav.headID(h.commits)
	if m.Item(w.tr("与 HEAD 比较")).Icon(branchIcon).Disabled(head == "" || head == target || target == "").Clicked() {
		w.commit.active = false
		h.closeDiff()
		h.comparison = &comparison{base: head, target: target, name: name, selection: h.selected().ID}
		w.hideDetail = false
		ui.CurrentFrame().RequestRelayout()
	}
}

func (h *historyPage) jumpMenu(w *workspace, m *ui.MenuItems, label string, ids []string) {
	switch len(ids) {
	case 0:
		return
	case 1:
		if m.Item(label).Icon(locateIcon).Description(shortID(ids[0])).Clicked() {
			h.locate(ids[0], w)
		}
	default:
		m.Sub(label, func(sub *ui.MenuItems) {
			for _, id := range ids {
				item := sub.Item(shortID(id))
				if index, ok := h.positions[id]; ok {
					item.Description(h.commits[index].Subject)
				}
				if item.Clicked() {
					h.locate(id, w)
				}
			}
		})
	}
}

func (h *historyPage) commitMenu(w *workspace, m *ui.MenuItems, c history.Commit) {
	if m.Item(w.tr("查看提交详情")).Icon(rightIcon).Clicked() {
		w.hideDetail = false
		h.locate(c.ID, w)
		h.panel.showMetadata = true
	}
	h.compareMenu(w, m, c.ID, shortID(c.ID))
	h.jumpMenu(w, m, w.tr("跳转到父提交"), c.Parents)
	h.jumpMenu(w, m, w.tr("跳转到子提交"), h.children[c.ID])
	m.Separator()
	w.copyIDs(m, c.ID)
	if m.Item(w.tr("复制提交说明")).Clicked() {
		w.copyText(c.Subject)
	}
	if c.Author != "" && m.Item(w.tr("复制作者")).Clicked() {
		w.copyText(c.Author)
	}
	if c.Email != "" && m.Item(w.tr("复制邮箱")).Clicked() {
		w.copyText(c.Email)
	}
	if c.Refs != "" && m.Item(w.tr("复制引用列表")).Clicked() {
		w.copyText(c.Refs)
	}
	w.avatarMenu(m, c.Email)
}

func (w *workspace) copyIDs(m *ui.MenuItems, id string) {
	if m.Item(w.tr("复制提交 ID")).Icon(copyIcon).Clicked() {
		w.copyText(id)
	}
	if m.Item(w.tr("复制短 ID")).Description(shortID(id)).Clicked() {
		w.copyText(shortID(id))
	}
}
