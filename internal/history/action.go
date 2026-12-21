package history

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Action fixes both the worktree and the exact objects shown in a preview.
type Action struct {
	Repo, Kind, Selected, Name   string
	ExpectedBranch, ExpectedHead string
	Mainline                     int
	// Upstream is the remote-tracking branch selected for a switch, e.g. origin/dev.
	Upstream string
}

type Preview struct {
	Action
	Head, Branch, Target, Remote, Ref, Summary string
	details                                    string
	sequence                                   string
	work, index, address                       [32]byte
	create                                     bool
	StashBeforeSwitch                          bool
	stashID                                    string
	untracked                                  [32]byte
}

var ErrChanged = errors.New("仓库状态已变化，请重新预览后确认")
var ErrUpToDate = errors.New("当前分支与上游已同步")

// A single writer also covers linked worktrees sharing the same common-dir.
var writer sync.Mutex

func (a Action) git(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", a.Repo, "--no-pager", "--no-optional-locks"}, args...)...)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	// Remote diagnostics can contain URLs with credentials.
	if err != nil {
		return "", messageError("git %s 执行失败", args[0])
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}

func (a Action) snapshot(ctx context.Context) (Preview, error) {
	p := Preview{Action: a}
	head, err := a.git(ctx, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return p, err
	}
	p.Head = head
	checkout, err := ReadCheckout(ctx, a.Repo)
	if err != nil {
		return p, err
	}
	p.Branch = checkout.Branch
	if err := a.checkOperation(ctx); err != nil {
		return p, err
	}
	conflicts, err := a.git(ctx, "ls-files", "-u", "-z")
	if err != nil || conflicts != "" && a.Kind != "PickAbort" && a.Kind != "PickSkip" {
		return p, errors.New("请先检查索引并解决冲突")
	}
	err = p.fingerprint(ctx)
	return p, err
}

func (a Action) checkOperation(ctx context.Context) error {
	dir, err := GitDir(ctx, a.Repo)
	if err != nil {
		return err
	}
	return a.checkMarkers(dir)
}

func (a Action) checkMarkers(dir string) error {
	for _, marker := range []string{"MERGE_HEAD", "REBASE_HEAD", "rebase-merge", "rebase-apply", "sequencer", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_START", "index.lock"} {
		if a.recoveringPick() && (marker == "CHERRY_PICK_HEAD" || marker == "sequencer") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, marker)); !os.IsNotExist(err) {
			return errors.New("仓库有进行中的 Git 操作，请先完成或中止")
		}
	}
	return nil
}

func (p *Preview) fingerprint(ctx context.Context) error {
	index, err := p.git(ctx, "ls-files", "--stage", "-z")
	if err != nil {
		return err
	}
	p.index = sha256.Sum256([]byte(index))
	// Hash the actual tracked diff, so another edit to an already dirty path
	// invalidates the preview. Stream binary output instead of retaining it.
	cmd := exec.CommandContext(ctx, "git", "-C", p.Repo, "--no-pager", "diff", "--binary", "--no-ext-diff", "--no-textconv", "--")
	hideConsole(cmd)
	hash := sha256.New()
	cmd.Stdout = hash
	if err := cmd.Run(); err != nil {
		return errors.New("无法检查工作区")
	}
	copy(p.work[:], hash.Sum(nil))
	return nil
}

func (a Action) localBranchRef(ctx context.Context) (string, error) {
	if a.Name == "" || strings.HasPrefix(a.Name, "-") || a.Name == "HEAD" {
		return "", errors.New("请输入有效的分支名")
	}
	ref := "refs/heads/" + a.Name
	if _, err := a.git(ctx, "check-ref-format", ref); err != nil {
		return "", errors.New("分支名格式无效")
	}
	return ref, nil
}

func (a Action) Preview(ctx context.Context) (Preview, error) {
	p, err := a.snapshot(ctx)
	if err != nil {
		return p, err
	}
	if a.ExpectedHead != "" && (a.ExpectedHead != p.Head || a.ExpectedBranch != p.Branch) {
		return p, ErrChanged
	}
	switch a.Kind {
	case "Pick", "PickContinue", "PickSkip", "PickAbort":
		if err := p.preparePick(ctx); err != nil {
			return p, err
		}
	case "Switch":
		if err := p.prepareSwitch(ctx); err != nil {
			return p, err
		}
	case "Branch":
		ref, err := a.localBranchRef(ctx)
		if err != nil {
			return p, err
		}
		exists, err := a.git(ctx, "for-each-ref", "--format=%(refname)", ref)
		if err != nil || exists != "" {
			return p, errors.New("分支名已存在或与现有分支冲突")
		}
		p.Target, err = a.git(ctx, "rev-parse", "--verify", "--end-of-options", a.Selected+"^{commit}")
		if err != nil || p.Target != a.Selected {
			return p, errors.New("所选提交已失效")
		}
	case "Stash", "Pop", "Pull", "Push":
		if err := p.prepare(ctx); err != nil {
			return p, err
		}
	default:
		return p, errors.New("未知操作")
	}
	p.Summary = p.Describe(func(s string) string { return s })
	return p, nil
}

// Describe formats the preview without translating Git output or changing
// the snapshot compared by Execute.
func (p Preview) Describe(tr func(string) string) string {
	switch p.Kind {
	case "Pick":
		return fmt.Sprintf(tr("按以下顺序拣选到 %s\n"), p.Branch) + p.details
	case "PickContinue":
		return tr("提交已暂存的解决结果并继续拣选。\n") + p.details
	case "PickSkip":
		return tr("丢弃当前项的解决结果，跳过此提交并继续。\n") + p.details
	case "PickAbort":
		return fmt.Sprintf(tr("放弃本次拣选序列和冲突解决结果，回到 %s。\n"), p.Target[:8]) + p.details
	case "Branch":
		return fmt.Sprintf(tr("从 %s 创建分支 %s，保留当前检出点。"), p.Target[:8], p.Name)
	case "Switch":
		if p.create {
			return fmt.Sprintf(tr("创建并切换到本地分支 %s  %s\n跟踪 %s"), p.Name, p.Target[:8], p.Upstream)
		}
		summary := fmt.Sprintf(tr("切换到本地分支 %s  %s"), p.Name, p.Target[:8])
		if p.Upstream != "" {
			summary += fmt.Sprintf(tr("\n跟踪 %s  %s，保留本地提交。"), p.Upstream, p.Selected[:8])
		}
		return summary
	case "Pop":
		return fmt.Sprintf(tr("恢复最新贮藏 %s，成功后移除该条目。\n"), p.Target[:8]) + p.details
	case "Stash":
		return tr("贮藏暂存区和工作区的已跟踪变更，保留未跟踪文件。\n") + p.details
	case "Pull":
		return p.details + tr("\n仅允许快进更新。")
	default:
		return p.details
	}
}

func (p *Preview) prepare(ctx context.Context) error {
	status, err := p.git(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=no")
	if err != nil {
		return err
	}
	if p.Kind == "Pop" && status != "" {
		return errors.New("请先提交或贮藏已跟踪文件的变更")
	}
	if p.Kind == "Stash" || p.Kind == "Pop" {
		p.Target, err = p.git(ctx, "for-each-ref", "--format=%(objectname)", "refs/stash")
		if err != nil {
			return err
		}
		if p.Kind == "Pop" {
			if p.Target == "" {
				return errors.New("当前仓库没有贮藏记录")
			}
			summary, err := p.git(ctx, "log", "-1", "--format=%s", p.Target, "--")
			if err != nil {
				return err
			}
			p.details = summary
			return nil
		}
		if status == "" {
			return errors.New("没有可贮藏的已跟踪变更")
		}
		stats, err := p.git(ctx, "diff", "--stat", "--no-ext-diff", "--no-textconv", p.Head, "--")
		if err != nil {
			return err
		}
		p.details = stats
		return nil
	}
	if p.Branch == "" {
		return errors.New("请先检出本地分支")
	}
	p.Remote, err = p.git(ctx, "config", "--get", "branch."+p.Branch+".remote")
	if err != nil || p.Remote == "." || strings.HasPrefix(p.Remote, "-") || strings.ContainsAny(p.Remote, ":@\\") {
		return errors.New("请先配置当前分支的上游远端")
	}
	p.Ref, err = p.git(ctx, "config", "--get", "branch."+p.Branch+".merge")
	if err != nil || !strings.HasPrefix(p.Ref, "refs/heads/") {
		return errors.New("请先配置上游分支")
	}
	if _, err := p.git(ctx, "check-ref-format", p.Ref); err != nil {
		return errors.New("上游分支名无效")
	}
	urlArgs := []string{"remote", "get-url", "--all"}
	if p.Kind == "Push" {
		urlArgs = append(urlArgs, "--push")
	}
	address, err := p.git(ctx, append(urlArgs, p.Remote)...)
	if err != nil || strings.Contains(address, "\n") {
		return errors.New("请检查远端地址，快捷栏需要单个目标地址")
	}
	p.address = sha256.Sum256([]byte(address))
	p.Target, err = p.remoteID(ctx)
	if err != nil {
		return err
	}
	if p.Target == p.Head {
		return ErrUpToDate
	}
	local := p.Branch + "  " + p.Head[:8]
	remote := p.Remote + "/" + strings.TrimPrefix(p.Ref, "refs/heads/") + "  " + p.Target[:8]
	if p.Kind == "Pull" {
		if _, err := p.git(ctx, "merge-base", "--is-ancestor", p.Target, p.Head); err == nil {
			return ErrUpToDate
		}
		if status != "" {
			return errors.New("请先提交或贮藏已跟踪文件的变更")
		}
		p.details = remote + " → " + local
		return nil
	}
	if _, err := p.git(ctx, "merge-base", "--is-ancestor", p.Target, p.Head); err != nil {
		return errors.New("远端包含本地缺少的提交，请先拉取并核对分支")
	}
	commits, err := p.git(ctx, "log", "--oneline", "--no-decorate", p.Target+".."+p.Head, "--")
	if err != nil {
		return err
	}
	p.details = local + " → " + remote + "\n" + commits
	return nil
}

func (p Preview) remoteID(ctx context.Context) (string, error) {
	remote := p.Remote
	if p.Kind == "Push" {
		address, err := p.git(ctx, "remote", "get-url", "--push", p.Remote)
		if err != nil || sha256.Sum256([]byte(address)) != p.address {
			return "", ErrChanged
		}
		remote = address
	}
	out, err := p.git(ctx, "ls-remote", "--refs", "--exit-code", "--", remote, p.Ref)
	id, ref, ok := strings.Cut(out, "\t")
	if err != nil || !ok || ref != p.Ref || len(id) < 8 {
		return "", errors.New("无法核对上游分支，请检查网络、凭据和上游设置")
	}
	return id, nil
}

func (p Preview) Execute(ctx context.Context) error {
	writer.Lock()
	defer writer.Unlock()
	fresh, err := p.Action.Preview(ctx)
	if err != nil || fresh != p {
		return ErrChanged
	}
	return p.executeChecked(ctx)
}

func (p Preview) executeChecked(ctx context.Context) error {
	if p.Kind == "Pick" || p.recoveringPick() {
		return p.executePick(ctx)
	}
	if p.Kind == "Pull" {
		if _, err := p.git(ctx, "fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--", p.Remote, p.Ref); err != nil {
			return errors.New("获取上游失败，请刷新后核对远端")
		}
		fresh, err := p.Action.Preview(ctx)
		if err != nil || fresh != p {
			return ErrChanged
		}
		if _, err := p.git(ctx, "merge-base", "--is-ancestor", p.Head, p.Target); err != nil {
			return errors.New("已获取上游，当前分支无法快进，请比较双方提交")
		}
	}
	var args []string
	switch p.Kind {
	case "Switch":
		args = []string{"switch", "--no-guess", "--no-overwrite-ignore", "--no-recurse-submodules"}
		if p.create {
			args = append(args, "--track", "-c", p.Name, "--", p.Ref)
		} else {
			args = append(args, "--", p.Name)
		}
	case "Branch":
		args = []string{"branch", "--no-track", "--", p.Name, p.Target}
	case "Stash":
		args = []string{"stash", "push", "-m", "GitKite"}
	case "Pop":
		args = []string{"stash", "pop", "--index", "stash@{0}"}
	case "Pull":
		args = []string{"merge", "--ff-only", "--no-autostash", "--no-overwrite-ignore", p.Target}
	case "Push":
		// Preview has already proved ancestry. Require the exact advertised
		// value as well, so even a concurrent remote rewind needs a new review.
		args = []string{"-c", "push.followTags=false", "-c", "remote." + p.Remote + ".mirror=false", "push", "--recurse-submodules=no", "--force-with-lease=" + p.Ref + ":" + p.Target, "--", p.Remote, p.Head + ":" + p.Ref}
	}
	_, runErr := p.git(ctx, args...)
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	state, err := p.snapshot(verify)
	if err != nil {
		return err
	}
	var actual string
	switch p.Kind {
	case "Switch":
		if state.Head != p.Target || state.Branch != p.Name {
			return errors.New("切换分支未完成，请核对当前分支和工作区")
		}
		if p.Upstream != "" {
			upstream, err := p.git(verify, "rev-parse", "--symbolic-full-name", "@{upstream}")
			if err != nil || upstream != p.Ref {
				return messageError("已切换到 %s，请核对上游分支", p.Name)
			}
		}
		if runErr != nil {
			return messageError("已切换到 %s，Git 报告错误，请核对工作区和检出钩子", p.Name)
		}
		return nil
	case "Branch":
		actual, err = p.git(verify, "rev-parse", "--verify", "refs/heads/"+p.Name)
	case "Stash", "Pop":
		actual, err = p.git(verify, "for-each-ref", "--format=%(objectname)", "refs/stash")
	case "Pull":
		actual = state.Head
	case "Push":
		actual, err = p.remoteID(verify)
	}
	if err != nil {
		return errors.New("无法核实执行结果，请刷新并核对目标后再操作")
	}
	if p.Kind == "Push" && actual == p.Head {
		return nil
	}
	if runErr != nil {
		return messageError("%s 失败，请核对工作区、引用和 Git 操作进度", p.Kind)
	}
	if (p.Kind == "Stash" || p.Kind == "Pop") && actual != p.Target {
		return nil
	}
	if (p.Kind == "Branch" || p.Kind == "Pull") && actual == p.Target {
		return nil
	}
	return errors.New("执行结果与预期有差异，请刷新核对")
}
