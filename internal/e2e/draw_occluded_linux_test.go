//go:build linux && (amd64 || arm64)

package e2e

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/ui"
)

// TestDrawWhileOccluded checks that an animation in a window made hidden
// draws its frames with WindowOptions.DrawWhileOccluded, though GTK's
// frame clock does not tick for a window that does not show: each frame
// after a firing of the window's frame timeout, one refresh interval after
// the last began, so the frames after the first are no more than the
// firings between the first and the last, nor than the intervals in the
// time they took; and a presentation notice asked for there hears that
// its frame presented. Without the option, the window holds them.
func TestDrawWhileOccluded(t *testing.T) {
	for _, draw := range []bool{true, false} {
		name := "held"
		if draw {
			name = "drawn"
		}
		t.Run(name, func(t *testing.T) { occludedAnimation(t, draw) })
	}
}

// occludedFrames is the number of frames an animation in a window out of
// sight draws before the test looks at them.
const occludedFrames = 20

// occludedFrame is a frame of the animation: the firings of the window's
// frame timeout so far, and when it began.
type occludedFrame struct {
	firings int
	at      time.Time
}

func occludedAnimation(t *testing.T, draw bool) {
	var animate, first atomic.Bool
	var handle uintptr
	// frames holds the frames of the animation; read on the main thread.
	var frames []occludedFrame
	w := newWindow(t, mygo.WindowOptions{Title: "Occluded animation", Width: 300, Height: 200, Hidden: true, DrawWhileOccluded: draw, Content: ui.View(func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255))
		first.Store(true)
		if animate.Load() {
			firings, _ := linux.TestOccludedFrames(handle)
			frames = append(frames, occludedFrame{firings, time.Now()})
			c.AnimationFrame()
		}
	})})
	mygo.RunOnMain(func() { handle = w.NativeHandle() })
	eventually(t, "the first frame of the window made hidden", first.Load)
	animate.Store(true)
	w.Invalidate()
	count := func() (n int) {
		mygo.RunOnMain(func() { n = len(frames) })
		return n
	}
	if !draw {
		time.Sleep(time.Second)
		if n := count(); n > 0 {
			t.Fatalf("a window out of sight drew %d frames of the animation in a second, without DrawWhileOccluded", n)
		}
		return
	}
	eventually(t, "the frames of the animation out of sight", func() bool { return count() >= occludedFrames })
	var got []occludedFrame
	var interval time.Duration
	mygo.RunOnMain(func() {
		animate.Store(false)
		got = append(got, frames...)
		_, interval = linux.TestOccludedFrames(handle)
	})
	last := got[len(got)-1]
	after, between, took := len(got)-1, last.firings-got[0].firings, last.at.Sub(got[0].at)
	t.Logf("%d frames after the first, %d timeout firings between the first and the last, in %v at a refresh interval of %v", after, between, took, interval)
	if after > between {
		t.Fatalf("%d frames after the first, past the %d timeout firings between the first and the last", after, between)
	}
	if interval <= 0 {
		t.Fatal("the frames out of sight had no refresh interval")
	}
	// The view notes a frame after the frame began, later by less than a
	// millisecond, which the bound leaves to each frame.
	if min := time.Duration(after) * (interval - time.Millisecond); took < min {
		t.Fatalf("%d frames after the first took %v, less than %v at a refresh interval of %v", after, took, min, interval)
	}
	notice := make(chan mygo.Presentation, 1)
	if err := w.AfterPresent(func(p mygo.Presentation, _ error) { notice <- p }); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-notice:
		if p != mygo.Presented && p != mygo.PresentNoDamage {
			t.Fatalf("the frame of the window out of sight answered %s", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the frame of the window out of sight did not answer its presentation notice")
	}
}
