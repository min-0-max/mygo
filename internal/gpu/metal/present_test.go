//go:build darwin

package metal

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
)

// commits keeps the commits that a renderer reports outside its frames, and
// hears each command buffer complete, which Metal reports on a thread of its
// own, so the clock counts atomically.
type commits struct {
	kinds     []gpu.CommitKind
	times     []uint64
	clock     atomic.Uint64
	completed chan [2]uint64
}

func (c *commits) watch(r *Renderer) {
	c.completed = make(chan [2]uint64, 16)
	r.ReportFrames(func() uint64 { return c.clock.Add(1) }, func(kind gpu.CommitKind, at uint64) {
		c.kinds, c.times = append(c.kinds, kind), append(c.times, at)
	}, func(committed, completed uint64) { c.completed <- [2]uint64{committed, completed} })
}

// complete checks that the next command buffer that completes is the one
// committed at committed, and that it completed after it committed.
func (c *commits) complete(t *testing.T, what string, committed uint64) {
	t.Helper()
	got := wait.For(t, what+" completes", c.completed)
	if got[0] != committed || got[1] <= committed {
		t.Errorf("%s committed at %d reported the completion %v", what, committed, got)
	}
}

// TestFrameFacts checks what a renderer tells of each kind of frame: one that
// shows with the transaction, one that does not change the layer, and one
// that changed nothing; no frame commits outside a frame.
func TestFrameFacts(t *testing.T) {
	if err := load(); err != nil {
		t.Skip("no Metal:", err)
	}
	var layer id
	pool(func() { layer = sendMain(class("CALayer"), "new") })
	if layer == 0 {
		t.Skip("no Core Animation")
	}
	defer pool(func() { release(&layer) })
	r, err := New(uintptr(layer))
	if err != nil {
		unavailable(t, err)
	}
	defer r.Release()
	var c commits
	c.watch(r)
	frame := func(i int) gpu.FrameFacts {
		t.Helper()
		s := &scene.Scene{}
		s.Reset(64, 32, scene.Color{A: 255})
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: float32(i), W: 8, H: 8}, Color: scene.Color{R: 255, A: 255}})
		if err := r.Render(s); err != nil {
			t.Fatal(err)
		}
		return r.FrameFacts()
	}
	f := frame(0)
	if f.Outcome != gpu.FrameTransaction || !f.CommandBuffer || f.Committed == 0 || f.Request < f.Committed || f.Damage != 64*32 {
		t.Errorf("a frame that changes the layer: %+v", f)
	}
	c.complete(t, "the frame that changes the layer", f.Committed)
	f = frame(1)
	if f.Outcome != gpu.FrameImmediate || !f.CommandBuffer || f.Committed == 0 || f.Request < f.Committed || f.Damage == 0 || f.Damage >= 64*32 {
		t.Errorf("a frame that does not change the layer: %+v", f)
	}
	c.complete(t, "the frame that does not change the layer", f.Committed)
	f = frame(1)
	if f.Outcome != gpu.FrameUndamaged || f.CommandBuffer || f.Committed != 0 || f.Request != 0 || f.Damage != 0 {
		t.Errorf("a frame that changed nothing: %+v", f)
	}
	if len(c.kinds) != 0 {
		t.Fatalf("frames committed %v outside a frame", c.kinds)
	}
}

// TestDrawableWaitOfAFrame checks that a frame tells how long it took to get
// its surface, on the clock of the report.
func TestDrawableWaitOfAFrame(t *testing.T) {
	if err := load(); err != nil {
		t.Skip("no Metal:", err)
	}
	var layer id
	pool(func() { layer = sendMain(class("CALayer"), "new") })
	if layer == 0 {
		t.Skip("no Core Animation")
	}
	defer pool(func() { release(&layer) })
	r, err := New(uintptr(layer))
	if err != nil {
		unavailable(t, err)
	}
	defer r.Release()
	var c commits
	c.watch(r)
	s := &scene.Scene{}
	s.Reset(64, 32, scene.Color{A: 255})
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	if f := r.FrameFacts(); f.DrawableWait == 0 {
		t.Errorf("the frame read no time for its surface: %+v", f)
	}
}

// TestPixelsCommitOutsideAFrame checks that a render to pixels reports its
// commit.
func TestPixelsCommitOutsideAFrame(t *testing.T) {
	r, err := newRenderer()
	if err != nil {
		t.Skip("no Metal:", err)
	}
	defer r.Release()
	var c commits
	c.watch(r)
	s := &scene.Scene{}
	s.Reset(64, 32, scene.Color{A: 255})
	if _, err := r.renderOffscreen(s); err != nil {
		t.Fatal(err)
	}
	if len(c.kinds) != 1 || c.kinds[0] != gpu.CommitPixels || c.times[0] == 0 {
		t.Fatalf("a render to pixels committed %v at %v", c.kinds, c.times)
	}
	c.complete(t, "the render to pixels", c.times[0])
}

// TestASurfaceInUseIsNotDrawnInto checks that a frame draws into no
// surface that the render server still reads, nor into the one shown: it
// makes another.
func TestASurfaceInUseIsNotDrawnInto(t *testing.T) {
	r := layerRenderer(t)
	render(t, r, squareAt(0), nil)
	first := r.shown
	render(t, r, squareAt(1), nil)
	second := r.shown
	if first == second || len(r.surfaces) != 2 {
		t.Fatalf("two frames showed %#x and %#x from %d surfaces", first, second, len(r.surfaces))
	}
	// The first surface, no longer shown, is read still.
	pool(func() { send(first, "incrementUseCount") })
	defer pool(func() { send(first, "decrementUseCount") })
	render(t, r, squareAt(2), nil)
	if third := r.shown; third == first || third == second || len(r.surfaces) != 3 {
		t.Fatalf("with the first surface in use and the second shown, the frame showed %#x from %d surfaces", third, len(r.surfaces))
	}
	// Once read no more, it is drawn into again.
	pool(func() { send(first, "decrementUseCount") })
	render(t, r, squareAt(3), nil)
	pool(func() { send(first, "incrementUseCount") })
	if r.shown != first && r.shown != second || len(r.surfaces) != 3 {
		t.Fatalf("with the surfaces free, the frame showed %#x from %d surfaces", r.shown, len(r.surfaces))
	}
}

// TestSurfacesFollowTheFrameSize checks that once frames change size, the
// surfaces of the size before go, the one shown as soon as another shows.
func TestSurfacesFollowTheFrameSize(t *testing.T) {
	r := layerRenderer(t)
	render(t, r, squareAt(0), nil)
	render(t, r, squareAt(1), nil)
	s := squareAt(2)
	s.Reset(80, 40, scene.Color{A: 255})
	render(t, r, s, nil)
	render(t, r, squareAt(3), nil) // back to 64×32
	for _, f := range r.surfaces {
		if f.w != 64 || f.h != 32 {
			t.Fatalf("a surface of %d×%d stays among %d for frames of 64×32", f.w, f.h, len(r.surfaces))
		}
	}
}

// TestTrimKeepsTheFrameShown checks that the idle trim lets go of every
// surface but the one the layer shows, which it keeps showing.
func TestTrimKeepsTheFrameShown(t *testing.T) {
	r := layerRenderer(t)
	render(t, r, squareAt(0), nil)
	render(t, r, squareAt(1), nil)
	shown := r.shown
	r.trim()
	var contents id
	pool(func() { contents = sendMain(r.layer, "contents") })
	if len(r.surfaces) != 1 || r.surfaces[0].io != shown || contents != shown {
		t.Fatalf("after the trim: %d surfaces, the layer shows %#x, want only %#x", len(r.surfaces), contents, shown)
	}
	render(t, r, squareAt(2), nil)
	if r.shown == shown || r.trimmed {
		t.Fatalf("the frame after the trim showed %#x, trimmed %v", r.shown, r.trimmed)
	}
}
