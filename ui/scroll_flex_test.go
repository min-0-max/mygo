package ui

import "testing"

// The children of a scroll container are laid in its view, as the items of a CSS flex container that scrolls: they shrink to their minimums
// as they overflow it, grow into the room they leave, and the container scrolls by what is still past it.

type flexScrollCase struct {
	name   string
	build  func(c *context)
	pos    []float32 // where each child starts along the container
	size   []float32 // and its size there
	scroll float32   // how far the container scrolls
}

// runFlexScroll lays each case out in a container of 100 by 100, and checks its children along the x axis or the y axis.
func runFlexScroll(t *testing.T, horizontal bool, cases []flexScrollCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var s ScrollState
			var view *node
			tt := coreNewTester(func(c *context) {
				e := coreScroll(c)
				if horizontal {
					e = coreScrollHorizontal(c)
				}
				e.Size(100, 100).TrackScroll(&s)
				view = e
				e.Children(func() { tc.build(c) })
			}, 100, 100)
			tt.Frame()
			i := 0
			for ch := view.first; ch != nil; ch = ch.next {
				pos, size := ch.y, ch.h
				if horizontal {
					pos, size = ch.x, ch.w
				}
				if i < len(tc.size) && (pos != tc.pos[i] || size != tc.size[i]) {
					t.Errorf("child %d at %v, %v long, want it at %v, %v long", i, pos, size, tc.pos[i], tc.size[i])
				}
				i++
			}
			if i != len(tc.size) {
				t.Fatalf("%d children, want %d", i, len(tc.size))
			}
			got := s.MaxY
			if horizontal {
				got = s.MaxX
			}
			if got != tc.scroll {
				t.Errorf("it scrolls by %v, want %v", got, tc.scroll)
			}
		})
	}
}

func TestScrollRowFlex(t *testing.T) {
	item := func(c *context, w, minW float32) *node { return coreBox(c).Width(w).MinWidth(minW) }
	runFlexScroll(t, true, []flexScrollCase{
		{"shrinks to fit", func(c *context) { item(c, 80, 20); item(c, 80, 20) }, []float32{0, 50}, []float32{50, 50}, 0},
		{"shrinks to the minimums, then scrolls", func(c *context) {
			for range 3 {
				item(c, 80, 40)
			}
		}, []float32{0, 40, 80}, []float32{40, 40, 40}, 20},
		{"one at its minimum, the others take the rest", func(c *context) { item(c, 80, 60); item(c, 80, 10) }, []float32{0, 60}, []float32{60, 40}, 0},
		{"Shrink(0) keeps its size", func(c *context) { item(c, 80, 0).Shrink(0); item(c, 80, 40) }, []float32{0, 80}, []float32{80, 40}, 20},
		{"the content is the automatic minimum", func(c *context) {
			for range 2 {
				coreBox(c).Basis(80).Children(func() { coreBox(c).Width(70) })
			}
		}, []float32{0, 70}, []float32{70, 70}, 40},
		{"grows into the room", func(c *context) { item(c, 30, 0); coreBox(c).Grow(1).MinWidth(0) }, []float32{0, 30}, []float32{30, 70}, 0},
		{"a growing child past the view", func(c *context) { item(c, 130, 0).Shrink(0); coreBox(c).Grow(1).MinWidth(0) }, []float32{0, 130}, []float32{130, 0}, 30},
		{"fits", func(c *context) { item(c, 30, 0); item(c, 40, 0) }, []float32{0, 30}, []float32{30, 40}, 0},
	})
}

func TestScrollColumnFlex(t *testing.T) {
	item := func(c *context, h, minH float32) *node { return coreBox(c).Height(h).MinHeight(minH) }
	runFlexScroll(t, false, []flexScrollCase{
		{"shrinks to fit", func(c *context) { item(c, 80, 20); item(c, 80, 20) }, []float32{0, 50}, []float32{50, 50}, 0},
		{"shrinks to the minimums, then scrolls", func(c *context) {
			for range 3 {
				item(c, 80, 40)
			}
		}, []float32{0, 40, 80}, []float32{40, 40, 40}, 20},
		{"the content of a growing child is its minimum", func(c *context) {
			for range 2 {
				coreColumn(c).Grow(1).Children(func() { coreBox(c).Height(70).Shrink(0) })
			}
		}, []float32{0, 70}, []float32{70, 70}, 40},
		{"grows into the room", func(c *context) { item(c, 30, 0); coreBox(c).Grow(1) }, []float32{0, 30}, []float32{30, 70}, 0},
	})
}

// Right to left, the first child of a row ends at the right of the view, and those past it go on to the left, where it scrolls.
func TestScrollRowFlexRightToLeft(t *testing.T) {
	for _, tc := range []struct {
		name   string
		w, min float32
		pos    [2]float32
		scroll float32
	}{
		{"room", 30, 0, [2]float32{70, 40}, 0},
		{"shrinks to fit", 80, 20, [2]float32{50, 0}, 0},
		{"scrolls", 80, 70, [2]float32{30, -40}, 40},
	} {
		var s ScrollState
		var a, b *node
		tt := coreNewTester(func(c *context) {
			coreScrollHorizontal(c).Direction(RightToLeft).Size(100, 100).TrackScroll(&s).Children(func() {
				a = coreBox(c).Width(tc.w).MinWidth(tc.min)
				b = coreBox(c).Width(tc.w).MinWidth(tc.min)
			})
		}, 100, 100)
		tt.Frame()
		if a.x != tc.pos[0] || b.x != tc.pos[1] || s.MaxX != tc.scroll {
			t.Errorf("%s: the children at %v and %v, scrolling by %v, want %v, %v", tc.name, a.x, b.x, s.MaxX, tc.pos, tc.scroll)
		}
	}
}
