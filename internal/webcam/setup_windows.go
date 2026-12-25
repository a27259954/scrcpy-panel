package webcam

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	firstBuild = 22000 // Windows 11, which introduced virtual cameras

	// Has to be machine-wide: the camera service runs under its own accounts,
	// which see neither the user's registry nor the user's files.
	classKey = `SOFTWARE\Classes\CLSID\{B9A0C6F1-6B0E-4C63-9C0D-6F5B2E7D41A8}`
	fileGlob = "camera-*.dll"
)

var supported = sync.OnceValue(func() bool {
	if runtime.GOARCH != "amd64" || windows.RtlGetVersion().BuildNumber < firstBuild || component() == nil {
		return false
	}
	// The service has the architecture of the system, not of this process.
	var process, native uint16
	err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native)
	return err == nil && native == 0x8664 // IMAGE_FILE_MACHINE_AMD64
})

func directory() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	return filepath.Join(root, "scrcpy-panel"), err
}

// installedPath is where this version of the component belongs. The name
// changes with the content, because the service may keep an old file in use.
func installedPath() (string, error) {
	dir, err := directory()
	sum := sha256.Sum256(component())
	return filepath.Join(dir, "camera-"+hex.EncodeToString(sum[:4])+".dll"), err
}

// Check reports whether the component is installed.
func Check() Status {
	if !supported() {
		return StatusUnsupported
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, classKey+`\InprocServer32`, registry.QUERY_VALUE)
	if err != nil {
		return StatusMissing
	}
	defer k.Close()
	registered, _, err := k.GetStringValue("")
	if err != nil {
		return StatusMissing
	}
	path, err := installedPath()
	if err != nil || registered != path {
		return StatusOutdated
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, component()) {
		return StatusOutdated
	}
	return StatusReady
}

// Install registers the component. Windows asks the user for permission.
func Install() error { return elevate(setupInstall) }

// Remove undoes Install.
func Remove() error { return elevate(setupRemove) }

// Setup is what the elevated process does. It returns its exit code, which is
// the Windows error if there was one.
func Setup(args []string) int {
	err := errors.New("unknown command")
	if len(args) == 1 {
		switch args[0] {
		case setupInstall:
			err = install()
		case setupRemove:
			err = remove()
		}
	}
	var code syscall.Errno
	switch {
	case err == nil:
		return 0
	case errors.As(err, &code):
		return int(code)
	default:
		return int(windows.ERROR_INVALID_FUNCTION)
	}
}

func install() error {
	if !supported() {
		return windows.ERROR_NOT_SUPPORTED
	}
	path, err := installedPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if content, err := os.ReadFile(path); err != nil || !bytes.Equal(content, component()) {
		if err := os.WriteFile(path, component(), 0o644); err != nil {
			return err
		}
	}
	class, _, err := registry.CreateKey(registry.LOCAL_MACHINE, classKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer class.Close()
	server, _, err := registry.CreateKey(registry.LOCAL_MACHINE, classKey+`\InprocServer32`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer server.Close()
	if err := errors.Join(
		class.SetStringValue("", deviceName),
		server.SetStringValue("", path),
		server.SetStringValue("ThreadingModel", "Both"),
	); err != nil {
		return err
	}
	discard(filepath.Dir(path), path)
	return nil
}

func remove() error {
	for _, key := range []string{classKey + `\InprocServer32`, classKey} {
		if err := registry.DeleteKey(registry.LOCAL_MACHINE, key); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	dir, err := directory()
	if err != nil {
		return err
	}
	discard(dir, "")
	if os.Remove(dir) != nil {
		atRestart(dir)
	}
	return nil
}

// discard deletes the components in dir except keep. Those the camera service
// still uses go at the next restart. They are renamed until then, or the restart
// would delete a component that was installed again under the same name.
func discard(dir, keep string) {
	files, _ := filepath.Glob(filepath.Join(dir, fileGlob))
	for i, f := range files {
		if f == keep || os.Remove(f) == nil {
			continue
		}
		old := filepath.Join(dir, fmt.Sprintf("camera-old-%d-%d.dll", time.Now().UnixNano(), i))
		if os.Rename(f, old) == nil {
			f = old
		}
		atRestart(f)
	}
}

func atRestart(path string) {
	if p, err := windows.UTF16PtrFromString(path); err == nil {
		windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	window     windows.HWND
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instance   windows.Handle
	idList     uintptr
	class      *uint16
	classKey   windows.Handle
	hotKey     uint32
	icon       windows.Handle
	process    windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// elevate runs Setup(command) as administrator and waits for it.
func elevate(command string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	const (
		noCloseProcess = 0x40
		noAsync        = 0x100
	)
	info := shellExecuteInfo{mask: noCloseProcess | noAsync, window: windows.GetForegroundWindow()}
	info.size = uint32(unsafe.Sizeof(info))
	info.verb, _ = windows.UTF16PtrFromString("runas")
	if info.file, err = windows.UTF16PtrFromString(self); err != nil {
		return err
	}
	if info.parameters, err = windows.UTF16PtrFromString(CommandSetup + " " + command); err != nil {
		return err
	}
	if ok, _, err := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return ErrCancelled
		}
		return err
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%w (%d)", syscall.Errno(code), code)
	}
	return nil
}
