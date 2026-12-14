package ui

import "testing"

// A corner of a page is a quarter of a circle, and Apple's begins to curve earlier.
func TestCircularCornersCurveAsOnAPage(t *testing.T) {
	before := continuousCorners
	defer func() { continuousCorners = before }()
	edge := func() uint32 {
		img := Render(func(c *Context) {
			Box(c).Size(60, 60).Background(Hex("#ffffff")).Children(func() {
				Box(c).Size(60, 60).Radius(12).Background(Hex("#000000"))
			})
		}, 60, 60, 1)
		r, _, _, _ := img.At(0, 13).RGBA() // beside the end of a corner of 12
		return r
	}
	CircularCorners()
	if got := edge(); got != 0 {
		t.Errorf("the edge under the corner is %d, want the whole color", got)
	}
}
