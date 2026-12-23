package history

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const maxConflictSize = 1 << 20 // 1 MiB per stage / working file

type ConflictChoice int

const (
	ConflictUnresolved ConflictChoice = iota
	ConflictOurs
	ConflictTheirs
	ConflictBoth
	ConflictManual
)

type SpecialConflictChoice int

const (
	SpecialUnresolved SpecialConflictChoice = iota
	SpecialOurs
	SpecialTheirs
	SpecialDelete
)

type ConflictStage struct {
	Mode    string
	OID     string
	Content []byte
	Binary  bool
	Present bool
}

type ConflictSegment struct {
	IsConflict bool
	Text       string
	Ours       string
	Base       string
	Theirs     string
	HasBase    bool
	Choice     ConflictChoice
	Manual     string
	previous   *blockUndo
}

type blockUndo struct {
	choice ConflictChoice
	manual string
}

type ConflictFile struct {
	Repo, Path    string
	Operation     string
	Head, Branch  string
	OursTitle     string
	TheirsTitle   string
	BaseTitle     string
	Base          ConflictStage
	Ours          ConflictStage
	Theirs        ConflictStage
	SpecialReason string
	SpecialChoice SpecialConflictChoice
	Segments      []ConflictSegment

	unmergedRaw   string
	opFingerprint string
	workExists    bool
	workHash      [32]byte
	workMode      os.FileMode
}

func (s *ConflictSegment) Apply(choice ConflictChoice, manual string) {
	s.previous = &blockUndo{choice: s.Choice, manual: s.Manual}
	s.Choice = choice
	if choice == ConflictManual {
		s.Manual = manual
	}
}

func (s *ConflictSegment) Undo() {
	if s.previous == nil {
		s.Choice = ConflictUnresolved
		s.Manual = ""
		return
	}
	s.Choice = s.previous.choice
	s.Manual = s.previous.manual
	s.previous = nil
}

func (s *ConflictSegment) ResolvedText() string {
	switch s.Choice {
	case ConflictOurs:
		return s.Ours
	case ConflictTheirs:
		return s.Theirs
	case ConflictBoth:
		return s.Ours + s.Theirs
	case ConflictManual:
		return s.Manual
	default:
		return ""
	}
}

func (c *ConflictFile) ConflictCount() int {
	if c.SpecialReason != "" {
		return 1
	}
	n := 0
	for i := range c.Segments {
		if c.Segments[i].IsConflict {
			n++
		}
	}
	return n
}

func (c *ConflictFile) Remaining() int {
	if c.SpecialReason != "" {
		if c.SpecialChoice == SpecialUnresolved {
			return 1
		}
		return 0
	}
	n := 0
	for i := range c.Segments {
		if c.Segments[i].IsConflict && c.Segments[i].Choice == ConflictUnresolved {
			n++
		}
	}
	return n
}

func (c *ConflictFile) Result() string {
	var b strings.Builder
	for i := range c.Segments {
		seg := &c.Segments[i]
		if !seg.IsConflict {
			b.WriteString(seg.Text)
		} else {
			b.WriteString(seg.ResolvedText())
		}
	}
	return b.String()
}

func (c *ConflictFile) CanSave() bool {
	if c.SpecialReason != "" {
		switch c.SpecialChoice {
		case SpecialOurs:
			return c.Ours.Present
		case SpecialTheirs:
			return c.Theirs.Present
		case SpecialDelete:
			return true
		default:
			return false
		}
	}
	return c.Remaining() == 0 && !containsConflictMarker(c.Result())
}

func containsConflictMarker(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "<<<<<<< ") || strings.HasPrefix(line, ">>>>>>> ") || line == "=======" || line == "=======\r" {
			return true
		}
	}
	return false
}

func shortConflictID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func readMarkerFile(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func detectConflictOperation(ctx context.Context, repo, dir, branch, head string) (op, oursTitle, theirsTitle, fingerprint string) {
	ours := branch
	if ours == "" {
		ours = shortConflictID(head)
	}
	if ours == "" {
		ours = "HEAD"
	}
	mergeHead := readMarkerFile(dir, "MERGE_HEAD")
	cherryHead := readMarkerFile(dir, "CHERRY_PICK_HEAD")
	revertHead := readMarkerFile(dir, "REVERT_HEAD")
	rebaseHead := readMarkerFile(dir, "REBASE_HEAD")
	_, rebaseMergeErr := os.Stat(filepath.Join(dir, "rebase-merge"))
	_, rebaseApplyErr := os.Stat(filepath.Join(dir, "rebase-apply"))
	isRebase := rebaseHead != "" || rebaseMergeErr == nil || rebaseApplyErr == nil

	sum := sha256.New()
	fmt.Fprintf(sum, "m=%s\x00c=%s\x00rv=%s\x00rb=%s\x00rm=%v\x00ra=%v",
		mergeHead, cherryHead, revertHead, rebaseHead, rebaseMergeErr == nil, rebaseApplyErr == nil)
	fingerprint = fmt.Sprintf("%x", sum.Sum(nil))

	switch {
	case mergeHead != "":
		first, _, _ := strings.Cut(mergeHead, "\n")
		theirs := shortConflictID(first)
		if msg := readMarkerFile(dir, "MERGE_MSG"); msg != "" {
			if name := extractMergeBranch(msg); name != "" {
				theirs = name
			}
		}
		return "Merge", ours, theirs, fingerprint
	case isRebase:
		baseName := shortConflictID(head)
		if onto := readMarkerFile(dir, filepath.Join("rebase-merge", "head-name")); onto != "" {
			baseName = strings.TrimPrefix(onto, "refs/heads/")
		}
		theirs := shortConflictID(rebaseHead)
		if theirs == "" {
			theirs = "待重放提交"
		}
		return "Rebase", baseName, theirs, fingerprint
	case cherryHead != "":
		return "Cherry-pick", ours, shortConflictID(cherryHead), fingerprint
	case revertHead != "":
		return "Revert", ours, shortConflictID(revertHead), fingerprint
	default:
		_ = ctx
		_ = repo
		return "Stash apply", ours, "贮藏变更", fingerprint
	}
}

func extractMergeBranch(msg string) string {
	first, _, _ := strings.Cut(msg, "\n")
	first = strings.TrimSpace(first)
	if rest, ok := strings.CutPrefix(first, "Merge branch '"); ok {
		if name, _, ok := strings.Cut(rest, "'"); ok && name != "" {
			return name
		}
	}
	if rest, ok := strings.CutPrefix(first, "Merge remote-tracking branch '"); ok {
		if name, _, ok := strings.Cut(rest, "'"); ok && name != "" {
			return name
		}
	}
	return ""
}

func readUnmergedEntry(ctx context.Context, repo, path string) (string, [4]ConflictStage, error) {
	var stages [4]ConflictStage
	data, err := readGit(ctx, repo, "--literal-pathspecs", "ls-files", "-u", "-z", "--", path)
	if err != nil {
		return "", stages, err
	}
	raw := string(data)
	if raw == "" {
		return "", stages, errors.New("该文件当前没有未解决的冲突")
	}
	for entry := range strings.SplitSeq(raw, "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok || name != path {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return "", stages, errors.New("冲突索引记录不完整")
		}
		stageNum := fields[2]
		if len(stageNum) != 1 || stageNum[0] < '1' || stageNum[0] > '3' {
			return "", stages, errors.New("冲突索引阶段无效")
		}
		idx := int(stageNum[0] - '0')
		stages[idx] = ConflictStage{
			Mode:    fields[0],
			OID:     fields[1],
			Present: true,
		}
	}
	return raw, stages, nil
}

func readStageBlob(ctx context.Context, repo string, stage *ConflictStage) error {
	if !stage.Present {
		return nil
	}
	if stage.Mode == "160000" {
		stage.Content = []byte(stage.OID)
		return nil
	}
	sizeData, err := readGit(ctx, repo, "cat-file", "-s", stage.OID)
	if err != nil {
		return err
	}
	var size int64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(sizeData)), "%d", &size); err != nil {
		return err
	}
	if size > maxConflictSize {
		stage.Binary = true
		return nil
	}
	data, err := readGit(ctx, repo, "cat-file", "blob", stage.OID)
	if err != nil {
		return err
	}
	stage.Content = data
	if bytes.IndexByte(data, 0) >= 0 {
		stage.Binary = true
	}
	return nil
}

func hashWorkFile(repo, path string) (exists bool, mode os.FileMode, sum [32]byte, data []byte, err error) {
	root, err := os.OpenRoot(repo)
	if err != nil {
		return false, 0, sum, nil, err
	}
	defer root.Close()
	info, err := root.Lstat(path)
	if os.IsNotExist(err) {
		return false, 0, sum, nil, nil
	}
	if err != nil {
		return false, 0, sum, nil, err
	}
	mode = info.Mode()
	if mode&os.ModeSymlink != 0 {
		target, err := root.Readlink(path)
		if err != nil {
			return true, mode, sum, nil, err
		}
		return true, mode, sha256.Sum256([]byte(target)), []byte(target), nil
	}
	if !mode.IsRegular() {
		return true, mode, sum, nil, nil
	}
	if info.Size() > maxConflictSize {
		return true, mode, sum, nil, nil
	}
	raw, err := root.ReadFile(path)
	if err != nil {
		return true, mode, sum, nil, err
	}
	return true, mode, sha256.Sum256(raw), raw, nil
}

func ReadConflict(ctx context.Context, repo, path string) (*ConflictFile, error) {
	rootData, err := readGit(ctx, repo, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	root := strings.TrimSuffix(string(rootData), "\n")
	head, _ := ResolveHead(ctx, root)
	checkout, err := ReadCheckout(ctx, root)
	if err != nil {
		return nil, err
	}
	dir, err := GitDir(ctx, root)
	if err != nil {
		return nil, err
	}
	raw, stages, err := readUnmergedEntry(ctx, root, path)
	if err != nil {
		return nil, err
	}
	for i := 1; i <= 3; i++ {
		if err := readStageBlob(ctx, root, &stages[i]); err != nil {
			return nil, err
		}
	}
	op, oursTitle, theirsTitle, opFP := detectConflictOperation(ctx, root, dir, checkout.Branch, head)
	exists, mode, hash, workBytes, err := hashWorkFile(root, path)
	if err != nil {
		return nil, err
	}
	cf := &ConflictFile{
		Repo:          root,
		Path:          path,
		Operation:     op,
		Head:          head,
		Branch:        checkout.Branch,
		OursTitle:     oursTitle,
		TheirsTitle:   theirsTitle,
		BaseTitle:     "共同祖先",
		Base:          stages[1],
		Ours:          stages[2],
		Theirs:        stages[3],
		unmergedRaw:   raw,
		opFingerprint: opFP,
		workExists:    exists,
		workMode:      mode,
		workHash:      hash,
	}
	switch {
	case !cf.Ours.Present && cf.Theirs.Present:
		cf.SpecialReason = "左侧已删除，右侧已修改"
	case cf.Ours.Present && !cf.Theirs.Present:
		cf.SpecialReason = "左侧已修改，右侧已删除"
	case !cf.Ours.Present && !cf.Theirs.Present:
		cf.SpecialReason = "两侧均已删除"
	case cf.Ours.Mode == "160000" || cf.Theirs.Mode == "160000":
		cf.SpecialReason = "子模块提交冲突"
	case cf.Ours.Mode == "120000" || cf.Theirs.Mode == "120000":
		cf.SpecialReason = "符号链接冲突"
	case cf.Ours.Binary || cf.Theirs.Binary || bytes.IndexByte(workBytes, 0) >= 0:
		cf.SpecialReason = "二进制文件或超过大小上限"
	case len(workBytes) > maxConflictSize:
		cf.SpecialReason = "文件超过 1 MiB 文本预览上限"
	default:
		cf.Segments = parseConflictSegments(string(workBytes))
		if cf.ConflictCount() == 0 {
			cf.SpecialReason = "未检测到标准文本冲突标记"
		}
	}
	return cf, nil
}

func parseConflictSegments(text string) []ConflictSegment {
	var segs []ConflictSegment
	var normal strings.Builder
	flushNormal := func() {
		if normal.Len() > 0 {
			segs = append(segs, ConflictSegment{Text: normal.String()})
			normal.Reset()
		}
	}
	lines := strings.SplitAfter(text, "\n")
	i := 0
	for i < len(lines) {
		line := lines[i]
		if !strings.HasPrefix(line, "<<<<<<< ") {
			normal.WriteString(line)
			i++
			continue
		}
		// Scan for matching ||||||| (optional), =======, and >>>>>>>
		j := i + 1
		var ours, base, theirs strings.Builder
		hasBase := false
		state := 0 // 0=ours, 1=base, 2=theirs
		found := false
		for j < len(lines) {
			cur := lines[j]
			if state == 0 && strings.HasPrefix(cur, "||||||| ") {
				hasBase = true
				state = 1
				j++
				continue
			}
			if (state == 0 || state == 1) && (cur == "=======\n" || cur == "=======\r\n" || cur == "=======") {
				state = 2
				j++
				continue
			}
			if state == 2 && strings.HasPrefix(cur, ">>>>>>> ") {
				found = true
				j++
				break
			}
			switch state {
			case 0:
				ours.WriteString(cur)
			case 1:
				base.WriteString(cur)
			case 2:
				theirs.WriteString(cur)
			}
			j++
		}
		if !found {
			normal.WriteString(line)
			i++
			continue
		}
		flushNormal()
		segs = append(segs, ConflictSegment{
			IsConflict: true,
			Ours:       ours.String(),
			Base:       base.String(),
			Theirs:     theirs.String(),
			HasBase:    hasBase,
		})
		i = j
	}
	flushNormal()
	return segs
}

type ConflictSave struct {
	Conflict *ConflictFile
}

func (s ConflictSave) Execute(ctx context.Context) (*Worktree, error) {
	writer.Lock()
	defer writer.Unlock()
	cf := s.Conflict
	if cf == nil {
		return nil, errors.New("没有可保存的冲突文件")
	}
	if !cf.CanSave() {
		return nil, errors.New("请先解决全部冲突后再保存并暂存")
	}
	// Re-verify HEAD, branch, operation markers, unmerged index stages, and working tree file bytes.
	head, _ := ResolveHead(ctx, cf.Repo)
	checkout, err := ReadCheckout(ctx, cf.Repo)
	if err != nil {
		return nil, err
	}
	dir, err := GitDir(ctx, cf.Repo)
	if err != nil {
		return nil, err
	}
	_, _, _, opFP := detectConflictOperation(ctx, cf.Repo, dir, checkout.Branch, head)
	raw, _, err := readUnmergedEntry(ctx, cf.Repo, cf.Path)
	if err != nil {
		return nil, ErrChanged
	}
	exists, mode, hash, _, err := hashWorkFile(cf.Repo, cf.Path)
	if err != nil {
		return nil, err
	}
	if head != cf.Head || checkout.Branch != cf.Branch || opFP != cf.opFingerprint ||
		raw != cf.unmergedRaw || exists != cf.workExists || mode != cf.workMode || hash != cf.workHash {
		return nil, ErrChanged
	}

	if cf.SpecialReason != "" {
		switch cf.SpecialChoice {
		case SpecialDelete:
			if err := runConflictGit(ctx, cf.Repo, "rm", "--cached", "--force", "--", cf.Path); err != nil {
				return nil, err
			}
			full := filepath.Join(cf.Repo, filepath.FromSlash(cf.Path))
			_ = os.Remove(full)
		case SpecialOurs:
			if err := runConflictGit(ctx, cf.Repo, "checkout", "--ours", "--", cf.Path); err != nil {
				return nil, err
			}
			if err := runConflictGit(ctx, cf.Repo, "add", "--", cf.Path); err != nil {
				return nil, err
			}
		case SpecialTheirs:
			if err := runConflictGit(ctx, cf.Repo, "checkout", "--theirs", "--", cf.Path); err != nil {
				return nil, err
			}
			if err := runConflictGit(ctx, cf.Repo, "add", "--", cf.Path); err != nil {
				return nil, err
			}
		}
	} else {
		root, err := os.OpenRoot(cf.Repo)
		if err != nil {
			return nil, err
		}
		err = root.WriteFile(cf.Path, []byte(cf.Result()), 0644)
		root.Close()
		if err != nil {
			return nil, err
		}
		if err := runConflictGit(ctx, cf.Repo, "add", "--", cf.Path); err != nil {
			return nil, err
		}
	}

	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	remaining, err := readGit(verify, cf.Repo, "--literal-pathspecs", "ls-files", "-u", "-z", "--", cf.Path)
	if err != nil {
		return nil, err
	}
	if len(remaining) != 0 {
		return nil, errors.New("索引中仍存在未合并项，请刷新核对")
	}
	return ReadWorktree(verify, cf.Repo)
}

func runConflictGit(ctx context.Context, repo string, args ...string) error {
	full := append([]string{"-C", repo, "--literal-pathspecs"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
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
