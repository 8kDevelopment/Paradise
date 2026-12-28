package main

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Crash reports: one zip that a player can send, with what is needed to find the fault and nothing private.

const (
	keepReports = 20
	whyGame     = "The game crashed"
	whyApp      = "Paradise crashed"
	whyPC       = "The PC stopped while the game was running"
	whyAsked    = "Saved by the player"
)

// Crash is what is known about one fault.
type Crash struct {
	Why     string
	Code    uint32
	Coded   bool // Code is the game's own
	Took    time.Duration
	At      time.Time
	Log     string // the game's log, as it was at that moment
	Panic   string // what Paradise itself said when it crashed
	Events  []event
	Facts   [][2]string
	Mods    []string // names of the mods that were on, without .dll
	Files   []extra
	Private privacy
}

// extra is a file that goes into the zip.
type extra struct{ name, text string }

type event struct {
	Source string
	ID     int
	At     time.Time
	Data   []string
}

func (e event) String() string {
	return fmt.Sprintf("%s  %s %d  %s", e.At.Local().Format("2006-01-02 15:04:05"), e.Source, e.ID, strings.Join(e.Data, " | "))
}

// ---- privacy ----

type privacy struct{ home, user, pc string }

var (
	sidRE    = regexp.MustCompile(`S-1-5-21-[0-9-]+`)
	mailRE   = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	signRE   = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/\s:@]+:[^/\s@]+@`)
	inviteRE = regexp.MustCompile(`\bsixm(-[A-Za-z0-9]{4}){3}\b`)
	addrRE   = regexp.MustCompile(`\b(\d{1,3})\.\d{1,3}\.\d{1,3}\.\d{1,3}(:\d{2,5})\b`) // with a port, so versions stay readable
	ipRE     = regexp.MustCompile(`(?i)\b((?:ip|addr|address|peer|host|server|remote|endpoint)\s*[=:]\s*"?)\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}`)
	addr6RE  = regexp.MustCompile(`\[[0-9A-Fa-f:]{3,45}(%\w+)?\](:\d{2,5})`)
	secretRE = regexp.MustCompile(`(?i)\b(password|passwd|token|secret|api_?key|licen[cs]e_?key)(\s*[=:]\s*)("[^"]*"|\S+)`)
	paintRE  = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
	homeRE   = regexp.MustCompile(`(?i)([\\/]+users[\\/]+)[^\\/"<>|:*?\r\n]+`)
)

func (p privacy) clean(s string) string {
	s = paintRE.ReplaceAllString(strings.ToValidUTF8(s, "?"), "")
	hide := func(what, with string) {
		if what != "" {
			s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(what)).ReplaceAllLiteralString(s, with)
		}
	}
	hide(p.home, `C:\Users\PLAYER`) // first, because a name can have characters the pattern below stops at
	hide(strings.ReplaceAll(p.home, `\`, `\\`), `C:\\Users\\PLAYER`)
	hide(strings.ReplaceAll(p.home, `\`, `/`), `C:/Users/PLAYER`)
	s = homeRE.ReplaceAllString(s, "${1}PLAYER")
	for _, n := range [][2]string{{p.user, "PLAYER"}, {p.pc, "PC"}} {
		if len([]rune(n[0])) >= 4 { // a short name would also hit ordinary words
			s = regexp.MustCompile(`(?i)(^|[^\pL\pN])`+regexp.QuoteMeta(n[0])+`($|[^\pL\pN])`).ReplaceAllString(s, "${1}"+n[1]+"${2}")
		}
	}
	s = sidRE.ReplaceAllString(s, "S-1-5-21-X")
	s = signRE.ReplaceAllString(s, "${1}X@")
	s = secretRE.ReplaceAllString(s, "${1}${2}X")
	s = mailRE.ReplaceAllString(s, "MAIL")
	s = inviteRE.ReplaceAllString(s, "sixm-INVITE")
	s = addrRE.ReplaceAllStringFunc(s, func(m string) string {
		if strings.HasPrefix(m, "127.") || strings.HasPrefix(m, "0.0.0.0") {
			return m
		}
		return "IP" + m[strings.LastIndexByte(m, ':'):]
	})
	s = ipRE.ReplaceAllString(s, "${1}IP")
	return addr6RE.ReplaceAllString(s, "[IP]${2}")
}

// ---- finding the cause ----

var (
	faultRE = regexp.MustCompile(`(?i)larp: unhandled exception (0x[0-9a-f]{8}) at ([^\s(]+)`)
	frameRE = regexp.MustCompile(`(?m)^\s*#\d+\s+([^\s+]+)\+0x[0-9a-fA-F]+`)
	panicRE = regexp.MustCompile(`(?i)(larp: panic on thread|panicked at )`)
)

// endedWell is true when the player closed the game in the ordinary way.
func endedWell(log string) bool {
	i := strings.LastIndex(log, "title: suspending (window closed)")
	return i >= 0 && !faultRE.MatchString(log[i:]) && !panicRE.MatchString(log[i:])
}

// crashed tells a crash from a game that was closed.
func crashed(code uint32, log string) bool {
	log = paintRE.ReplaceAllString(log, "")
	if endedWell(log) {
		return false
	}
	return code != 0 || faultRE.MatchString(log)
}

// faultPart is the last fault the engine described, with the lines that belong to it.
func faultPart(log string) string {
	at := -1
	for _, re := range []*regexp.Regexp{faultRE, panicRE} {
		if m := re.FindAllStringIndex(log, -1); m != nil {
			at = max(at, m[len(m)-1][0])
		}
	}
	for _, s := range []string{"host gpu failure", "windows commit limit reached", "LLVM ERROR"} {
		at = max(at, strings.LastIndex(strings.ToLower(log), strings.ToLower(s)))
	}
	if at < 0 {
		return ""
	}
	at = strings.LastIndexByte(log[:at], '\n') + 1
	l := strings.SplitN(log[at:], "\n", 91)
	return strings.Join(l[:min(len(l), 90)], "\n")
}

var codeNames = map[uint32]string{
	0xC0000005: "access violation: a program part used memory it may not", 0xC00000FD: "stack overflow", 0xC0000374: "damaged memory (heap corruption)",
	0xC0000409: "a safety check stopped the program", 0xC000001D: "the processor does not know an instruction", 0xC0000142: "a .dll could not start",
	0xC0000135: "a .dll is missing", 0xC000007B: "a .dll is damaged or of the wrong kind", 0xC0000017: "not enough memory", 0xC000012D: "the page file is full",
	0x80000003: "the game stopped itself (failed check)", 0xE06D7363: "unhandled C++ error", 0xC000013A: "closed with Ctrl+C", 0xC0000006: "a file could not be read from the drive",
	101: "internal error of the engine", 1: "ended with an error, or closed by force (Task Manager)",
}

var cardParts = []string{"nvwgf2umx", "nvoglv", "nvlddmkm", "nvrtum", "nvgpucomp", "amdxc64", "amdkmdag", "amdxx64", "atidxx64", "igd12um", "igdkmd", "igc64", "igxelp", "d3d12core"}
var genParts = []string{"sl.", "nvngx", "mfgunlocker", "rtxmfg", "rtx40mfg", "amd_fidelityfx", "libxess", "libxell", "igxess"}

func starts(name string, list []string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(list, func(p string) bool { return strings.HasPrefix(name, strings.ToLower(p)) })
}

// modOf returns the mod a loaded .dll belongs to. The engine loads a copy such as name-1234-0.dll.
func modOf(dll string, mods []string) string {
	n := strings.ToLower(strings.TrimSuffix(strings.ToLower(filepath.Base(strings.ReplaceAll(dll, `\`, "/"))), ".dll"))
	best := ""
	for _, m := range mods {
		if l := strings.ToLower(m); (n == l || strings.HasPrefix(n, l+"-")) && len(m) > len(best) {
			best = m
		}
	}
	return best
}

func module(at string) string {
	at = at[strings.LastIndexAny(at, `\/`)+1:]
	n, _, _ := strings.Cut(at, "+")
	return n
}

// changeRE is the line for a choice the player made in the F10 menu that the game was given at once.
var changeRE = regexp.MustCompile(`(?m)^settings\s+given at once to the title's settings manager \([^)\n]*\): ([a-z0-9_]+)=(\S+)`)

var changeNames = map[string]string{
	"shadow_particle_shadows": "Particle shadows", "shadow_long_shadows": "Long shadows", "rt_dynamic_shadows": "Ray-traced moving shadows",
	"global_illumination_quality": "Global illumination", "rt_local_shadows": "Ray-traced local shadows",
}

// changed names the setting that was switched right before the crash: at most two lines of the log lie between.
func changed(log string) string {
	at := strings.Index(log, "larp: first-chance exception")
	if m := faultRE.FindStringIndex(log); m != nil && (at < 0 || m[0] < at) {
		at = m[0]
	}
	if at < 0 {
		return ""
	}
	all := changeRE.FindAllStringSubmatchIndex(log[:at], -1)
	if all == nil {
		return ""
	}
	m := all[len(all)-1]
	if strings.Count(log[m[1]:at], "\n") > 3 {
		return ""
	}
	key, to := log[m[2]:m[3]], strings.TrimRight(log[m[4]:m[5]], ",")
	if n := changeNames[key]; n != "" {
		key = n
	}
	return strings.ReplaceAll(key, "_", " ") + " (set to " + to + ")"
}

// cause says in plain words what most likely happened, and what the player can try.
func (c *Crash) cause() (string, string) {
	log := paintRE.ReplaceAllString(c.Log, "")
	part, low := faultPart(log), strings.ToLower(log)
	code, where, frames := c.Code, "", []string{}
	if m := faultRE.FindStringSubmatch(part); m != nil {
		fmt.Sscanf(m[1], "0x%x", &code)
		where = module(m[2])
		for _, f := range frameRE.FindAllStringSubmatch(part, 40) {
			frames = append(frames, f[1])
		}
	}
	card, memory, blue, drive := false, false, false, false
	for _, e := range c.Events {
		s := strings.ToLower(e.Source)
		card = card || s == "display" || s == "nvlddmkm" || strings.HasPrefix(s, "amdkm") || strings.HasPrefix(s, "igfx")
		memory = memory || strings.Contains(s, "resource-exhaustion")
		blue = blue || strings.Contains(s, "systemerrorreporting") || strings.Contains(s, "kernel-power") && e.ID == 41
		drive = drive || (s == "disk" || s == "ntfs" || s == "stornvme" || s == "storahci")
		if where == "" && s == "application error" && len(e.Data) > 3 && !strings.EqualFold(e.Data[3], "unknown") {
			where = e.Data[3]
		}
	}
	mod := modOf(where, c.Mods)
	for i := 0; mod == "" && i < min(len(frames), 12); i++ {
		mod = modOf(frames[i], c.Mods)
	}
	const save = "Send this report if it happens again."
	switch {
	case c.Why == whyApp:
		return "Paradise itself crashed.", "Open Paradise again and send this report."
	case c.Why == whyAsked && part == "":
		return "No crash was found in the last game log.", "Write what you saw when you send this report, and add a screenshot."
	case badGameLog(log):
		return "The engine could not read the game file. It is damaged or not complete.", "Check the game file in Settings, Files."
	case strings.Contains(low, "windows commit limit reached"), strings.Contains(low, "llvm error: out of memory"), code == 0xC000012D, code == 0xC0000017, memory:
		return "The PC ran out of memory.", "Close other programs, let Windows manage the page file, and keep 20 GB free on the system drive."
	case mod == "" && changed(log) != "":
		return "The game crashed right after this was changed in the F10 menu: " + changed(log) + ".", "Start the game again and leave that setting alone while you play. On Intel Arc, get the newest engine in System, Versions."
	case mod != "":
		return "The crash happened in or near a mod: " + mod + ".", "Update that mod, or turn it off and try again."
	case blue && c.Why == whyPC:
		return "Windows stopped or restarted, so the game had no chance to say why.", "Update the graphics driver and check the PC for heat. An overclock can cause this too."
	case barOff(log) && gpuLost(part):
		return "The graphics driver stopped, and Resizable BAR looks switched off. Intel Arc cards need it.", "Switch on Above 4G Decoding and Resizable BAR in the BIOS of the PC."
	case strings.Contains(low, "host gpu failure"), gpuLost(part), code >= 0x887A0005 && code <= 0x887A0007, card:
		return "The graphics driver stopped or restarted.", "Install the newest graphics driver, choose a lower preset, and turn off an overclock."
	case starts(where, genParts):
		return "The crash happened in frame generation (" + where + ").", "Choose another frame generation type, or turn it off."
	case starts(where, cardParts):
		return "The crash happened in the graphics driver (" + where + ").", "Install the newest graphics driver, then press Build shaders once."
	case strings.EqualFold(where, "RTSSHooks64.dll"), strings.Contains(strings.ToLower(part), "rtsshooks64"):
		return "RivaTuner (RTSS) was part of the crash.", "Close RivaTuner and MSI Afterburner, then try again."
	case code == 0xC0000006, drive:
		return "Windows could not read a file from a drive.", "Check the drive with the game for errors."
	case panicRE.MatchString(part):
		return "The engine stopped on an internal error.", save
	case code == 0xC0000135, code == 0xC0000142, code == 0xC000007B:
		return "A file the engine needs is missing or damaged.", "Press Check at Runtime files in System, Tools."
	case code == 1 && part == "":
		return "The game was closed by force, or it stopped with an error.", "If it was frozen, write that when you send this report."
	case where != "":
		return "The crash happened in " + where + ". The reason is not clear yet.", save
	}
	return "The reason is not clear yet.", save
}

// ---- the zip ----

func (c *Crash) text() string {
	var b strings.Builder
	why, try := c.cause()
	head := func(s string) { fmt.Fprintf(&b, "\n%s\n%s\n", s, strings.Repeat("-", len(s))) }
	fmt.Fprintf(&b, "PARADISE CRASH REPORT\n\n%s\nMost likely: %s\nTry this:    %s\n\nSend the whole zip. Your name, PC name, IP addresses and passwords were taken out.\n", c.Why, why, try)
	head("WHAT HAPPENED")
	fmt.Fprintf(&b, "Time:      %s\nParadise:  %s\n", c.At.Format("2006-01-02 15:04:05 -07:00"), appVersion)
	if c.Coded {
		n := codeNames[c.Code]
		if n == "" {
			n = "no known meaning"
		}
		fmt.Fprintf(&b, "Exit code: 0x%08X (%d), %s\n", c.Code, int32(c.Code), n)
	}
	if c.Took > 0 {
		fmt.Fprintf(&b, "Played:    %s\n", c.Took.Round(time.Second))
	}
	if len(c.Facts) > 0 {
		head("PC AND SETTINGS")
		for _, f := range c.Facts {
			fmt.Fprintf(&b, "%-18s %s\n", f[0]+":", f[1])
		}
	}
	log := paintRE.ReplaceAllString(c.Log, "")
	if c.Panic != "" {
		head("WHAT PARADISE SAID")
		b.WriteString(c.Panic + "\n")
	}
	if p := faultPart(log); p != "" {
		head("THE CRASH IN THE GAME LOG")
		b.WriteString(strings.TrimSpace(p) + "\n")
	}
	if len(c.Events) > 0 {
		head("WHAT WINDOWS WROTE DOWN")
		for _, e := range c.Events {
			b.WriteString(e.String() + "\n")
		}
	}
	if l := errorLines(log, 40); len(l) > 0 {
		head("ERRORS IN THE GAME LOG")
		b.WriteString(strings.Join(l, "\n") + "\n")
	}
	if log != "" {
		l := strings.Split(strings.TrimSpace(log), "\n")
		head("LAST LINES OF THE GAME LOG")
		for _, s := range l[max(0, len(l)-40):] {
			b.WriteString(cut(s, 400) + "\n")
		}
	}
	return b.String()
}

func cut(s string, n int) string {
	s = strings.TrimRight(s, "\r")
	if len(s) > n {
		s = strings.ToValidUTF8(s[:n], "") + "…"
	}
	return s
}

var (
	errorRE = regexp.MustCompile(`(?i)\bERROR\b|\bfatal\b|out of memory|E_OUTOFMEMORY|0x887A000[567]|device (lost|removed|hung)`)
	stampRE = regexp.MustCompile(`^\d{4}-\d\d-\d\dT[\d:.]+Z\s*`)
	digitRE = regexp.MustCompile(`\d+`)
)

// errorLines returns the newest errors, each kind once with how often it came.
func errorLines(log string, n int) []string {
	type kind struct {
		line        string
		count, last int
	}
	kinds := map[string]*kind{}
	for i, s := range strings.Split(log, "\n") {
		if !errorRE.MatchString(s) {
			continue
		}
		k := digitRE.ReplaceAllString(cut(stampRE.ReplaceAllString(s, ""), 160), "#")
		if kinds[k] == nil {
			kinds[k] = &kind{}
		}
		kinds[k].line, kinds[k].last = s, i
		kinds[k].count++
	}
	all := make([]*kind, 0, len(kinds))
	for _, k := range kinds {
		all = append(all, k)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].last < all[j].last })
	out := []string{}
	for _, k := range all[max(0, len(all)-n):] {
		s := cut(k.line, 400)
		if k.count > 1 {
			s = fmt.Sprintf("(%d times) %s", k.count, s)
		}
		out = append(out, s)
	}
	return out
}

func (c *Crash) write(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	kind := "crash"
	if c.Why == whyAsked {
		kind = "report"
	}
	base := filepath.Join(dir, "Paradise-"+kind+"-"+c.At.Format("2006-01-02_150405"))
	name := base + ".zip"
	for i := 2; isFile(name); i++ {
		name = fmt.Sprintf("%s-%d.zip", base, i)
	}
	f, err := os.Create(name + ".tmp")
	if err != nil {
		return "", err
	}
	z := zip.NewWriter(f)
	files := append([]extra{{"report.txt", c.text()}, {"game log.txt", c.Log}}, c.Files...)
	for _, x := range files {
		if x.text == "" {
			continue
		}
		w, e := z.CreateHeader(&zip.FileHeader{Name: x.name, Method: zip.Deflate, Modified: c.At})
		if e == nil {
			s := strings.ReplaceAll(c.Private.clean(x.text), "\r\n", "\n")
			_, e = w.Write([]byte(strings.ReplaceAll(s, "\n", "\r\n")))
		}
		err = errors.Join(err, e)
	}
	if err = errors.Join(err, z.Close(), f.Close()); err != nil {
		os.Remove(name + ".tmp")
		return "", err
	}
	if err := os.Rename(name+".tmp", name); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "Paradise-*.zip"))
	at := func(p string) int64 {
		if st, err := os.Stat(p); err == nil {
			return st.ModTime().UnixNano()
		}
		return 0
	}
	sort.Slice(old, func(i, j int) bool { return at(old[i]) > at(old[j]) })
	for _, p := range old[min(len(old), keepReports):] {
		os.Remove(p)
	}
	return name, nil
}

// ---- Windows' own notes ----

var wantedSources = []string{"display", "nvlddmkm", "amdkm", "igfx", "microsoft-windows-whea-logger", "microsoft-windows-wer-systemerrorreporting",
	"microsoft-windows-resource-exhaustion-detector", "disk", "ntfs", "stornvme", "storahci", "application error", "application hang"}

// parseEvents reads what wevtutil prints, and keeps what can explain a crash of these programs.
func parseEvents(b []byte, programs ...string) []event {
	var all struct {
		Event []struct {
			System struct {
				Provider struct {
					Name string `xml:"Name,attr"`
				}
				EventID     int
				TimeCreated struct {
					SystemTime string `xml:"SystemTime,attr"`
				}
			}
			EventData struct{ Data []string }
		}
	}
	d := xml.NewDecoder(strings.NewReader("<r>" + strings.ToValidUTF8(string(b), "?") + "</r>"))
	d.Strict = false
	if d.Decode(&all) != nil && len(all.Event) == 0 {
		return nil
	}
	out := []event{}
	for _, x := range all.Event {
		e := event{Source: x.System.Provider.Name, ID: x.System.EventID}
		e.At, _ = time.Parse(time.RFC3339Nano, x.System.TimeCreated.SystemTime)
		s := strings.ToLower(e.Source)
		if !starts(s, wantedSources) && !(strings.HasSuffix(s, "kernel-power") && e.ID == 41) {
			continue
		}
		if strings.Contains(s, "resource-exhaustion") {
			e.Data = []string{"Windows was low on memory"} // its list names every open program
		} else {
			for _, v := range x.EventData.Data {
				if v = cut(oneLine(v), 200); v != "" && len(e.Data) < 12 {
					e.Data = append(e.Data, v)
				}
			}
		}
		if strings.HasPrefix(s, "application ") && !slices.ContainsFunc(programs, func(p string) bool {
			return p != "" && len(e.Data) > 0 && strings.EqualFold(e.Data[0], p)
		}) {
			continue
		}
		if len(out) < 40 {
			out = append(out, e)
		}
	}
	return out
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// tailOf reads the end of a text file.
func tailOf(p string, n int64) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	from := max(0, st.Size()-n)
	b := make([]byte, min(st.Size(), n))
	k, _ := f.ReadAt(b, from)
	s := string(b[:k])
	if from > 0 {
		_, s, _ = strings.Cut(s, "\n")
	}
	return s
}

// Playing is on disk while the game runs. If Paradise finds it at its next start, something went down.
type Playing struct {
	Pid    int
	Start  time.Time
	Engine string
}

func readPlaying(p string) *Playing {
	b, err := os.ReadFile(p)
	var v Playing
	if err != nil || json.Unmarshal(b, &v) != nil || v.Start.IsZero() {
		return nil
	}
	return &v
}
