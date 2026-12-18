package main

import (
	"context"
	"debug/pe"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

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
		flags += " -H=windowsgui"
	}
	if err := os.MkdirAll(filepath.Dir(app), 0755); err != nil {
		return err
	}
	if err := os.Remove(app + ".sha256"); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := runGo(ctx, "build", "-mod=readonly", "-trimpath", "-ldflags", flags, "-o", app, "./cmd/gitkite"); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		if err := checkWindowsGUI(app); err != nil {
			return err
		}
	}
	fmt.Println(app, version)
	return nil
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
