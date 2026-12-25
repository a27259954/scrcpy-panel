package proc

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The test binary re-executes itself in two roles: "parent" has no console,
// like the GUI, starts with Ctrl+C disabled, and interrupts a "child".
func TestMain(m *testing.M) {
	switch os.Getenv("PROC_ROLE") {
	case "child":
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		select {
		case <-c:
			os.Exit(42)
		case <-time.After(20 * time.Second):
			os.Exit(1)
		}
	case "parent":
		os.Exit(parent())
	}
	os.Exit(m.Run())
}

func parent() int {
	self, _ := os.Executable()
	cmd := Command(context.Background(), self)
	cmd.Env = append(os.Environ(), "PROC_ROLE=child")
	if cmd.Start() != nil {
		return 2
	}
	time.Sleep(time.Second)
	if !Interrupt(cmd.Process.Pid) {
		cmd.Process.Kill()
		return 3
	}
	cmd.Wait()
	return cmd.ProcessState.ExitCode()
}

func TestInterruptWithoutWindow(t *testing.T) {
	setConsoleCtrlHandler.Call(0, 1) // inherited by the parent role
	defer setConsoleCtrlHandler.Call(0, 0)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), "PROC_ROLE=parent")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
	cmd.Run()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Errorf("exit code %d, want 42 from a clean interrupt", code)
	}
}
