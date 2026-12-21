package workbench

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

type contentRequest struct {
	base, id, query string
	all             bool
	sequence        uint64
}

type contentSearch struct {
	searchBox
	key     contentRequest
	load    *ui.EffectState[map[string]bool, contentRequest]
	results *changeTree
	ready   bool
	err     error
}

func newContentSearch(repo string) contentSearch {
	return contentSearch{load: ui.NewEffectKeyed(func(ctx context.Context, key contentRequest) (map[string]bool, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(220 * time.Millisecond):
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if key.all {
			return history.MatchSnapshot(ctx, repo, key.id, key.query)
		}
		return history.MatchChanges(ctx, repo, key.base, key.id, key.query)
	})}
}

func (s *contentSearch) field(w *workspace, all bool) {
	ui.Row().Height(38).Shrink(0).PadX(8).Gap(4).Items(ui.Center).Children(func() {
		placeholder := w.tr("文件路径或增删行内容")
		if all {
			placeholder = w.tr("全部文件路径或文件内容")
		}
		field := ui.TextField(&s.query, w.tr("搜索提交内容"), placeholder).Icon(searchIcon).Width(0).Grow(1).Height(29).FontSize(scaled(12))
		if s.focus {
			field.RequestFocus()
			s.focus = false
		}
		if s.query != "" {
			field.Action(closeIcon, w.tr("清除内容搜索"))
			if field.ActionClicked() {
				s.query = ""
			}
		}
		if field.Shortcut(0, "escape") || tool(w.tr("关闭内容搜索"), closeIcon, true).Size(23, 23).Clicked() {
			s.toggle()
		}
	})
}

func (p *detailPanel) searchedFiles(w *workspace, source *changeTree, all bool) *changeTree {
	s := &p.search
	if s.open {
		s.field(w, all)
	}
	query := strings.TrimSpace(s.query)
	if query == "" {
		s.results, s.err, s.ready = nil, nil, false
		s.key = contentRequest{sequence: s.key.sequence}
		return source
	}
	if s.key.query != query || s.key.id != p.key.id || s.key.base != p.key.base || s.key.all != all {
		s.key = contentRequest{id: p.key.id, base: p.key.base, query: query, all: all, sequence: s.key.sequence + 1}
		s.ready, s.results, s.err = false, nil, nil
	}
	if !s.ready {
		ui.Effect(s.load, s.key)
		if paths, err, ok := s.load.Take(); ok {
			s.ready, s.err = true, err
			needle := strings.ToLower(query)
			var matches []history.Change
			for _, node := range source.leaves {
				file := *node.file
				if paths[file.Path] || strings.Contains(strings.ToLower(file.Path), needle) || strings.Contains(strings.ToLower(file.OldPath), needle) {
					matches = append(matches, file)
				}
			}
			s.results = newChangeTree(matches)
			if n := source.selected; n != nil {
				s.results.selectPath(n.file.Path)
			}
		}
	}
	if !s.ready {
		ui.Text(w.tr("正在搜索文件…")).Pad(10).Muted()
		return nil
	}
	ui.Row().PadX(12).Height(24).Shrink(0).Items(ui.Center).Children(func() {
		if s.err != nil {
			ui.Text(w.tr("内容搜索失败，仅显示路径匹配")).FontSize(scaled(12)).Color(paintColors().amber).Ellipsis()
			if ui.Button(w.tr("重试搜索")).Ghost().Height(22).Clicked() {
				s.key.sequence++
				s.ready = false
			}
		} else {
			ui.Text(fmt.Sprintf(w.tr("匹配 %d 个文件"), len(s.results.leaves))).FontSize(scaled(12)).Muted()
		}
	})
	if len(s.results.leaves) == 0 {
		return nil
	}
	return s.results
}

func (t *changeTree) selectPath(path string) {
	for _, node := range t.leaves {
		if node.file.Path == path {
			t.selected = node
			return
		}
	}
}
