// Package panel is the API the frontend calls. It holds no logic of its own
// beyond wiring the other packages together.
package panel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"scrcpy-panel/internal/adb"
	"scrcpy-panel/internal/options"
	"scrcpy-panel/internal/scrcpy"
	"scrcpy-panel/internal/session"
	"scrcpy-panel/internal/store"
)

// Events sent to the frontend.
const (
	EventDevices  = "devices"
	EventSessions = "sessions"
	EventLog      = "log"
)

func init() {
	application.RegisterEvent[[]adb.Device](EventDevices)
	application.RegisterEvent[[]session.Session](EventSessions)
	application.RegisterEvent[session.LogLine](EventLog)
}

// Error reaches the frontend as the cause of a rejected call. The frontend
// translates Code and shows Detail verbatim.
type Error struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

func fail(code string, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, adb.ErrAddress):
		return &Error{Code: "address"}
	case errors.Is(err, adb.ErrNoIP):
		return &Error{Code: "noWifi"}
	}
	return &Error{Code: code, Detail: err.Error()}
}

// Panel is the service bound to the frontend.
type Panel struct {
	store    *store.Store
	sessions session.Manager

	mu      sync.Mutex
	install scrcpy.Install
	devices []adb.Device
	retrack context.CancelFunc // restarts device tracking

	// Reading lists starts a server on the device; one at a time.
	listMu sync.Mutex
}

func New(s *store.Store) *Panel {
	return &Panel{store: s, devices: []adb.Device{}, retrack: func() {}}
}

// ServiceStartup is called by Wails.
func (p *Panel) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	events := application.Get().Event
	p.sessions.OnChange = func(s []session.Session) { events.Emit(EventSessions, s) }
	p.sessions.OnLog = func(l session.LogLine) { events.Emit(EventLog, l) }
	p.detect(ctx)
	go p.trackDevices(ctx)
	return nil
}

// ServiceShutdown is called by Wails.
func (p *Panel) ServiceShutdown() error {
	if p.store.Data().Settings.StopOnExit {
		p.sessions.StopAll()
	}
	return nil
}

// State is everything the frontend needs to start.
type State struct {
	OS       string            `json:"os"`
	Modes    []options.Mode    `json:"modes"`
	Sections []options.Section `json:"sections"`
	Options  []options.Option  `json:"options"`
	Install  scrcpy.Install    `json:"install"`
	Devices  []adb.Device      `json:"devices"`
	Sessions []session.Session `json:"sessions"`
	Data     store.Data        `json:"data"`
}

func (p *Panel) Load() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return State{
		OS: runtime.GOOS, Modes: options.Modes, Sections: options.Sections, Options: options.All(),
		Install: p.install, Devices: p.devices, Sessions: p.sessions.List(), Data: p.store.Data(),
	}
}

func (p *Panel) detect(ctx context.Context) scrcpy.Install {
	s := p.store.Data().Settings
	in := scrcpy.Find(ctx, s.ScrcpyPath, s.ADBPath)
	p.mu.Lock()
	p.install = in
	p.retrack()
	p.mu.Unlock()
	return in
}

// Detect looks for scrcpy again.
func (p *Panel) Detect(ctx context.Context) scrcpy.Install { return p.detect(ctx) }

// SaveSettings stores s and returns the installation it leads to.
func (p *Panel) SaveSettings(ctx context.Context, s store.Settings) (scrcpy.Install, error) {
	old := p.store.Data().Settings
	if err := p.store.Update(func(d *store.Data) { d.Settings = s }); err != nil {
		return scrcpy.Install{}, fail("save", err)
	}
	if old.ScrcpyPath != s.ScrcpyPath || old.ADBPath != s.ADBPath {
		return p.detect(ctx), nil
	}
	in, _ := p.current()
	return in, nil
}

func (p *Panel) SavePresets(presets []store.Preset) error {
	if presets == nil {
		presets = []store.Preset{}
	}
	return fail("save", p.store.Update(func(d *store.Data) { d.Presets = presets }))
}

func (p *Panel) SaveDraft(c options.Config) error {
	return fail("save", p.store.Update(func(d *store.Data) { d.Draft = c }))
}

// Preview is the command line a config leads to.
type Preview struct {
	Command  string            `json:"command"`
	Problems []options.Problem `json:"problems"`
	// Inactive lists the options of the mode that have no effect because of
	// other options.
	Inactive []string `json:"inactive"`
}

func (p *Panel) Preview(serial string, c options.Config) Preview {
	r := options.Build(c)
	args := []string{"scrcpy"}
	if serial != "" {
		args = append(args, "--serial="+serial)
	}
	return Preview{Command: options.Join(append(args, r.Args...)), Problems: r.Problems, Inactive: options.Inactive(c)}
}

// Start launches a session. name is only used for display.
func (p *Panel) Start(serial, name string, c options.Config) (session.Session, error) {
	in, err := p.current()
	if err != nil {
		return session.Session{}, err
	}
	r := options.Build(c)
	if len(r.Problems) > 0 {
		return session.Session{}, &Error{Code: "invalid", Detail: r.Problems[0].Key}
	}
	s, err := p.sessions.Start(in, session.Session{Serial: serial, Name: name, Mode: c.Mode}, r.Args)
	return s, fail("start", err)
}

func (p *Panel) Stop(id string)         { p.sessions.Stop(id) }
func (p *Panel) Remove(id string)       { p.sessions.Remove(id) }
func (p *Panel) Log(id string) []string { return p.sessions.Log(id) }

func (p *Panel) current() (scrcpy.Install, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.install.Path == "" {
		return p.install, &Error{Code: "noScrcpy"}
	}
	return p.install, nil
}

func (p *Panel) list(ctx context.Context, serial, flag string) (string, error) {
	in, err := p.current()
	if err != nil {
		return "", err
	}
	p.listMu.Lock()
	defer p.listMu.Unlock()
	out, err := in.List(ctx, serial, flag)
	return out, fail("list", err)
}

func (p *Panel) Cameras(ctx context.Context, serial string) ([]scrcpy.Camera, error) {
	out, err := p.list(ctx, serial, "--list-camera-sizes")
	return scrcpy.ParseCameras(out), err
}

func (p *Panel) Apps(ctx context.Context, serial string) ([]scrcpy.App, error) {
	out, err := p.list(ctx, serial, "--list-apps")
	return scrcpy.ParseApps(out), err
}

func (p *Panel) Displays(ctx context.Context, serial string) ([]scrcpy.Display, error) {
	out, err := p.list(ctx, serial, "--list-displays")
	return scrcpy.ParseDisplays(out), err
}

func (p *Panel) Encoders(ctx context.Context, serial string) (scrcpy.Encoders, error) {
	out, err := p.list(ctx, serial, "--list-encoders")
	return scrcpy.ParseEncoders(out), err
}

func (p *Panel) adb() (adb.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.install.ADB == "" {
		return adb.Client{}, &Error{Code: "noAdb"}
	}
	return adb.Client{Path: p.install.ADB}, nil
}

func (p *Panel) withADB(code string, f func(adb.Client) error) error {
	c, err := p.adb()
	if err != nil {
		return err
	}
	return fail(code, f(c))
}

func (p *Panel) Connect(ctx context.Context, address string) error {
	return p.withADB("connect", func(c adb.Client) error { return c.Connect(ctx, address) })
}

func (p *Panel) Pair(ctx context.Context, address, code string) error {
	return p.withADB("pair", func(c adb.Client) error { return c.Pair(ctx, address, code) })
}

func (p *Panel) Disconnect(ctx context.Context, serial string) error {
	return p.withADB("disconnect", func(c adb.Client) error { return c.Disconnect(ctx, serial) })
}

func (p *Panel) EnableWireless(ctx context.Context, serial string) error {
	return p.withADB("connect", func(c adb.Client) error { return c.EnableWireless(ctx, serial) })
}

func (p *Panel) RestartADB(ctx context.Context) error {
	return p.withADB("adb", func(c adb.Client) error { return c.Restart(ctx) })
}

// trackDevices keeps the device list current, surviving adb restarts.
func (p *Panel) trackDevices(ctx context.Context) {
	for ctx.Err() == nil {
		tctx, cancel := context.WithCancel(ctx)
		p.mu.Lock()
		p.retrack = cancel
		p.mu.Unlock()
		if c, err := p.adb(); err == nil {
			c.Track(tctx, p.setDevices)
			p.setDevices(nil)
		} else {
			<-tctx.Done()
		}
		cancel()
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

func (p *Panel) setDevices(devices []adb.Device) {
	if devices == nil {
		devices = []adb.Device{}
	}
	p.mu.Lock()
	same := slices.Equal(p.devices, devices)
	p.devices = devices
	p.mu.Unlock()
	if !same {
		application.Get().Event.Emit(EventDevices, devices)
	}
}

// ChooseRecording asks for the file to record to. It returns "" if cancelled.
func (p *Panel) ChooseRecording(suggested string) (string, error) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, "Videos")
	if runtime.GOOS == "darwin" {
		dir = filepath.Join(home, "Movies")
	}
	if suggested == "" {
		suggested = time.Now().Format("scrcpy-20060102-150405") + ".mp4"
	} else {
		dir = filepath.Dir(suggested)
	}
	if _, err := os.Stat(dir); err != nil {
		dir = home
	}
	path, err := application.Get().Dialog.SaveFile().
		SetDirectory(dir).SetFilename(filepath.Base(suggested)).
		AddFilter("MP4", "*.mp4").AddFilter("MKV", "*.mkv").
		AddFilter("Audio", "*.m4a;*.mka;*.opus;*.aac;*.flac;*.wav").
		PromptForSingleSelection()
	return path, fail("dialog", err)
}

// ChooseExecutable asks for the location of scrcpy or adb.
func (p *Panel) ChooseExecutable() (string, error) {
	d := application.Get().Dialog.OpenFile().CanChooseFiles(true)
	if runtime.GOOS == "windows" {
		d.AddFilter("*.exe", "*.exe")
	}
	path, err := d.PromptForSingleSelection()
	return path, fail("dialog", err)
}
