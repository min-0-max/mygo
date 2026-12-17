package ui

import (
	"math"

	"github.com/egoist/mygo/internal/text"
)

// The layout is CSS flexbox, or grid (grid.go), with box-sizing:
// border-box. Sizes are border boxes (padding and border included, margins
// not); inf marks a size not known yet, such as the height of a column
// that grows with its content.

var inf = float32(math.Inf(1))

func finite(v float32) bool { return v < inf }

func (e *node) padX() float32 { return e.pad[1] + e.pad[3] + e.border[1] + e.border[3] }
func (e *node) padY() float32 { return e.pad[0] + e.pad[2] + e.border[0] + e.border[2] }

// contentX and contentY place the content box in the border box.
func (e *node) contentX() float32 { return e.pad[3] + e.border[3] }
func (e *node) contentY() float32 { return e.pad[0] + e.border[0] }

// m returns margin i, with automatic margins as 0.
func (e *node) m(i int) float32 {
	if isAuto(e.margin[i]) {
		return 0
	}
	return e.margin[i]
}

func (e *node) marginX() float32 { return e.m(1) + e.m(3) }
func (e *node) marginY() float32 { return e.m(0) + e.m(2) }

// scrollsMain reports whether e lays its children in a line or lines along a direction it scrolls in. As CSS lays the items of a flex
// container that scrolls, they are laid in its view: they grow into the room they leave and shrink to their minimums as they overflow it,
// and it scrolls by what is still past it.
func (e *node) scrollsMain() bool {
	if e.row {
		return e.flags&flagScrollX != 0
	}
	return e.flags&flagScrollY != 0
}

func (e *node) scrolls() bool { return e.flags&(flagScrollX|flagScrollY) != 0 }

// clampW and clampH apply the min and max sizes.
func (e *node) clampW(w, cbW float32) float32 {
	if v, ok := e.maxW.upper(base(cbW)); ok {
		w = min(w, v)
	}
	if v, ok := e.minW.lower(base(cbW)); ok {
		w = max(w, v)
	}
	// No narrower than its padding and border, as in CSS.
	return max(w, e.padX())
}

func (e *node) clampH(h, cbH float32) float32 {
	if v, ok := e.maxH.upper(base(cbH)); ok {
		h = min(h, v)
	}
	if v, ok := e.minH.lower(base(cbH)); ok {
		h = max(h, v)
	}
	return max(h, e.padY())
}

// base turns an unknown size into the -1 length.resolve takes for it.
func base(v float32) float32 {
	if finite(v) {
		return v
	}
	return -1
}

// sizeOrInf turns the -1 base of an unknown size back into the inf the heights take for it.
func sizeOrInf(base float32) float32 {
	if base < 0 {
		return inf
	}
	return base
}

// layoutTree lays the frame out in a window of w×h DIPs and gives every
// element its box relative to the window.
func layoutTree(root *node, w, h float32) {
	rt := root.c.rt
	rt.consumed = false
	rt.beginLayout(root)
	layoutBox(root, w, h)
	// Lists build rows as they lay out, which may ask to come into view.
	for _, r := range root.c.reveal {
		rt.askReveal(r.e.id, r.o)
	}
	if len(rt.revealIDs) > 0 {
		revealAll(root, rt.revealIDs)
		rt.revealIDs = rt.revealIDs[:0]
	}
	if rt.late {
		// Rows built as their lists laid out handled their input as the
		// view's elements do, and the next frame shows what that changed;
		// what they put above the window is laid out with it.
		rt.lateInput()
		if ov := root.c.overlay; ov != nil {
			if ov.parent == nil {
				root.add(ov)
			}
			layoutAbsolute(root)
		}
	}
	rt.animateLayout(root, w, h)
	if ov := root.c.overlay; ov != nil {
		reattach(ov)
	}
	if rt.late {
		// Lists resized by their transitions built rows as they laid out
		// anew.
		rt.lateInput()
	}
	place(root, 0, 0)
	if rt.matches != nil {
		rt.matches.move()
	}
}

// lateInput forgets the input of the rows built as their lists laid out,
// which they handled as the view's elements do: the next frame shows what
// that changed.
func (rt *engine) lateInput() {
	rt.late = false
	rt.forgetInput()
	if rt.consumed {
		rt.animating = true
	}
}

// place turns the boxes, laid out relative to their parents, into window
// coordinates, moving the content of scroll containers by their offset.
func place(e *node, x, y float32) {
	e.x += x
	e.y += y
	if e.stuck() {
		// Its scroll containers and parent are placed: it moves with what
		// is inside it to where it sticks.
		dx, dy := e.stickyShift(e.x, e.y, placedOrigin)
		e.x += dx
		e.y += dy
	}
	if e.hidden {
		// Not laid out: nor is what is inside it placed, whose scroll
		// offsets stay as they were for when it shows again.
		return
	}
	cx, cy := e.x, e.y
	if f := e.followX; f != nil {
		cx -= float32(f.followShift())
	}
	if e.scrolls() {
		// The content may no longer reach as far as the offset, as when a
		// page gives way to a shorter one, or the app asked for the end:
		// keep the offset within it.
		e.adoptScroll()
		s := e.st
		mx, my := e.maxScroll()
		if sx, sy := max(0, min(s.scrollX, mx)), max(0, min(s.scrollY, my)); sx != s.scrollX || sy != s.scrollY {
			s.beginMove(e.c.rt.frame)
			s.scrollTo(sx, sy)
		}
		if e.snap != SnapNone || s.snap != nil {
			// Where it rests, if it snaps (ScrollSnap).
			placeSnapper(e)
		}
		if t := e.track; t != nil {
			t.MaxX, t.MaxY = float32(mx), float32(my)
		}
		if s.movedIn(e.c.rt.frame) {
			// What was built read the old offset, as List's rows or the
			// app from its ScrollState: build the next frame with the new.
			e.c.rt.animating = true
		}
		cx -= float32(e.scrollLeft())
		cy -= float32(e.scrollTop() - e.scrollBase)
	}
	for ch := e.first; ch != nil; ch = ch.next {
		// A copy of an element leaving the flow stays where the flow was.
		if ch.flags&flagAbsolute != 0 && ch.leaving != 1 {
			place(ch, e.x, e.y)
		} else {
			place(ch, cx, cy)
		}
	}
}

// relative returns how far the insets of an element in flow move it from
// where the layout put it, against a content box cw×ch. Where both Left
// and Right are set, Left wins, or Right in an element laid out right to
// left, as in CSS.
func (e *node) relative(cw, ch float32) (dx, dy float32) {
	if e.sticky && e.flags&flagAbsolute == 0 {
		return 0, 0 // they hold it in its scroll container instead
	}
	left, lok := e.inset[3].resolve(base(cw))
	right, rok := e.inset[1].resolve(base(cw))
	if lok && !(rok && e.rtl()) {
		dx = left
	} else if rok {
		dx = -right
	}
	if v, ok := e.inset[0].resolve(base(ch)); ok {
		dy = v
	} else if v, ok := e.inset[2].resolve(base(ch)); ok {
		dy = -v
	}
	return dx, dy
}

// textParams returns how to lay out the element's text at a content width
// (0 for one line per paragraph).
func (e *node) textParams(width float32) text.Params {
	ts := e.resolvedText()
	style := text.Style{
		Family: ts.family, Size: ts.size, Weight: ts.weight, Italic: ts.italic, LineHeight: ts.lineHeight,
		LetterSpacing: ts.spacing, Features: ts.features, Lang: ts.lang, TabSize: ts.tabSize,
	}
	if ts.lineHeight > 0 {
		// A line box takes the whole points of its line height, as a line
		// box of WebKit does: 1.45 of 12 DIPs (17.4) is a line of 17.
		height := ts.lineHeight
		if !ts.fixedLine {
			height *= style.FontSize()
		}
		style.LineHeight = float32(math.Floor(float64(height)+1e-3)) / style.FontSize()
	}
	p := text.Params{Text: e.text, Width: width, MaxLines: e.maxLines, Style: style, Spans: e.textSpans(), NoWrap: e.noWrap, KeepAll: ts.keepAll, Balance: e.balance, Pretty: e.pretty, KeepSpaces: e.keepSpaces, Ellipsis: e.ellipsis, EllipsisStart: e.ellipsisStart, RTL: e.rtl()}
	switch {
	case ts.align == Center:
		p.Align = text.Center
	case e.rtl():
		// Lines start at the right of an element laid out right to left,
		// whatever they read, as in CSS, AppKit's cells and GTK's labels.
		// Left to right, a paragraph reading right to left starts at the
		// right, as Apple's guidelines align a paragraph by its language.
		p.Align = text.Right
		if ts.align == End {
			p.Align = text.Left
		}
	case ts.align == End:
		p.Align = text.End
	}
	return p
}

// resolvedText merges the text styles of the element and its ancestors.
func (e *node) resolvedText() textStyle {
	var out textStyle
	for p := e; p != nil && out.set != setAll; p = p.parent {
		t := &p.ts
		take := t.set &^ out.set
		if take == 0 {
			continue
		}
		if take&setFamily != 0 {
			out.family = t.family
		}
		if take&setSize != 0 {
			out.size = t.size
		}
		if take&setWeight != 0 {
			out.weight = t.weight
		}
		if take&setItalic != 0 {
			out.italic = t.italic
		}
		if take&setColor != 0 {
			out.color = t.color
		}
		if take&setLineHeight != 0 {
			out.lineHeight, out.fixedLine = t.lineHeight, t.fixedLine
		}
		if take&setAlign != 0 {
			out.align = t.align
		}
		if take&setUnderline != 0 {
			out.underline, out.wavy, out.solid = t.underline, t.wavy, t.solid
		}
		if take&setSpacing != 0 {
			out.spacing = t.spacing
		}
		if take&setFeatures != 0 {
			out.features = t.features
		}
		if take&setLang != 0 {
			out.lang = t.lang
		}
		if take&setStrike != 0 {
			out.strike = t.strike
		}
		if take&setDecoColor != 0 {
			out.decoColor = t.decoColor
		}
		if take&setDecoThick != 0 {
			out.decoThick = t.decoThick
		}
		if take&setDecoOffset != 0 {
			out.decoOffset = t.decoOffset
		}
		if take&setBackground != 0 {
			out.background = t.background
		}
		if take&setSelection != 0 {
			out.selection = t.selection
		}
		if take&setCaret != 0 {
			out.caret = t.caret
		}
		if take&setStroke != 0 {
			out.strokeWidth, out.strokeColor = t.strokeWidth, t.strokeColor
		}
		if take&setTabSize != 0 {
			out.tabSize = t.tabSize
		}
		if take&setKeepAll != 0 {
			out.keepAll = t.keepAll
		}
		if take&setShadow != 0 {
			out.shadow = t.shadow
		}
		out.set |= take
	}
	return out
}

// leafWidths returns the max-content and min-content widths of the
// element's own content (text, image, input), without padding.
func (e *node) leafWidths() (maxW, minW float32) {
	switch e.kind {
	case kindText:
		if e.text == "" {
			return 0, 0
		}
		// Measured once a frame: the layout asks for both widths a few
		// times.
		if !e.leafOK {
			e.leaf, e.leafOK = e.textWidths(), true
		}
		return e.leaf[0], e.leaf[1]
	case kindImage, kindIcon:
		// They keep their size where room is short, as text does.
		w, _ := e.intrinsicSize()
		return w, w
	case kindInput:
		return 200, 0
	}
	return 0, 0
}

// intrinsic returns the element's max-content or min-content width, its
// border box.
func intrinsic(e *node, maxContent bool) float32 {
	if e.form != nil {
		e.form.alignLabels()
	}
	if e.colFit != nil {
		e.colFit.apply()
	}
	if v, ok := e.width.resolve(-1); ok {
		return e.clampW(v, inf)
	}
	return intrinsicAt(e, -1, setHeight(e, -1), maxContent)
}

// intrinsicAt returns the max-content or min-content width, its border box, of an element without a Width that is high high, -1 when
// unknown, in a containing block cbH high.
func intrinsicAt(e *node, cbH, high float32, maxContent bool) float32 {
	if !maxContent && compressible(e) {
		return e.clampW(0, inf)
	}
	if e.aspect <= 0 || high < 0 {
		return e.clampW(ratioWidth(e, cbH, high, maxContent), inf)
	}
	w := ratioWidth(e, cbH, high, true)
	if autoMin(e, true) {
		w = max(w, ratioWidth(e, cbH, high, false))
	}
	return e.clampW(w, inf)
}

// compressible reports whether e is an image whose width is, at most, a percentage of what is around it, which its picture does not keep
// from getting narrower (CSS sizing §5.2.2).
func compressible(e *node) bool {
	return e.kind == kindImage && (e.width.u == unitPercent || e.maxW.set&boundPct != 0)
}

// autoMin reports whether the least width of e, or height, is the automatic one, that of its content: it has no minimum of its own, and
// does not scroll or clip that way.
func autoMin(e *node, width bool) bool {
	least, clip := e.minH, uint32(flagClipY)
	if width {
		least, clip = e.minW, flagClipX
	}
	return least.set == 0 && !e.scrolls() && e.flags&clip == 0
}

// ratioWidth returns the width of an element without a Width, before its minimum and maximum widths: its flex base size in a row. It is that
// of its content, except that an AspectRatio, as an image has, makes it from the height (CSS flexbox §9.2 and sizing §5.1): from high, the
// height it is known to have, or else from the one its content has by the ratio, where its limits, against a containing block cbH high,
// change that. high is -1 when unknown. The least of them, not maxContent, is for a box no less than that of its content (flexbox §4.5).
func ratioWidth(c *node, cbH, high float32, maxContent bool) float32 {
	known := c.aspect > 0 && high >= 0
	if known && (maxContent || c.kind != kindBox) {
		return high * c.aspect
	}
	w := contentWidth(c, maxContent)
	if c.aspect > 0 {
		if h := w / c.aspect; c.clampH(h, cbH) != h {
			w = c.clampH(h, cbH) * c.aspect
		}
	}
	if known {
		w = max(w, high*c.aspect)
	}
	return w
}

// contentWidth returns the max-content or min-content width of the
// element's content and padding, before its minimum and maximum widths.
func contentWidth(e *node, maxContent bool) float32 {
	if e.form != nil {
		e.form.alignLabels()
	}
	if e.colFit != nil {
		e.colFit.apply()
	}
	// Measured once a frame: each container measures its children, and
	// measuring them again for every container around them would take
	// as long as the tree is deep.
	i := b2i(!maxContent)
	if e.intrOK&(1<<i) != 0 {
		return e.intr[i]
	}
	w := measureIntrinsic(e, maxContent)
	e.intr[i] = w
	e.intrOK |= 1 << i
	return w
}

// forgetIntrinsic forgets the widths intrinsic measured of the element and
// of those around it, whose content it is, as what layout changes in it
// changes them: the rows a List builds, the labels a Form aligns.
func (e *node) forgetIntrinsic() {
	for p := e; p != nil && p.intrOK != 0; p = p.parent {
		p.intrOK = 0
		p.keepMeasured()
	}
}

// measureIntrinsic measures the max-content or min-content width of an
// element sized by its content.
func measureIntrinsic(e *node, maxContent bool) float32 {
	var w float32
	switch {
	case e.kind != kindBox:
		mx, mn := e.leafWidths()
		w = mn
		if maxContent {
			w = mx
		}
	case e.grid:
		w = gridIntrinsic(e, maxContent)
		if !maxContent && e.scrolls() {
			w = 0
		}
	default:
		n := 0
		// The height a Height gives a row, which its children stretch to.
		rowH, align := float32(-1), e.align
		if h := setHeight(e, -1); h >= 0 {
			rowH = max(h-e.padY(), 0)
		}
		if align == alignAuto {
			align = Stretch
		}
		// A toolbar's overflow button is chrome, not content: it shows only
		// when controls overflow, so it must not widen the toolbar when
		// everything fits. Skipping it here (rather than relying on its
		// collapsed state) also keeps the measured width stable across
		// frames, as the button collapses and reappears during layout.
		var more *node
		if e.overflow != nil {
			for ch := e.first; ch != nil; ch = ch.next {
				more = ch
			}
		}
		for ch := e.first; ch != nil; ch = ch.next {
			if ch == more || ch.flags&flagAbsolute != 0 || ch.hidden {
				continue
			}
			cw := intrinsic(ch, maxContent)
			if e.row {
				across := knownHeight(e, ch, rowH, align)
				if _, ok := ch.width.resolve(-1); !ok && ch.aspect > 0 && across >= 0 {
					cw = intrinsicAt(ch, rowH, across, maxContent)
				}
				// An item that cannot grow takes no more than its flex
				// base size, and one that cannot shrink no less (CSS
				// flexbox §9.9.1).
				// Neither goes below its minimum.
				if b, ok := ch.basis.resolve(-1); ok {
					b = ch.clampW(b, inf)
					if ch.grow == 0 {
						cw = max(min(cw, b), autoMinWidth(ch, across))
					}
					if ch.shrink == 0 {
						cw = max(cw, b)
					}
				}
			}
			cw += ch.marginX()
			if e.row && (maxContent || !e.wrap) {
				w += cw
				n++
			} else {
				w = max(w, cw)
			}
		}
		if e.row && n > 1 && (maxContent || !e.wrap) {
			w += e.gapX * float32(n-1)
		}
		if !maxContent && e.scrolls() {
			w = 0
		}
	}
	return w + e.padX() + e.intrinsicBar()
}

// autoMinWidth returns the least width of an item of a row whose width
// is not known, as flexLayout finds it: its minimum, or its content's
// min-content width unless it scrolls or clips sideways, no wider than
// its width. It is across high, -1 when unknown.
func autoMinWidth(c *node, across float32) float32 {
	if v, ok := c.minW.lower(-1); ok {
		return max(v, c.padX())
	}
	if c.scrolls() || c.flags&flagClipX != 0 || compressible(c) {
		return c.padX()
	}
	return max(c.clampW(leastMain(c, true, -1, -1, across), inf), c.padX())
}

// leastMain returns the content-based minimum size of an item along a row or a column, which has no minimum of its own and does not clip
// that way, as CSS has it (flexbox §4.5): the least size of its content, or its Width or Height where that is less. The container is main
// long and cross wide or high the other way, -1 or inf when unknown. The item is across wide or high that other way, -1 where that follows
// from its size along the container: an AspectRatio, as an image has, makes the least size of its content from it, no less for a box than
// what is in it takes. What an input shows is as wide as it is without a Width.
func leastMain(c *node, row bool, main, cross, across float32) float32 {
	size := c.height
	if row {
		size = c.width
	}
	set, ok := size.resolve(base(main))
	var least float32
	switch {
	case row:
		least = ratioWidth(c, cross, across, ok && c.kind == kindInput)
	case across < 0:
		least = measuredHeight(c, c.clampW(contentWidth(c, true), cross))
	case c.aspect > 0:
		least = across / c.aspect
		if c.kind == kindBox {
			least = max(least, measuredHeight(c, across))
		}
	default:
		least = measuredHeight(c, across)
	}
	if ok {
		return min(set, least)
	}
	return least
}

// fitWidth returns the width of an element sized by its content within
// avail DIPs, against a containing block cbW wide.
func fitWidth(e *node, avail, cbW float32) float32 {
	if v, ok := e.width.resolve(base(cbW)); ok {
		return e.clampW(v, cbW)
	}
	mx := intrinsic(e, true)
	if !finite(avail) {
		return e.clampW(mx, cbW)
	}
	mn := intrinsic(e, false)
	return e.clampW(min(mx, max(mn, avail)), cbW)
}

// heightAt returns the height of the element when it is w wide, against
// a containing block cbH high. A box whose AspectRatio gives it is no less
// high than its content (CSS sizing 4 §5.1.2).
func heightAt(e *node, w, cbH float32) float32 {
	h := naturalHeight(e, w, cbH)
	if e.aspect > 0 && e.kind == kindBox && setHeight(e, cbH) < 0 && autoMin(e, false) {
		h = max(h, measuredHeight(e, w))
	}
	return e.clampH(h, cbH)
}

// naturalHeight returns the height of the element when it is w wide,
// before its minimum and maximum heights: its flex base size in a column.
func naturalHeight(e *node, w, cbH float32) float32 {
	if v, ok := e.height.resolve(base(cbH)); ok {
		return v
	}
	if e.aspect > 0 {
		return w / e.aspect
	}
	return measuredHeight(e, w)
}

// measuredHeight returns the height of the element's content and padding
// when it is w wide, whatever its Height.
func measuredHeight(e *node, w float32) float32 {
	for i := 0; i < e.nmeasure; i++ {
		if m := e.measures[i]; m.availW == w {
			return m.h
		}
	}
	h := contentHeight(e, w-e.padX()) + e.padY()
	if e.nmeasure < len(e.measures) {
		e.measures[e.nmeasure] = measure{availW: w, h: h}
		e.nmeasure++
	}
	return h
}

// contentHeight returns the height the content takes in a content box cw
// wide.
func contentHeight(e *node, cw float32) float32 {
	switch e.kind {
	case kindText:
		return e.textLayout(max(cw, 1)).Height
	case kindImage, kindIcon:
		if w, h := e.intrinsicSize(); w > 0 {
			return cw * h / w
		}
		return 0
	case kindInput:
		return e.inputHeight(cw)
	}
	if f := e.list; f != nil && f.n > 0 {
		// A List is as high as all its rows, as far as the heights known
		// tell, whichever it built.
		s := f.s
		return float32(s.heights.top(f.n, float64(max(e.gapY, 0))) - float64(max(e.gapY, 0)))
	}
	if e.first == nil {
		return 0
	}
	_, h := boxLayout(e, cw, inf, false)
	return h
}

// boxLayout lays out the children of a box, with flexbox or as a grid.
func boxLayout(e *node, cw, ch float32, commit bool) (usedW, usedH float32) {
	if e.form != nil {
		e.form.alignLabels()
	}
	if e.colFit != nil {
		e.colFit.apply()
	}
	if e.grid {
		return gridLayout(e, cw, ch, commit)
	}
	return flexLayout(e, cw, ch, commit)
}

// layoutBox gives the element its size and lays out its content, as it
// did in the last frame when it can (layoutcache.go).
func layoutBox(e *node, w, h float32) {
	rt := e.c.rt
	rt.laySeq++
	e.laid = rt.laySeq
	if e.lay&layReuse != 0 {
		if r := &e.st.lay; r.sized && r.w == w && r.h == h && r.autoH == e.autoH {
			reuseBox(e, r)
			return
		}
	}
	start := rt.laySeq
	rt.computed++
	computeBox(e, w, h)
	if e.lay&layOwner != 0 {
		keepBox(e, w, h, start)
	}
}

// computeBox gives the element its size and lays out its content.
func computeBox(e *node, w, h float32) {
	e.w, e.h = w, h
	e.gutter = scrollGutter{}
	cw, ch := max(w-e.padX(), 0), max(h-e.padY(), 0)
	switch e.kind {
	case kindText:
		// Lists may build paragraphs while laying out, after the view's pass.
		e.prepareSelectable()
		e.tl = e.textLayout(max(cw, 1))
		if ed := e.st.editor; ed != nil && e.flags&flagSelectable != 0 {
			// Selectable text hit-tests and selects in what it shows.
			ed.layout = e.tl
			ed.originX, ed.originY = e.contentX(), e.contentY()
		}
		return
	case kindInput:
		e.layoutInput(cw, ch)
		return
	case kindImage, kindIcon:
		return
	}
	if e.list != nil {
		e.layoutList(w, h)
		e.keepBar()
		return
	}
	if e.overflow != nil {
		e.layoutToolbar(cw)
	}
	bar := float32(0)
	if e.scrolls() {
		bar = e.classicBarWidth()
		e.gutter.border = e.border
	}
	// The content box beside the classic bars of the directions that
	// overflow (classicscroll.go): laid out without bars, and again with
	// those that it overflows with, which stay.
	var uw, uh float32
	laidW, laidH := float32(-1), float32(-1)
	for {
		lw, lh := max(cw-e.gutter.v, 0), max(ch-e.gutter.h, 0)
		if lw != laidW || lh != laidH {
			// A bar across a direction the content does not scroll in
			// leaves it less room.
			uw, uh = boxLayout(e, lw, lh, true)
			laidW, laidH = lw, lh
			if e.flags&flagScrollX != 0 {
				uw = e.scrollOver(uw)
			}
		}
		if bar <= 0 {
			break
		}
		g := e.gutter
		// A bar across the other direction takes room from the view, and
		// may make the content overflow it.
		for range 2 {
			if e.flags&flagScrollY != 0 && g.v == 0 && overflows(uh+e.padY(), h, g.h) {
				g.v = bar
			}
			if e.flags&flagScrollX != 0 && g.h == 0 && overflows(uw+e.padX(), w, g.v) {
				g.h = bar
			}
		}
		if g == e.gutter {
			break
		}
		e.gutter = g
	}
	vw, vh := max(cw-e.gutter.v, 0), max(ch-e.gutter.h, 0)
	if e.gutter.v > 0 && e.rtl() {
		// Right of the vertical bar, on the left.
		for c := e.first; c != nil; c = c.next {
			if c.flags&flagAbsolute == 0 {
				c.x += e.gutter.v
			}
		}
	}
	if e.baselines {
		alignBaselines(e)
	}
	if e.scrolls() {
		// The bars' room, as far as the content scrolls past the view
		// beside them.
		e.contentW = float64(max(uw, vw) + e.padX() + e.gutter.v)
		e.contentH = float64(max(uh, vh) + e.padY() + e.gutter.h)
		e.keepBar()
	}
	layoutAbsolute(e)
}

// scrollOver returns how wide the content of e, laid out uw wide, is for it to scroll sideways over all that shows past its children too,
// as what is in them where they are narrower, as CSS's scrollable overflow. Where e starts at its right (fromRight) that is on the left,
// and the children move right to leave it room.
func (e *node) scrollOver(uw float32) float32 {
	left, right := e.border[3], uw+e.padX()-e.border[1]
	start, end := left, right
	for c := e.first; c != nil; c = c.next {
		if c.flags&flagAbsolute == 0 && !c.hidden {
			l, r := c.spreadX()
			left, right = min(left, c.x+l), max(right, c.x+r)
		}
	}
	if !e.fromRight() {
		return uw + right - end
	}
	if left < start {
		for c := e.first; c != nil; c = c.next {
			if c.flags&flagAbsolute == 0 {
				c.x += start - left
			}
		}
	}
	return uw + start - left
}

// spreadX returns where what shows of e starts and ends across, from the left of its box: its box, and what is in it past that, unless it
// clips.
func (e *node) spreadX() (left, right float32) {
	right = e.w
	if e.scrolls() || e.flags&flagClipX != 0 {
		return left, right
	}
	if e.kind == kindText {
		if e.tl != nil {
			for i := range e.tl.Lines {
				ln := &e.tl.Lines[i]
				left, right = min(left, e.contentX()+ln.X), max(right, e.contentX()+ln.X+ln.Width)
			}
		}
		return left, right
	}
	for c := e.first; c != nil; c = c.next {
		if c.flags&flagAbsolute == 0 && !c.hidden {
			l, r := c.spreadX()
			left, right = min(left, c.x+l), max(right, c.x+r)
		}
	}
	return left, right
}

type flexItem struct {
	e                    *node
	base, hyp            float32
	pad                  float32 // padding and border along the main axis
	minMain, maxMain     float32
	main, cross          float32
	violation            float32 // how far clamping moved main, resolving
	marginMain, marginCr float32
	// baseline is how far from the start of its margin box across the
	// line the baseline of an item aligned by its baseline (byBaseline)
	// is, and laidOut is set on those of a row, laid out to find theirs.
	baseline                float32
	frozen, byBase, laidOut bool
	line                    int
}

type flexLine struct {
	start, end int
	main       float32 // sum of outer main sizes and gaps
	cross      float32
	pos        float32 // where it starts across the container
	baseline   float32 // of the items aligned by their baselines, below its top
}

// flexScratch holds the items and lines of the flex containers being laid
// out, a nested container's after its parent's, reusing their memory
// frame after frame.
type flexScratch struct {
	items []flexItem
	lines []flexLine
}

// The margins of an item on the sides of its container's main and cross
// axes, by index into Element.margin: start (left or top) and end.
var (
	mainMargins  = [2][2]int{{0, 2}, {3, 1}} // [row] → start, end
	crossMargins = [2][2]int{{3, 1}, {0, 2}}
)

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// flexLayout lays out the in-flow children in a content box cw×ch (inf
// when unknown) and returns the size they take. With commit it gives them
// their boxes (relative to e) and lays them out in turn.
func flexLayout(e *node, cw, ch float32, commit bool) (usedW, usedH float32) {
	row := e.row
	mainSize, crossSize := ch, cw
	gap, crossGap := e.gapY, e.gapX
	if row {
		mainSize, crossSize = cw, ch
		gap, crossGap = e.gapX, e.gapY
	}
	align := e.align
	if align == alignAuto {
		align = Stretch
	}
	scratch := &e.c.rt.flex
	firstItem, firstLine := len(scratch.items), len(scratch.lines)
	baselines := align == Baseline // whether children align by their baselines
	defer func() {
		// Laid out again only when they change (layoutcache.go), the
		// items let go of their elements.
		clear(scratch.items[firstItem:])
		scratch.items, scratch.lines = scratch.items[:firstItem], scratch.lines[:firstLine]
	}()
	for c := e.first; c != nil; c = c.next {
		if c.flags&flagAbsolute != 0 || c.hidden {
			continue
		}
		it := flexItem{e: c}
		if row {
			it.marginMain, it.marginCr = c.marginX(), c.marginY()
		} else {
			it.marginMain, it.marginCr = c.marginY(), c.marginX()
		}
		// The flex base size. A percentage is of the main size where the container has one: a column as high as its content has none, even
		// where its minimum or maximum height gives it a size, and the percentages of its items, their bases, heights and least and most
		// heights, are its content's, as Chrome lays them out (flexbox 7.2.3). A row has one as wide as its content.
		main := base(mainSize)
		if !row && e.autoH {
			main = -1
		}
		if v, ok := c.basis.resolve(main); ok {
			it.base = v
		} else if row {
			if v, ok := c.width.resolve(base(cw)); ok {
				it.base = v
			} else {
				it.base = ratioWidth(c, ch, knownHeight(e, c, ch, align), true)
			}
		} else {
			if v, ok := c.height.resolve(main); ok {
				it.base = v
			} else {
				it.base = naturalHeight(c, crossOf(c, cw, align, e.wrap), sizeOrInf(main))
			}
		}
		// The automatic minimum is the content's, unless it scrolls or
		// clips that way. Measuring the content cannot see the main size
		// this container has, so a maximum that is a percentage of it does
		// not bind there: clamp the minimum by the maximum here, where the
		// main size the maximum resolved against is known. A minimum the
		// element asked for itself still wins over the maximum.
		it.minMain, it.maxMain = 0, inf
		if row {
			if v, ok := c.maxW.upper(base(cw)); ok {
				it.maxMain = v
			}
			if v, ok := c.minW.lower(base(cw)); ok {
				it.minMain = v
			} else if !c.scrolls() && c.flags&flagClipX == 0 {
				it.minMain = min(leastMain(c, true, cw, ch, knownHeight(e, c, ch, align)), it.maxMain)
			}
		} else {
			if v, ok := c.maxH.upper(main); ok {
				it.maxMain = v
			}
			if v, ok := c.minH.lower(main); ok {
				it.minMain = v
			} else if !c.scrolls() && c.flags&flagClipY == 0 {
				// Measured only where it counts: for an item as high as its
				// basis or its AspectRatio says, or asked to shrink.
				if c.basis.u != unitAuto || finite(ch) && c.shrink > 0 || c.aspect > 0 && c.kind == kindBox {
					across := float32(-1)
					if setHeight(c, ch) < 0 || !widthFollows(c, cw, align, e.wrap) {
						across = crossOf(c, cw, align, e.wrap)
					}
					it.minMain = min(leastMain(c, false, ch, cw, across), it.maxMain)
				}
			}
		}
		pad := c.padY()
		if row {
			pad = c.padX()
		}
		// No size along it goes below the padding and border, as in CSS.
		it.pad, it.base = pad, max(it.base, pad)
		it.minMain, it.maxMain = max(it.minMain, pad), max(it.maxMain, pad)
		it.hyp = max(it.minMain, min(it.base, it.maxMain))
		baselines = baselines || c.self == Baseline
		// After the child's measures, which lay out containers in it.
		scratch.items = append(scratch.items, it)
	}
	items := scratch.items[firstItem:]

	// Break into lines.
	if len(items) > 0 {
		cur := flexLine{}
		for i := range items {
			outer := items[i].hyp + items[i].marginMain
			if e.wrap && finite(mainSize) && i > cur.start && cur.main+gap+outer > mainSize {
				cur.end = i
				scratch.lines = append(scratch.lines, cur)
				cur = flexLine{start: i}
			}
			if i > cur.start {
				cur.main += gap
			}
			cur.main += outer
			items[i].line = len(scratch.lines) - firstLine
		}
		cur.end = len(items)
		scratch.lines = append(scratch.lines, cur)
	}
	lines := scratch.lines[firstLine:]

	// Resolve the flexible lengths of each line.
	for li := range lines {
		ln := &lines[li]
		its := items[ln.start:ln.end]
		for i := range its {
			its[i].main = its[i].hyp
		}
		if !finite(mainSize) {
			continue
		}
		gaps := gap * float32(len(its)-1)
		resolveFlexible(its, mainSize-gaps, ln.main-gaps < mainSize-gaps)
		ln.main = gaps
		for _, it := range its {
			ln.main += it.main + it.marginMain
		}
	}

	// Cross sizes: natural ones first, then stretched ones fill the line.
	for li := range lines {
		ln := &lines[li]
		for i := ln.start; i < ln.end; i++ {
			it := &items[i]
			c := it.e
			if row {
				it.cross = heightAt(c, it.main, ch)
			} else {
				if v, ok := c.width.resolve(base(cw)); ok {
					it.cross = c.clampW(v, cw)
				} else if stretches(c, align, false) && finite(cw) && !e.wrap {
					it.cross = c.clampW(cw-it.marginCr, cw)
				} else if widthFollows(c, cw, align, e.wrap) {
					it.cross = c.clampW(intrinsicAt(c, ch, it.main, true), cw)
				} else {
					it.cross = fitWidth(c, cw-it.marginCr, cw)
				}
			}
			ln.cross = max(ln.cross, it.cross+it.marginCr)
		}
		// The items aligned by their baselines line them up: the line
		// is as high as the highest baseline above and the deepest
		// descent below.
		// Across a column, their left edges are their baselines, as in
		// Chrome, even laid out right to left.
		ascent, descent := -inf, -inf
		for i := ln.start; i < ln.end && baselines; i++ {
			it := &items[i]
			c := it.e
			if !byBaseline(c, align, e) {
				continue
			}
			switch {
			case row:
				c.autoH = takesHeight(e, c, ch, align)
				layoutBox(c, it.main, it.cross)
				it.laidOut = true
				b, ok := boxBaseline(c)
				if !ok {
					b = it.cross
				}
				it.baseline = c.m(0) + b
			case e.rtl():
				it.baseline = c.m(1) + it.cross
			default:
				it.baseline = c.m(3)
			}
			it.byBase = true
			ascent = max(ascent, it.baseline)
			descent = max(descent, it.cross+it.marginCr-it.baseline)
		}
		if finite(-ascent) {
			ln.baseline = ascent
			ln.cross = max(ln.cross, ascent+descent)
		}
	}
	if len(lines) == 1 && finite(crossSize) && !e.wrap {
		lines[0].cross = crossSize
	}
	// The lines across the container, as AlignContent places them.
	var linesCross float32
	for li, ln := range lines {
		if li > 0 {
			linesCross += crossGap
		}
		linesCross += ln.cross
	}
	var crossStart, crossBetween float32
	if ac := e.alignContent; ac != alignAuto && finite(crossSize) && len(lines) > 0 && (e.wrap || len(lines) > 1) {
		free := crossSize - linesCross
		if ac == Stretch {
			if free > 0 {
				for li := range lines {
					lines[li].cross += free / float32(len(lines))
				}
				linesCross = crossSize
			}
		} else {
			crossStart, crossBetween = justifyOffsets(ac, max(free, 0), len(lines))
			if free < 0 && (ac == Center || ac == End) {
				crossStart, _ = justifyOffsets(ac, free, len(lines))
			}
		}
	}
	for li := range lines {
		ln := &lines[li]
		for i := ln.start; i < ln.end; i++ {
			it := &items[i]
			c := it.e
			if !stretches(c, align, row) {
				continue
			}
			if row {
				if _, ok := c.height.resolve(base(ch)); !ok {
					it.cross = c.clampH(ln.cross-it.marginCr, ch)
				}
			} else if _, ok := c.width.resolve(base(cw)); !ok {
				it.cross = c.clampW(ln.cross-it.marginCr, cw)
			}
		}
	}

	// The size the lines take.
	var usedMain float32
	for _, ln := range lines {
		usedMain = max(usedMain, ln.main)
	}
	usedCross := linesCross
	if row {
		usedW, usedH = usedMain, usedCross
	} else {
		usedW, usedH = usedCross, usedMain
	}
	if !commit {
		return usedW, usedH
	}

	// Place the items, along the main axis from its start (the right of a
	// reversed row, the bottom of a reversed column), and the lines across
	// it from theirs (the bottom of a row wrapping in reverse). Right to
	// left, a row starts at the right, as does a column across it.
	flipMain := e.reverse != (row && e.rtl())
	flipCross := e.wrapReverse != (!row && e.rtl())
	contentMain := mainSize
	if !finite(contentMain) {
		contentMain = usedMain
	}
	// Lines longer than the container go past its end, or, centered or
	// placed at the end, past its start too, as in CSS.
	starts := func(ln flexLine) float32 {
		if free := contentMain - ln.main; free < 0 && (e.justify == Center || e.justify == End) {
			pos, _ := justifyOffsets(e.justify, free, 1)
			return pos
		}
		return 0
	}
	viewMain := contentMain
	if e.scrollsMain() {
		// It scrolls as far as they go past the end: what is past the
		// start stays out of reach. Reversed items go from the end of all
		// it scrolls over.
		var reach float32
		for _, ln := range lines {
			reach = max(reach, starts(ln)+ln.main)
		}
		if row {
			usedW = reach
		} else {
			usedH = reach
		}
		viewMain = max(contentMain, reach)
	}
	contentCross := crossSize
	if !finite(contentCross) {
		contentCross = usedCross
	}
	r := b2i(row)
	ms, me := mainMargins[r][0], mainMargins[r][1]
	cs, ce := crossMargins[r][0], crossMargins[r][1]
	if flipMain {
		ms, me = me, ms
	}
	if flipCross {
		cs, ce = ce, cs
	}
	crossPos := crossStart
	var reach float32 // how far across the items go
	for _, ln := range lines {
		its := items[ln.start:ln.end]
		free := max(contentMain-ln.main, 0)
		// Automatic margins take the free space first.
		autos := 0
		for i := range its {
			autos += b2i(isAuto(its[i].e.margin[ms])) + b2i(isAuto(its[i].e.margin[me]))
		}
		pos, between := justifyOffsets(e.justify, free, len(its))
		auto := float32(0)
		if autos > 0 {
			pos, between, auto = 0, 0, free/float32(autos)
		} else if free == 0 {
			pos = starts(ln)
		}
		for i := range its {
			it := &its[i]
			c := it.e
			startM, endM := c.m(ms), c.m(me)
			if isAuto(c.margin[ms]) {
				startM = auto
			}
			if isAuto(c.margin[me]) {
				endM = auto
			}
			mainOff := pos + startM
			if flipMain {
				mainOff = viewMain - mainOff - it.main
			}
			var crossOff float32
			free := ln.cross - it.cross - it.marginCr
			switch autoS, autoE := isAuto(c.margin[cs]), isAuto(c.margin[ce]); {
			case autoS && autoE:
				crossOff = max(free, 0) / 2
			case autoS:
				crossOff = max(free, 0)
			case autoE:
			case it.byBase:
				crossOff = ln.baseline - it.baseline
			default:
				switch selfAlign(c, align) {
				case Center:
					crossOff = free / 2
				case End:
					crossOff = free
				}
			}
			crossOff += crossPos + c.m(cs)
			reach = max(reach, crossOff+it.cross+c.m(ce))
			if flipCross {
				crossOff = contentCross - crossOff - it.cross
			}
			c.autoH = takesHeight(e, c, ch, align)
			if row {
				c.x = e.contentX() + mainOff
				c.y = e.contentY() + crossOff
				if !it.laidOut {
					layoutBox(c, it.main, it.cross)
				}
			} else {
				c.x = e.contentX() + crossOff
				c.y = e.contentY() + mainOff
				layoutBox(c, it.cross, it.main)
			}
			dx, dy := c.relative(cw, ch)
			c.x += dx
			c.y += dy
			pos += startM + it.main + endM + gap + between
		}
		crossPos += ln.cross + crossGap + crossBetween
	}
	if row && e.flags&flagScrollY != 0 || !row && e.flags&flagScrollX != 0 {
		// Laid in its view, it scrolls as far as they go past it. Those
		// placed from the end go from the end of all it scrolls over.
		over := float32(0)
		if flipCross {
			over = max(reach-contentCross, 0)
		}
		if row {
			usedH = max(usedH, reach)
		} else {
			usedW = max(usedW, reach)
		}
		for i := range items {
			if c := items[i].e; row {
				c.y += over
			} else {
				c.x += over
			}
		}
	}
	return usedW, usedH
}

// crossOf returns the width a column child gets: stretched to the column
// or fitting its content. In a column that wraps, it fits its content, and
// stretches only to its line, as wide as the widest there.
func crossOf(c *node, cw float32, align Align, wrap bool) float32 {
	if v, ok := c.width.resolve(base(cw)); ok {
		return c.clampW(v, cw)
	}
	if stretches(c, align, false) && finite(cw) && !wrap {
		return c.clampW(cw-c.marginX(), cw)
	}
	return fitWidth(c, cw-c.marginX(), cw)
}

// widthFollows reports whether the width of a column child follows from its height, by its AspectRatio: it has no Width, and does not
// stretch to the column (crossOf).
func widthFollows(c *node, cw float32, align Align, wrap bool) bool {
	_, wide := c.width.resolve(base(cw))
	return c.aspect > 0 && !wide && !(stretches(c, align, false) && finite(cw) && !wrap)
}

// knownHeight returns the height a child of the row e has before its width is known, -1 without one: its Height's, or, stretching to the
// only line of a row whose content is ch high, that of the row. The height a row takes from its content is not known by then (autoH).
func knownHeight(e, c *node, ch float32, align Align) float32 {
	if h := setHeight(c, ch); h >= 0 {
		return h
	}
	if finite(ch) && ch >= 0 && !e.autoH && !e.wrap && stretches(c, align, true) {
		return c.clampH(ch-c.marginY(), ch)
	}
	return -1
}

// takesHeight reports whether the height of c, a child of e that has none of its own in a containing block cbH high, is that of its
// content (autoH), as CSS has it (flexbox §9.8): not where it stretches to its line or its grid area, nor along a column whose height is
// known, nor where its AspectRatio gives it.
func takesHeight(e, c *node, cbH float32, align Align) bool {
	if setHeight(c, cbH) >= 0 || c.aspect > 0 {
		return false
	}
	if e.row || e.grid {
		return !stretches(c, align, true)
	}
	return e.autoH
}

// setHeight returns the height the element's Height gives it against a containing block cbH high, -1 without one.
func setHeight(c *node, cbH float32) float32 {
	if v, ok := c.height.resolve(base(cbH)); ok {
		return c.clampH(v, cbH)
	}
	return -1
}

// stretches reports whether c stretches across the line of a row (or a
// column), as aligning by align asks, which icons do not, as they keep
// their size, nor elements with automatic margins across it.
func stretches(c *node, align Align, row bool) bool {
	m := crossMargins[b2i(row)]
	return selfAlign(c, align) == Stretch && c.kind != kindIcon && !isAuto(c.margin[m[0]]) && !isAuto(c.margin[m[1]])
}

// byBaseline reports whether c, a child of the row (or grid) e, lines up
// its baseline with its siblings', as aligning by align asks: not where
// automatic margins place it across, nor in a row wrapping in reverse,
// where Baseline is Start.
func byBaseline(c *node, align Align, e *node) bool {
	m := crossMargins[b2i(e.row && !e.grid)]
	if e.grid {
		m = [2]int{0, 2}
	}
	return selfAlign(c, align) == Baseline && !isAuto(c.margin[m[0]]) && !isAuto(c.margin[m[1]]) && !e.wrapReverse
}

// boxBaseline returns how far below the top of an element laid out its
// first baseline is, as CSS's: that of its first line of text, or that of
// its first child (in a row, of the first child aligned by its baseline),
// which a child without one takes from its bottom; false for an element
// with neither text nor children.
func boxBaseline(e *node) (float32, bool) {
	switch e.kind {
	case kindText:
		if e.tl != nil && len(e.tl.Lines) > 0 {
			return e.contentY() + e.tl.Lines[0].Baseline, true
		}
		return 0, false
	case kindInput:
		if ed := e.st.editor; ed != nil {
			if l := ed.firstLine(); l != nil {
				return ed.originY + l.Baseline, true
			}
		}
		return 0, false
	case kindImage, kindIcon:
		return 0, false
	}
	align := e.align
	if align == alignAuto {
		align = Stretch
	}
	var first *node
	for ch := e.first; ch != nil; ch = ch.next {
		if ch.flags&flagAbsolute != 0 || ch.hidden {
			continue
		}
		if first == nil {
			first = ch
		}
		if !e.row || e.grid {
			break
		}
		if byBaseline(ch, align, e) {
			first = ch
			break
		}
	}
	if first == nil {
		return 0, false
	}
	b, ok := boxBaseline(first)
	if !ok {
		b = first.h
	}
	return first.y + b, true
}

func selfAlign(c *node, align Align) Align {
	if c.self != alignAuto {
		return c.self
	}
	return align
}

// resolveFlexible grows or shrinks the items of a line to fill space,
// honoring their minimum and maximum sizes (CSS flexbox §9.7).
func resolveFlexible(its []flexItem, space float32, growing bool) {
	for i := range its {
		it := &its[i]
		it.frozen = false
		factor := it.e.grow
		if !growing {
			factor = it.e.shrink * it.inner()
		}
		if factor == 0 || (growing && it.base > it.hyp) || (!growing && it.base < it.hyp) {
			it.main, it.frozen = it.hyp, true
		}
	}
	for range its {
		free := space
		var sum float32
		for _, it := range its {
			if it.frozen {
				free -= it.main + it.marginMain
			} else {
				free -= it.base + it.marginMain
				if growing {
					sum += it.e.grow
				} else {
					sum += it.e.shrink * it.inner()
				}
			}
		}
		if sum == 0 {
			break
		}
		var violation float32
		for i := range its {
			it := &its[i]
			if it.frozen {
				continue
			}
			if growing {
				it.main = it.base + free*it.e.grow/sum
			} else {
				it.main = it.base + free*it.e.shrink*it.inner()/sum
			}
			clamped := max(it.minMain, min(it.main, it.maxMain))
			it.violation = clamped - it.main
			violation += it.violation
			it.main = clamped
		}
		if violation == 0 {
			break
		}
		// Freeze the items clamped the way the total moved: by their
		// minimums or by their maximums, the minimum winning where it is
		// the larger.
		for i := range its {
			it := &its[i]
			if !it.frozen && (violation > 0 && it.violation > 0 || violation < 0 && it.violation < 0) {
				it.frozen = true
			}
		}
	}
}

// inner returns the item's flex base size less its padding and border,
// which scales how much it shrinks (CSS flexbox §9.7).
func (it *flexItem) inner() float32 { return max(it.base-it.pad, 0) }

// justifyOffsets returns where the first item goes and the extra space
// between items.
func justifyOffsets(j Align, free float32, n int) (start, between float32) {
	switch j {
	case Center:
		return free / 2, 0
	case End:
		return free, 0
	case SpaceBetween:
		if n > 1 {
			return 0, free / float32(n-1)
		}
	case SpaceAround:
		if n > 0 {
			return free / float32(n) / 2, free / float32(n)
		}
	case SpaceEvenly:
		return free / float32(n+1), free / float32(n+1)
	}
	return 0, 0
}

// layoutAbsolute places the absolute children in the padding box. Right
// to left, as in CSS, one with neither Left nor Right goes to the right,
// and Right wins over Left where its width leaves no room for both.
func layoutAbsolute(e *node) {
	// The padding box, beside classic scroll bars.
	pw, ph := max(e.w-e.border[1]-e.border[3]-e.gutter.v, 0), max(e.h-e.border[0]-e.border[2]-e.gutter.h, 0)
	var gx float32
	if e.rtl() {
		gx = e.gutter.v
	}
	for c := e.first; c != nil; c = c.next {
		if c.flags&flagAbsolute == 0 || c.leaving != 0 || c.hidden {
			// Copies of elements leaving are placed by their transitions.
			continue
		}
		if c.attach != 0 {
			if c.popover != nil && c.popover.inHidden() {
				// Nowhere to attach to: it hides with its target.
				c.hidden = true
				continue
			}
			if c.popover != nil {
				attachTo(c, e, pw, ph)
			} else {
				attach(c, e, pw, ph)
			}
			continue
		}
		pw, ph := pw, ph
		var ox, oy float32
		if s := c.placeOn; s != nil {
			pw, ph = s.w, s.h
			ox, oy = s.x-e.border[3], s.y-e.border[0]
		}
		top, tok := c.inset[0].resolve(ph)
		right, rok := c.inset[1].resolve(pw)
		bottom, bok := c.inset[2].resolve(ph)
		left, lok := c.inset[3].resolve(pw)
		var w float32
		if v, ok := c.width.resolve(pw); ok {
			w = c.clampW(v, pw)
		} else if lok && rok {
			w = c.clampW(pw-left-right-c.marginX(), pw)
		} else {
			w = fitWidth(c, pw-c.marginX(), pw)
		}
		var h float32
		if v, ok := c.height.resolve(ph); ok {
			h = c.clampH(v, ph)
		} else if tok && bok {
			h = c.clampH(ph-top-bottom-c.marginY(), ph)
		} else {
			h = heightAt(c, w, ph)
		}
		x := left + c.m(3)
		rtl := c.rtl()
		if !lok && (rok || rtl) {
			x = pw - right - w - c.m(1)
		} else if lok && rok {
			// Automatic margins share the room left between the insets.
			free := pw - left - right - w - c.marginX()
			switch autoL, autoR := isAuto(c.margin[3]), isAuto(c.margin[1]); {
			case autoL && autoR:
				x += max(free, 0) / 2
			case autoL:
				x += max(free, 0)
			case !autoR && rtl:
				x += free
			}
		}
		y := top + c.m(0)
		if !tok && bok {
			y = ph - bottom - h - c.m(2)
		} else if tok && bok {
			free := ph - top - bottom - h - c.marginY()
			switch autoT, autoB := isAuto(c.margin[0]), isAuto(c.margin[2]); {
			case autoT && autoB:
				y += max(free, 0) / 2
			case autoT:
				y += max(free, 0)
			}
		}
		if c.placeOn == nil {
			ox += gx
		}
		c.x, c.y = e.border[3]+ox+x, e.border[0]+oy+y
		c.autoH = setHeight(c, ph) < 0 && c.aspect == 0 && !(tok && bok)
		layoutBox(c, w, h)
	}
}

// attachTo places c, a child of e whose padding box is pw×ph, attached to
// a point of the box of the element it is a popover of (AttachTo).
func attachTo(c, e *node, pw, ph float32) {
	var w float32
	if v, ok := c.width.resolve(pw); ok {
		w = c.clampW(v, pw)
	} else {
		w = fitWidth(c, pw, pw)
	}
	var h float32
	if v, ok := c.height.resolve(ph); ok {
		h = c.clampH(v, ph)
	} else {
		h = heightAt(c, w, ph)
	}
	t := laidOutVisualBox(c.popover)
	if c.flags&flagScrollY != 0 {
		_, ay, _, sy := c.attachFractions()
		h = min(h, roomAlong(t.Y, t.H, beside(ay, sy), c.m(0)+c.m(2), c.c.h, c.windowEdge()))
	}
	c.x, c.y = attachedAt(c, e, t, pw, ph, w, h)
	c.autoH = setHeight(c, ph) < 0 && c.aspect == 0
	layoutBox(c, w, h)
}

// reattach moves the elements of the overlay ov attached to others
// (AttachTo) to where those show in this frame, after transitions. It
// keeps their size and what is inside them, which transitions moved too,
// and the distance their own transition has them from their place, as an
// Enter's X and Y.
func reattach(ov *node) {
	pw, ph := ov.w-ov.border[1]-ov.border[3], ov.h-ov.border[0]-ov.border[2]
	for c := ov.first; c != nil; c = c.next {
		if c.popover == nil || c.attach == 0 || c.flags&flagAbsolute == 0 || c.leaving != 0 || c.hidden {
			continue
		}
		c.x, c.y = attachedAt(c, ov, laidOutVisualBox(c.popover), pw, ph, c.w, c.h)
		if r := ov.c.rt.trans[c.id]; r != nil && r.entering&movePos != 0 {
			c.x += r.shown.x - r.target.x
			c.y += r.shown.y - r.target.y
		}
	}
}

// attachedAt returns where c, w×h and a child of e whose padding box is
// pw×ph, goes relative to e, attached to t, the box of its target.
// It notes the anchors it puts together (AttachedAnchors), and puts the
// transform origin on the element's (AttachedOrigin).
func attachedAt(c, e *node, t Rect, pw, ph, w, h float32) (x, y float32) {
	ax, ay, sx, sy := c.attachFractions()
	edge := c.windowEdge()
	x, fx := alongTarget(t.X, t.W, ax, sx, w, c.m(3)-c.m(1), c.c.w, edge)
	y, fy := alongTarget(t.Y, t.H, ay, sy, h, c.m(0)-c.m(2), c.c.h, edge)
	c.placed, c.flips = c.attach.flipped(fx, fy), 0
	if fx {
		c.flips |= flipAcross
	}
	if fy {
		c.flips |= flipDown
	}
	if c.hasState() {
		c.st.placed, c.st.asked = c.placed, c.attach
	}
	if c.originAttached {
		if fx {
			sx = 1 - sx
		}
		if fy {
			sy = 1 - sy
		}
		c.originX, c.originY, c.originSet = sx, sy, true
	}
	dx, dy := c.relative(pw, ph)
	ox, oy := laidOutOrigin(e)
	return x + dx - ox, y + dy - oy
}

// attachFractions returns the points of its target's box and of its own
// that AttachTo puts together, as fractions of the boxes' sizes.
func (c *node) attachFractions() (ax, ay, sx, sy float32) {
	at, self := c.attach.anchors()
	at, self = at.physical(c.rtl()), self.physical(c.rtl())
	ax, ay = at.fractions()
	sx, sy = self.fractions()
	return ax, ay, sx, sy
}

// windowMargin keeps what overlays place apart from the window's edges,
// unless the element says otherwise (AttachEdgeMargin).
const windowMargin = 4

// windowEdge returns how far AttachTo keeps c from the window's edges.
func (c *node) windowEdge() float32 {
	if c.edgeMarginSet {
		return c.edgeMargin
	}
	return windowMargin
}

// roomAlong returns the most an element attached to target can be along
// an axis of the window, limit long, and stay in it, edge from its ends:
// the larger side of target for one placed beside it, else the window.
// One that scrolls, as a select's long list of options, is no longer.
func roomAlong(t0, tsize float32, beside bool, margins, limit, edge float32) float32 {
	room := limit - 2*edge - margins
	if beside {
		room = max(t0, limit-(t0+tsize)) - edge - margins
	}
	return max(room, 0)
}

// beside reports whether an element with its point at fraction self on
// its target's point at fraction at goes before or after the target.
func beside(at, self float32) bool { return at == 1 && self == 0 || at == 0 && self == 1 }

// alongTarget returns where an element size long goes along an axis of the
// window, limit long, with its point at fraction self on target's point at
// fraction at, moved by off: on the other side of target, or the other way
// along it, where that overflows the window, less edge at each end, less
// (flipped), then moved into it along target.
func alongTarget(t0, tsize, at, self, size, off, limit, edge float32) (p float32, flipped bool) {
	pos := func(at, self, off float32) float32 { return t0 + at*tsize - self*size + off }
	over := func(p float32) float32 {
		return max(0, edge-p) + max(0, p+size-(limit-edge))
	}
	p = pos(at, self, off)
	if over(p) > 0 {
		if q := pos(1-at, 1-self, -off); over(q) < over(p) {
			p, flipped = q, true
		}
	}
	if !beside(at, self) && over(p) > 0 {
		p = max(edge, min(p, limit-edge-size))
	}
	return p, flipped
}

// laidOutOrigin returns where place will put the box of an element laid
// out, in the window: its position and those of the elements around it,
// less the offsets of the scroll containers among them, and where sticky
// ones among them stick.
func laidOutOrigin(e *node) (x, y float32) {
	x, y = flowOrigin(e)
	if e.stuck() {
		dx, dy := e.stickyShift(x, y, laidOutOrigin)
		x += dx
		y += dy
	}
	return x, y
}

// flowOrigin returns where the flow puts an element laid out, in the
// window, as laidOutOrigin does, but for where it sticks itself.
func flowOrigin(e *node) (x, y float32) {
	p := e.parent
	if p == nil {
		return e.x, e.y
	}
	x, y = laidOutOrigin(p)
	if e.flags&flagAbsolute == 0 || e.leaving == 1 {
		if f := p.followX; f != nil {
			x -= float32(f.followShift())
		}
		if p.scrolls() {
			x -= float32(p.scrollLeft())
			y -= float32(p.scrollTop() - p.scrollBase)
		}
	}
	return x + e.x, y + e.y
}

// laidOutBox returns where place, or commit for an inline element, will
// put the box of an element of the frame, in the window, as its overlays
// are laid out; that of the last frame for one this frame did not build.
func laidOutBox(e *node) Rect {
	if e.st.seen != e.c.rt.frame || e.parent == nil {
		return e.Bounds()
	}
	if !e.isInline() {
		x, y := laidOutOrigin(e)
		return Rect{x, y, e.w, e.h}
	}
	// The box around its text in the paragraph's layout.
	start, end := e.runes[0], e.runes[1]
	para := e.parent
	for para.isInline() {
		start, end = start+para.runes[0], end+para.runes[0]
		para = para.parent
	}
	x, y := laidOutOrigin(para)
	x, y = x+para.contentX(), y+para.contentY()
	if para.tl == nil {
		return Rect{x, y, 0, 0}
	}
	var box Rect
	for i, r := range para.tl.Selection(start, end) {
		if f := (Rect{x + r.X, y + r.Y, r.W, r.H}); i == 0 {
			box = f
		} else {
			box = union(box, f)
		}
	}
	return box
}

// attach places c, attached to a point of the padding box of its parent e,
// pw×ph (Attach).
func attach(c, e *node, pw, ph float32) {
	var w float32
	if v, ok := c.width.resolve(pw); ok {
		w = c.clampW(v, pw)
	} else {
		w = fitWidth(c, pw, pw)
	}
	var h float32
	if v, ok := c.height.resolve(ph); ok {
		h = c.clampH(v, ph)
	} else {
		h = heightAt(c, w, ph)
	}
	at, self := c.attach.anchors()
	at, self = at.physical(c.rtl()), self.physical(c.rtl())
	ax, ay := at.fractions()
	sx, sy := self.fractions()
	dx, dy := c.relative(pw, ph)
	c.x = e.border[3] + ax*pw - sx*w + dx
	c.y = e.border[0] + ay*ph - sy*h + dy
	c.autoH = setHeight(c, ph) < 0 && c.aspect == 0
	layoutBox(c, w, h)
}

// Measure returns the size the element takes by its content, built this
// frame: its max-content width, at most width when width is finite and
// above 0, and its height at that width. Its own width and height, which
// a layout outside mygo writes from its rect, do not count, so a host
// measures an element that it then places at a fixed size (F2183).
func (e *node) Measure(width float32) (w, h float32) {
	saved := [2]length{e.width, e.height}
	e.width, e.height = length{}, length{}
	e.intrOK = 0
	e.nmeasure = 0
	w = e.clampW(contentWidth(e, true), inf)
	if width > 0 && finite(width) {
		w = min(w, width)
	}
	h = e.clampH(naturalHeight(e, w, inf), inf)
	e.width, e.height = saved[0], saved[1]
	e.intrOK = 0
	e.nmeasure = 0
	return w, h
}
