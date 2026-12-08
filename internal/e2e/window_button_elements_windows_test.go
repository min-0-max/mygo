//go:build windows && (amd64 || arm64)

package e2e

import (
	"fmt"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	win "github.com/egoist/mygo/internal/windows"
)

// UI Automation, as a screen reader or a test tool reaches it
// (UIAutomationClient.h).
var (
	uiaOle32            = syscall.NewLazyDLL("ole32.dll")
	uiaCoInitializeEx   = uiaOle32.NewProc("CoInitializeEx")
	uiaCoUninitialize   = uiaOle32.NewProc("CoUninitialize")
	uiaCoCreateInstance = uiaOle32.NewProc("CoCreateInstance")
	uiaSysFreeString    = syscall.NewLazyDLL("oleaut32.dll").NewProc("SysFreeString")
	uiaSendMessage      = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageW")

	clsidCUIAutomation = syscall.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidIUIAutomation   = syscall.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
	iidInvokePattern   = syscall.GUID{Data1: 0xfb377fbe, Data2: 0x8ea6, Data3: 0x46d5, Data4: [8]byte{0x9c, 0x73, 0x64, 0x99, 0x64, 0x2d, 0x30, 0x59}}
)

const (
	uiaRelease           = 2
	uiaElementFromHandle = 6  // IUIAutomation
	uiaPatternAs         = 14 // IUIAutomationElement::GetCurrentPatternAs
	uiaControlType       = 21 // IUIAutomationElement::get_CurrentControlType
	uiaName              = 23 // IUIAutomationElement::get_CurrentName
	uiaIsEnabled         = 28 // IUIAutomationElement::get_CurrentIsEnabled
	uiaInvoke            = 3  // IUIAutomationInvokePattern::Invoke
	uiaButtonControlType = 50000
	uiaInvokePatternID   = 10000
)

// nativeAddress is the memory at an address that COM gave.
func nativeAddress(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

func comMethod(object uintptr, slot int, args ...uintptr) uintptr {
	vtable := *(*uintptr)(nativeAddress(object))
	method := *(*uintptr)(unsafe.Add(nativeAddress(vtable), slot*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(method, append([]uintptr{object}, args...)...)
	return r
}

func failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

// uiaButton is what UI Automation reads of a window control.
type uiaButton struct {
	controlType int32
	name        string
	enabled     bool
}

// uiaClient is a client of UI Automation on a thread of its own in the
// multithreaded apartment, as a screen reader is: it reaches the controls
// through the messages that the main thread runs meanwhile.
type uiaClient struct {
	calls chan func(automation uintptr)
}

func newUIAClient(t *testing.T) *uiaClient {
	t.Helper()
	c := &uiaClient{calls: make(chan func(uintptr))}
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		const coinitMultithreaded = 0
		if hr, _, _ := uiaCoInitializeEx.Call(0, coinitMultithreaded); failed(hr) {
			started <- fmt.Errorf("CoInitializeEx: HRESULT %#x", hr)
			return
		}
		defer uiaCoUninitialize.Call()
		var automation uintptr
		const clsctxInprocServer = 1
		if hr, _, _ := uiaCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomation)), 0, clsctxInprocServer,
			uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&automation))); failed(hr) {
			started <- fmt.Errorf("CoCreateInstance(CUIAutomation): HRESULT %#x", hr)
			return
		}
		defer comMethod(automation, uiaRelease)
		started <- nil
		for call := range c.calls {
			call(automation)
		}
	}()
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { close(c.calls) })
	return c
}

// element runs use on the UI Automation element of the window hwnd.
func (c *uiaClient) element(hwnd uintptr, use func(element uintptr) error) error {
	done := make(chan error, 1)
	c.calls <- func(automation uintptr) {
		var element uintptr
		if hr := comMethod(automation, uiaElementFromHandle, hwnd, uintptr(unsafe.Pointer(&element))); failed(hr) || element == 0 {
			done <- fmt.Errorf("ElementFromHandle(%#x): HRESULT %#x", hwnd, hr)
			return
		}
		defer comMethod(element, uiaRelease)
		done <- use(element)
	}
	return <-done
}

func (c *uiaClient) read(t *testing.T, hwnd uintptr) (b uiaButton) {
	t.Helper()
	err := c.element(hwnd, func(element uintptr) error {
		if hr := comMethod(element, uiaControlType, uintptr(unsafe.Pointer(&b.controlType))); failed(hr) {
			return fmt.Errorf("CurrentControlType: HRESULT %#x", hr)
		}
		var name *uint16
		if hr := comMethod(element, uiaName, uintptr(unsafe.Pointer(&name))); failed(hr) {
			return fmt.Errorf("CurrentName: HRESULT %#x", hr)
		}
		defer uiaSysFreeString.Call(uintptr(unsafe.Pointer(name)))
		if name != nil {
			b.name = syscall.UTF16ToString(unsafe.Slice(name, 64))
		}
		var enabled int32
		if hr := comMethod(element, uiaIsEnabled, uintptr(unsafe.Pointer(&enabled))); failed(hr) {
			return fmt.Errorf("CurrentIsEnabled: HRESULT %#x", hr)
		}
		b.enabled = enabled != 0
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (c *uiaClient) invoke(t *testing.T, hwnd uintptr) {
	t.Helper()
	err := c.element(hwnd, func(element uintptr) error {
		var pattern uintptr
		if hr := comMethod(element, uiaPatternAs, uiaInvokePatternID, uintptr(unsafe.Pointer(&iidInvokePattern)),
			uintptr(unsafe.Pointer(&pattern))); failed(hr) || pattern == 0 {
			return fmt.Errorf("the Invoke pattern: HRESULT %#x", hr)
		}
		defer comMethod(pattern, uiaRelease)
		if hr := comMethod(pattern, uiaInvoke); failed(hr) {
			return fmt.Errorf("Invoke: HRESULT %#x", hr)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The window controls of a hidden title bar are buttons to UI Automation,
// as the system's caption buttons are: each is named after what it does,
// is disabled when the window does not do it, passes the pointer to the
// controls, and Invoke does what a click does.
func TestWindowButtonElements(t *testing.T) {
	w := newWindow(t, mygo.WindowOptions{X: 80, Y: 80, Width: 480, Height: 320,
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 40})
	closing := make(chan struct{}, 1)
	w.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		closing <- struct{}{}
	})
	w.Page().LoadHTML("<p>window buttons</p>", "")
	waitFor(t, w, "document.querySelector('p')")
	elements := func() (e []uintptr) {
		mygo.RunOnMain(func() { e = win.TestCaptionElements(w.NativeHandle()) })
		return e
	}
	eventually(t, "a BUTTON window for each window control", func() bool { return len(elements()) == 3 })
	client := newUIAClient(t)
	names := func() (n []string) {
		for _, e := range elements() {
			b := client.read(t, e)
			if b.controlType != uiaButtonControlType {
				t.Errorf("the control %q is of the control type %d, want a button", b.name, b.controlType)
			}
			if !b.enabled {
				n = append(n, b.name+" (disabled)")
				continue
			}
			n = append(n, b.name)
		}
		return n
	}
	if got := fmt.Sprint(names()); got != "[Minimize Maximize Close]" {
		t.Fatalf("the window controls are %s", got)
	}
	const wmNCHitTest, htTransparent = 0x84, ^uintptr(0)
	for _, e := range elements() {
		if hit, _, _ := uiaSendMessage.Call(e, wmNCHitTest, 0, 0); hit != htTransparent {
			t.Errorf("the hit test of the BUTTON window %#x answered %d, want HTTRANSPARENT", e, hit)
		}
	}

	client.invoke(t, elements()[1])
	eventually(t, "Invoke of Maximize to maximize the window", w.IsMaximized)
	eventually(t, "the maximize button to be named Restore", func() bool { return fmt.Sprint(names()) == "[Minimize Restore Close]" })
	client.invoke(t, elements()[1])
	eventually(t, "Invoke of Restore to restore the window", func() bool { return !w.IsMaximized() })
	client.invoke(t, elements()[0])
	eventually(t, "Invoke of Minimize to minimize the window", w.IsMinimized)
	w.Restore()
	eventually(t, "the window to be restored", func() bool { return !w.IsMinimized() })
	client.invoke(t, elements()[2])
	select {
	case <-closing:
	case <-time.After(10 * time.Second):
		t.Error("Invoke of Close did not close the window")
	}

	w.SetClosable(false)
	eventually(t, "the close button disabled", func() bool { return fmt.Sprint(names()) == "[Minimize Maximize Close (disabled)]" })
	w.SetClosable(true)
	w.SetMinimizable(false)
	w.SetMaximizable(false)
	eventually(t, "close alone", func() bool { return fmt.Sprint(names()) == "[Close]" })
}
