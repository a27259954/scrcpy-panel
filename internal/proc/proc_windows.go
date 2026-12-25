package proc

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmClose    = 0x0010
	ctrlCEvent = 0
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")

	attachConsole            = kernel32.NewProc("AttachConsole")
	freeConsole              = kernel32.NewProc("FreeConsole")
	setConsoleCtrlHandler    = kernel32.NewProc("SetConsoleCtrlHandler")
	generateConsoleCtrlEvent = kernel32.NewProc("GenerateConsoleCtrlEvent")
	postMessage              = user32.NewProc("PostMessageW")
)

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

func interrupt(pid int) bool {
	return closeWindows(uint32(pid)) || sendCtrlC(uint32(pid))
}

type windowSearch struct {
	pid   uint32
	found bool
}

// A single callback, because Windows callbacks are never released.
var closeCallback = syscall.NewCallback(func(hwnd windows.HWND, param uintptr) uintptr {
	s := (*windowSearch)(*(*unsafe.Pointer)(unsafe.Pointer(&param)))
	var owner uint32
	windows.GetWindowThreadProcessId(hwnd, &owner)
	if owner == s.pid && windows.IsWindowVisible(hwnd) {
		postMessage.Call(uintptr(hwnd), wmClose, 0, 0)
		s.found = true
	}
	return 1
})

func closeWindows(pid uint32) bool {
	s := &windowSearch{pid: pid}
	windows.EnumWindows(closeCallback, unsafe.Pointer(s))
	return s.found
}

var consoleMu sync.Mutex

// swallow keeps a Ctrl+C meant for a child from ending this process. Unlike
// SetConsoleCtrlHandler(NULL, TRUE), it is not inherited by new children.
var swallow = syscall.NewCallback(func(uintptr) uintptr { return 1 })

func init() {
	// Whoever started us may have disabled Ctrl+C, and children inherit that.
	// They would then ignore sendCtrlC and lose their recording.
	setConsoleCtrlHandler.Call(0, 0)
}

// sendCtrlC reaches a process without windows through its hidden console.
func sendCtrlC(pid uint32) bool {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	if ok, _, _ := attachConsole.Call(uintptr(pid)); ok == 0 {
		return false
	}
	setConsoleCtrlHandler.Call(swallow, 1) // attaching resets the handlers
	sent, _, _ := generateConsoleCtrlEvent.Call(ctrlCEvent, 0)
	time.Sleep(100 * time.Millisecond) // delivery is asynchronous
	setConsoleCtrlHandler.Call(swallow, 0)
	freeConsole.Call()
	return sent != 0
}
