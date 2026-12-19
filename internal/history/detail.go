package history

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

type Change struct {
	Path, OldPath  string
	Status         string // Git raw status letter, independent of line counts.
	ObjectID       string // Set for unchanged entries in a commit snapshot.
	Gitlink        bool
	Added, Deleted int
	Binary         bool
}

type Detail struct {
	Body           string
	Files          []Change
	Added, Deleted int
}

// ReadDetail uses the same commit for the message and first-parent comparison.
func ReadDetail(ctx context.Context, repo, id string) (Detail, error) {
	data, err := readGit(ctx, repo, "show", "--no-color", "--no-show-signature", "--no-notes",
		"--no-ext-diff", "--no-textconv", "--format=%b", "--diff-merges=first-parent", "--root",
		"--raw", "--numstat", "-z", "--find-renames", "--end-of-options", id, "--")
	if err != nil {
		return Detail{}, err
	}
	return parseDetail(string(data))
}

// Compare reports the changes needed to go from base to target.
func Compare(ctx context.Context, repo, base, target string) (Detail, error) {
	data, err := readGit(ctx, repo, "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--raw", "--numstat", "-z", "--find-renames", "--end-of-options", base, target, "--")
	if err != nil {
		return Detail{}, err
	}
	return parseStats(string(data))
}

func parseDetail(data string) (Detail, error) {
	invalid := errors.New("提交变更记录不完整")
	body, stats, ok := strings.Cut(data, "\x00")
	if !ok {
		return Detail{}, invalid
	}
	result, err := parseStats(strings.TrimPrefix(stats, "\n"))
	if err != nil {
		return Detail{}, err
	}
	result.Body = strings.TrimSpace(body)
	return result, nil
}

func parseStats(stats string) (Detail, error) {
	invalid := errors.New("提交变更记录不完整")
	var result Detail
	// Git emits the raw section first. Match by both paths, including renames.
	type paths struct{ old, current string }
	statuses := make(map[paths]string)
	for strings.HasPrefix(stats, ":") {
		header, rest, ok := strings.Cut(stats, "\x00")
		fields := strings.Fields(header)
		if !ok || len(fields) != 5 {
			return Detail{}, invalid
		}
		status := fields[4][:1]
		name, rest, ok := strings.Cut(rest, "\x00")
		if !ok || name == "" {
			return Detail{}, invalid
		}
		var old string
		if status == "R" || status == "C" {
			old = name
			name, rest, ok = strings.Cut(rest, "\x00")
			if !ok || name == "" {
				return Detail{}, invalid
			}
		}
		statuses[paths{old, name}] = status
		stats = rest
	}
	hasRaw := len(statuses) > 0
	for stats != "" {
		record, rest, ok := strings.Cut(stats, "\x00")
		fields := strings.SplitN(record, "\t", 3)
		if !ok || len(fields) != 3 {
			return Detail{}, invalid
		}
		file := Change{Path: fields[2]}
		// With -z a rename has an empty path followed by two NUL-delimited names.
		if file.Path == "" {
			file.OldPath, rest, _ = strings.Cut(rest, "\x00")
			file.Path, rest, ok = strings.Cut(rest, "\x00")
			if !ok || file.OldPath == "" || file.Path == "" {
				return Detail{}, invalid
			}
		}
		if hasRaw {
			key := paths{file.OldPath, file.Path}
			file.Status = statuses[key]
			if file.Status == "" {
				return Detail{}, invalid
			}
			delete(statuses, key)
		}
		if fields[0] == "-" && fields[1] == "-" {
			file.Binary = true
		} else {
			add, errA := strconv.Atoi(fields[0])
			del, errD := strconv.Atoi(fields[1])
			if errA != nil || errD != nil || add < 0 || del < 0 {
				return Detail{}, invalid
			}
			file.Added, file.Deleted = add, del
			result.Added += add
			result.Deleted += del
		}
		result.Files = append(result.Files, file)
		stats = rest
	}
	if len(statuses) != 0 {
		return Detail{}, invalid
	}
	return result, nil
}
