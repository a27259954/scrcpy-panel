package webcam

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"golang.org/x/sys/windows"

	"scrcpy-panel/internal/scrcpy"
)

// deviceName is what applications list the camera as.
const deviceName = "scrcpy-panel"

// Exit codes, the same as scrcpy's.
const (
	exitOK           = 0
	exitFailed       = 1
	exitDisconnected = 2
)

var errInUse = errors.New("the webcam is already running")

// Run is the worker process. It runs until its standard input is closed, which
// also happens when the panel is gone.
func Run(ctx context.Context, in scrcpy.Install, args []string) int {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		// A read error means that there is no input at all, as opposed to one
		// that ended.
		if _, err := io.Copy(io.Discard, os.Stdin); err == nil {
			stop()
		}
	}()
	err := run(ctx, in, args)
	switch {
	case ctx.Err() != nil:
		return exitOK
	case errors.Is(err, io.EOF):
		fmt.Println("WARN: Device disconnected")
		return exitDisconnected
	default:
		fmt.Println("ERROR:", err)
		return exitFailed
	}
}

func run(ctx context.Context, in scrcpy.Install, args []string) error {
	r, err := parse(args)
	if err != nil {
		return err
	}
	unlock, err := lock()
	if err != nil {
		return err
	}
	defer unlock()
	if in.Path == "" || in.ADB == "" {
		return errors.New("scrcpy was not found")
	}
	if Check() != StatusReady {
		return errors.New("the webcam component is not installed")
	}
	path, err := installedPath()
	if err != nil {
		return err
	}
	lib, err := load(path)
	if err != nil {
		return err
	}
	frames, err := newBroadcaster(strconv.Itoa(os.Getpid()))
	if err != nil {
		return err
	}
	defer frames.close()

	p, err := openPhone(ctx, in, r, os.Stdout)
	if err != nil {
		return err
	}
	defer p.close()
	defer context.AfterFunc(ctx, func() { p.conn.Close() })()

	defer enter()()
	dec, err := lib.newDecoder()
	if err != nil {
		return fmt.Errorf("could not open the video decoder: %w", err)
	}
	defer dec.close()
	var cam *camera
	defer func() {
		if cam != nil {
			cam.close()
		}
	}()
	for {
		pkt, err := p.next()
		if err != nil {
			return err
		}
		if err := dec.push(pkt); err != nil {
			return fmt.Errorf("could not decode the video: %w", err)
		}
		for {
			width, height, ok, err := dec.pull()
			if err != nil {
				return fmt.Errorf("could not decode the video: %w", err)
			}
			if !ok {
				break
			}
			f := frames.newFrame(width, height)
			if err := dec.copy(f.pixels()); err != nil {
				return fmt.Errorf("could not decode the video: %w", err)
			}
			frames.publish(f)
			if cam == nil {
				// Only now is the size of the picture known.
				c, err := lib.newCamera(deviceName, frames.path, width, height, r.fps)
				if err != nil {
					return fmt.Errorf("could not create the virtual camera: %w", err)
				}
				cam = c
				fmt.Printf("INFO: Webcam: %dx%d, %d fps\n", width, height, r.fps)
			}
		}
	}
}

// lock makes sure that there is only one camera, as applications could not
// tell several apart.
func lock() (unlock func(), err error) {
	name, err := windows.UTF16PtrFromString(`Local\scrcpy-panel-webcam`)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(h)
		return nil, errInUse
	}
	return func() { windows.CloseHandle(h) }, err
}
