package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-beta\.[1-9][0-9]*)?$`)

func localReleaseVersion(ctx context.Context) (string, error) {
	// Long format always ends in -<distance>-g<hash>, including on a tag.
	out, err := output(ctx, "git", "-C", ".", "describe", "--tags", "--long", "--always", "--abbrev=10", "--match", "v[0-9]*.[0-9]*.[0-9]*")
	if err != nil {
		return "", fmt.Errorf("cannot determine release version, specify -version: %w", err)
	}
	description := strings.TrimSpace(out)
	parts := strings.Split(description, "-")
	if len(parts) < 3 {
		return "0.0.0+g" + description, nil
	}
	n := len(parts)
	tag, distance, hash := strings.Join(parts[:n-2], "-"), parts[n-2], parts[n-1]
	if !releaseTag.MatchString(tag) {
		return "0.0.0+" + hash, nil
	}
	version := strings.TrimPrefix(tag, "v")
	if distance != "0" {
		version += "+" + distance + "." + hash
	}
	return version, nil
}

func ciVersion(ctx context.Context) (string, error) {
	ref := os.Getenv("GITHUB_REF_NAME")
	if os.Getenv("GITHUB_REF_TYPE") == "tag" && releaseTag.MatchString(ref) {
		if _, err := output(ctx, "git", "-C", ".", "merge-base", "--is-ancestor", "HEAD", "refs/remotes/origin/main"); err != nil {
			return "", fmt.Errorf("release commit must be on origin/main: %w", err)
		}
		return strings.TrimPrefix(ref, "v"), nil
	}
	sha := os.Getenv("GITHUB_SHA")
	if !regexp.MustCompile(`^[0-9a-fA-F]{10,}$`).MatchString(sha) {
		return "", errors.New("missing or invalid GITHUB_SHA")
	}
	return "git-" + sha[:10], nil
}

func verify(ctx context.Context, app, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	count, err := output(ctx, "git", "-C", ".", "rev-list", "--count", "--all", "--max-count=500")
	if err != nil {
		return err
	}
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-version"}, "GitKite " + version},
		{[]string{"-summary", "."}, strings.TrimSpace(count) + " commits"},
	} {
		got, err := output(ctx, app, test.args...)
		if err != nil {
			return err
		}
		if strings.TrimSpace(got) != test.want {
			return fmt.Errorf("%s %v: got %q, want %q", app, test.args, got, test.want)
		}
		fmt.Println(test.want)
	}
	return writeChecksum(app)
}

func writeChecksum(app string) error {
	file, err := os.Open(app)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	line := fmt.Sprintf("%x  %s\n", hash.Sum(nil), filepath.Base(app))
	if err := os.WriteFile(app+".sha256", []byte(line), 0644); err != nil {
		return err
	}
	fmt.Print(line)
	return nil
}
