// Package proc starts and stops helper processes without flashing console
// windows.
package proc

import (
	"context"
	"os/exec"
	"time"
)

// Command is exec.CommandContext for a background tool.
func Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	// adb may leave a server behind that inherited our pipes; do not wait for
	// it to close them.
	cmd.WaitDelay = time.Second
	hide(cmd)
	return cmd
}

// Interrupt asks the process to exit cleanly, so that scrcpy can finalise
// recordings and restore the device state. It reports whether the request was
// delivered.
func Interrupt(pid int) bool { return interrupt(pid) }
