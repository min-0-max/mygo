package ui

import "testing"

// Measure gives the size of an element by its content, built this frame, as if it had no width or height of its own: a host that places
// the element at a fixed size in an absolute box (a layout outside mygo, F2183) reads its natural size there, and a cap of its width gives
// its height at that width.
func TestMeasureGivesTheContentSizeOfAnElementPlacedAtAFixedSize(t *testing.T) {
	var natural, capped [2]float32
	var placed Rect
	tt := NewTester(func(c *Context) {
		Box(c).Size(400, 300).Children(func() {
			row := Row(c).Padding(4, 8, 4, 8).Gap(6).Absolute().Left(10).Top(20).Size(300, 100)
			row.Children(func() {
				Box(c).Size(50, 16)
				Box(c).Size(30, 24)
			})
			natural[0], natural[1] = row.Measure(0)
			capped[0], capped[1] = row.Measure(60)
			placed = row.LayoutBounds()
		})
	}, 400, 300)
	tt.Frame()
	if natural != [2]float32{50 + 6 + 30 + 16, 24 + 8} {
		t.Errorf("the natural size is %v, want [102 32]", natural)
	}
	if capped[0] != 60 {
		t.Errorf("the size capped at 60 is %v, want the width 60", capped)
	}
	if placed.W != 300 || placed.H != 100 {
		t.Errorf("the element is placed at %+v, want its fixed size 300x100 after the measure", placed)
	}
}

// A text measured at a width that wraps it is as high as its lines there.
func TestMeasureGivesTheHeightOfATextAtACappedWidth(t *testing.T) {
	var one, wrapped [2]float32
	tt := NewTester(func(c *Context) {
		Box(c).Size(400, 300).Children(func() {
			text := Text(c, "word word word word word word").Absolute().Size(10, 10)
			one[0], one[1] = text.Measure(0)
			wrapped[0], wrapped[1] = text.Measure(one[0] / 2)
		})
	}, 400, 300)
	tt.Frame()
	if one[0] <= 10 || one[1] <= 0 {
		t.Fatalf("the text measures %v, want its own line, not its fixed 10x10", one)
	}
	if wrapped[1] <= one[1] {
		t.Errorf("the text at half its width is %v high, want more than one line %v", wrapped[1], one[1])
	}
}
