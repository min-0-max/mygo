//go:build linux && (amd64 || arm64)

package linux

import (
	"errors"
	"log"
	"slices"
	"sync"

	"github.com/egoist/mygo/internal/platform"
)

// The native view of a window (platform.NativeViewSurface) is a GtkWidget
// that the application made, which the surface puts in the overlay of its
// layers (makeLayers), as a child under the area, over the layout of its
// web views, filling the content. The area lets the pointer through, and
// shows what is under it, in the clips of the native view elements that
// the frame shows, but where the content painted over them (shape), as it
// does for its web views. The native view passes the pointer to what is
// under it where none of its widgets takes it. The application owns what
// is in the native view.

var (
	nativeViewOnce                  sync.Once
	gtkWidgetGetType                func() uintptr
	gtkOverlayReorderOverlay        func(o, w ptr, index int32)
	gtkOverlaySetOverlayPassThrough func(o, w ptr, pass bool)
	gtkWidgetIsAncestor             func(w, ancestor ptr) bool
	gtkWindowGetFocus               func(win ptr) ptr
	gtkWidgetChildFocus             func(w ptr, direction int32) bool
)

// errDestroyed is the error of a window that closed.
var errDestroyed = errors.New("mygo: window has been destroyed")

func loadNativeView() {
	nativeViewOnce.Do(func() {
		loadWebViews()
		mustBind(libGTK, &gtkWidgetGetType, "gtk_widget_get_type")
		mustBind(libGTK, &gtkOverlayReorderOverlay, "gtk_overlay_reorder_overlay")
		mustBind(libGTK, &gtkOverlaySetOverlayPassThrough, "gtk_overlay_set_overlay_pass_through")
		mustBind(libGTK, &gtkWidgetIsAncestor, "gtk_widget_is_ancestor")
		mustBind(libGTK, &gtkWindowGetFocus, "gtk_window_get_focus")
		mustBind(libGTK, &gtkWidgetChildFocus, "gtk_widget_child_focus")
	})
}

// NewNativeView puts view, a GtkWidget without a parent, under the area as
// the native view of the window.
func (s *surface) NewNativeView(view uintptr) error {
	if s.w.closed {
		return errDestroyed
	}
	if s.native != 0 {
		return errors.New("mygo: the window has a native view")
	}
	loadNativeView()
	v := ptr(view)
	if v == 0 || !gTypeCheckInstanceIsA(v, gtkWidgetGetType()) {
		return errors.New("mygo: a native view is a GtkWidget")
	}
	if gtkWidgetGetParent(v) != 0 {
		return errors.New("mygo: the native view is in a container")
	}
	if s.layers == 0 {
		s.makeLayers()
	}
	gtkOverlayAddOverlay(s.layers, v)
	// The overlay stacks its overlays in the order they came: the native
	// view goes first, under the area and the overlays after it.
	gtkOverlayReorderOverlay(s.layers, v, 0)
	gtkOverlaySetOverlayPassThrough(s.layers, v, true)
	gtkWidgetShow(v)
	s.native = v
	s.nativeLogged = map[uintptr]bool{}
	return nil
}

// PlaceNativeViews notes where the frame shows the native view elements
// that name a widget inside the native view and a key widget inside that,
// gives them to the application, and shapes the area by them. The keyboard
// then leaves a widget of an element the frame no longer shows for the
// area.
func (s *surface) PlaceNativeViews(views []platform.NativeViewPlacement, apply func()) {
	if s.native == 0 || s.w.closed {
		return
	}
	last := s.nativePlaced
	s.nativePlaced = slices.DeleteFunc(slices.Clone(views), func(p platform.NativeViewPlacement) bool { return !s.named(p) })
	apply()
	s.shape()
	focus := gtkWindowGetFocus(s.w.win)
	for _, p := range last {
		gone := !slices.ContainsFunc(s.nativePlaced, func(o platform.NativeViewPlacement) bool { return o.View == p.View })
		if gone && focus != 0 && within(focus, ptr(p.View)) {
			gtkWidgetGrabFocus(s.area)
			return
		}
	}
}

// named reports whether the element p names a widget inside the native
// view and a key widget inside that, saying once for each view that does
// not.
func (s *surface) named(p platform.NativeViewPlacement) bool {
	view, key := ptr(p.View), ptr(p.KeyView)
	if view != 0 && key != 0 && view != s.native && gtkWidgetIsAncestor(view, s.native) && within(key, view) {
		return true
	}
	if !s.nativeLogged[p.View] {
		s.nativeLogged[p.View] = true
		log.Printf("mygo: a native view element names %#x, no widget inside the native view of the window with its key widget inside it", p.View)
	}
	return false
}

// within reports whether w is ancestor itself or a widget inside it.
func within(w, ancestor ptr) bool { return w == ancestor || gtkWidgetIsAncestor(w, ancestor) }

// TabIntoNativeView gives key, a widget inside the native view, the
// keyboard as Tab does: its first focusable widget, or its last when back.
func (s *surface) TabIntoNativeView(key uintptr, back bool) {
	k := ptr(key)
	if s.w.closed || s.native == 0 || k == 0 || !gtkWidgetIsAncestor(k, s.native) {
		return
	}
	const tabForward, tabBackward = 0, 1 // GtkDirectionType
	direction := int32(tabForward)
	if back {
		direction = tabBackward
	}
	if !gtkWidgetChildFocus(k, direction) {
		gtkWidgetGrabFocus(k)
	}
}

// shapedPlacements returns the placements that the area lets the pointer
// through and shows what is under: those of the web views and of the
// native view elements.
func (s *surface) shapedPlacements() []platform.WebViewPlacement {
	if len(s.nativePlaced) == 0 {
		return s.placed
	}
	all := slices.Clone(s.placed)
	for _, p := range s.nativePlaced {
		all = append(all, p.WebViewPlacement)
	}
	return all
}

var _ platform.NativeViewSurface = (*surface)(nil)
