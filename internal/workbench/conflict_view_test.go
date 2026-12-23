package workbench

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func conflictWorkbenchRepo(t *testing.T) (string, func(args ...string) string) {
	t.Helper()
	repo := t.TempDir()
	hooks := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.autocrlf=false", "-c", "core.hooksPath=" + hooks}
		cmd := exec.CommandContext(t.Context(), "git", append(flags, args...)...)
		data, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(data))
		}
		return strings.TrimSpace(string(data))
	}
	git("init", "-b", "main")
	return repo, git
}

func runMergeConflict(t *testing.T, repo string, args ...string) {
	t.Helper()
	hooks := t.TempDir()
	flags := []string{"-C", repo, "-c", "user.name=GitKite", "-c", "user.email=test@example.invalid", "-c", "commit.gpgSign=false", "-c", "core.autocrlf=false", "-c", "core.hooksPath=" + hooks}
	cmd := exec.CommandContext(t.Context(), "git", append(flags, args...)...)
	_ = cmd.Run()
}

func TestConflictWorkbenchResolveAndStage(t *testing.T) {
	repo, git := conflictWorkbenchRepo(t)
	file := filepath.Join(repo, "app.txt")
	if err := os.WriteFile(file, []byte("base\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "app.txt")
	git("commit", "-m", "base")

	git("checkout", "-b", "feature")
	if err := os.WriteFile(file, []byte("from-feature\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "feature")

	git("checkout", "main")
	if err := os.WriteFile(file, []byte("from-main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "main")

	runMergeConflict(t, repo, "merge", "feature")

	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	waitLabel(t, s, "存在冲突 · 1 个文件")
	waitLabel(t, s, "冲突 · 1")
	clickLabel(t, s, "冲突 · 1")
	waitLabel(t, s, "未暂存 (1)")
	clickLabel(t, s, "未暂存 app.txt")

	waitLabel(t, s, "左侧（阶段 2）")
	waitLabel(t, s, "右侧（阶段 3）")
	waitLabel(t, s, "Merge")
	clickLabel(t, s, "显示共同祖先")
	waitLabel(t, s, "共同祖先（阶段 1）")

	clickLabel(t, s, "采用左侧")
	waitLabel(t, s, "已采用左侧")
	clickLabel(t, s, "撤销")
	waitLabel(t, s, "剩余 1 处未解决冲突")

	clickLabel(t, s, "依次保留双方")
	waitLabel(t, s, "全部冲突已解决，可保存并暂存")
	clickLabel(t, s, "保存并暂存")
	waitLabel(t, s, "已暂存冲突解决结果")

	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "from-main\nfrom-feature\n" {
		t.Fatalf("unexpected resolved content: %q", string(data))
	}
	if unmerged := git("ls-files", "-u", "--", "app.txt"); unmerged != "" {
		t.Fatalf("index still unmerged: %q", unmerged)
	}
}

func TestConflictWorkbenchRejectsStaleWrite(t *testing.T) {
	repo, git := conflictWorkbenchRepo(t)
	file := filepath.Join(repo, "note.txt")
	if err := os.WriteFile(file, []byte("base\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "note.txt")
	git("commit", "-m", "base")

	git("checkout", "-b", "topic")
	if err := os.WriteFile(file, []byte("topic\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "topic")

	git("checkout", "main")
	if err := os.WriteFile(file, []byte("main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "main")

	runMergeConflict(t, repo, "merge", "topic")

	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	waitLabel(t, s, "存在冲突 · 1 个文件")
	waitLabel(t, s, "冲突 · 1")
	clickLabel(t, s, "冲突 · 1")
	waitLabel(t, s, "未暂存 (1)")
	clickLabel(t, s, "未暂存 note.txt")
	waitLabel(t, s, "左侧（阶段 2）")
	clickLabel(t, s, "采用右侧")
	waitLabel(t, s, "全部冲突已解决，可保存并暂存")

	if err := os.WriteFile(file, []byte("outside-edit\n"), 0644); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "保存并暂存")
	waitLabel(t, s, "文件或仓库状态已变化，已拒绝覆盖。请刷新冲突后重新解决。")

	got, _ := os.ReadFile(file)
	if string(got) != "outside-edit\n" {
		t.Fatalf("stale write overwrote file: %q", string(got))
	}
}

func TestConflictWorkbenchModifyDelete(t *testing.T) {
	repo, git := conflictWorkbenchRepo(t)
	file := filepath.Join(repo, "doc.txt")
	if err := os.WriteFile(file, []byte("v1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "doc.txt")
	git("commit", "-m", "base")

	git("checkout", "-b", "side")
	git("rm", "doc.txt")
	git("commit", "-m", "delete")

	git("checkout", "main")
	if err := os.WriteFile(file, []byte("v2\n"), 0644); err != nil {
		t.Fatal(err)
	}
	git("commit", "-am", "modify")

	runMergeConflict(t, repo, "merge", "side")

	w := newWorkspace(repo, "test", "")
	s := openSession(t, w)
	waitLabel(t, s, "存在冲突 · 1 个文件")
	waitLabel(t, s, "冲突 · 1")
	clickLabel(t, s, "冲突 · 1")
	waitLabel(t, s, "未暂存 (1)")
	clickLabel(t, s, "未暂存 doc.txt")
	waitLabel(t, s, "接受删除")
	clickLabel(t, s, "接受删除")
	clickLabel(t, s, "保存并暂存")
	waitLabel(t, s, "已暂存冲突解决结果")

	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("expected deleted file, stat err=%v", err)
	}
}
