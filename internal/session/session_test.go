package session

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"scrcpy-panel/internal/options"
)

// The test binary doubles as a fake scrcpy.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_SCRCPY") {
	case "fail":
		fmt.Println("INFO: starting")
		fmt.Fprintln(os.Stderr, "[server] ERROR: Camera configuration error")
		os.Exit(1)
	case "hang":
		fmt.Println("INFO: running")
		time.Sleep(time.Minute)
		os.Exit(0)
	case "read":
		fmt.Println("INFO: running")
		io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func start(t *testing.T, behaviour string) (*Manager, Session) {
	t.Helper()
	t.Setenv("FAKE_SCRCPY", behaviour)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{}
	s, err := m.Start(Program{Path: self, Name: "scrcpy", Args: []string{"--serial=abc", "--no-audio"}, Attached: behaviour == "read"}, Session{Serial: "abc", Mode: options.ModeCamera})
	if err != nil {
		t.Fatal(err)
	}
	return m, s
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestFailureIsDiagnosed(t *testing.T) {
	m, s := start(t, "fail")
	if s.Command != "scrcpy --serial=abc --no-audio" {
		t.Errorf("command = %q", s.Command)
	}
	waitFor(t, "exit", func() bool { return m.List()[0].State == StateExited })
	got := m.List()[0]
	if got.ExitCode != 1 || got.Issue != IssueCamera {
		t.Errorf("exit %d, issue %q", got.ExitCode, got.Issue)
	}
	if log := strings.Join(m.Log(s.ID), "\n"); !strings.Contains(log, "INFO: starting") {
		t.Errorf("log = %q", log)
	}
	m.Remove(s.ID)
	if len(m.List()) != 0 {
		t.Error("session not removed")
	}
}

func TestStop(t *testing.T) {
	stopTimeout = 500 * time.Millisecond
	m, s := start(t, "hang")
	waitFor(t, "output", func() bool { return len(m.Log(s.ID)) > 0 })
	m.Remove(s.ID) // must not drop a running session
	m.Stop(s.ID)
	got := m.List()
	if len(got) != 1 || got[0].State != StateExited || got[0].Issue != IssueNone {
		t.Errorf("got %+v", got)
	}
}

func TestStopAttached(t *testing.T) {
	m, s := start(t, "read")
	waitFor(t, "output", func() bool { return len(m.Log(s.ID)) > 0 })
	if m.List()[0].State != StateRunning {
		t.Fatal("ended before it was stopped")
	}
	m.Stop(s.ID)
	if got := m.List()[0]; got.State != StateExited || got.ExitCode != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestDiagnose(t *testing.T) {
	tests := []struct {
		line string
		code int
		want Issue
	}{
		{"", 0, IssueNone},
		{"", 1, IssueUnknown},
		{"", 2, IssueDisconnected},
		{"WARN: Device disconnected", 0, IssueNone},
		{"java.io.IOException: android.hardware.camera2.CameraAccessException: CAMERA_ERROR (3)", 1, IssueCamera},
		{"java.lang.SecurityException: Injecting input events requires the caller to have the INJECT_EVENTS permission", 0, IssueInput},
		{"ERROR: Could not find any ADB device", 1, IssueNoDevice},
		{"ERROR: could not create the virtual camera: 0x80070005 Access is denied.", 1, IssueWebcam},
		{"ERROR: the webcam is already running", 1, IssueWebcamBusy},
	}
	for _, tt := range tests {
		if got := Diagnose([]string{tt.line}, tt.code); got != tt.want {
			t.Errorf("Diagnose(%q, %d) = %q, want %q", tt.line, tt.code, got, tt.want)
		}
	}
}
