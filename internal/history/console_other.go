//go:build !windows

package history

import "os/exec"

func hideConsole(*exec.Cmd) {}
