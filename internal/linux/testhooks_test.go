//go:build linux && (amd64 || arm64)

package linux

import "testing"

// TestPointerPositionReportsAMissingBinding checks that the pointer position
// is an error, not 0, 0, when GDK has no function that reads it, so a check
// that compares two positions cannot pass on positions it never read.
func TestPointerPositionReportsAMissingBinding(t *testing.T) {
	if x, y, err := pointerPosition("gdk_device_get_position_absent"); err == nil {
		t.Fatalf("pointerPosition returned %d, %d without an error", x, y)
	}
}
