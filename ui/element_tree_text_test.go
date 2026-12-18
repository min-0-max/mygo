package ui

import "testing"

// TestElementTreeShape checks that the element tree holds the elements a
// frame exposes under the element they are inside, and the texts as
// RoleText, the way the web's accessibility tree does: a link inside a
// paragraph is a child of the paragraph's text, and an invisible element
// is not in the tree at all.
func TestElementTreeShape(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			Row(c).Label("Bar").Key("bar").Children(func() {
				Text(c, "Hello")
				Button(c, "Add").Key("add")
			})
			RichText(c).Children(func() {
				Text(c, "Read ")
				Link(c, "the guide", "https://x.test")
			})
			Column(c).Invisible().Children(func() {
				Text(c, "Secret")
			})
		})
	}, 400, 300)
	tree := tt.ElementTree()
	if len(tree) != 2 {
		t.Fatalf("%d elements at the top, want the bar and the paragraph, not the invisible column: %+v", len(tree), tree)
	}
	bar := tree[0]
	if bar.Label != "Bar" || len(bar.Children) != 2 {
		t.Fatalf("the bar: %+v", bar)
	}
	if hello := bar.Children[0]; hello.Role != RoleText || hello.Label != "Hello" || len(hello.Children) != 0 {
		t.Errorf("the text in the bar: %+v", hello)
	}
	if add := bar.Children[1]; add.Role != RoleButton || add.Label != "Add" {
		t.Errorf("the button in the bar: %+v", add)
	}
	paragraph := tree[1]
	if paragraph.Role != RoleText || len(paragraph.Children) != 1 {
		t.Fatalf("the paragraph: %+v", paragraph)
	}
	if link := paragraph.Children[0]; link.Role != RoleLink || link.Label != "the guide" {
		t.Errorf("the link inside the paragraph: %+v", link)
	}
	if _, ok := findIn(tree, "Secret"); ok {
		t.Error("the tree holds the text of an invisible element")
	}
}
