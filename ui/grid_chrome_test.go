package ui

import "testing"

// A grid that scrolls, sideways, down or both ways, is laid out in its view, as the items of a flex container that scrolls are (scrollsMain):
// its Fr and FitContent tracks share the room it shows, and what is past them scrolls. The cases are Chrome 159's, grids 100×100 (120×120
// with 10 of padding, whose content box is 100×100) in a 300×300 parent. Chrome's minmax(0, 1fr) is Fr, its 1fr, minmax(auto, 1fr), is
// Fr().MinContent(), and its auto is FitContent. Each case gives where each item is from the grid's box and its size, and how far the grid
// scrolls sideways and down.
func TestScrollGridInView(t *testing.T) {
	type want struct {
		items  [][4]float32 // x, y, width and height
		scroll [2]float64   // MaxX and MaxY
	}
	box := func(c *context, w, h float32) {
		e := coreBox(c)
		if w > 0 {
			e.Width(w)
		}
		if h > 0 {
			e.Height(h)
		}
	}
	boxes := func(w, h float32, n int) func(c *context) {
		return func(c *context) {
			for range n {
				box(c, w, h)
			}
		}
	}
	none := func(e *node) {}
	sideways := func(e *node) { e.flags |= flagScrollX }
	down := func(e *node) { e.flags |= flagScrollY }
	both := func(e *node) { e.flags |= flagScrollX | flagScrollY }
	for _, tc := range []struct {
		name   string
		scroll func(e *node)
		style  func(e *node)
		build  func(c *context)
		want   want
	}{
		{"three fixed columns", sideways, func(e *node) { e.ColumnTracks(Fixed(50), Fixed(50), Fixed(50)).Gap(4) }, boxes(0, 0, 3),
			want{[][4]float32{{0, 0, 50, 100}, {54, 0, 50, 100}, {108, 0, 50, 100}}, [2]float64{58, 0}}},
		{"fixed columns, a wide item in the first", sideways, func(e *node) { e.ColumnTracks(Fixed(50), Fixed(50)) }, func(c *context) {
			box(c, 80, 10)
			box(c, 0, 10)
		}, want{[][4]float32{{0, 0, 80, 10}, {50, 0, 50, 10}}, [2]float64{0, 0}}},
		{"Fr columns, a wide item in the second", sideways, func(e *node) { e.ColumnTracks(Fr(1), Fr(1)) }, func(c *context) {
			box(c, 0, 10)
			box(c, 80, 10)
		}, want{[][4]float32{{0, 0, 50, 10}, {50, 0, 80, 10}}, [2]float64{30, 0}}},
		{"MinContent Fr columns, a wide item in the second", sideways, func(e *node) { e.ColumnTracks(Fr(1).MinContent(), Fr(1).MinContent()) }, func(c *context) {
			box(c, 0, 10)
			box(c, 80, 10)
		}, want{[][4]float32{{0, 0, 20, 10}, {20, 0, 80, 10}}, [2]float64{0, 0}}},
		{"Fr columns, tall items", sideways, func(e *node) { e.ColumnTracks(Fr(1), Fr(1)) }, boxes(0, 30, 2),
			want{[][4]float32{{0, 0, 50, 30}, {50, 0, 50, 30}}, [2]float64{0, 0}}},
		{"two FitContent columns wider than the view", sideways, func(e *node) { e.ColumnTracks(FitContent(), FitContent()) }, boxes(70, 10, 2),
			want{[][4]float32{{0, 0, 70, 10}, {70, 0, 70, 10}}, [2]float64{40, 0}}},
		{"a FitContent column wider than the view", sideways, func(e *node) { e.ColumnTracks(FitContent()) }, func(c *context) {
			box(c, 150, 10)
			box(c, 0, 10)
		}, want{[][4]float32{{0, 0, 150, 10}, {0, 50, 150, 10}}, [2]float64{50, 0}}},
		{"AutoFill columns in the view", sideways, func(e *node) { e.ColumnTracks(Fr(1).Min(40).AutoFill()) }, boxes(0, 10, 5),
			want{[][4]float32{{0, 0, 50, 10}, {50, 0, 50, 10}, {0, 33.3333, 50, 10}, {50, 33.3333, 50, 10}, {0, 66.6667, 50, 10}}, [2]float64{0, 0}}},
		{"Fr columns, padded", sideways, func(e *node) { e.ColumnTracks(Fr(1), Fr(1)).Padding(10) }, boxes(0, 10, 2),
			want{[][4]float32{{10, 10, 50, 10}, {60, 10, 50, 10}}, [2]float64{0, 0}}},
		{"three fixed columns, right to left", sideways, func(e *node) { e.Direction(RightToLeft).ColumnTracks(Fixed(50), Fixed(50), Fixed(50)).Gap(4) }, boxes(0, 0, 3),
			want{[][4]float32{{50, 0, 50, 100}, {-4, 0, 50, 100}, {-58, 0, 50, 100}}, [2]float64{58, 0}}},
		{"Fr columns, a wide item in the second, right to left", sideways, func(e *node) { e.Direction(RightToLeft).ColumnTracks(Fr(1), Fr(1)) }, func(c *context) {
			box(c, 0, 10)
			box(c, 80, 10)
		}, want{[][4]float32{{50, 0, 50, 10}, {-30, 0, 80, 10}}, [2]float64{30, 0}}},
		{"Fr columns, tall items, right to left", sideways, func(e *node) { e.Direction(RightToLeft).ColumnTracks(Fr(1), Fr(1)) }, boxes(0, 30, 2),
			want{[][4]float32{{50, 0, 50, 30}, {0, 0, 50, 30}}, [2]float64{0, 0}}},
		{"a fixed column narrower than the view, right to left", sideways, func(e *node) { e.Direction(RightToLeft).ColumnTracks(Fixed(50)) }, boxes(0, 0, 1),
			want{[][4]float32{{50, 0, 50, 100}}, [2]float64{0, 0}}},

		{"two Fr rows", down, func(e *node) { e.RowTracks(Fr(1), Fr(1)) }, boxes(0, 30, 2),
			want{[][4]float32{{0, 0, 100, 30}, {0, 50, 100, 30}}, [2]float64{0, 0}}},
		{"MinContent Fr rows, a tall item in the first", down, func(e *node) { e.RowTracks(Fr(1).MinContent(), Fr(1).MinContent()) }, func(c *context) {
			box(c, 0, 80)
			box(c, 0, 10)
		}, want{[][4]float32{{0, 0, 100, 80}, {0, 80, 100, 10}}, [2]float64{0, 0}}},
		{"Fr rows, a tall item in the first", down, func(e *node) { e.RowTracks(Fr(1), Fr(1)) }, func(c *context) {
			box(c, 0, 80)
			box(c, 0, 10)
		}, want{[][4]float32{{0, 0, 100, 80}, {0, 50, 100, 10}}, [2]float64{0, 0}}},
		{"four FitContent rows", down, func(e *node) { e.RowTracks(FitContent(), FitContent(), FitContent(), FitContent()) }, boxes(0, 30, 4),
			want{[][4]float32{{0, 0, 100, 30}, {0, 30, 100, 30}, {0, 60, 100, 30}, {0, 90, 100, 30}}, [2]float64{0, 20}}},
		{"four rows it adds", down, none, boxes(0, 30, 4),
			want{[][4]float32{{0, 0, 100, 30}, {0, 30, 100, 30}, {0, 60, 100, 30}, {0, 90, 100, 30}}, [2]float64{0, 20}}},
		{"three fixed rows", down, func(e *node) { e.RowTracks(Fixed(40), Fixed(40), Fixed(40)).Gap(4) }, boxes(0, 0, 3),
			want{[][4]float32{{0, 0, 100, 40}, {0, 44, 100, 40}, {0, 88, 100, 40}}, [2]float64{0, 28}}},
		{"three fixed rows, padded", down, func(e *node) { e.RowTracks(Fixed(40), Fixed(40), Fixed(40)).Gap(4).Padding(10) }, boxes(0, 0, 3),
			want{[][4]float32{{10, 10, 100, 40}, {10, 54, 100, 40}, {10, 98, 100, 40}}, [2]float64{0, 28}}},

		{"a fixed and an Fr column, rows it adds", both, func(e *node) { e.ColumnTracks(Fixed(60), Fr(1)) }, boxes(0, 30, 8),
			want{[][4]float32{{0, 0, 60, 30}, {60, 0, 40, 30}, {0, 30, 60, 30}, {60, 30, 40, 30}, {0, 60, 60, 30}, {60, 60, 40, 30}, {0, 90, 60, 30}, {60, 90, 40, 30}}, [2]float64{0, 20}}},
		{"Fr columns and Fr rows", both, func(e *node) { e.ColumnTracks(Fr(1), Fr(1)).RowTracks(Fr(1), Fr(1)) }, boxes(0, 0, 4),
			want{[][4]float32{{0, 0, 50, 50}, {50, 0, 50, 50}, {0, 50, 50, 50}, {50, 50, 50, 50}}, [2]float64{0, 0}}},
		{"fixed columns wider than the view, Fr rows", both, func(e *node) { e.ColumnTracks(Fixed(150), Fixed(50)).RowTracks(Fr(1), Fr(1)) }, boxes(0, 10, 4),
			want{[][4]float32{{0, 0, 150, 10}, {150, 0, 50, 10}, {0, 50, 150, 10}, {150, 50, 50, 10}}, [2]float64{100, 0}}},
	} {
		var s ScrollState
		var items []*node
		tt := coreNewTester(func(c *context) {
			items = items[:0]
			coreRow(c).Size(300, 300).AlignItems(Start).Children(func() {
				// The content box is 100×100, beside the padding.
				e := coreBox(c).TrackScroll(&s)
				tc.scroll(e)
				e.Grid()
				if tc.style != nil {
					tc.style(e)
				}
				e.Size(100+e.padX(), 100+e.padY())
				e.Children(func() {
					tc.build(c)
					for ch := e.first; ch != nil; ch = ch.next {
						items = append(items, ch)
					}
				})
			})
		}, 400, 400)
		tt.Frame()
		if len(items) != len(tc.want.items) {
			t.Fatalf("%s: %d items, want %d", tc.name, len(items), len(tc.want.items))
		}
		for i, e := range items {
			if got := [4]float32{e.x, e.y, e.w, e.h}; !nearChrome(got[0], tc.want.items[i][0]) || !nearChrome(got[1], tc.want.items[i][1]) ||
				!nearChrome(got[2], tc.want.items[i][2]) || !nearChrome(got[3], tc.want.items[i][3]) {
				t.Errorf("%s: item %d is %v, want %v", tc.name, i, got, tc.want.items[i])
			}
		}
		if !nearChrome(float32(s.MaxX), float32(tc.want.scroll[0])) || !nearChrome(float32(s.MaxY), float32(tc.want.scroll[1])) {
			t.Errorf("%s: it scrolls by %v×%v, want %v×%v", tc.name, s.MaxX, s.MaxY, tc.want.scroll[0], tc.want.scroll[1])
		}
	}
}

// Text in a grid that scrolls sideways wraps in its columns, which share the view of the grid, as in Chrome 159, where it wraps in 50 wide
// columns. The texts are at 20 with lines of 24.
func TestScrollGridText(t *testing.T) {
	for _, tc := range []struct {
		name   string
		tracks []Track
	}{
		{"Fr columns", []Track{Fr(1), Fr(1)}},
		{"FitContent columns", []Track{FitContent(), FitContent()}},
	} {
		var items []*node
		tt := coreNewTester(func(c *context) {
			coreRow(c).Size(300, 300).AlignItems(Start).Children(func() {
				items = items[:0]
				e := coreBox(c).Size(100, 100).FontSize(20).FixedLineHeight(24)
				e.flags |= flagScrollX
				e.Grid().ColumnTracks(tc.tracks...)
				e.Children(func() {
					for range 2 {
						items = append(items, coreText(c, "mm mm mm mm"))
					}
				})
			})
		}, 400, 400)
		tt.Frame()
		for i, e := range items {
			if !nearChrome(e.w, 50) || !nearChrome(e.h, 100) {
				t.Errorf("%s: text %d is %v×%v, want 50×100", tc.name, i, e.w, e.h)
			}
			if e.tl == nil || len(e.tl.Lines) < 2 {
				t.Errorf("%s: text %d has %d lines in %v, want it to wrap", tc.name, i, len(e.tl.Lines), e.w)
			}
		}
	}
}
