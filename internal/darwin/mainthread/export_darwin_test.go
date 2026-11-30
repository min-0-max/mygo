//go:build darwin

package mainthread

// UseFrameworkPrefix makes the sender of a closure pass over the functions of
// prefix instead of the framework until restore runs, so a check outside it
// can post through a function inside it.
func UseFrameworkPrefix(prefix string) (restore func()) {
	before := frameworkPrefix
	frameworkPrefix = prefix
	return func() { frameworkPrefix = before }
}

// SenderThroughFramework asks for the sender of a closure from a function of
// the framework, as a queue of the framework does when it posts.
func SenderThroughFramework() string { return ClosureSender() }

// SenderOfCallerThroughFramework asks for the sender of a closure from a
// function of the framework as a relay of its caller does (RunOnMainFor).
func SenderOfCallerThroughFramework() string { return ClosureSenderOfCaller() }

// SenderFromFrameworkGoroutine asks for the sender of a closure from a
// goroutine that a function of the framework starts, as a timer or a reader
// of the framework does when it posts.
func SenderFromFrameworkGoroutine() string {
	sender := make(chan string)
	go func() { sender <- ClosureSender() }()
	return <-sender
}
