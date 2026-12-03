//go:build !js

package mygo

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

// TestLoopInsideQueuedFunction checks that a function on the main thread
// running a loop of its own, as a context menu does, runs the functions
// queued behind it, which it may be waiting for.
func TestLoopInsideQueuedFunction(t *testing.T) {
	done := make(chan struct{})
	waited := make(chan bool, 1)
	// Both at once, as when a test asks for the menu just as it opens.
	loop.mu.Lock()
	first := len(loop.queue) == 0
	loop.queue = append(loop.queue, queuedClosure{fn: func() {
		for deadline := time.Now().Add(wait.Guard); time.Now().Before(deadline); {
			select {
			case <-done:
				waited <- true
				return
			default:
			}
			backend().Step()
		}
		waited <- false
	}}, queuedClosure{fn: func() { close(done) }})
	loop.mu.Unlock()
	if first {
		backend().Signal()
	}
	if !<-waited {
		t.Fatal("the function queued behind one running a loop did not run")
	}
}

// TestARelayRunsItsFunction checks that RunOnMainFor and WhenReadyFor run
// the function on every platform, whether or not it records steps.
func TestARelayRunsItsFunction(t *testing.T) {
	ran := make(chan struct{})
	RunOnMainFor(func() { close(ran) })
	<-ran
	ready := make(chan struct{})
	App.WhenReadyFor(func() { close(ready) })
	<-ready
}
