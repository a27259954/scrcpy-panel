package webcam

import (
	"embed"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The component is built by scripts/build-camera.mjs. Without it, the package
// compiles but reports webcams as unsupported.
//
//go:embed all:dist
var dist embed.FS

// component returns the DLL, or nil if this build has none.
func component() []byte {
	dll, _ := dist.ReadFile("dist/scrcpy-panel-camera.dll")
	return dll
}

// library is the loaded component. See native/exports.h. Everything but load
// has to happen on one locked thread, on which enter was called.
type library struct {
	decoderCreate, decoderPush, decoderPull, decoderCopy, decoderDestroy *windows.Proc
	cameraCreate, cameraDestroy                                          *windows.Proc
}

type hresult uint32

func (h hresult) Error() string {
	text := windows.Errno(h).Error()
	return fmt.Sprintf("0x%08X %s", uint32(h), text)
}

func check(r uintptr) error {
	if int32(r) < 0 {
		return hresult(r)
	}
	return nil
}

func load(path string) (*library, error) {
	dll, err := windows.LoadDLL(path)
	if err != nil {
		return nil, err
	}
	l := &library{}
	for name, p := range map[string]**windows.Proc{
		"PanelDecoderCreate": &l.decoderCreate, "PanelDecoderPush": &l.decoderPush, "PanelDecoderPull": &l.decoderPull,
		"PanelDecoderCopy": &l.decoderCopy, "PanelDecoderDestroy": &l.decoderDestroy,
		"PanelCameraCreate": &l.cameraCreate, "PanelCameraDestroy": &l.cameraDestroy,
	} {
		if *p, err = dll.FindProc(name); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// enter binds the calling goroutine to a thread prepared for the component.
func enter() (leave func()) {
	runtime.LockOSThread()
	windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	return func() {
		windows.CoUninitialize()
		runtime.UnlockOSThread()
	}
}

// decoder turns H.264 into NV12 frames.
type decoder struct {
	lib    *library
	handle unsafe.Pointer
}

func (l *library) newDecoder() (*decoder, error) {
	d := &decoder{lib: l}
	r, _, _ := l.decoderCreate.Call(uintptr(unsafe.Pointer(&d.handle)))
	return d, check(r)
}

func (d *decoder) push(p packet) error {
	r, _, _ := d.lib.decoderPush.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&p.data[0])), uintptr(len(p.data)), uintptr(p.time/(100*time.Nanosecond)))
	return check(r)
}

// pull decodes the next frame. ok is false if more input is needed first.
func (d *decoder) pull() (width, height int, ok bool, err error) {
	var w, h uint32
	r, _, _ := d.lib.decoderPull.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&w)), uintptr(unsafe.Pointer(&h)))
	return int(w), int(h), r == 0, check(r)
}

// copy writes the pixels of the last frame.
func (d *decoder) copy(dst []byte) error {
	r, _, _ := d.lib.decoderCopy.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&dst[0])), uintptr(len(dst)))
	return check(r)
}

func (d *decoder) close() { d.lib.decoderDestroy.Call(uintptr(d.handle)) }

// camera is the device Windows shows to applications.
type camera struct {
	lib    *library
	handle unsafe.Pointer
}

func (l *library) newCamera(name, pipe string, width, height, fps int) (*camera, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	p, err := windows.UTF16PtrFromString(pipe)
	if err != nil {
		return nil, err
	}
	c := &camera{lib: l}
	r, _, _ := l.cameraCreate.Call(uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(p)), uintptr(width), uintptr(height), uintptr(fps), uintptr(unsafe.Pointer(&c.handle)))
	return c, check(r)
}

func (c *camera) close() { c.lib.cameraDestroy.Call(uintptr(c.handle)) }
