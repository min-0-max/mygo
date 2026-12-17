package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The cases of testdata/flex_chrome.json are laid out by Chrome, whose boxes the file keeps, and by this package, which has to give the
// same. Add a case without want and record it, with the path of Chrome, which runs headless:
//
//	MYGO_RECORD_CHROME="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" go test ./ui -run TestFlexChrome

type flexChromeFile struct {
	Chrome string            `json:"chrome"`
	Cases  []*flexChromeCase `json:"cases"`
}

// flexChromeCase is a container of 100 by 100 and its items.
type flexChromeCase struct {
	Name    string           `json:"name"`
	Column  bool             `json:"column,omitempty"`
	Scroll  bool             `json:"scroll,omitempty"` // along the direction of its items
	Reverse bool             `json:"reverse,omitempty"`
	RTL     bool             `json:"rtl,omitempty"`
	Wrap    bool             `json:"wrap,omitempty"`
	Justify string           `json:"justify,omitempty"`
	Gap     float32          `json:"gap,omitempty"`
	Padding float32          `json:"padding,omitempty"`
	Items   []flexChromeItem `json:"items"`
	Want    *flexChromeWant  `json:"want,omitempty"`
}

// flexChromeItem is an item, a column whose content is a box of a set size. Main and cross are along the container and across it.
type flexChromeItem struct {
	Count     int      `json:"count,omitempty"` // how many of it, 1 if unset
	Main      *float32 `json:"main,omitempty"`
	MainPct   *float32 `json:"mainPct,omitempty"`
	Cross     *float32 `json:"cross,omitempty"`
	Basis     *float32 `json:"basis,omitempty"`
	BasisPct  *float32 `json:"basisPct,omitempty"`
	Min       *float32 `json:"min,omitempty"`
	MinPct    *float32 `json:"minPct,omitempty"`
	Max       *float32 `json:"max,omitempty"`
	Grow      float32  `json:"grow,omitempty"`
	NoShrink  bool     `json:"noShrink,omitempty"`
	Clip      bool     `json:"clip,omitempty"`
	Padding   float32  `json:"padding,omitempty"`
	Content   float32  `json:"content,omitempty"`   // the size of its content along the container, which does not shrink
	Shrinking bool     `json:"shrinking,omitempty"` // its content is in a box in between that has the item's direction
}

// flexChromeWant is the start and the size of each item along the container and across it, as it stands before it is scrolled, and how far
// the container scrolls.
type flexChromeWant struct {
	Items  [][4]float32 `json:"items"`
	Scroll float32      `json:"scroll,omitempty"`
}

func (tc *flexChromeCase) each(fn func(it flexChromeItem)) {
	for _, it := range tc.Items {
		for range max(it.Count, 1) {
			fn(it)
		}
	}
}

const flexChromePath = "testdata/flex_chrome.json"

func TestFlexChrome(t *testing.T) {
	data, err := os.ReadFile(flexChromePath)
	if err != nil {
		t.Fatal(err)
	}
	var file flexChromeFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		t.Fatal(err)
	}
	if chrome := os.Getenv("MYGO_RECORD_CHROME"); chrome != "" {
		recordFlexChrome(t, chrome, &file)
	}
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.Want == nil {
				t.Fatal("Chrome has not laid it out: record it")
			}
			got := layFlexChrome(tc)
			same := len(got.Items) == len(tc.Want.Items) && nearChrome(got.Scroll, tc.Want.Scroll)
			for i := 0; same && i < len(got.Items); i++ {
				for k, v := range got.Items[i] {
					same = same && nearChrome(v, tc.Want.Items[i][k])
				}
			}
			if !same {
				t.Errorf("got  %v, scrolling by %v\nwant %v, scrolling by %v", got.Items, got.Scroll, tc.Want.Items, tc.Want.Scroll)
			}
		})
	}
}

// layFlexChrome lays the case out with this package.
func layFlexChrome(tc *flexChromeCase) flexChromeWant {
	var s ScrollState
	var items []*node
	set := func(v *float32, fn func(float32) *node) {
		if v != nil {
			fn(*v)
		}
	}
	tt := coreNewTester(func(c *context) {
		items = items[:0]
		var e *node
		switch {
		case tc.Scroll && tc.Column:
			e = coreScroll(c).TrackScroll(&s)
		case tc.Scroll:
			e = coreScrollHorizontal(c).TrackScroll(&s)
		case tc.Column:
			e = coreColumn(c)
		default:
			e = coreRow(c)
		}
		e.Size(100, 100).Gap(tc.Gap).Padding(tc.Padding).AlignItems(Stretch).AlignContent(Start)
		if tc.Reverse {
			e.Reverse()
		}
		if tc.RTL {
			e.Direction(RightToLeft)
		}
		if tc.Wrap {
			e.Wrap()
		}
		if tc.Justify != "" {
			e.Justify(map[string]Align{"center": Center, "flex-end": End, "space-between": SpaceBetween, "space-around": SpaceAround,
				"space-evenly": SpaceEvenly}[tc.Justify])
		}
		e.Children(func() {
			tc.each(func(it flexChromeItem) {
				b := coreColumn(c).Grow(it.Grow).Padding(it.Padding)
				// Grow sets a basis of 0, as flex: 1 does, and flex-grow does not.
				b.basis = length{u: unitAuto}
				items = append(items, b)
				set(it.Basis, b.Basis)
				set(it.BasisPct, b.BasisPercent)
				if tc.Column {
					set(it.Main, b.Height)
					set(it.MainPct, b.HeightPercent)
					set(it.Cross, b.Width)
					set(it.Min, b.MinHeight)
					set(it.MinPct, b.MinHeightPercent)
					set(it.Max, b.MaxHeight)
				} else {
					set(it.Main, b.Width)
					set(it.MainPct, b.WidthPercent)
					set(it.Cross, b.Height)
					set(it.Min, b.MinWidth)
					set(it.MinPct, b.MinWidthPercent)
					set(it.Max, b.MaxWidth)
				}
				if it.NoShrink {
					b.Shrink(0)
				}
				if it.Clip {
					b.Clip()
				}
				if it.Content > 0 {
					b.Children(func() {
						w, h := it.Content, float32(10)
						if tc.Column {
							w, h = h, w
						}
						if it.Shrinking {
							coreRow(c).Children(func() { coreBox(c).Size(w, h) })
							return
						}
						coreBox(c).Size(w, h).Shrink(0)
					})
				}
			})
		})
	}, 100, 100)
	tt.Frame()
	var got flexChromeWant
	for _, b := range items {
		box := [4]float32{b.x, b.w, b.y, b.h}
		if tc.Column {
			box = [4]float32{b.y, b.h, b.x, b.w}
		}
		got.Items = append(got.Items, box)
	}
	got.Scroll = s.MaxX + s.MaxY
	return got
}

// nearChrome reports whether a and b are the same length: Chrome lays out in 1/64 of a pixel, and the items of a line may each lose one.
func nearChrome(a, b float32) bool { return a-b < 0.04 && b-a < 0.04 }

// recordFlexChrome lays the cases out with Chrome, whose program is at path, and writes what it gives.
func recordFlexChrome(t *testing.T, path string, file *flexChromeFile) {
	t.Helper()
	var page strings.Builder
	page.WriteString(`<!doctype html><meta charset=utf-8><style>body{margin:0}*{box-sizing:border-box}
.c{display:flex;width:100px;height:100px;align-content:flex-start;scrollbar-width:none}.i,.r{display:flex;flex-direction:column}.r{flex-direction:row}</style>`)
	css := func(b *strings.Builder, name string, v *float32, unit string) {
		if v != nil {
			fmt.Fprintf(b, "%s:%v%s;", name, *v, unit)
		}
	}
	for _, tc := range file.Cases {
		main, cross, flow, over := "width", "height", "row", "overflow-x"
		if tc.Column {
			main, cross, flow, over = "height", "width", "column", "overflow-y"
		}
		if tc.Reverse {
			flow += "-reverse"
		}
		if tc.Wrap {
			flow += " wrap"
		}
		fmt.Fprintf(&page, `<div class=c style="flex-flow:%s;gap:%vpx;padding:%vpx;`, flow, tc.Gap, tc.Padding)
		if tc.Scroll {
			page.WriteString(over + ":auto;")
		}
		if tc.RTL {
			page.WriteString("direction:rtl;")
		}
		if tc.Justify != "" {
			page.WriteString("justify-content:" + tc.Justify)
		}
		page.WriteString(`">`)
		tc.each(func(it flexChromeItem) {
			fmt.Fprintf(&page, `<div class=i style="flex-grow:%v;padding:%vpx;`, it.Grow, it.Padding)
			css(&page, main, it.Main, "px")
			css(&page, main, it.MainPct, "%")
			css(&page, cross, it.Cross, "px")
			css(&page, "flex-basis", it.Basis, "px")
			css(&page, "flex-basis", it.BasisPct, "%")
			css(&page, "min-"+main, it.Min, "px")
			css(&page, "min-"+main, it.MinPct, "%")
			css(&page, "max-"+main, it.Max, "px")
			if it.NoShrink {
				page.WriteString("flex-shrink:0;")
			}
			if it.Clip {
				page.WriteString("overflow:hidden;")
			}
			page.WriteString(`">`)
			if it.Content > 0 {
				content := fmt.Sprintf(`<div style="%s:%vpx;%s:10px;`, main, it.Content, cross)
				if it.Shrinking {
					content = `<div class=r>` + content + `"></div></div>`
				} else {
					content += `flex-shrink:0"></div>`
				}
				page.WriteString(content)
			}
			page.WriteString(`</div>`)
		})
		page.WriteString("</div>\n")
	}
	page.WriteString(`<script>
const round = v => Math.floor(v * 100 + 0.5) / 100
const out = [...document.querySelectorAll('.c')].map(c => {
	const o = c.getBoundingClientRect(), column = getComputedStyle(c).flexDirection.startsWith('column')
	const items = [...c.children].map(i => {
		const r = i.getBoundingClientRect(), x = [round(r.x - o.x), round(r.width)], y = [round(r.y - o.y), round(r.height)]
		return column ? [...y, ...x] : [...x, ...y]
	})
	let scroll = 0
	if (getComputedStyle(c)[column ? 'overflowY' : 'overflowX'] === 'auto') {
		c.scrollTo(-1e6, -1e6)
		const least = column ? c.scrollTop : c.scrollLeft
		c.scrollTo(1e6, 1e6)
		scroll = round((column ? c.scrollTop : c.scrollLeft) - least)
	}
	return {items, scroll}
})
document.title = 'done'
document.body.innerHTML = '<pre id=out>' + JSON.stringify(out) + '</pre>'
</script>`)
	dir := t.TempDir()
	name := filepath.Join(dir, "page.html")
	if err := os.WriteFile(name, []byte(page.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	version, err := exec.Command(path, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	dom, err := exec.Command(path, "--headless", "--use-mock-keychain", "--password-store=basic", "--no-first-run", "--disable-gpu",
		"--force-device-scale-factor=1", "--user-data-dir="+filepath.Join(dir, "profile"), "--dump-dom", "file://"+name).Output()
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`<pre id="out">(.*)</pre>`).FindSubmatch(dom)
	if m == nil {
		t.Fatalf("no boxes in the page Chrome gave:\n%s", dom)
	}
	var wants []*flexChromeWant
	if err := json.Unmarshal(m[1], &wants); err != nil || len(wants) != len(file.Cases) {
		t.Fatalf("%d cases for %d: %v", len(wants), len(file.Cases), err)
	}
	file.Chrome = strings.TrimSpace(string(version))
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n\"chrome\": %q,\n\"cases\": [\n", file.Chrome)
	for i, tc := range file.Cases {
		tc.Want = wants[i]
		line, err := json.Marshal(tc)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		if i < len(file.Cases)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("]\n}\n")
	if err := os.WriteFile(flexChromePath, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// An input keeps its Width in a row, as what it shows is that wide, and shrinks from its Height to its line in a column: Chrome gives two
// inputs 80 wide in a row of 100 80 each, and two 80 high in a column of 100 50 each.
func TestFlexInputMinimum(t *testing.T) {
	text := [2]string{}
	var wide, high [2]*node
	coreNewTester(func(c *context) {
		coreRow(c).Width(100).AlignItems(Start).Children(func() {
			for i := range wide {
				wide[i] = coreTextInput(c, &text[i]).Width(80)
			}
		})
		coreColumn(c).Size(100, 100).Shrink(0).Children(func() {
			for i := range high {
				high[i] = coreTextInput(c, &text[i]).Height(80)
			}
		})
	}, 100, 300)
	for i := range wide {
		if wide[i].w != 80 || high[i].h != 50 {
			t.Errorf("input %d is %v wide in the row and %v high in the column, want 80 and 50", i, wide[i].w, high[i].h)
		}
	}
}

// What has an AspectRatio makes the least size of its content along the container from its size across it. The boxes are those Chrome gives
// each of two images of 70 by 70, and of two empty boxes with aspect-ratio: 1, in a container of 100 by 100.
func TestFlexRatioMinimum(t *testing.T) {
	picture := NewBitmap(image.NewRGBA(image.Rect(0, 0, 70, 70)))
	for _, tc := range []struct {
		row        bool
		w, h       float32 // 0 if unset
		start      bool    // does not stretch
		image, box [2]float32
	}{
		{h: 80, start: true, image: [2]float32{70, 70}, box: [2]float32{50, 50}},
		{h: 60, start: true, image: [2]float32{60, 60}, box: [2]float32{50, 50}},
		{h: 80, image: [2]float32{100, 80}, box: [2]float32{100, 80}},
		{w: 40, h: 80, image: [2]float32{40, 50}, box: [2]float32{40, 50}},
		{w: 40, h: 60, image: [2]float32{40, 50}, box: [2]float32{40, 50}},
		{w: 60, h: 80, image: [2]float32{60, 60}, box: [2]float32{60, 60}},
		{w: 90, h: 80, image: [2]float32{90, 80}, box: [2]float32{90, 80}},
		{w: 80, image: [2]float32{80, 80}, box: [2]float32{80, 80}},
		{row: true, w: 80, h: 40, image: [2]float32{50, 40}, box: [2]float32{50, 40}},
		{row: true, w: 80, h: 60, image: [2]float32{60, 60}, box: [2]float32{60, 60}},
		{row: true, w: 80, h: 90, image: [2]float32{80, 90}, box: [2]float32{80, 90}},
		{row: true, w: 60, h: 80, image: [2]float32{60, 80}, box: [2]float32{60, 80}},
		{row: true, w: 80, start: true, image: [2]float32{70, 70}, box: [2]float32{50, 50}},
	} {
		lay := func(item func(c *context) *node) (items [2]*node) {
			coreNewTester(func(c *context) {
				e := coreColumn(c)
				if tc.row {
					e = coreRow(c)
				}
				e.Size(100, 100).AlignItems(Stretch).Children(func() {
					for i := range items {
						b := item(c)
						if tc.w > 0 {
							b.Width(tc.w)
						}
						if tc.h > 0 {
							b.Height(tc.h)
						}
						if tc.start {
							b.AlignSelf(Start)
						}
						items[i] = b
					}
				})
			}, 200, 200)
			return items
		}
		images := lay(func(c *context) *node { return coreImage(c, picture) })
		boxes := lay(func(c *context) *node { return coreBox(c).AspectRatio(1) })
		for i := range images {
			if got := [2]float32{images[i].w, images[i].h}; got != tc.image {
				t.Errorf("%+v: image %d is %v, want %v", tc, i, got, tc.image)
			}
			if got := [2]float32{boxes[i].w, boxes[i].h}; got != tc.box {
				t.Errorf("%+v: box %d is %v, want %v", tc, i, got, tc.box)
			}
		}
	}
}

// Items whose AspectRatio sizes them from the side that is known, against the sizes Chrome 159 gives the same items: 70×70 images, empty
// boxes of AspectRatio 1, and 80×40 images and boxes of AspectRatio 2 where wide. Each container is 100×100, unless it is auto, as high as
// its tallest item, an empty box 100 high beside the one item.
func TestFlexRatioBase(t *testing.T) {
	square := NewBitmap(image.NewRGBA(image.Rect(0, 0, 70, 70)))
	wide := NewBitmap(image.NewRGBA(image.Rect(0, 0, 80, 40)))
	row := func(c *context) *node { return coreRow(c).Size(100, 100) }
	column := func(c *context) *node { return coreColumn(c).Size(100, 100) }
	auto := func(c *context) *node { return coreRow(c).Width(100) }
	start := func(e *node) { e.AlignSelf(Start) }
	none := func(e *node) {}
	for _, tc := range []struct {
		name       string
		box        func(c *context) *node
		item       func(e *node)
		n          int
		wide, auto bool
		image, div [2]float32
	}{
		{name: "row, height 40", box: row, item: func(e *node) { e.Height(40) }, image: [2]float32{40, 40}, div: [2]float32{40, 40}},
		{name: "row, height 80", box: row, item: func(e *node) { e.Height(80) }, image: [2]float32{80, 80}, div: [2]float32{80, 80}},
		{name: "row, width 80", box: row, item: func(e *node) { e.Width(80) }, image: [2]float32{80, 100}, div: [2]float32{80, 100}},
		{name: "row, no size", box: row, item: none, image: [2]float32{100, 100}, div: [2]float32{100, 100}},
		{name: "row, height 40, at the start", box: row, item: func(e *node) { e.Height(40).AlignSelf(Start) }, image: [2]float32{40, 40}, div: [2]float32{40, 40}},
		{name: "row, half as high", box: row, item: func(e *node) { e.HeightPercent(50) }, image: [2]float32{50, 50}, div: [2]float32{50, 50}},
		{name: "row, wide, height 20", box: row, wide: true, item: func(e *node) { e.Height(20) }, image: [2]float32{40, 20}, div: [2]float32{40, 20}},
		{name: "row, wide, no size", box: row, wide: true, item: none, image: [2]float32{200, 100}, div: [2]float32{200, 100}},
		{name: "row, at most 30 high", box: row, item: func(e *node) { e.MaxHeight(30) }, image: [2]float32{30, 30}, div: [2]float32{30, 30}},
		{name: "row, height 40, at least 60", box: row, item: func(e *node) { e.Height(40).MinHeight(60) }, image: [2]float32{60, 60}, div: [2]float32{60, 60}},
		{name: "row, height 80, at most 30 wide", box: row, item: func(e *node) { e.Height(80).MaxWidth(30) }, image: [2]float32{30, 80}, div: [2]float32{30, 80}},
		{name: "row, height 80, no least width", box: row, item: func(e *node) { e.Height(80).MinWidth(0) }, image: [2]float32{50, 80}, div: [2]float32{50, 80}},
		{name: "row, no size, no least width", box: row, item: func(e *node) { e.MinWidth(0) }, image: [2]float32{50, 100}, div: [2]float32{50, 100}},
		{name: "row, height 40, growing", box: row, item: func(e *node) { e.Height(40).Grow(1) }, image: [2]float32{50, 40}, div: [2]float32{50, 40}},
		{name: "row, height 40, basis 10", box: row, item: func(e *node) { e.Height(40).Basis(10) }, image: [2]float32{40, 40}, div: [2]float32{40, 40}},
		{name: "row, margins", box: row, item: func(e *node) { e.MarginY(10) }, image: [2]float32{80, 80}, div: [2]float32{80, 80}},
		{name: "row, height 80, padding", box: row, item: func(e *node) { e.Height(80).Padding(10) }, image: [2]float32{80, 80}, div: [2]float32{80, 80}},
		{name: "wrapping row, height 80", box: func(c *context) *node { return row(c).Wrap() }, item: func(e *node) { e.Height(80) }, image: [2]float32{80, 80}, div: [2]float32{80, 80}},
		{name: "wrapping row, no size", box: func(c *context) *node { return row(c).Wrap() }, item: none, image: [2]float32{70, 70}, div: [2]float32{0, 0}},
		{name: "padded row", box: func(c *context) *node { return row(c).Padding(10) }, n: 1, item: none, image: [2]float32{80, 80}, div: [2]float32{80, 80}},
		{name: "row of automatic height", box: auto, auto: true, item: none, image: [2]float32{70, 100}, div: [2]float32{0, 100}},
		{name: "row of automatic height, width 40", box: auto, auto: true, item: func(e *node) { e.Width(40) }, image: [2]float32{40, 100}, div: [2]float32{40, 100}},

		{name: "column, width 40", box: column, item: func(e *node) { e.Width(40) }, image: [2]float32{40, 40}, div: [2]float32{40, 40}},
		{name: "column, width 80", box: column, item: func(e *node) { e.Width(80) }, image: [2]float32{80, 80}, div: [2]float32{80, 80}},
		{name: "column, height 80", box: column, item: func(e *node) { e.Height(80) }, image: [2]float32{100, 80}, div: [2]float32{100, 80}},
		{name: "column, height 40", box: column, item: func(e *node) { e.Height(40) }, image: [2]float32{100, 40}, div: [2]float32{100, 40}},
		{name: "column, no size", box: column, item: none, image: [2]float32{100, 100}, div: [2]float32{100, 100}},
		{name: "column, height 40, at the start", box: column, item: func(e *node) { e.Height(40).AlignSelf(Start) }, image: [2]float32{40, 40}, div: [2]float32{40, 40}},
		{name: "column, wide, width 40", box: column, wide: true, item: func(e *node) { e.Width(40) }, image: [2]float32{40, 20}, div: [2]float32{40, 20}},
		{name: "column, wide, height 30, at the start", box: column, wide: true, item: func(e *node) { e.Height(30).AlignSelf(Start) }, image: [2]float32{60, 30}, div: [2]float32{60, 30}},
		{name: "column, at most 30 wide", box: column, item: func(e *node) { e.MaxWidth(30) }, image: [2]float32{30, 30}, div: [2]float32{30, 30}},
		{name: "column, height 80, at most 30 wide, at the start", box: column, item: func(e *node) { e.Height(80).MaxWidth(30).AlignSelf(Start) }, image: [2]float32{30, 50}, div: [2]float32{30, 50}},
		{name: "column, width 40, growing", box: column, item: func(e *node) { e.Width(40).Grow(1) }, image: [2]float32{40, 50}, div: [2]float32{40, 50}},
		{name: "column, growing, at the start", box: column, n: 1, item: func(e *node) { e.Grow(1).AlignSelf(Start) }, image: [2]float32{100, 100}, div: [2]float32{100, 100}},
		{name: "column, at most 30 high, at the start", box: column, item: func(e *node) { e.MaxHeight(30).AlignSelf(Start) }, image: [2]float32{30, 30}, div: [2]float32{0, 0}},
		{name: "column, at least 90 high, at the start", box: column, item: func(e *node) { e.MinHeight(90).AlignSelf(Start) }, image: [2]float32{90, 90}, div: [2]float32{90, 90}},
		{name: "wrapping column, height 80", box: func(c *context) *node { return column(c).Wrap() }, item: func(e *node) { e.Height(80) }, image: [2]float32{80, 80}, div: [2]float32{80, 80}},
		{name: "wrapping column, width 40", box: func(c *context) *node { return column(c).Wrap() }, item: func(e *node) { e.Width(40) }, image: [2]float32{40, 40}, div: [2]float32{40, 40}},

		{name: "row, at most 30 high, at the start", box: row, item: func(e *node) { e.MaxHeight(30).AlignSelf(Start) }, image: [2]float32{30, 30}, div: [2]float32{0, 0}},
		{name: "row, at the start", box: row, item: start, image: [2]float32{70, 70}, div: [2]float32{0, 0}},
		{name: "row, basis 30, at the start", box: row, item: func(e *node) { e.Basis(30).AlignSelf(Start) }, image: [2]float32{70, 70}, div: [2]float32{30, 30}},
		{name: "column, at the start", box: column, item: start, image: [2]float32{70, 70}, div: [2]float32{0, 0}},
	} {
		for _, kind := range []string{"image", "box"} {
			n, want := tc.n, tc.image
			if n == 0 {
				n = 2
			}
			if tc.auto {
				n = 1
			}
			if kind == "box" {
				want = tc.div
			}
			var items []*node
			coreNewTester(func(c *context) {
				items = items[:0]
				coreRow(c).Size(100, 100).AlignItems(Start).Children(func() {
					tc.box(c).AlignItems(Stretch).Children(func() {
						if tc.auto {
							coreBox(c).Size(10, 100).Shrink(0)
						}
						for range n {
							var e *node
							switch {
							case kind == "image" && tc.wide:
								e = coreImage(c, wide)
							case kind == "image":
								e = coreImage(c, square)
							case tc.wide:
								e = coreBox(c).AspectRatio(2)
							default:
								e = coreBox(c).AspectRatio(1)
							}
							tc.item(e)
							items = append(items, e)
						}
					})
				})
			}, 200, 200)
			for i, e := range items {
				if !nearChrome(e.w, want[0]) || !nearChrome(e.h, want[1]) {
					t.Errorf("%s: %s %d is %v×%v, want %v×%v", tc.name, kind, i, e.w, e.h, want[0], want[1])
				}
			}
		}
	}
}

// The sizes Chrome 159 gives such items inside containers sized by their content, or whose height CSS takes as known, or not.
func TestFlexRatioNested(t *testing.T) {
	square := NewBitmap(image.NewRGBA(image.Rect(0, 0, 70, 70)))
	var item, box *node
	tall := func(c *context) { coreBox(c).Size(10, 100).Shrink(0) }
	picture := func(c *context) *node { item = coreImage(c, square); return item }
	content := func(c *context, w, h float32) *node {
		item = coreBox(c).AspectRatio(1).Children(func() { coreBox(c).Size(w, h).Shrink(0) })
		return item
	}
	for _, tc := range []struct {
		name      string
		build     func(c *context)
		item, box [2]float32 // box is left out where 0
	}{
		{"a row as wide as its images, 40 high", func(c *context) {
			box = coreRow(c).AlignItems(Stretch).Children(func() { picture(c).Height(40); picture(c).Height(40) })
		}, [2]float32{40, 40}, [2]float32{80, 40}},
		{"a row 40 high, as wide as its images", func(c *context) {
			box = coreRow(c).Height(40).AlignItems(Stretch).Children(func() { picture(c); picture(c) })
		}, [2]float32{40, 40}, [2]float32{80, 40}},
		{"a padded row 60 high, as wide as its images", func(c *context) {
			box = coreRow(c).Height(60).Padding(10).AlignItems(Stretch).Children(func() { picture(c); picture(c) })
		}, [2]float32{40, 40}, [2]float32{100, 60}},
		{"a row 40 high, its images at most 30", func(c *context) {
			box = coreRow(c).Height(40).AlignItems(Stretch).Children(func() { picture(c).MaxHeight(30); picture(c).MaxHeight(30) })
		}, [2]float32{30, 30}, [2]float32{60, 40}},
		{"a row as wide as its images, at least 60 high", func(c *context) {
			box = coreRow(c).AlignItems(Stretch).Children(func() { picture(c).Height(40).MinHeight(60); picture(c).Height(40).MinHeight(60) })
		}, [2]float32{60, 60}, [2]float32{120, 60}},
		{"a column as wide as its images, 40 high", func(c *context) {
			box = coreColumn(c).Children(func() { picture(c).Height(40); picture(c).Height(40) })
		}, [2]float32{40, 40}, [2]float32{40, 80}},
		{"a column as wide as its images, at most 30 high", func(c *context) {
			box = coreColumn(c).Children(func() { picture(c).MaxHeight(30); picture(c).MaxHeight(30) })
		}, [2]float32{30, 30}, [2]float32{30, 60}},

		{"a row stretched to a row", func(c *context) {
			coreRow(c).Height(100).AlignItems(Stretch).Children(func() {
				coreRow(c).Width(100).AlignItems(Stretch).Children(func() { tall(c); picture(c) })
			})
		}, [2]float32{100, 100}, [2]float32{}},
		{"a row of a column of known height", func(c *context) {
			coreColumn(c).Size(100, 200).Children(func() {
				coreRow(c).Width(100).Shrink(0).AlignItems(Stretch).Children(func() { tall(c); picture(c) })
			})
		}, [2]float32{100, 100}, [2]float32{}},
		{"a row of a column of automatic height", func(c *context) {
			coreColumn(c).Width(100).Children(func() {
				coreRow(c).Width(100).AlignItems(Stretch).Children(func() { tall(c); picture(c) })
			})
		}, [2]float32{70, 100}, [2]float32{}},
		{"a row stretched to a row of automatic height", func(c *context) {
			coreColumn(c).Width(100).Children(func() {
				coreRow(c).AlignItems(Stretch).Children(func() {
					coreRow(c).Width(100).AlignItems(Stretch).Children(func() { tall(c); picture(c) })
				})
			})
		}, [2]float32{100, 100}, [2]float32{}},
		{"a row of a grid", func(c *context) {
			coreGrid(c).Width(100).Children(func() {
				coreRow(c).Width(100).AlignItems(Stretch).Children(func() { tall(c); picture(c) })
			})
		}, [2]float32{100, 100}, [2]float32{}},

		{"a box 40 high with wider content, in a row", func(c *context) {
			coreRow(c).Size(100, 100).AlignItems(Stretch).Children(func() { content(c, 90, 10).Height(40); content(c, 90, 10).Height(40) })
		}, [2]float32{90, 40}, [2]float32{}},
		{"a box 80×40 with wider content, in a row", func(c *context) {
			coreRow(c).Size(100, 100).AlignItems(Stretch).Children(func() { content(c, 90, 10).Size(80, 40); content(c, 90, 10).Size(80, 40) })
		}, [2]float32{80, 40}, [2]float32{}},
		{"a box stretched to a row, with content", func(c *context) {
			coreRow(c).Size(100, 100).AlignItems(Stretch).Children(func() { content(c, 30, 10); content(c, 30, 10) })
		}, [2]float32{100, 100}, [2]float32{}},
		{"a box 40 high with wider content, in a column", func(c *context) {
			coreColumn(c).Size(100, 100).AlignItems(Start).Children(func() { content(c, 90, 10).Height(40); content(c, 90, 10).Height(40) })
		}, [2]float32{90, 40}, [2]float32{}},
	} {
		coreNewTester(func(c *context) {
			// Its child is as high as its content.
			coreRow(c).Size(300, 300).AlignItems(Start).Children(func() { tc.build(c) })
		}, 400, 400)
		if !nearChrome(item.w, tc.item[0]) || !nearChrome(item.h, tc.item[1]) {
			t.Errorf("%s: the item is %v×%v, want %v×%v", tc.name, item.w, item.h, tc.item[0], tc.item[1])
		}
		if tc.box[0] > 0 && (!nearChrome(box.w, tc.box[0]) || !nearChrome(box.h, tc.box[1])) {
			t.Errorf("%s: the container is %v×%v, want %v×%v", tc.name, box.w, box.h, tc.box[0], tc.box[1])
		}
	}
}

// The least sizes Chrome 159 gives images, which are those of their pictures, and boxes with an AspectRatio, which are those of their
// content, and the sizes it gives images across a row that scrolls down. The pictures are 70×70 and the ratios 1.
func TestFlexRatioAutoMinimum(t *testing.T) {
	square := NewBitmap(image.NewRGBA(image.Rect(0, 0, 70, 70)))
	var items []*node
	add := func(e *node) *node { items = append(items, e); return e }
	picture := func(c *context) *node { return add(coreImage(c, square)) }
	start := func(c *context) *node { return picture(c).AlignSelf(Start) }
	content := func(c *context, w, h float32) *node {
		return add(coreBox(c).AspectRatio(1).Children(func() { coreBox(c).Size(w, h).Shrink(0) }))
	}
	plain := func(c *context) *node { return add(coreBox(c)) }
	row := func(c *context) *node { return coreRow(c).Size(100, 100).AlignItems(Stretch) }
	column := func(c *context) *node { return coreColumn(c).Size(100, 100) }
	down := func(c *context) *node {
		return coreScroll(c).Row().Size(100, 100).AlignItems(Stretch).Scrollbars(false)
	}
	for _, tc := range []struct {
		name  string
		build func(c *context)
		want  [][2]float32
	}{
		{"images in a row, 80 wide", func(c *context) {
			row(c).Children(func() { start(c).Width(80); start(c).Width(80) })
		}, [][2]float32{{70, 70}, {70, 70}}},
		{"images in a row, at most as wide", func(c *context) {
			row(c).Children(func() { start(c).MaxWidthPercent(100); start(c).MaxWidthPercent(100) })
		}, [][2]float32{{70, 70}, {70, 70}}},
		{"images in a row, at most half as wide", func(c *context) {
			row(c).Children(func() { start(c).MaxWidthPercent(50); start(c).MaxWidthPercent(50) })
		}, [][2]float32{{50, 50}, {50, 50}}},
		{"images in a row, clipped", func(c *context) {
			row(c).Children(func() { start(c).Clip(); start(c).Clip() })
		}, [][2]float32{{50, 50}, {50, 50}}},
		{"images in a row, no least width", func(c *context) {
			row(c).Children(func() { start(c).MinWidth(0); start(c).MinWidth(0) })
		}, [][2]float32{{50, 50}, {50, 50}}},
		{"an image in a row, growing", func(c *context) {
			row(c).Children(func() { start(c).Grow(1) })
		}, [][2]float32{{100, 100}}},
		{"images in rows of a row", func(c *context) {
			row(c).Children(func() {
				coreRow(c).Children(func() { start(c) })
				coreRow(c).Children(func() { start(c) })
			})
		}, [][2]float32{{70, 70}, {70, 70}}},
		{"images in rows of a row, at most as wide", func(c *context) {
			row(c).Children(func() {
				coreRow(c).Children(func() { start(c).MaxWidthPercent(100) })
				coreRow(c).Children(func() { start(c).MaxWidthPercent(100) })
			})
		}, [][2]float32{{50, 50}, {50, 50}}},
		{"images in columns of a row, at most as wide", func(c *context) {
			row(c).Children(func() {
				coreColumn(c).Children(func() { start(c).MaxWidthPercent(100) })
				coreColumn(c).Children(func() { start(c).MaxWidthPercent(100) })
			})
		}, [][2]float32{{50, 50}, {50, 50}}},
		{"images in rows of a row, half as wide", func(c *context) {
			row(c).Children(func() {
				coreRow(c).Children(func() { start(c).WidthPercent(50) })
				coreRow(c).Children(func() { start(c).WidthPercent(50) })
			})
		}, [][2]float32{{25, 25}, {25, 25}}},
		{"an image in a column 50 wide", func(c *context) {
			column(c).Width(50).Children(func() { start(c) })
		}, [][2]float32{{70, 70}}},
		{"an image in a column 50 wide, at most as wide", func(c *context) {
			column(c).Width(50).Children(func() { start(c).MaxWidthPercent(100) })
		}, [][2]float32{{50, 50}}},
		{"an image stretched to a column 50 wide", func(c *context) {
			column(c).Width(50).Children(func() { picture(c) })
		}, [][2]float32{{50, 50}}},
		{"an image in a column 50 high", func(c *context) {
			column(c).Height(50).Children(func() { start(c) })
		}, [][2]float32{{70, 70}}},

		{"boxes 40 wide in a column, content 90 high", func(c *context) {
			column(c).Children(func() { content(c, 10, 90).Width(40); content(c, 10, 90).Width(40) })
		}, [][2]float32{{40, 90}, {40, 90}}},
		{"a box stretched to a column, content 120 high", func(c *context) {
			column(c).Children(func() { content(c, 10, 120) })
		}, [][2]float32{{100, 120}}},
		{"a box 40 wide in a column, no least height", func(c *context) {
			column(c).Children(func() { content(c, 10, 90).Width(40).MinHeight(0) })
		}, [][2]float32{{40, 40}}},
		{"a box 40 wide in a column, at most 60 high", func(c *context) {
			column(c).Children(func() { content(c, 10, 90).Width(40).MaxHeight(60) })
		}, [][2]float32{{40, 60}}},
		{"a box 40 wide in a column, clipped", func(c *context) {
			column(c).Children(func() { content(c, 10, 90).Width(40).Clip() })
		}, [][2]float32{{40, 40}}},
		{"a box 40 wide in a column, not shrinking", func(c *context) {
			column(c).Children(func() { content(c, 10, 90).Width(40).Shrink(0) })
		}, [][2]float32{{40, 90}}},
		{"a box 40×60 in a column", func(c *context) {
			column(c).Children(func() { content(c, 10, 90).Size(40, 60) })
		}, [][2]float32{{40, 60}}},
		{"boxes 40×120 in a column", func(c *context) {
			column(c).Children(func() { content(c, 10, 90).Size(40, 120); content(c, 10, 90).Size(40, 120) })
		}, [][2]float32{{40, 90}, {40, 90}}},
		{"a box at the start of a column", func(c *context) {
			column(c).Children(func() { content(c, 30, 60).AlignSelf(Start) })
		}, [][2]float32{{60, 60}}},
		{"a box 40 wide in a column of automatic height", func(c *context) {
			add(coreColumn(c).Width(100).Children(func() { content(c, 10, 90).Width(40) }))
		}, [][2]float32{{40, 90}, {100, 90}}},
		{"a box 40 wide in a column of automatic height, clipped", func(c *context) {
			add(coreColumn(c).Width(100).Children(func() { content(c, 10, 90).Width(40).Clip() }))
		}, [][2]float32{{40, 40}, {100, 40}}},

		{"growing boxes 40 wide in a column of automatic height", func(c *context) {
			coreColumn(c).Width(100).Children(func() { content(c, 10, 90).Width(40).Grow(1); content(c, 10, 20).Width(40).Grow(1) })
		}, [][2]float32{{40, 90}, {40, 40}}},

		{"a box 40 wide in a row", func(c *context) {
			row(c).Children(func() { content(c, 10, 90).Width(40).AlignSelf(Start) })
		}, [][2]float32{{40, 90}}},
		{"a box 40 wide in a row, no least height", func(c *context) {
			row(c).Children(func() { content(c, 10, 90).Width(40).AlignSelf(Start).MinHeight(0) })
		}, [][2]float32{{40, 40}}},
		{"a box 40 wide in a row, clipped", func(c *context) {
			row(c).Children(func() { content(c, 10, 90).Width(40).AlignSelf(Start).Clip() })
		}, [][2]float32{{40, 40}}},
		{"a box 40 wide in a row, at most 60 high", func(c *context) {
			row(c).Children(func() { content(c, 10, 90).Width(40).AlignSelf(Start).MaxHeight(60) })
		}, [][2]float32{{40, 60}}},
		{"a box at the start of a row", func(c *context) {
			row(c).Children(func() { content(c, 30, 60).AlignSelf(Start) })
		}, [][2]float32{{30, 60}}},
		{"a box 40 wide in a row of automatic height", func(c *context) {
			coreRow(c).Width(100).AlignItems(Stretch).Children(func() { content(c, 10, 90).Width(40); plain(c).Width(20) })
		}, [][2]float32{{40, 90}, {20, 90}}},
		{"boxes 40 high in a row 200 wide, growing", func(c *context) {
			row(c).Width(200).Children(func() {
				for _, e := range []*node{content(c, 90, 10), content(c, 0, 0)} {
					e.Height(40).Grow(1).basis = length{} // flex-basis: auto
				}
			})
		}, [][2]float32{{100, 40}, {100, 40}}},
		{"a box 40 high in a row, clipped", func(c *context) {
			row(c).Children(func() { content(c, 90, 10).Height(40).Clip() })
		}, [][2]float32{{40, 40}}},
		{"a box 40 high in a row, no least width", func(c *context) {
			row(c).Children(func() { content(c, 90, 10).Height(40).MinWidth(0) })
		}, [][2]float32{{40, 40}}},
		{"a box 40 high in a row, at most 60 wide", func(c *context) {
			row(c).Children(func() { content(c, 90, 10).Height(40).MaxWidth(60) })
		}, [][2]float32{{60, 40}}},
		{"a box 40 wide in a grid", func(c *context) {
			coreGrid(c).Width(100).AlignItems(Start).Children(func() { content(c, 10, 90).Width(40) })
		}, [][2]float32{{40, 90}}},
		{"a box 40 wide, absolute", func(c *context) {
			coreBox(c).Size(100, 100).Children(func() { content(c, 10, 90).Width(40).Absolute().Top(0).Left(0) })
		}, [][2]float32{{40, 90}}},

		{"an image in a row that scrolls down", func(c *context) {
			down(c).Children(func() { picture(c) })
		}, [][2]float32{{100, 100}}},
		{"images in a row that scrolls down", func(c *context) {
			down(c).Children(func() { picture(c); picture(c) })
		}, [][2]float32{{100, 100}, {100, 100}}},
		{"an image 80 wide in a row that scrolls down", func(c *context) {
			down(c).Children(func() { picture(c).Width(80) })
		}, [][2]float32{{80, 100}}},
		{"an image at the start of a row that scrolls down", func(c *context) {
			down(c).Children(func() { start(c) })
		}, [][2]float32{{70, 70}}},
		{"an image in a padded row that scrolls down", func(c *context) {
			down(c).Padding(10).Children(func() { picture(c) })
		}, [][2]float32{{80, 80}}},
		{"a box in a row that scrolls down", func(c *context) {
			down(c).Children(func() { plain(c).Width(20) })
		}, [][2]float32{{20, 100}}},
		{"an image beside a box 150 high in a row that scrolls down", func(c *context) {
			down(c).Children(func() { picture(c); plain(c).Size(20, 150); plain(c).Width(20) })
		}, [][2]float32{{100, 100}, {0, 150}, {0, 100}}},
		{"an image in a row that scrolls down, as high as a box", func(c *context) {
			coreScroll(c).Row().Width(100).AlignItems(Stretch).Scrollbars(false).Children(func() {
				coreBox(c).Size(10, 100).Shrink(0)
				picture(c)
			})
		}, [][2]float32{{70, 100}}},
		{"images in a row that scrolls across", func(c *context) {
			coreScrollHorizontal(c).Size(100, 100).AlignItems(Stretch).Scrollbars(false).Children(func() { picture(c); picture(c) })
		}, [][2]float32{{100, 100}, {100, 100}}},
		{"images in a row that scrolls both ways", func(c *context) {
			coreScrollBoth(c).Row().Size(100, 100).AlignItems(Stretch).Scrollbars(false).Children(func() { picture(c); picture(c) })
		}, [][2]float32{{100, 100}, {100, 100}}},
		{"images in a column that scrolls down", func(c *context) {
			coreScroll(c).Size(100, 100).Scrollbars(false).Children(func() { picture(c); picture(c) })
		}, [][2]float32{{100, 100}, {100, 100}}},
	} {
		coreNewTester(func(c *context) {
			items = items[:0]
			coreRow(c).Size(300, 300).AlignItems(Start).Children(func() { tc.build(c) })
		}, 400, 400)
		if len(items) != len(tc.want) {
			t.Fatalf("%s: %d items, want %d", tc.name, len(items), len(tc.want))
		}
		for i, e := range items {
			if !nearChrome(e.w, tc.want[i][0]) || !nearChrome(e.h, tc.want[i][1]) {
				t.Errorf("%s: item %d is %v×%v, want %v×%v", tc.name, i, e.w, e.h, tc.want[i][0], tc.want[i][1])
			}
		}
	}
}

// An item that grows in a column has the automatic minimum of any other: that of its content, unless it scrolls, clips or says its own.
// Chrome 159 gives these in columns 100 wide, 160 high unless one says otherwise, from the top of the column, with flex: 1, as Grow(1).
func TestFlexGrowMinimum(t *testing.T) {
	square := NewBitmap(image.NewRGBA(image.Rect(0, 0, 70, 70)))
	var items []*node
	add := func(e *node) *node { items = append(items, e); return e }
	block := func(c *context, h float32) { coreBox(c).Size(10, h).Shrink(0) }
	grow := func(c *context, h float32) *node { return add(coreColumn(c).Grow(1)).Children(func() { block(c, h) }) }
	empty := func(c *context) *node { return add(coreBox(c).Grow(1)) }
	ratio := func(c *context, h float32) *node {
		return add(coreBox(c).AspectRatio(1).Width(40).Grow(1).Children(func() { block(c, h) }))
	}
	auto := func(e *node) *node { e.basis = length{}; return e } // flex-basis: auto
	words := func(c *context) *node {
		return add(coreText(c, "a\na\na\na\na").FontSize(16).FixedLineHeight(24).Grow(1))
	}
	scroller := func(c *context) *node {
		return add(coreScroll(c).Scrollbars(false).Grow(1).Children(func() { block(c, 400) }))
	}
	var area, long = "a", strings.Repeat("a\n", 9)
	for _, tc := range []struct {
		name  string
		style func(e *node)
		build func(c *context)
		want  [][2]float32 // the top and the height of each item
	}{
		{"boxes with a ratio, sized by it first", nil, func(c *context) { auto(ratio(c, 90)); auto(ratio(c, 0)) }, [][2]float32{{0, 90}, {90, 70}}},
		{"boxes with a ratio", nil, func(c *context) { ratio(c, 90); ratio(c, 0) }, [][2]float32{{0, 90}, {90, 70}}},
		{"boxes with a ratio, no least height", nil, func(c *context) { ratio(c, 90).MinHeight(0); ratio(c, 0) }, [][2]float32{{0, 80}, {80, 80}}},
		{"a box", nil, func(c *context) { grow(c, 90); empty(c) }, [][2]float32{{0, 90}, {90, 70}}},
		{"a box that fits", nil, func(c *context) { grow(c, 60); empty(c) }, [][2]float32{{0, 80}, {80, 80}}},
		{"two boxes past the column", nil, func(c *context) { grow(c, 90); grow(c, 90) }, [][2]float32{{0, 90}, {90, 90}}},
		{"a box beside one that keeps its height", nil, func(c *context) { grow(c, 120); add(coreBox(c).Height(80).Shrink(0)) }, [][2]float32{{0, 120}, {120, 80}}},
		{"a box beside one that shrinks", nil, func(c *context) { grow(c, 120); add(coreBox(c).Height(80)) }, [][2]float32{{0, 120}, {120, 40}}},
		{"a box, no least height", nil, func(c *context) { grow(c, 90).MinHeight(0); empty(c) }, [][2]float32{{0, 80}, {80, 80}}},
		{"a box at least 100 high", nil, func(c *context) { grow(c, 20).MinHeight(100); empty(c) }, [][2]float32{{0, 100}, {100, 60}}},
		{"a box 50 high", nil, func(c *context) { grow(c, 120).Height(50); empty(c).Grow(3) }, [][2]float32{{0, 50}, {50, 110}}},
		{"a box 50 high, from there", nil, func(c *context) { auto(grow(c, 120).Height(50)); empty(c).Grow(3) }, [][2]float32{{0, 77.5}, {77.5, 82.5}}},
		{"a box at most 60 high", nil, func(c *context) { grow(c, 90).MaxHeight(60); empty(c).Grow(3) }, [][2]float32{{0, 60}, {60, 100}}},
		{"a box at most half as high", nil, func(c *context) { grow(c, 120).MaxHeightPercent(50); empty(c).Grow(3) }, [][2]float32{{0, 80}, {80, 80}}},
		{"a padded box", nil, func(c *context) { grow(c, 90).Padding(10); empty(c) }, [][2]float32{{0, 110}, {110, 50}}},
		{"a box with margins", nil, func(c *context) { grow(c, 90).MarginY(5); empty(c) }, [][2]float32{{5, 90}, {100, 60}}},
		{"a box, with a gap", func(e *node) { e.Gap(10) }, func(c *context) { grow(c, 90); empty(c) }, [][2]float32{{0, 90}, {100, 60}}},
		{"a box from 30", nil, func(c *context) { grow(c, 90).Basis(30); empty(c) }, [][2]float32{{0, 95}, {95, 65}}},
		{"a box not shrinking", nil, func(c *context) { grow(c, 90).Shrink(0); empty(c) }, [][2]float32{{0, 90}, {90, 70}}},
		{"a box, clipped", nil, func(c *context) { grow(c, 90).Clip(); empty(c) }, [][2]float32{{0, 80}, {80, 80}}},
		{"a box that scrolls", nil, func(c *context) { scroller(c); empty(c) }, [][2]float32{{0, 80}, {80, 80}}},
		{"boxes in a column that scrolls", func(e *node) { e.flags |= flagScrollY; e.Scrollbars(false) }, func(c *context) { grow(c, 90); grow(c, 90) }, [][2]float32{{0, 90}, {90, 90}}},
		{"a column in a column", nil, func(c *context) { add(coreColumn(c).Grow(1)).Children(func() { grow(c, 200) }) }, [][2]float32{{0, 200}, {0, 200}}},
		{"a column around one that scrolls", nil, func(c *context) {
			add(coreColumn(c).Grow(1)).Children(func() { coreBox(c).Height(20).Shrink(0); scroller(c) })
		}, [][2]float32{{0, 420}, {20, 400}}},
		{"a column around one that scrolls, no least height", nil, func(c *context) {
			add(coreColumn(c).Grow(1).MinHeight(0)).Children(func() { coreBox(c).Height(20).Shrink(0); scroller(c) })
		}, [][2]float32{{0, 160}, {20, 140}}},
		{"a row around one that scrolls", nil, func(c *context) {
			add(coreRow(c).AlignItems(Stretch).Grow(1)).Children(func() { scroller(c) })
		}, [][2]float32{{0, 400}, {0, 400}}},
		{"a row around one that scrolls, no least height", nil, func(c *context) {
			add(coreRow(c).AlignItems(Stretch).Grow(1).MinHeight(0)).Children(func() { scroller(c) })
		}, [][2]float32{{0, 160}, {0, 160}}},
		{"text", nil, func(c *context) { words(c); empty(c) }, [][2]float32{{0, 120}, {120, 40}}},
		{"text, no least height", nil, func(c *context) { words(c).MinHeight(0); empty(c) }, [][2]float32{{0, 80}, {80, 80}}},
		{"text, clipped", nil, func(c *context) { words(c).Clip(); empty(c) }, [][2]float32{{0, 80}, {80, 80}}},
		{"an image", nil, func(c *context) { add(coreImage(c, square)).Grow(1); empty(c).Grow(2) }, [][2]float32{{0, 100}, {100, 60}}},
		{"an image at the start", nil, func(c *context) { add(coreImage(c, square)).Grow(1).AlignSelf(Start); empty(c).Grow(2) }, [][2]float32{{0, 70}, {70, 90}}},
		{"an image, no least height", nil, func(c *context) { add(coreImage(c, square)).Grow(1).MinHeight(0); empty(c).Grow(2) }, [][2]float32{{0, 160. / 3}, {160. / 3, 320. / 3}}},
		{"a text area", nil, func(c *context) {
			add(coreTextAreaBase(c, &long)).FontSize(16).FixedLineHeight(24).Grow(1)
			empty(c)
			add(coreBox(c).Height(140).Shrink(0))
		}, [][2]float32{{0, 10}, {10, 10}, {20, 140}}},
		{"an input", nil, func(c *context) {
			add(coreTextInputBase(c, &area)).FontSize(16).FixedLineHeight(24).Grow(1)
			empty(c)
			add(coreBox(c).Height(140).Shrink(0))
		}, [][2]float32{{0, 24}, {24, 0}, {24, 140}}},
		{"a grid", nil, func(c *context) {
			add(coreGrid(c).Columns(2).Grow(1).Children(func() {
				for range 4 {
					block(c, 60)
				}
			}))
			empty(c)
		}, [][2]float32{{0, 120}, {120, 40}}},
		{"a box in a column as high as its content", func(e *node) { e.height = length{} }, func(c *context) { grow(c, 90); empty(c) }, [][2]float32{{0, 90}, {90, 0}}},
		{"a box in a column as high as its content, at most 100", func(e *node) { e.height = length{}; e.MaxHeight(100) }, func(c *context) { grow(c, 120); empty(c) }, [][2]float32{{0, 120}, {120, 0}}},
		{"boxes on two lines", func(e *node) { e.Wrap() }, func(c *context) { grow(c, 90); grow(c, 90) }, [][2]float32{{0, 160}, {0, 160}}},
		{"boxes on a line", func(e *node) { e.Wrap() }, func(c *context) { grow(c, 90); grow(c, 60) }, [][2]float32{{0, 90}, {90, 70}}},
	} {
		var box *node
		coreNewTester(func(c *context) {
			items = items[:0]
			coreRow(c).Size(300, 300).AlignItems(Start).Children(func() {
				box = coreColumn(c).Size(100, 160)
				if tc.style != nil {
					tc.style(box)
				}
				box.Children(func() { tc.build(c) })
			})
		}, 400, 400)
		if len(items) != len(tc.want) {
			t.Fatalf("%s: %d items, want %d", tc.name, len(items), len(tc.want))
		}
		for i, e := range items {
			top := e.y
			if e.parent != box {
				top += e.parent.y
			}
			if !nearChrome(top, tc.want[i][0]) || !nearChrome(e.h, tc.want[i][1]) {
				t.Errorf("%s: item %d is %v high at %v, want %v at %v", tc.name, i, e.h, top, tc.want[i][1], tc.want[i][0])
			}
		}
	}
}

// A column as high as its content has no main size for the percentages of its items, even where a minimum or a maximum height gives it
// one: their bases, heights and least and most heights that are percentages are their content's, as Chrome 159 lays them out (flexbox
// 7.2.3), so that a box of 90 growing beside an empty one is 125 and 35 in a column at least 160 high. A column stretched to its parent's
// height, or with a Height, has one: they are 90 and 70 there. The columns are 100 wide in a row 300×300, their items' content boxes
// 10 wide. A row's width is one for its items even where it is as wide as its content.
func TestGrowBasisOfContentHeight(t *testing.T) {
	var items []*node
	add := func(e *node) *node { items = append(items, e); return e }
	block := func(c *context, h float32) { coreBox(c).Size(10, h).Shrink(0) }
	grow := func(c *context, h float32) *node { return add(coreColumn(c).Grow(1)).Children(func() { block(c, h) }) }
	empty := func(c *context) *node { return add(coreBox(c).Grow(1)) }
	for _, tc := range []struct {
		name   string
		style  func(e *node) // the row
		box    func(e *node) // the column
		build  func(c *context)
		want   [][2]float32 // the top and the height of each item
		across bool         // a row as wide as its content in a column 300 wide: the left and the width of each item
	}{
		{name: "at least 160 high", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90); empty(c) }, want: [][2]float32{{0, 125}, {125, 35}}},
		{name: "at least 160 high, from 30", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90).Basis(30); empty(c) }, want: [][2]float32{{0, 95}, {95, 65}}},
		{name: "at least 160 high, from half", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90).BasisPercent(50); empty(c) }, want: [][2]float32{{0, 125}, {125, 35}}},
		{name: "at least 160 high, half high", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90).HeightPercent(50); empty(c) }, want: [][2]float32{{0, 125}, {125, 35}}},
		{name: "at least 160 high, no least height", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90).MinHeight(0); empty(c) }, want: [][2]float32{{0, 125}, {125, 35}}},
		{name: "at least 160 high, half as high at least", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) {
			add(coreColumn(c).Grow(1).MinHeightPercent(50).Basis(0)).Children(func() { block(c, 20) })
			add(coreBox(c).Grow(3).Basis(0))
		}, want: [][2]float32{{0, 40}, {40, 120}}},
		{name: "at least 160 high, half as high at most", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) {
			add(coreColumn(c).Grow(1).MaxHeightPercent(50).Basis(0)).Children(func() { block(c, 90) })
			add(coreBox(c).Grow(1).Basis(0))
		}, want: [][2]float32{{0, 90}, {90, 70}}},
		{name: "at least 160 high, growing 1 and 3", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90); empty(c).Grow(3) }, want: [][2]float32{{0, 107.5}, {107.5, 52.5}}},
		{name: "at least 160 high, two boxes", box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90); grow(c, 90) }, want: [][2]float32{{0, 90}, {90, 90}}},
		{name: "at least 160 high, with a gap", box: func(e *node) { e.MinHeight(160).Gap(10) }, build: func(c *context) { grow(c, 90); empty(c) }, want: [][2]float32{{0, 120}, {130, 30}}},
		{name: "at least 160 high, padded", box: func(e *node) { e.MinHeight(160).Padding(10) }, build: func(c *context) { grow(c, 90); empty(c) }, want: [][2]float32{{10, 115}, {125, 25}}},
		{name: "at least 160 high, stretched to the row", style: func(e *node) { e.AlignItems(Stretch) }, box: func(e *node) { e.MinHeight(160) }, build: func(c *context) { grow(c, 90); empty(c) },
			want: [][2]float32{{0, 150}, {150, 150}}},
		{name: "half the row's height, at least 160", box: func(e *node) { e.HeightPercent(50).MinHeight(160) }, build: func(c *context) { grow(c, 90); empty(c) }, want: [][2]float32{{0, 90}, {90, 70}}},
		{name: "160 high", box: func(e *node) { e.Height(160) }, build: func(c *context) { grow(c, 90); empty(c) }, want: [][2]float32{{0, 90}, {90, 70}}},
		{name: "at most 100 high", box: func(e *node) { e.MaxHeight(100) }, build: func(c *context) { grow(c, 90); empty(c) }, want: [][2]float32{{0, 90}, {90, 0}}},
		{name: "at most 100 high, at least 60", box: func(e *node) { e.MaxHeight(100).MinHeight(60) }, build: func(c *context) { grow(c, 90); empty(c) }, want: [][2]float32{{0, 90}, {90, 0}}},
		{name: "at most 100 high, a head and a scroller", box: func(e *node) { e.MaxHeight(100) }, build: func(c *context) {
			add(coreBox(c).Height(40).Shrink(0))
			add(coreScroll(c).Scrollbars(false).Grow(1)).Children(func() { block(c, 400) })
		}, want: [][2]float32{{0, 40}, {40, 60}}},
		{name: "at most 300 high, a head and a scroller of 100", box: func(e *node) { e.MaxHeight(300) }, build: func(c *context) {
			add(coreBox(c).Height(40).Shrink(0))
			add(coreScroll(c).Scrollbars(false).Grow(1)).Children(func() { block(c, 100) })
		}, want: [][2]float32{{0, 40}, {40, 100}}},

		{name: "a row as wide as its content", across: true, build: func(c *context) {
			add(coreColumn(c).Grow(1).MinWidth(0)).Children(func() { coreBox(c).Size(90, 10).Shrink(0) })
			add(coreColumn(c).Grow(1).MinWidth(0)).Children(func() { coreBox(c).Size(10, 10).Shrink(0) })
		}, want: [][2]float32{{0, 50}, {50, 50}}},
		{name: "a row as wide as its content, from half", across: true, build: func(c *context) {
			add(coreColumn(c).Grow(1).MinWidth(0).BasisPercent(50)).Children(func() { coreBox(c).Size(90, 10).Shrink(0) })
			add(coreColumn(c).Grow(1).MinWidth(0)).Children(func() { coreBox(c).Size(10, 10).Shrink(0) })
		}, want: [][2]float32{{0, 75}, {75, 25}}},
		{name: "a row at least 160 wide", across: true, box: func(e *node) { e.MinWidth(160) }, build: func(c *context) {
			add(coreColumn(c).Grow(1).MinWidth(0)).Children(func() { coreBox(c).Size(90, 10).Shrink(0) })
			add(coreColumn(c).Grow(1).MinWidth(0)).Children(func() { coreBox(c).Size(10, 10).Shrink(0) })
		}, want: [][2]float32{{0, 80}, {80, 80}}},
	} {
		var box *node
		coreNewTester(func(c *context) {
			items = items[:0]
			if tc.across {
				coreColumn(c).Size(300, 300).AlignItems(Start).Children(func() {
					box = coreRow(c)
					if tc.box != nil {
						tc.box(box)
					}
					box.Children(func() { tc.build(c) })
				})
				return
			}
			row := coreRow(c).Size(300, 300).AlignItems(Start)
			if tc.style != nil {
				tc.style(row)
			}
			row.Children(func() {
				box = coreColumn(c).Width(100)
				if tc.box != nil {
					tc.box(box)
				}
				box.Children(func() { tc.build(c) })
			})
		}, 400, 400)
		if len(items) != len(tc.want) {
			t.Fatalf("%s: %d items, want %d", tc.name, len(items), len(tc.want))
		}
		for i, e := range items {
			at, along := e.y, e.h
			if e.parent != box {
				at += e.parent.y
			}
			if tc.across {
				at, along = e.x, e.w
			}
			if !nearChrome(at, tc.want[i][0]) || !nearChrome(along, tc.want[i][1]) {
				t.Errorf("%s: item %d is %v at %v, want %v at %v", tc.name, i, along, at, tc.want[i][1], tc.want[i][0])
			}
		}
	}
}

// A row that scrolls down is laid in its view, and scrolls by what its children are past it, as far as Chrome 159 does.
func TestScrollRowReach(t *testing.T) {
	children := func(c *context) {
		coreBox(c).Size(20, 150).MarginY(5)
		coreBox(c).Size(20, 30)
	}
	for _, tc := range []struct {
		name     string
		style    func(e *node)
		children func(c *context)
		want     float64
	}{
		{"at the start", func(e *node) { e.AlignItems(Start) }, children, 160},
		{"stretched", func(e *node) { e.AlignItems(Stretch) }, children, 160},
		{"centered", func(e *node) { e.AlignItems(Center) }, children, 130},
		{"at the end", func(e *node) { e.AlignItems(End) }, children, 100},
		{"padded", func(e *node) { e.AlignItems(Start).Padding(10) }, children, 180},
		{"wrapped in reverse", func(e *node) { e.AlignItems(Start).WrapReverse() }, func(c *context) {
			coreBox(c).Size(60, 70)
			coreBox(c).Size(60, 70)
		}, 140},
		{"wrapped", func(e *node) { e.AlignItems(Start).Wrap() }, func(c *context) {
			coreBox(c).Size(60, 70)
			coreBox(c).Size(60, 70)
		}, 140},
	} {
		var sc *node
		coreNewTester(func(c *context) {
			sc = coreScroll(c).Row().Size(100, 100).Children(func() { tc.children(c) })
			tc.style(sc)
		}, 200, 200)
		if sc.contentH != tc.want {
			t.Errorf("%s: it scrolls over %v, want %v", tc.name, sc.contentH, tc.want)
		}
	}
}

// A column that scrolls sideways is laid in its view, and scrolls by what is in it past that, as far as Chrome 159 does: what its children
// hold, as well as they. The containers are 100×100, whose children want gives from the left of the view at the start of the scroll.
func TestScrollColumnAcross(t *testing.T) {
	square := NewBitmap(image.NewRGBA(image.Rect(0, 0, 70, 70)))
	var items []*node
	add := func(e *node) *node { items = append(items, e); return e }
	box := func(c *context, w, h float32) *node {
		e := add(coreBox(c))
		if w > 0 {
			e.Width(w)
		}
		if h > 0 {
			e.Height(h)
		}
		return e
	}
	picture := func(c *context) *node { return add(coreImage(c, square)) }
	nested := func(c *context, children func()) *node { return add(coreColumn(c)).Children(children) }
	wide := func(c *context) { box(c, 150, 10) }
	none := func(e *node) {}
	rtl := func(e *node) { e.Direction(RightToLeft) }
	for _, tc := range []struct {
		name   string
		style  func(e *node)
		build  func(c *context)
		want   [][3]float32 // x, width and height
		scroll float64
	}{
		{"an image", none, func(c *context) { picture(c) }, [][3]float32{{0, 100, 100}}, 0},
		{"a box 20 high", none, func(c *context) { box(c, 0, 20) }, [][3]float32{{0, 100, 20}}, 0},
		{"an image 40 high", none, func(c *context) { picture(c).Height(40) }, [][3]float32{{0, 100, 40}}, 0},
		{"an image at the start", none, func(c *context) { picture(c).AlignSelf(Start) }, [][3]float32{{0, 70, 70}}, 0},
		{"an image and a wider box", none, func(c *context) { picture(c); box(c, 150, 10).Shrink(0); box(c, 0, 10) },
			[][3]float32{{0, 100, 100}, {0, 150, 10}, {0, 100, 0}}, 50},
		{"half as wide", none, func(c *context) { box(c, 0, 10).WidthPercent(50); wide(c) }, [][3]float32{{0, 50, 10}, {0, 150, 10}}, 50},
		{"wide, margins", none, func(c *context) { box(c, 150, 10).MarginX(5) }, [][3]float32{{5, 150, 10}}, 60},
		{"wide, padded", func(e *node) { e.Padding(10) }, wide, [][3]float32{{10, 150, 10}}, 70},
		{"wide, centered", none, func(c *context) { box(c, 150, 10).AlignSelf(Center) }, [][3]float32{{-25, 150, 10}}, 25},
		{"wide, at the end", none, func(c *context) { box(c, 150, 10).AlignSelf(End) }, [][3]float32{{-50, 150, 10}}, 0},
		{"moved", none, func(c *context) { box(c, 0, 10).Left(30) }, [][3]float32{{30, 100, 10}}, 30},
		{"wrapping", func(e *node) { e.Wrap().AlignContent(Start) }, func(c *context) { box(c, 70, 60); box(c, 70, 60) },
			[][3]float32{{0, 70, 60}, {70, 70, 60}}, 40},
		{"wrapping in reverse", func(e *node) { e.WrapReverse().AlignContent(Start) }, func(c *context) { box(c, 70, 60); box(c, 70, 60) },
			[][3]float32{{30, 70, 60}, {-40, 70, 60}}, 40},

		{"a wide box in a box", none, func(c *context) { nested(c, func() { wide(c) }) }, [][3]float32{{0, 100, 10}, {0, 150, 10}}, 50},
		{"a wide box in a box, padded", func(e *node) { e.Padding(10) }, func(c *context) { nested(c, func() { wide(c) }) },
			[][3]float32{{10, 80, 10}, {10, 150, 10}}, 60},
		{"a wide box in a box, bordered", func(e *node) { e.BorderWidth(3).Padding(2) }, func(c *context) { nested(c, func() { wide(c) }) },
			[][3]float32{{5, 90, 10}, {5, 150, 10}}, 58},
		{"a wide box in a padded box", none, func(c *context) { nested(c, func() { wide(c) }).Padding(10) },
			[][3]float32{{0, 100, 30}, {10, 150, 10}}, 60},
		{"a wide box with margins in a box", none, func(c *context) { nested(c, func() { box(c, 150, 10).MarginX(5) }) },
			[][3]float32{{0, 100, 10}, {5, 150, 10}}, 55},
		{"a wide box in a box, clipped", none, func(c *context) { nested(c, func() { wide(c) }).Clip() },
			[][3]float32{{0, 100, 10}, {0, 150, 10}}, 0},
		{"a wide box in a box at the start", none, func(c *context) { nested(c, func() { wide(c) }).AlignSelf(Start) },
			[][3]float32{{0, 150, 10}, {0, 150, 10}}, 50},
		{"a row of boxes", none, func(c *context) { nested(c, func() { box(c, 80, 10).Shrink(0); box(c, 80, 10).Shrink(0) }).Row() },
			[][3]float32{{0, 100, 10}, {0, 80, 10}, {80, 80, 10}}, 60},
		{"a grid", none, func(c *context) {
			add(coreGrid(c)).ColumnTracks(Fixed(50), Fixed(50), Fixed(50)).Gap(4).Children(func() { box(c, 0, 10); box(c, 0, 10); box(c, 0, 10) })
		}, [][3]float32{{0, 100, 10}, {0, 50, 10}, {54, 50, 10}, {108, 50, 10}}, 58},

		{"an image, right to left", rtl, func(c *context) { picture(c) }, [][3]float32{{0, 100, 100}}, 0},
		{"wide, right to left", rtl, func(c *context) { wide(c); box(c, 20, 10); box(c, 0, 10) },
			[][3]float32{{-50, 150, 10}, {80, 20, 10}, {0, 100, 10}}, 50},
		{"wide, margins, right to left", rtl, func(c *context) { box(c, 150, 10).Margin(0, 5, 0, 7) }, [][3]float32{{-55, 150, 10}}, 62},
		{"wide, centered, right to left", rtl, func(c *context) { box(c, 150, 10).AlignSelf(Center) }, [][3]float32{{-25, 150, 10}}, 25},
		{"a wide box in a box, right to left", rtl, func(c *context) { nested(c, func() { wide(c) }); box(c, 0, 10) },
			[][3]float32{{0, 100, 10}, {-50, 150, 10}, {0, 100, 10}}, 50},
		{"a wide box in a box, padded, right to left", func(e *node) { rtl(e); e.Padding(10) }, func(c *context) { nested(c, func() { wide(c) }) },
			[][3]float32{{10, 80, 10}, {-60, 150, 10}}, 60},
		{"a wide box in a box, bordered, right to left", func(e *node) { rtl(e); e.BorderWidth(3).Padding(2) },
			func(c *context) { nested(c, func() { wide(c) }) }, [][3]float32{{5, 90, 10}, {-55, 150, 10}}, 58},
		{"wrapping, right to left", func(e *node) { rtl(e); e.Wrap().AlignContent(Start) }, func(c *context) { box(c, 70, 60); box(c, 70, 60) },
			[][3]float32{{30, 70, 60}, {-40, 70, 60}}, 40},
	} {
		var s ScrollState
		tt := coreNewTester(func(c *context) {
			items = items[:0]
			coreRow(c).Size(300, 300).AlignItems(Start).Children(func() {
				e := coreScrollBoth(c).Size(100, 100).TrackScroll(&s)
				tc.style(e)
				e.Children(func() { tc.build(c) })
			})
		}, 400, 400)
		tt.Frame()
		if !nearChrome(float32(s.MaxX), float32(tc.scroll)) {
			t.Errorf("%s: it scrolls by %v, want %v", tc.name, s.MaxX, tc.scroll)
		}
		if len(items) != len(tc.want) {
			t.Fatalf("%s: %d items, want %d", tc.name, len(items), len(tc.want))
		}
		for i, e := range items {
			if got := [3]float32{e.x, e.w, e.h}; !nearChrome(got[0], tc.want[i][0]) || !nearChrome(got[1], tc.want[i][1]) || !nearChrome(got[2], tc.want[i][2]) {
				t.Errorf("%s: item %d is %v, want %v", tc.name, i, got, tc.want[i])
			}
		}
	}
}

// Text wraps in the view of a column that scrolls sideways, and with NoWrap keeps its lines, which it scrolls over, as in Chrome 159.
func TestScrollColumnText(t *testing.T) {
	const words = "mm mm mm mm"
	for _, tc := range []struct {
		name  string
		text  string
		style func(e *node)
		rtl   bool
		lines float32
		whole bool // scrolls over the whole of its longest line
		own   bool // as wide as that line
	}{
		{name: "wrapping", text: words, lines: 2},
		{name: "wrapping at the start", text: words, style: func(e *node) { e.AlignSelf(Start) }, lines: 2},
		{name: "not wrapping", text: words, style: func(e *node) { e.NoWrap() }, lines: 1, whole: true},
		{name: "not wrapping, at the start", text: words, style: func(e *node) { e.NoWrap().AlignSelf(Start) }, lines: 1, whole: true, own: true},
		{name: "not wrapping, two lines", text: words + "\nm", style: func(e *node) { e.NoWrap() }, lines: 2, whole: true},
		{name: "not wrapping, to the right", text: words, style: func(e *node) { e.NoWrap().TextAlign(End) }, lines: 1, whole: true},
		{name: "not wrapping, centered", text: words, style: func(e *node) { e.NoWrap().TextAlign(Center) }, lines: 1, whole: true},
		{name: "not wrapping, right to left", text: words, style: func(e *node) { e.NoWrap() }, rtl: true, lines: 1, whole: true},
	} {
		var s ScrollState
		var el, alone *node
		tt := coreNewTester(func(c *context) {
			coreColumn(c).Size(300, 300).FontSize(20).FixedLineHeight(24).AlignItems(Start).Children(func() {
				alone = coreText(c, words)
				e := coreScrollBoth(c).Size(100, 100).TrackScroll(&s)
				if tc.rtl {
					e.Direction(RightToLeft)
				}
				e.Children(func() {
					el = coreText(c, tc.text)
					if tc.style != nil {
						tc.style(el)
					}
				})
			})
		}, 400, 400)
		tt.Frame()
		whole, view := alone.w, float32(100)
		width, scroll := view, float32(0)
		if tc.own {
			width = whole
		}
		if tc.whole {
			scroll = whole - view
		}
		if whole < view+10 {
			t.Fatalf("the text is %v wide, want it wider than %v", whole, view)
		}
		if !nearChrome(el.w, width) || !nearChrome(el.h, 24*tc.lines) || !nearChrome(float32(s.MaxX), scroll) {
			t.Errorf("%s: %v×%v scrolling by %v, want %v×%v by %v", tc.name, el.w, el.h, s.MaxX, width, 24*tc.lines, scroll)
		}
	}
}
