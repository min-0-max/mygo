package markdown

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestViewScrollsSideways checks that a long line of code and a wide table
// keep their width in a narrow view, also one scrolling both ways, and
// scroll sideways to their ends.
func TestViewScrollsSideways(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", 60))
	cells := strings.Repeat("| a cell of some width ", 12) + "|\n"
	for _, tc := range []struct{ name, source, text string }{
		{"code", "```\n" + long + "\n```\n", long},
		{"table", cells + strings.Repeat("|---", 12) + "|\n" + strings.Repeat("| cell ", 11) + "| last |\n", "last"},
	} {
		for _, both := range []bool{false, true} {
			tt := ui.NewTester(func(c *ui.Context) {
				c.DisableAnimations()
				outer := ui.Scroll
				if both {
					outer = ui.ScrollBoth
				}
				outer(c).Fill().Children(func() { View(c, tc.source, nil) })
			}, 300, 200)
			// Find gives the part in view: cut at its right, or none.
			before, ok := tt.Find(tc.text)
			if ok && before.X+before.W < 299 {
				t.Fatalf("%s: it ends at %v, in view, unscrolled", tc.name, before.X+before.W)
			}
			tt.Scroll(60, 30, 10000, 0)
			tt.Frame()
			after, ok := tt.Find(tc.text)
			if end := after.X + after.W; !ok || end >= 299 || end < 200 {
				t.Errorf("%s, both ways %v: scrolled to the end it ends at %v, want it in view", tc.name, both, end)
			}
		}
	}
}
