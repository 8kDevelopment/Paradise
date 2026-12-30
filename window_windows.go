package main

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// The window of Paradise. It shows Paradise's own page with WebView2, which is part of Windows 11.

var (
	ole                          = syscall.NewLazyDLL("ole32.dll")
	pRegister, pCreate, pDefProc = u32.NewProc("RegisterClassExW"), u32.NewProc("CreateWindowExW"), u32.NewProc("DefWindowProcW")
	pGetMsg, pTranslate, pDisp   = u32.NewProc("GetMessageW"), u32.NewProc("TranslateMessage"), u32.NewProc("DispatchMessageW")
	pPost, pQuit, pShow          = u32.NewProc("PostMessageW"), u32.NewProc("PostQuitMessage"), u32.NewProc("ShowWindow")
	pCursor, pIcon, pMetric      = u32.NewProc("LoadCursorW"), u32.NewProc("LoadIconW"), u32.NewProc("GetSystemMetrics")
	pFind                        = u32.NewProc("FindWindowW")
	pBox                         = u32.NewProc("MessageBoxW")
	pModule                      = k32.NewProc("GetModuleHandleW")
	pAwake                       = k32.NewProc("SetThreadExecutionState")

	iidUnknown = guid{0, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidEnv     = guid{0x4e8a3389, 0xc9d8, 0x4bd2, [8]byte{0xb6, 0xb5, 0x12, 0x4f, 0xee, 0x6c, 0xc1, 0x4d}}
	iidCtl     = guid{0x6c4819f3, 0xc9b7, 0x4260, [8]byte{0x81, 0x27, 0xc9, 0xf5, 0xbd, 0xe7, 0xf6, 0x8c}}
	iidNav     = guid{0x9adbe429, 0xf36d, 0x432b, [8]byte{0x9d, 0xdc, 0xf8, 0x88, 0x1f, 0xbd, 0x76, 0xe3}}
	iidNew     = guid{0xd4c185fe, 0xc81c, 0x4989, [8]byte{0x97, 0xaf, 0x2d, 0x3f, 0xa7, 0xab, 0x56, 0x51}}
	iidCtl2    = guid{0xc979903e, 0xd4ca, 0x4228, [8]byte{0x92, 0xeb, 0x47, 0xee, 0x3f, 0xa9, 0x6e, 0xab}}
)

const (
	className = "ParadiseWindow2"
	wmGo      = 0x8001 // from a second Paradise: 1 show, 2 play
)

type wndClass struct {
	size, style               uint32
	proc                      uintptr
	clsExtra, wndExtra        int32
	inst, icon, cursor, brush uintptr
	menu, name                *uint16
	iconSm                    uintptr
}
type rect struct{ l, t, r, b int32 }
type msg struct {
	hwnd    uintptr
	message uint32
	w, l    uintptr
	time    uint32
	x, y    int32
	private uint32
}

var win struct {
	h, ctl, view           uintptr
	w, ht                  int32
	minW, minH             int32
	start                  string
	hEnv, hCtl, hNav, hNew *handler
	app                    *App
}

// hidden is true while nobody can see the window, so nothing is measured or drawn.
var hidden atomic.Bool

// handler is a COM object with one method. They live as long as the process.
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
	best, at := "", []int{0, 0, 0, 0}
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")} {
		if root == "" {
			continue
		}
		m, _ := filepath.Glob(filepath.Join(root, "Microsoft", "EdgeWebView", "Application", "*", "EBWebView", "x64", "EmbeddedBrowserWebView.dll"))
		sort.Strings(m)
		for _, p := range m {
			v := []int{}
			for _, s := range strings.Split(filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p)))), ".") {
				if n, err := strconv.Atoi(s); err == nil {
					v = append(v, n)
				}
			}
			if len(v) != 4 {
				continue
			}
			for i := range v {
				if v[i] != at[i] {
					if v[i] > at[i] {
						best, at = p, v
					}
					break
				}
			}
		}
	}
	return best
}

func say(text string, kind uintptr) uintptr {
	r, _, _ := pBox.Call(win.h, uintptr(unsafe.Pointer(w16(text))), uintptr(unsafe.Pointer(w16("Paradise"))), kind)
	return r
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version": // also keeps the mark inside the .exe
			os.Stdout.WriteString(versionMark)
			return
		case "--probe":
			b, _ := json.Marshal(askDirect3D())
			os.Stdout.Write(b)
			return
		}
	}
	runtime.LockOSThread()
	want := uintptr(1)
	if len(os.Args) == 2 && os.Args[1] == "--play" {
		want = 2
	}
	for i := 0; i < 50 && len(os.Args) > 1 && os.Args[1] == "--updated"; i++ { // the old version closes now
		if h, _, _ := pFind.Call(uintptr(unsafe.Pointer(w16(className))), 0); h == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if h, _, _ := pFind.Call(uintptr(unsafe.Pointer(w16(className))), 0); h != 0 { // use the open window
		pPost.Call(h, wmGo, want, 0)
		return
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Paradise")
	left, at := watchSelf(dir)
	debug.SetGCPercent(50)

	a := newApp(dir, os.Getenv("LOCALAPPDATA"), window{})
	a.hw = detect()
	a.connectOwn(a.ownTequila())
	s, err := serve(a)
	if err != nil {
		say("Paradise could not open its own page: "+err.Error(), 0x10)
		return
	}
	win.app, win.start = a, s.url()
	go a.begin(left, at, want == 2, len(os.Args) > 1 && os.Args[1] == "--updated")
	if !openWindow() {
		inBrowser(a)
	}
}

// begin does what can wait until the window is there.
func (a *App) begin(left string, at time.Time, play, updated bool) {
	self, _ := os.Executable()
	c := exec.Command(self, "--probe")
	hide(c, false)
	t := time.AfterFunc(20*time.Second, func() {
		if c.Process != nil {
			c.Process.Kill()
		}
	})
	b, _ := c.Output()
	t.Stop()
	a.mu.Lock()
	h := a.hw
	if h.take(b) {
		if d := driverOf(h.GPU); d != "" {
			h.Driver = d
		}
	}
	a.hw = h
	a.mu.Unlock()
	a.changed()
	if updated {
		a.tell(false, "This is now Paradise "+appVersion+".", "")
		os.Remove(self + ".old")
	}
	if play {
		if err := a.play(); err != nil {
			a.tell(true, sentence(err), "")
		}
	}
	a.lookBack(left, at)
	keepSelf(self, a.store())
	if a.conf().Updates {
		a.lookOnline()
	}
}

func openWindow() bool {
	dll := webEngine()
	if dll == "" {
		return false
	}
	ole.NewProc("CoInitializeEx").Call(0, 2)
	lib, err := syscall.LoadDLL(dll)
	if err != nil {
		return false
	}
	create, err := lib.FindProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		return false
	}
	inst, _, _ := pModule.Call(0)
	icon, _, _ := pIcon.Call(inst, 1)
	cur, _, _ := pCursor.Call(0, 32512)
	brush, _, _ := syscall.NewLazyDLL("gdi32.dll").NewProc("CreateSolidBrush").Call(0x0d0807) // the page's own black
	cls := wndClass{proc: syscall.NewCallback(wndProc), inst: inst, icon: icon, iconSm: icon, cursor: cur, brush: brush, name: w16(className)}
	cls.size = uint32(unsafe.Sizeof(cls))
	pRegister.Call(uintptr(unsafe.Pointer(&cls)))
	sw, _, _ := pMetric.Call(0)
	sh, _, _ := pMetric.Call(1)
	dpi, _, _ := u32.NewProc("GetDpiForSystem").Call()
	if dpi < 96 {
		dpi = 96
	}
	k := float64(dpi) / 96
	win.minW, win.minH = int32(900*k), int32(600*k)
	w, h := min(int(1240*k), int(sw)-40), min(int(790*k), int(sh)-80)
	win.h, _, _ = pCreate.Call(0, uintptr(unsafe.Pointer(w16(className))), uintptr(unsafe.Pointer(w16("Paradise"))), 0x02CF0000,
		uintptr((int(sw)-w)/2), uintptr(max(0, (int(sh)-h)/2-10)), uintptr(w), uintptr(h), 0, 0, inst, 0)
	if win.h == 0 {
		return false
	}
	if set := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute"); set.Find() == nil {
		for _, x := range [][2]uint32{{20, 1}, {35, 0x000d0807}, {36, 0x00fbf5f4}, {34, 0x00302420}} { // dark, bar, text and edge as BGR
			v := x[1]
			set.Call(win.h, uintptr(x[0]), uintptr(unsafe.Pointer(&v)), 4)
		}
	}
	win.w, win.ht = clientSize(win.h)
	pShow.Call(win.h, 5)

	host := ""
	if u, err := url.Parse(win.start); err == nil {
		host = u.Host
	}
	bad := func(code uintptr) {
		say("Windows could not show the window of Paradise ("+strconv.FormatUint(uint64(uint32(code)), 16)+"). Install Microsoft Edge WebView2, then start Paradise again.", 0x10)
		os.Exit(4)
	}
	win.hNew = newHandler(iidNew, func(_, _, args uintptr) uintptr { com(args, 6, 1); return 0 }) // no extra windows
	win.hNav = newHandler(iidNav, func(_, _, args uintptr) uintptr {
		var p uintptr
		com(args, 3, uintptr(unsafe.Pointer(&p)))
		if t, err := url.Parse(takeString(p)); err != nil || t.Host != host { // only Paradise's own page
			com(args, 8, 1)
		}
		return 0
	})
	win.hCtl = newHandler(iidCtl, func(_, code, ctl uintptr) uintptr {
		if !ok(code) || ctl == 0 {
			bad(code)
		}
		com(ctl, 1) // keep it
		win.ctl = ctl
		var ctl2 uintptr
		if ok(com(ctl, 0, uintptr(unsafe.Pointer(&iidCtl2)), uintptr(unsafe.Pointer(&ctl2)))) && ctl2 != 0 {
			com(ctl2, 27, 0x0d0807ff) // A, R, G, B as bytes: no white flash
		}
		fit()
		if !ok(com(ctl, 25, uintptr(unsafe.Pointer(&win.view)))) || win.view == 0 {
			bad(1)
		}
		var set uintptr
		if ok(com(win.view, 3, uintptr(unsafe.Pointer(&set)))) && set != 0 {
			for _, n := range []int{10, 12, 14} { // no status bar, no developer tools, no browser menu
				com(set, n, 0)
			}
		}
		var token int64
		com(win.view, 7, uintptr(unsafe.Pointer(win.hNav)), uintptr(unsafe.Pointer(&token)))
		com(win.view, 44, uintptr(unsafe.Pointer(win.hNew)), uintptr(unsafe.Pointer(&token)))
		com(win.view, 5, uintptr(unsafe.Pointer(w16(win.start))))
		com(ctl, 12, 0)
		return 0
	})
	win.hEnv = newHandler(iidEnv, func(_, code, env uintptr) uintptr {
		if !ok(code) || env == 0 {
			bad(code)
		}
		if r := com(env, 3, win.h, uintptr(unsafe.Pointer(win.hCtl))); !ok(r) {
			bad(r)
		}
		return 0
	})
	data := filepath.Join(win.app.dir, "window")
	os.MkdirAll(data, 0o755)
	if r, _, _ := create.Call(1, 0, uintptr(unsafe.Pointer(w16(data))), 0, uintptr(unsafe.Pointer(win.hEnv))); !ok(r) {
		bad(r)
	}
	var m msg
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return true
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

func fit() {
	if win.ctl != 0 {
		r := rect{0, 0, win.w, win.ht}
		com(win.ctl, 6, uintptr(unsafe.Pointer(&r)))
	}
}

func wndProc(h, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case 0x05: // WM_SIZE
		if w == 1 { // minimised: the page stops, and gives its memory back
			hidden.Store(true)
			if win.ctl != 0 {
				com(win.ctl, 4, 0)
			}
			go trim()
			return 0
		}
		hidden.Store(false)
		win.w, win.ht = int32(uint16(l)), int32(uint16(l>>16))
		fit()
		if win.ctl != 0 {
			com(win.ctl, 4, 1)
		}
		return 0
	case 0x24: // WM_GETMINMAXINFO
		p := (*[10]int32)(ptr(l))
		p[6], p[7] = win.minW, win.minH
		return 0
	case 0x07: // WM_SETFOCUS: pass the keyboard on to the page
		if win.ctl != 0 {
			com(win.ctl, 12, 0)
		}
		return 0
	case wmGo:
		pShow.Call(h, 9)
		u32.NewProc("SetForegroundWindow").Call(h)
		if w == 2 {
			go func() {
				if err := win.app.play(); err != nil {
					win.app.tell(true, sentence(err), "")
				}
			}()
		}
		return 0
	case 0x10: // WM_CLOSE
		win.app.mu.Lock()
		st := win.app.st
		win.app.mu.Unlock()
		if st.Active && st.Kind != "play" && say("Paradise is still working: "+st.Message+".\n\nClose it anyway?", 0x34) != 6 {
			return 0
		}
		if st.Active && st.Phase == "making" && say("Native is building its shaders. It goes on without Paradise, but you will not see how far it is.\n\nClose Paradise?", 0x34) != 6 {
			return 0
		}
		u32.NewProc("DestroyWindow").Call(h)
		return 0
	case 0x02: // WM_DESTROY
		if win.ctl != 0 {
			com(win.ctl, 24)
			win.ctl, win.view = 0, 0
		}
		pQuit.Call(0)
		return 0
	}
	r, _, _ := pDefProc.Call(h, m, w, l)
	return r
}

// trim gives memory back to Windows while Paradise is minimised.
func trim() {
	debug.FreeOSMemory()
	me, _ := syscall.GetCurrentProcess()
	k32.NewProc("SetProcessWorkingSetSize").Call(uintptr(me), ^uintptr(0), ^uintptr(0))
}

// inBrowser is for a PC without WebView2: the same page in Microsoft Edge, or in the player's browser.
func inBrowser(a *App) {
	opened := false
	for _, r := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		p := filepath.Join(r, "Microsoft", "Edge", "Application", "msedge.exe")
		if !opened && isFile(p) && exec.Command(p, "--app="+win.start, "--window-size=1240,790").Start() == nil {
			opened = true
		}
	}
	if !opened {
		shell("open", win.start, "", "")
	}
	for last := time.Now(); time.Since(last) < 15*time.Second; time.Sleep(time.Second) { // ends when the page is closed
		a.mu.Lock()
		if len(a.subs) > 0 || a.st.Active {
			last = time.Now()
		}
		a.mu.Unlock()
	}
}

// ---- what the page can ask of the window ----

type window struct{}

func (window) PickFolder(title string) string       { return dialog(false, true, title, "", "") }
func (window) PickFile(title, filter string) string { return dialog(false, false, title, filter, "") }
func (window) SaveFile(title, name string) string   { return dialog(true, false, title, "*.json", name) }
func (window) Open(p string)                        { shell("open", p, "", "") }
func (window) Reveal(p string)                      { shell("open", "explorer.exe", `/select,"`+p+`"`, "") }
func (window) Minimise()                            { pShow.Call(win.h, 6) }
func (window) Restore()                             { pShow.Call(win.h, 9) }
func (window) Restart(args ...string) {
	self, _ := os.Executable()
	if exec.Command(self, args...).Start() == nil { // it waits until this window is gone
		pPost.Call(win.h, 0x02, 0, 0)
	}
}

type execInfo struct {
	size, mask              uint32
	hwnd                    uintptr
	verb, file, params, dir *uint16
	show                    int32
	inst                    uintptr
	idList                  uintptr
	class                   *uint16
	key                     uintptr
	hot                     uint32
	icon                    uintptr
	proc                    syscall.Handle
}

// Elevated runs a program after Windows asked the player, and waits for it.
func (window) Elevated(exe, args, dir string) bool {
	x := execInfo{mask: 0x40, hwnd: win.h, verb: w16("runas"), file: w16(exe), params: w16(args), dir: w16(dir)}
	x.size = uint32(unsafe.Sizeof(x))
	if r, _, _ := shell32.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&x))); r == 0 || x.proc == 0 {
		return false
	}
	defer syscall.CloseHandle(x.proc)
	syscall.WaitForSingleObject(x.proc, 120000)
	var code uint32 = 1
	syscall.GetExitCodeProcess(x.proc, &code)
	return code == 0 || code == 3
}

// dialog shows Windows' own window to choose a file or a folder.
func dialog(save, folder bool, title, filter, name string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole.NewProc("CoInitializeEx").Call(0, 2)
	defer ole.NewProc("CoUninitialize").Call()
	cls := guid{0xDC1C5A9C, 0xE88A, 0x4dde, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iid := guid{0xd57c7288, 0xd4ad, 0x4768, [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
	if save {
		cls = guid{0xC0B4E2F3, 0xBA21, 0x4773, [8]byte{0x8D, 0xBA, 0x33, 0x5E, 0xC9, 0x46, 0xEB, 0x8B}}
		iid = guid{0x84bccd23, 0x5fde, 0x4cdb, [8]byte{0xae, 0xa4, 0xaf, 0x64, 0xb8, 0x3d, 0x78, 0xab}}
	}
	var d uintptr
	if r, _, _ := ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&d))); !ok(r) || d == 0 {
		return ""
	}
	defer com(d, 2)
	var opt uint32
	com(d, 10, uintptr(unsafe.Pointer(&opt)))
	opt |= 0x40 // only real files
	if folder {
		opt |= 0x20
	} else if !save {
		opt |= 0x1000
	}
	com(d, 9, uintptr(opt))
	t := w16(title)
	com(d, 17, uintptr(unsafe.Pointer(t)))
	spec := [1][2]*uint16{}
	if filter != "" {
		spec[0] = [2]*uint16{w16(filter), w16(filter)}
		com(d, 4, 1, uintptr(unsafe.Pointer(&spec[0])))
	}
	n := w16(name)
	if name != "" {
		com(d, 15, uintptr(unsafe.Pointer(n)))
	}
	r := com(d, 3, win.h)
	runtime.KeepAlive(t)
	runtime.KeepAlive(n)
	runtime.KeepAlive(spec)
	if !ok(r) {
		return ""
	}
	var it, p uintptr
	if !ok(com(d, 20, uintptr(unsafe.Pointer(&it)))) || it == 0 {
		return ""
	}
	defer com(it, 2)
	if !ok(com(it, 5, 0x80058000, uintptr(unsafe.Pointer(&p)))) {
		return ""
	}
	return takeString(p)
}
