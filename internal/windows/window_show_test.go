//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// showTestWindow creates a hidden top-level window on the thread of the
// test, which the test locks to it, and destroys it when the test ends.
func showTestWindow(t *testing.T) uintptr {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	hwnd := createWindow(0, "STATIC", "", wsOverlapped, 0, 0, 200, 100, 0)
	if hwnd == 0 {
		t.Fatal("the test window was not created")
	}
	t.Cleanup(func() { procDestroyWindow.Call(hwnd) })
	return hwnd
}

// Window.Show hands the show of a window without a parent to
// AppOptions.WindowShow, which receives the HWND once and decides where the
// window goes: the window stays off the screen, as the show did not put it
// there. Without the option Show puts the window on the screen.
func TestShowOfAWindowShow(t *testing.T) {
	for _, c := range []struct {
		name      string
		installed bool
		shows     int
		visible   bool
	}{
		{"by default", false, 0, true},
		{"with a window show", true, 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			hwnd := showTestWindow(t)
			var shown []uintptr
			b := &Backend{}
			if c.installed {
				b.windowShow = func(window uintptr) { shown = append(shown, window) }
			}
			w := &window{b: b, opts: &platform.WindowOptions{}, hwnd: hwnd}
			w.Show()
			if len(shown) != c.shows || (c.shows == 1 && shown[0] != hwnd) {
				t.Errorf("the window show received %v, want %d calls with the window %#x", shown, c.shows, hwnd)
			}
			if visible, _, _ := procIsWindowVisible.Call(hwnd); (visible != 0) != c.visible {
				t.Errorf("the window is on the screen: %v, want %v", visible != 0, c.visible)
			}
		})
	}
}
