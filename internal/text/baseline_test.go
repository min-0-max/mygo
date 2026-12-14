package text

import "testing"

// The baselines of WKWebView for system-ui, whose ascent and descent are
// 0.9668 and 0.2109 of the size, for a line whose top is a whole pixel.
func TestTheBaselineOfALineIsThatOfAPage(t *testing.T) {
	for _, c := range []struct{ size, height, want float32 }{
		{9, 10, 8},
		{10, 12.5, 10},
		{10.5, 14, 11},
		{11, 15, 12},
		{11.5, 17.25, 13},
		{12, 18, 13},
		{12.5, 20.5, 14},
		{13.5, 14, 12},
		{14, 15, 13},
		{15, 17.5, 14},
		{16, 19, 15},
		{17, 21, 16},
		{18, 23.25, 18},
		{20, 26, 20},
	} {
		if got := baselineIn(c.height, c.size*0.9667969, c.size*0.2109375); got != c.want {
			t.Errorf("size %g, height %g: baseline %g, want %g", c.size, c.height, got, c.want)
		}
	}
	if got := baselineIn(19.999998, 13, 3); got != 15 {
		t.Errorf("a height of 20 with a float error: baseline %g, want 15", got)
	}
}

// A line of a set height and a line of the height of its font follow the
// same rule.
func TestTheLinesOfALayoutFollowTheBaselineOfAPage(t *testing.T) {
	s := newSystem()
	for _, height := range []float32{0, 1.5} {
		line := s.Layout(Params{Text: "H", Style: Style{Size: 13, LineHeight: height}}).Lines[0]
		if want := baselineIn(line.Height, line.Ascent, line.Descent); line.Baseline != want {
			t.Errorf("line height %g: baseline %g, want %g", height, line.Baseline, want)
		}
	}
}

// A field of 18 with a text of 12 has its baseline at 13.5 in WKWebView, and
// one of 20 with a text of 13 at 15.
func TestTheBaselineOfAFieldIsThatOfAPage(t *testing.T) {
	for _, c := range []struct{ ascent, descent, height, want float32 }{{11.6, 2.53, 18, 13.5}, {12.57, 2.74, 20, 15}} {
		line := Line{Ascent: c.ascent, Descent: c.descent, Height: c.height}
		if got := baselineIn(c.height, c.ascent, c.descent) + line.FieldShift(); got != c.want {
			t.Errorf("height %g: baseline %g, want %g", c.height, got, c.want)
		}
	}
}
