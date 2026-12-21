package workbench

import (
	"slices"
	"strconv"
	"strings"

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
	if m.Item("Cherry-pick").Icon(commitIcon).Disabled(w.writing || w.nav.data.pick != "").Clicked() {
		ids := []string{c.ID}
		if selection := h.list.Selection; selection.Has(h.positions[c.ID]) && selection.Len() > 1 {
			// Both date-order and topo-order place children before their parents.
			indices := slices.Sorted(selection.All())
			ids = nil
			for _, index := range slices.Backward(indices) {
				ids = append(ids, h.commits[index].ID)
			}
		}
		h.action.start("Pick", h.repo, strings.Join(ids, " "))
		if len(ids) == 1 && len(c.Parents) > 1 {
			h.action.parents = c.Parents
			h.action.loading = false
		}
	}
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
}

func (h *historyPage) pickControls(w *workspace) {
	id := w.nav.data.pick
	if ui.Button("Cherry-pick  " + shortID(id)).Ghost().Height(24).PadX(5).Color(paintColors().amber).Tooltip(w.tr("打开工作区，解决并暂存冲突")).Clicked() {
		h.openCommit(w)
	}
	ui.Spacer()
	for _, kind := range []string{"PickContinue", "PickSkip", "PickAbort"} {
		if ui.Button(w.tr(actions[kind].label)).Ghost().Height(24).PadX(6).Disabled(w.writing).Clicked() {
			h.action.start(kind, h.repo, id)
		}
	}
}

func (d *actionDialog) mainline(w *workspace) {
	choices := make([]int, len(d.parents)+1)
	for i := range choices {
		choices[i] = i
	}
	ui.Select(&d.draft.Mainline, choices, func(i int) string {
		if i == 0 {
			return w.tr("请选择主线父提交")
		}
		return w.tr("主线父提交 ") + strconv.Itoa(i) + "  " + shortID(d.parents[i-1])
	}).Label(w.tr("主线父提交")).FillWidth().Disabled(d.running || d.loading)
	if !d.running && !d.loading && d.draft.Mainline != d.lastMainline {
		d.lastMainline = d.draft.Mainline
		d.preview, d.err = history.Preview{}, nil
		d.loading = d.draft.Mainline > 0
	}
}

func (w *workspace) copyIDs(m *ui.MenuItems, id string) {
	if m.Item(w.tr("复制提交 ID")).Icon(copyIcon).Clicked() {
		w.copyText(id)
	}
	if m.Item(w.tr("复制短 ID")).Description(shortID(id)).Clicked() {
		w.copyText(shortID(id))
	}
}
