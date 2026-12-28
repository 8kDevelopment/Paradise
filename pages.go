package main

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	presetY = 172.0
	rowsY   = 236.0
	rowH    = 40.0
	gameH   = 42.0
)

// The switches on the Game page, by their number among the options. -1 is Game goes first.
var gameRows = []int{-1, 0, 1, 9, 10, 2, 3, 4, 5, 7}

var optNames = [11][2]string{
	{"Skip intro", "Straight to the menu"}, {"Load mods", "From the mods folder"},
	{"Rain fix", "Correction by VODKA"}, {"Weather fix", "Correction by VODKA"},
	{"Async compute", "Lets the GPU overlap work"}, {"Road loading fix", "Uses more CPU"},
	{"V-Sync 60 FPS", "Stops screen tearing"}, {"Fixed streaming memory", "Set to 3400 MB"},
	{"Frame cap", "Off removes the 60 FPS limit"}, {"Keyboard and mouse", "Mouse aim, no controller"},
	{"Fast loading", "Quicker start, may stutter"},
}

// fullName takes the place of Async compute, which Paradise never uses on Intel Arc.
var fullName = [2]string{"Full Arc GPU use (test)", "More work at once on the card. Can crash"}

func optName(i int) [2]string {
	if i == 4 && isArc(hw) {
		return fullName
	}
	return optNames[i]
}

func optOn(o Options) [11]bool {
	if isArc(hw) {
		o.Async = o.Full
	}
	return [11]bool{o.SkipIntro, o.Mods, o.RainFix, o.WeatherFix, o.Async, o.RoadFix, o.VSync, o.StreamMem, !o.Unlock, !o.Pad, !o.SlowLoad}
}

// Rows of the Graphics page.
const (
	gRes   = rowsY
	graphH = 37.0 // one more row than the other pages
	gScale = gRes + graphH
	gHead  = gScale + graphH + 2
	gReal  = gHead + 28
	gGen   = gReal + graphH
	gType  = gGen + graphH
	gLimit = gType + graphH
	gCap   = gLimit + graphH
	gSync  = gCap + graphH
)

func rowBox(y, h float64) box { return box{left, y, mainW, h} }

// layout returns everything that can be pressed.
func layout(a *App) map[int]box {
	m := map[int]box{}
	frameHits(a, m)
	if a.Web != "" {
		return m
	}
	const R = left + mainW // the right edge of the page
	switch a.Tab {
	case 0:
		for i := range profiles {
			m[hP0+i] = box{left + float64(i)*256, presetY, 252, 48}
		}
		for i := range resolutions {
			m[hRes+i] = box{R - 12 - 4*102 + float64(i)*102, gRes + 3, 102, 31}
		}
		m[hReal], m[hFrameGen] = rowBox(gReal, graphH), rowBox(gGen, graphH)
		m[hGenDn], m[hGenUp] = box{R - 216, gType + 2, 40, 34}, box{R - 52, gType + 2, 40, 34}
		m[hScaleDn], m[hScaleUp] = box{R - 216, gScale + 2, 40, 34}, box{R - 52, gScale + 2, 40, 34}
		m[hLimDn], m[hLimUp] = box{R - 216, gLimit + 2, 40, 34}, box{R - 52, gLimit + 2, 40, 34}
		m[hOpt+8], m[hOpt+6] = rowBox(gCap, graphH), rowBox(gSync, graphH)
	case 1:
		for i, o := range gameRows {
			id := hOpt + o
			if o < 0 {
				id = hBoost
			}
			m[id] = rowBox(156+float64(i)*gameH, gameH)
		}
	case tabFiles:
		m[hGame], m[hVodka] = rowBox(160, 64), rowBox(228, 64)
	case 2:
		switch a.SaveView {
		case 0:
			m[hBackNow], m[hBackDir] = box{R - 292, pageY, 142, 34}, box{R - 142, pageY, 142, 34}
		case 1:
			m[hPrev], m[hNext] = box{R - 100, pageY, 46, 34}, box{R - 46, pageY, 46, 34}
		case 2:
			m[hFolder] = box{R - 160, pageY, 160, 34}
		}
		for i := 0; i < a.saveRows(); i++ {
			m[hBak+i] = rowBox(166+float64(i)*62, 56)
		}
	case 3:
		if a.ModView == 1 {
			m[hUpMods], m[hFile] = box{R - 300, pageY + 6, 144, 34}, box{R - 148, pageY + 6, 136, 34}
			if len(a.Installed) > instPerPage {
				m[hPrev], m[hNext] = box{R - 100, 496, 46, 34}, box{R - 46, 496, 46, 34}
			}
			for i := 0; i < a.modRows(); i++ {
				y := 178 + float64(i)*62
				m[hModDel+i], m[hModOn+i] = box{R - 200, y + 11, 112, 34}, box{R - 72, y + 11, 62, 34}
			}
			break
		}
		m[hMusic], m[hRadio] = box{R - 300, pageY + 6, 168, 34}, box{R - 124, pageY + 6, 112, 34}
		m[hSearch], m[hPrev], m[hNext], m[hFile] = box{left, 176, 456, 34}, box{left + 464, 176, 46, 34}, box{left + 518, 176, 46, 34}, box{R - 148, 176, 148, 34}
		for i := 0; i < a.modRows(); i++ {
			y := 220 + float64(i)*70
			m[hModPage+i], m[hMod+i] = box{left, y, mainW - 130, 64}, box{R - 124, y + 15, 112, 34}
		}
	case tabSite:
		for i, id := range []int{hWin, hHere, hFile, hExt} {
			m[id] = box{left + 16 + float64(i)*172, 206, 164, 36}
		}
	case tabOld:
		m[hUpdate], m[hVerFile] = box{R - 156, pageY + 24, 140, 44}, box{R - 150, 226, 150, 34}
		if a.pages() > 1 {
			m[hPrev], m[hNext] = box{R - 258, 226, 46, 34}, box{R - 204, 226, 46, 34}
		}
		for i := 0; i < a.oldRows(); i++ {
			m[hOld+i] = rowBox(270+float64(i)*56, 52)
		}
	case 4:
		m[hNV], m[hAMD], m[hIntel] = box{R - 354, pageY, 118, 34}, box{R - 236, pageY, 118, 34}, box{R - 118, pageY, 118, 34}
		for i := range versions {
			y := 166 + float64(i)*76
			m[hGet+i], m[hUse+i] = box{R - 316, y + 18, 104, 34}, box{R - 108, y + 18, 96, 34}
			if versions[i].canBuild() {
				m[hBuild+i] = box{R - 206, y + 18, 92, 34}
			}
		}
	case 5:
		for i := range tools {
			m[hTool+i] = rowBox(pageY+float64(i)*56, 52)
		}
	case tabSix:
		m[hLocal], m[hSixWeb] = box{left, pageY, 150, 34}, box{left + 150, pageY, 150, 34}
		for i, ids := range [][]int{{hDev, hDevOpen}, {hNew, hCheck, hProj}, {hSixPick, hSixRun}} {
			for j, id := range ids {
				m[id] = box{left + 16 + float64(j)*138, 164 + float64(i)*134 + 74, 130, 34}
			}
		}
	case tabLang:
		for i := range languages {
			m[hLang+i] = box{left + float64(i%3)*240, pageY + float64(i/3)*62, 240, 50}
		}
	}
	return m
}

func (c *Canvas) paint(a *App) {
	for y := 0; y < c.H; y++ {
		c.row(0, c.W, y, cBg)
	}
	if a.Web != "" {
		c.drawWeb(a)
		return
	}
	hits := layout(a)
	c.header(a)
	const R = left + mainW
	btn := func(id int, s string, on bool) { c.button(a, hits[id], id, s, on) }
	idle := a.Busy == ""
	can := a.Vodka != "" && idle
	toggle := func(id int, name string, on, enabled bool) {
		b := hits[id]
		c.line(b, name, a.Hover == id, enabled)
		c.toggleAt(R-12-44, b.y+(b.h-24)/2, on, enabled)
	}
	title := func(s string) { c.text("h1", left, pageY, s, cText) }
	pager := func() {
		btn(hPrev, "<", a.Page > 0)
		btn(hNext, ">", a.Page < a.pages()-1)
	}
	// row is an entry in a list, with a thin line under it.
	row := func(b box, hover bool) {
		if hover {
			c.card(b)
		}
		c.rect(box{b.x, b.y + b.h + 2, b.w, 1}, 0, cSurf, 1)
	}
	// act is what a press on a row does, written at its right like a button.
	act := func(b box, id int, s string, on bool) {
		w := math.Max(96, math.Min(150, c.width("bold", tr(s))+30))
		c.button(a, box{b.x + b.w - w - 12, b.y + (b.h-34)/2, w, 34}, id, s, on)
	}
	empty := func(y float64, s, more string) {
		c.card(rowBox(y, 76))
		c.text("bold", left+16, y+16, s, cText)
		c.text("small", left+16, y+42, more, cDim)
	}

	side := pageY
	switch a.Tab {
	case 0:
		side = rowsY
		s := tr(profiles[a.Profile].Name)
		if hw.GPU != "" {
			s += " · " + shortName(hw.GPU)
		}
		title(s)
		c.text("bold", left+6, 148, tr("Quality preset"), cDim)
		for i, p := range profiles {
			b, on := hits[hP0+i], a.Profile == i
			top, low, t, shade, alpha := cSurf, cSurf, cText, cText, .13
			if on {
				top, low, t, shade, alpha = cSlab, cAcc, cInk, cInk, .16
			} else if a.Hover == hP0+i {
				top, low = cSurfH, cSurfH
			}
			c.slab(box{b.x + 5, b.y, b.w - 8, b.h}, 8, top, low)
			c.picture(box{32, 0, 80, 48}, b.x+b.w-92, b.y, &shade, alpha)
			f := "preset"
			n := c.fit(f, tr(p.Name), b.w-60)
			c.text(f, b.x+26, c.middle(f, b), n, t)
		}

		o := a.Opt
		c.line(rowBox(gRes, graphH), "Resolution", false, true)
		for i, r := range resolutions {
			c.choice(hits[hRes+i], r, o.Res == i, a.Hover == hRes+i)
		}
		sc := max(0, slices.Index(scales, o.Scale))
		c.line(rowBox(gScale, graphH), "Upscaling quality", a.Hover == hScaleDn || a.Hover == hScaleUp, true)
		c.stepper(a, box{R - 216, gScale + 2, 204, 34}, hScaleDn, hScaleUp, scaleName(o.Scale), sc, len(scales), true)
		c.text("head", left+12, gHead+4, "FPS", cText)
		toggle(hReal, "Real FPS", o.Real, true)
		fg := profiles[a.Profile].FrameGen
		toggle(hFrameGen, "Frame generation", a.FrameGen && fg, fg)
		list, gen := genChoices(hw, a.Vodka), "Auto"
		gi := max(0, slices.Index(list, o.Gen))
		if gi > 0 {
			gen = genName(o.Gen)
		}
		c.line(rowBox(gType, graphH), "Frame generation type", a.Hover == hGenDn || a.Hover == hGenUp, fg && a.FrameGen)
		c.stepper(a, box{R - 216, gType + 2, 204, 34}, hGenDn, hGenUp, gen, gi, len(list), fg && a.FrameGen)
		at, lim := max(0, slices.Index(fpsLimits, o.Limit)), "Auto"
		if o.Limit > 0 {
			lim = strconv.Itoa(o.Limit)
		}
		if o.Unlock {
			lim = "–"
		}
		c.line(rowBox(gLimit, graphH), "FPS limit", a.Hover == hLimDn || a.Hover == hLimUp, true)
		c.stepper(a, box{R - 216, gLimit + 2, 204, 34}, hLimDn, hLimUp, lim, at, len(fpsLimits), true)
		toggle(hOpt+8, "Frame cap", !o.Unlock, true)
		toggle(hOpt+6, "V-Sync 60 FPS", o.VSync, true)
	case 1:
		title(tr("Game"))
		on := optOn(a.Opt)
		for _, i := range gameRows {
			if i < 0 {
				toggle(hBoost, "Game goes first", a.Boost, true)
			} else {
				toggle(hOpt+i, optName(i)[0], on[i], true)
			}
		}
	case tabFiles:
		title(tr("Files"))
		file := func(id int, n, p, missing string) {
			b := hits[id]
			row(b, a.Hover == id)
			if id == hVodka && isCore(p) {
				n = "Paradise Core"
			}
			c.label("bold", b.x+14, b.y+12, tr(n), cText, 420)
			l, k := c.fitLeft("small", p, 520), cDim
			s := "Change"
			if p == "" {
				l, k, s = missing, cWarn, "Choose"
			}
			c.text("small", b.x+14, b.y+34, l, k)
			act(b, id, s, idle)
		}
		file(hGame, "Game", a.Game, "Find game_scarlett_master.exe")
		file(hVodka, "Core", a.Vodka, "Find vodka.exe")
	case 2:
		note, none, more := "", "", ""
		switch a.SaveView {
		case 0:
			note = "Made every 10 minutes and after you quit"
			btn(hBackNow, "Back up now", a.Vodka != "")
			btn(hBackDir, "Open folder", true)
			none, more = "No backups yet", "Paradise makes the first one while you play."
		case 1:
			note = "Start from another point. Your own saves are kept."
			pager()
		case 2:
			note = "Continue your game from another launcher."
			btn(hFolder, "Choose folder", can)
			none, more = "No other saves found on this PC", "If you know where they are, press Choose folder and pick the folder named saves."
		}
		c.text("small", left+2, pageY+9, note, cDim)
		if a.saveRows() == 0 {
			empty(166, none, more)
		}
		for i := 0; i < a.saveRows(); i++ {
			id := hBak + i
			b := hits[id]
			row(b, a.Hover == id)
			var n, l, s string
			switch a.SaveView {
			case 0:
				x := a.Backups[i]
				n, l, s = x.When.Format("Mon Jan 2, 3:04 PM"), fmt.Sprintf("%.1f MB", float64(x.Size)/1e6), "Restore"
			case 1:
				x := stories[a.Page*savesPerPage+i]
				n, l, s = x.Title(), fmt.Sprintf("%.1f MB", float64(x.Size)/1e6), "Use"
			case 2:
				n, l, s = a.Sources[i].Name, a.Sources[i].line(), "Transfer"
			}
			c.label("bold", b.x+14, b.y+8, n, cText, 500)
			c.text("small", b.x+14, b.y+30, c.fit("small", l, 500), cDim)
			act(b, id, s, can)
		}
	case 3:
		c.card(rowBox(pageY, 46))
		if a.ModView == 1 {
			c.label("bold", left+16, pageY+4, tr("Update mods"), cText, 380)
			c.label("small", left+16, pageY+23, tr("Gets the newest versions for your VODKA"), cDim, 380)
			btn(hUpMods, "Update all", can && len(a.Installed) > 0)
			btn(hFile, "Install file", can)
			if _, ok := hits[hPrev]; ok {
				pager()
			}
			if len(a.Installed) == 0 {
				empty(178, "No mods installed", "Mods you add show up here, whoever installed them.")
			}
			for i := 0; i < a.modRows(); i++ {
				m, b := a.Installed[a.Page*instPerPage+i], rowBox(178+float64(i)*62, 56)
				row(b, false)
				k := cText
				if !m.On {
					k = cFaint
				}
				c.label("bold", b.x+14, b.y+8, m.Name, k, 480)
				l := filepath.Base(m.Files[0]) + ", in " + m.Where
				if m.Pkg != "" {
					l = "VISE mod, in packages"
				}
				if len(m.Files) > 1 {
					l = fmt.Sprintf("%d files, in %s", len(m.Files), m.Where)
				}
				if m.Tag != "" {
					l = m.Tag + ", " + l
				}
				c.text("small", b.x+14, b.y+30, c.fit("small", l, 480), cDim)
				btn(hModDel+i, "Remove", idle)
				t := hits[hModOn+i]
				c.toggleAt(t.x+6, t.y+5, m.On, true)
			}
			break
		}
		c.label("bold", left+16, pageY+4, tr("Custom Radio"), cText, 380)
		c.label("small", left+16, pageY+23, tr("Your own music on an in-game station."), cDim, 380)
		btn(hMusic, "Music folder", a.Vodka != "")
		btn(hRadio, "Install", can)
		btn(hFile, "Install file", can)
		b := hits[hSearch]
		c.rect(b, 7, cSurf, 1)
		if a.Search == "" {
			c.label("body", b.x+14, c.middle("body", b), tr("Type to search"), cDim, 420)
		} else {
			s := c.fitLeft("body", a.Search, 410)
			c.text("body", b.x+14, c.middle("body", b), s, cText)
			c.rect(box{b.x + 16 + c.width("body", s), b.y + 8, 2, 18}, 1, cAcc, 1)
		}
		pager()
		if a.modRows() == 0 {
			s := "No mods match your search."
			if a.Loading {
				s = "Loading the mod list…"
			} else if len(a.Mods) == 0 {
				s = "The mod list is not available right now. Open this tab again to retry."
			}
			c.text("body", left+14, 240, s, cDim)
		}
		for i := 0; i < a.modRows(); i++ {
			m, b := a.Shown[a.Page*modsPerPage+i], rowBox(220+float64(i)*70, 64)
			row(b, a.Hover == hModPage+i)
			n := c.fit("bold", m.Name, 300)
			c.text("bold", b.x+14, b.y+11, n, cText)
			info, _, _ := strings.Cut(m.Repo, "/")
			if m.Total > 0 {
				info += fmt.Sprintf(" · works for %d of %d", m.Yes, m.Total)
			}
			c.text("small", b.x+26+c.width("bold", n), b.y+13, c.fit("small", info, 560-c.width("bold", n)), cFaint)
			c.text("small", b.x+14, b.y+35, c.fit("small", m.Summary, 560), cDim)
			btn(hMod+i, "Install", can)
		}
	case 4:
		c.label("h1", left, pageY+2, tr("Graphics card"), cText, 350)
		for i, n := range []string{"NVIDIA", "AMD", "Intel"} {
			c.choice(hits[hNV+i], n, a.Brand == i, a.Hover == hNV+i)
		}
		for i, v := range versions {
			b := rowBox(166+float64(i)*76, 70)
			row(b, false)
			c.text("bold", b.x+14, b.y+8, v.Name, cText)
			for j, l := range c.wrap("small", v.Line, 380) {
				if j < 2 {
					c.text("small", b.x+14, b.y+29+float64(j)*17, l, cDim)
				}
			}
			btn(hGet+i, "Download", idle)
			if _, ok := hits[hBuild+i]; ok {
				btn(hBuild+i, "Build", idle)
			}
			if a.Built[i] != "" && strings.EqualFold(a.Built[i], a.Vodka) {
				c.center("bold", hits[hUse+i], tr("In use"), cOk)
			} else if a.Built[i] != "" {
				btn(hUse+i, "Use", idle)
			}
		}
	case 5:
		for i, x := range tools {
			id := hTool + i
			b, on := hits[id], toolReady(a, i)
			row(b, a.Hover == id && on)
			l := tr(x.Line)
			switch i {
			case 3:
				l = "–"
				if a.Vodka != "" {
					l = c.fitLeft("small", filepath.Dir(a.Vodka), 520)
				}
			case 5:
				for _, g := range languages {
					if g.ID == a.Lang || g.ID == "en" && a.Lang == "" {
						l = g.Name
					}
				}
			}
			c.label("bold", b.x+14, b.y+6, tr(x.Name), cText, 520)
			c.label("small", b.x+14, b.y+28, l, cDim, 540)
			act(b, id, x.Button, on)
		}
	case tabSix:
		c.choice(hits[hLocal], tr("Local host"), true, false)
		c.choice(hits[hSixWeb], tr("Website"), false, a.Hover == hSixWeb)
		card := func(i int, name, line string) {
			y := 164 + float64(i)*134
			c.card(rowBox(y, 122))
			c.text("bold", left+16, y+13, tr(name), cText)
			for j, l := range c.wrap("small", line, 680) {
				if j < 2 {
					c.text("small", left+16, y+35+float64(j)*17, l, cDim)
				}
			}
		}
		s, b := "Opens your scripts' pages without the game, and reloads them when you save a file.", "Start"
		if a.DevOn {
			s, b = "Running at http://"+devAddr+". Only this PC can reach it.", "Stop"
		}
		card(0, "Page tester", s)
		btn(hDev, b, true)
		btn(hDevOpen, "Open", a.DevOn)
		s = "New script makes a working example with a page, client.lua and server.lua."
		if a.Scripts > 0 {
			s = fmt.Sprintf("%d in your test server. Check finds missing files before the server does.", a.Scripts)
		}
		card(1, "Test scripts", s)
		btn(hNew, "New script", true)
		btn(hCheck, "Check", a.Scripts > 0)
		btn(hProj, "Open folder", true)
		s = "SixM has not released its server yet. When you have 6m-serveur.exe, choose it here."
		if a.SixRunning {
			s = "Running. Join from SixM with 127.0.0.1:30120. To stop it, type quit in its window."
		} else if a.SixExe != "" {
			s = "Ready to start with your test scripts. Only this PC can join."
		}
		card(2, "SixM server", s)
		btn(hSixPick, "Choose", !a.SixRunning)
		btn(hSixRun, "Start", a.SixExe != "" && !a.SixRunning)
	case tabSite:
		c.card(rowBox(pageY, 142))
		s := "Opens gta6-mods.fr in its own Paradise window that you can move and resize."
		if a.SiteOpen {
			s = "The site is open in its own window. It closes when you press Play, to free memory."
		}
		c.text("head", left+16, pageY+14, "GTA6 Mods", cText)
		c.text("small", left+16, pageY+40, s, cDim)
		c.text("small", left+16, pageY+58, "Downloaded a mod there? Press Install file.", cDim)
		btn(hWin, "Show window", true)
		btn(hHere, "Show here", true)
		btn(hFile, "Install file", can)
		btn(hExt, "Browser", true)
	case tabOld:
		c.card(rowBox(pageY, 92))
		c.label("h1", left+16, pageY+10, tr("Update Paradise"), cText, 520)
		c.text("small", left+16, pageY+42, "You have version "+appVersion+".", cDim)
		note, k, ink := a.UpNote, cSurf, cText
		if a.Newest.Version != "" {
			note, k, ink = "Version "+a.Newest.Version+" is ready. Your settings, saves and mods stay.", cAcc, cInk
		}
		c.text("small", left+16, pageY+61, c.fit("small", note, 520), cDim)
		b := hits[hUpdate]
		if !idle {
			k, ink = cSurf, cLine
		}
		c.rect(b, 7, k, 1)
		if idle && a.Hover == hUpdate {
			c.rect(b, 7, hex(0xffffff), .15)
		}
		c.center("btn", b, "UPDATE", ink)
		c.label("head", left+2, 233, tr("Previous versions"), cText, 440)
		if a.pages() > 1 {
			pager()
		}
		btn(hVerFile, "Choose file", idle)
		if len(a.Older) == 0 {
			empty(270, "No earlier version yet", "Paradise keeps every version you run from 1.6.0 on. Have an older Paradise.zip? Press Choose file.")
		}
		for i := 0; i < a.oldRows(); i++ {
			id := hOld + i
			b, r := hits[id], a.Older[a.Page*oldPerPage+i]
			row(b, a.Hover == id)
			c.text("bold", b.x+14, b.y+6, "Paradise "+r.Version, cText)
			l := "Kept on this PC"
			if r.File == "" {
				l = "Downloads from GitHub"
			}
			c.text("small", b.x+14, b.y+27, l, cDim)
			act(b, id, "DOWNGRADE", idle)
		}
	case tabLang:
		for i, g := range languages {
			c.choice(hits[hLang+i], g.Name, g.ID == a.Lang || g.ID == "en" && a.Lang == "", a.Hover == hLang+i)
		}
	}
	c.side(a, side)
	c.bar(a)
}

// about explains what is under the pointer.
func about(a *App) (name, text string) {
	switch h := a.Hover; {
	case h >= hP0 && h <= hP3:
		return profiles[h-hP0].Name, profiles[h-hP0].Line
	case h == hReal:
		return "Real FPS", "No generated frames, lighter picture"
	case h == hFrameGen:
		if !profiles[a.Profile].FrameGen {
			return "Frame generation", "Off in this profile"
		}
		return "Frame generation", "2x, made by the GPU"
	case (h == hGenDn || h == hGenUp) && a.Tab == 0:
		if a.Opt.Gen != "" {
			return "Frame generation type", genAbout(a.Opt.Gen)
		}
		return "Frame generation type", "Auto picks the best one for your card"
	case h == hScaleDn || h == hScaleUp:
		return "Upscaling quality", scaleAbout(a.Opt)
	case h == hLimDn || h == hLimUp:
		return "FPS limit", "Auto uses your profile"
	case h == hBoost:
		return "Game goes first", "Over background apps"
	case h >= hOpt && h < hOpt+len(optNames):
		n := optName(h - hOpt)
		return n[0], n[1]
	}
	return profiles[a.Profile].Name, profiles[a.Profile].Line
}

// side is the column on the right: how busy the PC is, and what the setting under the pointer does.
func (c *Canvas) side(a *App, y float64) {
	c.card(box{sideX, y, sideW, 158})
	for i, m := range []struct {
		n string
		v float64
	}{{"VRAM", a.VRAM}, {"GPU", a.GPU}, {"CPU", a.CPU}, {"RAM", a.RAM}} {
		y := y + 11 + float64(i)*36
		c.text("bold", sideX+16, y, m.n, cText)
		s := "–"
		w := sideW - 32.0
		c.rect(box{sideX + 16, y + 21, w, 5}, 2.5, cSurf, 1)
		if m.v >= 0 {
			s = fmt.Sprintf("%.0f%%", m.v)
			k := cText
			if m.v >= 92 {
				k = cWarn
			}
			if m.v > 0 {
				c.rect(box{sideX + 16, y + 21, math.Max(5, w*math.Min(m.v, 100)/100), 5}, 2.5, k, 1)
			}
		}
		c.text("bold", right-16-c.width("bold", s), y, s, cDim)
	}

	y += 168
	name, text := about(a)
	lines := c.wrapText("small", tr(text), sideW-32)
	if len(lines) > 5 {
		lines = append(lines[:4], c.fit("small", strings.Join(lines[4:], " "), sideW-32))
	}
	var pc []string
	l1, l2 := hw.lines()
	for _, l := range []string{l1, l2, playTime(a.Played)} {
		if l != "" {
			pc = append(pc, c.fit("small", l, sideW-32))
		}
	}
	h := 62 + float64(len(lines)+len(pc))*18
	c.card(box{sideX, y, sideW, h})
	c.label("head", sideX+16, y+12, tr(name), cText, sideW-32)
	for i, l := range lines {
		c.text("small", sideX+16, y+37+float64(i)*18, l, cDim)
	}
	for i, l := range pc {
		c.text("small", sideX+16, y+49+float64(len(lines)+i)*18, l, cFaint)
	}
}
