//go:build darwin

package metal

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
)

// cbScheduled is the state of a scheduled command buffer
// (MTLCommandBufferStatus).
const cbScheduled = 3

// layerRenderer returns a renderer drawing into a layer of its own.
func layerRenderer(t *testing.T) *Renderer {
	t.Helper()
	if err := load(); err != nil {
		t.Skip("no Metal:", err)
	}
	var layer id
	pool(func() { layer = sendMain(class("CALayer"), "new") })
	if layer == 0 {
		t.Skip("no Core Animation")
	}
	t.Cleanup(func() { pool(func() { release(&layer) }) })
	r, err := New(uintptr(layer))
	if err != nil {
		unavailable(t, err)
	}
	t.Cleanup(r.Release)
	return r
}

// squareAt returns a scene of 64×32 pixels with a square at x.
func squareAt(x int) *scene.Scene {
	s := &scene.Scene{}
	s.Reset(64, 32, scene.Color{A: 255})
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: float32(x), W: 8, H: 8}, Color: scene.Color{R: 255, A: 255}})
	return s
}

// noticed records what came of the frames it was given to, the errors
// that came with it, and how many times the frames handed the notice on
// to the next (again).
type noticed struct {
	got    []platform.Presentation
	errs   []error
	agains int
}

func (n *noticed) add(p platform.Presentation, err error) {
	n.got, n.errs = append(n.got, p), append(n.errs, err)
}

func (n *noticed) again() { n.agains++ }

func (n *noticed) want(t *testing.T, what string, want ...platform.Presentation) {
	t.Helper()
	if !slices.Equal(n.got, want) {
		t.Fatalf("%s: noticed %v, want %v", what, n.got, want)
	}
}

// render draws s with notice n, which nil leaves out.
func render(t *testing.T, r *Renderer, s *scene.Scene, n *noticed) {
	t.Helper()
	var err error
	if n == nil {
		err = r.Render(s)
	} else {
		err = r.RenderNotice(s, n.add, n.again)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// TestAfterPresentRunsAfterThePresent checks that the notice of a frame
// that does not change the layer runs once, after its command buffer was
// scheduled and its surface set as the layer's contents.
func TestAfterPresentRunsAfterThePresent(t *testing.T) {
	r := layerRenderer(t)
	if err := r.Render(squareAt(0)); err != nil { // changes the layer
		t.Fatal(err)
	}
	var n noticed
	var status uintptr
	var contents id
	err := r.RenderNotice(squareAt(1), func(p platform.Presentation, err error) {
		n.add(p, err)
		status = send(r.inflight[r.inUse], "status")
		contents = sendMain(r.layer, "contents")
	}, n.again)
	if err != nil {
		t.Fatal(err)
	}
	if f := r.FrameFacts(); f.Outcome != gpu.FrameImmediate {
		t.Fatalf("the frame that does not change the layer: %+v", f)
	}
	n.want(t, "a frame presented", platform.Presented)
	if status < cbScheduled || contents == 0 || contents != r.shown {
		t.Fatalf("in the notice: command buffer status %d, contents %#x of the surface %#x", status, contents, r.shown)
	}
}

// TestAfterPresentInsideTheTransaction checks that the notice of a frame
// changing the layer runs once its surface was set, inside the open
// transaction, before it commits.
func TestAfterPresentInsideTheTransaction(t *testing.T) {
	r := layerRenderer(t)
	tx := class("CATransaction")
	pool(func() { sendMain(tx, "begin") })
	committed := false
	var n noticed
	var open bool
	var status uintptr
	err := r.RenderNotice(squareAt(0), func(p platform.Presentation, err error) { // changes the layer
		n.add(p, err)
		open = !committed
		status = send(r.inflight[r.inUse], "status")
	}, n.again)
	pool(func() { sendMain(tx, "commit") })
	committed = true
	if err != nil {
		t.Fatal(err)
	}
	if f := r.FrameFacts(); f.Outcome != gpu.FrameTransaction {
		t.Fatalf("the frame changing the layer: %+v, want it shown with the transaction", f)
	}
	n.want(t, "a frame presented with the transaction", platform.Presented)
	if !open || status < cbScheduled {
		t.Fatalf("in the notice: transaction open %v, command buffer status %d", open, status)
	}
}

// TestAfterPresentNoDamage checks that a scene changing nothing of the
// last frame is answered so, at once.
func TestAfterPresentNoDamage(t *testing.T) {
	r := layerRenderer(t)
	if err := r.Render(squareAt(0)); err != nil {
		t.Fatal(err)
	}
	var n noticed
	render(t, r, squareAt(0), &n)
	n.want(t, "the same scene again", platform.PresentNoDamage)
}

// TestAfterPresentNoSurface checks that a frame for which the system makes
// no surface is answered so.
func TestAfterPresentNoSurface(t *testing.T) {
	r := layerRenderer(t)
	if err := r.Render(squareAt(0)); err != nil {
		t.Fatal(err)
	}
	create := newIOSurface
	newIOSurface = func(id) id { return 0 }
	defer func() { newIOSurface = create }()
	// The one surface made is shown, so the frame needs another.
	var n noticed
	render(t, r, squareAt(1), &n)
	n.want(t, "with no surface", platform.PresentNoDrawable)
}

// TestAfterPresentFailed checks that a frame that fails to draw returns
// the error and answers nothing.
func TestAfterPresentFailed(t *testing.T) {
	r := layerRenderer(t)
	if err := r.Render(squareAt(0)); err != nil {
		t.Fatal(err)
	}
	encoder := renderEncoder
	renderEncoder = func(id, id) id { return 0 }
	defer func() { renderEncoder = encoder }()
	r.checked = false
	var failed noticed
	err := r.RenderNotice(squareAt(2), failed.add, failed.again)
	if err == nil || !strings.Contains(err.Error(), "no render encoder") {
		t.Fatalf("the frame failing to draw: error %v", err)
	}
	failed.want(t, "the frame failing to draw")
}
