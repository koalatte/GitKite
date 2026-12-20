package history

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"regexp"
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
	Upstreams           map[string]string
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
	data, err := readGit(ctx, repo, "for-each-ref", "--sort=-committerdate", "--format=%(refname)%00%(objectname)%00%(*objectname)%00%(symref)%00%(upstream)", "refs/heads/", "refs/remotes/", "refs/tags/")
	if err != nil {
		return References{}, err
	}
	var refs References
	for line := range strings.Lines(string(data)) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\x00")
		if len(fields) != 5 {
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
			local := strings.TrimPrefix(name, "refs/heads/")
			refs.Local = append(refs.Local, Reference{local, id})
			if remote, ok := strings.CutPrefix(fields[4], "refs/remotes/"); ok {
				if refs.Upstreams == nil {
					refs.Upstreams = make(map[string]string)
				}
				refs.Upstreams[local] = remote
			}
		case strings.HasPrefix(name, "refs/remotes/"):
			refs.Remote = append(refs.Remote, Reference{strings.TrimPrefix(name, "refs/remotes/"), id})
		case strings.HasPrefix(name, "refs/tags/"):
			refs.Tags = append(refs.Tags, Reference{strings.TrimPrefix(name, "refs/tags/"), id})
		}
	}
	return refs, nil
}

var githubProjectName = regexp.MustCompile("^[A-Za-z0-9-]+/[A-Za-z0-9_.-]+$")

// GitHubProject returns only the public host's owner/repo path, never userinfo.
func GitHubProject(ctx context.Context, repo string) string {
	raw, err := readGit(ctx, repo, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	remote := strings.TrimSpace(string(raw))
	project, scp := strings.CutPrefix(remote, "git@github.com:")
	if !scp {
		u, err := url.Parse(remote)
		if err != nil || !strings.EqualFold(u.Hostname(), "github.com") || (u.Scheme != "https" && u.Scheme != "ssh" && u.Scheme != "git") {
			return ""
		}
		project = strings.TrimPrefix(u.Path, "/")
	}
	project = strings.TrimSuffix(strings.TrimSuffix(project, "/"), ".git")
	if !githubProjectName.MatchString(project) || strings.HasSuffix(project, "/.") || strings.HasSuffix(project, "/..") {
		return ""
	}
	return project
}

// GitHubAuthors limits lookups to commits already reachable from origin.
// Map each email to a single published example even when HEAD is local.
type GitHubAuthors struct {
	Project string
	Commits map[string]string
}

func ReadGitHubAuthors(ctx context.Context, repo string) (GitHubAuthors, error) {
	project := GitHubProject(ctx, repo)
	if project == "" {
		return GitHubAuthors{}, nil
	}
	data, err := readGit(ctx, repo, "log", "--remotes=origin", "--max-count=2000", "--no-show-signature", "--format=%H%x00%ae", "-z")
	if err != nil {
		return GitHubAuthors{}, err
	}
	authors := GitHubAuthors{Project: project, Commits: make(map[string]string)}
	fields := strings.Split(string(data), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		email := strings.ToLower(strings.TrimSpace(fields[i+1]))
		if _, ok := authors.Commits[email]; !ok {
			authors.Commits[email] = fields[i]
		}
	}
	return authors, nil
}
