module github.com/egoist/mygo

go 1.27.3

require (
	github.com/ebitengine/purego v0.11.1
	github.com/go-text/typesetting v0.3.5
	github.com/hajimehoshi/go-mp3 v0.3.4
	github.com/jfreymuth/oggvorbis v1.0.5
	golang.org/x/image v0.46.0
	golang.org/x/net v0.59.0
	golang.org/x/text v0.43.0
)

require github.com/jfreymuth/vorbis v1.0.2 // indirect

// The replacement adds two hooks to purego: a callback that C enters calls an
// installed function in place of crosscall2, and a call of a function
// registered with RegisterFuncHandoff calls an installed function in place of
// syscallX. An application that installs a main-thread protocol as the hooks
// runs the GTK handlers of the Linux backend on a worker and its toolkit calls
// on the main thread, so that no Go code runs on a thread that JavaScriptCore
// suspends for a collection. Upstream purego offers no hook at these entries.
replace github.com/ebitengine/purego => github.com/min-0-max/purego v0.11.1-soksak.2
