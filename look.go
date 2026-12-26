package main

import (
	"math"
	"strings"
	"unicode"
)

// The frame around every page, as in Paradise Core: four tabs, the pages under them, and the bar with Play.

const (
	left, right = 40.0, 1060.0
	mainW       = 720.0 // the page itself
	sideX       = 784.0 // the cards beside it
	sideW       = right - sideX
	subY        = 62.0 // the row of pages
	lineY       = 100.0
	pageY       = 116.0
	barY        = 584.0
	lean        = 0.2126 // the slant of tabs and Play, 12 degrees
)

// webArea is the part of the window a website gets.
var webArea = box{0, lineY + 1, W, H - lineY - 1}

type page struct {
	Name string
	ID   int
}

type group struct {
	Name  string
	Tab   int // where a press on the group goes
	Pages []page
}

var groups = [4]group{
	{"Settings", 0, []page{{"Graphics", hTab}, {"Game", hTab + 1}, {"Files", hTab + 9}}},
	{"Saves", 2, []page{{"My backups", hMine}, {"Story saves", hStory}, {"Transfer", hTrans}}},
	{"Mods", 3, []page{{"Browse", hBrowse}, {"Installed", hInst}, {"GTA6 Mods", hTab + 4}, {"SixM", hTab + 5}}},
	{"System", 5, []page{{"Tools", hTab + 7}, {"Versions", hTab + 6}, {"Updates", hTab + 8}}},
}

func groupOf(tab int) int {
	switch tab {
	case 0, 1, tabFiles:
		return 0
	case 2:
		return 1
	case 3, tabSite, tabSix:
		return 2
	}
	return 3
}

// current is the page that is open, as its id.
func current(a *App) int {
	switch a.Tab {
	case 2:
		return []int{hMine, hStory, hTrans}[a.SaveView]
	case 3:
		return []int{hBrowse, hInst}[a.ModView]
	case tabLang:
		return hTab + 7
	}
	for i, t := range tabNames {
		if t.ID == a.Tab {
			return hTab + i
		}
	}
	return hNone
}

// groupBox, tabFont and pageBox depend on the lengths of the names in the language in use.
var (
	groupBox [4]box
	tabFont  = "tab"
	pageBox  = map[int]box{}
)

func (c *Canvas) placeTabs() {
	x0 := left + 37 + c.width("title", "Paradise") + 14
	for _, f := range []string{"tab", "tabs"} {
		x := x0
		for i, g := range groups {
			w := c.width(f, upper(g.Name)) + 32
			groupBox[i] = box{x, 13, w, 35}
			x += w + 2
		}
		if tabFont = f; x <= right {
			break
		}
	}
	for _, g := range groups {
		x := left
		for _, p := range g.Pages {
			w := c.width("bold", tr(p.Name))
			pageBox[p.ID] = box{x, subY, w, lineY - subY}
			x += w + 26
		}
	}
}

// upper translates and writes in capitals. Names that stay the same keep their own letters.
func upper(name string) string {
	s := tr(name)
	if langID == "tr" && s != name {
		return strings.ToUpperSpecial(unicode.TurkishCase, s)
	}
	return strings.ToUpper(s)
}

var menu = []int{0, 1, 4} // the tools in the menu beside Play

func menuBox() box {
	h := float64(len(menu))*38 + 14
	return box{right - 236, barY - 10 - h, 236, h}
}

// frameHits are the places to press that every page has.
func frameHits(a *App, m map[int]box) {
	g := groupOf(a.Tab)
	for i, b := range groupBox {
		m[hGroup+i] = b
	}
	for _, p := range groups[g].Pages {
		m[p.ID] = pageBox[p.ID]
	}
	if a.Web != "" {
		for i := 0; i < 4; i++ {
			m[hWeb+i] = box{right - 4*106 + 6 + float64(i)*106, subY + 3, 100, 29}
		}
		return
	}
	m[hVerChip] = box{left, barY + 15, 102, 46}
	m[hShaders], m[hPlay], m[hMenu] = box{640, barY + 15, 160, 46}, box{810, barY + 15, 196, 46}, box{1012, barY + 15, 44, 46}
	if a.Menu {
		b := menuBox()
		for i := range menu {
			m[hItem+i] = box{b.x + 7, b.y + 7 + float64(i)*38, b.w - 14, 38}
		}
	}
}

func (c *Canvas) middle(f string, b box) float64 { return b.y + (b.h-float64(c.fonts[f].H)/c.S)/2 }

func (c *Canvas) header(a *App) {
	c.picture(box{0, 0, 28, 28}, left, 17, nil, 1)
	c.text("title", left+37, c.middle("title", box{0, 13, 0, 35}), "Paradise", cText)
	on := groupOf(a.Tab)
	for i, g := range groups {
		b, k := groupBox[i], cDim
		if i == on {
			c.slab(box{b.x + 4, b.y, b.w - 8, b.h}, 5, cSlab, cAcc)
			k = cInk
		} else if a.Hover == hGroup+i {
			k = cText
		}
		s := upper(g.Name)
		c.text(tabFont, b.x+(b.w-c.width(tabFont, s))/2, c.middle(tabFont, b), s, k)
		if i == 3 && a.Newest.Version != "" { // an update is ready
			d := box{b.x + b.w - 12, b.y - 4, 16, 16}
			c.rect(d, 8, cWarn, 1)
			c.text("tiny", d.x+(d.w-c.width("tiny", "1"))/2, c.middle("tiny", d), "1", cInk)
		}
	}
	c.rect(box{0, lineY, W, 1}, 0, cEdge, 1)
	at := current(a)
	for _, p := range groups[on].Pages {
		b, k := pageBox[p.ID], cDim
		if p.ID == at {
			k = cText
			c.rect(box{b.x, lineY - 3, b.w, 3}, 1.5, cAcc, 1)
		} else if a.Hover == p.ID {
			k = cText
		}
		c.text("bold", b.x, c.middle("bold", b)-1, tr(p.Name), k)
	}
}

// drawWeb is the frame around a website.
func (c *Canvas) drawWeb(a *App) {
	hits := layout(a)
	c.header(a)
	mid := "Install file"
	if a.Tab == tabSix {
		mid = "Local host"
	}
	for i, n := range []string{"Back", "Reload", mid, "Browser"} {
		c.button(a, hits[hWeb+i], hWeb+i, n, true)
	}
	s, k := "Opening "+strings.TrimSuffix(strings.SplitN(a.Web, "//", 2)[1], "/")+"…", cDim
	if a.WebErr != "" {
		s, k = a.WebErr, cRed
	}
	for i, l := range c.wrap("body", s, 560) {
		c.text("body", W/2-c.width("body", l)/2, 320+float64(i)*22, l, k)
	}
}

// button is a plain one with round corners.
func (c *Canvas) button(a *App, b box, id int, s string, on bool) {
	k, t := cSurf, cText
	if !on {
		t = cLine
	} else if a.Hover == id {
		k = cSurfH
	}
	c.rect(b, 7, k, 1)
	c.center("bold", b, tr(s), t)
}

// choice is one of a few to pick from. The chosen one has the accent color.
func (c *Canvas) choice(b box, s string, on, hover bool) {
	top, low, t := cSurf, cSurf, cText
	if on {
		top, low, t = cSlab, cAcc, cInk
	} else if hover {
		top, low = cSurfH, cSurfH
	}
	c.slab(box{b.x + 3, b.y, b.w - 6, b.h}, 6, top, low)
	c.center("bold", b, s, t)
}

// stepper has an arrow on each side and a dash for every choice.
func (c *Canvas) stepper(a *App, b box, dn, up int, s string, at, n int, on bool) {
	c.rect(b, 7, cSurf, 1)
	t := cText
	if !on {
		t = cLine
	}
	f := "bold"
	if c.width(f, s) > b.w-70 {
		f = "small"
	}
	c.text(f, b.x+(b.w-c.width(f, s))/2, b.y+3, s, t)
	w := math.Min(11, (b.w-80)/float64(n)-3)
	x := b.x + (b.w-float64(n)*(w+3)+3)/2
	for i := 0; i < n; i++ {
		k := cLine
		if i == at && on {
			k = cAcc
		}
		c.rect(box{x + float64(i)*(w+3), b.y + b.h - 8, w, 3}, 1.5, k, 1)
	}
	for i, id := range []int{dn, up} {
		k, live := cDim, on && (i == 0 && at > 0 || i == 1 && at < n-1)
		if !live {
			k = cEdge
		} else if a.Hover == id {
			k = cAcc
		}
		c.chevron(b.x+14+float64(i)*(b.w-28), b.y+b.h/2, float64(i*2-1), 0, k)
	}
}

// chevron is a small open arrow around x, y. It points sideways for dx 1 or -1 and up for dy -1.
func (c *Canvas) chevron(x, y, dx, dy float64, k rgb) {
	px, py, s, half := x*c.S, y*c.S, 3.6*c.S, .85*c.S
	for j := int(py - 2*s); j <= int(py+2*s); j++ {
		for i := int(px - 2*s); i <= int(px+2*s); i++ {
			u, v := (float64(i)+.5-px)*dx, float64(j)+.5-py
			if dy != 0 {
				u, v = (float64(j)+.5-py)*dy, float64(i)+.5-px
			}
			v = math.Abs(v)
			// the distance to the line from the tip (s/2, 0) to (-s/2, s)
			t := math.Max(0, math.Min(1, ((s/2-u)*s+v*s)/(2*s*s)))
			d := math.Hypot(u-(s/2-t*s), v-t*s)
			c.blend(i, j, k, math.Max(0, math.Min(1, half+.5-d)))
		}
	}
}

// line is one setting: its name on the left, and room on the right. The one under the pointer gets an edge.
func (c *Canvas) line(b box, name string, hover, on bool) {
	if hover {
		c.card(b)
	}
	k := cText
	if !on {
		k = cFaint
	}
	c.label("body", b.x+12, c.middle("body", b), tr(name), k, b.w*.5)
}

// arrow is the triangle on Play.
func (c *Canvas) arrow(b box, k rgb) {
	x, y, w, h := b.x*c.S, b.y*c.S, b.w*c.S, b.h*c.S
	for j := int(y); j <= int(y+h); j++ {
		for i := int(x); i <= int(x+w); i++ {
			n := 0.0
			for s := 0; s < 16; s++ {
				u, v := (float64(i)+(float64(s%4)+.5)/4-x)/w, (float64(j)+(float64(s/4)+.5)/4-y)/h
				if u >= 0 && u <= 1-math.Abs(2*v-1) {
					n++
				}
			}
			c.blend(i, j, k, n/16)
		}
	}
}

// bar is the bottom row: the version, what is going on, Build shaders and Play.
func (c *Canvas) bar(a *App) {
	hits := map[int]box{}
	frameHits(a, hits)
	c.rect(box{0, barY, W, H - barY}, 0, cCard, 1)
	c.rect(box{0, barY, W, 1}, 0, cEdge, 1)

	v, k := hits[hVerChip], cSurf
	if a.Hover == hVerChip {
		k = cSurfH
	}
	c.rect(v, 8, k, 1)
	c.label("bold", v.x+12, v.y+5, "v"+appVersion, cText, v.w-16)
	c.label("small", v.x+12, v.y+24, tr("Updates"), cDim, v.w-16)

	s, k := a.Status, cText
	if a.Bad {
		k = cRed
	}
	if a.Game == "" || a.Vodka == "" {
		if s != "" && !a.Bad {
			c.text("bold", 158, barY+20, tr("Finish setup to play"), cText)
			c.text("small", 158, barY+41, c.fit("small", s, 468), cDim)
			s = ""
		}
	}
	if s != "" {
		f, step := "bold", 20.0
		lines := c.wrap(f, s, 468)
		if len(lines) > 2 {
			f, step = "small", 17
			lines = c.wrap(f, s, 468)
			if len(lines) > 3 {
				lines = append(lines[:2], c.fit(f, strings.Join(lines[2:], " "), 468))
			}
		}
		for i, l := range lines {
			c.text(f, 158, barY+38+(float64(i)-float64(len(lines))/2)*step, l, k)
		}
	}

	ready := a.Game != "" && a.Vodka != "" && a.Busy == ""
	top, ink := cSurf, cText
	if !ready {
		ink = cLine
	} else if a.Hover == hShaders {
		top = cSurfH
	}
	c.slab(hits[hShaders], 7, top, top)
	c.center("bold", hits[hShaders], tr("Build shaders"), ink)

	b, name := hits[hPlay], "Play"
	if a.Busy == "game" {
		name = "Running"
	}
	top, low, ink := cSlab, cAcc, cInk
	if !ready {
		top, low, ink = cSurf, cSurf, cDim
	} else if a.Hover == hPlay {
		top, low = hex(0x8df3ea), hex(0x3fe9dc)
	}
	c.slab(b, 7, top, low)
	n := c.fit("play", upper(name), b.w-60)
	x := b.x + (b.w-c.width("play", n)-27)/2
	c.arrow(box{x, b.y + b.h/2 - 8, 14, 16}, ink)
	c.text("play", x+27, c.middle("play", b), n, ink)

	b, top, low = hits[hMenu], cSlab, cAcc
	if a.Hover == hMenu {
		top, low = hex(0x8df3ea), hex(0x3fe9dc)
	}
	c.slab(b, 7, top, low)
	c.chevron(b.x+b.w/2, b.y+b.h/2, 0, -1, cInk)

	if !a.Menu {
		return
	}
	c.card(menuBox())
	for i, t := range menu {
		b, k := hits[hItem+i], cText
		if !toolReady(a, t) {
			k = cLine
		} else if a.Hover == hItem+i {
			c.rect(b, 7, cSurfH, 1)
		}
		c.label("bold", b.x+12, c.middle("bold", b), tr(tools[t].Name), k, b.w-24)
	}
}

func toolReady(a *App, i int) bool {
	return ((a.Vodka != "" && (a.Busy == "" || i > 1)) || i >= 4) && (i != 1 || a.Brand == nvidia)
}
