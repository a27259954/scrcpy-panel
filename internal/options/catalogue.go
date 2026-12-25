package options

import "runtime"

const (
	patternBitRate     = `^\d+(\.\d+)?[KkMm]?$`
	patternSize        = `^\d+x\d+$`
	patternCrop        = `^\d+:\d+:\d+:\d+$`
	patternColor       = `^#?([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6})$`
	patternAspectRatio = `^(sensor|\d+:\d+|\d+(\.\d+)?)$`
	patternDecimal     = `^\d+(\.\d+)?$`
	patternInteger     = `^\d+$`
	patternPort        = `^\d+(:\d+)?$`
	patternMouseBind   = `^[-+bhsn]{4}(:[-+bhsn]{4})?$`
	patternCodecOpts   = `^[^=,\s]+=[^,]+(,[^=,\s]+=[^,]+)*$`
	patternShortcutMod = `^[lr](ctrl|alt|super)([+,][lr](ctrl|alt|super))*$`
)

var (
	screen       = []Mode{ModeScreen}
	camera       = []Mode{ModeCamera, ModeWebcam}
	app          = []Mode{ModeApp}
	display      = []Mode{ModeScreen, ModeApp}
	controllable = []Mode{ModeScreen, ModeApp, ModeOTG}
	everywhere   = []Mode{ModeScreen, ModeCamera, ModeApp, ModeOTG}
	capture      = []Mode{ModeScreen, ModeCamera, ModeApp, ModeWebcam} // done on the phone

	rotations = []string{"0", "90", "180", "270"}
	orients   = []string{"0", "90", "180", "270", "flip0", "flip90", "flip180", "flip270"}
	hidModes  = []string{"disabled", "sdk", "uhid", "aoa"}
)

func is(key string, values ...string) []Condition {
	return []Condition{{Key: key, Values: values}}
}

var catalogue = []Option{
	// Source
	{Key: "camera-id", Kind: KindEnum, Section: SectionSource, Modes: camera, Lookup: LookupCameras},
	{Key: "camera-facing", Kind: KindEnum, Section: SectionSource, Modes: camera, Values: []string{"back", "front", "external"}, Excludes: []string{"camera-id"}},
	{Key: "camera-size", Kind: KindText, Section: SectionSource, Modes: camera, Lookup: LookupCameraSizes, Pattern: patternSize, Values: []string{"3840x2160", "2560x1440", "1920x1080", "1280x720"}},
	{Key: "camera-ar", Kind: KindText, Section: SectionSource, Modes: camera, Pattern: patternAspectRatio, Values: []string{"sensor", "16:9", "4:3", "1:1"}, Excludes: []string{"camera-size"}},
	{Key: "camera-fps", Kind: KindText, Section: SectionSource, Modes: camera, Lookup: LookupCameraFPS, Pattern: patternInteger, Values: []string{"24", "30", "60"}, Default: "30", Unit: "fps"},
	{Key: "camera-high-speed", Kind: KindFlag, Section: SectionSource, Modes: []Mode{ModeCamera}},
	{Key: "camera-zoom", Kind: KindText, Section: SectionSource, Modes: camera, Pattern: patternDecimal, Default: "1", Unit: "×"},
	{Key: "camera-torch", Kind: KindFlag, Section: SectionSource, Modes: camera},
	{Key: "display-id", Kind: KindEnum, Section: SectionSource, Modes: screen, Lookup: LookupDisplays, Default: "0"},
	{Key: "start-app", Kind: KindText, Section: SectionSource, Modes: display, Lookup: LookupApps, Excludes: []string{"no-control"}},
	{Key: "vd-size", Kind: KindText, Section: SectionSource, Modes: app, Pattern: patternSize, Values: []string{"1920x1080", "2560x1440", "1280x720", "1080x1920"}},
	{Key: "vd-dpi", Kind: KindNumber, Section: SectionSource, Modes: app, Min: 72, Max: 960, Unit: "dpi"},
	{Key: "flex-display", Kind: KindFlag, Section: SectionSource, Modes: app},
	{Key: "no-vd-destroy-content", Kind: KindFlag, Section: SectionSource, Modes: app},
	{Key: "no-vd-system-decorations", Kind: KindFlag, Section: SectionSource, Modes: app, Inverted: true},
	{Key: "vd-desktop-mode", Kind: KindFlag, Section: SectionSource, Modes: app},
	{Key: "display-ime-policy", Kind: KindEnum, Section: SectionSource, Modes: display, Values: []string{"local", "fallback", "hide"}},
	{Key: "vd-name", Kind: KindText, Section: SectionSource, Modes: app, Default: "scrcpy"},

	// Video
	{Key: "no-video", Kind: KindFlag, Section: SectionVideo, Inverted: true},
	{Key: "video-bit-rate", Kind: KindText, Section: SectionVideo, Modes: capture, Pattern: patternBitRate, Values: []string{"4M", "8M", "16M", "30M", "50M"}, Default: "8M", Unit: "bps", Excludes: []string{"no-video"}},
	{Key: "max-size", Kind: KindText, Section: SectionVideo, Modes: capture, Pattern: patternInteger, Values: []string{"1024", "1280", "1920", "2560"}, Unit: "px", Excludes: []string{"no-video", "camera-size"}},
	{Key: "max-fps", Kind: KindText, Section: SectionVideo, Modes: display, Pattern: patternDecimal, Values: []string{"30", "60", "90", "120"}, Unit: "fps", Excludes: []string{"no-video"}},
	{Key: "video-codec", Kind: KindEnum, Section: SectionVideo, Values: []string{"h264", "h265", "av1", "vp8", "vp9"}, Default: "h264", Excludes: []string{"no-video"}},
	{Key: "capture-orientation", Kind: KindEnum, Section: SectionVideo, Modes: capture, Values: append(append([]string{}, orients...), "@", "@0", "@90", "@180", "@270"), Default: "0", Excludes: []string{"no-video"}},
	{Key: "display-orientation", Kind: KindEnum, Section: SectionVideo, Values: orients, Default: "0", Excludes: []string{"no-video"}},
	{Key: "angle", Kind: KindText, Section: SectionVideo, Modes: capture, Pattern: `^-?\d+(\.\d+)?$`, Default: "0", Unit: "°", Excludes: []string{"no-video"}},
	{Key: "crop", Kind: KindText, Section: SectionVideo, Modes: capture, Pattern: patternCrop, Excludes: []string{"no-video"}},
	{Key: "video-buffer", Kind: KindNumber, Section: SectionVideo, Max: 10000, Default: "0", Unit: "ms", Excludes: []string{"no-video"}},

	// Audio
	{Key: "no-audio", Kind: KindFlag, Section: SectionAudio, Inverted: true},
	{Key: "audio-source", Kind: KindEnum, Section: SectionAudio, Values: []string{
		"output", "playback", "mic", "mic-unprocessed", "mic-camcorder", "mic-voice-recognition",
		"mic-voice-communication", "voice-call", "voice-call-uplink", "voice-call-downlink", "voice-performance",
	}, Default: "output", Excludes: []string{"no-audio"}},
	{Key: "audio-dup", Kind: KindFlag, Section: SectionAudio, Needs: is("audio-source", "playback"), Excludes: []string{"no-audio"}},
	{Key: "no-audio-playback", Kind: KindFlag, Section: SectionAudio, Inverted: true, Excludes: []string{"no-audio"}},
	{Key: "audio-bit-rate", Kind: KindText, Section: SectionAudio, Pattern: patternBitRate, Values: []string{"64K", "128K", "192K", "256K"}, Default: "128K", Unit: "bps", Excludes: []string{"no-audio"}},
	{Key: "audio-codec", Kind: KindEnum, Section: SectionAudio, Values: []string{"opus", "aac", "flac", "raw"}, Default: "opus", Excludes: []string{"no-audio"}},
	{Key: "audio-buffer", Kind: KindNumber, Section: SectionAudio, Max: 10000, Default: "50", Unit: "ms", Excludes: []string{"no-audio"}},
	{Key: "audio-output-buffer", Kind: KindNumber, Section: SectionAudio, Max: 1000, Default: "10", Unit: "ms", Excludes: []string{"no-audio"}},
	{Key: "require-audio", Kind: KindFlag, Section: SectionAudio, Excludes: []string{"no-audio"}},

	// Input
	{Key: "no-control", Kind: KindFlag, Section: SectionInput, Modes: display, Inverted: true},
	{Key: "keyboard", Kind: KindEnum, Section: SectionInput, Modes: controllable, Values: hidModes, Excludes: []string{"no-control"}},
	{Key: "mouse", Kind: KindEnum, Section: SectionInput, Modes: controllable, Values: hidModes, Excludes: []string{"no-control"}},
	{Key: "gamepad", Kind: KindEnum, Section: SectionInput, Modes: controllable, Values: []string{"disabled", "uhid", "aoa"}, Default: "disabled", Excludes: []string{"no-control"}},
	{Key: "no-mouse-hover", Kind: KindFlag, Section: SectionInput, Modes: display, Inverted: true, Excludes: []string{"no-control"}},
	{Key: "no-key-repeat", Kind: KindFlag, Section: SectionInput, Modes: display, Inverted: true, Excludes: []string{"no-control"}},
	{Key: "no-clipboard-autosync", Kind: KindFlag, Section: SectionInput, Modes: display, Inverted: true, Excludes: []string{"no-control"}},
	{Key: "legacy-paste", Kind: KindFlag, Section: SectionInput, Modes: display, Excludes: []string{"no-control"}},
	{Key: "prefer-text", Kind: KindFlag, Section: SectionInput, Modes: display, Excludes: []string{"no-control", "raw-key-events"}},
	{Key: "raw-key-events", Kind: KindFlag, Section: SectionInput, Modes: display, Excludes: []string{"no-control"}},
	{Key: "mouse-bind", Kind: KindText, Section: SectionInput, Modes: display, Pattern: patternMouseBind, Values: []string{"bhsn:++++", "++++:bhsn"}, Excludes: []string{"no-control"}},
	{Key: "shortcut-mod", Kind: KindText, Section: SectionInput, Modes: everywhere, Pattern: patternShortcutMod, Values: []string{"lalt", "lctrl", "ralt", "rctrl", "lsuper", "rsuper"}, Default: "lalt,lsuper"},
	{Key: "push-target", Kind: KindText, Section: SectionInput, Modes: display, Default: "/sdcard/Download/", Excludes: []string{"no-control"}},

	// Window
	{Key: "window-title", Kind: KindText, Section: SectionWindow, Modes: everywhere, Excludes: []string{"no-window"}},
	{Key: "window-width", Kind: KindNumber, Section: SectionWindow, Modes: everywhere, Max: 16384, Unit: "px", Excludes: []string{"no-window"}},
	{Key: "window-height", Kind: KindNumber, Section: SectionWindow, Modes: everywhere, Max: 16384, Unit: "px", Excludes: []string{"no-window"}},
	{Key: "window-x", Kind: KindNumber, Section: SectionWindow, Modes: everywhere, Min: -16384, Max: 16384, Unit: "px", Excludes: []string{"no-window"}},
	{Key: "window-y", Kind: KindNumber, Section: SectionWindow, Modes: everywhere, Min: -16384, Max: 16384, Unit: "px", Excludes: []string{"no-window"}},
	{Key: "fullscreen", Kind: KindFlag, Section: SectionWindow, Excludes: []string{"no-window"}},
	{Key: "always-on-top", Kind: KindFlag, Section: SectionWindow, Modes: everywhere, Excludes: []string{"no-window"}},
	{Key: "window-borderless", Kind: KindFlag, Section: SectionWindow, Modes: everywhere, Excludes: []string{"no-window"}},
	{Key: "no-window-aspect-ratio-lock", Kind: KindFlag, Section: SectionWindow, Inverted: true, Excludes: []string{"no-window"}},
	{Key: "disable-screensaver", Kind: KindFlag, Section: SectionWindow, Modes: everywhere, Excludes: []string{"no-window"}},
	{Key: "render-fit", Kind: KindEnum, Section: SectionWindow, Values: []string{"letterbox", "stretched", "unscaled"}, Excludes: []string{"no-window"}},
	{Key: "background-color", Kind: KindText, Section: SectionWindow, Pattern: patternColor, Default: "#222", Excludes: []string{"no-window"}},
	{Key: "no-video-playback", Kind: KindFlag, Section: SectionWindow, Inverted: true, Excludes: []string{"no-window", "no-video"}},
	{Key: "no-window", Kind: KindFlag, Section: SectionWindow, Inverted: true},

	// Recording
	{Key: "record", Kind: KindFile, Section: SectionRecord},
	{Key: "record-format", Kind: KindEnum, Section: SectionRecord, Values: []string{"mp4", "mkv", "m4a", "mka", "opus", "aac", "flac", "wav"}, Needs: is("record")},
	{Key: "record-orientation", Kind: KindEnum, Section: SectionRecord, Values: rotations, Default: "0", Needs: is("record")},
	{Key: "time-limit", Kind: KindNumber, Section: SectionRecord, Min: 1, Max: 604800, Unit: "s"},

	// Device
	{Key: "turn-screen-off", Kind: KindFlag, Section: SectionDevice, Modes: display, Excludes: []string{"no-control"}},
	{Key: "stay-awake", Kind: KindFlag, Section: SectionDevice, Modes: display, Excludes: []string{"no-control"}},
	{Key: "keep-active", Kind: KindFlag, Section: SectionDevice, Modes: display, Excludes: []string{"no-control"}},
	{Key: "show-touches", Kind: KindFlag, Section: SectionDevice, Modes: display, Excludes: []string{"no-control"}},
	{Key: "power-off-on-close", Kind: KindFlag, Section: SectionDevice, Modes: display, Excludes: []string{"no-control"}},
	{Key: "no-power-on", Kind: KindFlag, Section: SectionDevice, Modes: display, Inverted: true},
	{Key: "screen-off-timeout", Kind: KindNumber, Section: SectionDevice, Modes: display, Min: 1, Max: 86400, Unit: "s"},

	// Encoding and rendering
	{Key: "video-encoder", Kind: KindText, Section: SectionEncoding, Modes: capture, Lookup: LookupVideoEncoders, Excludes: []string{"no-video"}},
	{Key: "video-codec-options", Kind: KindText, Section: SectionEncoding, Modes: capture, Pattern: patternCodecOpts, Excludes: []string{"no-video"}},
	{Key: "audio-encoder", Kind: KindText, Section: SectionEncoding, Lookup: LookupAudioEncoders, Excludes: []string{"no-audio"}},
	{Key: "audio-codec-options", Kind: KindText, Section: SectionEncoding, Pattern: patternCodecOpts, Excludes: []string{"no-audio"}},
	{Key: "no-downsize-on-error", Kind: KindFlag, Section: SectionEncoding, Modes: capture, Inverted: true, Excludes: []string{"no-video"}},
	{Key: "ignore-video-encoder-constraints", Kind: KindFlag, Section: SectionEncoding, Modes: capture, Excludes: []string{"no-video"}},
	{Key: "min-size-alignment", Kind: KindEnum, Section: SectionEncoding, Modes: capture, Values: []string{"1", "2", "4", "8", "16"}, Default: "1", Excludes: []string{"no-video"}},
	{Key: "hwdec", Kind: KindEnum, Section: SectionEncoding, Values: hwdecModes(runtime.GOOS), Default: "auto", Excludes: []string{"no-video"}},
	{Key: "render-driver", Kind: KindEnum, Section: SectionEncoding, Values: renderDrivers(runtime.GOOS), Excludes: []string{"no-window"}},
	{Key: "no-mipmaps", Kind: KindFlag, Section: SectionEncoding, Inverted: true, Excludes: []string{"no-window"}},
	{Key: "v4l2-sink", Kind: KindText, Section: SectionEncoding, OS: []string{"linux"}, Excludes: []string{"no-video"}},
	{Key: "v4l2-buffer", Kind: KindNumber, Section: SectionEncoding, OS: []string{"linux"}, Max: 10000, Default: "0", Unit: "ms", Needs: is("v4l2-sink")},

	// Connection and diagnostics
	{Key: "port", Kind: KindText, Section: SectionConnection, Pattern: patternPort, Default: "27183:27199"},
	{Key: "force-adb-forward", Kind: KindFlag, Section: SectionConnection},
	{Key: "tunnel-host", Kind: KindText, Section: SectionConnection, Default: "localhost"},
	{Key: "tunnel-port", Kind: KindNumber, Section: SectionConnection, Min: 1, Max: 65535},
	{Key: "kill-adb-on-close", Kind: KindFlag, Section: SectionConnection},
	{Key: "no-cleanup", Kind: KindFlag, Section: SectionConnection, Inverted: true},
	{Key: "print-fps", Kind: KindFlag, Section: SectionConnection},
	{Key: "verbosity", Kind: KindEnum, Section: SectionConnection, Modes: append([]Mode{ModeWebcam}, everywhere...), Values: []string{"verbose", "debug", "info", "warn", "error"}, Default: "info"},
}

// Handled lists the scrcpy flags that are deliberately not catalogue entries,
// with the reason. Together with the catalogue it must cover `scrcpy --help`.
var Handled = map[string]string{
	"video-source": "implied by the mode",
	"new-display":  "composed from vd-size and vd-dpi",
	"otg":          "implied by the mode",
	"serial":       "set from the selected device",
	"select-usb":   "superseded by the device list",
	"select-tcpip": "superseded by the device list",
	"tcpip":        "superseded by the wireless dialog",
	"orientation":  "shorthand for display-orientation and record-orientation",
	"no-playback":  "shorthand for no-video-playback and no-audio-playback",

	"list-apps":         "used to read device values",
	"list-cameras":      "used to read device values",
	"list-camera-sizes": "used to read device values",
	"list-displays":     "used to read device values",
	"list-encoders":     "used to read device values",

	"help":              "not applicable without a terminal",
	"version":           "not applicable without a terminal",
	"pause-on-exit":     "not applicable without a terminal",
	"no-terminal-title": "not applicable without a terminal",
}

func hwdecModes(goos string) []string {
	switch goos {
	case "windows":
		return []string{"auto", "disabled", "d3d11va"}
	case "darwin":
		return []string{"auto", "disabled", "videotoolbox"}
	default:
		return []string{"auto", "disabled", "vaapi"}
	}
}

func renderDrivers(goos string) []string {
	switch goos {
	case "windows":
		return []string{"direct3d", "direct3d11", "direct3d12", "opengl", "opengles2", "vulkan", "gpu", "software"}
	case "darwin":
		return []string{"metal", "opengl", "gpu", "software"}
	default:
		return []string{"opengl", "opengles2", "vulkan", "gpu", "software"}
	}
}

// All returns the options available on this operating system.
func All() []Option { return forOS(runtime.GOOS) }

func forOS(goos string) []Option {
	out := make([]Option, 0, len(catalogue))
	for _, o := range catalogue {
		if len(o.OS) > 0 && !contains(o.OS, goos) {
			continue
		}
		if len(o.Modes) == 0 {
			o.Modes = []Mode{ModeScreen, ModeCamera, ModeApp}
		}
		out = append(out, o)
	}
	return out
}

func contains[T comparable](list []T, v T) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
