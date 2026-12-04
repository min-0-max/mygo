//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// The native view of a window (platform.NativeViewSurface) is a child
// window that the application made, which the surface takes as a child
// window of its own, at the bottom of its children, filling the surface.
// The frames then show through DirectComposition, on a topmost target of
// the surface's window, which DWM composes over the child windows: frames
// are transparent where the content shows a view inside the native view
// through a native view element, and the views show there. The application
// owns what is in the native view and how it takes the pointer.

var (
	procSetParent = user32.NewProc("SetParent")
	procGetParent = user32.NewProc("GetParent")
	procGetFocus  = user32.NewProc("GetFocus")
	procIsChild   = user32.NewProc("IsChild")
	procIsWindow  = user32.NewProc("IsWindow")
)

const hwndBottom = 1 // HWND_BOTTOM

// NewNativeView takes view, a child window of the surface's window, as the
// native view of the window, under the frames.
func (s *surface) NewNativeView(view uintptr) error {
	if s.w.closed {
		return errDestroyed
	}
	if s.native != 0 {
		return errors.New("mygo: the window has a native view")
	}
	if valid, _, _ := procIsWindow.Call(view); view == 0 || valid == 0 {
		return errors.New("mygo: a native view is a window")
	}
	if parent, _, _ := procGetParent.Call(view); parent != s.w.hwnd {
		return errors.New("mygo: a native view is a child window of its window")
	}
	if previous, _, err := procSetParent.Call(view, s.hwnd); previous == 0 {
		return errors.New("mygo: the native view cannot move into the surface: " + err.Error())
	}
	s.native = view
	var r rect
	procGetClientRect.Call(s.hwnd, uintptr(unsafe.Pointer(&r)))
	procSetWindowPos.Call(view, hwndBottom, 0, 0, uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoActivate|swpShowWindow)
	if !s.w.noRedirect && s.layer == nil {
		// The frames show through DirectComposition from now on, over the
		// native view, with their alpha: the content makes its renderer
		// again (Native), and frames drawn in memory go through the
		// compositor.
		s.send(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
		procInvalidateRectW.Call(s.hwnd, 0, 0)
	}
	return nil
}

// fitNativeView makes the native view fill the surface.
func (s *surface) fitNativeView(width, height int32) {
	if s.native != 0 {
		procSetWindowPos.Call(s.native, 0, 0, 0, uintptr(width), uintptr(height), swpNoZOrder|swpNoActivate|swpNoMove)
	}
}

// PlaceNativeViews notes where the frame shows the native view elements
// and calls apply, which gives them to the application. The keyboard then
// leaves a view of an element the frame no longer shows for the surface.
func (s *surface) PlaceNativeViews(views []platform.NativeViewPlacement, apply func()) {
	s.nativePlaced = append(s.nativePlaced[:0], views...)
	apply()
	focus, _, _ := procGetFocus.Call()
	if focus == 0 || s.native == 0 {
		return
	}
	if inside, _, _ := procIsChild.Call(s.native, focus); inside == 0 {
		return
	}
	for _, p := range views {
		if p.View == focus {
			return
		}
		if inside, _, _ := procIsChild.Call(p.View, focus); inside != 0 {
			return
		}
	}
	procSetFocus.Call(s.hwnd)
}

// TabIntoNativeView gives key, a window inside the native view, the
// keyboard as Tab does. back changes nothing: the window key takes the
// keyboard as one window, from either end.
func (s *surface) TabIntoNativeView(key uintptr, back bool) {
	if s.native == 0 {
		return
	}
	if inside, _, _ := procIsChild.Call(s.native, key); inside == 0 {
		return
	}
	procSetFocus.Call(key)
}
