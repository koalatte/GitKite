package history

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

// Keep the preview bounded even if a single generated file is very large.
const maxPreviewBytes = 1 << 20

type Patch struct {
	Text      string
	Truncated bool
	Binary    bool
}

// A full-context hunk needs at most one context line per preview byte.
// Keep Git's alignment and both line numbers even in the full-file view.
type PatchOptions struct{ Full bool }

func (o PatchOptions) contextArg() string {
	if o.Full {
		return "--unified=" + strconv.Itoa(maxPreviewBytes)
	}
	return "--unified=3"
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
	return PatchOptions{}.Read(ctx, repo, "", id, file)
}

func (o PatchOptions) Read(ctx context.Context, repo, base, id string, file Change) (Patch, error) {
	args := []string{"-C", repo, "--no-pager", "--literal-pathspecs"}
	if base != "" {
		args = append(args, "diff")
	} else {
		args = append(args, "show", "--format=", "--no-show-signature", "--no-notes", "--diff-merges=first-parent", "--root")
	}
	args = append(args, "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", o.contextArg(), "--end-of-options")
	if base != "" {
		args = append(args, base)
	}
	patch, err := readPatch(ctx, append(args, id, "--", file.Path), file.OldPath)
	if err == nil && o.Full && metadataOnly(patch) {
		return unchangedPatch(ctx, repo, id+":"+file.Path)
	}
	return patch, err
}

// Pure renames and permission changes have no hunk even with -U enabled.
func metadataOnly(p Patch) bool {
	return !p.Truncated && !p.Binary && !strings.Contains(p.Text, "\n@@ ") && (strings.Contains(p.Text, "similarity index 100%") || strings.Contains(p.Text, "\nold mode "))
}

func unchangedPatch(ctx context.Context, repo, object string) (Patch, error) {
	content, err := ReadSnapshotFile(ctx, repo, Change{ObjectID: object})
	if err != nil || content.Binary || content.Text == "" {
		return content, err
	}
	var patch strings.Builder
	patch.WriteString("@@ -1 +1 @@\n")
	for line := range strings.Lines(content.Text) {
		patch.WriteByte(' ')
		patch.WriteString(line)
	}
	content.Text = patch.String()
	return content, nil
}

func ComparePatch(ctx context.Context, repo, base, target string, file Change) (Patch, error) {
	return PatchOptions{}.Read(ctx, repo, base, target, file)
}

func readPatch(ctx context.Context, args []string, oldPath string) (Patch, error) {
	if oldPath != "" {
		args = append(args, oldPath)
	}
	patch, err := readPreview(ctx, args)
	if err == nil && patch.Text == "" {
		return Patch{}, errors.New("找不到所选提交的文件差异")
	}
	return patch, err
}

func ReadSnapshotFile(ctx context.Context, repo string, file Change) (Patch, error) {
	if file.Gitlink {
		return Patch{Text: "子模块提交 " + file.ObjectID}, nil
	}
	return readPreview(ctx, []string{"-C", repo, "cat-file", "blob", "--end-of-options", file.ObjectID})
}

func readPreview(ctx context.Context, args []string) (Patch, error) {
	return capturePreview(ctx, args, false)
}

func capturePreview(ctx context.Context, args []string, noIndex bool) (Patch, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	hideConsole(cmd)
	var out previewBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Patch{}, ctx.Err()
		}
		// --no-index returns 1 when the new file differs from /dev/null.
		var exit *exec.ExitError
		if !noIndex || !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return Patch{}, err
		}
	}
	if bytes.IndexByte(out.buf.Bytes(), 0) >= 0 {
		return Patch{Binary: true}, nil
	}
	return Patch{Text: out.buf.String(), Truncated: out.truncated}, nil
}
