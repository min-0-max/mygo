package ui

import "testing"

// The places at which WKWebView draws a svg element whose box is at them.
func TestAnIconStandsAtWholeUnitsAsOnAPage(t *testing.T) {
	for _, c := range []struct{ at, want float32 }{{12, 12}, {12.375, 12}, {12.5, 13}, {12.875, 13}, {-0.5, 0}} {
		if got := iconBox(Rect{c.at, c.at, 16, 16}); got != (Rect{c.want, c.want, 16, 16}) {
			t.Errorf("an icon at %g is drawn at %v, want %g", c.at, got, c.want)
		}
	}
}
