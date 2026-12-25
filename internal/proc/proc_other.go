//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

func hide(*exec.Cmd) {}

func interrupt(pid int) bool { return syscall.Kill(pid, syscall.SIGINT) == nil }
