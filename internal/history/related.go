package history

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// RelatedRepo describes a local checkout. An uninitialized submodule has no
// .git entry, so opening its directory would silently reopen the parent.
type RelatedRepo struct {
	Path, Label        string
	Available, Current bool
}

// Avoid a Git process per row. Linked worktrees and absorbed submodules
// store a pointer to their private Git directory instead of a directory.
func checkoutPresent(path string) bool {
	dir := filepath.Join(path, ".git")
	info, err := os.Stat(dir)
	if err != nil {
		return false
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return false
		}
		data, err := os.ReadFile(dir)
		target, ok := strings.CutPrefix(strings.TrimRight(string(data), "\r\n"), "gitdir: ")
		if err != nil || !ok || target == "" {
			return false
		}
		dir = filepath.FromSlash(target)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(path, dir)
		}
	}
	head, err := os.Stat(filepath.Join(dir, "HEAD"))
	return err == nil && head.Mode().IsRegular() && head.Size() > 0
}

// The user can open a subdirectory. Only ask Git for the root in that case.
func checkoutRoot(ctx context.Context, repo string) (string, error) {
	if _, err := os.Stat(filepath.Join(repo, ".git")); err == nil {
		return filepath.Abs(repo)
	}
	root, err := readGit(ctx, repo, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.FromSlash(strings.TrimSuffix(string(root), "\n")), nil
}

// Check again on click. A submodule may have been deinitialized since the
// list was loaded, causing Git to discover the parent repository instead.
func (r RelatedRepo) CheckOpen(ctx context.Context) error {
	root, err := readGit(ctx, r.Path, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	top, err := os.Stat(strings.TrimSuffix(string(root), "\n"))
	if err != nil {
		return err
	}
	local, err := os.Stat(r.Path)
	if err != nil || !os.SameFile(local, top) || !checkoutPresent(r.Path) {
		return errors.New("未检出")
	}
	return nil
}

func ReadWorktrees(ctx context.Context, repo string) ([]RelatedRepo, error) {
	data, err := readGit(ctx, repo, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	root, _ := checkoutRoot(ctx, repo)
	current, _ := os.Stat(root)
	var result []RelatedRepo
	for record := range strings.SplitSeq(string(data), "\x00\x00") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if record == "" {
			continue
		}
		lines := strings.Split(record, "\x00")
		name, ok := strings.CutPrefix(lines[0], "worktree ")
		if !ok || name == "" {
			return nil, errors.New("工作树记录不完整")
		}
		path := filepath.FromSlash(name)
		branch := ""
		for _, line := range lines[1:] {
			if value, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
				branch = value
			}
			if value, ok := strings.CutPrefix(line, "HEAD "); ok && branch == "" {
				branch = value[:min(8, len(value))]
			}
		}
		label := filepath.Base(path)
		if branch != "" {
			label += " · " + branch
		}
		info, err := os.Stat(path)
		result = append(result, RelatedRepo{Path: path, Label: label,
			Available: err == nil && checkoutPresent(path),
			Current:   current != nil && err == nil && os.SameFile(current, info),
		})
	}
	return result, nil
}

func ReadSubmodules(ctx context.Context, repo string) ([]RelatedRepo, error) {
	top, err := checkoutRoot(ctx, repo)
	if err != nil {
		return nil, err
	}
	// Stream the index: .gitmodules can be absent or out of date. Only copy
	// gitlink paths, never keep the full index output alive via a substring.
	cmd := exec.CommandContext(ctx, "git", "-C", top, "--no-pager", "ls-files", "--stage", "-z")
	hideConsole(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	result, readErr := readGitlinks(ctx, top, pipe)
	if readErr != nil {
		pipe.Close()
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if readErr != nil {
		return nil, readErr
	}
	if err != nil {
		return nil, messageError("git %s 执行失败", "ls-files")
	}
	return result, nil
}

func readGitlinks(ctx context.Context, top string, src io.Reader) ([]RelatedRepo, error) {
	r := bufio.NewReaderSize(src, 128<<10)
	var result []RelatedRepo
	for {
		record, err := r.ReadSlice(0)
		if err == io.EOF && len(record) == 0 {
			return result, nil
		}
		if err != nil {
			return nil, errors.New("子模块记录不完整")
		}
		if !bytes.HasPrefix(record, []byte("160000 ")) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		_, raw, ok := bytes.Cut(record[:len(record)-1], []byte{'\t'})
		name := string(raw)
		if !ok || !filepath.IsLocal(name) {
			return nil, errors.New("子模块记录不完整")
		}
		if len(result) > 0 && result[len(result)-1].Label == name {
			continue
		}
		path := filepath.Join(top, name)
		result = append(result, RelatedRepo{Path: path, Label: name, Available: checkoutPresent(path)})
	}
}
