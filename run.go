package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Status is what the window shows about the work that goes on.
type Status struct {
	Kind    string    `json:"kind"`  // "play", "shaders", "profile", or a job of Paradise, "" when idle
	Phase   string    `json:"phase"` // of a game: "start", "making", "running"
	Message string    `json:"message"`
	Done    int64     `json:"done"`
	Total   int64     `json:"total"`
	Active  bool      `json:"active"`
	Failed  bool      `json:"failed"`
	Hint    string    `json:"hint"`
	Since   time.Time `json:"since"`
	Making  *Making   `json:"making"`
	Bench   bool      `json:"bench"`
	Left    int       `json:"left"` // Classic shaders that are still to be built for the card
}

// Findings are what the lines of a run say about how it ended.
type Findings struct {
	Panic, Cannot, Err, NotNative string
	Fault                         []string
	Reason                        uint32
	Lost                          bool
	Counted                       bool // Classic said how many shaders are still to be built
	Left                          int
}

var leftRE = regexp.MustCompile(`without a host pipeline \((\d+) being made\)`)

var removalRE = regexp.MustCompile(`(?i)dxgi_removal_reason=0x([0-9a-f]{8})`)

func (f *Findings) read(line string) {
	low := strings.ToLower(line)
	if m := leftRE.FindStringSubmatch(line); m != nil {
		f.Left, _ = strconv.Atoi(m[1])
		f.Counted = true
	}
	if m := removalRE.FindStringSubmatch(line); m != nil && f.Reason == 0 {
		if n, _ := strconv.ParseUint(m[1], 16, 32); n >= 0x80000000 {
			f.Reason = uint32(n)
		}
	}
	if i := strings.Index(low, "panicked at "); i >= 0 && f.Panic == "" {
		f.Panic = cut(strings.TrimSpace(line[i:]), 200)
	}
	if len(f.Fault) == 0 && strings.Contains(low, "larp: unhandled exception") || len(f.Fault) > 0 && len(f.Fault) < 4 && strings.HasPrefix(strings.TrimSpace(low), "title said:") {
		f.Fault = append(f.Fault, strings.TrimSpace(line))
	}
	if w, ok := strings.CutPrefix(line, "Error: "); ok && strings.TrimSpace(w) != "" {
		f.Err = cut(strings.TrimSpace(w), 400)
	}
	f.Lost = f.Lost || strings.Contains(line, "host GPU device removed")
	if _, w, ok := strings.Cut(line, "the game cannot start: "); ok {
		f.Cannot = cut(strings.TrimSpace(w), 300)
	}
	if _, w, ok := strings.Cut(line, "native: not used:"); ok {
		f.NotNative = cut(strings.TrimSpace(w), 300)
	}
}

var scanRE = regexp.MustCompile(`^containers .*files scanned: (\d+), unique shaders: (\d+)`)

// progressOf reads "PROGRESS 12/300" and "programs 12 translated of 300".
func progressOf(line string) (done, total int64, ok bool) {
	line = strings.TrimSpace(line)
	var a, b string
	if r, is := strings.CutPrefix(line, "PROGRESS "); is && r != "" {
		a, b, ok = strings.Cut(strings.Fields(r)[0], "/")
	} else if r, is := strings.CutPrefix(line, "programs "); is {
		if a, b, ok = strings.Cut(strings.TrimSpace(r), " translated of "); ok {
			b = strings.Fields(b + " x")[0]
		}
	}
	if !ok {
		return
	}
	done, e1 := strconv.ParseInt(a, 10, 64)
	total, e2 := strconv.ParseInt(b, 10, 64)
	if e1 != nil || e2 != nil || total <= 0 {
		return 0, 0, false
	}
	return min(done, total), total, true
}

// Making is what the Native version says while it builds render.pack and the pipelines. This happens once
// after the first start, a driver update or an update of Tequila, and is no error.
type Making struct {
	Phase   string `json:"phase"`
	Title   string `json:"title"`
	About   string `json:"about"`
	Step    string `json:"stepLine"`
	Count   string `json:"countLine"`
	Doing   string `json:"doingLine"`
	Percent int    `json:"percent"`
	Unsure  bool   `json:"indeterminate"`
	CanPlay bool   `json:"canPlayNow"`
	Label   string `json:"playLabel"`
	Why     string `json:"playAbout"`
}

const makingEnv = "TEQUILA_NATIVE_EMBED_DIR"

func readMaking(dir string) *Making {
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	var m Making
	if dir == "" || err != nil || json.Unmarshal(b, &m) != nil {
		return nil
	}
	return &m
}

func clearMaking(dir string) {
	for _, f := range []string{"state.json", "state.tmp", "action.txt", "action.tmp"} {
		os.Remove(filepath.Join(dir, f))
	}
}

// Runner starts Tequila and follows it. Only one thing runs at a time.
type Runner struct {
	mu        sync.Mutex
	cmd       *exec.Cmd
	game      *gameProc // the Native game, a program of its own
	cancelled bool
	making    string
	Line      func(string)
	State     func(func(*Status))
}

// Result is how a run ended.
type Result struct {
	Code      uint32
	Took      time.Duration
	Found     Findings
	Cancelled bool
	Made      bool // render.pack was made in this run
	Native    bool // the Native game ran
}

type run struct {
	exe, dir string
	args     []string
	env      []string
	native   string // the program of the Native game, to follow it
	log      string // the log of the Native game
	making   string // the folder where the Native version tells its progress
	boost    bool
}

func (r *Runner) start(x run) (Result, error) {
	var res Result
	t0 := time.Now()
	cmd := exec.Command(x.exe, x.args...)
	cmd.Dir, cmd.Env = x.dir, x.env
	hide(cmd, x.boost)
	out, w, err := os.Pipe()
	if err != nil {
		return res, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	pack := filepath.Join(filepath.Dir(x.native), "render.pack")
	hadPack := stampOf(pack)
	r.mu.Lock()
	r.cancelled, r.game = false, nil
	if err := cmd.Start(); err != nil {
		r.mu.Unlock()
		out.Close()
		w.Close()
		return res, explainStart(err)
	}
	r.cmd, r.making = cmd, x.making
	r.mu.Unlock()
	w.Close()

	var mu sync.Mutex
	fell := false // Tequila took Classic. Only one goroutine at a time reads lines before the game runs
	line := func(s string) {
		s = strings.TrimRight(paintRE.ReplaceAllString(strings.ToValidUTF8(s, "?"), ""), "\r\n")
		mu.Lock()
		res.Found.read(s)
		no, left := res.Found.NotNative, res.Found.Left
		mu.Unlock()
		r.Line(s)
		if leftRE.MatchString(s) {
			r.State(func(st *Status) { st.Left = left })
		}
		if no != "" && x.native != "" && !fell {
			fell = true
			r.State(func(st *Status) { st.Phase, st.Message = "running", "The game is running in Classic" })
		}
		if done, total, ok := progressOf(s); ok {
			r.State(func(st *Status) { st.Done, st.Total = done, total })
		} else if m := scanRE.FindStringSubmatch(s); m != nil {
			r.State(func(st *Status) {
				st.Message = "Looking for shaders in the game: " + m[1] + " files read, " + m[2] + " found"
			})
		}
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		b := bufio.NewReaderSize(out, 64<<10)
		for {
			s, err := b.ReadString('\n')
			if s != "" {
				line(cut(s, 4000))
			}
			if err != nil {
				return
			}
		}
	}()
	ended := make(chan uint32, 1)
	go func() {
		cmd.Wait()
		ended <- uint32(cmd.ProcessState.ExitCode())
	}()

	tail := &tailer{path: x.log, line: line}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	starter, last, quiet := true, uint32(0), 0
	defer clearMaking(x.making)
	for {
		if x.making != "" {
			m := readMaking(x.making)
			r.State(func(st *Status) {
				st.Making = m
				switch {
				case m != nil && st.Phase != "making":
					st.Phase, st.Message = "making", "Building the shaders for Native"
				case m == nil && st.Phase == "making":
					st.Phase, st.Message = "start", "Starting the game"
				}
			})
		}
		if x.native != "" {
			r.mu.Lock()
			g := r.game
			r.mu.Unlock()
			if g == nil {
				if g = findGame(x.native); g != nil {
					res.Native = true
					quiet = 0
					r.mu.Lock()
					r.game = g
					stop := r.cancelled
					r.mu.Unlock()
					if stop {
						g.kill()
					}
					r.State(func(st *Status) { st.Phase, st.Message, st.Done, st.Total = "running", "The game is running", 0, 0 })
				}
			} else if code, over := g.ended(); over {
				last = code
				g.close()
				r.mu.Lock()
				r.game = nil
				r.mu.Unlock()
				g = nil
			}
			tail.read()
			if !starter && g == nil {
				if quiet++; quiet > 3 { // it may start itself again
					tail.read()
					break
				}
			}
		} else if !starter {
			break
		}
		select {
		case code := <-ended:
			starter, last = false, code
			ended = nil
		case <-tick.C:
		}
	}
	select { // a program that lives on may hold the pipe
	case <-read:
	case <-time.After(2 * time.Second):
	}
	out.Close()
	r.mu.Lock()
	r.cmd = nil
	res.Cancelled = r.cancelled
	r.mu.Unlock()
	mu.Lock()
	defer mu.Unlock()
	res.Code, res.Took, res.Made = last, time.Since(t0), x.native != "" && isFile(pack) && stampOf(pack) != hadPack
	return res, nil
}

// act answers the preparation: "play" starts the game before all of it is done, "quit" ends it in order.
func (r *Runner) act(what string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.making == "" || r.cmd == nil {
		return errors.New("nothing is being prepared")
	}
	if what == "quit" {
		r.cancelled = true
	}
	return atomicWrite(filepath.Join(r.making, "action.txt"), []byte(what))
}

// stop ends what Paradise started, and nothing else.
func (r *Runner) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancelled = true
	if r.game != nil {
		r.game.kill()
	}
	if r.cmd != nil && r.cmd.Process != nil {
		killTree(r.cmd.Process.Pid)
	}
}

// explainStart says why Windows did not start a program.
func explainStart(err error) error {
	s := strings.ToLower(err.Error())
	switch {
	case strings.Contains(s, "virus"), strings.Contains(s, "unwanted software"):
		return errors.New("Windows Security blocked tequila.exe. Allow it under Protection history, then try again")
	case strings.Contains(s, "access is denied"):
		return errors.New("Windows did not allow tequila.exe to start. Check Windows Security, or move Tequila to another folder")
	}
	return fmt.Errorf("tequila.exe could not be started: %w", err)
}

// tailer reads the lines another program adds to its log.
type tailer struct {
	path string
	line func(string)
	at   int64
	rest string
}

func (t *tailer) read() {
	if t.path == "" {
		return
	}
	f, err := os.Open(t.path)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return
	}
	if st.Size() < t.at {
		t.at, t.rest = 0, ""
	}
	if st.Size() == t.at {
		return
	}
	b, _ := io.ReadAll(io.NewSectionReader(f, t.at, min(st.Size()-t.at, 4<<20)))
	t.at += int64(len(b))
	l := strings.Split(t.rest+string(b), "\n")
	t.rest = l[len(l)-1]
	for _, s := range l[:len(l)-1] {
		t.line(s)
	}
}

// ---- what went wrong, in plain words. The rules are Tequila's own. ----

const (
	tryLog   = "Press Save crash report in Engine, Diagnostics."
	pageFile = "Let Windows manage the page file, keep 20 GB free on the Windows drive, and close other programs."
)

// explain returns what happened and what to do. Nothing means that it ended well.
func explain(kind string, r Result, crashes string) (string, string) {
	f := r.Found
	if r.Cancelled {
		return "", ""
	}
	low := strings.ToLower(crashes + "\n" + strings.Join(f.Fault, "\n"))
	has := func(s ...string) bool {
		for _, x := range s {
			if strings.Contains(low, x) {
				return true
			}
		}
		return false
	}
	name := map[string]string{"play": "The game", "shaders": "Shader preparation"}[kind]
	switch {
	case f.Reason != 0, r.Code >= 0x887A0005 && r.Code <= 0x887A0007:
		n := f.Reason
		if n == 0 {
			n = r.Code
		}
		return fmt.Sprintf("The graphics driver stopped answering (0x%08X).", n), "Install the newest graphics driver, choose a lower preset, turn frame generation off, and remove any overclock."
	case f.Lost:
		return "The graphics card stopped answering.", "Install the newest graphics driver, choose a lower preset, and remove any overclock."
	case f.Cannot != "":
		return "The Native version cannot start: " + f.Cannot, "Choose Classic in Engine, or fix what it names."
	case f.Panic != "":
		return "Tequila stopped on an internal error: " + f.Panic, tryLog
	case r.Code == 0:
		return "", ""
	case r.Code == 78:
		return "Your graphics card has no hardware ray tracing (DXR), and the game needs it.", "It needs at least an RTX 20, RX 6000 or Intel Arc card."
	case strings.Contains(strings.ToLower(f.Err), "0x887e0003"):
		return "Direct3D could not start, because Microsoft's D3D12Core.dll is missing or wrong.", "Press Install in Engine, Runtime files."
	case has("os error 1455", "paging file is too small", "llvm error: out of memory"):
		return "Windows ran out of memory.", pageFile
	case f.Err != "" && r.Code == 1:
		return name + " stopped: " + f.Err, tryLog
	}
	hang := "Press Play again. Finished shaders are kept. If it comes back, turn frame generation and the Steam overlay off, and send the crash report."
	switch r.Code {
	case 0xC0000005:
		switch {
		case kind == "shaders":
			return "Shader preparation crashed.", "Start it again. Finished shaders are kept, so it goes on where it stopped."
		case has("+0x2215c35", "+0x23cf683"):
			return "The game did not answer for 30 seconds, so it ended itself.", hang
		case has("amdxc64.dll"):
			return "The AMD driver crashed while it made a shader.", "Update the Radeon driver and try the Series S profile."
		case has("nvgpucomp64.dll"):
			return "The NVIDIA driver crashed while it made a shader.", "Update the NVIDIA driver, or go back to the one before."
		case has("nvwgf2umx.dll", "sl.interposer", "mfgunlocker"):
			return "The crash happened in the NVIDIA driver or in frame generation.", "Turn frame generation off and update the NVIDIA driver."
		case has("larp-image-"):
			return "The game itself crashed.", pageFile + " If it goes on, check your game files."
		}
		return "The game crashed (0xC0000005).", pageFile + " Turn mods off to see if one causes it."
	case 0x80000003:
		switch {
		case has("+0x3e42541"):
			return `A game file is missing: data\ttdb\graphics\ttdb_graphics.ttpf.`, "Your game folder is not complete."
		case has("+0x2237178", "+0x2237320"):
			return "The game file appdata0.rpf is missing or damaged.", gameExe + " has to be in the same folder as your .rpf files."
		case has("+0x2219650"):
			return "The game could not get a block of memory it needed.", "Choose a lower texture quality or resolution. " + pageFile
		case has("+0x1ce6e13", "+0x29defb1"):
			return "A game file (.rpf) is damaged or not complete.", "Copy your game files again."
		case has("+0x56abfa5"):
			return "No video memory was left for ray tracing.", "Close other programs, or lower Texture quality or the resolution."
		case has("+0x2215c35", "+0x23cf683"):
			return "The game did not answer for 30 seconds, so it ended itself.", hang
		}
		return "The game stopped itself (0x80000003).", "Your game files may be damaged. " + tryLog
	case 0xC0000409:
		return "Tequila stopped itself (0xC0000409).", tryLog
	case 0xE06D7363:
		switch {
		case has("sl.", "mfgunlocker", "nvngx"):
			return "The crash came from DLSS or frame generation.", "Turn frame generation off and update the NVIDIA driver."
		case has("8007000e", "bad_alloc", "out of memory"):
			return "Windows ran out of memory.", pageFile
		case has("887e0003", "d3d12 xdxr error"):
			return "Direct3D could not start.", "Press Install in Engine, Runtime files. Close overlays such as RivaTuner."
		}
		return "The game or a graphics part stopped on an error (0xE06D7363).", "Update the graphics driver and try again without frame generation."
	case 0xC0000135, 0xC0000142, 0xC000007B:
		return "A file Tequila needs is missing or damaged.", "Press Install in Engine, Runtime files, then Verify files."
	case 1:
		return name + " stopped with an error (1).", "Press Install in Engine, Runtime files. If it goes on, allow the Tequila folder in Windows Security."
	}
	return fmt.Sprintf("%s ended with code 0x%08X.", name, r.Code), tryLog
}

// crashTail is what Tequila wrote about a crash in the last two minutes.
func crashTail(data string, now time.Time) string {
	p := filepath.Join(data, titleID, "crashes.log")
	st, err := os.Stat(p)
	if err != nil || now.Sub(st.ModTime()) > 2*time.Minute {
		return ""
	}
	l := strings.Split(strings.TrimSpace(tailOf(p, 64<<10)), "\n")
	return strings.Join(l[max(0, len(l)-24):], "\n")
}

// ---- the files Native makes ----

var madeFiles = []string{"render.pack", "render.pack.from", "render.pack.missing.txt", "render.pipelines", "render.pipelines.from", "tequila.exe", "prepared.txt"}

// NativeState is what is known about the made files.
type NativeState struct {
	Made   bool   `json:"made"`  // and it fits this Tequila
	Stale  bool   `json:"stale"` // it is from another version of Tequila and is made again once
	Size   int64  `json:"size"`
	Free   int64  `json:"free"`
	Needed int64  `json:"needed"`
	Room   string `json:"room"` // why there is not enough room, or ""
	When   string `json:"when"`
}

// nativeState looks at them. pack is the build the last good start was made with, "" when that is not known.
func nativeState(dir, cache, pack string) (s NativeState) {
	n := filepath.Join(dir, "native")
	for _, f := range madeFiles {
		if st, err := os.Stat(filepath.Join(n, f)); err == nil {
			s.Size += st.Size()
			if f == "render.pack" {
				s.When = ago(st.ModTime())
				if pack != "" {
					s.Made = pack == inspect(dir).Build
				} else {
					dll, err := os.Stat(filepath.Join(n, "tequila_native.dll"))
					s.Made = err != nil || !st.ModTime().Before(dll.ModTime())
				}
				s.Stale = !s.Made
			}
		}
	}
	pipes := dirSize(filepath.Join(cache, "pipelines", "pc"))
	s.Size += pipes
	const g = int64(1) << 30
	s.Needed = 4*g + g/2
	if !s.Made && !s.Stale {
		s.Needed = 7 * g
	}
	cacheNeed := int64(0)
	if pipes == 0 {
		cacheNeed = 7 * g
	}
	s.Free = freeSpace(dir)
	cf := freeSpace(cache)
	if strings.EqualFold(filepath.VolumeName(dir), filepath.VolumeName(cache)) {
		if cacheNeed > 0 {
			s.Needed += 3 * g
		}
		cacheNeed = 0
	}
	if s.Free >= 0 && s.Free < s.Needed {
		s.Room = "Native needs " + gb(s.Needed) + " free on the drive of Tequila, and there are " + gb(s.Free) + "."
	} else if cf >= 0 && cf < cacheNeed {
		s.Room = "Native needs " + gb(cacheNeed) + " free on the drive of the shader cache, and there are " + gb(cf) + "."
	}
	return
}

// cleanNative deletes only what Native made. It makes these files again at its next start.
func cleanNative(dir, cache string) (int64, error) {
	n := filepath.Join(dir, "native")
	var freed int64
	for _, f := range madeFiles {
		p := filepath.Join(n, f)
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(p); err != nil {
			return freed, errors.New(f + " is in use. Close the game first")
		}
		freed += st.Size()
	}
	for _, d := range []string{filepath.Join(n, "making"), filepath.Join(cache, "pipelines", "pc")} {
		k := dirSize(d)
		if err := os.RemoveAll(d); err != nil {
			return freed, err
		}
		freed += k
	}
	return freed, nil
}

// putLogsAway keeps the last log of the Native game as "previous".
func putLogsAway(log string) {
	stem := strings.TrimSuffix(log, ".log")
	if isFile(log) {
		os.Remove(stem + "-previous.log")
		os.Rename(log, stem+"-previous.log")
	}
	m, _ := filepath.Glob(stem + "-again*.log")
	for _, p := range m {
		os.Remove(p)
	}
}
