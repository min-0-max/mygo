package ui

import "testing"

// TestAButtonShowsItsChildrenWhenItAsksFor checks that the elements inside a button are elements of the tree below the button when
// the button asks for them with ShowChildren, and that its label stays its inner text. A button without the option has no children.
func TestAButtonShowsItsChildrenWhenItAsksFor(t *testing.T) {
	view := func(show bool) func(c *Context) {
		return func(c *Context) {
			Column(c).Fill().Children(func() {
				b := ButtonBase(c)
				if show {
					b.ShowChildren()
				}
				b.Children(func() {
					Text(c, "Monospace")
				})
			})
		}
	}
	for _, show := range []bool{true, false} {
		tree := NewTester(view(show), 400, 300).ElementTree()
		button := findElement(t, tree, "Monospace")
		if button.Role != RoleButton {
			t.Fatalf("show %v: the button has role %v, want RoleButton", show, button.Role)
		}
		if show && (len(button.Children) != 1 || button.Children[0].Role != RoleText || button.Children[0].Label != "Monospace") {
			t.Fatalf("show %v: the button has children %+v, want the text Monospace as its one child", show, button.Children)
		}
		if !show && len(button.Children) != 0 {
			t.Fatalf("show %v: the button has children %+v, want none", show, button.Children)
		}
	}
}
