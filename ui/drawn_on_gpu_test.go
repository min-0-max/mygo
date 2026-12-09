package ui

import "testing"

// TestDrawnOnGPUBeforeAttach checks that a Content not yet attached to a
// window reports no frames drawn on the GPU.
func TestDrawnOnGPUBeforeAttach(t *testing.T) {
	c := View(func(c *Context) {})
	if c.DrawnOnGPU() {
		t.Error("a content not yet shown in a window reports frames drawn on the GPU")
	}
}
