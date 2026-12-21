package history

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var ErrPickPaused = errors.New("拣选已暂停，请解决并暂存冲突后继续，或跳过、中止")

func (a Action) recoveringPick() bool {
	return a.Kind == "PickContinue" || a.Kind == "PickSkip" || a.Kind == "PickAbort"
}

func (p *Preview) preparePick(ctx context.Context) error {
	if p.Branch == "" {
		return errors.New("请先检出本地分支")
	}
	if p.recoveringPick() {
		return p.prepareRecovery(ctx)
	}
	status, err := p.git(ctx, "status", "--porcelain=v1", "--untracked-files=all", "-z")
	if err != nil {
		return err
	}
	if status != "" {
		return errors.New("请先提交或贮藏本地变更，并移走未跟踪文件")
	}
	ids := strings.Split(p.Selected, " ")
	seen := make(map[string]bool)
	var summary strings.Builder
	for i, id := range ids {
		if seen[id] {
			return errors.New("拣选列表中有重复提交")
		}
		seen[id] = true
		info, err := p.git(ctx, "log", "-1", "--no-show-signature", "--no-notes", "--format=%H%x00%P%x00%s", "--end-of-options", id, "--")
		fields := strings.Split(info, "\x00")
		if err != nil || len(fields) != 3 || fields[0] != id || len(id) != len(p.Head) {
			return errors.New("所选提交已失效")
		}
		if _, err := p.git(ctx, "merge-base", "--is-ancestor", id, p.Head); err == nil {
			return messageError("当前分支已包含提交 %s", id[:8])
		}
		parents := strings.Fields(fields[1])
		if len(parents) > 1 && len(ids) > 1 {
			return errors.New("请单独拣选合并提交并选择主线父提交")
		}
		fmt.Fprintf(&summary, "%d. %s  %s\n", i+1, id, fields[2])
		var detail Detail
		if len(parents) > 1 {
			if p.Mainline < 1 || p.Mainline > len(parents) {
				return errors.New("请选择主线父提交")
			}
			base := parents[p.Mainline-1]
			fmt.Fprintf(&summary, "   %s → %s\n", base[:8], id[:8])
			detail, err = Compare(ctx, p.Repo, base, id)
		} else {
			if p.Mainline != 0 {
				return ErrChanged
			}
			detail, err = ReadDetail(ctx, p.Repo, id)
		}
		if err != nil {
			return err
		}
		if len(detail.Files) == 0 {
			return messageError("提交 %s 没有可拣选的变更", id[:8])
		}
		for _, file := range detail.Files {
			path := file.Path
			if file.OldPath != "" {
				path = file.OldPath + " → " + path
			}
			fmt.Fprintf(&summary, "   %s  %s\n", file.Status, path)
		}
	}
	p.details = summary.String()
	return nil
}

// Git owns the sequence across restarts. Bind the confirmation to its
// current item, remaining steps, original HEAD and recorded abort safety.
func (p *Preview) prepareRecovery(ctx context.Context) error {
	dir, err := GitDir(ctx, p.Repo)
	if err != nil {
		return err
	}
	current := PickHead(dir)
	if current != p.Selected || len(current) != len(p.Head) || len(current) < 8 {
		return ErrChanged
	}
	p.Target = p.Head
	if _, err := os.Stat(filepath.Join(dir, "sequencer")); err == nil {
		for _, name := range []string{"head", "todo", "abort-safety", "opts"} {
			data, err := os.ReadFile(filepath.Join(dir, "sequencer", name))
			if name == "opts" && os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return ErrChanged
			}
			value := strings.TrimSpace(string(data))
			switch name {
			case "head":
				p.Target = value
			case "todo":
				first, rest, _ := strings.Cut(value, "\n")
				fields := strings.Fields(first)
				if len(fields) < 2 || fields[0] != "pick" || !strings.HasPrefix(current, fields[1]) {
					return ErrChanged
				}
				p.details = rest
			case "abort-safety":
				if value != p.Head {
					return ErrChanged
				}
			}
			p.sequence += string(data) + "\x00"
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	start, err := p.git(ctx, "rev-parse", "--verify", "--end-of-options", p.Target+"^{commit}")
	if err != nil || start != p.Target {
		return ErrChanged
	}
	subject, err := p.git(ctx, "log", "-1", "--no-show-signature", "--no-notes", "--format=%H  %s", "--end-of-options", current, "--")
	if err != nil || !strings.HasPrefix(subject, current+"  ") {
		return ErrChanged
	}
	files, err := p.git(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=no")
	if err != nil {
		return err
	}
	p.details = subject + "\n" + strings.ReplaceAll(files, "\x00", "\n") + p.details
	if p.Kind == "PickContinue" {
		msg, err := os.ReadFile(filepath.Join(dir, "MERGE_MSG"))
		if err != nil {
			return err
		}
		p.sequence += string(msg)
		staged, err := p.git(ctx, "diff", "--cached", "--name-only", "-z", "--")
		if err != nil || staged == "" {
			return errors.New("没有已暂存的变更，可跳过当前提交")
		}
	}
	return nil
}

func (p Preview) executePick(ctx context.Context) error {
	args := []string{"-c", "core.editor=true", "cherry-pick"}
	switch p.Kind {
	case "PickContinue":
		args = append(args, "--continue")
	case "PickAbort":
		args = append(args, "--abort")
	case "PickSkip":
		args = append(args, "--skip")
	case "Pick":
		args = append(args, "--no-edit")
		if p.Mainline > 0 {
			args = append(args, "-m", strconv.Itoa(p.Mainline))
		}
		args = append(args, strings.Split(p.Selected, " ")...)
	}
	_, runErr := p.git(ctx, args...)
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	state, err := ReadStatus(verify, p.Repo)
	if err != nil {
		return err
	}
	dir, err := GitDir(verify, p.Repo)
	if err != nil {
		return err
	}
	if PickHead(dir) != "" {
		return ErrPickPaused
	}
	if runErr != nil || state.Branch != p.Branch || len(state.Staged) != 0 || state.Blocked != "" {
		return errors.New("拣选未完成，请核对 HEAD、索引和 Git 操作进度")
	}
	if p.Kind == "PickAbort" && state.Head != p.Target {
		return errors.New("执行结果与预期有差异，请刷新核对")
	}
	if p.Kind == "Pick" {
		parent := state.Head + "~" + strconv.Itoa(len(strings.Fields(p.Selected)))
		id, err := p.git(verify, "rev-parse", "--verify", parent)
		if err != nil || id != p.Head {
			return errors.New("执行结果与预期有差异，请刷新核对")
		}
	}
	if p.Kind == "PickContinue" && state.Head == p.Head {
		return errors.New("执行结果与预期有差异，请刷新核对")
	}
	return (Action{Repo: p.Repo}).checkOperation(verify)
}
