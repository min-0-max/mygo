//go:build !darwin

package mygo

// RecordSteps returns nil for flush and stop on a platform whose main
// thread hands no steps to a worker: there is no recording to flush or
// stop, and report and lost never run.
func RecordSteps(report func(StepRecord), lost func(uint64)) (flush, stop func()) {
	return nil, nil
}
