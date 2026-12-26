package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Websites run in a second Paradise process, drawn by the Edge engine Windows already has (WebView2).
// Closing the tab or starting the game ends that process, so it costs nothing while you play.

const (
	webBack   = 0x8010
	webReload = 0x8011
	webVis    = 0x8012

	wsWindow = 0x00CF0000 // a normal window: title, resize, minimise, maximise
)

var (
	webProc *os.Process
	siteCmd *os.Process
	webGen  int
	dev     *devServer
	pFind   = u32.NewProc("FindWindowExW")
	pTitle  = u32.NewProc("SetWindowTextW")
	pFocus  = u32.NewProc("SetFocus")
	projDir = filepath.Join(dataDir, "SixM test server")
)

func webWindow() uintptr {
	if webProc == nil {
		return 0
	}
	h, _, _ := pFind.Call(hwnd, 0, uintptr(unsafe.Pointer(w16("ParadiseWeb"))), 0)
	return h
}

func webShow(on bool) {
	if h := webWindow(); h != 0 {
		v := uintptr(0)
		if on {
			v = 1
		}
		pPost.Call(h, webVis, v, 0)
	}
}

func openWeb(u string) {
	closeWeb()
	app.Web, app.WebErr = u, ""
	self, err := os.Executable()
	if err != nil {
		app.WebErr = err.Error()
		return
	}
	px := func(v float64) string { return strconv.Itoa(int(v * canvas.S)) }
	b := webArea
	cmd := exec.Command(self, "--web", strconv.FormatUint(uint64(hwnd), 10), u, px(b.x), px(b.y), px(b.w), px(b.h))
	if err := cmd.Start(); err != nil {
		app.WebErr = "The page could not be opened here: " + err.Error()
		return
	}
	webProc = cmd.Process
	gen := webGen
	go func() {
		cmd.Wait()
		finish(result{kind: "web", code: uint32(cmd.ProcessState.ExitCode()), data: gen})
	}()
}

func closeWeb() {
	webGen++
	app.Web, app.WebErr = "", ""
	if webProc != nil {
		if h := webWindow(); h != 0 {
			pPost.Call(h, 0x10, 0, 0) // WM_CLOSE, so cookies are saved
			p := webProc
			time.AfterFunc(3*time.Second, func() { p.Kill() })
		} else {
			webProc.Kill()
		}
		webProc = nil
		pTitle.Call(hwnd, uintptr(unsafe.Pointer(w16("Paradise "+appVersion))))
		pFocus.Call(hwnd)
	}
}

func siteWindow() uintptr {
	h, _, _ := pFind.Call(0, 0, uintptr(unsafe.Pointer(w16("ParadiseSite"))), 0)
	return h
}

// openSite shows the mods site in its own window, or brings that window back to the front.
func openSite() {
	if siteCmd != nil {
		if h := siteWindow(); h != 0 {
			if r, _, _ := pIconic.Call(h); r != 0 {
				pShow.Call(h, 9)
			}
			u32.NewProc("SetForegroundWindow").Call(h)
		}
		return
	}
	cmd := exec.Command(selfPath(), "--site", strconv.FormatUint(uint64(hwnd), 10), siteMods)
	if err := cmd.Start(); err != nil {
		fail("The window could not be opened: " + err.Error())
		return
	}
	siteCmd, app.SiteOpen = cmd.Process, true
	go func() {
		cmd.Wait()
		finish(result{kind: "site", code: uint32(cmd.ProcessState.ExitCode()), data: cmd.Process})
	}()
}

func closeSite() {
	if siteCmd == nil {
		return
	}
	p := siteCmd
	siteCmd, app.SiteOpen = nil, false
	if h := siteWindow(); h != 0 {
		pPost.Call(h, 0x10, 0, 0)
		time.AfterFunc(3*time.Second, func() { p.Kill() })
	} else {
		p.Kill()
	}
}

func finishedWeb(r result) bool {
	switch r.kind {
	case "site":
		if r.data.(*os.Process) == siteCmd {
			siteCmd, app.SiteOpen = nil, false
			if r.code == 3 {
				fail("Showing websites here needs Microsoft Edge WebView2, which is missing on this PC. Press Browser instead.")
			} else if r.code != 0 {
				fail("The site window closed unexpectedly. Press Show window to open it again, or Browser.")
			}
		}
	case "web":
		if r.data.(int) == webGen && app.Web != "" {
			webProc = nil
			app.WebErr = "This page closed unexpectedly. Press Reload to open it again, or Browser to use your own browser."
			if r.code == 3 {
				app.WebErr = "Showing websites here needs Microsoft Edge WebView2, which is missing on this PC. Press Browser to open the page in your own browser."
			}
		}
	case "sixm":
		app.SixRunning = false
		app.Status, app.Bad = "The SixM server has stopped.", false
	default:
		return false
	}
	return true
}

func countScripts() { app.Scripts = len(findScripts(filepath.Join(projDir, "resources"))) }

func clickWeb(id int) {
	switch id {
	case hWeb: // back
		if h := webWindow(); h != 0 {
			pPost.Call(h, webBack, 0, 0)
		}
	case hWeb + 1: // reload
		if h := webWindow(); h != 0 && app.WebErr == "" {
			pPost.Call(h, webReload, 0, 0)
		} else {
			openWeb(app.Web)
		}
	case hWeb + 2:
		if app.Tab == tabSix {
			closeWeb()
			countScripts()
			return
		}
		installFile()
	case hWeb + 3:
		shell("open", app.Web, "", "")
	case hSixWeb:
		openWeb(siteSix)
	case hDev:
		if dev != nil {
			dev.stop()
			dev, app.DevOn = nil, false
			app.Status, app.Bad = "The page tester has stopped.", false
			return
		}
		if err := makeProject(projDir); err != nil {
			fail(err.Error())
			return
		}
		d, err := startDev(filepath.Join(projDir, "resources"), devAddr)
		if err != nil {
			fail("Not started: " + err.Error() + ".")
			return
		}
		dev, app.DevOn = d, true
		app.Status, app.Bad = "The page tester is running. Press Open to see your pages.", false
	case hDevOpen:
		if app.DevOn {
			openWeb(siteDev)
		}
	case hNew:
		n, err := newScript(projDir)
		if err != nil {
			fail("No script made: " + err.Error())
			return
		}
		countScripts()
		app.Status, app.Bad = "Made "+n+" and added it to server.cfg. Its files are in Open folder, under resources.", false
	case hCheck:
		if app.Scripts == 0 {
			return
		}
		n, bad := checkScripts(filepath.Join(projDir, "resources"), filepath.Join(projDir, "server.cfg"))
		if len(bad) == 0 {
			app.Status, app.Bad = fmt.Sprintf("Checked %d. No files are missing and server.cfg starts them all.", n), false
			return
		}
		s := bad[0]
		if len(bad) > 1 {
			s += fmt.Sprintf(". %d more problems after this one", len(bad)-1)
		}
		fail(s + ".")
	case hProj:
		if err := makeProject(projDir); err != nil {
			fail(err.Error())
			return
		}
		openFolder(projDir)
	case hSixPick:
		if !app.SixRunning {
			if p := pick("Choose the SixM server", "6m-serveur.exe"); p != "" {
				app.SixExe = p
				save()
			}
		}
	case hSixRun:
		if app.SixExe == "" || app.SixRunning {
			return
		}
		if err := makeProject(projDir); err != nil {
			fail(err.Error())
			return
		}
		app.SixRunning = startConsole("sixm", app.SixExe, "--dossier "+syscall.EscapeArg(projDir), filepath.Dir(app.SixExe))
		if app.SixRunning {
			app.Status, app.Bad = "The SixM server is starting in its own window.", false
		}
	}
}

func installFile() {
	if app.Vodka == "" {
		fail("Choose vodka.exe first, in Settings, Files.")
		return
	}
	p := pick("Choose the mod you downloaded", "*.zip;*.dll;*.asi;*.luau")
	if p == "" {
		return
	}
	exe, mods := app.Vodka, modsDir()
	closeWeb()
	app.Tab = 3
	if app.Busy != "" {
		fail("Close the game first, then install the mod.")
		return
	}
	if homeAnyRe.MatchString(filepath.Base(p)) {
		installHomestead(p)
		return
	}
	if g := guidedZip(filepath.Base(p)); g != nil {
		installGuided(g, p)
		return
	}
	if isSuperZip(p) { // some sites rename it
		installGuided(guidedFor(superRepo), p)
		return
	}
	job("modplan", "Checking "+filepath.Base(p)+"…", func() (any, error) {
		st, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if st.Size() > maxMod {
			return nil, fmt.Errorf("this file is too large to be a simple mod")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		n := filepath.Base(p)
		return planFile(strings.TrimSuffix(n, filepath.Ext(n)), n, b, exe, mods)
	})
}

func nextTab(back bool) {
	at := 0
	for i, t := range tabNames {
		if t.ID == app.Tab {
			at = i
		}
	}
	d := 1
	if back {
		d = len(tabNames) - 1
	}
	openTab(tabNames[(at+d)%len(tabNames)].ID)
	app.Focus = hNone
}

// ---- the website process ----

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

var (
	ole        = syscall.NewLazyDLL("ole32.dll")
	iidUnknown = guid{0, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidEnv     = guid{0x4e8a3389, 0xc9d8, 0x4bd2, [8]byte{0xb6, 0xb5, 0x12, 0x4f, 0xee, 0x6c, 0xc1, 0x4d}}
	iidCtl     = guid{0x6c4819f3, 0xc9b7, 0x4260, [8]byte{0x81, 0x27, 0xc9, 0xf5, 0xbd, 0xe7, 0xf6, 0x8c}}
	iidNav     = guid{0x9adbe429, 0xf36d, 0x432b, [8]byte{0x9d, 0xdc, 0xf8, 0x88, 0x1f, 0xbd, 0x76, 0xe3}}
	iidNew     = guid{0xd4c185fe, 0xc81c, 0x4989, [8]byte{0x97, 0xaf, 0x2d, 0x3f, 0xa7, 0xab, 0x56, 0x51}}

	web struct {
		parent, wnd, ctl, view uintptr
		title                  uintptr // the window whose title names the site
		own                    bool    // a window of its own
		w, h                   int32
		start                  string
		hEnv, hCtl, hNav, hNew *handler
	}
)

// handler is a COM object with one method. The four live as long as the process.
type handler struct {
	vtbl *[4]uintptr
	iid  guid
}

var (
	cbQuery = syscall.NewCallback(func(this *handler, id *guid, out *uintptr) uintptr {
		if out == nil {
			return 0x80004003
		}
		if *id == iidUnknown || *id == this.iid {
			*out = uintptr(unsafe.Pointer(this))
			return 0
		}
		*out = 0
		return 0x80004002
	})
	cbRef = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
)

func newHandler(id guid, f func(this, a, b uintptr) uintptr) *handler {
	return &handler{&[4]uintptr{cbQuery, cbRef, cbRef, syscall.NewCallback(f)}, id}
}

// com calls method number n of a COM object.
func com(o uintptr, n int, a ...uintptr) uintptr {
	vt := *(*uintptr)(ptr(o))
	f := *(*uintptr)(ptr(vt + uintptr(n)*8))
	r, _, _ := syscall.SyscallN(f, append([]uintptr{o}, a...)...)
	return r
}

// ptr turns an address owned by Windows into a pointer.
func ptr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

func takeString(p uintptr) string {
	if p == 0 {
		return ""
	}
	s := wstr((*uint16)(ptr(p)))
	ole.NewProc("CoTaskMemFree").Call(p)
	return s
}

// webEngine finds the newest WebView2 on this PC.
func webEngine() string {
	type found struct {
		v []int
		p string
	}
	var all []found
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		if root == "" {
			continue
		}
		m, _ := filepath.Glob(filepath.Join(root, "Microsoft", "EdgeWebView", "Application", "*", "EBWebView", "x64", "EmbeddedBrowserWebView.dll"))
		for _, p := range m {
			var v []int
			for _, s := range strings.Split(filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p)))), ".") {
				n, err := strconv.Atoi(s)
				if err != nil {
					v = nil
					break
				}
				v = append(v, n)
			}
			if len(v) == 4 {
				all = append(all, found{v, p})
			}
		}
	}
	sort.Slice(all, func(i, j int) bool {
		for k := range all[i].v {
			if all[i].v[k] != all[j].v[k] {
				return all[i].v[k] > all[j].v[k]
			}
		}
		return false
	})
	if len(all) == 0 {
		return ""
	}
	return all[0].p
}

func webFail() { os.Exit(4) }

func webMain(a []string) {
	parent, _ := strconv.ParseUint(a[0], 10, 64)
	n := [4]int{}
	web.own = len(a) == 2
	for i := range n {
		if !web.own {
			n[i], _ = strconv.Atoi(a[2+i])
		}
	}
	u, err := url.Parse(a[1])
	if parent == 0 || err != nil || u.Scheme != "https" && a[1] != siteDev {
		webFail()
	}
	web.parent, web.start, web.w, web.h = uintptr(parent), a[1], int32(n[2]), int32(n[3])
	dll := webEngine()
	if dll == "" {
		os.Exit(3)
	}
	ole.NewProc("CoInitializeEx").Call(0, 2)
	lib, err := syscall.LoadDLL(dll)
	if err != nil {
		os.Exit(3)
	}
	create, err := lib.FindProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		os.Exit(3)
	}

	inst, _, _ := pModule.Call(0)
	class, style, owner := "ParadiseWeb", uintptr(0x42000000), web.parent // child, hidden until ready
	cls := wndClass{proc: syscall.NewCallback(webWnd), inst: inst}
	if web.own {
		class, style, owner = "ParadiseSite", wsWindow|0x02000000, 0
		cls.icon, _, _ = pIcon.Call(inst, 1)
		cls.iconSm = cls.icon
		cls.cursor, _, _ = pCursor.Call(0, 32512)
		sw, _, _ := pMetric.Call(0)
		sh, _, _ := pMetric.Call(1)
		n = [4]int{int(sw) / 10, int(sh) / 12, int(sw) * 8 / 10, int(sh) * 8 / 10}
	}
	cls.name = w16(class)
	cls.size = uint32(unsafe.Sizeof(cls))
	pRegister.Call(uintptr(unsafe.Pointer(&cls)))
	web.wnd, _, _ = pCreate.Call(0, uintptr(unsafe.Pointer(w16(class))), uintptr(unsafe.Pointer(w16("Paradise - opening…"))), style,
		uintptr(n[0]), uintptr(n[1]), uintptr(n[2]), uintptr(n[3]), owner, 0, inst, 0)
	if web.wnd == 0 {
		webFail()
	}
	web.title = web.parent
	if web.own {
		web.title = web.wnd
		web.w, web.h = clientSize(web.wnd)
		pShow.Call(web.wnd, 5)
	}

	web.hNew = newHandler(iidNew, func(_, _, args uintptr) uintptr {
		var p uintptr
		com(args, 3, uintptr(unsafe.Pointer(&p)))
		s := takeString(p)
		com(args, 6, 1) // handled: no extra window
		if t, err := url.Parse(s); err == nil && (t.Scheme == "https" || t.Scheme == "http") {
			if h, _ := url.Parse(web.start); h != nil && t.Host == h.Host {
				com(web.view, 5, uintptr(unsafe.Pointer(w16(s))))
			} else {
				shell("open", s, "", "")
			}
		}
		return 0
	})
	web.hNav = newHandler(iidNav, func(_, _, args uintptr) uintptr {
		var p uintptr
		com(args, 3, uintptr(unsafe.Pointer(&p)))
		if t, err := url.Parse(takeString(p)); err == nil && t.Host != "" {
			pTitle.Call(web.title, uintptr(unsafe.Pointer(w16("Paradise - "+t.Host)))) // always show whose page this is
		}
		return 0
	})
	web.hCtl = newHandler(iidCtl, func(_, code, ctl uintptr) uintptr {
		if int32(code) < 0 || ctl == 0 {
			webFail()
		}
		com(ctl, 1) // keep it
		web.ctl = ctl
		r := rect{0, 0, web.w, web.h}
		com(ctl, 6, uintptr(unsafe.Pointer(&r)))
		if int32(com(ctl, 25, uintptr(unsafe.Pointer(&web.view)))) < 0 || web.view == 0 {
			webFail()
		}
		var token int64
		com(web.view, 7, uintptr(unsafe.Pointer(web.hNav)), uintptr(unsafe.Pointer(&token)))
		com(web.view, 44, uintptr(unsafe.Pointer(web.hNew)), uintptr(unsafe.Pointer(&token)))
		com(web.view, 5, uintptr(unsafe.Pointer(w16(web.start))))
		pShow.Call(web.wnd, 5)
		return 0
	})
	web.hEnv = newHandler(iidEnv, func(_, code, env uintptr) uintptr {
		if int32(code) < 0 || env == 0 {
			webFail()
		}
		if int32(com(env, 3, web.wnd, uintptr(unsafe.Pointer(web.hCtl)))) < 0 {
			webFail()
		}
		return 0
	})
	data := filepath.Join(dataDir, "web")
	os.MkdirAll(data, 0o755)
	if r, _, _ := create.Call(1, 0, uintptr(unsafe.Pointer(w16(data))), 0, uintptr(unsafe.Pointer(web.hEnv))); int32(r) < 0 {
		webFail()
	}
	pTimer.Call(web.wnd, 1, 2000, 0)
	var m msg
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDisp.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func clientSize(h uintptr) (int32, int32) {
	var r rect
	u32.NewProc("GetClientRect").Call(h, uintptr(unsafe.Pointer(&r)))
	return r.r - r.l, r.b - r.t
}

func webWnd(h, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case 0x05: // WM_SIZE
		if web.own {
			if w == 1 { // minimised: the page stops drawing
				if web.ctl != 0 {
					com(web.ctl, 4, 0)
				}
				return 0
			}
			web.w, web.h = int32(uint16(l)), int32(uint16(l>>16))
			if web.ctl != 0 {
				r := rect{0, 0, web.w, web.h}
				com(web.ctl, 6, uintptr(unsafe.Pointer(&r)))
				com(web.ctl, 4, 1)
			}
			return 0
		}
	case webBack:
		if web.view != 0 {
			com(web.view, 40)
		}
		return 0
	case webReload:
		if web.view != 0 {
			com(web.view, 31)
		}
		return 0
	case webVis:
		if web.ctl != 0 {
			com(web.ctl, 4, w)
		}
		return 0
	case 0x07: // WM_SETFOCUS: pass the keyboard on to the page
		if web.ctl != 0 {
			com(web.ctl, 12, 0)
		}
		return 0
	case 0x113: // WM_TIMER: leave with the launcher
		if r, _, _ := u32.NewProc("IsWindow").Call(web.parent); r == 0 {
			os.Exit(0)
		}
		return 0
	case 0x02: // WM_DESTROY
		if web.ctl != 0 {
			com(web.ctl, 24)
			web.ctl, web.view = 0, 0
		}
		pQuit.Call(0)
		return 0
	}
	r, _, _ := pDefProc.Call(h, m, w, l)
	return r
}
