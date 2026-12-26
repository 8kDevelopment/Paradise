package main

import (
	"os"
	"strings"
)

type Profile struct {
	Name, Line string
	FrameGen   bool // whether frame generation is part of the profile
	Set        map[string]string
}

// Keys and values as VODKA writes them in its own settings.ini.
var profiles = []Profile{
	{"Balanced", "Eases the CPU, gives the GPU more to do. Start here.", true, map[string]string{
		"frame_rate": "60", "upscaler_mode": "quality"}},
	{"Highest FPS", "Emptier streets and shorter view, least CPU work.", true, map[string]string{
		"frame_rate": "60", "upscaler_mode": "performance"}},
	{"Steady 30", "Locked at 30 with no generated frames.", false, map[string]string{
		"frame_rate": "30", "upscaler_mode": "quality"}},
	{"Low delay", "No generated frames. The quickest response.", false, map[string]string{
		"frame_rate": "60", "upscaler_mode": "balanced", "reflex": "boost"}},
}

// editINI changes only keys that already exist, and only to values the file's
// own "Values:" comment allows. Everything else is kept byte for byte.
func editINI(src string, want map[string]string) (out string, changed int) {
	lines := strings.Split(src, "\n")
	comment := ""
	for i, raw := range lines {
		l := strings.TrimSpace(raw)
		if strings.HasPrefix(l, ";") || strings.HasPrefix(l, "#") {
			comment += " " + strings.TrimLeft(l, ";# ")
			continue
		}
		k, now, ok := strings.Cut(l, "=")
		k = strings.TrimSpace(k)
		v, w := want[k]
		if soft, is := strings.CutPrefix(v, "?"); is { // only where nothing better was chosen in the game
			v, now = soft, strings.ToLower(strings.TrimSpace(now))
			w = w && (now == "" || now == "default" || now == "low")
		}
		if safe, is := strings.CutPrefix(v, "~"); is { // also where the choice breaks the picture on the card
			v, now = safe, strings.ToLower(strings.TrimSpace(now))
			w = w && (now == "" || now == "default" || now == "low" || now == "ultra")
		}
		if ours, is := strings.CutPrefix(v, "!"); is { // given back to the game
			w, v = w && strings.EqualFold(strings.TrimSpace(now), ours), "default"
		}
		if ok && w && (v == "default" || allowed(comment, v)) {
			end := ""
			if strings.HasSuffix(raw, "\r") {
				end = "\r"
			}
			lines[i] = k + " = " + v + end
			changed++
		}
		comment = ""
	}
	return strings.Join(lines, "\n"), changed
}

func allowed(comment, v string) bool {
	_, list, ok := strings.Cut(comment, "Values:")
	if !ok {
		return true
	}
	list, _, _ = strings.Cut(list, ". ")
	for _, x := range strings.Split(strings.TrimRight(strings.TrimSpace(list), "."), ",") {
		if strings.TrimSpace(x) == v {
			return true
		}
	}
	return false
}

const titleID = "7952987A"

func applySettings(files []string, want map[string]string) (changed int, err error) {
	for _, f := range files {
		b, e := os.ReadFile(f)
		if e != nil {
			return changed, e
		}
		bak := f + ".before-paradise"
		if !isFile(bak) {
			if e := os.WriteFile(bak, b, 0o644); e != nil {
				return changed, e
			}
		}
		out, n := editINI(string(b), want)
		if out != string(b) {
			tmp := f + ".tmp"
			if e := os.WriteFile(tmp, []byte(out), 0o644); e != nil {
				return changed, e
			}
			if e := os.Rename(tmp, f); e != nil {
				return changed, e
			}
		}
		if n > changed {
			changed = n
		}
	}
	return changed, nil
}

func isFile(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
