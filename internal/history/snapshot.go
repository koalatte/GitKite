package history

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

// Snapshot lists paths present at id, annotating surviving changes by their new path.
func Snapshot(ctx context.Context, repo, id string, changes []Change) ([]Change, error) {
	data, err := readGit(ctx, repo, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", id)
	if err != nil {
		return nil, err
	}
	changed := make(map[string]*Change, len(changes))
	for i := range changes {
		changed[changes[i].Path] = &changes[i]
	}
	var files []Change
	for record := range strings.SplitSeq(string(data), "\x00") {
		if record == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		header, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || name == "" {
			return nil, errors.New("提交文件记录不完整")
		}
		file := Change{Path: name, ObjectID: fields[2], Gitlink: fields[1] == "commit"}
		if change := changed[name]; change != nil {
			file = *change
		}
		files = append(files, file)
	}
	return files, nil
}

// MatchSnapshot searches the selected commit, including unchanged text files.
func MatchSnapshot(ctx context.Context, repo, id, query string) (map[string]bool, error) {
	// Git 2.43 grep treats --end-of-options as a revision. Reject option-like
	// revisions before passing the tree and explicit path separator.
	if id == "" || strings.HasPrefix(id, "-") {
		return nil, errors.New("无效的提交 ID")
	}
	data, err := readGit(ctx, repo, "grep", "-I", "-i", "-l", "-z", "-F", "--full-name", "-e", query, id, "--")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return nil, nil
		}
		return nil, err
	}
	paths := make(map[string]bool)
	for name := range strings.SplitSeq(string(data), "\x00") {
		if path, ok := strings.CutPrefix(name, id+":"); ok {
			paths[path] = true
		}
	}
	return paths, nil
}
