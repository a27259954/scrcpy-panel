// Package session runs scrcpy and webcam processes and keeps track of them.
package session

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"scrcpy-panel/internal/options"
	"scrcpy-panel/internal/proc"
)

type State string

const (
	StateRunning  State = "running"
	StateStopping State = "stopping"
	StateExited   State = "exited"
)

const maxLogLines = 1000

// stopTimeout is how long scrcpy may take to finalise a recording.
var stopTimeout = 8 * time.Second

// Program is what a session runs.
type Program struct {
	Path string
	Name string // shown instead of Path
	Args []string
	Env  []string
	// Attached programs end when their standard input is closed. Others, like
	// scrcpy, are interrupted, and outlive this application if it closes first.
	Attached bool
}

// Command is the command line to show for p.
func (p Program) Command() string { return options.Join(append([]string{p.Name}, p.Args...)) }

// Session is a snapshot of one process.
type Session struct {
	ID        string       `json:"id"`
	Serial    string       `json:"serial"`
	Name      string       `json:"name"` // preset name, may be empty
	Mode      options.Mode `json:"mode"`
	Command   string       `json:"command"`
	StartedAt int64        `json:"startedAt"` // Unix milliseconds
	State     State        `json:"state"`
	ExitCode  int          `json:"exitCode"`
	Issue     Issue        `json:"issue"`
}

// LogLine is one line of output of a session.
type LogLine struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type running struct {
	Session
	interrupt func()
	kill      func() error
	log       []string
	done      chan struct{}
}

// Manager owns the sessions. The callbacks may be called from any goroutine.
type Manager struct {
	OnChange func([]Session)
	OnLog    func(LogLine)

	mu       sync.Mutex
	next     int
	sessions map[string]*running
}

// Start launches p.
func (m *Manager) Start(p Program, s Session) (Session, error) {
	// Not tied to a context: sessions may outlive the application window.
	cmd := proc.Command(context.Background(), p.Path, p.Args...)
	cmd.Env = p.Env
	r, w, err := os.Pipe()
	if err != nil {
		return Session{}, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	interrupt := func() { proc.Interrupt(cmd.Process.Pid) }
	if p.Attached {
		in, err := cmd.StdinPipe()
		if err != nil {
			r.Close()
			w.Close()
			return Session{}, err
		}
		interrupt = func() { in.Close() }
	}
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		return Session{}, err
	}
	w.Close()

	m.mu.Lock()
	if m.sessions == nil {
		m.sessions = map[string]*running{}
	}
	// A new attempt supersedes the finished ones on the same device.
	for id, old := range m.sessions {
		if old.Serial == s.Serial && old.State == StateExited {
			delete(m.sessions, id)
		}
	}
	m.next++
	s.ID = strconv.Itoa(m.next)
	s.Command = p.Command()
	s.StartedAt = time.Now().UnixMilli()
	s.State = StateRunning
	run := &running{Session: s, interrupt: interrupt, kill: cmd.Process.Kill, done: make(chan struct{})}
	m.sessions[s.ID] = run
	m.mu.Unlock()

	go m.supervise(run, cmd, r)
	m.changed()
	return s, nil
}

func (m *Manager) supervise(run *running, cmd *exec.Cmd, out *os.File) {
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		m.readLog(run, out)
	}()
	cmd.Wait()
	// An adb server started by scrcpy may keep the pipe open.
	select {
	case <-drained:
	case <-time.After(time.Second):
	}
	out.Close()

	m.mu.Lock()
	code := cmd.ProcessState.ExitCode()
	if run.State == StateStopping {
		run.Issue = IssueNone
	} else {
		run.Issue = Diagnose(run.log, code)
	}
	run.State, run.ExitCode = StateExited, code
	m.mu.Unlock()
	close(run.done)
	m.changed()
}

func (m *Manager) readLog(run *running, out io.Reader) {
	br := bufio.NewReader(out)
	for {
		text, err := br.ReadString('\n')
		if text = strings.TrimRight(text, "\r\n"); text != "" {
			// adb rewrites its progress line with carriage returns.
			if i := strings.LastIndexByte(text, '\r'); i >= 0 {
				text = text[i+1:]
			}
			m.mu.Lock()
			run.log = append(run.log, text)
			if len(run.log) > maxLogLines {
				run.log = append([]string{}, run.log[len(run.log)-maxLogLines:]...)
			}
			blocked := run.Issue == IssueNone && Diagnose([]string{text}, 0) == IssueInput
			if blocked {
				run.Issue = IssueInput
			}
			m.mu.Unlock()
			if m.OnLog != nil {
				m.OnLog(LogLine{run.ID, text})
			}
			if blocked {
				m.changed()
			}
		}
		if err != nil {
			return
		}
	}
}

// List returns the sessions, oldest first.
func (m *Manager) List() []Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Session, 0, len(m.sessions))
	for _, r := range m.sessions {
		out = append(out, r.Session)
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := strconv.Atoi(out[i].ID)
		b, _ := strconv.Atoi(out[j].ID)
		return a < b
	})
	return out
}

// Log returns the retained output of a session.
func (m *Manager) Log(id string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.sessions[id]; r != nil {
		return append([]string{}, r.log...)
	}
	return []string{}
}

// Stop ends a session, forcibly if it does not react in time. It blocks until
// the process is gone.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	r := m.sessions[id]
	if r == nil || r.State == StateExited {
		m.mu.Unlock()
		return
	}
	r.State = StateStopping
	m.mu.Unlock()
	m.changed()

	deadline := time.After(stopTimeout)
	// scrcpy may not have created its window yet, so keep asking.
	for {
		r.interrupt()
		select {
		case <-r.done:
			return
		case <-deadline:
			r.kill()
			<-r.done
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// StopAll ends every running session.
func (m *Manager) StopAll() {
	var wg sync.WaitGroup
	for _, s := range m.List() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.Stop(s.ID)
		}()
	}
	wg.Wait()
}

// Remove forgets an exited session.
func (m *Manager) Remove(id string) {
	m.mu.Lock()
	if r := m.sessions[id]; r != nil && r.State == StateExited {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	m.changed()
}

func (m *Manager) changed() {
	if m.OnChange != nil {
		m.OnChange(m.List())
	}
}
