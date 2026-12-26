//go:build !windows

package main

import (
	"image"
	"image/png"
	"os"
	"time"
)

// Development preview: writes the screens to PNG files.
func main() {
	coreMemo.path, coreMemo.ok = `D:\Paradise Core\vodka.exe`, true
	a := App{FrameGen: true, Boost: true, CPU: 24, GPU: 6, RAM: 38, VRAM: 14, Status: "Choose your game and vodka.exe to start.", Hover: hP1}
	b := App{Profile: 2, FrameGen: true, Boost: false, CPU: 97, GPU: 52, RAM: 71, VRAM: 88, Busy: "game",
		Game: `D:\Games\A very long folder name that keeps going\Xbox Series Title\game_scarlett_master.exe`, Vodka: `D:\Paradise Core\vodka.exe`,
		Status: "The game closed after 4 seconds. Details are in paradise.log, in the folder that opens when you type %LOCALAPPDATA%\\Paradise in Explorer.", Bad: true}
	d := a
	d.Game, d.Vodka, d.Hover, d.GPU, d.VRAM = `D:\GTA\game_scarlett_master.exe`, `C:\Games\VODKA\vodka.exe`, hPlay, -1, -1
	d.Status = session{100, 9400, 5100}.report(0)
	now := time.Date(2026, 12, 25, 21, 4, 0, 0, time.Local)
	d.Opt, d.Played, d.Hover = defaultOptions(), 12300, 0
	o, sv, tl := d, d, d
	o.Tab, sv.Tab, tl.Tab, tl.Hover = 1, 2, 5, hTool
	o.Status = "Ready."
	for i := 0; i < 7; i++ {
		sv.Backups = append(sv.Backups, Backup{"", now.Add(-time.Duration(i*i) * 37 * time.Minute), 6310554})
	}
	d.Lang = os.Getenv("PLANG")
	o.Lang, sv.Lang, tl.Lang = d.Lang, d.Lang, d.Lang
	md, vs, lg := d, d, d
	md.Tab, vs.Tab, lg.Tab = 3, 4, tabLang
	for i := 0; i < 9; i++ {
		md.Mods = append(md.Mods, Mod{Name: "Sample mod " + string(rune('A'+i)), Repo: "author/repo", Summary: "A short description of what the mod changes, which can run on for quite a long time before it stops.", Yes: 9, Total: 11})
	}
	md.Shown = md.Mods
	vs.Built[0], vs.Built[1] = d.Vodka, "x"
	hw = Hardware{CPU: "AMD Ryzen 5 1400 Quad-Core Processor", GPU: "NVIDIA GeForce RTX 5050", Cores: 4, Sockets: 1, AVX2: true, VRAM: 8, RAM: 32}
	sx, wb, we := d, d, d
	sx.Tab, sx.DevOn, sx.Scripts, sx.Focus = tabSix, true, 2, hDevOpen
	wb.Tab, wb.Web = tabSite, siteMods
	we.Tab, we.Web, we.WebErr = tabSix, siteSix, "Showing websites here needs Microsoft Edge WebView2, which is missing on this PC. Press Browser to open the page in your own browser."
	st := sv
	st.SaveView = 1
	tr0, mm, ws, ol := sv, md, d, d
	tr0.SaveView = 2
	tr0.Sources = []Source{{"LarpCity", "", "Dubious Provenance", 42, now}, {"VODKA or original LARP", "", "The End of the Road", 100, now.Add(-50 * time.Hour)}}
	mm.ModView = 1
	mm.Installed = []Installed{{Name: "Cool cars", Tag: "v1.2", Files: []string{"cool.dll", "cool.ini"}, On: true, Where: "mods"}, {Name: "gta6-custom-radio", Files: []string{"gta6-custom-radio.asi"}, On: true, Where: "plugins"}, {Name: "Old trainer", Files: []string{"trainer.dll"}, Where: "mods"},
		{Name: "homestead", Files: []string{"homestead.dll"}, On: true, Where: "mods"}, {Name: "VISE", Files: []string{"xinput1_4.dll"}, On: true, Where: "the VODKA folder"}, {Name: "Sixth", Files: []string{"six.dll"}, On: true, Where: "mods"}}
	ws.Tab, ws.SiteOpen = tabSite, true
	ol.Tab, ol.Older = tabOld, []Release{{Version: "1.6.2", File: "x"}, {Version: "1.6.1", URL: "y"}, {Version: "1.6.0"}, {Version: "1.5.0"}, {Version: "1.4.0"}, {Version: "1.3.0"}}
	ol.Newest, ol.Status = Release{Version: "1.8.0"}, "Ready."
	oe := d
	oe.Tab, oe.UpNote, oe.Status = tabOld, "Press UPDATE, then choose the new Paradise.zip.", "Ready."
	gm, fi, mn, nw := d, d, d, a
	gm.Tab, gm.Hover, fi.Tab, mn.Menu, mn.Hover = 1, hOpt+5, tabFiles, true, hItem
	mn.CPU, mn.GPU, mn.VRAM, mn.Newest, mn.Status = 41, 63, 71, Release{Version: "2.0.0"}, "Ready."
	nw.Tab = tabFiles
	for n, s := range map[string]struct {
		z string
		a *App
	}{"g": {"1", &gm}, "f": {"1", &fi}, "n": {"1", &mn}, "N": {"1", &nw}, "a": {"1", &a}, "b": {"1.5", &b}, "c": {"1", &d}, "o": {"1", &o}, "s": {"1", &sv}, "S": {"1", &st}, "m": {"1", &md}, "v": {"1", &vs}, "t": {"1", &tl}, "l": {"1.25", &lg}, "x": {"1", &sx}, "w": {"1", &wb}, "e": {"1", &we}, "T": {"1", &tr0}, "M": {"1", &mm}, "W": {"1", &ws}, "O": {"1", &ol}, "E": {"1", &oe}} {
		c := newCanvas(s.z)
		c.language(s.a.Lang)
		c.draw(s.a)
		im := image.NewRGBA(image.Rect(0, 0, c.W, c.H))
		for i := 0; i < len(c.Pix); i += 4 {
			im.Pix[i], im.Pix[i+1], im.Pix[i+2], im.Pix[i+3] = c.Pix[i+2], c.Pix[i+1], c.Pix[i], 255
		}
		f, _ := os.Create("/tmp/p" + d.Lang + "_" + n + ".png")
		png.Encode(f, im)
		f.Close()
	}
}
