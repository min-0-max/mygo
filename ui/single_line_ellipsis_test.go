package ui

import (
	"image/color"
	"math"
	"testing"
)

// TestSingleLineEllipsisClipsTheFirstGrapheme checks the text-overflow
// fallback when the first grapheme and ellipsis cannot both fit, then the
// ellipsis and ordinary untruncated single-line cases.
func TestSingleLineEllipsisClipsTheFirstGrapheme(t *testing.T) {
	const size = 32
	ink := RGB(255, 0, 0)
	var narrow, middle, clipped, whole *node
	var narrowWidth, middleWidth, firstWidth, markWidth float32
	tt := coreNewTester(func(c *context) {
		firstWidth, _ = c.MeasureText(0, Span{Text: "W", Size: size})
		markWidth, _ = c.MeasureText(0, Span{Text: "…", Size: size})
		narrowWidth = min(firstWidth/4, markWidth/2)
		middleWidth = (firstWidth + markWidth) / 2
		coreColumn(c).Fill().AlignItems(Start).Gap(2).Children(func() {
			narrow = coreText(c, "WXYZ").FontSize(size).TextColor(ink).SingleLine().Width(narrowWidth).Height(42).Label("narrow")
			middle = coreText(c, "WXYZ").FontSize(size).TextColor(ink).SingleLine().Width(middleWidth).Height(42).Label("middle")
			clipped = coreText(c, "WXYZ").FontSize(size).TextColor(Transparent).SingleLine().Width(firstWidth + markWidth + 2).Height(42).Label("clipped")
			whole = coreText(c, "WXYZ").FontSize(size).TextColor(Transparent).SingleLine().Width(firstWidth*4 + 4).Height(42).Label("whole")
		})
	}, 240, 190)

	if narrowWidth <= 0 || markWidth <= 0 || firstWidth <= markWidth || middleWidth <= markWidth || middleWidth >= firstWidth {
		t.Fatalf("measured first grapheme %v, ellipsis %v, narrow %v and intermediate %v widths", firstWidth, markWidth, narrowWidth, middleWidth)
	}
	first := narrow.tl.Lines[0]
	if !narrow.tl.Truncated || first.End != 1 || len(first.Glyphs) != 1 || first.Glyphs[0].Runes != 1 {
		t.Errorf("at width %v, the first grapheme is %+v in %+v", narrowWidth, first.Glyphs, first)
	}

	middleLine := middle.tl.Lines[0]
	if !middle.tl.Truncated || middleLine.End != 1 || len(middleLine.Glyphs) != 1 || middleLine.Glyphs[0].Runes != 1 {
		t.Errorf("with room for the ellipsis alone but not both, the line is %+v", middleLine)
	}

	cut := clipped.tl.Lines[0]
	if !clipped.tl.Truncated || cut.End == 0 || len(cut.Glyphs) < 2 || cut.Glyphs[len(cut.Glyphs)-1].Runes != 0 {
		t.Errorf("with room for text and the ellipsis, the line is %+v", cut)
	}

	plain := whole.tl.Lines[0]
	if whole.tl.Truncated || plain.End != 4 || len(plain.Glyphs) != 4 {
		t.Errorf("with room for all text, the line is %+v", plain)
	}

	img := tt.Image()
	if want := int(tt.h.w * tt.h.scale); img.Bounds().Dx() != want {
		t.Fatalf("tester image is %d pixels wide at scale %v, want %d", img.Bounds().Dx(), tt.h.scale, want)
	}
	scale := float64(tt.h.scale)
	isInk := func(c color.RGBA) bool { return int(c.R) > int(c.G)+20 && int(c.R) > int(c.B)+20 }
	clippedInk := func(e *node) (inside, outside int) {
		left := int(math.Floor(float64(e.x) * scale))
		right := int(math.Ceil(float64(e.x+e.w) * scale))
		top := int(math.Floor(float64(e.y) * scale))
		bottom := int(math.Ceil(float64(e.y+e.h) * scale))
		for y := top; y < bottom; y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				if isInk(img.RGBAAt(x, y)) {
					if x >= left && x < right {
						inside++
					} else {
						outside++
					}
				}
			}
		}
		return inside, outside
	}
	for _, e := range []*node{narrow, middle} {
		inside, outside := clippedInk(e)
		if inside == 0 {
			t.Errorf("the first grapheme at width %v paints no ink inside its box", e.w)
		}
		if outside != 0 {
			t.Errorf("the first grapheme at width %v paints %d ink pixels past its box at image scale %v", e.w, outside, scale)
		}
	}
}
