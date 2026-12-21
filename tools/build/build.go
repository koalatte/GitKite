package main

import (
	"context"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vivaui/viva/tools/winpkg"
	"github.com/vivaui/viva/tools/winres"
)

// macOSMinSystem is the oldest macOS the program runs on. It must match
// [mac] min_system in viva.toml, which viva package checks against the binary.
const macOSMinSystem = "12.0"

// buildEnv pins cgo per target. Viva reaches Cocoa through cgo on macOS, and
// without a deployment target the program refuses older systems than the
// builder's. Linux and Windows use purego, so cgo stays off and the Linux
// program does not depend on the builder's glibc.
func buildEnv(goos string, base []string) []string {
	env := append([]string(nil), base...)
	if goos != "darwin" {
		return append(env, "CGO_ENABLED=0")
	}
	env = append(env, "CGO_ENABLED=1")
	flag := "-mmacosx-version-min=" + macOSMinSystem
	for _, name := range []string{"CGO_CFLAGS", "CGO_LDFLAGS"} {
		value := flag
		for _, entry := range base {
			if existing, ok := strings.CutPrefix(entry, name+"="); ok && existing != "" {
				value = existing + " " + flag
			}
		}
		env = append(env, name+"="+value)
	}
	return env
}

func check(ctx context.Context) error {
	files, err := output(ctx, "gofmt", "-l", "cmd", "internal", "tools")
	if err != nil {
		return err
	}
	if files != "" {
		return fmt.Errorf("run go fmt ./... to format:\n%s", files)
	}
	for _, args := range [][]string{
		{"mod", "verify"},
		{"mod", "tidy", "-diff"},
		{"vet", "-mod=readonly", "./..."},
		{"test", "-mod=readonly", "-count=1", "./..."},
	} {
		if err := runGo(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

func build(ctx context.Context, app, version string, release bool) error {
	flags := "-X main.version=" + version
	if release {
		flags += " -s -w"
	}
	if runtime.GOOS == "windows" {
		flags += " -H=windows"
	}
	if err := os.MkdirAll(filepath.Dir(app), 0755); err != nil {
		return err
	}
	// Go may reuse an existing output whose build ID still matches even after
	// we add Windows resources. Always patch a fresh executable.
	stage, err := os.MkdirTemp(filepath.Dir(app), ".build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	program := filepath.Join(stage, filepath.Base(app))
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-ldflags", flags, "-o", program, "./cmd/gitkite")
	cmd.Env = buildEnv(runtime.GOOS, os.Environ())
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", cmd, err)
	}
	if runtime.GOOS == "windows" {
		if err := addWindowsIcon(program); err != nil {
			return err
		}
		if err := checkWindowsGUI(program); err != nil {
			return err
		}
	}
	if err := os.Remove(app + ".sha256"); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(program, app); err != nil {
		return err
	}
	fmt.Println(app, version)
	return nil
}

func addWindowsIcon(app string) error {
	icon, _, err := winpkg.LoadIcon("internal/workbench/icons/gitkite_coral.png")
	if err != nil {
		return err
	}
	exe, err := os.ReadFile(app)
	if err != nil {
		return err
	}
	patched, err := winres.Patch(exe, icon, winres.Info{})
	if err != nil {
		return err
	}
	peOffset := int(binary.LittleEndian.Uint32(patched[0x3c:]))
	subsystemOffset := peOffset + 24 + 68
	if subsystemOffset+2 > len(patched) {
		return fmt.Errorf("%s: invalid PE optional header", app)
	}
	binary.LittleEndian.PutUint16(patched[subsystemOffset:], pe.IMAGE_SUBSYSTEM_WINDOWS_GUI)
	return os.WriteFile(app, patched, 0755)
}

func checkWindowsGUI(app string) error {
	file, err := pe.Open(app)
	if err != nil {
		return err
	}
	defer file.Close()
	var subsystem uint16
	switch header := file.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		subsystem = header.Subsystem
	case *pe.OptionalHeader32:
		subsystem = header.Subsystem
	}
	if subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		return fmt.Errorf("%s: expected Windows GUI subsystem, got %d", app, subsystem)
	}
	return nil
}
