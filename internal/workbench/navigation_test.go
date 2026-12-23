package workbench

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
	"gitkite/internal/history"
)

func TestSidebarRelatedOpen(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "parent commit")
	linked := filepath.Join(t.TempDir(), "dev tree")
	git("worktree", "add", "-b", "topic", linked)
	canonical, err := filepath.EvalSymlinks(linked)
	if err != nil {
		t.Fatal(err)
	}
	linked = canonical
	source, childGit := menuRepo(t)
	childGit("commit", "--allow-empty", "-m", "module commit")
	const module = "deps/mod one"
	git("-c", "protocol.file.allow=always", "submodule", "add", "--", source, module)
	id, err := history.ResolveHead(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	git("update-index", "--add", "--cacheinfo", "160000", id, "deps/offline")
	if err := os.MkdirAll(filepath.Join(repo, "deps/offline"), 0755); err != nil {
		t.Fatal(err)
	}
	git("commit", "-m", "add modules")
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	waitLabel(t, s, "子模块")
	parent := w.projectTab
	if !w.nav.groups[worktreeGroup].collapsed || !w.nav.groups[moduleGroup].collapsed {
		t.Fatal("related groups initially expanded")
	}
	clickLabel(t, s, "工作树")
	clickLabel(t, s, filepath.Base(repo)+" · main")
	clickLabel(t, s, "子模块")
	waitLabel(t, s, "未检出")
	clickLabel(t, s, "deps/offline")
	if w.projectTab != parent || len(w.tabs) != 1 || w.nav.opening != nil {
		t.Fatal("current or unavailable row opened a tab")
	}
	clickLabel(t, s, "dev tree · topic")
	waitBranch(t, s, "topic")
	if !samePath(w.current.path, linked) || len(w.tabs) != 2 {
		t.Fatalf("worktree opened %q, tabs=%d", w.current.path, len(w.tabs))
	}
	clickLabel(t, s, "工作树")
	clickLabel(t, s, filepath.Base(repo)+" · main")
	waitBranch(t, s, "main")
	if w.projectTab != parent || len(w.tabs) != 2 {
		t.Fatal("parent tab was not reused")
	}
	// A stale row must not fall back to opening a second copy of the parent.
	marker := filepath.Join(repo, module, ".git")
	if err := os.Rename(marker, marker+"-saved"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, module)
	waitLabel(t, s, "无法打开仓库")
	if w.projectTab != parent || len(w.tabs) != 2 {
		t.Fatal("deinitialized submodule opened a tab")
	}
	if err := os.Rename(marker+"-saved", marker); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, module)
	waitLabel(t, s, "module commit")
	if !samePath(w.current.path, filepath.Join(repo, module)) || len(w.tabs) != 3 {
		t.Fatalf("submodule opened %q, tabs=%d", w.current.path, len(w.tabs))
	}
}

func TestSidebarRelatedSearch(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.nav.setData(navigationData{
		checkout: history.Checkout{Branch: "main"},
		refs:     history.References{Local: []history.Reference{{Name: "topic", ID: "base"}}},
		worktrees: []history.RelatedRepo{
			{Path: "sample", Label: "sample · main", Current: true, Available: true},
			{Path: filepath.Join("draft", "linked"), Label: "linked · dev", Available: true},
		},
		modules: []history.RelatedRepo{{Path: "sample/draft/lib", Label: "draft/lib"}, {Path: "sample/other", Label: "other"}},
	})
	w.history = w.historyView([]history.Commit{{ID: "tip", Subject: "tip commit"}, {ID: "base", Subject: "base commit"}}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	clickLabel(t, s, "topic")
	clickLabel(t, s, "子模块")
	clickLabel(t, s, "筛选引用")
	if err := s.Type("DRAFT/"); err != nil {
		t.Fatal(err)
	}
	for i, label := range map[int]string{worktreeGroup: "linked · dev", moduleGroup: "draft/lib"} {
		waitLabel(t, s, label)
		if got := len(w.nav.groups[i].matching); got != 1 {
			t.Fatalf("%s matches = %d", label, got)
		}
	}
	for range len("DRAFT/") {
		if err := s.Keys("backspace"); err != nil {
			t.Fatal(err)
		}
	}
	if !w.nav.groups[worktreeGroup].collapsed || w.nav.groups[moduleGroup].collapsed || len(w.nav.groups[moduleGroup].matching) != 2 {
		t.Fatal("clearing search lost group state")
	}
	if w.nav.browsing != "本地分支topic" || w.hist.selected().ID != "base" {
		t.Fatal("search changed the selected branch or commit")
	}
}

func TestSidebarRelatedFailure(t *testing.T) {
	for _, failed := range []int{worktreeGroup, moduleGroup} {
		w := newWorkspace("", "test", "")
		w.current.path = "sample"
		data := navigationData{
			checkout: history.Checkout{Branch: "main"},
			refs:     history.References{Local: []history.Reference{{Name: "topic", ID: "base"}}},
		}
		other := history.RelatedRepo{Label: "available row", Path: "local", Available: true}
		if failed == worktreeGroup {
			data.worktreeErr, data.modules = context.DeadlineExceeded, []history.RelatedRepo{other}
		} else {
			data.moduleErr, data.worktrees = context.DeadlineExceeded, []history.RelatedRepo{other}
		}
		w.nav.setData(data)
		w.history = w.historyView([]history.Commit{{ID: "tip", Subject: "first"}, {ID: "base", Subject: "second"}}, func(context.Context, string, string) (history.Detail, error) {
			return history.Detail{}, nil
		})
		s := openSession(t, w)
		waitLabel(t, s, "读取失败")
		clickLabel(t, s, "topic")
		clickLabel(t, s, "全部展开引用")
		waitLabel(t, s, "available row")
		waitBranch(t, s, "main")
		if w.nav.groups[failed].readErr == nil || w.nav.browsing != "本地分支topic" || w.hist.selected().ID != "base" {
			t.Fatalf("failed group %d affected navigation", failed)
		}
	}
}

func TestSidebarRelatedShortWindow(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.nav.setData(navigationData{
		refs: history.References{
			Local:  []history.Reference{{Name: "local-one", ID: "tip"}},
			Remote: []history.Reference{{Name: "remote-one", ID: "tip"}},
			Tags:   []history.Reference{{Name: "tag-one", ID: "tip"}},
		},
		stashes:   []history.Reference{{Name: "stash-one", ID: "tip"}},
		worktrees: []history.RelatedRepo{{Label: "tree-one", Path: "sample"}},
		modules:   []history.RelatedRepo{{Label: "module-one", Path: "sample/deps"}},
	})
	w.history = w.historyView([]history.Commit{{ID: "tip", Subject: "test"}}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "展开左栏")
	clickLabel(t, s, "全部展开引用")
	visible := func(name string) {
		t.Helper()
		hit, err := s.Locate(name)
		if err != nil || hit.Bounds.Y < titleHeight || hit.Bounds.Bottom() > 510-28 {
			t.Fatalf("%s clipped: %v, %v", name, hit.Bounds, err)
		}
	}
	visible("local-one")
	visible("remote-one")
	visible("tag-one")
	if err := s.Scroll(gfx.ScrollEvent{X: 90, Y: 205, DeltaY: 380, Precise: true}); err != nil {
		t.Fatal(err)
	}
	visible("stash-one")
	visible("tree-one")
	visible("module-one")
	clickLabel(t, s, "子模块")
	if !w.nav.groups[moduleGroup].collapsed {
		t.Fatal("last header unreachable")
	}
	clickLabel(t, s, "全部展开引用")
	clickLabel(t, s, "全部折叠引用")
	for i := range w.nav.groups {
		visible(w.nav.groups[i].title)
	}
}
