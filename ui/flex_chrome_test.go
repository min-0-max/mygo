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
	// Differs says why this package gives other boxes than Chrome, where that is known: the case fails once it gives the same.
	Differs string          `json:"differs,omitempty"`
	Want    *flexChromeWant `json:"want,omitempty"`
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
			same := len(got.Items) == len(tc.Want.Items) && near(got.Scroll, tc.Want.Scroll)
			for i := 0; same && i < len(got.Items); i++ {
				for k, v := range got.Items[i] {
					same = same && near(v, tc.Want.Items[i][k])
				}
			}
			if tc.Differs != "" {
				if same {
					t.Fatal("it is as in Chrome now: take differs away")
				}
				t.Skip(tc.Differs)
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

// An input is as wide as its Width at least, and an image as it is of itself, where that is less: Chrome gives 80 and 70 to each of two
// inputs and two images of 70 by 70, which have a width of 80 in a row of 100 that does not stretch them.
func TestFlexReplacedMinimum(t *testing.T) {
	text := [2]string{}
	var inputs, images [2]*node
	picture := NewBitmap(image.NewRGBA(image.Rect(0, 0, 70, 70)))
	coreNewTester(func(c *context) {
		coreRow(c).Width(100).AlignItems(Start).Children(func() {
			for i := range inputs {
				inputs[i] = coreTextInput(c, &text[i]).Width(80)
			}
		})
		coreRow(c).Width(100).AlignItems(Start).Children(func() {
			for i := range images {
				images[i] = coreImage(c, picture).Width(80)
			}
		})
	}, 100, 200)
	for i := range inputs {
		if inputs[i].w != 80 || images[i].w != 70 {
			t.Errorf("input %d is %v wide and image %d %v, want 80 and 70", i, inputs[i].w, i, images[i].w)
		}
	}
}
