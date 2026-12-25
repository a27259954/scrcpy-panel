package webcam

import "errors"

// Status says whether the webcam can be used.
type Status string

const (
	StatusUnsupported Status = "unsupported"
	StatusMissing     Status = "missing"  // needs Install
	StatusOutdated    Status = "outdated" // needs Install, from another version
	StatusReady       Status = "ready"
)

// ErrCancelled is returned when the user declines the administrator prompt.
var ErrCancelled = errors.New("cancelled")

// Commands the executable accepts in place of showing its window.
const (
	CommandRun   = "webcam"
	CommandSetup = "webcam-setup"

	setupInstall = "install"
	setupRemove  = "remove"
)
