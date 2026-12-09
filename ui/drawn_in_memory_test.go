package ui

import "testing"

// TestDrawnInMemoryBeforeAttach checks that a Content not yet attached to a
// window reports no frames drawn in memory.
func TestDrawnInMemoryBeforeAttach(t *testing.T) {
	c := View(func(c *Context) {})
	if c.DrawnInMemory() {
		t.Error("a content not yet shown in a window reports frames drawn in memory")
	}
}
