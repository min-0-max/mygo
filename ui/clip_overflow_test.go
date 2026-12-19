package ui

import (
	"image/color"
	"testing"
)

// TestClipOverflowRestoresTheClip checks that the clip a single-line text
// whose first grapheme is wider than its box pushes around its glyphs comes
// back to the box it had once the text is painted: what paints after the
// text in its container — a card, the rule at the card's head and the
// divider between them — paints, not culled by the text's box.
func TestClipOverflowRestoresTheClip(t *testing.T) {
	const size = 32
	paper, ink := RGB(255, 255, 255), RGB(0, 0, 0)
	line, headRule, cardColor := RGB(255, 0, 0), RGB(0, 160, 0), RGB(0, 0, 255)
	var row, label, rule, card *node
	var labelWidth, firstWidth, markWidth float32
	tt := coreNewTester(func(c *context) {
		firstWidth, _ = c.MeasureText(0, Span{Text: "W", Size: size})
		markWidth, _ = c.MeasureText(0, Span{Text: "…", Size: size})
		labelWidth = min(firstWidth/4, markWidth/2)
		coreColumn(c).Fill().Background(paper).Gap(1).Dividers(1, line).Children(func() {
			row = coreRow(c).Height(42).Children(func() {
				label = coreText(c, "WXYZ").FontSize(size).TextColor(ink).SingleLine().Width(labelWidth).Height(20).Label("label")
			})
			card = coreColumn(c).Height(60).Background(cardColor).Children(func() {
				rule = coreColumn(c).Height(1).Background(headRule)
			})
		})
	}, 240, 190)

	if label.tl == nil {
		t.Fatal("the label has no layout")
	}
	if !label.tl.Truncated || label.tl.Width <= label.tl.Params.Width {
		t.Fatalf("the label is not a clipped overflow: truncated %v, its line %v wide in %v", label.tl.Truncated, label.tl.Width, label.tl.Params.Width)
	}
	// The label sits in the middle of its row, so the planes after it lie
	// beyond its box by more than the margin that still lets an element by
	// the clip's edge paint: with the clip left on the label, none shows.
	dividerY := (row.y + row.h + card.y) / 2
	if beyond := label.y + label.h + card.ringMargin(); beyond >= dividerY || beyond >= card.y {
		t.Fatalf("the label ends at %v, the divider is at %v and the card starts at %v: the planes would show with the clip left on the label", label.y+label.h, dividerY, card.y)
	}

	img := tt.Image()
	scale := float64(tt.h.scale)
	opaque := func(c Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }
	pixel := func(name string, x, y float32, want color.RGBA) {
		t.Helper()
		if got := img.RGBAAt(int(float64(x)*scale), int(float64(y)*scale)); got != want {
			t.Errorf("the %s at (%v, %v) is %v, want %v: it is not painted after the clipped text", name, x, y, got, want)
		}
	}
	mid := card.x + card.w/2
	pixel("card background", mid, card.y+card.h/2, opaque(cardColor))
	pixel("rule at the card's head", mid, rule.y+rule.h/2, opaque(headRule))
	pixel("divider between the row and the card", mid, dividerY, opaque(line))
}
