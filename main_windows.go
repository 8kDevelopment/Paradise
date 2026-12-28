package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	u32, k32, g32 = syscall.NewLazyDLL("user32.dll"), syscall.NewLazyDLL("kernel32.dll"), syscall.NewLazyDLL("gdi32.dll")
	cdlg          = syscall.NewLazyDLL("comdlg32.dll")

	pRegister, pCreate, pDefProc = u32.NewProc("RegisterClassExW"), u32.NewProc("CreateWindowExW"), u32.NewProc("DefWindowProcW")
	pGetMsg, pTranslate, pDisp   = u32.NewProc("GetMessageW"), u32.NewProc("TranslateMessage"), u32.NewProc("DispatchMessageW")
	pBegin, pEnd, pInval         = u32.NewProc("BeginPaint"), u32.NewProc("EndPaint"), u32.NewProc("InvalidateRect")
	pPost, pQuit, pShow          = u32.NewProc("PostMessageW"), u32.NewProc("PostQuitMessage"), u32.NewProc("ShowWindow")
	pTimer, pIconic, pAdjust     = u32.NewProc("SetTimer"), u32.NewProc("IsIconic"), u32.NewProc("AdjustWindowRect")
	pCursor, pIcon, pMetric      = u32.NewProc("LoadCursorW"), u32.NewProc("LoadIconW"), u32.NewProc("GetSystemMetrics")
	pTrack, pGetDC, pRelDC       = u32.NewProc("TrackMouseEvent"), u32.NewProc("GetDC"), u32.NewProc("ReleaseDC")
	pBlit, pCaps                 = g32.NewProc("SetDIBitsToDevice"), g32.NewProc("GetDeviceCaps")
	pTimes, pMem, pModule        = k32.NewProc("GetSystemTimes"), k32.NewProc("GlobalMemoryStatusEx"), k32.NewProc("GetModuleHandleW")
	pKey                         = u32.NewProc("GetKeyState")
	pAwake                       = k32.NewProc("SetThreadExecutionState")
	pBox                         = u32.NewProc("MessageBoxW")
	pShell                       = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	pOpen                        = cdlg.NewProc("GetOpenFileNameW")
)

type wndClass struct {
	size, style               uint32
	proc                      uintptr
	clsExtra, wndExtra        int32
	inst, icon, cursor, brush uintptr
	menu, name                *uint16
	iconSm                    uintptr
}
type point struct{ x, y int32 }
type rect struct{ l, t, r, b int32 }
type msg struct {
	hwnd    uintptr
	message uint32
	w, l    uintptr
	time    uint32
	pt      point
	private uint32
}
type paint struct {
	hdc             uintptr
	erase           int32
	rc              rect
	restore, incUpd int32
	reserved        [32]byte
}
type bmpHeader struct {
	size            uint32
	w, h            int32
	planes, bits    uint16
	comp, sizeImg   uint32
	xp, yp          int32
	used, important uint32
}
type openName struct {
	size                   uint32
	owner, inst            uintptr
	filter, customFilter   *uint16
	maxCustom, filterIndex uint32
	file                   *uint16
	maxFile                uint32
	fileTitle              *uint16
	maxFileTitle           uint32
	initialDir, title      *uint16
	flags                  uint32
	fileOffset, fileExt    uint16
	defExt                 *uint16
	custData, hook         uintptr
	template               *uint16
	pvReserved             uintptr
	dwReserved, flagsEx    uint32
}
type memStatus struct {
	size, load uint32
	v          [7]uint64
}
type track struct {
	size, flags uint32
	hwnd        uintptr
	hover       uint32
}

const (
	wmDone    = 0x8001
	wmLink    = 0x8002
	aboveNorm = 0x8000
	noWindow  = 0x08000000
	newCons   = 0x10
	unicodeEn = 0x400
)

type result struct {
	kind string
	code uint32
	took time.Duration
	err  error
	data any
}

//go:embed tools/build-vodka.ps1
var buildScript []byte

var (
	app        = App{FrameGen: true, Boost: true, Opt: defaultOptions(), CPU: -1, GPU: -1, RAM: -1, VRAM: -1}
	canvas     *Canvas
	hwnd       uintptr
	done       = make(chan result, 4)
	sess       session
	dataDir    = filepath.Join(os.Getenv("LOCALAPPDATA"), "Paradise")
	prevIdle   uint64
	prevTot    uint64
	nvml       *syscall.LazyDLL
	nvDev      uintptr
	backing    bool      // a backup is being written
	pending    bool      // waiting for the game to create settings.ini
	seenIni    time.Time // when it first appeared
	lastBak    time.Time
	lastTick   time.Time
	quiet      bool
	building   int
	running    *Guided // the installer that is open
	playedPart time.Duration
	playing    atomic.Bool // stops background reading
)

func w16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

type config struct {
	Profile         int
	FrameGen, Boost bool
	Game, Vodka     string
	Opt             *Options
	Played          int64
	AMD             bool `json:",omitempty"` // older versions
	Brand           int
	Lang            string
	SixExe, GPU     string
	NoCore          string `json:",omitempty"` // the Paradise Core the player did not want
}

var noCore string

// suggestCore asks once whether to play with the Paradise Core that is here instead of plain VODKA.
func suggestCore() {
	self, _ := os.Executable()
	if here := filepath.Join(filepath.Dir(self), "vodka.exe"); isFile(here) && inZip(here, os.TempDir()) {
		tell("Paradise is open from inside the zip, so it cannot use the engine in it.\n\nClose Paradise and WinRAR. Right-click the zip, choose Extract All, and open Paradise.exe in the new folder.")
		if strings.EqualFold(app.Vodka, here) {
			app.Vodka = ""
		}
		fail("Paradise is open from inside the zip. Choose Extract All first, then open it from the new folder.")
		return
	}
	p := offerCore(app.Vodka, filepath.Dir(self), noCore, os.Getenv("APPDATA"), os.TempDir())
	if p == "" || app.Busy != "" || app.Vodka != "" && needsArc(hw, p) && !needsArc(hw, app.Vodka) { // not away from an engine with Arc support
		return
	}
	if app.Vodka != "" && !ask("Play with Paradise Core?\n\nIt runs the game on its own, so you no longer need this one:\n"+app.Vodka+"\n\nParadise Core is here:\n"+p+"\n\nYour saves and settings stay, and your old folder is not changed.") {
		noCore = p
		save()
		return
	}
	old := app.Vodka
	app.Vodka = p
	save()
	ready()
	movedVodka(old)
}

func save() {
	os.MkdirAll(dataDir, 0o755)
	b, _ := json.MarshalIndent(config{app.Profile, app.FrameGen, app.Boost, app.Game, app.Vodka, &app.Opt, app.Played, false, app.Brand, app.Lang, app.SixExe, hw.GPU, noCore}, "", "  ")
	os.WriteFile(filepath.Join(dataDir, "config.json"), b, 0o644)
}

func load() {
	known := false
	if b, err := os.ReadFile(filepath.Join(dataDir, "config.json")); err == nil {
		var c config
		if json.Unmarshal(b, &c) == nil && c.Profile >= 0 && c.Profile < len(profiles) {
			app.Profile, app.FrameGen, app.Boost, app.Game, app.Vodka = c.Profile, c.FrameGen, c.Boost, c.Game, c.Vodka
			app.Played, app.Lang, app.SixExe, noCore = c.Played, c.Lang, c.SixExe, c.NoCore
			if app.Brand = c.Brand; c.AMD {
				app.Brand = amd
			}
			if app.Brand < nvidia || app.Brand > intel {
				app.Brand = nvidia
			}
			if c.Opt != nil && c.Opt.Res >= 0 && c.Opt.Res < len(resolutions) {
				app.Opt = *c.Opt
				if !slices.Contains(fpsLimits, app.Opt.Limit) {
					app.Opt.Limit = 0
				}
				known = true
			}
		}
		if c.GPU != hw.GPU && hw.GPU != "" { // first start, or a new graphics card
			app.Brand = brandOf(hw.GPU)
		}
	} else {
		app.Brand = brandOf(hw.GPU)
	}
	if !known && hw.Cores/max(1, hw.Sockets) >= 8 {
		app.Opt.RoadFix = true // enough cores for its six loading threads
	}
	if !isFile(app.SixExe) {
		app.SixExe = ""
	}
	self, _ := os.Executable()
	here := filepath.Dir(self)
	if !isGame(app.Game) { // moved, or something else was chosen in an older version
		if app.Game = gameNear(app.Game); app.Game == "" && isGame(filepath.Join(here, gameExe)) {
			app.Game = filepath.Join(here, gameExe)
		}
	}
	refreshVersions()
	if isFile(app.Vodka) && !isEngine(app.Vodka) {
		app.Vodka = engineNear(app.Vodka)
	}
	if !isFile(app.Vodka) {
		l := os.Getenv("LOCALAPPDATA")
		app.Vodka = first(filepath.Join(here, "vodka.exe"), filepath.Join(here, "vodka-win64", "vodka.exe"), filepath.Join(filepath.Dir(here), "vodka-win64", "vodka.exe"), first(app.Built[:]...), filepath.Join(l, "Programs", "VODKA", "vodka.exe"),
			filepath.Join(l, "vodka", "vodka.exe"), filepath.Join(l, "vodka-continued", "vodka-continued.exe"), filepath.Join(os.Getenv("ProgramFiles"), "VODKA", "vodka.exe"), `C:\Games\VODKA\vodka.exe`)
	}
	if app.Game == "" || app.Vodka == "" {
		app.Tab = tabFiles // the first thing to do
	}
	ready()
}

func first(p ...string) string {
	for _, x := range p {
		if isFile(x) {
			return x
		}
	}
	return ""
}

func ready() {
	app.Bad = false
	switch {
	case app.Game == "" && app.Vodka == "":
		app.Status = "Choose the game and vodka.exe. Paradise remembers them."
	case app.Game == "":
		app.Status = "Choose the game file."
	case app.Vodka == "":
		app.Status = "Choose vodka.exe. It is in your Paradise Core folder."
	case !told("new " + appVersion):
		app.Status = "Paradise " + appVersion + ". " + whatsNew
	case hw.advice(app.Vodka) != "":
		app.Status = hw.advice(app.Vodka)
	default:
		app.Status = "Ready. Before the first game, press Build shaders and let it finish."
	}
}

func fail(s string) { app.Status, app.Bad = s, true }

type browseInfo struct {
	owner, root uintptr
	display     *uint16
	title       *uint16
	flags       uint32
	fn, param   uintptr
	image       int32
}

func pickFolder(title string) string {
	sh := syscall.NewLazyDLL("shell32.dll")
	name := make([]uint16, 1024)
	b := browseInfo{owner: hwnd, display: &name[0], title: w16(title), flags: 0x1 | 0x40 | 0x200}
	id, _, _ := sh.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&b)))
	if id == 0 {
		return ""
	}
	r, _, _ := sh.NewProc("SHGetPathFromIDListW").Call(id, uintptr(unsafe.Pointer(&name[0])))
	ole.NewProc("CoTaskMemFree").Call(id)
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(name)
}

func pick(title, name string) string {
	buf := make([]uint16, 32768)
	filter := syscall.StringToUTF16(name)
	// "name\0name\0\0"
	filter = append(append(filter, syscall.StringToUTF16(name)...), 0)
	o := openName{owner: hwnd, filter: &filter[0], file: &buf[0], maxFile: uint32(len(buf)), title: w16(title), flags: 0x1000 | 0x800 | 0x8 | 0x4}
	o.size = uint32(unsafe.Sizeof(o))
	r, _, _ := pOpen.Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(filter)
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func roots() []string {
	return dataRoots(app.Vodka, os.Getenv("LARP_DATA_DIR"), os.Getenv("LOCALAPPDATA"))
}

func iniFiles() []string {
	return settingsFiles(app.Vodka, os.Getenv("LARP_DATA_DIR"), os.Getenv("LOCALAPPDATA"))
}

func modsDir() string {
	if p := os.Getenv("LARP_MODS_DIR"); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(app.Vodka), "mods")
}

func versionsDir() string { return filepath.Join(dataDir, "versions") }

func refreshVersions() {
	for i, v := range versions {
		app.Built[i] = versionExe(versionsDir(), v.ID)
	}
}

// job runs slow work away from the window and reports back.
func job(kind, status string, f func() (any, error)) {
	if status != "" {
		app.Busy, app.Bad, app.Status = "tool", false, status
	}
	go func() {
		d, err := f()
		finish(result{kind: kind, err: err, data: d})
	}()
}

func curl(url, dst string, max int64) error {
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe")
	c := exec.Command(exe, "--location", "--fail", "--silent", "--show-error", "--retry", "2", "--connect-timeout", "20",
		"--speed-limit", "1000", "--speed-time", "60", "--max-redirs", "5", "--proto", "=https", "--proto-redir", "=https",
		"--max-filesize", fmt.Sprint(max), "--output", dst, "--url", url)
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow}
	if err := c.Run(); err != nil {
		if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 22 {
			return fmt.Errorf("the file is no longer there, or the site is busy")
		}
		return fmt.Errorf("the download failed. Check your internet connection")
	}
	if st, err := os.Stat(dst); err != nil || st.Size() > max {
		return fmt.Errorf("the download is too large")
	}
	return nil
}

func dstSaves() string {
	return filepath.Join(activeRoot(roots()), titleID, "saves")
}

// findSaves looks for saves of other launchers, away from the window.
func findSaves() {
	app.Sources = nil
	if app.Vodka == "" {
		return
	}
	active, extra := dstSaves(), map[string]string{"The folder of vodka.exe": filepath.Dir(app.Vodka)}
	for i, v := range versions {
		if app.Built[i] != "" {
			extra[v.Name+" (in Paradise)"] = filepath.Dir(app.Built[i])
		}
	}
	job("sources", "", func() (any, error) {
		return findSources(os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"), extra, active), nil
	})
}

func transferFrom(s Source) {
	if app.Busy != "" || backing || app.Vodka == "" {
		return
	}
	if !ask("Continue from your " + s.Name + " save?\n\n" + s.line() + "\n\nClose the other launcher's game first. Your saves there are only copied. The saves you use now are backed up, so you can go back.") {
		return
	}
	dst := dstSaves()
	job("transfer", "Copying your saves…", func() (any, error) { return s, transfer(s.Dir, dst, backupDir(), time.Now()) })
}

func records() string { return filepath.Join(dataDir, "mods.json") }

func refreshMods() {
	app.Installed = nil
	if app.Vodka != "" {
		app.Installed = listMods(records(), app.Vodka, modsDir())
	}
	app.Page = max(0, min(app.Page, app.pages()-1))
}

func setMod(i int, on bool) {
	if app.Busy != "" {
		fail("Close the game first, then change your mods.")
		return
	}
	m := app.Installed[i]
	if err := switchMod(m, on); err != nil {
		fail("Not changed: " + err.Error() + ".")
	} else if on {
		app.Status, app.Bad = m.Name+" is on.", false
		if !app.Opt.Mods {
			app.Status = m.Name + " is on, but Load mods is off in Options."
		}
	} else {
		app.Status, app.Bad = m.Name+" is off. Its files are kept.", false
	}
	refreshMods()
}

func deleteMod(i int) {
	if app.Busy != "" {
		return
	}
	m := app.Installed[i]
	if strings.EqualFold(filepath.Base(m.Files[0]), loaderDLL) {
		s := "Remove VISE?\n\nVISE's own installer removes it from:\n" + filepath.Dir(m.Files[0])
		if n := needVISE(app.Installed); len(n) > 0 {
			s += "\n\nThese mods need VISE and will stop working: " + strings.Join(n, ", ")
		}
		if ask(s) {
			vodka := filepath.Dir(app.Vodka)
			os.Remove(viseLog())
			job("viseoff", "Removing VISE…", func() (any, error) {
				script, err := guided[0].fetch(filepath.Join(dataDir, "installers"))
				if err == nil {
					err = loaderOn(vodka)
				}
				if err != nil {
					return nil, err
				}
				code, out, err := runHidden(script, []string{"/uninstall", "{dir}"}, vodka)
				if err == nil && isFile(filepath.Join(vodka, "vise_core.dll")) {
					if err = errors.New("VISE's installer said: " + whyStopped(out)); stillRunning(code, out) {
						err = errors.New("VODKA or the game is still running. Close it, also in Task Manager, then try again")
					}
				}
				return nil, err
			})
		}
		return
	}
	bin := filepath.Join(dataDir, "Removed mods")
	if !ask("Remove " + m.Name + "?\n\nIts files move to this folder, in case you want them back:\n" + bin) {
		return
	}
	if err := removeMod(m, records(), bin, time.Now()); err != nil {
		fail("Not fully removed: " + err.Error())
	} else {
		app.Status, app.Bad = m.Name+" is removed.", false
	}
	refreshMods()
}

// ---- launcher versions ----

func storeDir() string { return filepath.Join(dataDir, "launcher") }

func selfPath() string {
	p, _ := os.Executable()
	return p
}

func repo() string { return updateRepo(filepath.Dir(selfPath()), dataDir) }

var (
	online  []Release // versions on GitHub, from the last look
	checked time.Time
)

// showVersions fills the Updates tab from this PC and from what GitHub last said.
func showVersions() {
	stored := storedApps(storeDir())
	app.Older, app.Newest = olderApps(appVersion, stored, online), newestApp(appVersion, stored, online)
	if app.Tab == tabOld {
		app.Page = min(app.Page, app.pages()-1)
	}
}

func openVersions() {
	showVersions()
	r := repo()
	switch {
	case r == "":
		app.UpNote = "Press UPDATE, then choose the new Paradise.zip."
	case app.Busy == "" && time.Since(checked) > 10*time.Minute:
		checked = time.Now()
		app.UpNote = "Looking for a new version…"
		job("older", "", func() (any, error) { return listReleases(r) })
	case app.UpNote == "":
		app.UpNote = "Press UPDATE to look for a new version."
	}
}

// gotVersions takes the answer from GitHub.
func gotVersions(r result) {
	l, ok := r.data.([]Release)
	if r.err != nil || !ok {
		checked = time.Time{}
		app.UpNote = "Could not look for a new version. Press UPDATE to try again."
		return
	}
	online, checked = l, time.Now()
	app.UpNote = "This is the newest version."
	showVersions()
}

func updateApp() {
	if app.Busy != "" {
		return
	}
	r := repo()
	switch {
	case app.Newest.Version != "":
		getApp(app.Newest)
	case r == "":
		pickApp(true)
	default:
		job("upcheck", "Looking for a new version…", func() (any, error) { return listReleases(r) })
	}
}

// pickApp installs a file the player chose. update refuses files that are not newer.
func pickApp(update bool) {
	p := pick("Choose Paradise.zip or Paradise.exe", "*.zip;*.exe")
	if p == "" {
		return
	}
	b, v, err := readApp(p)
	switch {
	case err != nil:
		fail("Not used: " + err.Error() + ".")
	case v == appVersion:
		app.Status, app.Bad = "That is version "+v+", the one you have.", false
	case update && !newer(v, appVersion):
		fail("That is version " + v + ", which is older than yours. To go back to it, press Choose file.")
	default:
		if ask(switchText(v) + " Only use files from a place you trust.") {
			switchApp(b, v)
		}
	}
}

func switchText(v string) string {
	s := "Update to"
	if newer(appVersion, v) {
		s = "Go back to"
	}
	return s + " Paradise " + v + "?\n\nParadise restarts. Your settings, saves and mods stay."
}

func switchApp(b []byte, v string) {
	if err := keepSelf(selfPath(), storeDir()); err != nil {
		fail("Not changed, because this version could not be kept: " + err.Error())
		return
	}
	self := selfPath()
	if err := swapApp(self, b); err != nil {
		fail("Not changed: " + err.Error())
		return
	}
	save()
	c := exec.Command(self, "--updated")
	c.Dir = filepath.Dir(self)
	if err := c.Start(); err != nil { // put the working version back
		os.Remove(self)
		os.Rename(self+".old", self)
		fail("Version " + v + " did not start, so nothing was changed: " + err.Error())
		return
	}
	pPost.Call(hwnd, 0x10, 0, 0) // WM_CLOSE
}

func getApp(r Release) {
	if app.Busy != "" || !ask(switchText(r.Version)) {
		return
	}
	job("app", "Getting Paradise "+r.Version+"…", func() (any, error) {
		b, err := r.get()
		return appFile{b, r.Version}, err
	})
}

type appFile struct {
	exe     []byte
	version string
}

// afterStart does slow housekeeping at background priority: it must never delay the window or the game.
func afterStart() {
	roots := cacheRoots(app.Vodka, os.Getenv("LARP_CACHE_DIR"), os.Getenv("LOCALAPPDATA"))
	ok := app.Vodka != "" && hw.RAM >= 12
	go func() {
		runtime.LockOSThread() // this thread ends with the function
		k32.NewProc("SetThreadPriority").Call(^uintptr(1), 0x10000)
		for i := 0; i < 20 && os.Remove(selfPath()+".old") != nil && isFile(selfPath()+".old"); i++ {
			time.Sleep(time.Second)
		}
		keepSelf(selfPath(), storeDir())
		if ok {
			warm(roots, int64(min(hw.RAM/8, 3)*(1<<30)), playing.Load)
		}
	}()
}

func openTab(i int) {
	if app.Web != "" {
		closeWeb()
	}
	app.Tab, app.Page = i, 0
	switch i {
	case tabSite:
		openSite()
	case tabSix:
		countScripts()
	case tabOld:
		openVersions()
	case 2:
		app.Backups = listBackups(backupDir())
		if app.SaveView == 2 {
			findSaves()
		}
	case 3:
		refreshMods()
		if app.ModView == 0 && len(app.Mods) == 0 && !app.Loading {
			app.Loading = true
			job("mods", "", func() (any, error) {
				b, err := fetchBytes(modListURL, 24<<20)
				if err != nil {
					return nil, err
				}
				return parseMods(b)
			})
		}
	case 4:
		refreshVersions()
	}
}

func search(s string) {
	app.Search, app.Page = s, 0
	app.Shown = filterMods(app.Mods, s)
}

func installMod(m Mod) {
	if strings.EqualFold(m.Repo, "kunaiss/GTA-6-Custom-Radio-Station") {
		installRadio()
		return
	}
	if strings.EqualFold(m.Repo, homeRepo) {
		installHomestead("")
		return
	}
	if g := guidedFor(m.Repo); g != nil || strings.EqualFold(m.Name, "SuperGTA") {
		if g == nil {
			g = guidedFor(superRepo) // its project had another name before
		}
		installGuided(g, "")
		return
	}
	exe, mods := app.Vodka, modsDir()
	job("modplan", "Checking "+m.Name+"…", func() (any, error) {
		p, err := planMod(m, exe, mods)
		if errors.Is(err, errManual) {
			return m, err
		}
		return p, err
	})
}

// installHomestead installs, updates or repairs Homestead. zp is a zip the player already has, or "" to download it.
func installHomestead(zp string) {
	bin, mods := filepath.Dir(app.Vodka), modsDir()
	shared := sharedMods(bin, mods, os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"))
	s := "Install Homestead?\n\nThis also updates or repairs it. It goes in the VODKA folder Paradise starts:\n" + mods + "\n\n"
	if zp == "" {
		s += "Paradise downloads it from git.gtahub.st/" + homeRepo + " (about 90 MB) and checks it. "
	}
	s += "Your saves are backed up first, extra copies of Homestead move to Removed mods, and Load mods is turned on."
	if id := vodkaID(app.Vodka); id != "" && id != "vodka" && id != "vodka-rdna" {
		s += "\n\nHomestead's maker has not listed the VODKA version you use, so it may not work."
	}
	if !ask(s + "\n\nClose the game first. Mods run code on your PC, so only continue if you trust this one.") {
		return
	}
	backup(true)
	app.Opt.Mods = true
	save()
	removed := filepath.Join(dataDir, "Removed mods")
	job("homestead", "Installing Homestead. This can take a few minutes…", func() (any, error) {
		if zp != "" { // a zip that is not the mod, such as its project page, falls through to the download
			if n, err := putHomestead(zp, bin, mods, removed, time.Now(), shared...); !errors.Is(err, errNoHome) {
				if err == nil {
					v := ""
					if m := homeZipRe.FindStringSubmatch(filepath.Base(zp)); m != nil {
						v = m[1] + m[2]
					}
					versionsOf().set(bin, homeMod.Name, v)
				}
				return n, err
			}
		}
		h, err := latestHomestead()
		if err != nil {
			return nil, err
		}
		f, err := os.CreateTemp("", "paradise-homestead-*.zip")
		if err != nil {
			return nil, err
		}
		f.Close()
		defer os.Remove(f.Name())
		if err := h.get(f.Name()); err != nil {
			return nil, err
		}
		n, err := putHomestead(f.Name(), bin, mods, removed, time.Now(), shared...)
		if err == nil {
			versionsOf().set(bin, homeMod.Name, h.Version)
		}
		return n, err
	})
}

const modListURL = "https://portwatch-vi.xyz/api/lab/mods"

// registerLink lets the buttons in Paradise Core's launcher open Paradise. It is set for this Windows user only.
func registerLink() {
	set := syscall.NewLazyDLL("advapi32.dll").NewProc("RegSetKeyValueW")
	for _, v := range [][3]string{{`Software\Classes\paradise`, "", "URL:Paradise"}, {`Software\Classes\paradise`, "URL Protocol", ""},
		{`Software\Classes\paradise\shell\open\command`, "", `"` + selfPath() + `" --link "%1"`}} {
		b := syscall.StringToUTF16(v[2])
		set.Call(0x80000001, uintptr(unsafe.Pointer(w16(v[0]))), uintptr(unsafe.Pointer(w16(v[1]))), 1, uintptr(unsafe.Pointer(&b[0])), uintptr(2*len(b)))
	}
}

// openLink does what a button in Paradise Core's launcher asked for.
func openLink(what int) {
	if r, _, _ := u32.NewProc("IsWindowEnabled").Call(hwnd); r == 0 {
		return // a question is already open
	}
	if app.Busy != "" {
		fail("Paradise is busy. Close the game or wait, then press the button again.")
		return
	}
	exe := coreVodka(app.Vodka, os.Getenv("APPDATA"))
	if p := filepath.Join(filepath.Dir(selfPath()), "vodka.exe"); exe == "" && app.Vodka == "" && isFile(p) {
		exe = p
	}
	if exe != "" && !strings.EqualFold(exe, app.Vodka) {
		if inZip(exe, os.TempDir()) {
			tell("Paradise Core is running from inside its zip. Close it, choose Extract All, and open it from the new folder.")
			return
		}
		if app.Vodka != "" && !ask("Paradise Core uses another VODKA folder:\n"+filepath.Dir(exe)+"\n\nParadise uses:\n"+filepath.Dir(app.Vodka)+"\n\nSwitch Paradise to the folder Paradise Core uses?") {
			app.Status = "Nothing was changed."
			return
		}
		app.Vodka = exe
		save()
	}
	app.ModView = 1
	if what == linkHome {
		app.ModView = 0
	}
	openTab(3)
	if app.Vodka == "" {
		fail("Choose vodka.exe first, in Settings, Files.")
		return
	}
	if what == linkHome {
		installHomestead("")
		return
	}
	updateMods()
}

func versionsOf() modTags { return modTags{filepath.Join(dataDir, "mod-versions.json")} }

// tell shows a message with one button.
func tell(s string) {
	pBox.Call(hwnd, uintptr(unsafe.Pointer(w16(s))), uintptr(unsafe.Pointer(w16("Paradise"))), 0x40)
}

// updateMods brings every mod whose source is known to its newest version.
func updateMods() {
	if app.Busy != "" || app.Vodka == "" {
		return
	}
	refreshMods()
	if len(app.Installed) == 0 {
		app.Status, app.Bad = "There are no mods to update.", false
		return
	}
	if !ask("Update your mods?\n\nParadise gets the newest version of each mod from the page it came from and checks every download. Your saves are backed up first, your mod settings stay, and old versions move to Removed mods.\n\nClose the game first. Mods run code on your PC, so only continue if you trust the ones you have.") {
		return
	}
	backup(true)
	exe, bin, mods := app.Vodka, filepath.Dir(app.Vodka), modsDir()
	u := modUpdater{exe: exe, mods: mods, records: records(), removed: filepath.Join(dataDir, "Removed mods"), root: filepath.Join(dataDir, "installers"),
		tags: versionsOf(), known: append([]Mod{}, app.Mods...), shared: sharedMods(bin, mods, os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")), now: time.Now(),
		say: func(s string) { finish(result{kind: "progress", data: s}) },
		run: func(script string, args []string) (int, string, error) { return runHidden(script, args, bin) }}
	job("modupdate", "Looking for mod updates…", func() (any, error) {
		if len(u.known) == 0 { // needed for mods added before 1.9.0
			if b, err := fetchBytes(modListURL, 24<<20); err == nil {
				u.known, _ = parseMods(b)
			}
		}
		return u.all(), nil
	})
}

// movedVodka offers to take the mods along after another vodka.exe was chosen.
func movedVodka(old string) {
	if old != "" && !strings.EqualFold(old, app.Vodka) {
		app.Opt.LastEngine = old
	}
	exe, rec := app.Vodka, records()
	if app.Busy != "" || !hasMods(rec, old, exe) || !ask("Bring your mods along?\n\nYour last VODKA folder has mods that this one does not. Paradise copies them:\n\nFrom: "+filepath.Dir(old)+"\nTo: "+filepath.Dir(exe)+"\n\nNothing in either folder is replaced or removed.") {
		return
	}
	job("bring", "Copying your mods…", func() (any, error) { return bringMods(filepath.Dir(old), filepath.Dir(exe), rec) })
}

type guidedJob struct {
	g      *Guided
	script string
}

// installGuided runs a mod's own installer. zip is a package the player already has, or "" to download it.
func installGuided(g *Guided, zip string) {
	vodka, bin := app.Vodka, filepath.Dir(app.Vodka)
	s := "Install " + g.Name + "?\n\n" + g.About + "\n\n"
	if zip == "" {
		s += "Paradise downloads it from github.com/" + g.Repo + ", checks it, and runs its installer for:\n" + bin
		if g.Repo == superRepo {
			s = strings.Replace(s, "runs its installer for", "installs it in", 1)
		}
	} else if g.Repo == superRepo {
		s += "Paradise installs the file you chose in:\n" + bin
	} else {
		s += "Paradise runs the installer in the file you chose, for:\n" + bin
	}
	if o := g.otherLoader(bin); o != "" {
		s += "\n\nWARNING: this folder already has " + o + ". Both use the same file, so that one will probably stop working. Paradise keeps a copy of the file."
	}
	if g.Name == "Kerosene" && vodkaID(app.Vodka) == "vodka-rdna" {
		s += "\n\nKerosene has not been confirmed with VODKA-RDNA, the version you use."
	}
	if !ask(s + "\n\nClose the game first. Mods run code on your PC, so only continue if you trust this one.") {
		return
	}
	root, status := filepath.Join(dataDir, "installers"), "Getting "+g.Name+"…"
	if g.Repo == superRepo {
		status = "Installing SuperGTA. This can take a minute…"
		backup(true)
		app.Opt.Mods = true
		save()
	}
	if g.Name == "VISE" {
		status = "Installing VISE. This can take a minute…"
	}
	os.Remove(viseLog())
	running = g
	job("guided", status, func() (any, error) {
		script, err := "", error(nil)
		if zip == "" {
			script, err = g.fetch(root)
		} else {
			script, err = g.unpack(zip, root)
		}
		if g.Repo == superRepo {
			if err != nil {
				return nil, err
			}
			defer os.RemoveAll(filepath.Join(root, g.Name)) // 100 MB
			return nil, installSuper(script, vodka, filepath.Join(dataDir, "Removed mods"), func(s string, args []string) (int, string, error) { return runHidden(s, args, bin) }, time.Now())
		}
		if err == nil && g.Loader {
			if err = keepLoader(bin, filepath.Join(dataDir, "Removed mods"), time.Now()); err == nil {
				err = loaderOn(bin)
			}
		}
		if err == nil && g.Name == "VISE" {
			return nil, installVISE(script, vodka, func(args []string) (int, string, error) { return runHidden(script, args, bin) }, time.Now())
		}
		return guidedJob{g, script}, err
	})
}

func viseLog() string { return filepath.Join(dataDir, "vise-install.log") }

// runHidden runs VISE's installer without a window and keeps what it says, so a failure can be explained.
func runHidden(script string, args []string, bin string) (code int, out string, err error) {
	f, err := os.Create(viseLog())
	if err != nil {
		return -1, "", err
	}
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	c := exec.Command(exe)
	c.Dir, c.Stdout, c.Stderr = filepath.Dir(script), f, f
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow, CmdLine: syscall.EscapeArg(exe) + " " + cmdLine(script, args, bin)}
	if err = c.Start(); err != nil {
		f.Close()
		return -1, "", err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err = <-done:
	case <-time.After(5 * time.Minute):
		f.Close()
		return -1, "", errTooSlow
	}
	code = c.ProcessState.ExitCode()
	fmt.Fprintf(f, "\r\nExit code %d\r\n", code)
	f.Close()
	b, _ := os.ReadFile(viseLog())
	var x *exec.ExitError
	if errors.As(err, &x) {
		err = nil // the exit code says it
	}
	return code, string(b), err
}

func runScript(kind, script string, args []string, status string) {
	line := cmdLine
	if kind == "guideddone" {
		line = pauseLine
	}
	console(kind, filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), line(script, args, filepath.Dir(app.Vodka)), filepath.Dir(script), status)
}

func installRadio() {
	if !ask("Install Custom Radio?\n\nThis downloads the mod by kunaiss from GitHub and runs its installer. It adds a mod loader (VISE) next to vodka.exe. Mods run code on your PC, so only continue if you trust it.") {
		return
	}
	job("radio", "Downloading Custom Radio…", func() (any, error) { return radioPackage(filepath.Join(dataDir, "radio")) })
}

func useStory(s storySave) {
	if !ask("Start from \"" + s.Title() + "\"?\n\nIt replaces the saves the game sees now. Yours are not deleted: they are backed up and also moved to a folder named saves.replaced.") {
		return
	}
	self, _ := os.Executable()
	dirs := roots()
	job("story", "Getting the save…", func() (any, error) {
		zp, err := s.get(filepath.Join(dataDir, "Story saves"), filepath.Join(filepath.Dir(self), "saves"))
		if err != nil {
			return nil, err
		}
		dst := savesDir(dirs)
		if dst == "" {
			dst = filepath.Join(activeRoot(dirs), titleID, "saves")
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return nil, err
			}
		} else if _, err := makeBackup(dst, backupDir(), time.Now()); err != nil {
			return nil, err
		}
		return s.Title(), restoreBackup(Backup{Path: zp}, dst, time.Now())
	})
}

func downloadVersion(i int) {
	v := versions[i]
	if !ask("Download " + v.Name + "?\n\nIt comes from " + v.from() + " and is checked against its published checksum. It is kept apart from the VODKA you have now.") {
		return
	}
	fetchVersion(i)
}

func fetchVersion(i int) {
	v := versions[i]
	job("version", "Downloading "+v.Name+". This can take a few minutes.", func() (any, error) {
		_, err := getVersion(versionsDir(), v)
		return i, err
	})
}

func buildVersion(i int) {
	v := versions[i]
	if !ask("Build " + v.Name + " from its source code?\n\nThis installs Git, Rust and Microsoft's C++ tools if they are missing (several GB). On your CPU it can take an hour or more. The finished version is the same thing Download gives you.") {
		return
	}
	root := versionsDir()
	os.MkdirAll(root, 0o755)
	script := filepath.Join(dataDir, "build-vodka.ps1")
	if err := os.WriteFile(script, buildScript, 0o644); err != nil {
		fail(err.Error())
		return
	}
	building = i
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	args := "-NoProfile -ExecutionPolicy Bypass -File " + syscall.EscapeArg(script) + " -Repo " + forge + v.Repo + ".git" +
		" -Work " + syscall.EscapeArg(filepath.Join(dataDir, "source", v.ID)) + " -Out " + syscall.EscapeArg(filepath.Join(root, v.ID+".new"))
	if v.ID == "vodka-rdna" {
		args += " -Rdna"
	}
	os.MkdirAll(filepath.Join(dataDir, "source"), 0o755)
	console("build", ps, args, root, "Building "+v.Name+". Progress is in the other window.")
}

func useVersion(i int) {
	old := app.Vodka
	app.Vodka = app.Built[i]
	defer func() { movedVodka(old) }()
	switch versions[i].ID {
	case "vodka-rdna":
		app.Brand = amd
	case ownArc:
		app.Brand = intel
	default:
		app.Brand = nvidia
	}
	app.Status, app.Bad = "Now using "+versions[i].Name+". Press Check in System, Tools, then Build shaders.", false
}

func backupDir() string { return filepath.Join(dataDir, "Save backups") }

func finish(r result) {
	done <- r
	pPost.Call(hwnd, wmDone, 0, 0)
}

func backup(silent bool) {
	if backing || app.Vodka == "" {
		return
	}
	backing, quiet, lastBak = true, silent, time.Now()
	dirs := roots()
	go func() {
		made, err := makeBackup(savesDir(dirs), backupDir(), time.Now())
		r := result{kind: "backup", err: err}
		if made {
			r.code = 1
		}
		finish(r)
	}()
}

func restore(i int) {
	b := app.Backups[i]
	if !ask("Restore your saves from " + b.When.Format("Mon Jan 2, 3:04 PM") + "?\n\nYour current saves are not deleted. They move to a folder next to it named saves.replaced.") {
		return
	}
	if err := restoreBackup(b, savesDir(roots()), time.Now()); err != nil {
		fail("Nothing was restored: " + err.Error())
		return
	}
	app.Status, app.Bad = "Saves from "+b.When.Format("Mon Jan 2, 3:04 PM")+" are back.", false
}

func ask(s string) bool {
	r, _, _ := pBox.Call(hwnd, uintptr(unsafe.Pointer(w16(s))), uintptr(unsafe.Pointer(w16("Paradise"))), 0x4|0x20|0x100)
	return r == 6
}

func shell(verb, file, args, dir string) bool {
	r, _, _ := pShell.Call(hwnd, uintptr(unsafe.Pointer(w16(verb))), uintptr(unsafe.Pointer(w16(file))),
		uintptr(unsafe.Pointer(w16(args))), uintptr(unsafe.Pointer(w16(dir))), 1)
	return r > 32
}

func openFolder(p string) {
	os.MkdirAll(p, 0o755)
	if !shell("open", p, "", "") {
		fail("Could not open " + p)
	}
}

func useTool(i int) {
	switch i {
	case 6:
		openBindings()
		return
	case 7:
		askReport()
		return
	}
	if i == 5 {
		app.Tab = tabLang
		return
	}
	if i == 4 {
		if p := filepath.Join(dataDir, "paradise.log"); !isFile(p) || !shell("open", "notepad.exe", syscall.EscapeArg(p), "") {
			fail("There is no log yet. It appears after you press Play once.")
		}
		return
	}
	if app.Vodka == "" {
		return
	}
	dir := filepath.Dir(app.Vodka)
	switch i {
	case 0:
		if app.Busy != "" {
			return
		}
		getRuntimes(nil)
	case 1:
		if app.Busy != "" || app.Brand != nvidia || !ask("Apply VODKA's NVIDIA driver profile?\n\nIt changes a shader memory setting for vodka.exe. The setting stays even if you remove VODKA.") {
			return
		}
		cmd := exec.Command(app.Vodka, "nvprofile")
		cmd.Dir, cmd.SysProcAttr = dir, &syscall.SysProcAttr{CreationFlags: noWindow}
		app.Busy, app.Bad, app.Status = "tool", false, "Applying the NVIDIA profile…"
		go func() {
			err := cmd.Run()
			r := result{kind: "nvidia", err: err}
			if cmd.ProcessState != nil {
				r.code, r.err = uint32(cmd.ProcessState.ExitCode()), nil
			}
			finish(r)
		}()
	case 2:
		openFolder(modsDir())
	case 3:
		openFolder(dir)
	}
}

func openBindings() {
	if app.Vodka == "" {
		fail("Choose vodka.exe first, in Settings, Files.")
		return
	}
	dirs := []string{filepath.Dir(app.Vodka)}
	for _, r := range roots() {
		dirs = append(dirs, r, filepath.Join(r, titleID), filepath.Dir(r))
	}
	for _, d := range dirs {
		if p := filepath.Join(d, "bindings.ini"); isFile(p) {
			shell("open", "notepad.exe", syscall.EscapeArg(p), "")
			app.Status, app.Bad = "Change a key and save the file. The game picks it up at once. In the game, F10 has the same list.", false
			return
		}
	}
	fail("VODKA makes this file when the game first starts. Play once, or press F10 in the game and choose Key bindings.")
}

// wrongGame explains which file the game is.
func wrongGame(p string) string {
	return filepath.Base(p) + " is not the game. Choose " + gameExe + " in your game folder. If it is not there, the game is not extracted or not complete."
}

func play() {
	if !isGame(app.Game) {
		if q := gameNear(app.Game); q != "" {
			app.Game = q
			save()
		} else {
			s := wrongGame(app.Game)
			app.Game, app.Tab = "", tabFiles
			save()
			fail("The game file is wrong. Choose " + gameExe + ".")
			tell(s)
			return
		}
	}
	if offerArc() || goodDriver() || goodMemory() || missingFiles(play) || missingGen() || arcShaders() || fullMemory() {
		return
	}
	startReal()
	useArcEnv(hw, app.Vodka)
	closeWeb()
	closeSite()
	playing.Store(true)
	files := iniFiles()
	want := wantedSettings()
	if !app.Opt.Plain { // the last game may have had light settings
		resetLight(want)
	}
	n, err := applySettings(files, want)
	if err != nil {
		fail("Could not write VODKA's settings: " + err.Error())
		return
	}
	_, light := want["lighting_quality"]
	app.Opt.WasReal = app.Opt.Real
	app.Opt.Plain = len(files) > 0 && (!light || strings.HasPrefix(want["lighting_quality"], "!"))
	save()
	os.MkdirAll(dataDir, 0o755)
	log, err := os.Create(filepath.Join(dataDir, "paradise.log"))
	if err != nil {
		fail("Could not create the log: " + err.Error())
		return
	}
	cmd := exec.Command(app.Vodka, launchArgs(app.Game, app.Opt)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = filepath.Dir(app.Vodka), log, log
	rate := ""
	if len(files) == 0 || app.Opt.VSync || app.Opt.Unlock || app.Opt.Limit > 0 {
		rate = frameCap(app.Profile, app.FrameGen, app.Opt)
	}
	env := joinEnv(os.Environ(), os.Getenv("LOCALAPPDATA"), time.Now())
	if os.Getenv("LARP_DATA_DIR") == "" { // the saves shown in Paradise are the ones the game loads
		env = append(env, "LARP_DATA_DIR="+activeRoot(roots()))
	}
	if r := xessRate(want); r != "" && os.Getenv("LARP_XESS_FG") == "" {
		env = append(env, "LARP_XESS_FG="+r) // XeSS takes over the window, so the engine has to know from the start
	}
	cmd.Env = launchEnv(env, app.Vodka, app.Opt, rate, app.Profile == 3)
	flags := uint32(noWindow)
	if app.Boost {
		flags |= aboveNorm
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
	if err := cmd.Start(); err != nil {
		log.Close()
		fail("Could not start VODKA: " + err.Error())
		return
	}
	app.Busy, app.Bad, sess = "game", false, session{}
	pending, seenIni, lastBak, lastTick = len(files) == 0, time.Time{}, time.Now(), time.Now()
	pAwake.Call(0x80000003) // no sleep while playing with a controller
	if len(files) == 0 {
		app.Status = "First run. Your profile is applied as soon as the game creates its settings file."
	} else {
		app.Status = fmt.Sprintf("%s profile applied, %d settings.", profiles[app.Profile].Name, n)
		pShow.Call(hwnd, 6)
	}
	keepSocket(uint32(cmd.Process.Pid))
	startedPlaying(cmd.Process.Pid, app.Vodka)
	start := time.Now()
	go func() {
		cmd.Wait()
		log.Close()
		finish(result{"game", uint32(cmd.ProcessState.ExitCode()), time.Since(start), nil, nil})
	}()
}

// afterFiles is what the player pressed before the missing files were downloaded.
var afterFiles func()

// getRuntimes completes the makers' files next to the engine, then does next. With no next it is the player's
// own check, which compares every file with its checksum.
func getRuntimes(next func()) {
	os.MkdirAll(dataDir, 0o755)
	dir, ids := filepath.Dir(app.Vodka), components(app.Brand, hw, wantedSettings())
	g := getter{dir: dir, check: next == nil, routes: []func(string, string, int64) error{fileCurl(), fileCurl("--ssl-no-revoke"), urlmon},
		say: func(s string) { finish(result{kind: "progress", data: s}) }}
	for _, e := range app.Built {
		if e != "" {
			g.have = append(g.have, filepath.Dir(e))
		}
	}
	if app.Opt.LastEngine != "" {
		g.have = append(g.have, filepath.Dir(app.Opt.LastEngine))
	}
	if h := os.Getenv("USERPROFILE"); h != "" {
		g.have = append(g.have, filepath.Join(h, "Downloads"))
	}
	afterFiles = next
	job("runtimes", "Getting the engine's files from their official makers. Please wait, this is needed once.", func() (any, error) {
		f, err := os.Create(filepath.Join(dataDir, "files.log"))
		if err == nil {
			defer f.Close()
		}
		g.log = func(s string) {
			if err == nil {
				fmt.Fprintln(f, time.Now().Format("15:04:05"), s)
			}
		}
		g.log("Paradise " + appVersion + ", " + ids + ", " + dir)
		bad := g.all(ids)
		g.log(fmt.Sprint(len(bad), " sets failed"))
		return bad, nil
	})
}

// fileCurl downloads with Windows' own curl. Only for files whose checksum Paradise knows: one of the ways skips the
// question whether a certificate was withdrawn, which some networks do not answer.
func fileCurl(more ...string) func(string, string, int64) error {
	return func(url, dst string, max int64) error {
		args := append([]string{"--location", "--fail", "--silent", "--show-error", "--retry", "2", "--connect-timeout", "20",
			"--speed-limit", "1000", "--speed-time", "45", "--max-redirs", "5", "--proto", "=https", "--proto-redir", "=https",
			"--max-filesize", fmt.Sprint(max), "--output", dst}, more...)
		c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "curl.exe"), append(args, "--url", url)...)
		c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow}
		err := c.Run()
		if e, ok := err.(*exec.ExitError); ok {
			return curlError(e.ExitCode())
		}
		return err
	}
}

var pURL = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "urlmon.dll")).NewProc("URLDownloadToFileW")

// urlmon downloads the way Internet Explorer did, with Windows' proxy settings, for a PC where curl is missing or blocked.
func urlmon(url, dst string, max int64) error {
	if err := pURL.Find(); err != nil {
		return err
	}
	if r, _, _ := pURL.Call(0, uintptr(unsafe.Pointer(w16(url))), uintptr(unsafe.Pointer(w16(dst))), 0, 0); r != 0 {
		return fmt.Errorf("Windows could not download it (code %#x)", uint32(r))
	}
	return nil
}

// gotRuntimes goes on after the file check. Only Microsoft's file is needed to start the game.
func gotRuntimes(bad []problem) {
	next := afterFiles
	afterFiles = nil
	core := isFile(filepath.Join(filepath.Dir(app.Vodka), "D3D12", "D3D12Core.dll"))
	if len(bad) == 0 {
		app.Status = "The engine's files are complete."
		if next != nil && core {
			next()
		}
		return
	}
	p, names := bad[0], ""
	for _, b := range bad {
		names += "\n" + b.Set.Label + ": " + b.Err.Error() + "."
	}
	fail("Not downloaded: " + p.Set.Label + ". " + strings.ToUpper(p.Err.Error()[:1]) + p.Err.Error()[1:] + ".")
	if next != nil && core {
		if ask("Paradise could not get these files:\n" + names + "\n\nThe game can start without them, but the upscaler, frame generation or a controller may not work.\n\nPlay anyway?") {
			next()
		}
		return
	}
	if p.Set.Archive != "" && ask("Paradise could not get these files:\n"+names+"\n\nDownload "+p.Set.Label+" in your browser instead?\n\nSave it in your Downloads folder, do not open it, then press the same button in Paradise again. It finds the file there and checks it.") {
		shell("open", p.Set.Archive, "", "")
		app.Status, app.Bad = "When your browser has saved the file in Downloads, press the button again.", false
	}
}

// missingFiles downloads what the engine cannot start without. It returns true when next has to wait.
func missingFiles(next func()) bool {
	if isFile(filepath.Join(filepath.Dir(app.Vodka), "D3D12", "D3D12Core.dll")) {
		return false
	}
	getRuntimes(next)
	return true
}

func wantedSettings() map[string]string {
	return realFPS(chooseGen(settingsFor(app.Profile, app.FrameGen, app.Brand, hw, app.Vodka), app.Opt, hw, app.Vodka), app.Opt, hw)
}

var askedGen = map[string]bool{} // each file is fetched once, the game also runs without it

// missingGen downloads the files the chosen frame generation needs. It returns true when the game waits for them.
func missingGen() bool {
	f := ""
	for _, x := range genFiles(wantedSettings()) {
		if !isFile(filepath.Join(filepath.Dir(app.Vodka), x)) {
			f = x
		}
	}
	if f == "" || askedGen[f] {
		return false
	}
	if k := map[string]string{"fsr": "LARP_FSR_PATH", "xess": "LARP_XESS_PATH"}[filepath.Dir(f)]; os.Getenv(k) != "" {
		return false
	}
	askedGen[f] = true
	getRuntimes(play)
	return true
}

// setReal switches Real FPS. Generated frames cost the card real ones, so they go with it.
func setReal(on bool) {
	app.Opt.Real, app.FrameGen = on, !on
	if app.Status, app.Bad = "Real FPS is off. Generated frames are on again.", false; on {
		app.Status = "Real FPS is on: no generated frames, a smaller picture inside, lighter effects."
	}
}

// startReal switches Real FPS on once for every Intel Arc card. Players with 10 real FPS had 3x generated frames
// on, and those hold a whole real frame back, which is most of the delay they feel.
func startReal() {
	if !isArc(hw) || told("real on") || app.Opt.Real {
		return
	}
	setReal(true)
	save()
	tell("Real FPS is now on for your Intel Arc card.\n\nGenerated frames are off, so the controls answer faster. Effects are lighter, so the game itself makes more frames.\n\nWant a sharper picture? Set Upscaling quality to Quality or Ultra quality in Settings, Graphics. That costs FPS. You can switch Real FPS off there too.")
}

// arcNews offers a newer Paradise Core for Intel Arc to players who use it.
func arcNews() {
	if vodkaID(app.Vodka) != ownArc {
		return
	}
	dir := filepath.Dir(app.Vodka)
	job("arcnews", "", func() (any, error) {
		_, _, tag := arcRelease(versions[ownArcAt()].Repo)
		if !newerCore(tag, arcTagOf(dir)) {
			tag = ""
		}
		return tag, nil
	})
}

var askedArc, arcWanted bool

// offerArc gets the engine with the Intel corrections for Arc cards. It returns true when the game waits for it.
func offerArc() bool {
	if askedArc || !needsArc(hw, app.Vodka) {
		return false
	}
	i := ownArcAt()
	askedArc = true
	if !ask("You have Intel Arc graphics, and the engine you use now has no corrections for them. Without them the game can crash in the city and show speckled colors and dark blocks.\n\nGet Paradise Core for Intel Arc? It is our own engine with the corrections in it, about 33 MB from " + versions[i].from() + ", and Paradise checks the download. It is still a test.\n\nThe engine you have now, your saves and your settings stay.") {
		return false
	}
	if app.Built[i] != "" {
		useVersion(i)
		app.Status = "Now using Paradise Core for Intel Arc. Press Build shaders, let it finish, then press Play."
		save()
		return true
	}
	arcWanted = true
	fetchVersion(i)
	return true
}

// told is true when advice was given before, in this or an earlier session.
func told(key string) bool {
	if strings.Contains(app.Opt.Told, key+";") {
		return true
	}
	app.Opt.Told += key + ";"
	save()
	return false
}

// goodDriver offers Intel's driver page to Arc owners with an old driver. It returns true when they go there.
func goodDriver() bool {
	if !hw.oldArc(arcDriver) || told("driver "+hw.Driver) {
		return false
	}
	s := "You have Intel driver " + hw.Driver + ". The engine's Arc support was made with 32.0.101." + strconv.Itoa(arcDriver) + "."
	if hw.oldArc(genDriver) {
		s += " Yours is also too old for XeSS 3x and 4x, so Paradise uses 2x."
	}
	if !ask(s + "\n\nPress Yes to open Intel's driver page. Install the newest driver, restart the PC, then press Play.\n\nPress No to play with the driver you have.") {
		return false
	}
	shell("open", arcDriverPage, "", "")
	app.Status = "Install the newest Intel driver, restart the PC, then press Play."
	return true
}

// fullMemory names the programs that take the memory the game needs. It returns true when the player wants to close them first.
func fullMemory() bool {
	if hw.RAM == 0 || hw.RAM > 20 || askedMemory {
		return false
	}
	free, big := freeRAM(), bigPrograms()
	if free == 0 || free > 9 || len(big) == 0 {
		return false
	}
	askedMemory = true
	return !ask(fmt.Sprintf("Only %.1f GB of memory is free, and this game needs about 10 GB. When it runs out, the game stutters and real FPS drop.\n\nThese programs use the most:\n%s\n\nPress No to close them first. Press Yes to play now.", free, strings.Join(big, "\n")))
}

var askedMemory bool

// goodMemory explains a page file that is too small for this game. It returns true when Windows' settings open.
func goodMemory() bool {
	if !hw.lowPageFile() || told(fmt.Sprintf("page file %.0f", hw.Commit)) {
		return false
	}
	if hw.fullDrive() {
		if !ask(fmt.Sprintf("Your Windows drive has only %.0f GB free. This game needs more memory than your PC has, and Windows keeps the rest on that drive. Without room there the game stutters or closes.\n\nPress Yes to open Windows' storage page and free at least 20 GB.\n\nPress No to play now.", hw.Free)) {
			return false
		}
		shell("open", "ms-settings:storagesense", "", "")
		app.Status = "Free at least 20 GB on the Windows drive, then press Play."
		return true
	}
	if !ask(fmt.Sprintf("Windows can only give programs %.0f GB of memory on this PC. The game can use it all, and then it stutters or closes.\n\nPress Yes to open the Windows setting. Go to Advanced, Change under Virtual memory, tick Automatically manage, press OK and restart the PC. Keep 20 GB free on the system drive.\n\nPress No to play now.", hw.Commit)) {
		return false
	}
	shell("open", filepath.Join(os.Getenv("SystemRoot"), "System32", "SystemPropertiesPerformance.exe"), "", "")
	app.Status = "Turn on Automatically manage, restart the PC, then press Play."
	return true
}

var shadersFor string

// arcShaders offers the shader build when an Arc card has none for this engine. Without it the processor makes
// them during the game. It returns true when the game waits.
func arcShaders() bool {
	id := shaderID(app.Vodka, hw)
	if isArc(hw) && newArc(app.Vodka) && !shaderList(engineCaches()) {
		return false // the first game writes the list
	}
	if !isArc(hw) || id == "" || app.Opt.Shaders == id || told("shaders "+id) {
		return false
	}
	if !ask("The shaders for your Intel Arc card are not built yet. Without them your processor builds them while you play: it runs at 100% and the game stutters.\n\nBuild them now? It takes a while and is needed once for each engine version. Close other programs and wait until it finishes, then press Play.") {
		return false
	}
	shaders()
	return true
}

// engineCaches is where the engine in use keeps its shaders.
func engineCaches() []string {
	return cacheRoots(app.Vodka, os.Getenv("LARP_CACHE_DIR"), os.Getenv("LOCALAPPDATA"))
}

// plainShaders is true once an engine refused the console choice, which older versions do not know.
var plainShaders bool

func shaders() {
	if offerArc() || missingFiles(shaders) { // first the right engine: shaders fit one engine only
		return
	}
	if isArc(hw) && newArc(app.Vodka) && !shaderList(engineCaches()) {
		fail("Play first: start the game, stay in the city for 5 minutes and close it. The engine writes down its shaders then. After that, press Build shaders.")
		return
	}
	useArcEnv(hw, app.Vodka)
	shadersFor = shaderID(app.Vodka, hw)
	console("shaders", app.Vodka, "prepare-shaders "+syscall.EscapeArg(filepath.Dir(app.Game))+shaderArgs(plainShaders), filepath.Dir(app.Vodka),
		"Building shaders. The CPU will be at full load and the GPU quiet. That is normal here.")
}

// console runs a program in its own window, so its progress stays visible.
func console(kind, exe, args, dir, status string) {
	if !startConsole(kind, exe, args, dir) {
		return
	}
	app.Busy, app.Bad, app.Status = "tool", false, status
	if kind == "shaders" {
		app.Busy = kind
	}
}

func startConsole(kind, exe, args, dir string) bool {
	line := syscall.EscapeArg(exe) + " " + args
	var si syscall.StartupInfo
	var pi syscall.ProcessInformation
	si.Cb = uint32(unsafe.Sizeof(si))
	if err := syscall.CreateProcess(w16(exe), w16(line), nil, nil, false, newCons, nil, w16(dir), &si, &pi); err != nil {
		fail("Could not start it: " + err.Error())
		return false
	}
	syscall.CloseHandle(pi.Thread)
	start := time.Now()
	go func() {
		syscall.WaitForSingleObject(pi.Process, syscall.INFINITE)
		var code uint32
		syscall.GetExitCodeProcess(pi.Process, &code)
		syscall.CloseHandle(pi.Process)
		finish(result{kind, code, time.Since(start), nil, nil})
	}()
	return true
}

// whilePlaying runs every two seconds during a game.
func whilePlaying() {
	now := time.Now()
	if d := now.Sub(lastTick); d < 2*time.Minute { // a longer gap means the PC slept
		playedPart += d
	}
	lastTick = now
	app.Played += int64(playedPart / time.Second)
	playedPart %= time.Second
	if pending {
		if f := iniFiles(); len(f) > 0 {
			if seenIni.IsZero() {
				seenIni = now
			} else if now.Sub(seenIni) > 4*time.Second {
				if _, err := applySettings(f, wantedSettings()); err == nil {
					pending = false
				}
			}
		}
	}
	if now.Sub(lastBak) > 10*time.Minute {
		backup(true)
		save()
	}
}

func finished(r result) {
	if finishedWeb(r) {
		return
	}
	if r.kind == "report" {
		reported(r)
		return
	}
	if r.kind == "mods" { // may arrive during a game, so it leaves the rest alone
		app.Loading = false
		if m, ok := r.data.([]Mod); ok && r.err == nil {
			app.Mods = withHomestead(m)
			search(app.Search)
		}
		return
	}
	switch r.kind { // these arrive on their own and leave the rest alone
	case "progress":
		app.Status, app.Bad = r.data.(string), false
		return
	case "sources":
		app.Sources, _ = r.data.([]Source)
		return
	case "older":
		gotVersions(r)
		return
	case "upcheck":
		gotVersions(r)
	}
	if r.kind == "backup" {
		backing = false
		app.Backups = listBackups(backupDir())
		if quiet {
			return
		}
		app.Bad = false
		switch {
		case r.err != nil:
			fail("No backup made: " + r.err.Error() + ".")
		case r.code == 1:
			app.Status = "Saves backed up."
		default:
			app.Status = "Nothing new to back up. Your latest backup is current."
		}
		return
	}
	app.Busy, app.Bad = "", false
	switch {
	case errors.Is(r.err, errManual) && r.kind == "modplan":
		app.Status = "This mod has its own steps. Its page explains them."
		if m, ok := r.data.(Mod); ok {
			if ask(m.Name + " needs its creator's own steps, so Paradise cannot install it for you.\n\nOpen its page? Its instructions are there.") {
				shell("open", "https://"+m.Host+"/"+m.Repo, "", "")
			}
		}
	case r.err != nil && (r.kind == "guided" && r.data == nil || r.kind == "viseoff"):
		refreshMods()
		fail("Not done: " + r.err.Error() + ".")
		if isFile(viseLog()) && ask(r.err.Error()+".\n\nOpen the full report?") {
			shell("open", "notepad.exe", syscall.EscapeArg(viseLog()), "")
		}
	case r.err != nil && r.kind != "nvidia":
		if r.kind == "version" && arcWanted { // the next Play offers it again
			askedArc, arcWanted = false, false
		}
		fail("Not done: " + strings.TrimSuffix(r.err.Error(), ".") + ".")
	case r.kind == "transfer":
		s := r.data.(Source)
		app.Backups = listBackups(backupDir())
		app.Status = "Your " + s.Name + " save is ready. Press Play, then choose Load Game."
		findSaves()
	case r.kind == "upcheck":
		if app.Newest.Version == "" {
			app.Status = "You have the newest version, " + appVersion + "."
			break
		}
		app.Status = "Paradise " + app.Newest.Version + " is available."
		getApp(app.Newest)
	case r.kind == "app":
		f := r.data.(appFile)
		switchApp(f.exe, f.version)
	case r.kind == "modupdate":
		refreshMods()
		p := r.data.(modReport)
		app.Status, app.Bad = p.line(), len(p.Failed) > 0
		tell(p.text())
	case r.kind == "bring":
		refreshMods()
		app.Status = fmt.Sprintf("Your mods are copied, %d files.", r.data.(int))
		if ask("Your mods are copied.\n\nUpdate them too, so they fit this VODKA version?") {
			updateMods()
		}
	case r.kind == "homestead":
		app.Status = "Homestead is installed. Start the game, go to free roam and press H on foot."
		if n, _ := r.data.(int); n > 0 {
			app.Status = "Homestead is repaired, and the extra copies are gone. In free roam, press H on foot."
		}
		if viseTooOld(filepath.Dir(app.Vodka)) {
			app.Status = "Homestead is installed. Now press Install on VISE too: your version is old and can crash Homestead."
		}
		refreshMods()
	case r.kind == "guided":
		j, ok := r.data.(guidedJob)
		if !ok { // VISE is finished here; the others still have to run
			app.Status = "VISE is installed. Start the game, then press Insert or F4 for its menu."
			if running != nil && running.Repo == superRepo {
				app.Status = "SuperGTA is installed. Start the game, press M and choose Powers."
			}
			refreshMods()
			break
		}
		running = j.g
		runScript("guideddone", j.script, j.g.Args, "Installing "+j.g.Name+". Its installer has its own window.")
	case r.kind == "guideddone":
		s, ok := running.result(filepath.Dir(app.Vodka), r.code)
		app.Status, app.Bad = s, !ok
		refreshMods()
	case r.kind == "viseoff":
		app.Status = "VISE is removed."
		refreshMods()
	case r.kind == "modplan":
		p := r.data.(ModPlan)
		list := ""
		for i, f := range p.Paths() {
			if i == 8 {
				list += fmt.Sprintf("\nand %d more", len(p.Files)-8)
				break
			}
			list += "\n" + f
		}
		app.Status = "Nothing was installed."
		if ask("Install " + p.Name + "?\n\nMods run code on your PC, so only install ones you trust. These files are added:\n" + list) {
			if err := p.install(); err != nil {
				fail("Not installed: " + err.Error())
			} else {
				addRecord(records(), p.record())
				refreshMods()
				app.Status = p.Name + " is installed. Restart the game if it is open."
				if !app.Opt.Mods {
					app.Status = p.Name + " is installed. Turn on Load mods in Options to use it."
				}
			}
		}
	case r.kind == "radio":
		args := []string{"/install", "{dir}"}
		if isFile(filepath.Join(filepath.Dir(app.Vodka), "vise_core.dll")) {
			args = append(args, "/skipvise")
		}
		runScript("radiodone", r.data.(string), args, "Installing Custom Radio. Follow the other window.")
	case r.kind == "radiodone" && isFile(filepath.Join(filepath.Dir(app.Vodka), "plugins", "gta6-custom-radio.asi")):
		refreshMods()
		app.Status = "Custom Radio is installed. Press Music folder, add MP3, FLAC, WAV or OGG files, then restart the game."
	case r.kind == "radiodone":
		fail("Custom Radio did not finish installing. Your game is unchanged unless its window said otherwise.")
	case r.kind == "story":
		app.Backups = listBackups(backupDir())
		app.Status = "\"" + r.data.(string) + "\" is ready. Choose Load Game in the menu."
	case r.kind == "arcnews":
		tag, _ := r.data.(string)
		if _, v, ok := strings.Cut(tag, "-v"); ok && app.Busy == "" && ask("A new Paradise Core for Intel Arc is out: version "+v+".\n\nGet it now? It is about 33 MB, and Paradise checks the download. Your saves, mods, settings and keys stay. Press Build shaders once afterwards.") {
			arcWanted = true
			fetchVersion(ownArcAt())
			return
		}
	case r.kind == "version" || r.kind == "build" && r.code == 0:
		i := building
		if r.kind == "version" {
			i = r.data.(int)
		} else if _, err := swapVersion(versionsDir(), versions[i].ID, filepath.Join(versionsDir(), versions[i].ID+".new")); err != nil {
			fail("Built, but not put in place: " + err.Error())
			return
		}
		refreshVersions()
		app.Status = versions[i].Name + " is ready. Press Use to switch to it."
		if arcWanted && versions[i].ID == ownArc && app.Built[i] != "" {
			arcWanted = false
			useVersion(i)
			app.Status = "Now using Paradise Core for Intel Arc. Press Build shaders, let it finish, then press Play."
			save()
			return
		}
		if strings.EqualFold(app.Vodka, app.Built[i]) {
			if refreshMods(); len(app.Installed) > 0 && ask(versions[i].Name+" is updated, and your mods are still there.\n\nUpdate your mods too, so they fit this version?") {
				updateMods()
			}
		}
	case r.kind == "build":
		fail("The build stopped. The version you use now is unchanged.")
	case r.kind == "runtimes":
		bad, _ := r.data.([]problem)
		gotRuntimes(bad)
	case r.kind == "nvidia" && r.err != nil:
		fail("Could not start VODKA: " + r.err.Error())
	case r.kind == "nvidia" && r.code == 0:
		app.Status = "NVIDIA profile applied. It takes effect the next time you play."
	case r.kind == "nvidia" && r.code == 3:
		app.Status = "Your PC does not need the NVIDIA profile. Nothing was changed."
	case r.kind == "nvidia" && r.code == 2:
		app.Status = "The NVIDIA profile needs administrator access. Nothing was changed."
		if ask("The NVIDIA profile needs administrator access.\n\nLet Windows ask you for permission?") {
			if shell("runas", app.Vodka, "nvprofile", filepath.Dir(app.Vodka)) {
				app.Status = "Sent to the NVIDIA driver. It takes effect the next time you play."
			}
		}
	case r.kind == "nvidia":
		fail(fmt.Sprintf("The NVIDIA profile failed (code %d). Nothing else was changed.", int32(r.code)))
	case r.kind == "shaders" && r.code == 0:
		app.Opt.Shaders = shadersFor
		save()
		app.Status = "Shaders are ready. Press Play."
	case r.kind == "shaders" && r.code == 2 && r.took < 15*time.Second && !plainShaders:
		plainShaders = true
		shaders()
	case r.kind == "shaders":
		fail(fmt.Sprintf("Shader building stopped early (code %d). Press Build shaders to try again.", int32(r.code)))
	case r.kind == "game" && r.code != 0 && r.took < 25*time.Second && badGameLog(readEnds(filepath.Join(dataDir, "paradise.log"), 1<<20)):
		app.Tab = tabFiles
		fail("The engine cannot read " + filepath.Base(app.Game) + ". The file is damaged or not complete.")
	case r.kind == "game" && r.took < 60*time.Second && r.code != 0 && (app.Opt.Unlock || app.Opt.Limit > 60):
		app.Opt.Unlock, app.Opt.Limit = false, 0
		save()
		fail("The game closed early, so Frame cap was switched back on. Press Play to try again.")
	case r.took < 25*time.Second && r.code != 0:
		fail(fmt.Sprintf(`The game closed after %.0f seconds (code %d). Details: %%LOCALAPPDATA%%\Paradise\paradise.log`, r.took.Seconds(), int32(r.code)))
	default:
		app.Status = sess.report(app.Profile)
		if r.kind == "game" && isArc(hw) {
			log := readEnds(filepath.Join(dataDir, "paradise.log"), 4<<20)
			if barOff(log) && !told("rebar") {
				tell(barHelp)
			}
			xess, good := xessReport(log)
			switch {
			case r.code != 0 && gpuLost(log) && app.Opt.Full:
				app.Opt.Full = false
				fail("The Intel driver stopped the game, so Full Arc GPU use was switched off. Press Play to try again.")
			case r.code != 0 && gpuLost(log):
				fail("The Intel driver stopped the game. Choose XeSS 2x or frame generation Off, and use an engine with Arc support. Details are in paradise.log.")
			case xess != "" && !good:
				fail(xess)
			case xess != "":
				app.Status += " " + xess
			}
		}
		if r.kind == "game" && app.Opt.Mods && r.took > 2*time.Minute {
			if s := homesteadTrouble(filepath.Dir(app.Vodka), modsDir(), time.Now().Add(-r.took)); s != "" {
				fail(s)
			}
		}
	}
	if r.kind == "game" {
		os.Remove(playingFile())
		if crashed(r.code, readEnds(filepath.Join(dataDir, "paradise.log"), 1<<20)) {
			start := time.Now().Add(-r.took)
			c := snapshot(whyGame, start)
			c.Code, c.Coded, c.Took = r.code, true, r.took
			report(c, start, 2*time.Second)
		}
		playing.Store(false)
		pAwake.Call(0x80000000)
		pending = false
		backup(true)
		save()
		pShow.Call(hwnd, 9)
	}
}

func initGPU() {
	d := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "nvml.dll"))
	for _, n := range []string{"nvmlInit_v2", "nvmlDeviceGetHandleByIndex_v2", "nvmlDeviceGetUtilizationRates", "nvmlDeviceGetMemoryInfo"} {
		if d.NewProc(n).Find() != nil {
			return
		}
	}
	if r, _, _ := d.NewProc("nvmlInit_v2").Call(); uint32(r) != 0 {
		return
	}
	var h uintptr
	if r, _, _ := d.NewProc("nvmlDeviceGetHandleByIndex_v2").Call(0, uintptr(unsafe.Pointer(&h))); uint32(r) != 0 {
		return
	}
	nvDev, nvml = h, d
}

func sample() {
	var idle, kern, user syscall.Filetime
	pTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user)))
	q := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	i, t := q(idle), q(kern)+q(user) // kernel time includes idle time
	if prevTot != 0 && t > prevTot {
		app.CPU = 100 * (1 - float64(i-prevIdle)/float64(t-prevTot))
	}
	prevIdle, prevTot = i, t
	m := memStatus{}
	m.size = uint32(unsafe.Sizeof(m))
	pMem.Call(uintptr(unsafe.Pointer(&m)))
	app.RAM = float64(m.load)
	if nvml != nil {
		var u [2]uint32
		if r, _, _ := nvml.NewProc("nvmlDeviceGetUtilizationRates").Call(nvDev, uintptr(unsafe.Pointer(&u))); uint32(r) == 0 {
			app.GPU = float64(u[0])
		}
		var v [3]uint64
		if r, _, _ := nvml.NewProc("nvmlDeviceGetMemoryInfo").Call(nvDev, uintptr(unsafe.Pointer(&v))); uint32(r) == 0 && v[0] > 0 {
			app.VRAM = 100 * float64(v[2]) / float64(v[0])
		}
	}
	if nvml == nil {
		samplePDH()
	}
	if app.Busy == "game" {
		sess.add(app.CPU, app.GPU)
		peakVRAM, peakRAM = max(peakVRAM, app.VRAM), max(peakRAM, app.RAM)
		whilePlaying()
	}
}

func click(id int) {
	ok := app.Game != "" && app.Vodka != "" && app.Busy == ""
	if id == hNone {
		app.Menu = false
		return
	}
	open := app.Menu
	app.Menu = false
	switch {
	case id >= hGroup && id < hGroup+len(groups):
		openTab(groups[id-hGroup].Tab)
		return
	case id == hMenu:
		app.Menu = !open
		return
	case id >= hItem && id < hItem+len(menu):
		click(hTool + menu[id-hItem])
		return
	case id >= hTab && id < hTab+len(tabNames):
		openTab(tabNames[id-hTab].ID)
		return
	case id == hReal:
		setReal(!app.Opt.Real)
	case id == hOpt+4 && isArc(hw):
		app.Opt.Full = !app.Opt.Full
		app.Status, app.Bad = "Full Arc GPU use is off.", false
		if app.Opt.Full {
			app.Status = "Full Arc GPU use is on. If the game crashes with it, Paradise switches it off again."
			if !newArc(app.Vodka) {
				app.Status = "Full Arc GPU use needs version 16 of Paradise Core for Intel Arc. Get it in System, Versions."
			}
		}
	case id == hScaleDn || id == hScaleUp:
		app.Opt.stepScale(id == hScaleUp)
		app.Status, app.Bad = scaleAbout(app.Opt), false
	case id >= hOpt && id < hOpt+11:
		o := &app.Opt
		p := []*bool{&o.SkipIntro, &o.Mods, &o.RainFix, &o.WeatherFix, &o.Async, &o.RoadFix, &o.VSync, &o.StreamMem, &o.Unlock, &o.Pad, &o.SlowLoad}[id-hOpt]
		*p = !*p
		if *p && p == &o.VSync { // one sets a limit, the other removes it
			o.Unlock = false
			if o.Limit > 60 {
				o.Limit = 0
			}
		} else if *p && p == &o.Unlock {
			o.VSync, o.Limit = false, 0
		}
		switch {
		case p == &o.Unlock && o.Unlock:
			app.Status, app.Bad = "No frame cap. Your PC works harder and gets warmer. If the game acts up, turn Frame cap back on.", false
		case p == &o.Unlock:
			app.Status, app.Bad = "Frame cap is on, set by your profile.", false
		}
	case id == hLimDn || id == hLimUp:
		app.Opt.stepLimit(id == hLimUp)
		switch {
		case app.Opt.Limit == 0:
			app.Status, app.Bad = "The frame limit is set by your profile.", false
		case app.Opt.Limit > 60:
			app.Status, app.Bad = fmt.Sprintf("Up to %d FPS. This needs a fast PC. If the game acts up, choose 60.", app.Opt.Limit), false
		default:
			app.Status, app.Bad = fmt.Sprintf("Up to %d FPS.", app.Opt.Limit), false
		}
	case id == hVerChip:
		openTab(tabOld)
		return
	case id == hGenDn || id == hGenUp:
		app.Opt.stepGen(id == hGenUp, genChoices(hw, app.Vodka))
		app.Status, app.Bad = genAbout(app.Opt.Gen), false
		if !profiles[app.Profile].FrameGen {
			app.Status = profiles[app.Profile].Name + " never uses generated frames. Choose Balanced or Highest FPS for this."
		} else if app.Opt.Gen != "" {
			app.FrameGen = true
			if app.Opt.VSync && !strings.HasSuffix(app.Opt.Gen, "2x") {
				app.Status = "With V-Sync 60 on, frame generation stays at 2x. Turn V-Sync off for more."
			}
		}
	case id >= hRes && id < hRes+len(resolutions):
		app.Opt.Res = id - hRes
	case id >= hBak && id < hBak+savesPerPage:
		if app.Busy == "" && !backing && app.Vodka != "" {
			switch app.SaveView {
			case 0:
				restore(id - hBak)
			case 1:
				useStory(stories[app.Page*savesPerPage+id-hBak])
			case 2:
				transferFrom(app.Sources[id-hBak])
			}
		}
		return
	case id == hMine, id == hStory, id == hTrans:
		app.SaveView, app.Page = map[int]int{hMine: 0, hStory: 1, hTrans: 2}[id], 0
		if id == hTrans {
			findSaves()
		}
		return
	case id == hFolder:
		if app.Busy == "" && app.Vodka != "" {
			if d := pickFolder("Choose the folder named saves"); d != "" {
				if s, ok := pickedSaves(d); ok {
					transferFrom(s)
				} else {
					fail("That folder has no GTA 6 saves. Pick the folder named saves, inside " + titleID + ".")
				}
			}
		}
		return
	case id == hBrowse, id == hInst:
		app.ModView = id - hBrowse
		openTab(3)
		return
	case id == hFile:
		if app.Busy == "" && app.Vodka != "" {
			installFile()
		}
		return
	case id == hUpMods:
		updateMods()
		return
	case id >= hModOn && id < hModOn+instPerPage:
		i := app.Page*instPerPage + id - hModOn
		setMod(i, !app.Installed[i].On)
		return
	case id >= hModDel && id < hModDel+instPerPage:
		deleteMod(app.Page*instPerPage + id - hModDel)
		return
	case id == hWin:
		openSite()
		return
	case id == hHere:
		closeSite()
		openWeb(siteMods)
		return
	case id == hExt:
		shell("open", siteMods, "", "")
		return
	case id == hVerFile:
		if app.Busy == "" {
			pickApp(false)
		}
		return
	case id == hUpdate:
		updateApp()
		return
	case id >= hOld && id < hOld+oldPerPage:
		getApp(app.Older[app.Page*oldPerPage+id-hOld])
		return
	case id == hPrev || id == hNext:
		turn(map[int]int{hPrev: -1, hNext: 1}[id])
		return
	case id == hMusic:
		if app.Vodka != "" {
			openFolder(filepath.Join(filepath.Dir(app.Vodka), "plugins", "gta6-custom-radio", "music"))
		}
		return
	case id == hRadio:
		if app.Busy == "" && app.Vodka != "" {
			installRadio()
		}
		return
	case id == hSearch:
		return
	case id >= hMod && id < hMod+modsPerPage:
		if app.Busy == "" && app.Vodka != "" {
			installMod(app.Shown[app.Page*modsPerPage+id-hMod])
		}
		return
	case id >= hModPage && id < hModPage+modsPerPage:
		m := app.Shown[app.Page*modsPerPage+id-hModPage]
		shell("open", "https://"+m.Host+"/"+m.Repo, "", "")
		return
	case id >= hNV && id <= hIntel:
		app.Brand = id - hNV
	case id >= hWeb && id < hWeb+4, id >= hLocal && id <= hSixRun:
		clickWeb(id)
		return
	case id >= hGet && id < hGet+len(versions):
		if app.Busy == "" {
			downloadVersion(id - hGet)
		}
		return
	case id >= hBuild && id < hBuild+len(versions):
		if app.Busy == "" {
			buildVersion(id - hBuild)
		}
		return
	case id >= hUse && id < hUse+len(versions):
		if app.Busy != "" || app.Built[id-hUse] == "" {
			return
		}
		useVersion(id - hUse)
	case id >= hLang && id < hLang+len(languages):
		app.Lang, app.Tab = languages[id-hLang].ID, 5
		canvas.language(app.Lang)
	case id >= hTool && id < hTool+len(tools):
		useTool(id - hTool)
		return
	case id == hBackNow:
		backup(false)
		return
	case id == hBackDir:
		openFolder(backupDir())
		return
	}
	switch id {
	case hP0, hP1, hP2, hP3:
		app.Profile = id - hP0
	case hFrameGen:
		if profiles[app.Profile].FrameGen {
			if app.FrameGen = !app.FrameGen; app.FrameGen {
				app.Opt.Real = false
			}
		}
	case hBoost:
		app.Boost = !app.Boost
	case hGame, hVodka:
		if app.Busy != "" {
			return
		}
		if id == hGame {
			p := pick("Choose the game", gameExe)
			if p == "" {
				return
			}
			if !isGame(p) { // Windows also shows shortcuts in that window
				q := gameNear(p)
				if q == "" {
					fail("That file is not the game. Choose " + gameExe + ".")
					tell(wrongGame(p))
					return
				}
				p = q
			}
			app.Game = p
			save()
		} else {
			p := pick("Choose vodka.exe from your Paradise Core folder", "vodka.exe;vodka-continued.exe")
			if p == "" {
				return
			}
			if !isEngine(p) {
				q := engineNear(p)
				if q == "" {
					s := filepath.Base(p) + " is not the engine. Choose vodka.exe in the folder you extracted."
					fail(s)
					tell(s)
					return
				}
				p = q
			}
			old := app.Vodka
			app.Vodka = p
			save()
			movedVodka(old)
		}
		ready()
	case hShaders:
		if ok {
			shaders()
		}
	case hPlay:
		if ok {
			play()
		}
	}
	save()
}

func turn(d int) {
	if app.Tab == 3 || app.Tab == tabOld || app.Tab == 2 && app.SaveView == 1 {
		app.Page = max(0, min(app.Page+d, app.pages()-1))
	}
}

func redraw() { pInval.Call(hwnd, 0, 0) }

func proc(h, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case 0x0F: // WM_PAINT
		var ps paint
		dc, _, _ := pBegin.Call(h, uintptr(unsafe.Pointer(&ps)))
		canvas.draw(&app)
		b := bmpHeader{w: int32(canvas.W), h: -int32(canvas.H), planes: 1, bits: 32}
		b.size = uint32(unsafe.Sizeof(b))
		pBlit.Call(dc, 0, 0, uintptr(canvas.W), uintptr(canvas.H), 0, 0, 0, uintptr(canvas.H),
			uintptr(unsafe.Pointer(&canvas.Pix[0])), uintptr(unsafe.Pointer(&b)), 0)
		pEnd.Call(h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x14: // WM_ERASEBKGND
		return 1
	case 0x200, 0x202: // WM_MOUSEMOVE, WM_LBUTTONUP
		id := hitTest(&app, float64(int16(l))/canvas.S, float64(int16(l>>16))/canvas.S)
		if m == 0x202 {
			app.Focus = hNone
			click(id)
			redraw()
		} else if id != app.Hover {
			app.Hover = id
			t := track{flags: 2, hwnd: h}
			t.size = uint32(unsafe.Sizeof(t))
			pTrack.Call(uintptr(unsafe.Pointer(&t)))
			redraw()
		}
		return 0
	case 0x201: // WM_LBUTTONDOWN: take the keyboard back from a website
		pFocus.Call(h)
		return 0
	case 0x2A3: // WM_MOUSELEAVE
		app.Hover = hNone
		redraw()
		return 0
	case 0x100: // WM_KEYDOWN
		shift, _, _ := pKey.Call(0x10)
		ctrl, _, _ := pKey.Call(0x11)
		first := l&(1<<30) == 0
		switch {
		case w == 0x09 && ctrl&0x8000 == 0: // Tab
			app.Focus = step(&app, shift&0x8000 != 0)
		case w == 0x09 && first: // Ctrl+Tab
			nextTab(shift&0x8000 != 0)
		case (w == 0x0D || w == 0x20 && (app.Tab != 3 || app.ModView == 1)) && first: // Enter, Space
			if _, ok := layout(&app)[app.Focus]; ok && app.Focus != hNone {
				click(app.Focus)
				if _, ok := layout(&app)[app.Focus]; !ok {
					app.Focus = hNone
				}
			} else if w == 0x0D && app.Tab == 0 {
				click(hPlay)
			}
		case w == 0x1B: // Escape
			app.Focus = hNone
			if app.Tab == tabLang {
				openTab(5)
			}
		case w == 0x21 || w == 0x22: // Page Up, Page Down
			turn(map[bool]int{true: -1, false: 1}[w == 0x21])
		case w >= '1' && w <= '4' && app.Tab == 0:
			click(hP0 + int(w-'1'))
		}
		redraw()
		return 0
	case 0x102: // WM_CHAR
		if app.Tab == 3 && app.ModView == 0 {
			if s := []rune(app.Search); w == 8 && len(s) > 0 {
				search(string(s[:len(s)-1]))
			} else if w >= 32 && w != 127 && w < 0xD800 && len(s) < 60 {
				search(app.Search + string(rune(w)))
			}
			redraw()
		}
		return 0
	case 0x20A: // WM_MOUSEWHEEL
		if int16(w>>16) < 0 {
			turn(1)
		} else {
			turn(-1)
		}
		redraw()
		return 0
	case 0x05: // WM_SIZE
		webShow(w != 1)
		if w == 1 {
			trim()
		}
		return 0
	case 0x113: // WM_TIMER
		ic, _, _ := pIconic.Call(h)
		if app.Web != "" && app.Busy != "game" {
			return 0 // the website covers the meters
		}
		// Minimised with nothing running: no sampling and no drawing at all.
		if ic == 0 || app.Busy == "game" {
			sample()
		}
		if ic == 0 {
			redraw()
		}
		return 0
	case wmLink: // another Paradise was started by a link
		if r, _, _ := u32.NewProc("IsIconic").Call(h); r != 0 {
			pShow.Call(h, 9)
		}
		if w == linkMods || w == linkHome {
			openLink(int(w))
		}
		if w == linkPlay {
			switch {
			case app.Busy == "game":
				app.Status, app.Bad = "The game is already running. Close it first, then press Play again.", true
			case app.Busy != "":
				app.Status, app.Bad = "Paradise is still busy. Wait until it is done, then press Play again.", true
			case app.Game == "" || app.Vodka == "":
				openTab(tabFiles)
				ready()
			default:
				play()
			}
		}
		redraw()
		return 0
	case wmDone:
		select {
		case r := <-done:
			finished(r)
			redraw()
		default:
		}
		return 0
	case 0x02: // WM_DESTROY
		closeWeb()
		closeSite()
		pQuit.Call(0)
		return 0
	}
	r, _, _ := pDefProc.Call(h, m, w, l)
	return r
}

func main() {
	runtime.LockOSThread()
	if len(os.Args) == 8 && os.Args[1] == "--web" || len(os.Args) == 4 && os.Args[1] == "--site" {
		webMain(os.Args[2:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" { // also keeps the mark inside the .exe
		os.Stdout.WriteString(versionMark)
		return
	}
	link := linkNone
	if len(os.Args) == 3 && os.Args[1] == "--link" {
		if link = linkAction(os.Args[2]); link != linkNone {
			if h, _, _ := pFind.Call(0, 0, uintptr(unsafe.Pointer(w16("ParadiseLauncher"))), 0); h != 0 { // use the open window
				u32.NewProc("SetForegroundWindow").Call(h)
				pPost.Call(h, wmLink, uintptr(link), 0)
				return
			}
		}
	}
	if len(os.Args) == 2 && os.Args[1] == "--play" {
		if h, _, _ := pFind.Call(0, 0, uintptr(unsafe.Pointer(w16("ParadiseLauncher"))), 0); h != 0 {
			u32.NewProc("SetForegroundWindow").Call(h)
			pPost.Call(h, wmLink, linkPlay, 0)
			return
		}
	}
	left, leftAt := watchSelf()
	debug.SetGCPercent(50) // a few MB of data, so keep the footprint small
	runtime.GOMAXPROCS(2)
	dc, _, _ := pGetDC.Call(0)
	dpi, _, _ := pCaps.Call(dc, 88)
	pRelDC.Call(0, dc)
	sh, _, _ := pMetric.Call(1)
	sw, _, _ := pMetric.Call(0)
	scale := "1"
	for _, s := range []struct {
		n string
		v float64
	}{{"1.25", 1.25}, {"1.5", 1.5}, {"2", 2}} {
		if float64(dpi)/96 >= s.v-.01 && s.v*H+90 < float64(sh) {
			scale = s.n
		}
	}
	ole.NewProc("CoInitializeEx").Call(0, 2) // the folder window needs it
	canvas = newCanvas(scale)
	fetch = curl
	hw = detect()
	load()
	canvas.language(app.Lang)
	initGPU()
	sample()

	inst, _, _ := pModule.Call(0)
	icon, _, _ := pIcon.Call(inst, 1)
	cur, _, _ := pCursor.Call(0, 32512)
	cls := wndClass{proc: syscall.NewCallback(proc), inst: inst, icon: icon, iconSm: icon, cursor: cur, name: w16("ParadiseLauncher")}
	cls.size = uint32(unsafe.Sizeof(cls))
	pRegister.Call(uintptr(unsafe.Pointer(&cls)))
	const style = 0x02CA0000 // caption, system menu, minimise, no drawing over the website
	rc := rect{0, 0, int32(canvas.W), int32(canvas.H)}
	pAdjust.Call(uintptr(unsafe.Pointer(&rc)), style, 0)
	ww, wh := int(rc.r-rc.l), int(rc.b-rc.t)
	hwnd, _, _ = pCreate.Call(0, uintptr(unsafe.Pointer(w16("ParadiseLauncher"))), uintptr(unsafe.Pointer(w16("Paradise "+appVersion))), style,
		uintptr((int(sw)-ww)/2), uintptr((int(sh)-wh)/2), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	if hwnd == 0 {
		return
	}
	paintFrame()
	pShow.Call(hwnd, 5)
	if len(os.Args) > 1 && os.Args[1] == "--updated" {
		app.Status = "This is now Paradise " + appVersion + "."
	}
	registerLink()
	afterStart()
	lookBack(left, leftAt)
	if a := hw.advice(app.Vodka); a != "" && app.Game != "" && app.Vodka != "" {
		app.Status = a
	}
	if len(os.Args) > 1 && os.Args[1] == "--play" && app.Game != "" && app.Vodka != "" {
		play()
	}
	if link == linkNone && (len(os.Args) < 2 || os.Args[1] != "--play") {
		suggestCore()
		arcNews()
	}
	if link != linkNone {
		pPost.Call(hwnd, wmLink, uintptr(link), 0)
	}
	pTimer.Call(hwnd, 1, 2000, 0)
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

// paintFrame gives the window's title bar the color of the top row. Windows 10 only makes it dark.
func paintFrame() {
	set := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if set.Find() != nil {
		return
	}
	for _, a := range [][2]uint32{{20, 1}, {35, 0x001a1106}, {36, 0x00fff9ee}} { // dark, bar and text as BGR
		v := a[1]
		set.Call(hwnd, uintptr(a[0]), uintptr(unsafe.Pointer(&v)), 4)
	}
}
