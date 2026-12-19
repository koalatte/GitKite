package main

import (
	"bytes"
	"context"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"

	"github.com/vivaui/viva/tools/appbundle"
	"github.com/vivaui/viva/tools/winpkg"
	"github.com/vivaui/viva/tools/winres"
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
		flags += " -H=windows"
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
		if err := addWindowsIcon(app); err != nil {
			return err
		}
		if err := checkWindowsGUI(app); err != nil {
			return err
		}
	} else if runtime.GOOS == "darwin" {
		if err := addMacOSIcon(app); err != nil {
			return err
		}
	}
	fmt.Println(app, version)
	return nil
}

func addWindowsIcon(app string) error {
	icon, _, err := winpkg.LoadIcon("internal/workbench/gitkite_coral.png")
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

func addMacOSIcon(app string) error {
	data, err := os.ReadFile("internal/workbench/gitkite_coral.png")
	if err != nil {
		return err
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	icon, _, err := appbundle.EncodeICNS(picture)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(filepath.Dir(app), "gitkite.icns"), icon, 0644)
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
