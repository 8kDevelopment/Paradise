package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Benchmark V2 of Tequila 1.1.0: the Native version flies through chosen scenes on a copy of the player's saves
// and writes down how fast it was. The scenes are Tequila's own files (GPL).

//go:embed scenes/*.txt
var sceneFiles embed.FS

type Scene struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	About    string `json:"about"`
	Seconds  int    `json:"seconds"`
	Measured int    `json:"measured"`
	text     string
}

var scenes = func() []Scene {
	l := []Scene{
		{ID: "day-baseline", Name: "Daylight", Kind: "Graphics card", About: "Sunny noon, two places with a slow turn of the camera."},
		{ID: "night-lights", Name: "Night lights", Kind: "Ray tracing", About: "A street at night with many lamps and reflections."},
		{ID: "rain-wet", Name: "Rain and wet streets", Kind: "Ray tracing", About: "A boulevard and a bridge in the rain."},
		{ID: "fog-volumetrics", Name: "Fog and low sun", Kind: "Ray tracing", About: "A slow flight through fog, long shadows and plants."},
		{ID: "golden-hour", Name: "Golden hour", Kind: "Graphics card", About: "A bridge and an avenue in the evening sun."},
		{ID: "spot-a-dense", Name: "Dense streets at dusk", Kind: "Graphics card", About: "A flight between many buildings."},
		{ID: "crowd-traffic", Name: "People and traffic", Kind: "Processor", About: "Busy streets. The result changes a little every time."},
		{ID: "streaming-glide", Name: "Fast streaming", Kind: "Video memory", About: "A moving camera that needs new textures all the time."},
		{ID: "city-flight", Name: "City flight by day", Kind: "Video memory", About: "Boulevard, overpass, river bridge and avenue."},
		{ID: "city-flight-night", Name: "City flight at night", Kind: "Ray tracing", About: "The same flight with lamps and reflections."},
	}
	for i := range l {
		b, err := sceneFiles.ReadFile("scenes/" + l[i].ID + ".txt")
		must(err)
		l[i].text = strings.ReplaceAll(string(b), "\r\n", "\n")
		for _, w := range steps2(l[i].text) {
			n := 0.0
			switch {
			case w[0] == "go":
				n = 10
			case w[0] == "shot":
				n = 3
			case w[0] == "wait" && len(w) > 1:
				n, _ = strconv.ParseFloat(w[1], 64)
			case w[0] == "measure" && len(w) > 2:
				n, _ = strconv.ParseFloat(w[2], 64)
				l[i].Measured += int(n)
			}
			l[i].Seconds += int(n)
		}
	}
	return l
}()

type BenchPreset struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scenes []string `json:"scenes"`
}

var benchPresets = []BenchPreset{
	{"quick", "Quick", []string{"day-baseline"}},
	{"flight", "City flight", []string{"city-flight"}},
	{"rt", "Ray tracing", []string{"day-baseline", "night-lights", "rain-wet", "fog-volumetrics", "city-flight-night"}},
	{"load", "Processor and memory", []string{"crowd-traffic", "streaming-glide", "city-flight"}},
	{"full", "All scenes", func() (l []string) {
		for _, s := range scenes {
			l = append(l, s.ID)
		}
		return
	}()},
}

var benchLengths = []string{"0.5", "1", "2", "3", "4"}

// steps2 splits a scene file into its steps, as Tequila does.
func steps2(text string) (out [][]string) {
	for _, l := range strings.Split(text, "\n") {
		l, _, _ = strings.Cut(l, "#")
		if w := strings.Fields(l); len(w) > 0 {
			out = append(out, w)
		}
	}
	return
}

// composeScenes makes one file of the chosen scenes. One scene alone is its own file.
func composeScenes(ids []string) (string, []string, error) {
	var l []Scene
	for _, id := range ids {
		ok := false
		for _, s := range scenes {
			ok = ok || s.ID == id
		}
		if !ok {
			return "", nil, errors.New("there is no scene " + id)
		}
	}
	for _, s := range scenes { // in the order of the list, each once
		for _, id := range ids {
			if s.ID == id {
				l = append(l, s)
				break
			}
		}
	}
	names := []string{}
	for _, s := range l {
		names = append(names, s.ID)
	}
	switch len(l) {
	case 0:
		return "", nil, errors.New("choose at least one scene")
	case 1:
		return l[0].text, names, nil
	}
	type part struct {
		empty bool
		pre   []string
		stops [][]string
	}
	var parts []part
	for _, s := range l {
		p, said := part{}, false
		for _, w := range steps2(s.text) {
			line := strings.Join(w, " ")
			switch {
			case w[0] == "benchmark":
			case w[0] == "empty":
				if !said {
					said, p.empty = true, len(w) == 1 || w[1] == "on"
				}
			case w[0] == "go":
				p.stops = append(p.stops, []string{line})
			case len(p.stops) > 0:
				p.stops[len(p.stops)-1] = append(p.stops[len(p.stops)-1], line)
			case line != "wanted 0" && line != "player hide":
				p.pre = append(p.pre, line)
			}
		}
		parts = append(parts, p)
	}
	// Empty streets first: Tequila can turn them off later, but not on.
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].empty && !parts[j].empty })
	empty := "empty off"
	if parts[0].empty {
		empty = "empty on"
	}
	out := []string{"# scenes: " + strings.Join(names, ", "), "benchmark suite", "wanted 0", empty, "player hide"}
	for _, p := range parts {
		for i, s := range p.stops {
			out = append(out, "", s[0])
			if !p.empty {
				out = append(out, "empty off")
			}
			if i == 0 {
				out = append(out, p.pre...)
			}
			out = append(out, s[1:]...)
		}
	}
	return strings.Join(out, "\n") + "\n", names, nil
}

// scaleScene makes every measure longer or shorter. Tequila takes at most 60 seconds at once, so a longer one
// becomes several, and the way of the camera as many pieces.
func scaleScene(text string, by float64) (string, error) {
	if by == 1 {
		return text, nil
	}
	var cam, glide []string
	moved := false
	var out []string
	for _, w := range steps2(text) {
		switch {
		case w[0] == "go":
			cam, glide, moved = nil, nil, false
			out = append(out, "")
		case w[0] == "camera":
			cam, moved = nil, false
			if len(w) != 2 {
				cam = w[1:]
			}
		case w[0] == "glide":
			glide = w[1:]
			continue
		case w[0] == "measure" && len(w) == 3:
			n, err := strconv.ParseFloat(w[2], 64)
			if err != nil {
				return "", err
			}
			total := max(int(math.Round(n*by)), 1)
			parts := (total + 59) / 60
			way := glide != nil && cam != nil
			if way && moved {
				out = append(out, "camera "+strings.Join(cam, " "))
				moved = false
			}
			for i := 0; i < parts; i++ {
				if way {
					if i > 0 {
						out = append(out, "camera "+between(cam, glide, i, parts))
						moved = true
					}
					end := strings.Join(glide, " ")
					if i+1 < parts {
						end = between(cam, glide, i+1, parts)
					}
					out = append(out, "glide "+end)
				}
				long, name := total/parts, w[1]
				if i < total%parts {
					long++
				}
				if parts > 1 {
					name += fmt.Sprintf("-p%d", i+1)
				}
				out = append(out, fmt.Sprintf("measure %s %d", name, long))
			}
			glide = nil
			continue
		}
		out = append(out, strings.Join(w, " "))
	}
	return strings.Join(out, "\n") + "\n", nil
}

func between(a, b []string, n, parts int) string {
	at := func(p []string, i int) float64 {
		if i >= len(p) {
			return 50 // the usual field of view
		}
		f, _ := strconv.ParseFloat(p[i], 64)
		return f
	}
	out := make([]string, 6)
	for i := range out {
		x, y := at(a, i), at(b, i)
		out[i] = strconv.FormatFloat(x+(y-x)*float64(n)/float64(parts), 'f', -1, 32)
	}
	return strings.Join(out, " ")
}

const autosave = "sarc0015"

// benchCopy copies the saves for a run and only reads the player's own. With an autosave the other story slots
// are left out, so that this is what the game loads.
func benchCopy(from, to string) error {
	var walk func(from, to string, top bool) error
	walk = func(from, to string, top bool) error {
		if err := os.MkdirAll(to, 0o755); err != nil {
			return err
		}
		es, err := os.ReadDir(from)
		if err != nil {
			return err
		}
		slot := func(n, s string) bool { n, _, _ = strings.Cut(strings.ToLower(n), "~"); return n == s }
		auto := false
		for _, e := range es {
			auto = auto || slot(e.Name(), autosave)
		}
		for _, e := range es {
			n := strings.ToLower(e.Name())
			if top {
				switch n {
				case "screenshots", "temp", "logs", "playing", "profiles", "profiles.txt":
					continue
				}
				if strings.HasPrefix(n, "saves-backup-") || strings.HasPrefix(n, ".saves-import-staging-") {
					continue
				}
			}
			if auto && strings.HasPrefix(n, "sarc") && !slot(n, autosave) {
				continue
			}
			f, t := filepath.Join(from, e.Name()), filepath.Join(to, e.Name())
			st, err := os.Lstat(f)
			switch {
			case err != nil:
				return err
			case st.Mode()&os.ModeSymlink != 0 || !st.IsDir() && !st.Mode().IsRegular():
				return errors.New("there is a link in your saves, " + e.Name() + ", and the benchmark must not follow it")
			case st.IsDir():
				if err := walk(f, t, false); err != nil {
					return err
				}
			default:
				b, err := os.ReadFile(f)
				if err == nil {
					err = os.WriteFile(t, b, 0o644)
				}
				if err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(from, to, true)
}

// ---- results ----

type Measure struct {
	Name  string  `json:"name"`
	FPS   float64 `json:"fps"`
	Low   float64 `json:"low"` // from the longest frame
	One   float64 `json:"one"` // from the slowest frame in a hundred
	Avg   float64 `json:"avg"` // milliseconds a frame
	P99   float64 `json:"p99"`
	Worst float64 `json:"worst"`
	Away  bool    `json:"away"` // the window was not in front
}

type BenchRun struct {
	ID     string    `json:"id"`
	When   string    `json:"when"`
	State  string    `json:"state"` // "completed", "failed", "incomplete" or "missing"
	Error  string    `json:"error"`
	Scenes []string  `json:"scenes"`
	Length string    `json:"length"`
	Preset string    `json:"preset"`
	FPS    float64   `json:"fps"`
	Low    float64   `json:"low"`
	High   float64   `json:"high"` // the fastest part, as an average
	Avg    float64   `json:"avg"`
	Worst  float64   `json:"worst"`
	Rows   []Measure `json:"rows"`
	Failed []string  `json:"failed"`
}

type benchNote struct {
	Scenes         []string
	Length, Preset string
}

var runRE = regexp.MustCompile(`^20\d{6}-\d{6}(-\d+)?$`)

func readBench(dir string) BenchRun {
	r := BenchRun{ID: filepath.Base(dir), State: "missing", Scenes: []string{}, Rows: []Measure{}, Failed: []string{}}
	if t, err := time.Parse("20060102-150405", cut(r.ID, 15)); err == nil {
		r.When = ago(t)
	}
	var n benchNote
	if b, err := os.ReadFile(filepath.Join(dir, "suite.json")); err == nil && json.Unmarshal(b, &n) == nil {
		r.Scenes, r.Length, r.Preset = n.Scenes, n.Length, n.Preset
	}
	var s struct {
		Outcome, Error string
		Stops          []struct {
			Name, Status, Error string
			Measures            []struct {
				Name       string
				Frames     float64
				DurationMS float64 `json:"duration_ms"`
				P99        float64 `json:"p99_ms"`
				Worst      float64 `json:"worst_ms"`
				Unfocused  bool
			}
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, "summary.json"))
	if err != nil || len(b) > 4<<20 || json.Unmarshal(b, &s) != nil {
		return r
	}
	r.State, r.Error = first(s.Outcome, "incomplete"), s.Error
	frames, ms := 0.0, 0.0
	per := func(ms float64) float64 {
		if ms <= 0 {
			return 0
		}
		return round1(1000 / ms)
	}
	for _, p := range s.Stops {
		if p.Status != "passed" {
			r.Failed = append(r.Failed, strings.TrimSpace(p.Name+" "+p.Error))
		}
		for _, m := range p.Measures {
			if m.Frames <= 0 || m.DurationMS <= 0 {
				continue
			}
			frames, ms = frames+m.Frames, ms+m.DurationMS
			x := Measure{Name: m.Name, FPS: round1(m.Frames * 1000 / m.DurationMS), Low: per(m.Worst), One: per(m.P99), Avg: round1(m.DurationMS / m.Frames), P99: round1(m.P99), Worst: round1(m.Worst), Away: m.Unfocused}
			r.Rows = append(r.Rows, x)
			r.High, r.Worst = max(r.High, x.FPS), max(r.Worst, x.Worst)
		}
	}
	if ms > 0 {
		r.FPS, r.Avg, r.Low = round1(frames*1000/ms), round1(ms/frames), per(r.Worst)
	}
	return r
}

func (a *App) benchDir() string { return filepath.Join(a.dir, "Benchmarks") }

func (a *App) benchRuns() []BenchRun {
	out := []BenchRun{}
	es, _ := os.ReadDir(a.benchDir())
	for i := len(es) - 1; i >= 0 && len(out) < 12; i-- {
		if es[i].IsDir() && runRE.MatchString(es[i].Name()) {
			out = append(out, readBench(filepath.Join(a.benchDir(), es[i].Name())))
		}
	}
	return out
}

// benchWhy says why this PC cannot run it, or "".
func (a *App) benchWhy() string {
	e := inspect(a.conf().Engine)
	switch {
	case !e.OK:
		return "Connect Tequila first."
	case olderThan(e, "1.1.0"):
		return "Needs Tequila 1.1.0 or newer. Update it in Engine."
	case !checkGame(a.conf().Game).OK:
		return "Connect the game first."
	case !e.Native:
		return "Files of Native are missing. Press Repair in Engine."
	case a.hard().Bar == 0:
		return "The benchmark needs Native mode, and Native does not run on this PC."
	case a.nativeFit() == "no":
		return "The benchmark needs Native mode, and Native does not run on this PC."
	case !isDir(a.saves()):
		return "The benchmark needs a saved game. Play once first."
	}
	return ""
}

func benchState(a *App, _ In) (any, error) {
	return map[string]any{"scenes": scenes, "presets": benchPresets, "lengths": benchLengths, "runs": a.benchRuns(), "why": a.benchWhy()}, nil
}

func benchStart(a *App, in In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	if w := a.benchWhy(); w != "" {
		return nil, errors.New(w)
	}
	var ids []string
	if l, ok := in["scenes"].([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				ids = append(ids, s)
			}
		}
	}
	text, names, err := composeScenes(ids)
	if err != nil {
		return nil, err
	}
	by, ok := 1.0, false
	for _, l := range benchLengths {
		if l == first(in.s("length"), "1") {
			by, _ = strconv.ParseFloat(l, 64)
			ok = true
		}
	}
	if !ok {
		return nil, errors.New("this length is not possible")
	}
	if text, err = scaleScene(text, by); err != nil {
		return nil, err
	}
	need := dirSize(filepath.Join(a.data(), titleID))
	if f := freeSpace(a.dir); f >= 0 && f < need+1<<30 {
		return nil, errors.New("there is not enough room for a copy of your saves")
	}
	id := time.Now().Format("20060102-150405")
	out := filepath.Join(a.benchDir(), id)
	for i := 2; isDir(out); i++ {
		out = filepath.Join(a.benchDir(), fmt.Sprintf("%s-%02d", id, i))
	}
	clear := func(err error) (any, error) { os.RemoveAll(out); return nil, err }
	if err := benchCopy(filepath.Join(a.data(), titleID), filepath.Join(out, "data", titleID)); err != nil {
		return clear(errors.New("your saves could not be copied: " + err.Error()))
	}
	note, _ := json.Marshal(benchNote{names, first(in.s("length"), "1"), a.view().Active})
	if err := errors.Join(atomicWrite(filepath.Join(out, "scene.txt"), []byte(text)), atomicWrite(filepath.Join(out, "suite.json"), note)); err != nil {
		return clear(err)
	}
	if err := a.playBench(out); err != nil {
		return clear(err)
	}
	return nil, nil
}

// benchVars make a start of the game this run. The copy has the first player only.
func benchVars(out string) map[string]string {
	return map[string]string{"LARP_DATA_DIR": filepath.Join(out, "data"), "LARP_SCENE": filepath.Join(out, "scene.txt"), "LARP_SCENE_SHOTS": out, "LARP_SCENE_END": "quit", "LARP_PROFILE": "main"}
}

func benchDelete(a *App, in In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	id := in.s("id")
	if !runRE.MatchString(id) || path.Base(id) != id {
		return nil, errors.New("that is no benchmark")
	}
	defer a.changed()
	return nil, os.RemoveAll(filepath.Join(a.benchDir(), id))
}
