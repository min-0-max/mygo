package ui

import "testing"

// A reversed container starts at its end: it shows its first child before it is scrolled, its offset counts from there, and the wheel, the
// keys, its scroll bar, ScrollIntoView and its snapping move its content the way they say.
func TestScrollReversed(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		name := "column"
		if horizontal {
			name = "row"
		}
		t.Run(name, func(t *testing.T) {
			var s ScrollState
			items := make([]*node, 4)
			reveal, snap := -1, SnapNone
			tt := coreNewTester(func(c *context) {
				e := coreScroll(c)
				if horizontal {
					e = coreScrollHorizontal(c)
				}
				e.Size(100, 100).Reverse().TrackScroll(&s).ScrollSnap(snap).Children(func() {
					for i := range items {
						items[i] = coreBox(c).Size(100, 100).Shrink(0)
						if snap != SnapNone {
							items[i].SnapAlign(Start)
						}
						if i == reveal {
							items[i].ScrollIntoView()
						}
					}
				})
			}, 100, 100)
			want := func(what string, offset float32) {
				t.Helper()
				got, most, at := s.Y, s.MaxY, items[0].y
				if horizontal {
					got, most, at = s.X, s.MaxX, items[0].x
				}
				if got != offset || most != 300 || at != offset {
					t.Fatalf("%s: the offset is %v of %v and the first child at %v, want both at %v of 300", what, got, most, at, offset)
				}
			}
			scroll := func(d float32) {
				if horizontal {
					tt.Scroll(50, 50, d, 0)
				} else {
					tt.Scroll(50, 50, 0, d)
				}
			}
			want("at rest", 0)
			scroll(-40)
			want("scrolled up", 40)
			scroll(30)
			want("scrolled down", 10)
			scroll(30)
			want("scrolled past the start", 0)

			// Its thumb is at the end of its track, and moves back with a drag.
			bar := func() Rect {
				for _, st := range tt.rt.states {
					if st.fromRight || st.fromBottom {
						d := scrollDrag{st: st, contentW: st.contentW, contentH: st.contentH}
						if g := d.bars(6); horizontal {
							return Rect{Y: g.h.X, H: g.h.W}
						} else {
							return g.v
						}
					}
				}
				t.Fatal("no container starts at its end")
				return Rect{}
			}
			if b := bar(); b.Y+b.H < 95 {
				t.Errorf("at rest the thumb is %v long at %v, want it at the end of the track", b.H, b.Y)
			}
			tt.Move(50, 50)
			from, to := [2]float32{96, 85}, [2]float32{96, 5}
			if horizontal {
				from, to = [2]float32{85, 96}, [2]float32{5, 96}
			}
			tt.Press(from[0], from[1])
			tt.Move(to[0], to[1])
			tt.Release(to[0], to[1])
			want("its thumb dragged back", 300)
			if b := bar(); b.Y > 5 {
				t.Errorf("at the end the thumb is at %v, want it at the start of the track", b.Y)
			}
			// A press on its track goes a page back.
			tt.Press(from[0], from[1])
			tt.Release(from[0], from[1])
			want("a press on its track", 210)

			reveal = 2
			tt.Frame()
			reveal = -1
			tt.Frame()
			want("the third child shown", 200)
			s.X, s.Y = 0, 0
			tt.Frame()
			want("the app back at the start", 0)

			snap = SnapMandatory
			s.X, s.Y = 0, 160
			if horizontal {
				s.X, s.Y = 160, 0
			}
			tt.Frame()
			want("snapped", 200)
		})
	}
}
