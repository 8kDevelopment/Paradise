package main

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Options holds the switches on the Options tab.
type Options struct {
	SkipIntro, Mods, RainFix, WeatherFix, Async, RoadFix, VSync, StreamMem, Unlock, Pad, SlowLoad bool
	Res                                                                                           int
	Plain                                                                                         bool   // the last game ran without Paradise's light settings
	Real                                                                                          bool   `json:",omitempty"` // the most frames the game itself makes
	Full                                                                                          bool   `json:",omitempty"` // Intel Arc: every small job of the card may overlap
	Scale                                                                                         string `json:",omitempty"` // how large the picture inside is, "" for the profile's
	WasReal                                                                                       bool   `json:",omitempty"` // the last game ran with it
	Limit                                                                                         int    // frames per second, 0 for the profile's
	Gen                                                                                           string // kind of frame generation, "" for the best one
	Shaders, Told, LastEngine                                                                     string // what the shaders were built for, and the advice already given
}

// fpsLimits are the choices for Limit.
var fpsLimits = []int{0, 30, 60, 120, 240, 260}

func (o *Options) stepLimit(up bool) {
	i := max(0, slices.Index(fpsLimits, o.Limit))
	if up {
		i = min(i+1, len(fpsLimits)-1)
	} else {
		i = max(i-1, 0)
	}
	o.Limit, o.Unlock = fpsLimits[i], false
	if o.Limit > 60 {
		o.VSync = false // it stops at 60
	}
}

var resolutions = []string{"1280x720", "1664x936", "1920x1080", "2560x1440"}

func defaultOptions() Options {
	// RoadFix starts six storage threads, a lot for four cores, so it is opt-in.
	return Options{SkipIntro: true, Mods: true, RainFix: true, WeatherFix: true, Async: true, Res: 2}
}

const consoleName = "series-s"

func launchArgs(game string, o Options) []string {
	a := []string{"run", game, "--execute", "--console", consoleName}
	if o.StreamMem {
		a = append(a, "--stream-budget", "3400")
	}
	if o.SkipIntro {
		a = append(a, "--", "-skipToIIS") // game arguments come after "--"
	}
	return a
}

// shaderArgs prepares for the same console as launchArgs, or the game makes everything again.
// plain is for older engines, which do not know the choice.
func shaderArgs(plain bool) string {
	if plain {
		return " --pipelines"
	}
	return " --pipelines --console " + consoleName
}

func isContinued(vodka string) bool {
	return strings.EqualFold(filepath.Base(vodka), "vodka-continued.exe")
}

// launchEnv returns base with VODKA's switches added. frameRate is empty when settings.ini carries it.
func launchEnv(base []string, vodka string, o Options, frameRate string, quick bool) []string {
	have := map[string]bool{}
	for _, e := range base {
		k, _, _ := strings.Cut(e, "=")
		have[strings.ToUpper(k)] = true
	}
	drop, add := map[string]bool{}, []string{}
	set := func(k, v string) { drop[k] = true; add = append(add, k+"="+v) }
	flag := func(k, v string, on bool) {
		drop[k] = true
		if on {
			add = append(add, k+"="+v)
		}
	}
	for k, v := range arcPlay(hw, vodka, o) {
		set(k, v)
	}
	dir := filepath.Dir(vodka)
	set("LARP_RESOLUTION", resolutions[o.Res])
	for k, v := range hardwareEnv(hw) {
		set(k, v)
	}
	if frameRate != "" {
		set("LARP_FRAME_RATE", frameRate)
	}
	if quick { // even spacing of frames costs a little delay
		set("LARP_FRAME_PACING", "0")
	}
	if !o.Pad {
		set("LARP_CONTROLS", "mnk")
	}
	if !o.SlowLoad { // prepares only what was drawn before, the rest on first sight
		set("LARP_LAZY_PIPELINES", "1")
	}
	flag("LARP_RAIN_FIX", "1", o.RainFix)
	flag("LARP_WEATHER_FIX", "1", o.WeatherFix)
	flag("LARP_VSYNC", "1", o.VSync)
	flag("LARP_DSTORAGE_WORKERS", "6", o.RoadFix)
	flag("LARP_ASYNC_COMPUTE", "0", !o.Async || isArc(hw)) // no gain there, and crashes on some cards
	flag("LARP_NO_MODS", "1", !o.Mods)
	for _, x := range [][2]string{{"LARP_DLSS_PATH", "dlss"}, {"LARP_STREAMLINE_DIR", "streamline"}, {"LARP_FSR_PATH", "fsr"}, {"LARP_XESS_PATH", "xess"}} {
		p := filepath.Join(dir, x[1])
		if isDir(p) && !have[x[0]] {
			set(x[0], p)
		}
	}
	if isContinued(vodka) {
		for _, x := range [][2]string{{"LARP_DATA_DIR", "data"}, {"LARP_CACHE_DIR", "cache"}, {"LARP_MODS_DIR", "mods"}} {
			if !have[x[0]] {
				set(x[0], filepath.Join(dir, x[1]))
			}
		}
	}
	var out []string
	for _, e := range base {
		k, _, _ := strings.Cut(e, "=")
		if !drop[strings.ToUpper(k)] {
			out = append(out, e)
		}
	}
	return append(out, add...)
}

// dataRoots lists the folders VODKA may keep its data in, the active one first.
func dataRoots(vodka, dataEnv, local string) []string {
	if dataEnv != "" {
		return []string{dataEnv}
	}
	beside := filepath.Join(filepath.Dir(vodka), "data")
	if isContinued(vodka) || isDir(beside) {
		return []string{beside}
	}
	return []string{filepath.Join(local, "larp", "data"), filepath.Join(local, "vodka", "data")} // VODKA's own default first
}

// activeRoot is the one data folder the game is started with: where the newest save is, else where VODKA was used, else its default.
func activeRoot(roots []string) string {
	if d := savesDir(roots); d != "" {
		return filepath.Dir(filepath.Dir(d))
	}
	for _, r := range roots {
		if isDir(filepath.Join(r, titleID)) {
			return r
		}
	}
	return roots[0]
}

func settingsFiles(vodka, dataEnv, local string) (out []string) {
	for _, r := range dataRoots(vodka, dataEnv, local) {
		if p := filepath.Join(r, titleID, "settings.ini"); isFile(p) {
			out = append(out, p)
		}
	}
	return
}

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

// cacheRoots lists the folders VODKA may keep its shader cache in, the active one first.
func cacheRoots(vodka, env, local string) []string {
	if env != "" {
		return []string{env}
	}
	beside := filepath.Join(filepath.Dir(vodka), "cache")
	if isContinued(vodka) || isDir(beside) {
		return []string{beside}
	}
	return []string{filepath.Join(local, "vodka", "cache"), filepath.Join(local, "larp", "cache")}
}

// warm reads the shader cache once, newest files first, so Windows has it in memory when the game starts.
func warm(roots []string, budget int64, stop func() bool) (read int64) {
	type file struct {
		p  string
		n  int64
		at int64
	}
	var all []file
	for _, r := range roots {
		filepath.WalkDir(r, func(p string, d os.DirEntry, err error) error {
			if stop() {
				return filepath.SkipAll
			}
			if err == nil && d.Type().IsRegular() {
				if i, e := d.Info(); e == nil {
					all = append(all, file{p, i.Size(), i.ModTime().UnixNano()})
				}
			}
			return nil
		})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].at > all[j].at })
	buf := make([]byte, 1<<20)
	for _, f := range all {
		if read+f.n > budget {
			continue
		}
		h, err := os.Open(f.p)
		if err != nil {
			continue
		}
		for !stop() {
			n, err := h.Read(buf)
			read += int64(n)
			if err != nil {
				break
			}
		}
		h.Close()
		if stop() {
			break
		}
	}
	return
}
