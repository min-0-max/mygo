//go:build linux && (amd64 || arm64)

package linux

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
)

// bindingSites lists every purego binding and every direct purego call of
// the Linux build, as "<file relative to the module>:<function>:<purego
// function>", with the reason for its form. A function that
// RegisterFuncHandoff binds runs on the main thread once the application
// installs the purego handoffs; RegisterFunc and SyscallN run a function on
// the calling thread.
var bindingSites = map[string]string{
	"internal/linux/ffi.go:bind:RegisterFuncHandoff":                           "binds every GTK, GDK, GLib, WebKitGTK and JavaScriptCore function of the backend that is not in mainThreadFree",
	"internal/linux/ffi.go:bind:RegisterFunc":                                  "binds the functions of mainThreadFree, each of which states why it runs on the calling thread",
	"internal/linux/ffi.go:cStrlen:SyscallN":                                   "calls strlen of libc, which reads memory of the caller on any thread",
	"internal/linux/locale.go:loadLanginfo:RegisterFunc":                       "binds newlocale and freelocale of libc, which keep no state of a thread",
	"internal/linux/locale.go:get:SyscallN":                                    "calls nl_langinfo_l of libc with a locale of its own, which keeps no state of a thread",
	"internal/linux/surface.go:Idle:SyscallN":                                  "calls malloc_trim of libc, which locks the arenas itself",
	"internal/linux/webview.go:parentDraw:RegisterFuncHandoff":                 "binds the draw function of the class of a web view, a GTK function",
	"internal/linux/surface_access.go:initAccessCallbacks:RegisterFuncHandoff": "binds the index function of the class of the accessible of a surface, an ATK function of GTK",
	"internal/linux/glprobe.go:probeGLWith:RegisterFuncHandoff":                "binds glGetString, which reads the context that GDK made current on the main thread",
	"internal/linux/mainthread.go:installMainThread:RegisterFunc":              "binds the run loop, which Run calls on the main thread, and the worker query, which reads the calling thread",
	"internal/gpu/gl/load_linux.go:load:RegisterFuncHandoff":                   "binds libepoxy, GDK and GTK functions of the OpenGL context of a GtkGLArea, which GTK makes current on the main thread",
	"internal/gpu/gl/load_linux.go:at:RegisterFuncHandoff":                     "binds the OpenGL functions that each batch of a frame calls to the function of the context, which run on the main thread",
	"internal/gpu/gl/offscreen.go:NewOffscreen:RegisterFunc":                   "binds EGL for a context that the calling thread makes current, which only tests make",
	"internal/text/pango_linux.go:loadPango:RegisterFunc":                      "binds Pango, HarfBuzz and fontconfig functions that shape text with objects of the calling thread",
}

// TestBindingSites reads the sources of the Linux build and fails on a purego
// binding or a direct purego call outside bindingSites, on a site of the list
// that the sources lack, and on an entry of mainThreadFree without its reason.
func TestBindingSites(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	context := build.Default
	context.GOOS, context.GOARCH, context.CgoEnabled = "linux", "amd64", false
	found := map[string]bool{}
	for _, dir := range []string{"internal/linux", "internal/gpu/gl", "internal/text"} {
		pkg, err := context.ImportDir(filepath.Join(root, dir), 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range pkg.GoFiles {
			path := dir + "/" + name
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, path), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, site := range puregoSites(file) {
				found[path+":"+site] = true
			}
		}
	}
	var sites []string
	for site := range found {
		sites = append(sites, site)
	}
	slices.Sort(sites)
	for _, site := range sites {
		if _, ok := bindingSites[site]; !ok {
			t.Errorf("%s binds or calls a function outside the declared binding sites", site)
		}
	}
	for site, reason := range bindingSites {
		if !found[site] {
			t.Errorf("the declared binding site %s is not in the sources", site)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("the declared binding site %s has no reason", site)
		}
	}
	for name, reason := range mainThreadFree {
		if strings.TrimSpace(reason) == "" {
			t.Errorf("mainThreadFree lists %s without its reason", name)
		}
	}
}

// puregoSites returns "<function>:<purego function>" for each call of
// purego.RegisterFunc, purego.RegisterFuncHandoff and purego.SyscallN in
// file, by the top-level function that holds it.
func puregoSites(file *ast.File) []string {
	var sites []string
	for _, decl := range file.Decls {
		holder := ""
		switch d := decl.(type) {
		case *ast.FuncDecl:
			holder = d.Name.Name
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if value, ok := spec.(*ast.ValueSpec); ok && len(value.Names) > 0 {
					holder = value.Names[0].Name
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "purego" {
				switch sel.Sel.Name {
				case "RegisterFunc", "RegisterFuncHandoff", "SyscallN":
					sites = append(sites, holder+":"+sel.Sel.Name)
				}
			}
			return true
		})
	}
	return sites
}

// TestRunLoopRunsGTKMain runs the backend with a run loop and a worker query
// of the test in a process of its own. The run loop of the test reports its
// arguments, calls ended and then waits, as a run loop that does not return.
// Ended must run the Ended of the options, and Run must not return.
func TestRunLoopRunsGTKMain(t *testing.T) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("no display")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRunLoopRunsGTKMainProcess$", "-test.v")
	cmd.Env = append(os.Environ(), "MYGO_TEST_LINUX_RUN_LOOP=1")
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("the run loop process ended with %v, want the exit status 7\n%s", err, output)
	}
	for _, want := range []string{
		"run loop: loop is gtk_main, application 0, argc 0, argv 0, ended is set",
		"ended ran",
	} {
		if !strings.Contains(string(output), want) {
			t.Errorf("the run loop process wrote no %q\n%s", want, output)
		}
	}
	if strings.Contains(string(output), "Run returned") {
		t.Errorf("Run returned in the run loop process\n%s", output)
	}
}

func TestRunLoopRunsGTKMainProcess(t *testing.T) {
	if os.Getenv("MYGO_TEST_LINUX_RUN_LOOP") != "1" {
		t.Skip("run by TestRunLoopRunsGTKMain")
	}
	if err := load(); err != nil {
		t.Fatal(err)
	}
	gtkMainAddress, err := purego.Dlsym(libGTK, "gtk_main")
	if err != nil {
		t.Fatal(err)
	}
	runLoop := purego.NewCallback(func(loop, application uintptr, argc int32, argv, ended uintptr) int32 {
		state := func(holds bool, text string) string {
			if holds {
				return text
			}
			return "not " + text
		}
		fmt.Printf("run loop: %s, application %d, argc %d, argv %d, %s\n",
			state(loop == gtkMainAddress, "loop is gtk_main"), application, argc, argv, state(ended != 0, "ended is set"))
		purego.SyscallN(ended, 0)
		select {}
	})
	workerQuery := purego.NewCallback(func() bool { return false })
	b := New()
	err = b.Init(testHandler{}, platform.AppOptions{
		Name:        "run loop test",
		RunLoop:     runLoop,
		WorkerQuery: workerQuery,
		Ended: func() {
			fmt.Println("ended ran")
			os.Exit(7)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = b.Run(func() error { return nil }, func() {})
	fmt.Printf("Run returned: %v\n", err)
}

// TestRunLoopOptionsGoTogether checks that Init refuses a run loop without a
// worker query or Ended, and a worker query without a run loop.
func TestRunLoopOptionsGoTogether(t *testing.T) {
	for _, options := range []platform.AppOptions{
		{RunLoop: 1},
		{RunLoop: 1, WorkerQuery: 2},
		{WorkerQuery: 2, Ended: func() {}},
		{Ended: func() {}},
	} {
		err := checkMainThreadOptions(options)
		if err == nil || !strings.Contains(err.Error(), "RunLoop, WorkerQuery and Ended are set together or not at all") {
			t.Errorf("the options %+v gave %v, want the refusal", options, err)
		}
	}
	if err := checkMainThreadOptions(platform.AppOptions{}); err != nil {
		t.Errorf("no run loop gave %v", err)
	}
	if err := checkMainThreadOptions(platform.AppOptions{RunLoop: 1, WorkerQuery: 2, Ended: func() {}}); err != nil {
		t.Errorf("a run loop with its worker query and Ended gave %v", err)
	}
}

// TestWorkerQueryCountsAsMainThread installs a worker query of the test and
// checks that IsMainThread answers with it on a thread that is not the main
// thread.
func TestWorkerQueryCountsAsMainThread(t *testing.T) {
	var worker atomic.Bool
	query := purego.NewCallback(func() bool { return worker.Load() })
	runLoop := purego.NewCallback(func(loop, application uintptr, argc int32, argv, ended uintptr) int32 { return 0 })
	b := New()
	if err := b.installMainThread(platform.AppOptions{RunLoop: runLoop, WorkerQuery: query, Ended: func() {}}); err != nil {
		t.Fatal(err)
	}
	answers := make(chan [3]bool)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		var answer [3]bool
		worker.Store(true)
		answer[0] = b.IsMainThread()
		worker.Store(false)
		answer[1] = b.IsMainThread()
		// The goroutine may run on any thread, the main thread among them.
		answer[2] = syscall.Gettid() == syscall.Getpid()
		answers <- answer
	}()
	answer := <-answers
	if !answer[0] {
		t.Error("IsMainThread on the worker = false, want true")
	}
	if answer[1] != answer[2] {
		t.Errorf("IsMainThread on a thread that is not the worker = %v, want whether it is the main thread, %v", answer[1], answer[2])
	}
}

// testHandler is a platform.AppHandler that does nothing.
type testHandler struct{}

func (testHandler) Ready()                                            {}
func (testHandler) Dispatch()                                         {}
func (testHandler) QuitRequested() bool                               { return true }
func (testHandler) Terminating()                                      {}
func (testHandler) Activated(bool)                                    {}
func (testHandler) DidBecomeActive()                                  {}
func (testHandler) DidResignActive()                                  {}
func (testHandler) OpenURLs([]string)                                 {}
func (testHandler) OpenFiles([]string)                                {}
func (testHandler) MenuItemClicked(int)                               {}
func (testHandler) ThemeChanged()                                     {}
func (testHandler) DisplaysChanged()                                  {}
func (testHandler) LocaleChanged()                                    {}
func (testHandler) PowerEvent(string)                                 {}
func (testHandler) NetworkChanged(platform.NetworkStatus)             {}
func (testHandler) HotkeyPressed(int)                                 {}
func (testHandler) NotificationClicked(string)                        {}
func (testHandler) MediaCommand(platform.MediaCommand, time.Duration) {}
