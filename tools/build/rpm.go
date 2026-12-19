package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vivaui/viva/tools/debpkg"
	"github.com/vivaui/viva/tools/linuxicon"
	"github.com/vivaui/viva/tools/manifest"
	"github.com/vivaui/viva/tools/rpmpkg"
)

// Viva 0.7.1 applies linux.depends only to Debian packages. Use its RPM
// writer directly to include Git alongside Viva's runtime capabilities.
func packageRPM(version string) error {
	m, err := manifest.Load(".")
	if err != nil {
		return err
	}
	if !m.Found {
		return fmt.Errorf("missing viva.toml")
	}
	program, err := os.ReadFile(filepath.Join("bin", m.App.Executable))
	if err != nil {
		return err
	}
	icon, err := os.ReadFile(m.Path(m.App.Icon))
	if err != nil {
		return err
	}
	icons, _, err := linuxicon.Render(icon)
	if err != nil {
		return err
	}
	pkg := rpmpkg.Package{
		App: debpkg.Package{
			Executable: m.App.Executable, Name: m.App.Name, ID: m.App.ID,
			Version: strings.Replace(version, "-", "~", 1), Arch: runtime.GOARCH, Maintainer: m.App.Name,
			Homepage: m.Linux.Homepage, Comment: m.Linux.Comment,
			Category: m.Linux.LinuxCategory(), Keywords: m.Linux.Keywords,
			Program: program, Icons: icons,
		},
		Requires: []string{
			"git", "libxcb.so.1()(64bit)", "libcairo.so.2()(64bit)",
			"libfontconfig.so.1()(64bit)", "libpango-1.0.so.0()(64bit)",
			"libpangocairo-1.0.so.0()(64bit)", "libgobject-2.0.so.0()(64bit)",
		},
		Recommends: []string{"libxcb-cursor.so.0()(64bit)", "libvulkan.so.1()(64bit)"},
	}
	name, err := pkg.FileName()
	if err != nil {
		return err
	}
	var data bytes.Buffer
	if err := pkg.Write(&data); err != nil {
		return err
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join("dist", name), data.Bytes(), 0644)
}
