package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"sort"
	"strconv"
	"strings"
)

//go:embed assets
var assets embed.FS

const W, H = 1100, 660

type App struct {
	SaveView, ModView int // which list the Saves and Mods tabs show
	Sources           []Source
	Installed         []Installed
	Older             []Release
	Newest            Release // a newer Paradise, when one is known
	UpNote            string  // what the last look for a new version found
	SiteOpen          bool    // the mods site has its own window

	Web, WebErr       string // the site shown in the window, and why it could not be
	SixSite, SixExe   string
	SixRunning, DevOn bool
	Scripts           int

	Tab, Profile        int
	FrameGen, Boost     bool
	Opt                 Options
	Game, Vodka         string
	Status              string
	Bad                 bool
	Busy                string // "", "game", "shaders" or "tool"
	Hover, Focus        int
	Menu                bool  // the menu beside Play is open
	Played              int64 // seconds
	Brand               int   // nvidia, amd or intel
	Lang                string
	Page                int
	Mods, Shown         []Mod
	Search              string
	Loading             bool
	Built               [5]string // installed VODKA versions
	Backups             []Backup
	CPU, GPU, RAM, VRAM float64 // 0..100, negative when unknown
}

const (
	hNone = iota
	hP0
	hP1
	hP2
	hP3
	hFrameGen
	hBoost
	hGame
	hVodka
	hShaders
	hPlay
	hTab     = 20 // ten tabs
	hOpt     = 30 // eight switches
	hLimDn   = 42
	hLimUp   = 43
	hGenDn   = 44
	hGenUp   = 49
	hRes     = 45 // four resolutions
	hBak     = 50 // five restore rows
	hTool    = 60 // eight tools
	hBackNow = 70
	hBackDir = 71
	hMine    = 72
	hStory   = 73
	hPrev    = 74
	hNext    = 75
	hRadio   = 76
	hMusic   = 77
	hSearch  = 78
	hNV      = 80
	hAMD     = 81
	hIntel   = 82
	hTrans   = 170
	hFolder  = 171
	hBrowse  = 172
	hVerChip = 169
	hGroup   = 210 // the four at the top
	hMenu    = 220 // the arrow beside Play
	hItem    = 221 // three rows in its menu
	hInst    = 173
	hFile    = 174
	hWin     = 175
	hHere    = 176
	hExt     = 177
	hVerFile = 178
	hUpdate  = 179
	hUpMods  = 105
	hModOn   = 180 // five rows each
	hModDel  = 190
	hOld     = 200 // five rows
	hGet     = 90  // three versions each
	hBuild   = 95
	hUse     = 100
	hMod     = 110 // five rows
	hModPage = 115
	hLang    = 120
	hWeb     = 150 // back, reload, middle, browser
	hLocal   = 160
	hSixWeb  = 161
	hReal    = 84
	hScaleDn = 85
	hScaleUp = 86
	hDev     = 162
	hDevOpen = 163
	hNew     = 164
	hCheck   = 165
	hProj    = 166
	hSixPick = 167
	hSixRun  = 168
)

const (
	savesPerPage = 6
	modsPerPage  = 5
	oldPerPage   = 5
	instPerPage  = 5
	tabLang      = 6
	tabSite      = 7
	tabSix       = 8
	tabOld       = 9
	tabFiles     = 10
)

type box struct{ x, y, w, h float64 }

type tabInfo struct {
	Name string
	ID   int
}

var tabNames = []tabInfo{{"Graphics", 0}, {"Game", 1}, {"Saves", 2}, {"Mods", 3}, {"GTA6 Mods", tabSite}, {"SixM", tabSix}, {"Versions", 4}, {"Tools", 5}, {"Updates", tabOld}, {"Files", tabFiles}}

const (
	siteMods = "https://gta6-mods.fr/en/"
	siteSix  = "https://getsixm.com/"
	siteDev  = "http://" + devAddr + "/"
)

func (a *App) saveRows() int {
	n := len(a.Backups)
	switch a.SaveView {
	case 1:
		n = len(stories) - a.Page*savesPerPage
	case 2:
		n = len(a.Sources)
	}
	return max(0, min(n, savesPerPage))
}

func (a *App) modList() (n, per int) {
	if a.ModView == 1 {
		return len(a.Installed), instPerPage
	}
	return len(a.Shown), modsPerPage
}

func (a *App) modRows() int {
	n, per := a.modList()
	return max(0, min(n-a.Page*per, per))
}

func (a *App) oldRows() int { return max(0, min(len(a.Older)-a.Page*oldPerPage, oldPerPage)) }

func (a *App) pages() int {
	n, per := a.modList()
	if a.Tab == tabOld {
		n, per = len(a.Older), oldPerPage
	}
	if a.Tab == 2 {
		n, per = len(stories), savesPerPage
	}
	return max(1, (n+per-1)/per)
}

var stories = loadStories()

type tool struct{ Name, Line, Button string }

var tools = []tool{
	{"Runtime files", "Checks VODKA's files and downloads any that are missing.", "Check"},
	{"NVIDIA profile", "Sets VODKA's shader memory in the NVIDIA driver.", "Apply"},
	{"Mods folder", "Put .dll and .asi mods here. Only use ones you trust.", "Open"},
	{"VODKA folder", "", "Open"},
	{"Last game log", "%LOCALAPPDATA%\\Paradise\\paradise.log", "Open"},
	{"Language", "", "Change"},
	{"Key bindings", "Change your keys, even while you play.", "Open"},
	{"Crash report", "Saves a zip you can send when something goes wrong. Private data is taken out.", "Save"},
}

// step moves the keyboard focus through the window, row by row.
func step(a *App, back bool) int {
	m := layout(a)
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		p, q := m[ids[i]], m[ids[j]]
		if p.y != q.y {
			return p.y < q.y
		}
		if p.x != q.x {
			return p.x < q.x
		}
		return ids[i] < ids[j]
	})
	at := -1
	for i, id := range ids {
		if id == a.Focus {
			at = i
		}
	}
	switch {
	case at < 0 && back:
		at = len(ids) - 1
	case back:
		at = (at + len(ids) - 1) % len(ids)
	default:
		at = (at + 1) % len(ids)
	}
	return ids[at]
}

func (c *Canvas) ring(b box) {
	t := 2 / c.S * math.Ceil(c.S)
	for _, e := range []box{{b.x, b.y, b.w, t}, {b.x, b.y + b.h - t, b.w, t}, {b.x, b.y, t, b.h}, {b.x + b.w - t, b.y, t, b.h}} {
		c.rect(e, 0, cAcc, 1)
	}
}

func hitTest(a *App, x, y float64) int {
	for id, b := range layout(a) {
		if x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h {
			return id
		}
	}
	return hNone
}

func playTime(s int64) string {
	m := s / 60
	switch {
	case m >= 60:
		return fmt.Sprintf("Played %d h %d min", m/60, m%60)
	case m > 0:
		return fmt.Sprintf("Played %d min", m)
	}
	return ""
}

type rgb struct{ r, g, b float64 }

func hex(v int) rgb { return rgb{float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255)} }

// The Ocean theme of Paradise Core.
var (
	cBg    = hex(0x06111a)
	cCard  = hex(0x0b1b29)
	cSurf  = hex(0x112638)
	cSurfH = hex(0x19354d)
	cEdge  = hex(0x1f3f59)
	cLine  = hex(0x32688f)
	cText  = hex(0xeef9ff)
	cDim   = hex(0x9dc3d8)
	cFaint = hex(0x6289a1)
	cAcc   = hex(0x18e0d0)
	cSlab  = hex(0x4fe7db)
	cInk   = hex(0x04151a)
	cOk    = hex(0x3ef0a8)
	cWarn  = hex(0xffc266)
	cRed   = hex(0xff667a)
)

type glyphSet struct {
	H    int                   `json:"h"`
	Asc  int                   `json:"asc"`
	Pad  int                   `json:"pad"`
	Left int                   `json:"left"`
	G    map[string][4]float64 `json:"g"`
}

type Canvas struct {
	S        float64
	W, H     int
	Pix      []byte // BGRX, top down
	fonts    map[string]glyphSet
	atlas    *image.Gray
	art      *image.RGBA
	scale    string
	ext      map[string]glyphSet
	extAtlas *image.Gray
}

func loadPNG(n string) image.Image {
	b, _ := assets.ReadFile("assets/" + n + ".png")
	im, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	return im
}

func loadFont(n string) (m map[string]glyphSet, g *image.Gray) {
	b, _ := assets.ReadFile("assets/font_" + n + ".json")
	if err := json.Unmarshal(b, &m); err != nil {
		panic(err)
	}
	a := loadPNG("font_" + n)
	if g, ok := a.(*image.Gray); ok {
		return m, g
	}
	g = image.NewGray(a.Bounds())
	draw.Draw(g, a.Bounds(), a, image.Point{}, draw.Src)
	return m, g
}

func newCanvas(scale string) *Canvas {
	s, _ := strconv.ParseFloat(scale, 64)
	c := &Canvas{S: s, W: int(W * s), H: int(H * s), scale: scale}
	c.Pix = make([]byte, c.W*c.H*4)
	c.fonts, c.atlas = loadFont(scale)
	r := loadPNG("art_" + scale)
	c.art = image.NewRGBA(r.Bounds())
	draw.Draw(c.art, r.Bounds(), r, image.Point{}, draw.Src)
	return c
}

// language switches the text. Letters a language needs are loaded only then.
func (c *Canvas) language(id string) {
	setLang(id)
	c.ext, c.extAtlas = nil, nil
	if g := fontGroup(id); g != "" {
		c.ext, c.extAtlas = loadFont(g + "_" + c.scale)
	}
	c.placeTabs()
}

func (c *Canvas) blend(x, y int, k rgb, a float64) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H || a <= 0 {
		return
	}
	p := c.Pix[(y*c.W+x)*4:]
	p[0] = byte(float64(p[0]) + (k.b-float64(p[0]))*a + .5)
	p[1] = byte(float64(p[1]) + (k.g-float64(p[1]))*a + .5)
	p[2] = byte(float64(p[2]) + (k.r-float64(p[2]))*a + .5)
}

// row fills a run of pixels that needs no blending.
func (c *Canvas) row(x0, x1, y int, k rgb) {
	if y < 0 || y >= c.H {
		return
	}
	x0, x1 = max(x0, 0), min(x1, c.W)
	if x0 >= x1 {
		return
	}
	p := c.Pix[(y*c.W+x0)*4 : (y*c.W+x1)*4]
	p[0], p[1], p[2] = byte(k.b+.5), byte(k.g+.5), byte(k.r+.5)
	for n := 4; n < len(p); n *= 2 {
		copy(p[n:], p[:n])
	}
}

func (c *Canvas) rect(b box, r float64, k rgb, alpha float64) {
	x, y, w, h, r := b.x*c.S, b.y*c.S, b.w*c.S, b.h*c.S, r*c.S
	cx, cy := x+w/2, y+h/2
	for j := int(y); j <= int(y+h); j++ {
		// The middle of a row between the corners is solid.
		in0, in1 := 0, 0
		if v := float64(j); alpha == 1 && v >= y+1 && v+1 <= y+h-1 {
			e := 1.0
			if v < y+r || v+1 > y+h-r {
				e = r + 1
			}
			in0, in1 = int(math.Ceil(x+e)), int(x+w-e)
			c.row(in0, in1, j, k)
		}
		for i := int(x); i <= int(x+w); i++ {
			if i >= in0 && i < in1 {
				i = in1
			}
			dx := math.Abs(float64(i)+.5-cx) - w/2 + r
			dy := math.Abs(float64(j)+.5-cy) - h/2 + r
			d := math.Min(math.Max(dx, dy), 0) + math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) - r
			c.blend(i, j, k, alpha*math.Max(0, math.Min(1, .5-d)))
		}
	}
}

// card is a panel with a thin edge.
func (c *Canvas) card(b box) {
	c.rect(b, 10, cEdge, 1)
	c.rect(box{b.x + 1, b.y + 1, b.w - 2, b.h - 2}, 9, cCard, 1)
}

// slab is the slanted shape of the tabs and Play, lighter at its top.
func (c *Canvas) slab(b box, r float64, top, low rgb) {
	x, y, w, h, r := b.x*c.S, b.y*c.S, b.w*c.S, b.h*c.S, r*c.S
	cx, cy := x+w/2, y+h/2
	over := int(h*lean/2) + 1
	for j := int(y); j <= int(y+h); j++ {
		m := math.Max(0, 1-(float64(j)-y)/(h*.6))
		k := rgb{low.r + (top.r-low.r)*m, low.g + (top.g-low.g)*m, low.b + (top.b-low.b)*m}
		in0, in1 := 0, 0
		if v := float64(j); v >= y+1 && v+1 <= y+h-1 {
			off := (cy - v - .5) * lean
			in0, in1 = int(math.Ceil(x+off+r+2)), int(x+w+off-r-2)
			c.row(in0, in1, j, k)
		}
		for i := int(x) - over; i <= int(x+w)+over; i++ {
			if i >= in0 && i < in1 {
				i = in1
			}
			dx := math.Abs(float64(i)+.5-(cy-float64(j)-.5)*lean-cx) - w/2 + r
			dy := math.Abs(float64(j)+.5-cy) - h/2 + r
			d := math.Min(math.Max(dx, dy), 0) + math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) - r
			c.blend(i, j, k, math.Max(0, math.Min(1, .5-d)))
		}
	}
}

// toggleAt is the switch, 44 by 24.
func (c *Canvas) toggleAt(x, y float64, on, enabled bool) {
	b, k, dot := box{x, y, 44, 24}, cLine, hex(0xffffff)
	if on {
		k, dot, x = cAcc, cInk, x+20
	}
	if !enabled {
		k, dot = cSurf, cEdge
	}
	c.rect(b, 12, k, 1)
	c.rect(box{x + 3, y + 3, 18, 18}, 9, dot, 1)
}

// picture draws a part of the art sheet, given in the sheet's own places, at x, y.
// With shade it is only a shape in that color, seen through by alpha.
func (c *Canvas) picture(from box, x, y float64, shade *rgb, alpha float64) {
	sx, sy, dx, dy := int(from.x*c.S), int(from.y*c.S), int(x*c.S), int(y*c.S)
	for j := 0; j < int(from.h*c.S); j++ {
		for i := 0; i < int(from.w*c.S); i++ {
			p := c.art.Pix[(sy+j)*c.art.Stride+(sx+i)*4:]
			a := float64(p[3]) / 255
			switch {
			case a == 0:
			case shade != nil:
				c.blend(dx+i, dy+j, *shade, a*alpha)
			default: // stored with its color already multiplied by a
				c.blend(dx+i, dy+j, rgb{float64(p[0]) / a, float64(p[1]) / a, float64(p[2]) / a}, a)
			}
		}
	}
}

type glyph struct {
	g     [4]float64
	half  [4]float64 // the same letter half a pixel further, w 0 when there is none
	h     int
	base  int
	left  int // room before the letter
	atlas *image.Gray
}

func (s glyphSet) glyph(g [4]float64, a *image.Gray) glyph {
	return glyph{g: g, h: s.H + 2*s.Pad, base: s.Asc + s.Pad, left: s.Left, atlas: a}
}

func thaiMark(r rune) bool {
	return r == 0x0e31 || r >= 0x0e34 && r <= 0x0e3a || r >= 0x0e47 && r <= 0x0e4e
}

// each calls fn for every letter. Thai marks stay with the letter they sit on.
func (c *Canvas) each(f, s string, fn func(glyph)) {
	r := []rune(s)
	if own := c.fonts[f].G; c.ext == nil {
		for _, x := range r {
			if _, ok := own[string(x)]; !ok && x != ' ' {
				if _, ok := c.fonts[f+"~"]; ok {
					f += "~"
				}
				break
			}
		}
	}
	for i := 0; i < len(r); {
		j := i + 1
		for j < len(r) && thaiMark(r[j]) {
			j++
		}
		k := string(r[i:j])
		i = j
		if g, ok := c.fonts[f].G[k]; ok {
			q := c.fonts[f].glyph(g, c.atlas)
			q.half = c.fonts[f+"^"].G[k]
			fn(q)
		} else if g, ok := c.ext[f].G[k]; ok {
			fn(c.ext[f].glyph(g, c.extAtlas))
		} else if g, ok := c.fonts[f+"~"].G[k]; ok {
			fn(c.fonts[f+"~"].glyph(g, c.atlas))
		} else {
			fn(c.fonts[f].glyph(c.fonts[f].G["?"], c.atlas))
		}
	}
}

func (c *Canvas) width(f, s string) float64 {
	t := 0.0
	c.each(f, s, func(g glyph) { t += g.g[3] })
	return t / c.S
}

// fit shortens a text at its end.
func (c *Canvas) fit(f, s string, w float64) string {
	if c.width(f, s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && c.width(f, string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// label draws a text that may be long in some languages: smaller first, shortened last.
func (c *Canvas) label(f string, x, y float64, s string, k rgb, w float64) {
	if c.width(f, s) > w && f != "small" {
		y += float64(c.fonts[f].H-c.fonts["small"].H) / c.S / 2
		f = "small"
	}
	c.text(f, x, y, c.fit(f, s, w), k)
}

// text draws s with its top-left corner at x,y.
func (c *Canvas) text(f string, x, y float64, s string, k rgb) {
	px, py := x*c.S, int(math.Round(y*c.S))
	c.each(f, s, func(q glyph) {
		g, ox, oy := q.g, int(math.Round(px))-q.left, py+c.fonts[f].Asc-q.base
		if at := px - math.Floor(px); q.half[2] > 0 && at >= .25 && at < .75 {
			g, ox = q.half, int(px)-q.left
		}
		for j := 0; j < q.h; j++ {
			line := q.atlas.Pix[(int(g[1])+j)*q.atlas.Stride+int(g[0]):]
			for i := 0; i < int(g[2]); i++ {
				if a := line[i]; a > 0 {
					c.blend(ox+i, oy+j, k, float64(a)/255)
				}
			}
		}
		px += g[3]
	})
}

func (c *Canvas) center(f string, b box, s string, k rgb) {
	if c.width(f, s) > b.w-12 {
		f = "small"
	}
	s = c.fit(f, s, b.w-8)
	h := float64(c.fonts[f].H) / c.S
	c.text(f, b.x+(b.w-c.width(f, s))/2, b.y+(b.h-h)/2, s, k)
}

// fitLeft shortens a path from the front so the file name stays readable.
func (c *Canvas) fitLeft(f, s string, w float64) string {
	if c.width(f, s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && c.width(f, "…"+string(r)) > w {
		r = r[1:]
	}
	return "…" + string(r)
}

func (c *Canvas) wrap(f, s string, w float64) []string {
	var out []string
	line, word := "", ""
	push := func() {
		if line != "" && c.width(f, line+" "+word) > w {
			out = append(out, line)
			line = word
		} else if line == "" {
			line = word
		} else {
			line += " " + word
		}
		word = ""
	}
	for _, r := range s {
		if r == ' ' {
			push()
		} else {
			word += string(r)
		}
	}
	push()
	return append(out, line)
}

// wrapText wraps a translated text. Arabic and Persian are kept as they look, so their first word is the last one.
func (c *Canvas) wrapText(f, s string, w float64) []string {
	if langID != "ar" && langID != "fa" || !strings.ContainsFunc(s, func(r rune) bool { return r >= 0x600 }) {
		return c.wrap(f, s, w)
	}
	words := strings.Split(s, " ")
	var out []string
	line := ""
	for i := len(words) - 1; i >= 0; i-- {
		if n := strings.TrimSpace(words[i] + " " + line); line == "" || c.width(f, n) <= w {
			line = n
		} else {
			out, line = append(out, line), words[i]
		}
	}
	return append(out, line)
}

func (c *Canvas) draw(a *App) {
	c.paint(a)
	if b, ok := layout(a)[a.Focus]; ok && a.Focus != hNone {
		c.ring(b)
	}
}

type session struct{ n, cpu, gpu float64 }

func (s *session) add(cpu, gpu float64) {
	if cpu >= 0 && gpu >= 0 {
		s.n++
		s.cpu += cpu
		s.gpu += gpu
	}
}

func (s session) report(profile int) string {
	if s.n < 15 {
		return "Game closed."
	}
	c, g := s.cpu/s.n, s.gpu/s.n
	t := fmt.Sprintf("Last session averaged %.0f%% CPU and %.0f%% GPU. ", c, g)
	switch {
	case g >= 85:
		return t + "The GPU is fully busy, which is what you want."
	case c >= 75 && (profile == 1 || profile == 3):
		return t + "The CPU is the limit, even on the lightest profile."
	case c >= 75:
		return t + "The CPU is the limit. Try Highest FPS."
	}
	return t + "Neither was maxed out, so a frame cap or loading was likely the limit."
}
