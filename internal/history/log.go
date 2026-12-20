// Package history reads local Git repositories.
package history

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

type Commit struct {
	ID                                 string
	Parents                            []string
	Author, Email, Date, Refs, Subject string
	Body                               string
}

const PageSize = 500
const commitFields = 8

// Order is shared by the first page and its continuations. Both traversals
// visit children before their parents, even when the clocks disagree.
type Order uint8

const (
	DateOrder Order = iota
	TopoOrder
)

func (order Order) logArgs() []string {
	flag := "--date-order"
	if order == TopoOrder {
		flag = "--topo-order"
	}
	return []string{"log", "--all", flag, "--no-show-signature", "--no-color", "-z", "--date=format-local:%Y-%m-%d %H:%M", "--format=%H%x00%P%x00%an%x00%ae%x00%cd%x00%D%x00%s%x00%b"}
}

func Read(ctx context.Context, repo string) ([]Commit, error) {
	return DateOrder.Read(ctx, repo)
}

func (order Order) Read(ctx context.Context, repo string) ([]Commit, error) {
	data, err := readGit(ctx, repo, append(order.logArgs(), fmt.Sprintf("--max-count=%d", PageSize))...)
	if err != nil {
		if canInitialize(ctx, repo) {
			return nil, ErrNotRepository
		}
		return nil, err
	}
	return parse(string(data))
}

// Count uses the same set of reachable commits as logArgs, across all refs.
func Count(ctx context.Context, repo string) (int, error) {
	data, err := readGit(ctx, repo, "rev-list", "--all", "--count")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}

var ErrHistoryChanged = errors.New("仓库历史已变化，请按 F5 刷新")

func Continue(ctx context.Context, repo string, offset int, lastID string, emit func([]Commit) error) error {
	return DateOrder.Continue(ctx, repo, offset, lastID, emit)
}

// Continue resumes at the last displayed commit. The overlap catches a shifted
// page boundary before any new rows are published. A jump or search uses the
// same Git traversal for all of its batches.
func (order Order) Continue(ctx context.Context, repo string, offset int, lastID string, emit func([]Commit) error) error {
	if offset < 1 || lastID == "" {
		return ErrHistoryChanged
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	args := append(order.logArgs(), fmt.Sprintf("--skip=%d", offset-1))
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo, "--no-pager"}, args...)...)
	hideConsole(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = readBatches(pipe, lastID, emit)
	if err != nil {
		cause := ctx.Err()
		cancel()
		_ = cmd.Wait()
		if cause != nil {
			return cause
		}
		return err
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func readBatches(src io.Reader, lastID string, emit func([]Commit) error) error {
	r := bufio.NewReader(src)
	var data strings.Builder
	for {
		data.Reset()
		count := PageSize
		if lastID != "" {
			count++
		}
		for i := 0; i < count*commitFields; i++ {
			field, err := r.ReadString(0)
			if err == io.EOF && len(field) == 0 && i%commitFields == 0 {
				break
			}
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			if err != nil {
				return err
			}
			data.WriteString(field)
		}
		rows, err := parse(data.String())
		if err != nil {
			return err
		}
		if lastID != "" {
			if len(rows) == 0 || rows[0].ID != lastID {
				return ErrHistoryChanged
			}
			rows = rows[1:]
			lastID = ""
		}
		if len(rows) > 0 {
			if err := emit(rows); err != nil {
				return err
			}
		}
		if len(rows) < PageSize {
			return nil
		}
	}
}

func readGit(ctx context.Context, repo string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo, "--no-pager"}, args...)...)
	hideConsole(cmd)
	data, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, err
	}
	return data, nil
}

func parse(data string) ([]Commit, error) {
	if data == "" {
		return nil, nil
	}
	fields := strings.Split(strings.TrimSuffix(data, "\x00"), "\x00")
	if len(fields)%commitFields != 0 {
		return nil, messageError("提交记录字段不完整，收到 %d 个字段", len(fields))
	}
	commits := make([]Commit, 0, len(fields)/commitFields)
	for len(fields) > 0 {
		commits = append(commits, Commit{ID: fields[0], Parents: strings.Fields(fields[1]), Author: fields[2], Email: fields[3], Date: fields[4], Refs: fields[5], Subject: fields[6], Body: fields[7]})
		fields = fields[commitFields:]
	}
	return commits, nil
}

// MatchChanges searches added and removed lines, including changes beyond the
// preview limit. Git returns paths only, preserving arbitrary filename bytes.
func MatchChanges(ctx context.Context, repo, base, id, query string) (map[string]bool, error) {
	args := []string{"show", "--format=", "--root", "--diff-merges=first-parent", "--no-show-signature", "--no-notes"}
	if base != "" {
		args = []string{"diff"}
	}
	args = append(args, "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--find-renames", "-i", "-G"+regexp.QuoteMeta(query), "--end-of-options")
	if base != "" {
		args = append(args, base)
	}
	data, err := readGit(ctx, repo, append(args, id, "--")...)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]bool)
	for name := range strings.SplitSeq(string(data), "\x00") {
		if name != "" {
			paths[name] = true
		}
	}
	return paths, nil
}
