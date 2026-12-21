package workbench

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
	"gitkite/internal/history"
)

func TestRestoreSessionTabsAndLazyLoad(t *testing.T) {
	first, gitFirst := menuRepo(t)
	gitFirst("commit", "--allow-empty", "-m", "first commit")
	second, gitSecond := menuRepo(t)
	gitSecond("commit", "--allow-empty", "-m", "second commit")
	invalid := t.TempDir()
	file := filepath.Join(t.TempDir(), "recent.json")

	w := newWorkspace(first, "test", file)
	s := openSession(t, w)
	waitLabel(t, s, "first commit")

	openRepositoryFromDialog(t, s, second)
	waitLabel(t, s, "second commit")

	// 无效目录不应被写入会话，也不应破坏已有会话。
	openRepositoryFromDialog(t, s, invalid)
	waitLabel(t, s, "此文件夹不是 Git 仓库")

	// 返回主页不应丢弃已打开的仓库标签。
	clickLabel(t, s, "新建标签页")
	waitLabel(t, s, "打开本地仓库")

	sessionPath := filepath.Join(filepath.Dir(file), "session.json")
	var stored tabSession
	raw, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored.Tabs, []string{first, second}) || stored.Active != 1 {
		t.Fatalf("saved session = %+v", stored)
	}

	// 重启后应仅加载当前激活的 second，first 保持延迟加载状态。
	restored := newWorkspace("", "test", file)
	var loaded []string
	restored.load = ui.NewEffectKeyed(func(ctx context.Context, key request) ([]history.Commit, error) {
		loaded = append(loaded, key.path)
		return key.order.Read(ctx, key.path)
	})
	if len(restored.tabs) != 2 || restored.current.path != second {
		t.Fatalf("restored %d tabs, active %q", len(restored.tabs), restored.current.path)
	}
	if !restored.tabs[0].deferred || restored.tabs[0].current.sequence != 0 {
		t.Fatalf("inactive tab was not deferred: %+v", restored.tabs[0])
	}
	rs := openSession(t, restored)
	waitLabel(t, rs, "second commit")
	if !slices.Equal(loaded, []string{second}) {
		t.Fatalf("expected only active repo loaded on startup, got %v", loaded)
	}

	// 不切换 first 直接触发会话保存时，必须仍保留未激活的 first。
	restored.saveSession()
	raw, err = os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored.Tabs, []string{first, second}) || stored.Active != 1 {
		t.Fatalf("deferred tab lost after save: %+v", stored)
	}

	// 切换到 first 后应触发延迟加载并更新激活索引。
	clickLabel(t, rs, "切换到 "+filepath.Base(first))
	waitLabel(t, rs, "first commit")
	if !slices.Equal(loaded, []string{second, first}) {
		t.Fatalf("expected first repo loaded on activation, got %v", loaded)
	}
	raw, err = os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Active != 0 {
		t.Fatalf("expected active=0 after switch, got %+v", stored)
	}

	// 关闭最后一个仓库标签后应保存空会话，重启停留在主页而不是回退 recent.json。
	other := restored.tabs[1]
	restored.closeOtherTabs(restored.tabs[0])
	if other.history != nil || other.diff != nil || restored.history == nil {
		t.Fatal("close others should only release inactive repositories")
	}
	raw, err = os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored.Tabs, []string{first}) || stored.Active != 0 {
		t.Fatalf("after closeOtherTabs: %+v", stored)
	}

	clickLabel(t, rs, "关闭 "+filepath.Base(first))
	waitLabel(t, rs, "打开本地仓库")
	empty := newWorkspace("", "test", file)
	if empty.current.path != "" || len(empty.tabs) != 1 {
		t.Fatalf("empty session should open home, got %q (%d tabs)", empty.current.path, len(empty.tabs))
	}
	if len(empty.recent) != 2 {
		t.Fatalf("closing tabs should not clear recent history: %v", empty.recent)
	}
}

func TestRestoreSessionFallback(t *testing.T) {
	valid, gitValid := menuRepo(t)
	gitValid("commit", "--allow-empty", "-m", "still alive")
	missingA := filepath.Join(t.TempDir(), "missing-a")
	missingB := filepath.Join(t.TempDir(), "missing-b")
	file := filepath.Join(t.TempDir(), "recent.json")
	sessionPath := filepath.Join(filepath.Dir(file), "session.json")

	// 部分失效：激活项 missingA 失败后，应自动切换到 valid 并保留提示，且从会话中剔除失效项。
	data, err := json.Marshal(tabSession{Tabs: []string{valid, missingA}, Active: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", file)
	s := openSession(t, w)
	waitLabel(t, s, "still alive")
	if len(w.tabs) != 1 || w.current.path != valid {
		t.Fatalf("expected fallback to %q, got %q (%d tabs)", valid, w.current.path, len(w.tabs))
	}
	if !strings.Contains(w.notice, "无法恢复上次的仓库 "+filepath.Base(missingA)) {
		t.Fatalf("expected missing repo notice, got %q", w.notice)
	}

	// 全部失效：最终应回退主页并显示提示，recent.json 保持原样。
	recentData, err := json.Marshal([]string{missingA, valid})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, recentData, 0600); err != nil {
		t.Fatal(err)
	}
	data, err = json.Marshal(tabSession{Tabs: []string{missingA, missingB}, Active: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	allBad := newWorkspace("", "test", file)
	bs := openSession(t, allBad)
	waitLabel(t, bs, "打开本地仓库")
	if !strings.Contains(allBad.notice, "无法恢复上次的仓库 "+filepath.Base(missingA)) {
		t.Fatalf("expected final missing notice, got %q", allBad.notice)
	}
	if !slices.Equal(allBad.recent, []string{missingA, valid}) {
		t.Fatalf("recent should be preserved, got %v", allBad.recent)
	}
}

func TestRestoreSessionDeduplicatesAndHandlesCase(t *testing.T) {
	first, gitFirst := menuRepo(t)
	gitFirst("commit", "--allow-empty", "-m", "dup first")
	second, gitSecond := menuRepo(t)
	gitSecond("commit", "--allow-empty", "-m", "dup second")
	file := filepath.Join(t.TempDir(), "recent.json")
	sessionPath := filepath.Join(filepath.Dir(file), "session.json")

	dup := first
	if runtime.GOOS == "windows" {
		dup = strings.ToUpper(first)
	}
	data, err := json.Marshal(tabSession{Tabs: []string{"relative/path", first, second, dup}, Active: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", file)
	if len(w.tabs) != 2 || w.current.path != first {
		t.Fatalf("expected deduplicated [first, second] with first active, got %d tabs active=%q", len(w.tabs), w.current.path)
	}
	if !w.tabs[1].deferred {
		t.Fatal("second tab should remain deferred")
	}

	// 验证 containsPath 在 Windows 下忽略大小写。
	if !containsPath([]string{dup}, first) {
		t.Fatalf("containsPath failed to match %q and %q", dup, first)
	}
}

func TestRestoreSessionCorruptFallsBackToRecent(t *testing.T) {
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "recent fallback")
	file := filepath.Join(t.TempDir(), "recent.json")
	dir := filepath.Dir(file)
	if err := os.WriteFile(filepath.Join(dir, "session.json"), []byte("{invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal([]string{repo})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", file)
	s := openSession(t, w)
	waitLabel(t, s, "recent fallback")
	if w.current.path != repo || len(w.tabs) != 1 {
		t.Fatalf("corrupt session should fall back to recent, got %q (%d tabs)", w.current.path, len(w.tabs))
	}
}

func TestRestoreSessionSaveFailureKeepsTabsOpen(t *testing.T) {
	first, gitFirst := menuRepo(t)
	gitFirst("commit", "--allow-empty", "-m", "save fail first")
	dir := t.TempDir()
	file := filepath.Join(dir, "recent.json")
	// 将 session.json 占成目录，模拟保存失败。
	if err := os.Mkdir(filepath.Join(dir, "session.json"), 0700); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace(first, "test", file)
	s := openSession(t, w)
	waitLabel(t, s, "save fail first")
	if !strings.HasPrefix(w.notice, sessionSaveError) {
		t.Fatalf("expected session save error notice, got %q", w.notice)
	}
	if w.current.path != first || !w.opened {
		t.Fatal("save failure should keep repository open")
	}
}
