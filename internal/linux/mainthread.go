//go:build linux && (amd64 || arm64)

package linux

import (
	"errors"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// The main thread of an application that runs no Go code on it
// (App.SetLinuxMainThread). The application installs the purego handoffs:
// a callback that the main thread enters runs on its worker, and a function
// that bind registers with RegisterFuncHandoff runs on the main thread. The
// event loop runs in the run loop of the application, which Run calls on the
// main thread and which does not return, and the worker counts as the main
// thread, since it runs every handler of the loop.

// checkMainThreadOptions refuses a run loop, a worker query or an Ended
// without the other two.
func checkMainThreadOptions(opts platform.AppOptions) error {
	if (opts.RunLoop == 0) != (opts.WorkerQuery == 0) || (opts.RunLoop == 0) != (opts.Ended == nil) {
		return errors.New("mygo: RunLoop, WorkerQuery and Ended are set together or not at all")
	}
	return nil
}

// installMainThread binds the run loop and the worker query of opts. Run
// calls the run loop on the main thread, and the worker query reads the
// calling thread, so both run on the calling thread.
func (b *Backend) installMainThread(opts platform.AppOptions) error {
	if err := checkMainThreadOptions(opts); err != nil {
		return err
	}
	if opts.RunLoop == 0 {
		return nil
	}
	purego.RegisterFunc(&b.runLoop, opts.RunLoop)
	purego.RegisterFunc(&b.workerQuery, opts.WorkerQuery)
	b.ended = opts.Ended
	return nil
}
