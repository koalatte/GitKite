package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

// Exercise the real Git reader and the virtual list together without a display.
func TestHistoryWithTwoBranches(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		base := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + repo}
		if out, err := exec.Command("git", append(base, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "base")
	git("switch", "-c", "topic")
	git("commit", "--allow-empty", "-m", "topic-change")
	git("switch", "main")
	git("commit", "--allow-empty", "-m", "trunk-change")
	git("merge", "--no-ff", "-m", "join", "topic")
	git("update-ref", "refs/remotes/origin/topic", "topic")
	git("tag", "-a", "v1.0", "HEAD~2", "-m", "base version")
	file := filepath.Join(repo, "check.txt")
	if err := os.WriteFile(file, []byte("staged"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "check.txt")
	if err := os.WriteFile(file, []byte("working"), 0600); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		t.Helper()
		var result strings.Builder
		for _, args := range [][]string{{"symbolic-ref", "HEAD"}, {"rev-parse", "HEAD"}, {"ls-files", "--stage"}} {
			out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...).Output()
			if err != nil {
				t.Fatal(err)
			}
			result.Write(out)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return result.String() + string(data)
	}
	before := state()
	commits, err := history.Read(context.Background(), repo)
	if err != nil || len(commits) != 4 || len(commits[0].Parents) != 2 {
		t.Fatalf("merge: %v %v", commits, err)
	}
	w := newWorkspace(repo, "test", "")
	session := openSession(t, w)
	waitLabel(t, session, "topic-change")
	waitLabel(t, session, "没有文件变更")
	waitLabel(t, session, "test@example.invalid")
	waitLabel(t, session, "本地分支")
	waitLabel(t, session, "远端分支")
	waitLabel(t, session, "标签")
	waitBranch(t, session, "main")
	clickLabel(t, session, "全部展开引用")
	for _, ref := range []string{"topic", "v1.0", "origin/topic"} {
		if err := session.ClickLabel(ref); err != nil {
			t.Fatal(err)
		}
		want := "topic-change"
		if ref == "v1.0" {
			want = "base"
		}
		for _, commit := range commits {
			if commit.Subject == want {
				waitLabel(t, session, commit.ID)
			}
		}
		waitBranch(t, session, "main")
	}
	if after := state(); before != after {
		t.Fatalf("navigation changed repository: %q -> %q", before, after)
	}
}

func TestGraphKeepsAuthorAvatars(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	commits := []history.Commit{
		{ID: "main", Subject: "first", Author: "Ava", Parents: []string{"base"}},
		{ID: "topic", Subject: "second", Author: "李明", Refs: "origin/topic", Parents: []string{"base"}},
		{ID: "base", Subject: "third", Author: "mia"},
	}
	w.history = w.historyView(commits, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	for _, width := range []int{1120, 540, 1600} {
		if err := s.Resize(width, 740); err != nil {
			t.Fatal(err)
		}
		positions := make(map[string]gfx.Rect)
		snapshot := s.Snapshot()
		for _, label := range snapshot.Labels {
			if prev, ok := positions[label.Value]; !ok || label.Bounds.X < prev.X {
				positions[label.Value] = label.Bounds
			}
		}
		for _, item := range []struct {
			initial string
			commit  history.Commit
			lane    int
		}{{"李", commits[1], 1}, {"M", commits[2], 0}} {
			initial, subject := item.initial, item.commit.Subject
			avatar, message := positions[initial], positions[subject]
			if avatar.Width <= 0 || avatar.X+avatar.Width > message.X || avatar.Y > message.Y+message.Height || avatar.Y+avatar.Height < message.Y {
				t.Errorf("width %d: graph avatar %q at %v missing or misaligned with %q at %v", width, initial, avatar, subject, message)
			}
			accent := gfx.RGB24(darkPalette[item.lane])
			filled, edge := false, false
			var ring, connector gfx.Rect
			for _, p := range snapshot.Primitives {
				if p.Bounds.Y == avatar.Y+2 && p.Radius == 9 && p.Color == accent.Mix(gfx.RGB24(0xffffff), 0.35) {
					filled = true
				}
				if p.Bounds.Y == avatar.Y && p.Radius == 11 && p.Color == accent {
					ring = p.Bounds
				}
				if p.Bounds.Y == avatar.Y+11 && p.Bounds.Height == 1 && p.Color == accent.WithAlpha(0.45) {
					connector = p.Bounds
				}
				if p.Bounds.Y == avatar.Y && p.Bounds.Width == 2 && p.Bounds.Height == 22 &&
					p.Bounds.Right() <= message.X && p.Bounds.X > avatar.X && p.Color == accent {
					edge = true
				}
			}
			if !filled || ring.Width != 22 || !edge || (connector.Width > 0) != (item.commit.Refs != "") {
				t.Errorf("width %d: avatar %q fill=%t, ring=%v, lane edge=%t, connector=%v", width, initial, filled, ring, edge, connector)
			}
			if connector.Width > 0 && (connector.X >= ring.X || connector.Right() != ring.X+11) {
				t.Errorf("connector %v missed node %v", connector, ring)
			}
		}
	}
	clickLabel(t, s, "second")
	for _, p := range s.Snapshot().Primitives {
		if p.Radius == 15 && p.Bounds.Width == 30 && p.Color == gfx.RGB24(darkPalette[1]).Mix(gfx.RGB24(0xffffff), 0.35) {
			return
		}
	}
	t.Error("detail avatar did not follow the selected lane")
}

func TestConsecutiveMergeNodes(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.history = w.historyView([]history.Commit{
		{ID: "merge-2", Subject: "latest merge", Author: "Rae", Parents: []string{"merge-1", "topic-2"}},
		{ID: "merge-1", Subject: "earlier merge", Author: "Rae", Parents: []string{"base", "topic-1"}},
		{ID: "base", Subject: "base commit", Author: "Rae"},
	}, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	for _, subject := range []string{"latest merge", "earlier merge"} {
		clickLabel(t, s, subject)
		selected, err := s.Locate(subject)
		if err != nil {
			t.Fatal(err)
		}
		var dots, outlines int
		for _, p := range s.Snapshot().Primitives {
			if p.Color == gfx.RGB24(darkPalette[0]) && p.Bounds.Width == 22 && p.Radius == 11 {
				dots++
			}
			if p.Color == darkColors.ink && p.Radius == 13 && p.Bounds.Y+13 == selected.Bounds.Y+rowHeight/2 {
				outlines++
			}
		}
		if dots != 3 || outlines != 1 {
			t.Errorf("%s: got %d avatar nodes and %d selection outlines", subject, dots, outlines)
		}
	}
}

func TestSidebarSearchAndRange(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	commits := make([]history.Commit, 80)
	for i := range commits {
		commits[i] = history.Commit{ID: fmt.Sprintf("id-%d", i), Subject: fmt.Sprintf("row %d", i)}
	}
	w.history = w.historyView(commits, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	w.nav.setData(navigationData{checkout: history.Checkout{Branch: "main"}, refs: history.References{Local: []history.Reference{{Name: "main", ID: "id-0"}, {Name: "feature/cache", ID: "id-70"}, {Name: "feature/old", ID: "missing"}}}})
	s := openSession(t, w)
	click := func(name string) {
		t.Helper()
		if err := s.ClickLabel(name); err != nil {
			t.Fatal(err)
		}
	}
	click("feature/cache")
	waitLabel(t, s, "id-70")
	waitLabel(t, s, "row 70")
	click("feature/old")
	waitLabel(t, s, "目标超出已加载范围")
	waitLabel(t, s, "id-70")
	waitLabel(t, s, "row 70")
	click("收起左栏")
	click("展开左栏")
	waitLabel(t, s, "row 70")
	click("本地分支")
	click("筛选引用")
	if err := s.Type("CACHE"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "feature/cache")
	for _, label := range s.Snapshot().Labels {
		if label.Value == "feature/old" {
			t.Fatal("unmatched reference visible")
		}
	}
	if err := s.Resize(540, 660); err != nil {
		t.Fatal(err)
	}
	click("展开左栏")
	waitLabel(t, s, "feature/cache")
}

func TestSidebarDefaultGroups(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.nav.setData(navigationData{
		checkout: history.Checkout{Branch: "main"},
		refs: history.References{
			Local:  []history.Reference{{Name: "main", ID: "tip"}},
			Remote: []history.Reference{{Name: "origin/draft", ID: "tip"}},
			Tags:   []history.Reference{{Name: "draft-tag", ID: "tip"}},
		},
		stashes: []history.Reference{{Name: "draft-stash", ID: "tip"}},
	})
	w.history = w.historyView([]history.Commit{{ID: "tip", Subject: "test"}}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	s := openSession(t, w)
	visible := func(name string, want bool) {
		t.Helper()
		_, err := s.Locate(name)
		if (err == nil) != want {
			t.Fatalf("%s visible = %v, want %v", name, err == nil, want)
		}
	}
	visible("main", true)
	for _, name := range []string{"origin/draft", "draft-tag", "draft-stash"} {
		visible(name, false)
	}
	clickLabel(t, s, "标签")
	clickLabel(t, s, "筛选引用")
	if err := s.Type("draft"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"origin/draft", "draft-tag", "draft-stash"} {
		visible(name, true)
	}
	for range len("draft") {
		if err := s.Keys("backspace"); err != nil {
			t.Fatal(err)
		}
	}
	visible("main", true)
	visible("origin/draft", false)
	visible("draft-tag", true)
	visible("draft-stash", false)
}

func TestSidebarGroupActions(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	refs := history.References{Tags: []history.Reference{{Name: "v1", ID: "first"}}}
	for i := range 40 {
		refs.Local = append(refs.Local, history.Reference{Name: fmt.Sprintf("local-%02d", i), ID: "same"})
		refs.Remote = append(refs.Remote, history.Reference{Name: fmt.Sprintf("origin/topic/%02d", i), ID: "first"})
	}
	w.nav.setData(navigationData{checkout: history.Checkout{Branch: "local-38"}, refs: refs})
	w.history = w.historyView([]history.Commit{{ID: "first", Subject: "other"}, {ID: "same", Subject: "shared tip"}}, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	waitLabel(t, s, "贮藏")
	if _, err := s.Locate("全部折叠引用"); err == nil {
		t.Fatal("expected one toggle when only local branches are expanded")
	}
	clickLabel(t, s, "全部展开引用")
	waitLabel(t, s, "origin/topic")
	if _, err := s.Locate("origin/topic/00"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Locate("全部展开引用"); err == nil {
		t.Fatal("expand button still visible after expanding all references")
	}
	clickLabel(t, s, "origin/topic/")
	clickLabel(t, s, "全部展开引用")
	if _, err := s.Locate("origin/topic/00"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "全部折叠引用")
	for _, name := range []string{"local-00", "origin/topic", "v1"} {
		if _, err := s.Locate(name); err == nil {
			t.Fatalf("%s still visible", name)
		}
	}
	clickLabel(t, s, "远端分支")
	waitLabel(t, s, "origin/topic")
	if _, err := s.Locate("origin/topic/00"); err == nil {
		t.Fatal("directory still expanded")
	}
	clickLabel(t, s, "筛选引用")
	if err := s.Type("topic"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "origin/topic/00")
	clickLabel(t, s, "定位当前分支")
	waitLabel(t, s, "same")
	if _, err := s.Locate("local-38"); err != nil || w.nav.query != "" || w.nav.browsing != "本地分支local-38" {
		t.Fatalf("locate: %v %q %q", err, w.nav.query, w.nav.browsing)
	}
}

func TestSidebarDetachedWithStashFailure(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.nav.setData(navigationData{
		checkout: history.Checkout{DetachedID: "abcd"}, detachedID: "abcdef",
		refs:     history.References{Local: []history.Reference{{Name: "main", ID: "abcdef"}}},
		stashErr: context.DeadlineExceeded,
	})
	commits := []history.Commit{{ID: "first", Subject: "tip"}, {ID: "abcdef", Subject: "base"}}
	w.history = w.historyView(commits, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	waitLabel(t, s, "读取失败")
	waitBranch(t, s, "分离 HEAD  abcd")
	clickLabel(t, s, "定位当前分支")
	waitLabel(t, s, "abcdef")
	if w.nav.browsing != "" {
		t.Fatalf("detached HEAD selected a branch: %q", w.nav.browsing)
	}
}

func TestSidebarStashPreview(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + repo}
		data, err := exec.CommandContext(t.Context(), "git", append(flags, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(data))
		}
		return string(data)
	}
	git("init", "-b", "main")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "note.txt"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("base")
	git("add", "--", "note.txt")
	git("commit", "-m", "base version")
	write("older text")
	git("stash", "push", "-m", "草稿")
	write("newest text")
	git("stash", "push", "-m", "review")
	write("index")
	git("add", "--", "note.txt")
	write("working")
	state := func() string {
		return git("symbolic-ref", "HEAD") + git("rev-parse", "HEAD") + git("ls-files", "--stage") + git("diff", "--", "note.txt") + git("stash", "list", "--format=%H %gs")
	}
	before := state()
	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	waitBranch(t, s, "main")
	clickLabel(t, s, "贮藏")
	waitLabel(t, s, "stash@{0}  On main: review")
	// The current worktree is also a non-empty, initially collapsed group.
	clickLabel(t, s, "全部展开引用")
	waitLabel(t, s, filepath.Base(repo)+" · main")
	clickLabel(t, s, "全部折叠引用")
	if _, err := s.Locate("stash@{1}  On main: 草稿"); err == nil {
		t.Fatal("stash still visible after collapse")
	}
	clickLabel(t, s, "全部展开引用")
	waitLabel(t, s, "stash@{1}  On main: 草稿")
	clickLabel(t, s, "筛选引用")
	if err := s.Type("草稿"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Locate("stash@{0}  On main: review"); err == nil {
		t.Fatal("filter still shows newest stash")
	}
	clickLabel(t, s, "stash@{1}  On main: 草稿")
	waitLabel(t, s, "贮藏详情")
	waitLabel(t, s, "note.txt")
	clickLabel(t, s, "note.txt")
	waitLabel(t, s, "+older text")
	for range 2 {
		if err := s.Keys("escape"); err != nil {
			t.Fatal(err)
		}
	}
	waitLabel(t, s, "提交详情")
	if after := state(); after != before {
		t.Fatalf("preview changed repository: %q -> %q", before, after)
	}
}

func TestDetailFollowsSelection(t *testing.T) {
	commits := []history.Commit{
		{ID: "first-id", Subject: "earlier"},
		{ID: "second-id", Subject: "latest", Refs: "origin/topic", Author: "Ada", Date: "2020-01-01"},
		{ID: "third-id", Subject: "other"},
	}
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	w := newWorkspace("", "test", "")
	w.current.path = "repo"
	w.history = w.historyView(commits, func(ctx context.Context, repo, id string) (history.Detail, error) {
		if repo != "repo" {
			return history.Detail{}, fmt.Errorf("wrong repo %s", repo)
		}
		switch id {
		case "first-id":
			close(started)
			defer close(done)
			select {
			case <-release:
			case <-t.Context().Done():
				return history.Detail{}, t.Context().Err()
			}
			if ctx.Err() == nil {
				t.Error("obsolete request was not canceled")
			}
			return history.Detail{Body: "obsolete"}, nil
		case "second-id":
			return history.Detail{Body: strings.Repeat("description ", 17), Files: []history.Change{{Path: "src/new.go", Added: 7}}, Added: 7}, nil
		default:
			return history.Detail{}, context.DeadlineExceeded
		}
	})
	s := openSession(t, w)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first detail did not start")
	}
	click := func(label string) {
		t.Helper()
		if err := s.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	click("latest")
	waitLabel(t, s, "new.go")
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("obsolete detail did not finish")
	}
	click("展开说明")
	waitLabel(t, s, "收起说明")
	click("收起说明")
	waitLabel(t, s, "second-id")
	waitLabel(t, s, "+7")
	for _, width := range []int{1120, 540, 1440} {
		if err := s.Resize(width, 740); err != nil {
			t.Fatal(err)
		}
		var list, file gfx.Rect
		for _, label := range s.Snapshot().Labels {
			switch label.Value {
			case "obsolete":
				t.Fatal("stale detail replaced current selection")
			case "other":
				list = label.Bounds
			case "new.go":
				file = label.Bounds
			}
		}
		if list.Width <= 0 || file.Width <= 0 || file.X+file.Width > float32(width) || file.Y+file.Height > 740 || (width >= 840 && file.X < list.X+list.Width) || (width < 840 && file.Y < list.Y+list.Height) {
			t.Fatalf("width %d: list %v file %v", width, list, file)
		}
	}
	click("other")
	waitLabel(t, s, "读取变更失败")
	waitLabel(t, s, "third-id")
	for _, label := range s.Snapshot().Labels {
		if label.Value == "new.go" {
			t.Fatal("stale file after failure")
		}
	}
	click("latest")
	waitLabel(t, s, "new.go")
}

func TestDescriptionPreview(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	commits := []history.Commit{
		{ID: "fits", Subject: "compact"},
		{ID: "long", Subject: "multi-line"},
		{ID: "none", Subject: "empty"},
		{ID: "wrap", Subject: "variable width"},
	}
	bodies := map[string]string{
		"fits": strings.Repeat("i", 84),
		"long": "one\ntwo\nthree\nfour\nfive",
		"wrap": strings.Repeat("description ", 17),
	}
	w.history = w.historyView(commits, func(_ context.Context, _, id string) (history.Detail, error) {
		return history.Detail{Body: bodies[id], Files: []history.Change{{Path: id + ".go"}}}, nil
	})
	s := openSession(t, w)
	waitLabel(t, s, "fits.go")
	if _, err := s.Locate("展开说明"); err == nil {
		t.Fatal("description that fits should have no expand action")
	}
	clickLabel(t, s, "multi-line")
	waitLabel(t, s, "展开说明")
	clickLabel(t, s, "展开说明")
	waitLabel(t, s, "收起说明")
	clickLabel(t, s, "empty")
	waitLabel(t, s, "none.go")
	for _, label := range []string{"展开说明", "收起说明"} {
		if _, err := s.Locate(label); err == nil {
			t.Fatalf("empty description still shows %s", label)
		}
	}
	clickLabel(t, s, "multi-line")
	waitLabel(t, s, "展开说明")
	clickLabel(t, s, "variable width")
	waitLabel(t, s, "wrap.go")
	if err := s.Resize(1120, 880); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "展开说明")
	if err := s.Resize(1960, 880); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitFor(func(snapshot app.Snapshot) bool {
		for _, label := range snapshot.Labels {
			if label.Value == "展开说明" {
				return false
			}
		}
		return true
	}, time.Second); err != nil {
		t.Fatal("preview did not adapt to wider panel", err)
	}
	if err := s.Resize(540, 880); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "展开提交详情")
	if _, err := s.Locate("收起提交详情"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "description")
	waitLabel(t, s, "wrap.go")
}

func TestChangedFileTree(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	commits := []history.Commit{{ID: "first", Subject: "feature"}, {ID: "second", Subject: "cleanup"}}
	w.history = w.historyView(commits, func(_ context.Context, _, id string) (history.Detail, error) {
		if id == "second" {
			return history.Detail{Files: []history.Change{{Path: "src/core/other.go"}}}, nil
		}
		return history.Detail{Added: 9, Deleted: 2, Files: []history.Change{
			{Path: "README.md", Status: "A", Added: 3},
			{Path: "src/core/main.go", Status: "M", Added: 6, Deleted: 2},
			{Path: "src/logo.png", Status: "D", Binary: true},
			{Path: "cmd/entry.go", OldPath: "cmd/tool.go", Status: "R"},
		}}, nil
	})
	s := openSession(t, w)
	waitLabel(t, s, "更改了 4 个文件")
	click := func(label string) {
		t.Helper()
		if err := s.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	checkHidden := func(names ...string) {
		t.Helper()
		for _, label := range s.Snapshot().Labels {
			for _, name := range names {
				if label.Value == name {
					t.Fatalf("%q still visible", name)
				}
			}
		}
	}
	waitLabel(t, s, "main.go")
	click("全部折叠")
	checkHidden("core", "main.go", "entry.go", "logo.png")
	click("src")
	waitLabel(t, s, "core")
	checkHidden("main.go", "entry.go")
	click("全部展开")
	waitLabel(t, s, "main.go")
	click("全部折叠")
	checkHidden("core", "main.go", "entry.go", "logo.png")
	click("全部展开")
	waitLabel(t, s, "main.go")
	bounds := map[string]gfx.Rect{}
	for _, label := range s.Snapshot().Labels {
		bounds[label.Value] = label.Bounds
	}
	if bounds["src"].Width == 0 || bounds["src"].X >= bounds["core"].X || bounds["core"].X >= bounds["main.go"].X {
		t.Fatalf("expected nested folders, got src %v, core %v and file %v", bounds["src"], bounds["core"], bounds["main.go"])
	}
	waitLabel(t, s, "+6")
	waitLabel(t, s, "二进制")
	waitLabel(t, s, "entry.go")
	checkHidden("→ entry.go", "GO", "MD", "PNG")
	click("core")
	checkHidden("main.go", "+6")
	click("切换到列表视图")
	waitLabel(t, s, "src/core/")
	waitLabel(t, s, "main.go")
	waitLabel(t, s, "cmd/")
	waitLabel(t, s, "entry.go")
	checkHidden("core", "src", "→ entry.go", "GO", "MD", "PNG")
	click("切换到树形视图")
	waitLabel(t, s, "core")
	checkHidden("main.go", "+6")
	waitLabel(t, s, "entry.go")
	waitLabel(t, s, "+9")
	click("src")
	checkHidden("core", "logo.png")
	waitLabel(t, s, "README.md")
	click("src")
	waitLabel(t, s, "logo.png")
	checkHidden("main.go")
	click("core")
	waitLabel(t, s, "+6")
	click("src")
	click("cleanup")
	waitLabel(t, s, "other.go")
	checkHidden("cmd", "README.md", "logo.png")
}

func TestDetailRetry(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "repo"
	first := make(chan struct{}, 1)
	first <- struct{}{}
	w.history = w.historyView([]history.Commit{{ID: "id", Subject: "retry me"}}, func(context.Context, string, string) (history.Detail, error) {
		select {
		case <-first:
			return history.Detail{}, context.DeadlineExceeded
		default:
			return history.Detail{Files: []history.Change{{Path: "recovered.txt"}}}, nil
		}
	})
	s := openSession(t, w)
	waitLabel(t, s, "读取变更失败")
	if err := s.ClickLabel("重试"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "recovered.txt")
}

func openSession(t *testing.T, w *workspace) *headless.Session {
	t.Helper()
	session, err := headless.Open(w.windowConfig(ui.NewPage(w.page())), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestHistoryBackToTop(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	rows := make([]history.Commit, 100)
	for i := range rows {
		rows[i] = history.Commit{ID: fmt.Sprintf("id-%03d", i), Subject: fmt.Sprintf("change %03d", i)}
	}
	w.history = w.historyView(rows, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	s := openSession(t, w)
	for _, width := range []int{1440, 540} {
		if err := s.Resize(width, 740); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Locate("回到顶部"); err == nil {
			t.Fatal("button visible at the top")
		}
		if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 220, DeltaY: 38 * rowHeight, Precise: true}); err != nil {
			t.Fatal(err)
		}
		waitLabel(t, s, "change 041")
		clickLabel(t, s, "change 041")
		waitLabel(t, s, "id-041")
		if _, err := s.Locate("change 000"); err == nil {
			t.Fatal("first row still visible after scrolling")
		}
		clickLabel(t, s, "回到顶部")
		waitLabel(t, s, "change 000")
		waitLabel(t, s, "id-041")
		if _, err := s.Locate("回到顶部"); err == nil {
			t.Fatal("button still visible after returning")
		}
	}
}

func checkLanes(t *testing.T, h *historyPage, first, last, total int) {
	t.Helper()
	if h.first+1 != first || h.first+h.count != last || h.lanes != total {
		t.Fatalf("visible lanes %d–%d / %d, want %d–%d / %d", h.first+1, h.first+h.count, h.lanes, first, last, total)
	}
}

func TestWideGraphKeepsCommitColumnsVisible(t *testing.T) {
	// Each branch tip reserves a lane until its parent is loaded.
	commits := make([]history.Commit, 90)
	for i := range commits {
		commits[i] = history.Commit{
			ID: fmt.Sprintf("tip-%d", i), Parents: []string{fmt.Sprintf("parent-%d", i)},
			Subject: fmt.Sprintf("summary %d", i), Author: "A. Developer", Date: "2026-01-10",
		}
	}
	w := newWorkspace("", "test", "")
	w.current.path = "wide"
	w.columns.showAuthor, w.columns.showDate = true, true
	h := w.newHistoryPage(commits, func(context.Context, string, string) (history.Detail, error) { return history.Detail{}, nil })
	w.history = func() { h.view(w) }
	s := openSession(t, w)
	height := 660
	checkWidth := func(width int, want ...string) {
		t.Helper()
		if err := s.Resize(width, height); err != nil {
			t.Fatal(err)
		}
		labels := s.Snapshot().Labels
		for _, text := range want {
			visible := false
			for _, label := range labels {
				b := label.Bounds
				if label.Value == text && b.Width > 0 && b.X >= 0 && b.X+b.Width <= float32(width) && b.Y >= 0 && b.Y+b.Height <= float32(height) {
					visible = true
					break
				}
			}
			if !visible {
				t.Errorf("window width %d: %q missing or outside viewport", width, text)
			}
		}
	}
	checkWidth(1120, "summary 1", "A. Developer", "2026-01-10")
	if _, err := s.Locate("提交历史垂直滚动条"); err != nil {
		t.Fatal(err)
	}
	checkWidth(540, "summary 1", "A. Developer", "2026-01-10")
	checkWidth(800, "summary 1", "A. Developer", "2026-01-10")
	checkWidth(1440, "summary 1", "summary 14", "A. Developer", "2026-01-10")
	// The 28px rows leave room for 17 full commits above the graph scrollbar.
	checkWidth(1440, "summary 16")
	height = 900
	checkWidth(1440, "summary 1", "summary 21", "A. Developer", "2026-01-10")
	height = 660
	w.columns.showAuthor, w.columns.showDate = false, false
	checkWidth(1440, "summary 1", "summary 14")
	checkLanes(t, h, 1, 13, 90)
	for _, label := range s.Snapshot().Labels {
		if strings.HasPrefix(label.Value, "轨道 ") {
			t.Fatalf("status bar still shows %q", label.Value)
		}
	}
	for _, name := range []string{"左移", "右移"} {
		if _, err := s.Locate(name); err == nil {
			t.Fatalf("obsolete button %s", name)
		}
	}
	bar, err := s.Locate("提交图水平滚动条")
	if err != nil {
		t.Fatal(err)
	}
	divider, err := s.Locate("调整提交图列宽")
	if err != nil || bar.Bounds.Right() != divider.Bounds.X || bar.Bounds.Width != 320 {
		t.Fatalf("graph bar %v misaligned with divider %v: %v", bar.Bounds, divider.Bounds, err)
	}
	if err := s.Click(bar.Bounds.X+bar.Bounds.Width-2, bar.Bounds.Y+4); err != nil {
		t.Fatal(err)
	}
	checkLanes(t, h, 14, 26, 90)
	if err := s.ClickLabel("summary 1"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "tip-1")
	checkLanes(t, h, 2, 14, 90)
	if err := s.Scroll(gfx.ScrollEvent{X: 410, Y: 220, DeltaY: 38 * rowHeight, Precise: true}); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "summary 40")
	if err := s.ClickLabel("summary 40"); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "tip-40")
	checkLanes(t, h, 29, 41, 90)
	checkWidth(540, "summary 40", "tip-40")
	checkLanes(t, h, 33, 41, 90)
	bar, err = s.Locate("提交图水平滚动条")
	if err != nil {
		t.Fatal(err)
	}
	b := bar.Bounds
	// Clicking the track pages left. Dragging the thumb reaches the first lane.
	if err := s.Click(b.X+2, b.Y+4); err != nil {
		t.Fatal(err)
	}
	checkLanes(t, h, 24, 32, 90)
	if err := s.Click(b.X+2, b.Y+4); err != nil {
		t.Fatal(err)
	}
	checkLanes(t, h, 15, 23, 90)
	if err := s.Press(b.X+40, b.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(b.X, b.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(b.X, b.Y+4); err != nil {
		t.Fatal(err)
	}
	checkLanes(t, h, 1, 9, 90)
}

func waitBranch(t *testing.T, s *headless.Session, want string) {
	t.Helper()
	if err := s.WaitFor(func(snapshot app.Snapshot) bool {
		branch, err := s.LocateNode("选择分支")
		if err != nil || branch.Bounds.Y < titleHeight {
			return false
		}
		for _, label := range snapshot.Labels {
			if label.Value == want && label.Bounds.X >= branch.Bounds.X && label.Bounds.Right() <= branch.Bounds.Right() &&
				label.Bounds.Y >= branch.Bounds.Y && label.Bounds.Bottom() <= branch.Bounds.Bottom() {
				return true
			}
		}
		return false
	}, 3*time.Second); err != nil {
		branch, _ := s.LocateNode("选择分支")
		for _, label := range s.Snapshot().Labels {
			if label.Bounds.Y >= titleHeight && label.Bounds.Y < titleHeight+50 && label.Bounds.X < 294 {
				t.Logf("%q at %v", label.Value, label.Bounds)
			}
		}
		t.Fatalf("waiting for branch %q in toolbar %v: %v", want, branch.Bounds, err)
	}
}

func waitLabel(t *testing.T, s *headless.Session, want string) {
	t.Helper()
	if err := s.WaitFor(func(snapshot app.Snapshot) bool {
		for _, label := range snapshot.Labels {
			if strings.Contains(label.Value, want) {
				return true
			}
		}
		return false
	}, 3*time.Second); err != nil {
		t.Fatalf("waiting for %q: %v", want, err)
	}
}

// paint shows a change a test made to the model without input, as a window frame would.
func paint(t *testing.T, s *headless.Session) {
	t.Helper()
	if err := s.Driver().Paint(); err != nil {
		t.Fatal(err)
	}
}

func TestChooseFolderOnceBeforeRepaint(t *testing.T) {
	w := newWorkspace("", "test", "")
	s := openSession(t, w)
	waitLabel(t, s, "打开本地仓库")
	first, _ := menuRepo(t)
	second, _ := menuRepo(t)
	for _, repo := range []string{first, second} {
		if err := s.Driver().QueueOpenDirectory(repo, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate a second delivery of the same action before the event finishes.
	w.choose()
	w.choose()
	if err := s.Resize(1121, 740); err != nil {
		t.Fatal(err)
	}
	waitLabel(t, s, "仓库还没有提交")
	if w.current.path != first || len(w.tabs) != 1 || w.sequence != 1 {
		t.Fatalf("one action opened %d tabs, selected %q, want only %q", len(w.tabs), w.current.path, first)
	}
	clickLabel(t, s, "选择其他仓库")
	waitLabel(t, s, filepath.Base(second))
	if w.current.path != second || len(w.tabs) != 2 {
		t.Fatalf("next action selected %q, want %q", w.current.path, second)
	}
}

func TestChooseFolderDuringRepaint(t *testing.T) {
	for _, result := range []string{"path", "error"} {
		t.Run(result, func(t *testing.T) {
			w := newWorkspace("", "test", "")
			stale := t.TempDir()
			active, _ := menuRepo(t)
			started := make(chan struct{}, 1)
			release := make(chan struct{})
			w.pickDirectory = ui.NewEffect[string, *folderRequest](func(ctx context.Context) (string, error) {
				started <- struct{}{}
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-release:
					if result == "error" {
						return "", fmt.Errorf("stale dialog error")
					}
					return stale, nil
				}
			})
			s := openSession(t, w)
			waitLabel(t, s, "打开本地仓库")
			clickLabel(t, s, "打开本地仓库")
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("folder picker did not start")
			}
			pending := w.choosing
			if handled, err := s.Driver().ShortcutChord(ui.Primary, 'o'); err != nil || !handled {
				t.Fatalf("open shortcut: handled=%v err=%v", handled, err)
			}
			if w.choosing != pending {
				t.Fatal("shortcut replaced the active picker")
			}
			w.open(active)
			close(release)
			if err := s.WaitFor(func(app.Snapshot) bool { return w.choosing == nil }, 3*time.Second); err != nil {
				t.Fatal(err)
			}
			waitLabel(t, s, "仓库还没有提交")
			if len(started) != 0 || len(w.tabs) != 1 || w.current.path != active || w.notice != "" {
				t.Fatalf("extra dialogs=%d tabs=%d path=%q notice=%q", len(started), len(w.tabs), w.current.path, w.notice)
			}
		})
	}
}

func TestHomeVersion(t *testing.T) {
	for _, tc := range []struct{ build, want string }{
		{"dev", "dev"},
		{"git-39805a12f5", "git-39805a12f5"},
		{"1.2.3", "v1.2.3"},
		{"v1.2.3", "v1.2.3"},
		{"0.0.4-beta.1+3.g39805a12f5", "v0.0.4-beta.1"},
	} {
		s := openSession(t, newWorkspace("", tc.build, ""))
		found := false
		for _, label := range s.Snapshot().Labels {
			if label.Value == tc.want {
				found = true
			}
			if strings.HasPrefix(label.Value, tc.want+"+") {
				t.Fatalf("home shows build metadata: %s", label.Value)
			}
		}
		if !found {
			t.Errorf("home version missing: %s", tc.want)
		}
	}
}

func TestHomeAndChooseFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "recent.json")
	w := newWorkspace("", "test", file)
	s := openSession(t, w)
	waitLabel(t, s, "打开本地仓库")
	if w.current.sequence != 0 {
		t.Fatal("opened repository on startup")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Driver().QueueOpenDirectory("", app.ErrCanceled))
	must(s.ClickLabel("打开本地仓库"))
	must(s.WaitFor(func(app.Snapshot) bool { return w.choosing == nil }, 3*time.Second))
	waitLabel(t, s, "打开本地仓库")
	repo := t.TempDir()
	must(s.Driver().QueueOpenDirectory(repo, nil))
	handled, err := s.Driver().ShortcutChord(ui.Primary, 'o')
	must(err)
	if !handled {
		t.Fatal("open shortcut was ignored")
	}
	waitLabel(t, s, "此文件夹不是 Git 仓库")
	if len(w.recent) != 0 {
		t.Fatal("recorded invalid folder")
	}
	must(exec.CommandContext(t.Context(), "git", "-C", repo, "init", "-b", "main").Run())
	must(s.ClickLabel("重试"))
	waitLabel(t, s, "仓库还没有提交")
	waitBranch(t, s, "main")
	must(s.ClickLabel("返回主页"))
	// Long temporary paths (especially on macOS) are ellipsized on screen.
	// The visible row must keep the full path as its actionable label.
	waitLabel(t, s, filepath.Base(repo))
	row, ok := s.Hit(repo)
	if !ok || row.Label != repo {
		t.Fatalf("recent repository button = %q, want %q", row.Label, repo)
	}
	if !slices.ContainsFunc(s.Snapshot().Labels, func(label app.Label) bool {
		prefix, clipped := strings.CutSuffix(label.Value, "…")
		return label.Value == repo || clipped && prefix != "" && strings.HasPrefix(repo, prefix)
	}) {
		t.Fatalf("recent repository path missing for %q", repo)
	}
	restored := newWorkspace("", "test", file)
	if len(restored.recent) != 1 || restored.recent[0] != repo {
		t.Fatalf("recent = %v", restored.recent)
	}
	must(s.ClickLabel(repo))
	waitLabel(t, s, "仓库还没有提交")
	must(s.ClickLabel("返回主页"))
	must(s.ClickLabel("清空记录"))
	waitLabel(t, s, "打开过的仓库会显示在这里")
	if len(newWorkspace("", "test", file).recent) != 0 {
		t.Fatal("recent paths survived clear")
	}
}

func openRepositoryFromDialog(t *testing.T, s *headless.Session, path string) {
	t.Helper()
	if err := s.Driver().QueueOpenDirectory(path, nil); err != nil {
		t.Fatal(err)
	}
	if handled, err := s.Driver().ShortcutChord(ui.Primary, 'o'); err != nil || !handled {
		t.Fatalf("open repository shortcut: handled=%v err=%v", handled, err)
	}
}

func TestRestoreRecentRepository(t *testing.T) {
	first, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "restored history")
	second, _ := menuRepo(t)
	file := filepath.Join(t.TempDir(), "recent.json")
	w := newWorkspace(first, "test", file)
	s := openSession(t, w)
	waitLabel(t, s, "restored history")
	openRepositoryFromDialog(t, s, second)
	waitLabel(t, s, "仓库还没有提交")
	clickLabel(t, s, "切换到 "+filepath.Base(first))
	waitLabel(t, s, "restored history")

	restored := newWorkspace("", "test", file)
	// GK-040: 无参数启动从 session.json 恢复全部已打开的仓库标签页，替代旧的仅恢复单个最近仓库预期。
	if restored.current.path != first || len(restored.tabs) != 2 || restored.tabs[1].current.path != second || !restored.tabs[1].deferred {
		t.Fatalf("restored %q with %d tabs (second deferred=%v)", restored.current.path, len(restored.tabs), len(restored.tabs) > 1 && restored.tabs[1].deferred)
	}
	rs := openSession(t, restored)
	waitLabel(t, rs, "restored history")
	clickLabel(t, rs, "切换到 "+filepath.Base(second))
	waitLabel(t, rs, "仓库还没有提交")
	explicit := newWorkspace(second, "test", file)
	waitLabel(t, openSession(t, explicit), "仓库还没有提交")
	if explicit.current.path != second || len(explicit.tabs) != 1 {
		t.Fatal("explicit path must take precedence")
	}
}

func TestRemoveRecentRepository(t *testing.T) {
	file := filepath.Join(t.TempDir(), "recent.json")
	missing := filepath.Join(t.TempDir(), "missing")
	first, _ := menuRepo(t)
	second, _ := menuRepo(t)
	paths := []string{missing, first, second}
	data, err := json.Marshal(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", file)
	s := openSession(t, w)
	waitLabel(t, s, "打开本地仓库")
	if !slices.Equal(w.recent, paths) || w.current.path != "" || len(w.tabs) != 1 {
		t.Fatalf("failed restore left %q and %v", w.current.path, w.recent)
	}
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "移除记录 "+first)
	if w.current.path != "" || !slices.Equal(w.recent, []string{missing, second}) {
		t.Fatalf("remove opened %q or changed other entries: %v", w.current.path, w.recent)
	}
	if _, err := os.Stat(filepath.Join(first, ".git")); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "移除记录 "+missing)
	restored := newWorkspace("", "test", file)
	if restored.current.path != second || !slices.Equal(restored.recent, []string{second}) {
		t.Fatalf("restart opened %q with %v", restored.current.path, restored.recent)
	}
	clickLabel(t, s, "移除记录 "+second)
	waitLabel(t, s, "打开过的仓库会显示在这里")
	if next := newWorkspace("", "test", file); next.current.path != "" || len(next.recent) != 0 {
		t.Fatal("last removal did not persist")
	}
}

func TestCoralLogoUsesRasterIcon(t *testing.T) {
	window, icon := kiteIcons()
	if window.Size != 512 || len(window.RGBA) != 512*512*4 || icon.ViewBox != 1 || icon.ViewHeight != 1 || icon.Bitmap == nil || icon.Bitmap.Width != 512 || icon.Bitmap.Height != 512 {
		t.Fatal("coral logo is incomplete")
	}
	picture, err := png.Decode(bytes.NewReader(kitePNG))
	if err != nil || picture.Bounds().Dx() != window.Size || picture.Bounds().Dy() != window.Size {
		t.Fatal("coral logo PNG must be a valid square icon")
	}
	if config := newWorkspace("", "test", "").config(); config.Icon.Size != window.Size {
		t.Fatal("window configuration is missing the coral logo")
	}
}

func TestDropCancelsPreviousRead(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	w := newWorkspace(first, "test", "")
	started := make(chan struct{})
	cancelled := make(chan struct{})
	w.load = ui.NewEffectKeyed(func(ctx context.Context, key request) ([]history.Commit, error) {
		if key.path == first {
			close(started)
			<-ctx.Done()
			close(cancelled)
			return []history.Commit{{ID: "old", Subject: "obsolete"}}, nil
		}
		return []history.Commit{{ID: "new", Subject: "latest"}}, nil
	})
	s := openSession(t, w)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first load did not start")
	}
	handled, err := s.Driver().Drop(gfx.FileDropEvent{Phase: gfx.FileDropDrop, X: 40, Y: 90, Paths: []string{second}})
	if err != nil || !handled {
		t.Fatalf("drop handled = %v, error = %v", handled, err)
	}
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("previous read not cancelled")
	}
	waitLabel(t, s, "latest")
	if len(w.recent) != 1 || w.recent[0] != second {
		t.Fatalf("recent = %v", w.recent)
	}
}

func TestNavigationFollowsRepository(t *testing.T) {
	for _, outcome := range []string{"success", "failure"} {
		t.Run(outcome, func(t *testing.T) {
			first, second := t.TempDir(), t.TempDir()
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			w := newWorkspace(first, "test", "")
			w.load = ui.NewEffectKeyed(func(context.Context, request) ([]history.Commit, error) {
				return nil, nil
			})
			w.loadNav = ui.NewEffectKeyed(func(ctx context.Context, key request) (navigationData, error) {
				if key.path == second {
					return navigationData{
						checkout:  history.Checkout{Branch: "new-main"},
						worktrees: []history.RelatedRepo{{Path: second, Label: "new-tree"}},
						modules:   []history.RelatedRepo{{Path: filepath.Join(second, "deps"), Label: "new-module"}},
					}, nil
				}
				close(started)
				defer close(done)
				select {
				case <-release:
				case <-t.Context().Done():
					return navigationData{}, t.Context().Err()
				}
				if ctx.Err() == nil {
					t.Error("previous navigation read not cancelled")
				}
				if outcome == "failure" {
					return navigationData{headErr: context.DeadlineExceeded, worktreeErr: context.DeadlineExceeded, moduleErr: context.DeadlineExceeded}, nil
				}
				return navigationData{
					checkout:  history.Checkout{Branch: "obsolete"},
					worktrees: []history.RelatedRepo{{Label: "old-tree"}},
					modules:   []history.RelatedRepo{{Label: "old-module"}},
				}, nil
			})
			s := openSession(t, w)
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("first navigation read did not start")
			}
			handled, err := s.Driver().Drop(gfx.FileDropEvent{Phase: gfx.FileDropDrop, X: 40, Y: 90, Paths: []string{second}})
			if err != nil || !handled {
				t.Fatalf("drop handled = %v, error = %v", handled, err)
			}
			waitBranch(t, s, "new-main")
			close(release)
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("previous navigation read did not finish")
			}
			if err := s.Resize(1200, 740); err != nil {
				t.Fatal(err)
			}
			waitLabel(t, s, second)
			waitBranch(t, s, "new-main")
			for i, name := range map[int]string{worktreeGroup: "new-tree", moduleGroup: "new-module"} {
				g := &w.nav.groups[i]
				if g.readErr != nil || len(g.rows) != 1 || g.rows[0].Name != name {
					t.Fatalf("stale %s: %+v, %v", g.title, g.rows, g.readErr)
				}
			}
		})
	}
}

func TestNavigationFailureKeepsHistory(t *testing.T) {
	w := newWorkspace("", "test", "")
	w.current.path = "sample"
	w.history = w.historyView([]history.Commit{{ID: "id", Subject: "visible commit"}}, func(context.Context, string, string) (history.Detail, error) {
		return history.Detail{}, nil
	})
	w.nav.setData(navigationData{headErr: context.DeadlineExceeded, refsErr: context.DeadlineExceeded})
	s := openSession(t, w)
	waitBranch(t, s, "分支信息读取失败")
	waitLabel(t, s, "引用读取失败")
	waitLabel(t, s, "visible commit")
}

func TestRecentSaveFailureKeepsRepositoryOpen(t *testing.T) {
	repo := t.TempDir()
	if err := exec.CommandContext(t.Context(), "git", "-C", repo, "init", "-b", "main").Run(); err != nil {
		t.Fatal(err)
	}
	// A directory in place of the settings file makes saving fail on every OS.
	w := newWorkspace(repo, "test", t.TempDir())
	s := openSession(t, w)
	waitLabel(t, s, "无法保存最近打开的仓库")
	waitLabel(t, s, "仓库还没有提交")
}
