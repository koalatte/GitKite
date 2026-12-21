// Command build runs GitKite's local and CI builds from the repository root.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
)

const usage = "usage: go run ./tools/build check | build [-release] [-version V] | verify [-ci | -version V] | release [-version V] | rpm -version V"

func main() {
	if err := dispatch(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func dispatch(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	action := args[0]
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	var version string
	var release, ci bool
	switch action {
	case "check":
		if len(args) != 1 {
			return errors.New(usage)
		}
		return check(ctx)
	case "build":
		flags.BoolVar(&release, "release", false, "build with release flags only")
	case "rpm":
		if runtime.GOOS != "linux" {
			return errors.New("package the verified Linux executable on Linux")
		}
	case "verify", "release":
		release = true
		if action == "verify" {
			flags.BoolVar(&ci, "ci", false, "derive version from GitHub Actions")
		}
	default:
		return errors.New(usage)
	}
	flags.StringVar(&version, "version", version, "version embedded in GitKite")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || (ci && flags.NFlag() > 1) {
		return errors.New(usage)
	}
	var err error
	switch {
	case ci:
		version, err = ciVersion(ctx)
	case version == "" && release:
		version, err = localReleaseVersion(ctx)
	case version == "":
		version = "dev"
	}
	if err != nil {
		return err
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.+_-]*$`).MatchString(version) {
		return fmt.Errorf("invalid version %q", version)
	}
	if action == "rpm" {
		return packageRPM(version)
	}
	if action != "build" {
		if err := check(ctx); err != nil {
			return err
		}
	}
	app := filepath.Join("bin", "gitkite")
	if runtime.GOOS == "windows" {
		app += ".exe"
	}
	if err := build(ctx, app, version, release); err != nil {
		return err
	}
	if action == "build" {
		return nil
	}
	return verify(ctx, app, version)
}

func runGo(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", cmd, err)
	}
	return nil
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s: %w", cmd, err)
	}
	return string(data), nil
}
