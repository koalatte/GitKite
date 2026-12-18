// Package history reads a bounded snapshot of a local Git repository.
package history

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type Commit struct {
	ID                                 string
	Parents                            []string
	Author, Email, Date, Refs, Subject string
}

func Read(ctx context.Context, repo string) ([]Commit, error) {
	data, err := readGit(ctx, repo, "log", "--all", "--topo-order", "--max-count=500", "--no-show-signature", "--no-color", "-z", "--date=format-local:%Y-%m-%d %H:%M", "--format=%H%x00%P%x00%an%x00%ae%x00%ad%x00%D%x00%s")
	if err != nil {
		return nil, err
	}
	return parse(string(data))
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
	const size = 7
	if len(fields)%size != 0 {
		return nil, fmt.Errorf("提交记录字段不完整，收到 %d 个字段", len(fields))
	}
	commits := make([]Commit, 0, len(fields)/size)
	for len(fields) > 0 {
		commits = append(commits, Commit{ID: fields[0], Parents: strings.Fields(fields[1]), Author: fields[2], Email: fields[3], Date: fields[4], Refs: fields[5], Subject: fields[6]})
		fields = fields[size:]
	}
	return commits, nil
}
