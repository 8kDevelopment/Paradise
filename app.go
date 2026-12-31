package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// App is all of Paradise without its window.
type App struct {
	mu     sync.Mutex
	dir    string // %LOCALAPPDATA%\Paradise
	local  string // %LOCALAPPDATA%
	cfg    Config
	hw     Hardware
	st     Status
	runner Runner
	lines  []string
	log    *os.File // the log of the game that runs
	note   Notice
	notes  int
	subs   map[chan struct{}]bool
	online struct { // what was read from the internet
		engine []release
		dev    []release
		app    []release
		at     time.Time
		err    string
	}
	webMods []WebMod
	plan    *ModPlan // waits for the player's yes
	gameOK  string
	dev     *devServer
	load    Load
	ui      Window
}

// Window is what only the real window can do.
type Window interface {
	PickFolder(title string) string
	PickFile(title, filter string) string
	SaveFile(title, name string) string
	Open(target string) // a folder, file or web address
	Reveal(file string)
	Minimise()
	Restore()
	Restart(args ...string)
	Elevated(exe, args, dir string) bool
}

// Notice is a message at the edge of the window.
type Notice struct {
	N    int    `json:"n"`
	Bad  bool   `json:"bad"`
	Text string `json:"text"`
	Hint string `json:"hint"`
}

type Load struct {
	CPU  float64 `json:"cpu"`
	RAM  float64 `json:"ram"`
	GPU  float64 `json:"gpu"`
	VRAM float64 `json:"vram"`
}

func newApp(dir, local string, ui Window) *App {
	a := &App{dir: dir, local: local, ui: ui, subs: map[chan struct{}]bool{}, load: Load{-1, -1, -1, -1}}
	manifests = filepath.Join(dir, "tequila")
	a.cfg = loadConfig(dir)
	a.runner.Line = a.line
	a.runner.State = func(f func(*Status)) {
		a.mu.Lock()
		f(&a.st)
		a.mu.Unlock()
		a.changed()
	}
	return a
}

// changed tells every open page to ask for the new state.
func (a *App) changed() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for c := range a.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (a *App) line(s string) {
	a.mu.Lock()
	a.lines = append(a.lines, s)
	if len(a.lines) > 2000 {
		a.lines = append([]string{}, a.lines[len(a.lines)-1500:]...)
	}
	if a.log != nil {
		a.log.WriteString(s + "\r\n")
	}
	a.mu.Unlock()
}

func (a *App) setLog(f *os.File) {
	a.mu.Lock()
	a.log = f
	a.mu.Unlock()
}

func (a *App) tell(bad bool, text, hint string) {
	a.mu.Lock()
	a.notes++
	a.note = Notice{a.notes, bad, text, hint}
	a.mu.Unlock()
	a.changed()
}

// conf is the configuration of this moment. Its maps and lists are never changed, only replaced.
func (a *App) conf() Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

func (a *App) hard() Hardware {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.hw
}

func (a *App) edit(f func(*Config)) error {
	a.mu.Lock()
	f(&a.cfg)
	err := a.cfg.save(a.dir)
	a.mu.Unlock()
	a.changed()
	if err != nil {
		return errors.New("Paradise could not save its settings: " + err.Error())
	}
	return nil
}

func (a *App) data() string        { return folderOf(a.conf().Engine, a.local, "data") }
func (a *App) cache() string       { return folderOf(a.conf().Engine, a.local, "cache") }
func (a *App) logs() string        { return filepath.Join(a.dir, "logs") }
func (a *App) iniBackups() string  { return filepath.Join(a.dir, "Settings backups") }
func (a *App) saveBackups() string { return filepath.Join(a.dir, "Save backups") }
func (a *App) saves() string       { return filepath.Join(a.data(), titleID, "saves") }
func (a *App) box() ModBox {
	return ModBox{Dir: a.conf().Engine, Records: filepath.Join(a.dir, "tequila-mods.json"), Backups: filepath.Join(a.dir, "Mod backups")}
}

// job runs something longer beside the window. Only one at a time, and none while the game runs.
func (a *App) job(kind, message string, f func(say func(string, int64, int64)) (string, error)) error {
	a.mu.Lock()
	if a.st.Active {
		a.mu.Unlock()
		return errBusy(a.st.Kind)
	}
	a.st = Status{Kind: kind, Message: message, Active: true, Since: time.Now()}
	a.mu.Unlock()
	a.changed()
	go func() {
		last := time.Time{}
		done, err := f(func(m string, d, t int64) {
			if t > 0 && d < t && time.Since(last) < 80*time.Millisecond {
				return
			}
			last = time.Now()
			a.runner.State(func(s *Status) { s.Message, s.Done, s.Total = first(m, s.Message), d, t })
		})
		a.mu.Lock()
		a.st = Status{Kind: kind, Message: done, Failed: err != nil}
		a.mu.Unlock()
		if err != nil {
			a.tell(true, sentence(err), "")
		} else if done != "" {
			a.tell(false, done, "")
		} else {
			a.changed()
		}
	}()
	return nil
}

func errBusy(kind string) error {
	if kind == "play" {
		return errors.New("the game is running. Close it first")
	}
	return errors.New("wait until the work that goes on is done")
}

// sentence makes an error a text for people.
func sentence(err error) string {
	s := strings.TrimSpace(err.Error())
	if s == "" {
		return ""
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "…") {
		s += "."
	}
	return s
}

func sentenceOf(s string) string {
	if s == "" {
		return ""
	}
	return sentence(errors.New(s))
}

// ---- the connection ----

// setEngine connects the chosen Tequila folder. The player may also choose a file in it.
func (a *App) setEngine(p string) error {
	if strings.EqualFold(filepath.Ext(p), ".exe") {
		p = filepath.Dir(p)
	}
	e := look(p)
	if !e.OK {
		return errors.New(e.Problem)
	}
	return a.edit(func(c *Config) { c.Engine = p })
}

func (a *App) setGame(p string) error {
	g := checkGame(p)
	if !g.OK {
		return errors.New(g.Problem)
	}
	return a.edit(func(c *Config) { c.Game = p })
}

// nativeFit says whether Native knows this version of the game: "yes", "no" or "" when it was not read yet.
func (a *App) nativeFit() string {
	stamp, hash, ok := strings.Cut(a.conf().Hash, "|")
	if !ok || stamp != a.gameStamp() {
		return ""
	}
	if hash == gameBuild {
		return "yes"
	}
	return "no"
}

func (a *App) gameStamp() string {
	st, err := os.Stat(a.conf().Game)
	if err != nil {
		return "-"
	}
	return fmt.Sprintf("%d.%d.%s", st.Size(), st.ModTime().UnixNano(), modID(a.conf().Game))
}

func (a *App) engineStamp() string {
	e := a.conf().Engine
	return modID(stampOf(filepath.Join(e, engineExe), filepath.Join(e, "native", "tequila_native.dll"), filepath.Join(e, "native", "tequila-native.exe")))
}

// verified is the result of the last full check, as long as the files are the same.
func (a *App) verified() (string, []string) {
	p := strings.SplitN(a.conf().Verified, "|", 3)
	if len(p) < 2 || p[0] != a.engineStamp() {
		return "", nil
	}
	if len(p) == 3 && p[2] != "" {
		return p[1], strings.Split(p[2], "\n")
	}
	return p[1], nil
}

// test checks both places in full: files, build ID, SHA-256, the game's version, and whether Tequila starts.
func (a *App) test(say func(string, int64, int64)) (string, error) {
	e, g := look(a.conf().Engine), checkGame(a.conf().Game)
	if !e.OK {
		return "", errors.New("Tequila: " + e.Problem)
	}
	say("Checking the files of Tequila", 0, 1)
	e = verify(a.conf().Engine, e, func(d, t int) { say("Checking the files of Tequila", int64(d), int64(t)) })
	v := a.engineStamp() + "|" + e.Official + "|" + strings.Join(e.Changed[:min(len(e.Changed), 40)], "\n")
	a.edit(func(c *Config) { c.Verified = v })
	if !g.OK {
		return "", errors.New("the game: " + g.Problem)
	}
	say("Reading the version of the game", 0, 0)
	h, err := blake3(a.conf().Game)
	if err != nil {
		return "", errors.New("the game could not be read: " + err.Error())
	}
	s := a.gameStamp() + "|" + h
	a.edit(func(c *Config) { c.Hash = s })
	say("Starting Tequila for a moment", 0, 0)
	if err := tryEngine(a.conf().Engine); err != nil {
		return "", err
	}
	s = "Connected. Tequila " + first(e.Version, "of an unknown version") + " and the game answer."
	if e.Official == "changed" {
		s = fmt.Sprintf("Connected, but %d files of Tequila are not the official ones. Press Repair in Engine.", len(e.Changed))
	}
	return s, nil
}

// ---- starting ----

func (a *App) launch() Launch {
	text, _ := readText(iniPath(a.data()))
	ini, hw := readIni(text), a.hard()
	if s := screens(); len(s) > 0 {
		hw.Screens = s // a monitor may have been plugged in since
	}
	return Launch{Chosen: chosenSize(text), Old: olderThan(inspect(a.conf().Engine), "1.1.0"), Dir: a.conf().Engine, Game: a.conf().Game, Data: a.data(), Cache: a.cache(), Logs: a.logs(), Opt: a.conf().Opt, Ini: ini, HW: hw, Lang: engineLang(a.conf().Lang), Lost: a.conf().Lost, Prepared: a.prepared(),
		Join: joinWaits(a.local, time.Now())}
}

// Check is one line of the launch diagnostics.
type Check struct {
	Name string `json:"name"`
	OK   int    `json:"ok"` // 1 good, 2 a warning, 0 stops the start
	Text string `json:"text"`
	Fix  string `json:"fix"` // the action of the button beside it
}

func (a *App) checks() (out []Check) {
	add := func(name string, ok int, text, fix string) { out = append(out, Check{name, ok, text, fix}) }
	e, g := inspect(a.conf().Engine), checkGame(a.conf().Game)
	native := a.conf().Opt.get("engine") == "native"
	if e.OK {
		add("Tequila", 1, "Version "+first(e.Version, "unknown")+", build "+e.Build, "")
	} else {
		add("Tequila", 0, e.Problem, "engine")
	}
	if g.OK {
		add("Game", 1, gameExe+", "+gb(g.Size), "")
	} else {
		add("Game", 0, g.Problem, "game")
	}
	if !e.OK {
		return
	}
	f := have(a.conf().Engine)
	switch miss := missing(a.conf().Engine, a.hard()); {
	case !f["agility"]:
		add("Runtime files", 0, "Microsoft's Direct3D 12 files are missing. Tequila cannot start without them.", "runtimes")
	case len(miss) > 0:
		add("Runtime files", 2, "Not installed: "+strings.Join(miss, ", ")+".", "runtimes")
	default:
		add("Runtime files", 1, "All files for your card are there", "")
	}
	switch {
	case a.hard().RT == 0:
		add("Graphics card", 0, "Your card has no hardware ray tracing (DXR). The game needs it.", "")
	case a.hard().Vendor == "":
		add("Graphics card", 2, "No known graphics card was found.", "")
	case a.hard().VRAM > 0 && a.hard().VRAM < 5.5:
		add("Graphics card", 2, fmt.Sprintf("%s has only %.0f GB of video memory. Tequila saves as much of it as it can. Use Very Low or Low.", a.hard().GPU, a.hard().VRAM), "")
	default:
		add("Graphics card", 1, fmt.Sprintf("%s, %.0f GB", a.hard().GPU, a.hard().VRAM), "")
	}
	switch {
	case a.hard().Commit > 0 && a.hard().Commit < 24:
		add("Memory", 2, fmt.Sprintf("Windows can give out only %.0f GB with the page file. The game can run out of it. Let Windows manage the page file.", a.hard().Commit), "")
	case a.hard().RAM > 0:
		add("Memory", 1, fmt.Sprintf("%.0f GB, %.0f GB with the page file", a.hard().RAM, a.hard().Commit), "")
	}
	if a.hard().smtOff() {
		add("Processor", 2, "Your X3D processor shows only one thread for each core, so SMT seems to be off in the BIOS. The game can run better with it on.", "")
	}
	if l := overlays(); slices.Contains(l, "rtss.exe") {
		add("Overlays", 2, "RivaTuner (RTSS) is running. Its overlay can crash frame generation. Close it if you have problems.", "")
	} else if len(l) > 0 {
		add("Overlays", 1, "MSI Afterburner is running without RivaTuner. That is fine.", "")
	}
	if o := a.conf().Opt.get("optiscaler"); o != "off" {
		if !optiSources(a.conf().Engine, a.hard().Vendor) {
			add("OptiScaler", 2, "Files are missing, so the game starts without it.", "")
		} else if quickSHA(filepath.Join(a.conf().Engine, "dlssg-to-xefg", optiPlugin)) != optiBuild {
			add("OptiScaler", 2, "Your dlssg-to-xefg is not build 37, which Tequila 1.1.0 is made for.", "")
		} else {
			add("OptiScaler", 1, "Ready, "+o, "")
		}
	}
	if native {
		s := nativeState(a.conf().Engine, a.cache(), a.conf().Pack)
		switch {
		case !e.Native:
			add("Native mode", 0, "Files of Native are missing: "+strings.Join(e.Missing, ", ")+".", "repair")
		case a.hard().Bar == 0:
			add("Native mode", 2, noBar, "")
		case a.nativeFit() == "no":
			add("Native mode", 2, "Your game is not version 1.0.2.1, so Tequila will start Classic instead.", "")
		case !s.Made && s.Room != "":
			add("Native mode", 0, s.Room, "")
		case s.Stale:
			add("Native mode", 2, "Tequila is new, so render.pack is built again once at the next start. This can take several minutes. It is not an error.", "")
		case !s.Made:
			add("Native mode", 2, "The first start builds render.pack once. This can take several minutes, up to half an hour. It is not an error.", "")
		default:
			add("Native mode", 1, "render.pack is ready", "")
		}
	} else if !e.Classic {
		add("Classic mode", 0, "The shader-replace folder is missing.", "repair")
	} else {
		add("Classic mode", 1, "Shader cache: "+gb(a.cacheSize()), "")
		if p := a.conf().Prepared; p != "" && !a.prepared() {
			add("Shaders", 2, "Tequila or your driver is new, so changed shaders are made again at the next start. What still fits is kept.", "prepare")
		} else if p == "" {
			add("Shaders", 2, "Not prepared for this Tequila and driver yet. Without it the first start stutters for a long time.", "prepare")
		} else if a.unbuilt() {
			add("Shaders", 2, "Translated, but not all are built for your graphics card yet. The next start goes on with it.", "")
		} else {
			add("Shaders", 1, "Prepared", "")
		}
	}
	if a.hard().Vendor == "nvidia" {
		if a.conf().Profile != e.Build {
			add("NVIDIA profile", 2, "Tequila needs more shader memory in the driver. Windows asks for permission once.", "nvidia")
		} else {
			add("NVIDIA profile", 1, "Set", "")
		}
	}
	if n := 0; a.conf().Opt.get("mods") == "on" {
		bad := 0
		for _, m := range a.box().list() {
			if m.On {
				n++
				if len(m.Problems) > 0 {
					bad++
				}
			}
		}
		if bad > 0 {
			add("Mods", 2, fmt.Sprintf("%d of %d mods have a problem. Look in the Mod Manager.", bad, n), "mods")
		} else if n > 0 {
			add("Mods", 1, fmt.Sprintf("%d on", n), "")
		}
	}
	return
}

var overlayMemo struct {
	sync.Mutex
	at time.Time
	l  []string
}

// overlays looks every ten seconds at most for programs that draw over a game.
func overlays() []string {
	overlayMemo.Lock()
	defer overlayMemo.Unlock()
	if time.Since(overlayMemo.at) > 10*time.Second {
		overlayMemo.at, overlayMemo.l = time.Now(), runningOf("rtss.exe", "MSIAfterburner.exe")
	}
	return overlayMemo.l
}

// prepStamp changes with Tequila and with the graphics driver: then shaders are made anew.
func (a *App) prepStamp() string { return inspect(a.conf().Engine).Build + "|" + a.hard().Driver }

// unbuilt tells that Classic still has many shaders to build for the card. A few are always left, for new places.
func (a *App) unbuilt() bool { n := a.conf().Left; return n < 0 || n > 500 }

func (a *App) prepared() bool { return a.conf().Prepared == a.prepStamp() }

var sizeMemo struct {
	sync.Mutex
	dir string
	at  time.Time
	n   int64
}

func (a *App) cacheSize() int64 {
	sizeMemo.Lock()
	defer sizeMemo.Unlock()
	if d := a.cache(); d != sizeMemo.dir || time.Since(sizeMemo.at) > 3*time.Minute {
		sizeMemo.dir, sizeMemo.n, sizeMemo.at = d, dirSize(filepath.Join(d, "shaders"))+dirSize(filepath.Join(d, "pipelines")), time.Now()
	}
	return sizeMemo.n
}

func missing(dir string, h Hardware) (out []string) {
	want := map[string]bool{}
	for _, w := range wantRuntimes(h) {
		want[w] = true
	}
	for _, r := range listRuntimes(dir, false) {
		if want[r.ID] && r.State == "missing" {
			out = append(out, r.Title)
		}
	}
	return
}

// play starts the game through Tequila.
func (a *App) play() error { return a.start("", false) }

// playBench runs a benchmark, in Native mode and on the copy of the saves in out.
func (a *App) playBench(out string) error { return a.start(out, false) }

func (a *App) start(bench string, quick bool) error {
	for _, c := range a.checks() {
		if c.OK == 0 {
			return errors.New(c.Name + ": " + c.Text)
		}
	}
	l := a.launch()
	if bench != "" {
		l.Opt, l.Join = with(l.Opt, "engine", "native"), false
	}
	if quick {
		l.Opt = with(l.Opt, "lazy_pipelines", "on") // for this start only
	}
	native := l.native()
	if native && findGame(filepath.Join(l.Dir, "native", engineExe)) != nil {
		return errors.New("the game is still running. Close it first")
	}
	a.mu.Lock()
	if a.st.Active {
		defer a.mu.Unlock()
		return errBusy(a.st.Kind)
	}
	a.st = Status{Kind: "play", Phase: "start", Message: "Starting the game", Active: true, Bench: bench != "", Since: time.Now()}
	a.lines = nil
	a.mu.Unlock()
	a.changed()
	go a.playNow(l, native, bench)
	return nil
}

func (a *App) playNow(l Launch, native bool, bench string) {
	end := func(bad bool, text, hint string) {
		a.mu.Lock()
		a.st = Status{Kind: "play", Message: text, Failed: bad, Hint: hint}
		a.mu.Unlock()
		if text != "" {
			a.tell(bad, text, hint)
		}
		a.changed()
	}
	for _, d := range []string{l.Logs, l.Cache, filepath.Join(l.Data, titleID)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			end(true, "Paradise cannot write to "+d+".", "Check Windows Security, or move Tequila to another folder.")
			return
		}
	}
	if bench != "" {
		defer os.RemoveAll(filepath.Join(bench, "data")) // the copy; the results stay
	}
	if a.conf().Backup && bench == "" {
		if s := a.saves(); isDir(s) {
			makeBackup(s, a.saveBackups(), time.Now())
		}
	}
	if err := optiSync(l.Dir, native, l.Opt.get("optiscaler"), l.HW.Vendor); err != nil {
		a.tell(true, sentence(err), "")
		l.Opt = with(l.Opt, "optiscaler", "off") // it is not in place, so the game is not told of it
	}
	l.Bindings = ensureBindings(l.Game, l.Data)
	x := run{exe: filepath.Join(l.Dir, engineExe), dir: l.Dir, args: l.args(), boost: a.conf().Boost}
	vars := l.vars(false)
	if native {
		x.native = filepath.Join(l.Dir, "native", engineExe)
		x.log = filepath.Join(l.Logs, "tequila-native.log")
		x.making = filepath.Join(l.Logs, "native-progress")
		os.MkdirAll(x.making, 0o755)
		clearMaking(x.making)
		putLogsAway(x.log)
		vars[makingEnv] = x.making
	}
	if bench != "" {
		for k, v := range benchVars(bench) {
			vars[k] = v
		}
		delete(vars, "SIXM_LAUNCH_JOIN")
	}
	x.env = environ(os.Environ(), vars)
	if a.hard().Vendor == "nvidia" && a.conf().Profile != inspect(l.Dir).Build {
		a.nvidia(l, false)
	}
	p := filepath.Join(l.Logs, "paradise.log")
	if isFile(p) {
		os.Remove(filepath.Join(l.Logs, "paradise-previous.log"))
		os.Rename(p, filepath.Join(l.Logs, "paradise-previous.log"))
	}
	f, _ := os.Create(p)
	a.setLog(f)
	a.line(fmt.Sprintf("Paradise %s, Tequila %s, %s, %s", appVersion, inspect(l.Dir).Build, title(l.Opt.get("engine")), time.Now().Format(time.RFC3339)))
	a.runner.State(func(s *Status) {
		s.Message = "Starting the game"
		if !native {
			s.Phase, s.Message = "running", "The game is running"
		}
	})
	if a.conf().Minimise && a.ui != nil && (!native || nativeState(l.Dir, l.Cache, a.conf().Pack).Made) {
		a.ui.Minimise() // the first Native start shows its progress instead
	}
	started := time.Now()
	markPlaying(a.dir, started, native)
	r, err := a.runner.start(x)
	os.Remove(playingFile(a.dir))
	a.setLog(nil)
	if f != nil {
		f.Close()
	}
	if a.ui != nil && a.conf().Minimise {
		a.ui.Restore()
	}
	if err != nil {
		end(true, sentence(err), "")
		return
	}
	data := l.Data
	if bench != "" {
		data = filepath.Join(bench, "data")
	}
	what, try := explain("play", r, crashTail(data, time.Now()))
	logText := strings.Join(a.tail(4000), "\n")
	if endedWell(logText) {
		what, try = "", ""
	}
	a.edit(func(a *Config) {
		a.Lost = r.Found.Lost || r.Found.Reason != 0 || r.Code >= 0x887A0005 && r.Code <= 0x887A0007
		mode := l.Opt.get("engine")
		if r.Found.NotNative != "" {
			mode = "classic"
		}
		if bench != "" {
			return
		}
		a.Last = &Played{When: ago(started), Took: int(r.Took.Minutes()), Mode: mode, End: what}
		if r.Found.Counted && !r.Native {
			a.Left = r.Found.Left
		}
		if r.Made {
			a.log("Native built render.pack")
		}
		if r.Native && r.Found.NotNative == "" {
			a.Pack = inspect(l.Dir).Build
		}
	})
	if what != "" {
		end(true, what, try)
		go a.report(whyGame, what, try, r.Code, started)
		return
	}
	switch {
	case bench != "" && !r.Cancelled:
		if b := readBench(bench); r.Found.NotNative != "" {
			end(true, "The benchmark did not run, because Tequila could not start Native.", "Reason: "+r.Found.NotNative)
		} else if b.State != "completed" {
			end(true, "The benchmark did not finish.", first(sentenceOf(b.Error), strings.Join(b.Failed, ", ")))
		} else {
			end(false, "The benchmark is done.", fmt.Sprintf("%.1f FPS", b.FPS))
		}
	case r.Found.NotNative != "" && native:
		end(false, "Tequila ran Classic instead of Native.", "Reason: "+r.Found.NotNative)
	case r.Cancelled:
		end(false, "The game was stopped.", "")
	default:
		end(false, "The game was closed.", "")
	}
}

func (c *Config) log(what string) {
	c.History = append([]Event{{ago(time.Now()), what}}, c.History...)
	c.History = c.History[:min(len(c.History), 60)]
}

func (a *App) tail(n int) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string{}, a.lines[max(0, len(a.lines)-n):]...)
}

// nvidia sets the size of the shader memory in the NVIDIA driver, with Tequila's own command. Windows asks for
// permission only when the player pressed the button.
func (a *App) nvidia(l Launch, asked bool) (string, error) {
	x := run{exe: filepath.Join(l.Dir, engineExe), dir: l.Dir, args: []string{"nvprofile"}, env: environ(os.Environ(), map[string]string{"LARP_LOG": "info", "NO_COLOR": "1"})}
	r, err := a.runner.start(x)
	if err != nil {
		return "", err
	}
	switch r.Code {
	case 0, 3:
		a.edit(func(a *Config) {
			a.Profile = inspect(l.Dir).Build
		})
		return "The NVIDIA profile is set.", nil
	case 2:
		if asked && a.ui != nil && a.ui.Elevated(x.exe, "nvprofile", l.Dir) {
			a.edit(func(a *Config) {
				a.Profile = inspect(l.Dir).Build
			})
			return "The NVIDIA profile is set.", nil
		}
		return "", errors.New("Windows has to allow this once. Press Set NVIDIA profile in Engine and choose Yes")
	}
	return "", errors.New("the NVIDIA driver did not take the profile. Update the driver and try again")
}

// tryEngine starts Tequila with its help text only. That proves that Windows lets it run and that it is whole.
func tryEngine(dir string) error {
	r := Runner{Line: func(string) {}, State: func(func(*Status)) {}}
	t := time.AfterFunc(60*time.Second, r.stop)
	defer t.Stop()
	x, err := r.start(run{exe: filepath.Join(dir, engineExe), dir: dir, args: []string{"--help"}, env: environ(os.Environ(), nil)})
	switch {
	case err != nil:
		return err
	case x.Cancelled:
		return errors.New("tequila.exe did not answer within a minute")
	case x.Code != 0:
		what, try := explain("play", x, "")
		return errors.New("tequila.exe does not run here. " + what + " " + try)
	}
	return nil
}

// prepare makes the shaders of the chosen mode without starting the game. What is there already is kept.
func (a *App) prepare(say func(string, int64, int64)) (string, error) {
	l := a.launch()
	native := l.native()
	x := run{exe: filepath.Join(l.Dir, engineExe), dir: l.Dir, args: l.shaderArgs()}
	vars := l.vars(true)
	if native {
		if s := nativeState(l.Dir, l.Cache, a.conf().Pack); s.Room != "" && !s.Made {
			return "", errors.New(s.Room)
		}
		x.making = filepath.Join(l.Logs, "native-progress")
		os.MkdirAll(x.making, 0o755)
		clearMaking(x.making)
		vars[makingEnv] = x.making
	}
	os.MkdirAll(l.Cache, 0o755)
	os.MkdirAll(l.Logs, 0o755)
	x.env = environ(os.Environ(), vars)
	r, err := a.runner.start(x)
	sizeMemo.Lock()
	sizeMemo.at = time.Time{}
	sizeMemo.Unlock()
	if err != nil {
		return "", err
	}
	if r.Cancelled {
		return "Stopped. Finished shaders are kept.", nil
	}
	if what, try := explain("shaders", r, crashTail(l.Data, time.Now())); what != "" {
		return "", errors.New(what + " " + try)
	}
	if native {
		b := inspect(l.Dir).Build
		a.edit(func(c *Config) { c.Pack = b })
		return "Native is ready. The next start skips this.", nil
	}
	p := a.prepStamp()
	full := l.Opt.get("prepare_mode") == "full"
	a.edit(func(c *Config) {
		if c.Prepared = p; full {
			c.Left = 0
		} else if c.Left == 0 {
			c.Left = -1
		}
	})
	if full {
		return "The shaders are ready.", nil
	}
	return "The shaders are translated. The first start still builds them for your graphics card.", nil
}

// ---- ParadiseMP leaves the chosen server for the multiplayer mod ----

func joinWaits(local string, now time.Time) bool {
	st, err := os.Stat(filepath.Join(local, "larp", "mods-data", "sixm", "launch-join.txt"))
	return err == nil && st.Mode().IsRegular() && st.Size() <= 512 && now.Sub(st.ModTime()) < 14*time.Minute
}

// ---- crash reports ----

func playingFile(dir string) string { return filepath.Join(dir, "playing.json") }

func markPlaying(dir string, at time.Time, native bool) {
	b, _ := json.Marshal(Playing{Start: at, Engine: engineExe})
	atomicWrite(playingFile(dir), b)
}

// report saves a zip that explains a crash, without names, addresses and passwords.
func (a *App) report(why, what, try string, code uint32, since time.Time) (string, error) {
	c := &Crash{Why: why, What: what, Try: try, At: time.Now(), Private: privacy{os.Getenv("USERPROFILE"), os.Getenv("USERNAME"), os.Getenv("COMPUTERNAME")}}
	if why == whyGame {
		c.Code, c.Coded, c.Took = code, true, time.Since(since)
		time.Sleep(crashWait)
	}
	add := func(k, v string) { c.Facts = append(c.Facts, [2]string{k, v}) }
	e := inspect(a.conf().Engine)
	h := a.hard()
	add("Windows", h.Windows)
	add("Processor", fmt.Sprintf("%s, %d threads", h.CPU, h.Cores))
	add("Graphics card", fmt.Sprintf("%s, %.1f GB, DXR %d", h.GPU, h.VRAM, h.RT))
	add("Graphics driver", h.Driver)
	add("Memory", fmt.Sprintf("%.0f GB, %.0f GB with the page file", h.RAM, h.Commit))
	add("Video memory class", fmt.Sprintf("%d GB, AVX2: %v, AVX-512: %v, screens: %v", h.tier(), h.AVX2, h.AVX512, h.Screens))
	add("Programs that draw over the game", strings.Join(overlays(), ", "))
	add("Tequila", e.Version+" "+e.Build)
	v, _ := a.verified()
	add("Tequila files", first(v, "not checked"))
	add("Engine mode", a.conf().Opt.get("engine"))
	g := checkGame(a.conf().Game)
	add("Game", fmt.Sprintf("%d bytes, native fit: %s", g.Size, first(a.nativeFit(), "not checked")))
	add("Preset", a.conf().Preset)
	o, _ := json.Marshal(a.conf().Opt)
	add("Options", string(o))
	if a.conf().Engine != "" {
		for i, m := range a.box().list() {
			if i < 60 {
				add(fmt.Sprintf("Mod %d", i+1), fmt.Sprintf("%s %s, on: %v, in %s", m.Name, m.Tag, m.On, m.Where))
			}
		}
	}
	c.Log = tailOf(filepath.Join(a.logs(), "paradise.log"), 3<<20)
	c.Events = windowsEvents(since)
	c.Files = append(c.Files, extra{"settings.txt", tailOf(iniPath(a.data()), 256<<10)}, extra{"crashes.txt", tailOf(filepath.Join(a.data(), titleID, "crashes.log"), 256<<10)},
		extra{"native missing.txt", tailOf(filepath.Join(a.conf().Engine, "native", "render.pack.missing.txt"), 64<<10)})
	p, err := c.write(filepath.Join(a.dir, "Crash reports"))
	if err != nil {
		return "", errors.New("the report could not be saved: " + err.Error())
	}
	return p, nil
}

var crashWait = 4 * time.Second // Windows writes its note a moment after the crash

// ---- languages ----

func engineLang(l string) string {
	switch l {
	case "", "en":
		return ""
	case "pt":
		return "pt-BR"
	case "pp":
		return "pt-PT"
	case "zh":
		return "zh-CN"
	case "zt":
		return "zh-TW"
	case "nl", "ro", "ca", "gl", "uk", "th", "fa": // Tequila has none of these
		return ""
	}
	return l
}
