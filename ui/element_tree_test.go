package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// elementView is a view of keyed and unkeyed elements: a labeled group
// holding a button, a text input and a check box keyed before they are
// made, and a button without a key.
func elementView(name *string, agree *bool) func(c *Context) {
	return func(c *Context) {
		Column(c).Fill().Children(func() {
			Row(c).Label("Bar").Key("bar").Children(func() {
				Button(c, "Add").Key("add")
			})
			c.Key("name")
			TextInput(c, name)
			c.Key(7)
			Checkbox(c, agree, "Agree")
			Button(c, "Plain")
		})
	}
}

// findElement returns the element of the tree labeled label.
func findElement(t *testing.T, tree []ElementNode, label string) ElementNode {
	t.Helper()
	n, ok := findIn(tree, label)
	if !ok {
		t.Fatalf("no element %q in %+v", label, tree)
	}
	return n
}

func findIn(tree []ElementNode, label string) (ElementNode, bool) {
	for _, n := range tree {
		if n.Label == label {
			return n, true
		}
		if f, ok := findIn(n.Children, label); ok {
			return f, true
		}
	}
	return ElementNode{}, false
}

// TestElementTree checks that a Tester reads the elements of the last
// frame with their keys, roles, names, boxes, actions and children, in a
// build without the inspector too, and without describing the frames for
// assistive technology.
func TestElementTree(t *testing.T) {
	name, agree := "Ada", false
	tt := NewTester(elementView(&name, &agree), 400, 300)
	tree := tt.ElementTree()
	if len(tree) != 4 {
		t.Fatalf("%d elements at the top, want the group, the input, the check box and the plain button: %+v", len(tree), tree)
	}
	bar := tree[0]
	if bar.Key != "bar" || bar.Role != RoleGroup || bar.Label != "Bar" || len(bar.Children) != 1 {
		t.Fatalf("the group: %+v", bar)
	}
	add := bar.Children[0]
	if add.Key != "add" || add.Role != RoleButton || add.Label != "Add" || add.Actions&ActionPress == 0 {
		t.Fatalf("the button in the group: %+v", add)
	}
	text, ok := tt.Find("Add")
	if !ok {
		t.Fatal("the Tester finds no Add")
	}
	if !contains(add.Bounds, text) || !contains(bar.Bounds, add.Bounds) {
		t.Fatalf("Add's box %+v holds its text %+v, and the group's %+v holds it", add.Bounds, text, bar.Bounds)
	}
	for _, c := range []struct {
		n       ElementNode
		key     any
		role    Role
		actions Actions
	}{
		{tree[1], "name", RoleTextField, ActionSetValue},
		{tree[2], 7, RoleCheckBox, ActionPress},
		{tree[3], nil, RoleButton, ActionPress},
	} {
		if c.n.Key != c.key || c.n.Role != c.role || c.n.Actions&c.actions == 0 || c.n.Bounds.W <= 0 || c.n.Bounds.H <= 0 {
			t.Errorf("%q: key %v, role %v, actions %b, box %+v; want key %v, role %v, actions with %b", c.n.Label, c.n.Key, c.n.Role, c.n.Actions, c.n.Bounds, c.key, c.role, c.actions)
		}
	}
	if tt.rt.access || tt.h.access != nil {
		t.Fatalf("reading the tree described the frames for assistive technology (%v, %v)", tt.rt.access, tt.h.access)
	}

	// The boxes are in the window's DIPs.
	tt.SetZoom(2)
	zoomed := findElement(t, tt.ElementTree(), "Add")
	if zoomed.Bounds.W != 2*add.Bounds.W || zoomed.Bounds.H != 2*add.Bounds.H {
		t.Fatalf("zoomed by 2, Add's box is %+v, at 1 %+v", zoomed.Bounds, add.Bounds)
	}
}

func contains(outer, inner Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.W <= outer.X+outer.W && inner.Y+inner.H <= outer.Y+outer.H
}

// TestActElement checks that an action on an element of the tree works as
// assistive technology's does, and that an element refuses an action it
// does not take.
func TestActElement(t *testing.T) {
	name, agree, added := "Ada", false, 0
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			if Button(c, "Add").Key("add").Clicked() {
				added++
			}
			c.Key("name")
			TextInput(c, &name)
			c.Key(7)
			Checkbox(c, &agree, "Agree")
		})
	}, 400, 300)
	act := func(label string, action Actions, text string) error {
		t.Helper()
		return tt.ActElement(findElement(t, tt.ElementTree(), label).ID, action, text)
	}
	if err := act("Add", ActionPress, ""); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if added != 1 {
		t.Fatalf("the press clicked %d times", added)
	}
	if err := act("Agree", ActionPress, ""); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !agree {
		t.Fatal("the press did not check the box")
	}
	tree := tt.ElementTree()
	var input ElementNode
	for _, n := range tree {
		if n.Key == "name" {
			input = n
		}
	}
	if err := tt.ActElement(input.ID, ActionSetValue, "Grace"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if name != "Grace" {
		t.Fatalf("the value is %q", name)
	}
	if err := act("Add", ActionSetValue, "x"); err == nil || err.Error() != `ui: the element takes no such action` {
		t.Fatalf("a button took a value: %v", err)
	}
	if err := tt.ActElement(1<<60, ActionPress, ""); err == nil || err.Error() != "ui: the last frame has no element 1152921504606846976" {
		t.Fatalf("an absent element: %v", err)
	}
	if err := act("Add", ActionPress|ActionFocus, ""); err == nil || err.Error() != `ui: the action must be one action` {
		t.Fatalf("two actions: %v", err)
	}
}

// TestElementTreeActions checks that each action of the element tree is
// the one assistive technology takes.
func TestElementTreeActions(t *testing.T) {
	for _, c := range []struct {
		ui Actions
		p  platform.AccessActions
	}{
		{ActionPress, platform.ActionPress},
		{ActionFocus, platform.ActionFocus},
		{ActionIncrement, platform.ActionIncrement},
		{ActionDecrement, platform.ActionDecrement},
		{ActionSetValue, platform.ActionSetValue},
		{ActionScrollIntoView, platform.ActionScrollIntoView},
		{ActionExpand, platform.ActionExpand},
	} {
		if uint8(c.ui) != uint8(c.p) {
			t.Errorf("action %b is %b to assistive technology", c.ui, c.p)
		}
	}
}

// TestContentElementTree checks that the content reads the element tree
// of the window it shows in once a frame finished, and tells why it reads
// none otherwise.
func TestContentElementTree(t *testing.T) {
	t.Setenv("MYGO_GPU", "0")
	name, agree := "Ada", false
	var v *Content
	var inside error
	view := elementView(&name, &agree)
	v = View(func(c *Context) {
		view(c)
		_, inside = v.ElementTree()
	})
	wantErr := func(what, want string) {
		t.Helper()
		if _, err := v.ElementTree(); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: error %v, want one saying %q", what, err, want)
		}
	}
	wantErr("before the content shows", "shows in no window")

	conn := &surface.Conn{Surface: &occludedSurface{}, Post: func(f func()) { f() }}
	v.AttachContent(conn)
	wantErr("before the first frame", "built no frame")

	conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if inside == nil || !strings.Contains(inside.Error(), "inside the view function") {
		t.Fatalf("inside the view function: error %v", inside)
	}
	tree, err := v.ElementTree()
	if err != nil {
		t.Fatal(err)
	}
	if add := findElement(t, tree, "Add"); add.Key != "add" || add.Role != RoleButton {
		t.Fatalf("Add: %+v", add)
	}

	other := &surface.Conn{Surface: &occludedSurface{}, Post: func(f func()) { f() }}
	v.AttachContent(other)
	wantErr("in two windows", "shows in 2 windows")
	other.Detach()
	if _, err := v.ElementTree(); err != nil {
		t.Fatalf("after the other window closed: %v", err)
	}
	conn.Detach()
	wantErr("after its window closed", "shows in no window")
}

// TestElementTreeMarksWhatIsBehindADialog checks that the elements behind a
// dialog stay in the element tree, at their places, marked inert; that an
// action on them is refused, in words that say so; and that assistive
// technology still sees the dialog alone.
func TestElementTreeMarksWhatIsBehindADialog(t *testing.T) {
	open := false
	pressed, confirmed := 0, 0
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			if Button(c, "outside").Clicked() {
				pressed++
			}
		})
		if open {
			Overlay(c, func() {
				Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Modal().Children(func() {
					Row(c).Role(RoleDialog).Label("Rename").Children(func() {
						if Button(c, "ok").Clicked() {
							confirmed++
						}
					})
				})
			})
		}
	}, 300, 200)
	before := findElement(t, tt.ElementTree(), "outside")
	if before.Inert {
		t.Fatalf("without a dialog the button is inert: %+v", before)
	}
	open = true
	tt.Frame()
	tt.Frame()

	tree := tt.ElementTree()
	outside := findElement(t, tree, "outside")
	if !outside.Inert || outside.Bounds != before.Bounds {
		t.Fatalf("the button behind the dialog is %+v, want inert in the box %+v", outside, before.Bounds)
	}
	for _, label := range []string{"Rename", "ok"} {
		if inside := findElement(t, tree, label); inside.Inert {
			t.Fatalf("%s of the dialog is inert: %+v", label, inside)
		}
	}

	if err := tt.ActElement(outside.ID, ActionPress, ""); err == nil || err.Error() != "ui: the element is behind a dialog" {
		t.Fatalf("an action behind the dialog: %v", err)
	}
	tt.Frame()
	if pressed != 0 {
		t.Fatalf("the button behind the dialog ran %d times", pressed)
	}
	ok := findElement(t, tt.ElementTree(), "ok")
	if err := tt.ActElement(ok.ID, ActionPress, ""); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if confirmed != 1 {
		t.Fatalf("the button of the dialog ran %d times", confirmed)
	}

	var seen []string
	for _, n := range tt.rt.accessTree().Nodes {
		seen = append(seen, n.Label)
	}
	if joined := strings.Join(seen, " "); strings.Contains(joined, "outside") || !strings.Contains(joined, "ok") {
		t.Fatalf("assistive technology reads %q", joined)
	}

	open = false
	tt.Frame()
	tt.Frame()
	if after := findElement(t, tt.ElementTree(), "outside"); after.Inert {
		t.Fatalf("after the dialog the button is inert: %+v", after)
	}
}

// TestElementTreeText checks that an element of the tree carries its text
// content, the texts inside it in tree order, as the DOM's textContent of
// an element: a label names an element for assistive technology and leaves
// its text, which the tree reports apart.
func TestElementTreeText(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Row(c).Label("Tab").Key("tab").Children(func() {
				Text(c, "Terminal")
				Button(c, "✕").Label("Close").Key("close")
			})
			Row(c).Label("Empty").Key("empty").Children(func() {
				Box(c).Size(10, 10)
			})
		})
	}, 400, 300)
	tree := tt.ElementTree()
	if tab := findElement(t, tree, "Tab"); tab.Text != "Terminal✕" {
		t.Errorf("the labeled row holds the text %q, want its texts Terminal✕", tab.Text)
	}
	if button := findElement(t, tree, "Close"); button.Text != "✕" {
		t.Errorf("the labeled button holds the text %q, want ✕", button.Text)
	}
	if empty := findElement(t, tree, "Empty"); empty.Text != "" {
		t.Errorf("the row without a text holds the text %q", empty.Text)
	}
}

// TestElementTreeMarksADisabledElement checks that an element made with Disabled(true) reads as disabled in the element tree, and an
// element that takes actions does not (docs/spec/exposure.md#window-snapshot).
func TestElementTreeMarksADisabledElement(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Button(c, "enabled")
			Button(c, "disabled").Disabled(true)
		})
	}, 300, 200)
	tree := tt.ElementTree()
	if got := findElement(t, tree, "disabled"); !got.Disabled {
		t.Fatalf("the disabled button reads as %+v, want Disabled", got)
	}
	if got := findElement(t, tree, "enabled"); got.Disabled {
		t.Fatalf("the enabled button reads as %+v, want not Disabled", got)
	}
}

// TestElementTreeReportsTheFontAndRadiusOfAnElement checks that an element reports the font size and weight its text is laid out at
// and the corner radius it paints, as the Radius method gives them, and that an element without a style reports the theme's values
// (docs/spec/exposure.md#window-snapshot).
func TestElementTreeReportsTheFontAndRadiusOfAnElement(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Text(c, "plain")
			Text(c, "styled").FontSize(12.5).FontWeight(650)
			Button(c, "rounded").Radius(6)
		})
	}, 300, 200)
	tree := tt.ElementTree()
	styled := findElementByText(t, tree, "styled")
	if styled.FontSize != 12.5 || styled.FontWeight != 650 {
		t.Fatalf("the styled text reads FontSize %v and FontWeight %v, want 12.5 and 650", styled.FontSize, styled.FontWeight)
	}
	plain := findElementByText(t, tree, "plain")
	if plain.FontSize == 12.5 || plain.FontWeight == 650 {
		t.Fatalf("the plain text reads FontSize %v and FontWeight %v, want the theme's values", plain.FontSize, plain.FontWeight)
	}
	rounded := findElement(t, tree, "rounded")
	if rounded.Radius != [4]float32{6, 6, 6, 6} {
		t.Fatalf("the rounded button reads Radius %v, want 6 at each corner", rounded.Radius)
	}
}

// findElementByText returns the first element of the tree whose Text is text.
func findElementByText(t *testing.T, tree []ElementNode, text string) ElementNode {
	t.Helper()
	var walk func(nodes []ElementNode) (ElementNode, bool)
	walk = func(nodes []ElementNode) (ElementNode, bool) {
		for _, n := range nodes {
			if n.Text == text {
				return n, true
			}
			if got, ok := walk(n.Children); ok {
				return got, true
			}
		}
		return ElementNode{}, false
	}
	n, ok := walk(tree)
	if !ok {
		t.Fatalf("no element with the text %q in %+v", text, tree)
	}
	return n
}

// TestElementTreeReportsTheStatesOfAnElement checks that the element tree reports the level of a heading, whether a radio is
// checked and whether a button that opens a list holds it open, as assistive technology reads them, and reports none of them for an
// element that states none (docs/spec/exposure.md#window-snapshot of soksak).
func TestElementTreeReportsTheStatesOfAnElement(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Text(c, "heading").Role(RoleHeading).Level(2)
			Button(c, "on").Role(RoleRadio).Checked(true)
			Button(c, "off").Role(RoleRadio).Checked(false)
			Button(c, "open").Expanded(true)
			Button(c, "closed").Expanded(false)
			Button(c, "plain")
		})
	}, 300, 300)
	tree := tt.ElementTree()
	if got := findElementByText(t, tree, "heading"); got.Level != 2 {
		t.Errorf("the heading reads the level %d, want 2", got.Level)
	}
	for label, want := range map[string]bool{"on": true, "off": false} {
		if got := findElement(t, tree, label); got.Checked == nil || *got.Checked != want {
			t.Errorf("the radio %s reads checked %v, want %v", label, got.Checked, want)
		}
	}
	for label, want := range map[string]bool{"open": true, "closed": false} {
		if got := findElement(t, tree, label); got.Expanded == nil || *got.Expanded != want {
			t.Errorf("the button %s reads expanded %v, want %v", label, got.Expanded, want)
		}
	}
	if got := findElement(t, tree, "plain"); got.Level != 0 || got.Checked != nil || got.Expanded != nil {
		t.Errorf("the plain button reads %+v, want no level, no checked and no expanded", got)
	}
}

// TestElementTreeReportsAParagraph checks that a text of the role paragraph reads as a paragraph in the element tree, which holds its
// text, as a page reads its p, and that a plain text stays a text.
func TestElementTreeReportsAParagraph(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Text(c, "a paragraph").Role(RoleParagraph)
			Text(c, "a text")
		})
	}, 300, 200)
	tree := tt.ElementTree()
	if got := findElementByText(t, tree, "a paragraph"); got.Role != RoleParagraph {
		t.Errorf("the paragraph reads the role %v, want RoleParagraph", got.Role)
	}
	if got := findElementByText(t, tree, "a text"); got.Role != RoleText {
		t.Errorf("the text reads the role %v, want RoleText", got.Role)
	}
}

// TestElementTreeReportsTheRoleAnElementWasGiven checks that the element tree reads the role an element was given where assistive
// technology reads two roles as one: a list box as a list and its options as list items, as the platforms do, and a deletion, an
// insertion and a paragraph as themselves, as a page reads its listbox, option, del, ins and p.
func TestElementTreeReportsTheRoleAnElementWasGiven(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Column(c).Role(RoleListBox).Label("choices").Children(func() {
				Row(c).Role(RoleOption).Label("one").Children(func() { Text(c, "one") })
			})
			Column(c).Role(RoleList).Label("items").Children(func() {
				Row(c).Role(RoleListItem).Label("two").Children(func() { Text(c, "two") })
			})
			Text(c, "removed").Role(RoleDeletion)
			Text(c, "added").Role(RoleInsertion)
			Text(c, "a paragraph").Role(RoleParagraph)
		})
	}, 300, 300)
	tree := tt.ElementTree()
	for label, want := range map[string]Role{"choices": RoleListBox, "one": RoleOption, "items": RoleList, "two": RoleListItem} {
		if got := findElement(t, tree, label); got.Role != want {
			t.Errorf("%q reads the role %v, want %v", label, got.Role, want)
		}
	}
	for text, want := range map[string]Role{"removed": RoleDeletion, "added": RoleInsertion, "a paragraph": RoleParagraph} {
		if got := findElementByText(t, tree, text); got.Role != want {
			t.Errorf("%q reads the role %v, want %v", text, got.Role, want)
		}
	}
}
