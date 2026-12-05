//go:build linux && (amd64 || arm64)

package e2e

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/ui"
)

// TestNativeViewLinux checks the native view of a window on Linux: the
// window takes a GtkWidget as its native view under the content, refuses
// a second one, gives the application the
// placement of an element that names a widget inside it, lets the pointer
// through the content in the clip of that element, and, once the frame no
// longer shows the element, gives the keyboard back to the content and
// takes the pointer there again.
func TestNativeViewLinux(t *testing.T) {
	var view, child uintptr
	mygo.RunOnMain(func() { view, child = linux.TestNewNativeViewWidgets() })
	var shown atomic.Bool
	shown.Store(true)
	w := newWindow(t, mygo.WindowOptions{Title: "Native view", Width: 300, Height: 200, Content: ui.View(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255)).Children(func() {
			if shown.Load() {
				ui.NativeView(c, child, child).Absolute().Left(40).Top(30).Size(100, 80)
			}
		})
	})})
	var mu sync.Mutex
	var placed [][]mygo.NativePlacement
	place := func(views []mygo.NativePlacement) {
		mu.Lock()
		placed = append(placed, append([]mygo.NativePlacement(nil), views...))
		mu.Unlock()
	}
	if err := w.NewNativeView(view, place); err != nil {
		t.Fatalf("NewNativeView: %v", err)
	}
	if err := w.NewNativeView(view, place); err == nil {
		t.Error("the window took a second native view")
	}
	lastPlaced := func() (views []mygo.NativePlacement, ok bool) {
		mu.Lock()
		defer mu.Unlock()
		if len(placed) == 0 {
			return nil, false
		}
		return placed[len(placed)-1], true
	}
	eventually(t, "the placement of the native view element", func() bool {
		views, _ := lastPlaced()
		return len(views) == 1 && views[0].View == child && views[0].Box == mygo.RectF{X: 40, Y: 30, W: 100, H: 80}
	})
	state := func(x, y int32) (under, through, focused bool) {
		mygo.RunOnMain(func() { under, through, focused = linux.TestNativeViewState(w.NativeHandle(), view, x, y) })
		return under, through, focused
	}
	if under, through, _ := state(90, 70); !under || !through {
		t.Fatalf("in the element: the native view under the content %v, the pointer through the content %v", under, through)
	}
	if _, through, _ := state(10, 10); through {
		t.Fatal("outside the element, the content lets the pointer through")
	}
	mygo.RunOnMain(func() { linux.TestFocusWidget(child) })
	shown.Store(false)
	w.Invalidate()
	eventually(t, "the frame without the element", func() bool {
		views, ok := lastPlaced()
		return ok && len(views) == 0
	})
	if _, through, focused := state(90, 70); through || !focused {
		t.Fatalf("without the element: the pointer through the content %v, the content has the keyboard %v", through, focused)
	}
}
