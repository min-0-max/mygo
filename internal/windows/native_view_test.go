//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

var procGetWindow = user32.NewProc("GetWindow")

const gwHwndNext = 2

// nativeTestWindow creates a hidden top-level window on the thread of the
// test, which the test locks to it, and destroys it when the test ends.
func nativeTestWindow(t *testing.T) uintptr {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	hwnd := createWindow(0, "STATIC", "", wsOverlapped, 0, 0, 400, 300, 0)
	if hwnd == 0 {
		t.Fatal("the test window was not created")
	}
	t.Cleanup(func() { procDestroyWindow.Call(hwnd) })
	return hwnd
}

// nativeViewSurface makes a window with a surface in it, which a child
// window of the test window stands for, and a native view of the
// application, a child window of the window. The window has no
// redirection bitmap, as its frames then show through DirectComposition
// already.
func nativeViewSurface(t *testing.T) (*surface, uintptr) {
	t.Helper()
	top := nativeTestWindow(t)
	content := createWindow(0, "STATIC", "", wsChild|wsVisible, 0, 0, 300, 200, top)
	view := createWindow(0, "STATIC", "", wsChild, 0, 0, 0, 0, top)
	if content == 0 || view == 0 {
		t.Fatal("the test windows were not created")
	}
	return &surface{w: &window{hwnd: top, noRedirect: true}, hwnd: content}, view
}

func clientSize(hwnd uintptr) (int32, int32) {
	var r rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r.Right - r.Left, r.Bottom - r.Top
}

// NewNativeView takes a child window of the window into the surface, at the
// bottom of its children, shown and filling the surface, and the frames
// show through DirectComposition over it.
func TestNewNativeViewTakesTheViewUnderTheFrames(t *testing.T) {
	s, view := nativeViewSurface(t)
	sibling := createWindow(0, "STATIC", "", wsChild|wsVisible, 0, 0, 10, 10, s.hwnd)
	if err := s.NewNativeView(view); err != nil {
		t.Fatal(err)
	}
	if parent, _, _ := procGetParent.Call(view); parent != s.hwnd {
		t.Fatalf("the native view has the parent %#x, want the surface %#x", parent, s.hwnd)
	}
	// The test window does not show, so the style of the view tells it.
	if windowLong(view, gwlStyle)&wsVisible == 0 {
		t.Fatal("the native view does not show")
	}
	if next, _, _ := procGetWindow.Call(view, gwHwndNext); next != 0 {
		t.Fatalf("the window %#x is under the native view, want none", next)
	}
	if below, _, _ := procGetWindow.Call(sibling, gwHwndNext); below != view {
		t.Fatalf("the window under the other child is %#x, want the native view %#x", below, view)
	}
	w, h := clientSize(view)
	if sw, sh := clientSize(s.hwnd); w != sw || h != sh {
		t.Fatalf("the native view is %dx%d, want the surface %dx%d", w, h, sw, sh)
	}
	if !s.viaComposition() {
		t.Fatal("the frames do not show through DirectComposition over the native view")
	}
	procSetWindowPos.Call(s.hwnd, 0, 0, 0, 500, 400, swpNoZOrder|swpNoActivate|swpNoMove)
	s.fitNativeView(clientSize(s.hwnd))
	if w, h := clientSize(view); w != 500 || h != 400 {
		t.Fatalf("the native view is %dx%d after the surface grew, want 500x400", w, h)
	}
}

// A window takes one native view, which is a child window of the window.
func TestNewNativeViewRefusesAnotherView(t *testing.T) {
	s, view := nativeViewSurface(t)
	if err := s.NewNativeView(s.hwnd); err == nil {
		t.Fatal("a child window of the surface was taken as the native view")
	}
	if err := s.NewNativeView(0); err == nil {
		t.Fatal("no window was taken as the native view")
	}
	if err := s.NewNativeView(view); err != nil {
		t.Fatal(err)
	}
	other := createWindow(0, "STATIC", "", wsChild, 0, 0, 0, 0, s.w.hwnd)
	if err := s.NewNativeView(other); err == nil {
		t.Fatal("a second native view was taken")
	}
}

// PlaceNativeViews gives the placements to the application.
func TestPlaceNativeViewsAppliesThePlacements(t *testing.T) {
	s, view := nativeViewSurface(t)
	if err := s.NewNativeView(view); err != nil {
		t.Fatal(err)
	}
	applied := 0
	views := []platform.NativeViewPlacement{{View: view, KeyView: view}}
	s.PlaceNativeViews(views, func() { applied++ })
	if applied != 1 || len(s.nativePlaced) != 1 || s.nativePlaced[0].View != view {
		t.Fatalf("the placements were applied %d times and noted as %v", applied, s.nativePlaced)
	}
}
