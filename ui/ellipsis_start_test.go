package ui

import "testing"

// TestEllipsisStart checks that an element cut at its start lays out its
// text cut at its start, and that the text beside it does not inherit it.
func TestEllipsisStart(t *testing.T) {
	var cut, plain bool
	coreNewTester(func(c *context) {
		cut = coreText(c, "/home/user/projects/app/main.go").SingleLine().EllipsisStart().textParams(0).EllipsisStart
		plain = coreText(c, "x").SingleLine().textParams(0).EllipsisStart
	}, 400, 300)
	if !cut || plain {
		t.Errorf("the element cut at its start: %v, the text beside: %v", cut, plain)
	}
}
