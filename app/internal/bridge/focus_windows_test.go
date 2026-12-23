//go:build windows

package bridge

import (
	"slices"
	"testing"
)

const testRetry = 0xC123

// guardedWindow is a window as the guard sees it, noting what reaches its
// own procedure.
type guardedWindow struct {
	ready, focused bool
	posted         int
	passed         []uintptr
	guard          *focusGuard
}

func newGuardedWindow() *guardedWindow {
	w := &guardedWindow{ready: true, focused: true}
	w.guard = &focusGuard{retry: testRetry, win: focusWindow{
		ready:   func() bool { return w.ready },
		focused: func() bool { return w.focused },
		later:   func() { w.posted++ },
		pass:    func(msg, _, _ uintptr) uintptr { w.passed = append(w.passed, msg); return 1 },
		ignore:  func(uintptr, uintptr, uintptr) uintptr { return 0 },
	}}
	return w
}

func (w *guardedWindow) want(t *testing.T, when string, msgs ...uintptr) {
	t.Helper()
	if !slices.Equal(w.passed, msgs) {
		t.Errorf("%s: the window's procedure got %#x, want %#x", when, w.passed, msgs)
	}
}

func TestFocusReachesAWindowThatCanTakeIt(t *testing.T) {
	w := newGuardedWindow()
	w.guard.handle(wmSetFocus, 0, 0)
	w.guard.handle(wmEnable, 1, 0)
	w.want(t, "an enabled window", wmSetFocus, wmEnable)
	if w.posted != 0 {
		t.Error("nothing was owed, yet focus was asked for again")
	}
}

// A file dialog closing: focus comes back before the window is enabled.
func TestFocusWaitsForTheWindowToBeEnabled(t *testing.T) {
	w := newGuardedWindow()
	w.ready = false
	w.guard.handle(wmSetFocus, 0, 0)
	w.want(t, "disabled")

	w.ready = true
	w.guard.handle(wmEnable, 1, 0)
	w.want(t, "as it is enabled", wmEnable)
	if w.posted != 1 {
		t.Fatalf("asked for focus again %d times, want once", w.posted)
	}
	w.guard.handle(testRetry, 0, 0)
	w.want(t, "afterwards", wmEnable, wmSetFocus)

	w.guard.handle(testRetry, 0, 0)
	w.want(t, "asked twice", wmEnable, wmSetFocus)
}

func TestFocusOwedIsDroppedWhenItWentElsewhere(t *testing.T) {
	w := newGuardedWindow()
	w.ready = false
	w.guard.handle(wmSetFocus, 0, 0)
	w.ready, w.focused = true, false
	w.guard.handle(testRetry, 0, 0)
	w.want(t, "focus is another window's")
}

func TestFocusStaysOwedWhileTheWindowIsDisabledAgain(t *testing.T) {
	w := newGuardedWindow()
	w.ready = false
	w.guard.handle(wmSetFocus, 0, 0)
	w.guard.handle(wmEnable, 0, 0)
	w.guard.handle(testRetry, 0, 0)
	w.want(t, "still disabled", wmEnable)
	if w.posted != 0 {
		t.Error("asked for focus as the window was disabled")
	}
	w.ready = true
	w.guard.handle(testRetry, 0, 0)
	w.want(t, "enabled at last", wmEnable, wmSetFocus)
}
