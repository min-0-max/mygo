//go:build !darwin

package mygo

import "testing"

func TestRecordStepsReturnsNoFunctionsWithoutRecording(t *testing.T) {
	flush, stop := RecordSteps(func(StepRecord) {
		t.Error("a step was reported")
	}, func(uint64) {
		t.Error("a lost step was reported")
	})
	if flush != nil || stop != nil {
		t.Fatalf("flush is nil: %v, stop is nil: %v; want both nil", flush == nil, stop == nil)
	}
}
