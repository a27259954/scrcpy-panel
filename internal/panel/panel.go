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
	"scrcpy-panel/internal/webcam"
)

// Events sent to the frontend.
const (
	EventDevices  = "devices"
	EventSessions = "sessions"
	EventLog      = "log"
	EventInstall  = "install"
	EventDownload = "download"
)

func init() {
	application.RegisterEvent[[]adb.Device](EventDevices)
	application.RegisterEvent[[]session.Session](EventSessions)
	application.RegisterEvent[session.LogLine](EventLog)
	application.RegisterEvent[scrcpy.Install](EventInstall)
	application.RegisterEvent[Download](EventDownload)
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
	ctx      context.Context // ends with the application
	store    *store.Store
	sessions session.Manager

	mu       sync.Mutex
	install  scrcpy.Install
	download Download
	devices  []adb.Device
	retrack  context.CancelFunc // restarts device tracking

	// Reading lists starts a server on the device; one at a time.
	listMu sync.Mutex
}

func New(s *store.Store) *Panel {
	return &Panel{
		ctx: context.Background(), store: s, download: Download{Available: scrcpy.CanDownload()},
		devices: []adb.Device{}, retrack: func() {},
	}
}

// ServiceStartup is called by Wails.
func (p *Panel) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	events := application.Get().Event
	p.sessions.OnChange = func(s []session.Session) { events.Emit(EventSessions, s) }
	p.sessions.OnLog = func(l session.LogLine) { events.Emit(EventLog, l) }
	p.ctx = ctx
	in := p.detect(ctx)
	go p.trackDevices(ctx)
	if in.Outdated() || in.Path == "" && p.store.Data().Settings.ScrcpyPath == "" {
		p.DownloadScrcpy()
	}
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
	Download Download          `json:"download"`
	Webcam   webcam.Status     `json:"webcam"`
	Devices  []adb.Device      `json:"devices"`
	Sessions []session.Session `json:"sessions"`
	Data     store.Data        `json:"data"`
}

func (p *Panel) Load() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	status := webcam.Check()
	modes := slices.Clone(options.Modes)
	if status == webcam.StatusUnsupported {
		modes = slices.DeleteFunc(modes, func(m options.Mode) bool { return m == options.ModeWebcam })
	}
	return State{
		OS: runtime.GOOS, Modes: modes, Download: p.download, Webcam: status, Sections: options.Sections, Options: options.All(),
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

// Download is the state of fetching scrcpy, which happens by itself when it is
// not installed.
type Download struct {
	Available bool   `json:"available"` // there is a build for this system
	Active    bool   `json:"active"`
	Done      int64  `json:"done"` // bytes
	Total     int64  `json:"total"`
	Error     string `json:"error"`
}

// DownloadScrcpy fetches scrcpy in the background and switches to it.
func (p *Panel) DownloadScrcpy() {
	p.mu.Lock()
	start := scrcpy.CanDownload() && !p.download.Active
	p.mu.Unlock()
	if !start {
		return
	}
	p.setDownload(Download{Active: true})
	go func() {
		var shown time.Time
		err := scrcpy.Download(p.ctx, func(done, total int64) {
			if now := time.Now(); now.Sub(shown) > 100*time.Millisecond {
				shown = now
				p.setDownload(Download{Active: true, Done: done, Total: total})
			}
		})
		if err != nil {
			p.setDownload(Download{Error: err.Error()})
			return
		}
		in := p.detect(p.ctx)
		p.setDownload(Download{})
		application.Get().Event.Emit(EventInstall, in)
	}()
}

func (p *Panel) setDownload(d Download) {
	d.Available = scrcpy.CanDownload()
	p.mu.Lock()
	p.download = d
	p.mu.Unlock()
	application.Get().Event.Emit(EventDownload, d)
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
	in, _ := p.current()
	r := options.Build(c)
	return Preview{Command: program(in, serial, c.Mode, r.Args).Command(), Problems: r.Problems, Inactive: options.Inactive(c)}
}

// program is what runs args, which come from options.Build.
func program(in scrcpy.Install, serial string, mode options.Mode, args []string) session.Program {
	if serial != "" {
		args = append([]string{"--serial=" + serial}, args...)
	}
	if mode == options.ModeWebcam {
		self, _ := os.Executable()
		return session.Program{
			Path: self, Name: "scrcpy-panel", Args: append([]string{webcam.CommandRun}, args...), Env: in.Env(),
			Attached: true, // it has no window, so it must not outlive ours
		}
	}
	return session.Program{Path: in.Path, Name: "scrcpy", Args: args, Env: in.Env()}
}

// InstallWebcam sets up the camera component. Windows asks the user to approve.
func (p *Panel) InstallWebcam() (webcam.Status, error) { return changeWebcam(webcam.Install) }

// RemoveWebcam undoes InstallWebcam.
func (p *Panel) RemoveWebcam() (webcam.Status, error) {
	for _, s := range p.sessions.List() {
		if s.Mode == options.ModeWebcam {
			p.sessions.Stop(s.ID)
		}
	}
	return changeWebcam(webcam.Remove)
}

func changeWebcam(change func() error) (webcam.Status, error) {
	err := change()
	if errors.Is(err, webcam.ErrCancelled) {
		err = nil // the status tells
	}
	return webcam.Check(), fail("webcam", err)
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
	s, err := p.sessions.Start(program(in, serial, c.Mode, r.Args), session.Session{Serial: serial, Name: name, Mode: c.Mode})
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
