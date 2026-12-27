package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var peakVRAM, peakRAM float64 // in percent, since the game started

func reportDir() string   { return filepath.Join(dataDir, "Crash reports") }
func playingFile() string { return filepath.Join(dataDir, "playing.json") }
func ownCrash() string    { return filepath.Join(dataDir, "launcher-crash.txt") }

func me() privacy {
	return privacy{os.Getenv("USERPROFILE"), os.Getenv("USERNAME"), os.Getenv("COMPUTERNAME")}
}

// windowsEvents asks Windows for its notes since a moment. It takes a second at most and needs no rights.
func windowsEvents(since time.Time, engine string) []event {
	ms := time.Since(since).Milliseconds() + 5000
	when := fmt.Sprintf("TimeCreated[timediff(@SystemTime) <= %d]", ms)
	var out []event
	for _, q := range [][2]string{
		{"Application", "*[System[(Provider[@Name='Application Error'] or Provider[@Name='Application Hang']) and " + when + "]]"},
		{"System", "*[System[(Level=1 or Level=2 or Level=3) and " + when + "]]"},
	} {
		c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "wevtutil.exe"), "qe", q[0], "/q:"+q[1], "/c:300", "/rd:true", "/f:xml")
		c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow}
		t := time.AfterFunc(15*time.Second, func() {
			if c.Process != nil {
				c.Process.Kill()
			}
		})
		b, _ := c.Output()
		t.Stop()
		out = append(out, parseEvents(b, engine, filepath.Base(selfPath()))...)
	}
	return out
}

// snapshot collects what belongs to the window, so the slow part can run beside it.
func snapshot(why string, start time.Time) *Crash {
	c := &Crash{Why: why, At: time.Now(), Private: me()}
	add := func(k, f string, a ...any) { c.Facts = append(c.Facts, [2]string{k, fmt.Sprintf(f, a...)}) }
	maj, mnr, build := windowsVersion()
	add("Windows", "%d.%d build %d", maj, mnr, build)
	add("Processor", "%s, %d cores", strings.TrimSpace(hw.CPU), hw.Cores)
	add("Graphics card", "%s, %.0f GB", hw.GPU, hw.VRAM)
	add("Graphics driver", "%s", hw.Driver)
	add("Memory", "%.0f GB, %.0f GB with the page file", hw.RAM, hw.Commit)
	add("Free on Windows drive", "%.0f GB", hw.Free)
	if peakRAM > 0 || peakVRAM > 0 {
		add("Most used in game", "memory %.0f%%, video memory %.0f%%", peakRAM, peakVRAM)
		if sess.n >= 15 {
			add("Average in game", "processor %.0f%%, graphics card %.0f%%", sess.cpu/sess.n, sess.gpu/sess.n)
		}
	}
	add("Preset", "%s", profiles[app.Profile].Name)
	add("Frame generation", "%v %s", app.FrameGen, app.Opt.Gen)
	o, _ := json.Marshal(app.Opt)
	add("Options", "%s", o)
	add("Game first", "%v", app.Boost)
	if st, err := os.Stat(app.Vodka); err == nil {
		add("Engine", "%s, %d bytes, %s", app.Vodka, st.Size(), st.ModTime().Format("2006-01-02 15:04"))
	} else {
		add("Engine", "not found: %s", app.Vodka)
	}
	if st, err := os.Stat(app.Game); err == nil {
		add("Game file", "%s, %d bytes", app.Game, st.Size())
	} else {
		add("Game file", "not found: %s", app.Game)
	}
	if app.Vodka == "" {
		return c
	}
	n := 0
	for _, m := range listMods(records(), app.Vodka, modsDir()) {
		s := "off"
		if m.On && app.Opt.Mods {
			s = "on"
			for _, f := range m.Files {
				f = filepath.Base(f)
				if e := strings.ToLower(filepath.Ext(f)); e == ".dll" || e == ".asi" {
					c.Mods = append(c.Mods, f[:len(f)-len(e)])
				}
			}
		}
		if n++; n <= 60 {
			add(fmt.Sprintf("Mod %d", n), "%s %s, %s, in %s", m.Name, m.Tag, s, m.Where)
		}
	}
	return c
}

// fill adds the files and what Windows knows. It must not touch the window.
func (c *Crash) fill(engine, mods string, inis []string, since time.Time) {
	c.Log = readEnds(filepath.Join(dataDir, "paradise.log"), 3<<20)
	c.Events = windowsEvents(since, filepath.Base(engine))
	for i, p := range inis {
		c.Files = append(c.Files, extra{fmt.Sprintf("engine settings %d.txt", i+1), p + "\n\n" + tailOf(p, 256<<10)})
	}
	if engine == "" {
		return
	}
	for _, r := range cacheRoots(engine, os.Getenv("LARP_CACHE_DIR"), os.Getenv("LOCALAPPDATA")) {
		for _, dir := range []string{r, filepath.Dir(r)} {
			for _, n := range []string{"crashes.log", "prep-crashes.log"} {
				if p := filepath.Join(dir, n); isFile(p) {
					c.Files = append(c.Files, extra{fmt.Sprintf("engine %d %s.txt", len(c.Files), strings.TrimSuffix(n, ".log")), tailOf(p, 128<<10)})
				}
			}
		}
	}
	n := 0
	for _, dir := range []string{mods, filepath.Dir(engine)} { // logs that mods wrote in this session
		l, _ := filepath.Glob(filepath.Join(dir, "*.log"))
		for _, p := range l {
			if st, err := os.Stat(p); err == nil && st.ModTime().After(since) && n < 6 {
				n++
				c.Files = append(c.Files, extra{"mod log " + filepath.Base(p) + ".txt", tailOf(p, 256<<10)})
			}
		}
	}
}

type saved struct {
	file, why, try string
	kind           string
}

// report writes the zip beside the window and then tells the player.
func report(c *Crash, since time.Time, wait time.Duration) {
	engine, mods, inis := app.Vodka, "", []string(nil)
	if engine != "" {
		mods, inis = modsDir(), iniFiles()
	}
	go func() {
		time.Sleep(wait) // Windows writes its note a moment after the crash
		c.fill(engine, mods, inis, since)
		why, try := c.cause()
		f, err := c.write(reportDir())
		finish(result{kind: "report", err: err, data: saved{f, why, try, c.Why}})
	}()
}

func reported(r result) {
	s := r.data.(saved)
	if r.err != nil {
		if s.kind == whyAsked {
			fail("The report could not be saved: " + r.err.Error())
		}
		return
	}
	show := func() {
		if !shell("open", "explorer.exe", `/select,"`+s.file+`"`, "") {
			openFolder(reportDir())
		}
	}
	if s.kind == whyAsked {
		if app.Busy == "" {
			app.Status, app.Bad = "The report is saved. Send the marked zip.", false
		}
		show()
		return
	}
	if app.Busy != "" { // the next game is on already, so do not get in its way
		return
	}
	app.Status, app.Bad = s.why+" "+s.try, true
	paintFrame()
	pShow.Call(hwnd, 9)
	if ask(s.kind + ".\n\n" + s.why + "\n" + s.try + "\n\nParadise saved a crash report without your name, IP addresses or passwords. Show the file, so you can send it?") {
		show()
	}
}

// askReport is the button in Tools. It also works while the game hangs.
func askReport() {
	since := time.Now().Add(-time.Hour)
	if st, err := os.Stat(filepath.Join(dataDir, "paradise.log")); err == nil {
		since = st.ModTime().Add(-15 * time.Minute)
	}
	if p := readPlaying(playingFile()); p != nil {
		since = p.Start
	}
	if app.Busy == "" {
		app.Status, app.Bad = "Saving a report…", false
	}
	report(snapshot(whyAsked, since), since, 0)
}

func startedPlaying(pid int, engine string) {
	peakVRAM, peakRAM = 0, 0
	b, _ := json.Marshal(Playing{pid, time.Now(), filepath.Base(engine)})
	os.WriteFile(playingFile(), b, 0o644)
}

// stillRuns is true when that process is still the game.
func stillRuns(p *Playing) bool {
	h, err := syscall.OpenProcess(0x1000, false, uint32(p.Pid)) // QUERY_LIMITED_INFORMATION
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if syscall.GetExitCodeProcess(h, &code) != nil || code != 259 {
		return false
	}
	b := make([]uint16, 1024)
	n := uint32(len(b))
	r, _, _ := k32.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	return r != 0 && strings.EqualFold(filepath.Base(syscall.UTF16ToString(b[:n])), p.Engine)
}

// watchSelf keeps what Go prints when Paradise crashes. It returns what the last crash left.
func watchSelf() (left string, at time.Time) {
	os.MkdirAll(dataDir, 0o755)
	if left = strings.TrimSpace(tailOf(ownCrash(), 512<<10)); left != "" {
		at = time.Now()
		if st, err := os.Stat(ownCrash()); err == nil {
			at = st.ModTime()
		}
	}
	os.Truncate(ownCrash(), 0) // not renamed or removed: a virus scanner or another Paradise may have it open
	if f, err := os.OpenFile(ownCrash(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
	return
}

// lookBack runs once at the start: did Paradise crash, or did everything stop during a game?
func lookBack(left string, at time.Time) {
	p := readPlaying(playingFile())
	if p != nil && stillRuns(p) {
		p = nil // Paradise was closed, and the game goes on
	} else if p != nil {
		os.Remove(playingFile())
	}
	if left != "" {
		since := at.Add(-10 * time.Minute)
		if p != nil {
			since = p.Start
		}
		c := snapshot(whyApp, since)
		c.At, c.Panic = at, left
		report(c, since, 0)
		return
	}
	if p == nil {
		return
	}
	since, c := p.Start, snapshot(whyPC, p.Start)
	engine, mods, inis := app.Vodka, modsDir(), iniFiles()
	go func() {
		c.fill(engine, mods, inis, since)
		log := paintRE.ReplaceAllString(c.Log, "")
		down := false
		for _, e := range c.Events {
			s := strings.ToLower(e.Source)
			down = down || strings.HasSuffix(s, "kernel-power") || strings.HasSuffix(s, "systemerrorreporting")
		}
		switch {
		case endedWell(log):
			return
		case faultRE.MatchString(log):
			c.Why = whyGame
		case !down: // the PC was turned off, or the player ended both
			return
		}
		if st, err := os.Stat(filepath.Join(dataDir, "paradise.log")); err == nil {
			c.At, c.Took = st.ModTime(), st.ModTime().Sub(since)
		}
		why, try := c.cause()
		f, err := c.write(reportDir())
		finish(result{kind: "report", err: err, data: saved{f, why, try, c.Why}})
	}()
}

func windowsVersion() (uint32, uint32, uint32) {
	v := struct {
		size, major, minor, build, platform uint32
		csd                                 [128]uint16
	}{}
	v.size = uint32(unsafe.Sizeof(v))
	syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v)))
	return v.major, v.minor, v.build
}
