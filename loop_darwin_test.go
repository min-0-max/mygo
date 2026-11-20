package mygo

import "testing"

// TestAPostedFunctionIsRecordedWithItsSender checks that a function that
// a goroutine runs on the main thread is a step of the kind StepClosure
// while the steps are recorded, named after the first function outside the
// framework that posted it: the functions of the framework on the way, as
// RunOnMain and this test are, are passed over.
func TestAPostedFunctionIsRecordedWithItsSender(t *testing.T) {
	var closures []StepRecord
	stop := RecordSteps(func(step StepRecord) {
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
