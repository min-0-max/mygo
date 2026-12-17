package ui

import (
	"strings"
	"testing"
)

// TestTextsLeavesOutInvisibleText checks that Texts and the tree's names
// leave out the text of an invisible or hidden element, as the web's
// visible text does, even inside a paragraph, while the tree's Text keeps
// it, as the DOM's textContent does.
func TestTextsLeavesOutInvisibleText(t *testing.T) {
	tt := NewTester(func(c *Context) {
		Column(c).Fill().Children(func() {
			RichText(c).Children(func() {
				Text(c, "Alpha ")
				Link(c, "Beta", "https://x.test").Invisible()
				Text(c, " Gamma")
				Link(c, "Delta", "https://x.test")
			})
			Text(c, "Hid").Hidden(true)
		})
	}, 400, 300)
	texts := tt.Texts()
	for _, s := range texts {
		if strings.Contains(s, "Beta") || strings.Contains(s, "Hid") {
			t.Errorf("Texts holds the hidden text %q: %q", s, texts)
		}
	}
	if !tt.HasText("Gamma") || !tt.HasText("Delta") {
		t.Errorf("Texts %q lost the visible text", texts)
	}
	if _, ok := tt.Find("Beta"); ok {
		t.Error("the Tester finds the invisible link")
	}
	paragraph := tt.ElementTree()[0]
	if !strings.Contains(paragraph.Text, "Beta") {
		t.Errorf("the paragraph's Text %q lost the invisible link, which textContent keeps", paragraph.Text)
	}
	if !strings.Contains(paragraph.Label, "Gamma") || strings.Contains(paragraph.Label, "Beta") {
		t.Errorf("the paragraph's name %q", paragraph.Label)
	}
}

// TestElementTreeTextOfInlineLink checks that a link inside a paragraph
// holds its own text, as its DOM textContent does.
func TestElementTreeTextOfInlineLink(t *testing.T) {
	tt := NewTester(func(c *Context) {
		RichText(c).Children(func() {
			Text(c, "Read ")
			Link(c, "the guide", "https://x.test")
		})
	}, 400, 300)
	tree := tt.ElementTree()
	link := tree[0].Children[0]
	if link.Text != "the guide" {
		t.Errorf("the link inside the paragraph holds the text %q, want the guide", link.Text)
	}
}
