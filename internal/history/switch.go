package history

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

func (p *Preview) prepareSwitch(ctx context.Context) error {
	local, err := p.localBranchRef(ctx)
	if err != nil {
		return err
	}
	if p.Upstream != "" {
		p.Ref = "refs/remotes/" + p.Upstream
		if _, err := p.git(ctx, "check-ref-format", p.Ref); err != nil {
			return errors.New("远端分支名格式无效")
		}
		id, err := p.git(ctx, "show-ref", "--verify", "--hash", "--", p.Ref)
		if err != nil || id != p.Selected || len(id) < 8 {
			return errors.New("远端分支已变化，请刷新仓库后重试")
		}
	}
	// A remote selection may already have a local branch with its own commits.
	// Never reset that branch to the remote tip or silently change its upstream.
	info, err := p.git(ctx, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(upstream)%00%(symref)%00%(worktreepath)", local)
	if err != nil {
		return err
	}
	if info == "" && p.Upstream != "" {
		p.create = true
		p.Target = p.Selected
	} else {
		fields := strings.Split(info, "\x00")
		if len(fields) != 5 || fields[0] != local || len(fields[1]) < 8 || fields[3] != "" {
			return errors.New("本地分支不存在或名称冲突，请核对分支名")
		}
		p.Target = fields[1]
		if p.Upstream == "" && p.Target != p.Selected {
			return errors.New("本地分支已变化，请刷新仓库后重试")
		}
		if p.Upstream != "" && fields[2] != p.Ref {
			return messageError("本地分支 %s 已存在且未跟踪 %s，请换一个本地分支名", p.Name, p.Upstream)
		}
		if p.Name == p.Branch {
			return messageError("当前已在分支 %s", p.Name)
		}
		if fields[4] != "" {
			return messageError("分支已在其他工作树检出：%s", fields[4])
		}
	}
	if err := p.checkSwitchFiles(ctx); err != nil {
		if ctx.Err() == nil {
			p.prepareStashSwitch(ctx)
		}
		return err
	}
	return nil
}

func (p *Preview) prepareStashSwitch(ctx context.Context) {
	state, err := ReadStatus(ctx, p.Repo)
	if err != nil || state.Count == 0 || state.Head != p.Head || state.Branch != p.Branch || state.hashUntracked(ctx) != nil {
		return
	}
	p.untracked = state.untracked
	p.stashID, err = p.git(ctx, "for-each-ref", "--format=%(objectname)", "refs/stash")
	p.StashBeforeSwitch = err == nil
}

// The writer lock covers both steps. Leave the stash intact even if the
// checkout fails, and never switch to a target that moved while stashing.
func (p Preview) StashAndSwitch(ctx context.Context) error {
	writer.Lock()
	defer writer.Unlock()
	if p.Kind != "Switch" || !p.StashBeforeSwitch {
		return ErrChanged
	}
	fresh, err := p.Action.Preview(ctx)
	if err == nil || fresh != p {
		return ErrChanged
	}
	_, runErr := p.git(ctx, "stash", "push", "--include-untracked", "-m", "GitKite: "+p.Branch+" → "+p.Name)
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	id, err := p.git(verify, "rev-parse", "--verify", "refs/stash")
	if err != nil || id == p.stashID || len(id) < 8 {
		return errors.New("无法核实贮藏，请检查工作区和贮藏列表")
	}
	state, err := ReadStatus(verify, p.Repo)
	if err != nil || runErr != nil || state.Count != 0 || state.Head != p.Head || state.Branch != p.Branch {
		return messageError("已创建贮藏 %s，请核对当前分支和工作区", id[:8])
	}
	next, err := p.Action.Preview(ctx)
	if err != nil || next.Branch != p.Branch || next.Head != p.Head || next.Target != p.Target || next.create != p.create {
		return messageError("已创建贮藏 %s，请核对当前分支和工作区", id[:8])
	}
	if err := next.executeChecked(ctx); err != nil {
		return messageError("已创建贮藏 %s，请核对当前分支和工作区", id[:8])
	}
	return nil
}

// Let Git check the two-tree transition without changing the index or files.
func (p Preview) checkSwitchFiles(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "git", "-C", p.Repo, "-c", "core.quotePath=false", "read-tree", "--dry-run", "-m", "-u", "--no-recurse-submodules", p.Head, p.Target)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return messageError("切换检查失败，请先提交、贮藏或移走冲突文件。\n%s", strings.TrimSpace(string(out)))
	}
	return nil
}
