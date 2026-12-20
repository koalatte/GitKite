package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
)

func TestInitializeFolder(t *testing.T) {
	menuRepo(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	w := newWorkspace("", "test", filepath.Join(t.TempDir(), "recent.json"))
	s := openSession(t, w)
	openRepositoryFromDialog(t, s, dir)
	waitLabel(t, s, "此文件夹不是 Git 仓库")
	clickLabel(t, s, "否")
	waitLabel(t, s, "打开本地仓库")
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) || len(w.recent) != 0 {
		t.Fatal(err, w.recent)
	}
	openRepositoryFromDialog(t, s, dir)
	waitLabel(t, s, "此文件夹不是 Git 仓库")
	clickLabel(t, s, "是，初始化仓库")
	waitLabel(t, s, "创建首次提交")
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "keep" || len(w.recent) != 1 || w.recent[0] != dir {
		t.Fatal(err, string(data), w.recent)
	}
}

func TestCloneRepository(t *testing.T) {
	source, git := menuRepo(t)
	git("commit", "--allow-empty", "-m", "cloned history")
	dest := t.TempDir()
	w := newWorkspace("", "test", filepath.Join(t.TempDir(), "recent.json"))
	s := openSession(t, w)
	if err := s.Resize(540, 510); err != nil {
		t.Fatal(err)
	}
	clickLabel(t, s, "克隆仓库")
	clickLabel(t, s, "仓库地址")
	if err := s.Type(source); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{source, dest} {
		if err := s.Driver().QueueOpenDirectory(path, nil); err != nil {
			t.Fatal(err)
		}
		clickLabel(t, s, "浏览")
		if err := s.WaitFor(func(app.Snapshot) bool { return w.choosing == nil }, 3*time.Second); err != nil {
			t.Fatal(err)
		}
		clickLabel(t, s, "克隆")
		if path == source {
			waitLabel(t, s, "目标目录必须为空")
			if len(w.recent) != 0 {
				t.Fatal(w.recent)
			}
		}
	}
	waitLabel(t, s, "cloned history")
	if w.current.path != dest || len(w.recent) != 1 || w.recent[0] != dest {
		t.Fatal(w.current.path, w.recent)
	}
}
