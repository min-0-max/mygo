//go:build !js

package e2e

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// A hidden window reports the size and the place it is given, as a shown
// one does once the window manager configured it. GTK sends no
// configure-event for a window that is not mapped.
func TestHiddenWindowReportsResizeAndMove(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{Width: 400, Height: 300, Hidden: true})
	resized, moved := make(chan struct{}, 8), make(chan struct{}, 8)
	w.OnResize(func() { resized <- struct{}{} })
	w.OnMove(func() { moved <- struct{}{} })
	w.SetSize(500, 320)
	select {
	case <-resized:
	case <-time.After(5 * time.Second):
		t.Fatal("a hidden window reported no resize within 5s")
	}
	if width, height := w.Size(); width != 500 || height != 320 {
		t.Errorf("size = %dx%d, want 500x320", width, height)
	}
	w.SetPosition(40, 60)
	select {
	case <-moved:
	case <-time.After(5 * time.Second):
		t.Fatal("a hidden window reported no move within 5s")
	}
	if x, y := w.Position(); x != 40 || y != 60 {
		t.Errorf("position = %d, %d, want 40, 60", x, y)
	}
	if w.IsVisible() {
		t.Error("the window showed")
	}
}
