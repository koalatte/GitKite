package history

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

type Checkout struct {
	Branch     string
	DetachedID string
}

func ReadCheckout(ctx context.Context, repo string) (Checkout, error) {
	head, err := readGit(ctx, repo, "symbolic-ref", "--quiet", "HEAD")
	if err == nil {
		return Checkout{Branch: strings.TrimPrefix(strings.TrimSpace(string(head)), "refs/heads/")}, nil
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return Checkout{}, err
	}
	id, err := readGit(ctx, repo, "rev-parse", "--verify", "--short", "HEAD")
	if err != nil {
		return Checkout{}, err
	}
	return Checkout{DetachedID: strings.TrimSpace(string(id))}, nil
}

type Reference struct {
	Name, ID string
}

func ResolveHead(ctx context.Context, repo string) (string, error) {
	id, err := readGit(ctx, repo, "rev-parse", "--verify", "HEAD")
	return strings.TrimSpace(string(id)), err
}

type References struct {
	Local, Remote, Tags []Reference
}

// Older stash entries live in the reflog and may be absent from log --all.
func ReadStashes(ctx context.Context, repo string) ([]Reference, error) {
	data, err := readGit(ctx, repo, "stash", "list", "--no-color", "--no-show-signature", "--no-notes", "-z", "--format=%H%x00%gs")
	if err != nil || len(data) == 0 {
		return nil, err
	}
	var refs []Reference
	for rest := string(data); rest != ""; {
		id, fields, ok := strings.Cut(rest, "\x00")
		subject, next, complete := strings.Cut(fields, "\x00")
		if !ok || !complete || id == "" {
			return nil, errors.New("贮藏记录不完整")
		}
		name := "stash@{" + strconv.Itoa(len(refs)) + "}  " + subject
		refs = append(refs, Reference{Name: name, ID: id})
		rest = next
	}
	return refs, nil
}

func ReadReferences(ctx context.Context, repo string) (References, error) {
	data, err := readGit(ctx, repo, "for-each-ref", "--sort=-committerdate", "--format=%(refname)%00%(objectname)%00%(*objectname)%00%(symref)", "refs/heads/", "refs/remotes/", "refs/tags/")
	if err != nil {
		return References{}, err
	}
	var refs References
	for line := range strings.Lines(string(data)) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\x00")
		if len(fields) != 4 {
			return References{}, errors.New("引用记录不完整")
		}
		if fields[3] != "" {
			continue
		} // Skip symbolic aliases such as origin/HEAD.
		id := fields[1]
		if fields[2] != "" {
			id = fields[2]
		} // Annotated tags point at a tag object.
		name := fields[0]
		switch {
		case strings.HasPrefix(name, "refs/heads/"):
			refs.Local = append(refs.Local, Reference{strings.TrimPrefix(name, "refs/heads/"), id})
		case strings.HasPrefix(name, "refs/remotes/"):
			refs.Remote = append(refs.Remote, Reference{strings.TrimPrefix(name, "refs/remotes/"), id})
		case strings.HasPrefix(name, "refs/tags/"):
			refs.Tags = append(refs.Tags, Reference{strings.TrimPrefix(name, "refs/tags/"), id})
		}
	}
	return refs, nil
}
