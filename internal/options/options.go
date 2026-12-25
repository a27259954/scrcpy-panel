// Package options describes every scrcpy option the application exposes.
//
// The catalogue in catalogue.go is the single source of truth: the UI renders
// its form from it and Build turns a Config into command line arguments with
// it. Supporting a new scrcpy flag means adding one catalogue entry and its
// translations.
package options

// Mode is what the session shows or controls.
type Mode string

const (
	ModeScreen Mode = "screen"
	ModeCamera Mode = "camera"
	ModeApp    Mode = "app" // apps on a separate virtual display
	ModeOTG    Mode = "otg"
	// ModeWebcam makes the phone a camera of the computer. It is our own, see
	// package webcam, and shares the options that concern the phone's side.
	ModeWebcam Mode = "webcam"
)

// Modes lists the modes in display order.
var Modes = []Mode{ModeWebcam, ModeScreen, ModeCamera, ModeApp, ModeOTG}

// Kind selects the control used to edit an option and how it is validated.
type Kind string

const (
	KindFlag   Kind = "flag"
	KindEnum   Kind = "enum"
	KindNumber Kind = "number"
	KindText   Kind = "text"
	KindFile   Kind = "file"
)

// Section groups related options in the UI.
type Section string

const (
	SectionSource     Section = "source"
	SectionVideo      Section = "video"
	SectionAudio      Section = "audio"
	SectionInput      Section = "input"
	SectionWindow     Section = "window"
	SectionRecord     Section = "record"
	SectionDevice     Section = "device"
	SectionEncoding   Section = "encoding"
	SectionConnection Section = "connection"
)

// Sections lists the sections in display order.
var Sections = []Section{
	SectionSource, SectionVideo, SectionAudio, SectionInput, SectionWindow,
	SectionRecord, SectionDevice, SectionEncoding, SectionConnection,
}

// Lookup names a list of values that has to be read from the device.
type Lookup string

const (
	LookupCameras       Lookup = "cameras"
	LookupCameraSizes   Lookup = "cameraSizes"
	LookupCameraFPS     Lookup = "cameraFps"
	LookupApps          Lookup = "apps"
	LookupDisplays      Lookup = "displays"
	LookupVideoEncoders Lookup = "videoEncoders"
	LookupAudioEncoders Lookup = "audioEncoders"
)

// Condition holds when the option Key is set to one of Values, or to anything
// if Values is empty.
type Condition struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

// Option describes one setting.
type Option struct {
	// Key is the scrcpy flag without its leading dashes. Keys starting with
	// "vd-size" and "vd-dpi" are the two halves of --new-display.
	Key     string  `json:"key"`
	Kind    Kind    `json:"kind"`
	Section Section `json:"section"`
	// Modes restricts the option to some modes. Empty means all that
	// open a scrcpy window with video.
	Modes []Mode `json:"modes"`
	// Inverted marks a "--no-…" flag presented as a positive switch that is on
	// by default.
	Inverted bool     `json:"inverted"`
	Values   []string `json:"values"` // choices (enum) or suggestions (text)
	Default  string   `json:"default"`
	Unit     string   `json:"unit"`
	Min      int      `json:"min"`
	Max      int      `json:"max"`
	Pattern  string   `json:"pattern"`
	Lookup   Lookup   `json:"lookup"`
	// Needs lists conditions that must all hold for the option to apply.
	Needs []Condition `json:"needs"`
	// Excludes lists options that, once set, make this one meaningless.
	Excludes []string `json:"excludes"`
	// OS restricts the option to some values of runtime.GOOS.
	OS []string `json:"os"`
}

// Config is a complete description of a session, as stored in presets.
type Config struct {
	Mode Mode `json:"mode"`
	// Values maps option keys to values. Flags use "true"; unset options are
	// absent.
	Values map[string]string `json:"values"`
	// Extra holds additional raw arguments, for flags newer than the catalogue.
	Extra string `json:"extra"`
}
