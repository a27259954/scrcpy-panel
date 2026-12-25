//go:build !windows

package webcam

import (
	"context"
	"errors"

	"scrcpy-panel/internal/scrcpy"
)

// Virtual cameras need a component per system; only Windows has one so far.
// On Linux, scrcpy itself offers --v4l2-sink.
var errUnsupported = errors.New("not supported on this system")

func Check() Status { return StatusUnsupported }

func Install() error { return errUnsupported }

func Remove() error { return errUnsupported }

func Setup([]string) int { return 1 }

func Run(context.Context, scrcpy.Install, []string) int { return 1 }
