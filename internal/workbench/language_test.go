package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitkite/internal/history"
)

func TestLanguageSettings(t *testing.T) {
	file := filepath.Join(t.TempDir(), "recent.json")
	w := newWorkspace("", "dev", file)
	s := openSession(t, w)
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "设置")
	clickLabel(t, s, "English")
	waitLabel(t, s, "Interface language")
	clickLabel(t, s, "Done")
	waitLabel(t, s, "Open local repository")
	clickLabel(t, s, "Clone repository")
	waitLabel(t, s, "Destination")
	clickLabel(t, s, "Cancel")
	openRepositoryFromDialog(t, s, t.TempDir())
	waitLabel(t, s, "This folder is not a Git repository")
	clickLabel(t, s, "No")
	waitLabel(t, s, "Recent repositories")
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "设置")
	git("commit", "--allow-empty", "-m", "second")
	restored := newWorkspace(repo, "dev", file)
	rs := openSession(t, restored)
	waitLabel(t, rs, "Local branches")
	waitLabel(t, rs, "Commit details")
	clickLabel(t, rs, "设置")
	id := restored.current.sequence
	clickLabel(t, rs, "Branch")
	clickLabel(t, rs, "New branch name")
	if err := rs.Type("topic"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, rs, "Preview")
	waitLabel(t, rs, "Create a branch at")
	clickLabel(t, rs, "Cancel")
	clickLabel(t, rs, "Commit")
	waitLabel(t, rs, "Unstaged (0)")
	clickLabel(t, rs, "Commit message")
	if err := rs.Type("draft"); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, rs, "Settings")
	clickLabel(t, rs, "简体中文")
	clickLabel(t, rs, "完成")
	waitLabel(t, rs, "未暂存 (0)")
	if restored.commit.message != "draft" || restored.current.sequence != id || newWorkspace("", "dev", file).english {
		t.Fatal("lost draft, reloaded, or failed to save language")
	}
}

func TestSettingsSaveFailure(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", filepath.Join(blocked, "recent.json"))
	w.avatars.initOnline()
	online := w.avatars.online
	s := openSession(t, w)
	clickLabel(t, s, "设置")
	clickLabel(t, s, "English")
	waitLabel(t, s, "语言设置保存失败")
	clickLabel(t, s, "自动加载作者头像")
	waitLabel(t, s, "头像设置保存失败")
	if w.english || w.avatars.online != online {
		t.Fatal("unsaved preferences applied")
	}
}

func TestEnglishDiagnostics(t *testing.T) {
	w := &workspace{english: true}
	err := history.Clone(t.Context(), "sample", "relative")
	if !strings.Contains(w.errorText(err), "absolute destination") {
		t.Fatal(err)
	}
	repo, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "sample")
	git("branch", "设置")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	id, err := history.ResolveHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	_, err = (history.Action{Kind: "Switch", Repo: repo, Name: "设置", Selected: id, Upstream: "origin/main"}).Preview(t.Context())
	if err == nil || !strings.Contains(w.errorText(err), "Local branch 设置 already exists") {
		t.Fatal(err)
	}
}
