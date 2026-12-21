package history

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Worktree is the complete preview the user saw, including changes made by
// other clients. An empty Head identifies the first commit on a branch.
type Worktree struct {
	Repo, Branch, Head, Ahead string
	Staged, Unstaged          []Change
	Count                     int
	Blocked                   string
	Pick                      string
	HeadMessage, headParents  string
	index, work, untracked    [32]byte
}

func ReadWorktree(ctx context.Context, repo string) (*Worktree, error) {
	w, err := ReadStatus(ctx, repo)
	if err != nil {
		return nil, err
	}
	a := Action{Repo: w.Repo}
	dir, err := GitDir(ctx, w.Repo)
	if err != nil {
		return nil, err
	}
	if pick := PickHead(dir); pick != "" && w.Branch != "" {
		w.Pick = pick
		w.Blocked = ""
		a.Kind = "PickContinue"
	}
	if w.Blocked == "" {
		if err := a.checkMarkers(dir); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			w.Blocked = err.Error()
		}
	}
	if w.Blocked != "" {
		return w, nil
	}
	if w.Head != "" && w.Pick == "" {
		info, err := a.git(ctx, "log", "-1", "--no-show-signature", "--no-notes", "--format=%P%x00%B", w.Head, "--")
		if err != nil {
			return nil, err
		}
		var ok bool
		w.headParents, w.HeadMessage, ok = strings.Cut(info, "\x00")
		if !ok {
			return nil, errors.New("提交记录不完整")
		}
		w.HeadMessage = strings.TrimSuffix(w.HeadMessage, "\n")
	}
	p := Preview{Action: a}
	if err = p.fingerprint(ctx); err != nil {
		return nil, err
	}
	w.index, w.work = p.index, p.work
	if err = w.hashUntracked(ctx); err != nil {
		return nil, err
	}
	return w, nil
}

func ReadStatus(ctx context.Context, repo string) (*Worktree, error) {
	root, err := readGit(ctx, repo, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	w := &Worktree{Repo: strings.TrimSuffix(string(root), "\n")}
	data, err := readGit(ctx, w.Repo, "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--find-renames", "--untracked-files=all", "--ignore-submodules=none", "-z")
	if err != nil {
		return nil, err
	}
	if err = w.parseStatus(string(data)); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Worktree) parseStatus(data string) error {
	invalid := errors.New("工作区记录不完整")
	paths := make(map[string]bool)
	for data != "" {
		line, rest, ok := strings.Cut(data, "\x00")
		if !ok || len(line) < 2 {
			return invalid
		}
		data = rest
		switch line[0] {
		case '#':
			key, value, _ := strings.Cut(line[2:], " ")
			switch key {
			case "branch.oid":
				if value != "(initial)" {
					w.Head = value
				}
			case "branch.head":
				w.Branch = value
			case "branch.ab":
				ahead, _, _ := strings.Cut(value, " ")
				w.Ahead = strings.TrimPrefix(ahead, "+")
			}
		case '?':
			name := line[2:]
			paths[name] = true
			w.Unstaged = append(w.Unstaged, Change{Status: "?", Path: name})
		case '1', '2', 'u':
			n := 9
			if line[0] == '2' {
				n = 10
			}
			if line[0] == 'u' {
				n = 11
			}
			fields := strings.SplitN(line, " ", n)
			if len(fields) != n || len(fields[1]) != 2 || fields[n-1] == "" {
				return invalid
			}
			xy, name := fields[1], fields[n-1]
			paths[name] = true
			file := Change{Path: name}
			if line[0] == 'u' {
				w.Blocked = "请先解决未合并的文件冲突"
				xy = ".U"
			}
			if line[0] == '2' {
				file.OldPath, data, ok = strings.Cut(data, "\x00")
				if !ok || file.OldPath == "" {
					return invalid
				}
			}
			if xy[0] != '.' {
				file.Status = xy[:1]
				w.Staged = append(w.Staged, file)
				file.OldPath = ""
			}
			if xy[1] != '.' {
				file.Status = xy[1:]
				w.Unstaged = append(w.Unstaged, file)
			}
		default:
			return invalid
		}
	}
	w.Count = len(paths)
	if w.Branch == "" {
		return invalid
	}
	if w.Branch == "(detached)" {
		w.Branch = ""
		if w.Blocked == "" {
			w.Blocked = "当前为分离 HEAD，请先检出本地分支"
		}
	}
	return nil
}

// git diff omits untracked files. Hash their bytes without following a
// symlink outside the worktree or inserting objects into the repository.
func (w *Worktree) hashUntracked(ctx context.Context) error {
	root, err := os.OpenRoot(w.Repo)
	if err != nil {
		return err
	}
	defer root.Close()
	hash := sha256.New()
	for _, file := range w.Unstaged {
		if file.Status != "?" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := root.Lstat(file.Path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00%d\x00%d\x00", file.Path, info.Mode(), info.Size())
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := root.Readlink(file.Path)
			if err != nil {
				return err
			}
			io.WriteString(hash, target)
		case info.Mode().IsRegular():
			f, err := root.Open(file.Path)
			if err != nil {
				return err
			}
			_, err = io.Copy(hash, f)
			f.Close()
			if err != nil {
				return err
			}
		default:
			return messageError("无法暂存特殊路径 %s", file.Path)
		}
	}
	copy(w.untracked[:], hash.Sum(nil))
	return nil
}

func (w *Worktree) Patch(ctx context.Context, file Change, staged bool) (Patch, error) {
	return PatchOptions{}.WorktreePatch(ctx, w, file, staged)
}

func (o PatchOptions) WorktreePatch(ctx context.Context, w *Worktree, file Change, staged bool) (Patch, error) {
	args := []string{"-C", w.Repo, "--no-pager", "--literal-pathspecs", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", o.contextArg()}
	var patch Patch
	var err error
	if staged {
		args = append(args, "--cached")
	}
	if file.Status == "?" {
		patch, err = capturePreview(ctx, append(args, "--no-index", "--", "/dev/null", file.Path), true)
	} else {
		patch, err = readPatch(ctx, append(args, "--", file.Path), file.OldPath)
	}
	if strings.Contains(patch.Text, "\nBinary files ") {
		patch = Patch{Binary: true}
	}
	if err == nil && o.Full && metadataOnly(patch) {
		return unchangedPatch(ctx, w.Repo, ":"+file.Path)
	}
	return patch, err
}

type WorktreeEdit struct {
	Preview *Worktree
	File    Change // Empty path selects the entire group.
	Unstage bool
	Message string // Nonempty for a commit of the full index.
	Amend   bool
}

func (e WorktreeEdit) Execute(ctx context.Context) (*Worktree, error) {
	writer.Lock()
	defer writer.Unlock()
	w := e.Preview
	fresh, err := ReadWorktree(ctx, w.Repo)
	if err != nil {
		return nil, err
	}
	if fresh.Blocked != "" || fresh.Head != w.Head || fresh.Branch != w.Branch || fresh.Pick != w.Pick ||
		fresh.work != w.work || fresh.index != w.index || fresh.untracked != w.untracked ||
		!slices.Equal(fresh.Staged, w.Staged) || !slices.Equal(fresh.Unstaged, w.Unstaged) {
		return fresh, ErrChanged
	}
	var tree string
	parents := w.Head
	if e.Amend {
		if w.Head == "" || e.Message == "" || fresh.headParents != w.headParents || fresh.HeadMessage != w.HeadMessage {
			return fresh, ErrChanged
		}
		parents = w.headParents
	}
	if e.Message != "" {
		if fresh.Pick != "" {
			return fresh, ErrPickPaused
		}
		if (!e.Amend && len(w.Staged) == 0) || strings.TrimSpace(e.Message) == "" {
			return fresh, errors.New("请先暂存变更并填写提交摘要")
		}
		tree, err = Action{Repo: w.Repo}.git(ctx, "write-tree")
		if err != nil {
			return fresh, err
		}
	}
	runErr := e.run(ctx)
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	after, err := ReadWorktree(verify, w.Repo)
	if err != nil {
		return nil, messageError("请刷新核对写入结果：%w", err)
	}
	if runErr != nil && after.Head != w.Head {
		return after, messageError("HEAD 已变更为 %s，请核对提交结果：%w", after.Head, runErr)
	}
	if runErr != nil {
		return after, runErr
	}
	if after.Branch != w.Branch {
		return after, ErrChanged
	}
	if e.Message != "" {
		actual, err := Action{Repo: w.Repo}.git(verify, "log", "-1", "--format=%T%x00%P", "--no-show-signature", "--no-notes", after.Head, "--")
		if err != nil || (!e.Amend && after.Head == w.Head) || actual != tree+"\x00"+parents {
			return after, errors.New("提交结果与预览有差异，请核对 HEAD 和索引")
		}
	} else if after.Head != w.Head {
		return after, ErrChanged
	}
	return after, nil
}

var urlCredentials = regexp.MustCompile("([a-zA-Z]+://)[^/\\s]+@")

func (e WorktreeEdit) run(ctx context.Context) error {
	w := e.Preview
	args := []string{"-C", w.Repo, "--literal-pathspecs"}
	var input strings.Builder
	if e.Message != "" {
		args = append(args, "commit", "--file=-")
		if e.Amend {
			args = append(args, "--amend")
			// A message-only amend can legitimately preserve an empty commit.
			if len(w.Staged) == 0 {
				args = append(args, "--allow-empty")
			}
		}
		input.WriteString(e.Message)
	} else {
		files, command := w.Unstaged, "add"
		if e.Unstage {
			files, command = w.Staged, "reset"
		}
		if e.File.Path != "" {
			if !slices.Contains(files, e.File) {
				return ErrChanged
			}
			files = []Change{e.File}
		}
		if len(files) == 0 {
			return errors.New("没有可操作的文件")
		}
		// A NUL pathspec stream avoids argument length limits on Windows.
		args = append(args, command, "--pathspec-from-file=-", "--pathspec-file-nul", "--")
		for _, file := range files {
			input.WriteString(file.Path)
			input.WriteByte(0)
			if file.OldPath != "" && file.Status == "R" {
				input.WriteString(file.OldPath)
				input.WriteByte(0)
			}
		}
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.Stdin = strings.NewReader(input.String())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(urlCredentials.ReplaceAllString(stderr.String(), "${1}***@"))
		if msg == "" {
			return err
		}
		return errors.New(msg)
	}
	return nil
}
