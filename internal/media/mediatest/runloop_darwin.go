package mediatest

import (
	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/darwin/mainthread"
)

// runLoop runs tests on a goroutine of their own while the main thread
// runs its run loop for ever (CFRunLoopRun), the main queue's blocks with
// it: the main thread runs no Go code, and the worker runs what the tests
// hand the main thread, as it does in an app (mainthread.Run).
var runLoop func(tests func())

func init() {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	run, err := purego.Dlsym(cf, "CFRunLoopRun")
	if err != nil {
		panic(err)
	}
	runLoop = func(tests func()) {
		err := mainthread.Run(func() (mainthread.Call, error) {
			go tests()
			return mainthread.Call{Fn: run}, nil
		}, func() {})
		if err != nil {
			panic(err)
		}
	}
}
