package main

import (
	"path/filepath"
	"testing"
)

func TestRepeatWindowsBuild(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	app := filepath.Join(t.TempDir(), "gitkite.exe")
	for i := 1; i <= 2; i++ {
		if err := build(t.Context(), app, "dev", false); err != nil {
			t.Fatalf("build %d: %v", i, err)
		}
	}
}
