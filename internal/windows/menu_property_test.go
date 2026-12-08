//go:build windows && (amd64 || arm64)

package windows

import (
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
)

// propertyMenu returns the menu that the window holds under the property
// name, or 0.
func propertyMenu(hwnd uintptr, name string) uintptr {
	menu, _, _ := procGetPropW.Call(hwnd, uintptr(unsafe.Pointer(u16(name))))
	return menu
}

// testMenu is a menu bar with the submenu Tools and its item Run.
func testMenu() *platform.Menu {
	run := &platform.MenuItem{ID: 1, Label: "Run", Accelerator: "CmdOrCtrl+Shift+R", Enabled: true, Visible: true}
	tools := &platform.MenuItem{ID: 2, Type: platform.MenuItemSubmenu, Label: "Tools", Enabled: true, Visible: true, Submenu: &platform.Menu{Items: []*platform.MenuItem{run}}}
	return &platform.Menu{Items: []*platform.MenuItem{tools}}
}

// With AppOptions.WindowMenuProperty a window holds its menu under that
// window property from each install of the menu, also while the window
// shows no menu bar, as a window with a hidden title bar: the property
// names the menu of the latest install, and a window without a menu, or
// one that is destroyed, holds none. Without the option no window holds
// the property.
func TestAWindowHoldsItsMenuUnderTheMenuProperty(t *testing.T) {
	const name = "mygo.test.menu"
	for _, c := range []struct {
		name     string
		property string
	}{
		{"by default", ""},
		{"with a menu property", name},
	} {
		t.Run(c.name, func(t *testing.T) {
			hwnd := showTestWindow(t)
			b := &Backend{menus: newMenuTable(), windowMenuProperty: c.property, windows: map[uintptr]*window{}}
			w := &window{b: b, opts: &platform.WindowOptions{}, hwnd: hwnd, hiddenTitleBar: true}
			w.installMenu(testMenu())
			if w.hmenu == 0 {
				t.Fatal("the window built no menu")
			}
			want := w.hmenu
			if c.property == "" {
				want = 0
			}
			if got := propertyMenu(hwnd, name); got != want {
				t.Fatalf("the window holds %#x under the property, want %#x", got, want)
			}
			if bar, _, _ := procGetMenu.Call(hwnd); bar != 0 {
				t.Fatalf("a window with a hidden title bar shows the menu bar %#x", bar)
			}
			w.installMenu(testMenu())
			if c.property != "" {
				want = w.hmenu
			}
			if got := propertyMenu(hwnd, name); got != want {
				t.Fatalf("after a second install the window holds %#x under the property, want %#x", got, want)
			}
			w.installMenu(nil)
			if got := propertyMenu(hwnd, name); got != 0 {
				t.Fatalf("a window without a menu holds %#x under the property", got)
			}
			w.installMenu(testMenu())
			w.cleanup()
			if got := propertyMenu(hwnd, name); got != 0 {
				t.Fatalf("a destroyed window holds %#x under the property", got)
			}
		})
	}
}
