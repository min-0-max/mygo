package ui

import (
	"strings"
	"testing"
	"time"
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

// TestTextsOfAParagraphWhosePieceLeaves checks a paragraph whose link
// goes with an exit transition: the copy leaving is under the paragraph
// while it goes, in no text of the paragraph's, so the tree of the frame
// leaves it out, as the DOM lost the node.
func TestTextsOfAParagraphWhosePieceLeaves(t *testing.T) {
	show := true
	tt := NewTester(func(c *Context) {
		RichText(c).Children(func() {
			Text(c, "Read ")
			if show {
				Link(c, "gone", "https://x.test").Transition(ElementTransition{Exit: &Motion{Opacity: 0}, Duration: 100 * time.Millisecond})
			}
			Text(c, " stay")
		})
	}, 400, 300)
	if !tt.HasText("gone") {
		t.Fatal("the paragraph does not show its link")
	}
	show = false
	tt.Frame()
	tt.Advance(30 * time.Millisecond)
	leaving := false
	for ch := tt.rt.c.root.first; ch != nil && !leaving; ch = ch.next {
		for g := ch.first; g != nil; g = g.next {
			leaving = leaving || g.leaving != 0
		}
	}
	if !leaving {
		t.Fatal("no copy of the link is leaving")
	}
	if !tt.HasText("Read  stay") {
		t.Errorf("Texts %q lost the paragraph's text", tt.Texts())
	}
	paragraph := tt.ElementTree()[0]
	if paragraph.Text != "Read  stay" || paragraph.Label != "Read  stay" || len(paragraph.Children) != 0 {
		t.Errorf("the paragraph holds the link that left: %+v", paragraph)
	}
}

// TestElementTreeLeavesOutAnInertPiece checks that a piece of a paragraph
// that is inert is out of the element tree, as an inert element outside
// a text is (accessElement), and as the web's accessibility tree leaves
// out what is inert, while the paragraph's Text keeps its text, as the
// DOM's textContent does.
func TestElementTreeLeavesOutAnInertPiece(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreColumn(c).Fill().Children(func() {
			coreRow(c).Label("Bar").flags |= flagInert
			coreRichText(c).Children(func() {
				coreText(c, "Read ")
				coreLink(c, "gone", "https://x.test").flags |= flagInert
				coreText(c, " stay")
			})
		})
	}, 400, 300)
	tree := tt.ElementTree()
	if _, ok := findIn(tree, "Bar"); ok {
		t.Error("the tree holds the inert row")
	}
	paragraph := tree[0]
	if _, ok := findIn(tree, "gone"); ok {
		t.Errorf("the tree holds the inert link inside the paragraph: %+v", paragraph)
	}
	if paragraph.Text != "Read gone stay" {
		t.Errorf("the paragraph's Text %q lost the inert piece", paragraph.Text)
	}
}
