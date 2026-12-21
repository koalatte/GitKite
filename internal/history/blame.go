package history

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LineRange uses inclusive, one-based line numbers in the requested revision.
type LineRange struct{ First, Last int }

type BlameSpan struct {
	LineRange
	ID, Author string
	Date       time.Time
}

type Blame []BlameSpan

func (b Blame) At(line int) (BlameSpan, bool) {
	i, ok := slices.BinarySearchFunc(b, line, func(span BlameSpan, n int) int {
		if n < span.First {
			return 1
		}
		if n > span.Last {
			return -1
		}
		return 0
	})
	if !ok {
		return BlameSpan{}, false
	}
	return b[i], true
}

func ReadBlame(ctx context.Context, repo, id, path string, ranges []LineRange) (Blame, error) {
	// git blame treats --end-of-options as the revision separator.
	if id == "" || strings.HasPrefix(id, "-") {
		return nil, errors.New("无效的提交 ID")
	}
	args := []string{"--literal-pathspecs", "blame", "--incremental", "--no-textconv"}
	// Keep the argument list bounded even for a patch with thousands of hunks.
	if len(ranges) > 128 {
		ranges = []LineRange{{ranges[0].First, ranges[len(ranges)-1].Last}}
	}
	for _, r := range ranges {
		args = append(args, "-L", fmt.Sprintf("%d,%d", r.First, r.Last))
	}
	data, err := readGit(ctx, repo, append(args, id, "--", path)...)
	if err != nil {
		return nil, err
	}
	return parseBlame(string(data))
}

// Incremental output omits file contents and repeats commit metadata only
// once. Groups arrive in discovery order, not in destination line order.
func parseBlame(data string) (Blame, error) {
	invalid := errors.New("逐行追溯记录不完整")
	commits := make(map[string]BlameSpan)
	var spans Blame
	for data != "" {
		header, rest, _ := strings.Cut(data, "\n")
		fields := strings.Fields(header)
		if len(fields) != 4 {
			return nil, invalid
		}
		first, err := strconv.Atoi(fields[2])
		count, countErr := strconv.Atoi(fields[3])
		if err != nil || countErr != nil || first < 1 || count < 1 {
			return nil, invalid
		}
		span := commits[fields[0]]
		for {
			line, next, ok := strings.Cut(rest, "\n")
			if !ok {
				return nil, invalid
			}
			rest = next
			name, value, _ := strings.Cut(line, " ")
			if name == "filename" {
				break
			}
			switch name {
			case "author":
				span.Author = strings.Clone(value)
			case "author-time":
				seconds, err := strconv.ParseInt(value, 10, 64)
				if err != nil {
					return nil, invalid
				}
				span.Date = time.Unix(seconds, 0)
			}
		}
		if span.Date.IsZero() {
			return nil, invalid
		}
		if span.ID == "" {
			span.ID = strings.Clone(fields[0])
			commits[span.ID] = span
		}
		span.LineRange = LineRange{first, first + count - 1}
		spans = append(spans, span)
		data = rest
	}
	slices.SortFunc(spans, func(a, b BlameSpan) int { return cmp.Compare(a.First, b.First) })
	return spans, nil
}
