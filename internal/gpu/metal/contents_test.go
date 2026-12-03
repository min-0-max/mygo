//go:build darwin

package metal

import (
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/platform"
)

// TestFramesSetTheirSurfaceAsTheLayerContents checks that a frame shows by
// setting the IOSurface it drew into as the contents of the layer, in the
// transaction open when it draws, and that the layer is no CAMetalLayer
// presenting with the transaction: such a layer has each commit of the
// application wait for the render server, which can stall for tens of
// milliseconds. A frame after it draws into another surface, as the one
// shown may still be read.
func TestFramesSetTheirSurfaceAsTheLayerContents(t *testing.T) {
	r := layerRenderer(t)
	if respondsTo(r.layer, "presentsWithTransaction") {
		t.Fatal("the layer is a CAMetalLayer, whose frames presented with the transaction make each commit wait for the render server")
	}
	tx := class("CATransaction")
	pool(func() { sendMain(tx, "begin") })
	var n noticed
	render(t, r, squareAt(0), &n) // changes the layer
	var first, inside id
	pool(func() {
		inside = sendMain(r.layer, "contents")
		sendMain(tx, "commit")
		first = sendMain(r.layer, "contents")
	})
	n.want(t, "a frame changing the layer", platform.Presented)
	if f := r.FrameFacts(); f.Outcome != gpu.FrameTransaction {
		t.Errorf("the frame changing the layer: %+v, want it shown with the transaction", f)
	}
	if inside == 0 || inside != first || !isSurface(first) {
		t.Fatalf("the layer's contents in the transaction %#x, after it %#x: want the frame's IOSurface in both", inside, first)
	}
	render(t, r, squareAt(1), nil)
	var second id
	pool(func() { second = sendMain(r.layer, "contents") })
	if second == 0 || second == first || !isSurface(second) {
		t.Fatalf("the next frame's contents %#x after %#x: want another IOSurface", second, first)
	}
}

// isSurface reports whether o is an IOSurface.
func isSurface(o id) bool {
	c := class("IOSurface")
	return c != 0 && send(o, "isKindOfClass:", c)&0xff != 0
}

// TestTheFrameLayerTurnsOffTheActionOfItsContents checks that the layer of
// the frames shows each frame at once. The layer is no backing layer of a
// view, so in a window Core Animation gives a change of its contents the
// implicit action of the property, a crossfade of a quarter of a second
// that shows the frame before through the next one, unless the layer's
// actions name the contents with no action.
func TestTheFrameLayerTurnsOffTheActionOfItsContents(t *testing.T) {
	r := layerRenderer(t)
	var action, null id
	pool(func() {
		actions := sendMain(r.layer, "actions")
		if actions != 0 {
			action = sendMain(actions, "objectForKey:", nsString("contents"))
		}
		null = sendMain(class("NSNull"), "null")
	})
	if action == 0 || action != null {
		t.Fatalf("the actions of the frame layer give the contents %#x, want NSNull, which turns the crossfade of a change off", action)
	}
}
