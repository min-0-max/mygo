package ui

import (
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TestSingleLineEllipsisClipsTheFirstGrapheme checks the text-overflow
// fallback when the ellipsis cannot fit, then the ellipsis and ordinary
// untruncated single-line cases.
func TestSingleLineEllipsisClipsTheFirstGrapheme(t *testing.T) {
	const size = 32
	ink := RGB(255, 0, 0)
	var narrow, markOnly, clipped, whole *node
	var narrowWidth, markWidth float32
	tt := coreNewTester(func(c *context) {
		firstWidth, _ := c.MeasureText(0, Span{Text: "W", Size: size})
		markWidth, _ = c.MeasureText(0, Span{Text: "…", Size: size})
		narrowWidth = firstWidth / 4
		coreColumn(c).Fill().AlignItems(Start).Gap(2).Children(func() {
			narrow = coreText(c, "WXYZ").FontSize(size).TextColor(ink).SingleLine().Width(narrowWidth).Height(42).Label("narrow")
			markOnly = coreText(c, "WXYZ").FontSize(size).TextColor(Transparent).SingleLine().Width(markWidth + 1).Height(42).Label("mark")
			clipped = coreText(c, "WXYZ").FontSize(size).TextColor(Transparent).SingleLine().Width(firstWidth + markWidth + 2).Height(42).Label("clipped")
			whole = coreText(c, "WXYZ").FontSize(size).TextColor(Transparent).SingleLine().Width(firstWidth*4 + 4).Height(42).Label("whole")
		})
	}, 240, 190)

	if narrowWidth <= 0 || markWidth <= 0 {
		t.Fatalf("measured narrow width %v and ellipsis width %v", narrowWidth, markWidth)
	}
	first := narrow.tl.Lines[0]
	if !narrow.tl.Truncated || first.End != 1 || len(first.Glyphs) != 1 || first.Glyphs[0].Runes != 1 {
		t.Errorf("at width %v, the first grapheme is %+v in %+v", narrowWidth, first.Glyphs, first)
	}

	mark := markOnly.tl.Lines[0]
	if !markOnly.tl.Truncated || len(mark.Glyphs) != 1 || mark.Glyphs[0].Runes != 0 {
		t.Errorf("with room for the ellipsis only, the line is %+v", mark)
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
	inside, outside := 0, 0
	left, right := int(narrow.x), int(math.Ceil(float64(narrow.x+narrow.w)))
	top, bottom := int(narrow.y), int(narrow.y+narrow.h)
	isInk := func(c color.RGBA) bool { return c.R > c.G+20 && c.R > c.B+20 }
	for y := top; y < bottom; y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if isInk(img.RGBAAt(x, y)) {
				if x >= left && x < right {
					inside++
				} else if x >= right {
					outside++
				}
			}
		}
	}
	if inside == 0 {
		t.Error("the clipped first grapheme paints no ink inside its box")
	}
	if outside != 0 {
		var clips []scene.Rect
		for _, op := range tt.h.last.Ops {
			if op.Kind == scene.OpPushClip {
				clips = append(clips, op.Rect)
			}
		}
		t.Errorf("the clipped first grapheme paints %d ink pixels past box %+v; layout width %v, params width %v, truncated %v, clips %+v",
			outside, Rect{X: narrow.x, Y: narrow.y, W: narrow.w, H: narrow.h}, narrow.tl.Width, narrow.tl.Params.Width, narrow.tl.Truncated, clips)
	}
}
