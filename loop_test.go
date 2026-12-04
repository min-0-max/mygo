//go:build !js

package mygo

import (
	"slices"
	"sync"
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

// TestAPostedFunctionIsRecordedWithItsSender checks that a function that
// a goroutine runs on the main thread is a step of the kind StepClosure
// while the steps are recorded, named after the first function outside the
// framework that posted it: the functions of the framework on the way, as
// RunOnMain and this test are, are passed over.
func TestAPostedFunctionIsRecordedWithItsSender(t *testing.T) {
	var closures []StepRecord
	_, stop := RecordSteps(func(step StepRecord) {
		if step.Kind == StepClosure {
			closures = append(closures, step)
		}
	}, func(uint64) {})
	ran := false
	RunOnMain(func() { ran = true })
	stop()
	if !ran {
		t.Fatal("the posted function did not run")
	}
	if len(closures) == 0 {
		t.Fatal("the posted function was not recorded")
	}
	if got := closures[len(closures)-1]; got.Callback != "testing.tRunner" || got.Return < got.Entry {
		t.Fatalf("the closure step is %+v, want the sender testing.tRunner", got)
	}
}

// TestAFunctionThatARelayPostsIsRecordedWithTheCallerOfTheRelay checks that
// RunOnMainFor passes over one function outside the framework, the relay:
// the only such function of the stack of this test is testing.tRunner, so
// the closure is named after the outermost function of the framework, this
// test.
func TestAFunctionThatARelayPostsIsRecordedWithTheCallerOfTheRelay(t *testing.T) {
	var closures []StepRecord
	_, stop := RecordSteps(func(step StepRecord) {
		if step.Kind == StepClosure {
			closures = append(closures, step)
		}
	}, func(uint64) {})
	RunOnMainFor(func() {})
	stop()
	want := "github.com/egoist/mygo.TestAFunctionThatARelayPostsIsRecordedWithTheCallerOfTheRelay"
	if len(closures) == 0 || closures[len(closures)-1].Callback != want {
		t.Fatalf("the closure steps are %+v, want the sender %s", closures, want)
	}
}

// TestAFunctionThatARelayQueuesWhenReadyIsRecordedWithTheCallerOfTheRelay
// checks that WhenReadyFor names the closure as RunOnMainFor does.
func TestAFunctionThatARelayQueuesWhenReadyIsRecordedWithTheCallerOfTheRelay(t *testing.T) {
	var mu sync.Mutex
	var closures []StepRecord
	flush, stop := RecordSteps(func(step StepRecord) {
		if step.Kind == StepClosure {
			mu.Lock()
			closures = append(closures, step)
			mu.Unlock()
		}
	}, func(uint64) {})
	defer stop()
	ran := make(chan struct{})
	App.WhenReadyFor(func() { close(ran) })
	<-ran
	// The main thread appends the record of a closure after it returned and
	// runs the closures in order, so the record is there once a later one ran.
	RunOnMain(func() {})
	flush()
	mu.Lock()
	defer mu.Unlock()
	want := "github.com/egoist/mygo.TestAFunctionThatARelayQueuesWhenReadyIsRecordedWithTheCallerOfTheRelay"
	if !slices.ContainsFunc(closures, func(step StepRecord) bool { return step.Callback == want }) {
		t.Fatalf("the closure steps are %+v, want one of the sender %s", closures, want)
	}
}

// TestFlushReportsTheStepsThatReturnedBeforeIt checks that a flush of the
// recording reports every step that returned before the flush, so a reader
// that flushes before a span finds no step of the time before it in the span.
func TestFlushReportsTheStepsThatReturnedBeforeIt(t *testing.T) {
	var mu sync.Mutex
	var closures []StepRecord
	flush, stop := RecordSteps(func(step StepRecord) {
		if step.Kind == StepClosure {
			mu.Lock()
			closures = append(closures, step)
			mu.Unlock()
		}
	}, func(uint64) {})
	defer stop()
	ran := false
	RunOnMain(func() { ran = true })
	// The main thread appends the record of a closure after the closure
	// returned, and it runs the closures in order, so the closure of the
	// test has returned with its record once a later closure ran.
	RunOnMain(func() {})
	flush()
	mu.Lock()
	reported := len(closures)
	mu.Unlock()
	if !ran {
		t.Fatal("the posted function did not run")
	}
	if reported == 0 {
		t.Fatal("the flush returned before it reported the step of the posted function")
	}
}
