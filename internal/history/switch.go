package history

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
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
		p.Summary = "创建并切换到本地分支 " + p.Name + "  " + p.Target[:8] + "\n跟踪 " + p.Upstream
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
			return fmt.Errorf("本地分支 %s 已存在且未跟踪 %s，请换一个本地分支名", p.Name, p.Upstream)
		}
		if p.Name == p.Branch {
			return errors.New("当前已在分支 " + p.Name)
		}
		if fields[4] != "" {
			return errors.New("分支已在其他工作树检出：" + fields[4])
		}
		p.Summary = "切换到本地分支 " + p.Name + "  " + p.Target[:8]
		if p.Upstream != "" {
			p.Summary += "\n跟踪 " + p.Upstream + "  " + p.Selected[:8] + "，保留本地提交。"
		}
	}
	return p.checkSwitchFiles(ctx)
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
		return errors.New("切换检查失败，请先提交、贮藏或移走冲突文件。\n" + strings.TrimSpace(string(out)))
	}
	return nil
}
