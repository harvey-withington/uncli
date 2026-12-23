//go:build windows

package bridge

import (
	"log/slog"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Wails gives the page the keyboard whenever the window gets it
// (WM_SETFOCUS), and ends the program if the page can't take it: its
// WebView2 library exits on any error (go-webview2's errorCallback, still
// so in Wails 2.17). A window can't pass focus on while it is disabled,
// which it is behind the page's own file dialog, and Windows can hand focus
// back as the dialog closes, a moment before enabling it again. So a file
// input in the page (an artifact's, a tool's view) could close UNCLI, with
// no crash reported. The folder dialog, Wails' own, enables it first.
//
// focusGuard stands in front of the window's own procedure and holds such
// a message back until the page can have the keyboard.

const (
	wmSetFocus = 0x0007
	wmEnable   = 0x000A
	// wailsClass is the window class Wails gives its window.
	wailsClass = "wailsWindow"
)

// gwlpWndProc is GWLP_WNDPROC (-4): the window's procedure.
var gwlpWndProc = ^uintptr(3)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	procFindWindowEx      = user32.NewProc("FindWindowExW")
	procGetWindowLongPtr  = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtr  = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProc    = user32.NewProc("CallWindowProcW")
	procDefWindowProc     = user32.NewProc("DefWindowProcW")
	procPostMessage       = user32.NewProc("PostMessageW")
	procRegisterMessage   = user32.NewProc("RegisterWindowMessageW")
	procGetFocus          = user32.NewProc("GetFocus")
	procIsWindowEnabled   = user32.NewProc("IsWindowEnabled")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procIsIconic          = user32.NewProc("IsIconic")
	procGetWindowThreadID = user32.NewProc("GetWindowThreadProcessId")
)

// focusWindow is what the guard asks of the window and does to it.
type focusWindow struct {
	// ready: the page can take the keyboard (the window is shown and enabled).
	ready func() bool
	// focused: the window itself has the keyboard.
	focused func() bool
	// later asks for retry to come back as a message, once this one is done.
	later func()
	// pass gives a message to the window's own procedure.
	pass func(msg, wparam, lparam uintptr) uintptr
	// ignore gives it to Windows' default one.
	ignore func(msg, wparam, lparam uintptr) uintptr
}

// focusGuard holds the page's focus back while the window can't pass it
// on. It is used from the window's thread only.
type focusGuard struct {
	win focusWindow
	// retry is the message later posts.
	retry uintptr
	// owed: focus came while the page couldn't take it.
	owed bool
}

func (g *focusGuard) handle(msg, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmSetFocus:
		g.owed = !g.win.ready()
		if g.owed {
			return g.win.ignore(msg, wparam, lparam)
		}
	case wmEnable:
		// Not here: whoever enables the window waits for this to return.
		if wparam != 0 && g.owed {
			g.win.later()
		}
	case g.retry:
		if g.owed && g.win.ready() {
			g.owed = false
			if g.win.focused() {
				g.win.pass(wmSetFocus, 0, 0)
			}
		}
		return 0
	}
	return g.win.pass(msg, wparam, lparam)
}

// guarded says the window has its guard: once a run, however often the
// page loads.
var guarded atomic.Bool

// guardFocus puts a focusGuard in front of the app's window.
func guardFocus() {
	if guarded.Swap(true) {
		return
	}
	hwnd := ownWindow()
	if hwnd == 0 {
		slog.Warn("the window wasn't found, so its focus isn't guarded")
		return
	}
	own, _, _ := procGetWindowLongPtr.Call(hwnd, gwlpWndProc)
	if own == 0 {
		slog.Warn("the window's procedure wasn't found, so its focus isn't guarded")
		return
	}
	name, err := windows.UTF16PtrFromString("UNCLI.PageFocus")
	if err != nil {
		return
	}
	retry, _, _ := procRegisterMessage.Call(uintptr(unsafe.Pointer(name)))
	is := func(proc *windows.LazyProc) bool {
		yes, _, _ := proc.Call(hwnd)
		return yes != 0
	}
	guard := &focusGuard{retry: retry}
	guard.win = focusWindow{
		ready: func() bool { return is(procIsWindowEnabled) && is(procIsWindowVisible) && !is(procIsIconic) },
		focused: func() bool {
			at, _, _ := procGetFocus.Call()
			return at == hwnd
		},
		later: func() { _, _, _ = procPostMessage.Call(hwnd, retry, 0, 0) },
		pass: func(msg, wparam, lparam uintptr) uintptr {
			r, _, _ := procCallWindowProc.Call(own, hwnd, msg, wparam, lparam)
			return r
		},
		ignore: func(msg, wparam, lparam uintptr) uintptr {
			r, _, _ := procDefWindowProc.Call(hwnd, msg, wparam, lparam)
			return r
		},
	}
	proc := windows.NewCallback(func(_, msg, wparam, lparam uintptr) uintptr { return guard.handle(msg, wparam, lparam) })
	if previous, _, err := procSetWindowLongPtr.Call(hwnd, gwlpWndProc, proc); previous == 0 {
		slog.Warn("the window's focus isn't guarded", "error", err)
	}
}

// ownWindow is this program's Wails window, or 0.
func ownWindow() uintptr {
	class, err := windows.UTF16PtrFromString(wailsClass)
	if err != nil {
		return 0
	}
	var at uintptr
	for {
		at, _, _ = procFindWindowEx.Call(0, at, uintptr(unsafe.Pointer(class)), 0)
		if at == 0 {
			return 0
		}
		var pid uint32
		_, _, _ = procGetWindowThreadID.Call(at, uintptr(unsafe.Pointer(&pid)))
		if pid == windows.GetCurrentProcessId() {
			return at
		}
	}
}
