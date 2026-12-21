package history

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// GitDir is worktree-specific, including for linked worktrees and submodules.
func GitDir(ctx context.Context, repo string) (string, error) {
	return (Action{Repo: repo}).git(ctx, "rev-parse", "--absolute-git-dir")
}

func PickHead(dir string) string {
	if dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "CHERRY_PICK_HEAD"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

type CheckoutWatch struct {
	Repo, Dir, Branch, DetachedID, Pick string
}

// Read the small per-worktree HEAD file while idle. Start Git only on a
// change, so switching to a branch at the same commit is also detected.
func (watch CheckoutWatch) Wait(ctx context.Context) (string, error) {
	expected := watch.DetachedID
	if watch.Branch != "" {
		expected = "ref: refs/heads/" + watch.Branch
	}
	tick := time.NewTicker(650 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-tick.C:
			data, err := os.ReadFile(filepath.Join(watch.Dir, "HEAD"))
			if err != nil {
				continue
			}
			if strings.TrimSpace(string(data)) == expected && PickHead(watch.Dir) == watch.Pick {
				continue
			}
			read, cancel := context.WithTimeout(ctx, 5*time.Second)
			id, _ := ResolveHead(read, watch.Repo) // An unborn branch has no ID.
			cancel()
			return id, ctx.Err()
		}
	}
}
