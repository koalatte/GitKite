package history

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var ErrNotRepository = errors.New("此文件夹不是 Git 仓库")

// Only offer init after Git has ruled out a repository (including a parent
// worktree). A damaged .git file or directory needs repair instead.
func canInitialize(ctx context.Context, dir string) bool {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		return false
	}
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); err == nil {
		if _, err := os.Stat(filepath.Join(dir, "objects")); err == nil {
			return false
		}
	}
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--git-dir")
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	return err != nil && ctx.Err() == nil && strings.HasPrefix(string(out), "fatal: not a git repository (or any ")
}

func Init(ctx context.Context, dir string) error {
	writer.Lock()
	defer writer.Unlock()
	if !canInitialize(ctx, dir) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("目录状态已变化，请重新打开仓库")
	}
	if _, err := (Action{Repo: dir}).git(ctx, "init", "--", "."); err != nil {
		return err
	}
	_, err := ReadCheckout(ctx, dir)
	return err
}

func Clone(ctx context.Context, source, destination string) error {
	writer.Lock()
	defer writer.Unlock()
	if !filepath.IsAbs(destination) {
		return errors.New("请输入目标目录的绝对路径")
	}
	if source == "" || strings.HasPrefix(source, "-") || strings.ContainsAny(source, "\r\n") {
		return errors.New("请输入有效的仓库地址")
	}
	dir, err := os.Open(destination)
	if err == nil {
		_, err = dir.Readdirnames(1)
		dir.Close()
		if err == nil {
			return errors.New("目标目录必须为空")
		}
		if !errors.Is(err, io.EOF) {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	// Git checks the destination again and owns cleanup on failure. Never
	// include its remote diagnostics, which can echo embedded credentials.
	cmd := exec.CommandContext(ctx, "git", "clone", "--", source, destination)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("克隆失败，请检查仓库地址、访问权限、网络和目标目录")
	}
	_, err = ReadCheckout(ctx, destination)
	return err
}
