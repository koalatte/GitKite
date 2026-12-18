package history

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

// Keep the preview bounded even if a single generated file is very large.
const maxPreviewBytes = 1 << 20

type Patch struct {
	Text      string
	Truncated bool
}

type previewBuffer struct {
	buf       bytes.Buffer
	truncated bool
}

func (b *previewBuffer) Write(data []byte) (int, error) {
	keep := min(len(data), maxPreviewBytes-b.buf.Len())
	b.buf.Write(data[:keep])
	if keep < len(data) {
		b.truncated = true
	}
	return len(data), nil
}

// ReadPatch matches ReadDetail's first-parent comparison, including root commits.
func ReadPatch(ctx context.Context, repo, id string, file Change) (Patch, error) {
	args := []string{"-C", repo, "--no-pager", "--literal-pathspecs", "show",
		"--format=", "--no-color", "--no-show-signature", "--no-notes", "--no-ext-diff", "--no-textconv",
		"--diff-merges=first-parent", "--root", "--find-renames", "--patch", "--end-of-options", id, "--", file.Path}
	return readPatch(ctx, args, file.OldPath)
}

func ComparePatch(ctx context.Context, repo, base, target string, file Change) (Patch, error) {
	args := []string{"-C", repo, "--no-pager", "--literal-pathspecs", "diff", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", "--patch", "--end-of-options", base, target, "--", file.Path}
	return readPatch(ctx, args, file.OldPath)
}

func readPatch(ctx context.Context, args []string, oldPath string) (Patch, error) {
	if oldPath != "" {
		args = append(args, oldPath)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	hideConsole(cmd)
	var out previewBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Patch{}, ctx.Err()
		}
		return Patch{}, err
	}
	if out.buf.Len() == 0 {
		return Patch{}, errors.New("找不到所选提交的文件差异")
	}
	return Patch{Text: out.buf.String(), Truncated: out.truncated}, nil
}
