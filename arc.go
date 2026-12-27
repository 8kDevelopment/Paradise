package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Intel's page for Arc drivers, and the versions that matter: from genDriver on a card makes 3x and 4x,
// and arcDriver is the one the engine's Arc corrections were made with.
const (
	arcDriverPage = "https://www.intel.com/content/www/us/en/download/785597/intel-arc-graphics-windows.html"
	genDriver     = 8509
	arcDriver     = 9261
)

// arcBuild is the last part of an Intel driver version of the 101 line, such as 9261 in 32.0.101.9261. 0: unknown.
func (h Hardware) arcBuild() int {
	p := strings.Split(h.Driver, ".")
	if !isArc(h) || len(p) != 4 || p[2] != "101" {
		return 0
	}
	n, _ := strconv.Atoi(p[3])
	return n
}

// oldArc is true for an Arc driver known to be older than the build given.
func (h Hardware) oldArc(build int) bool {
	n := h.arcBuild()
	return n > 0 && n < build
}

// strictMath is all bits of the engine's pass mask but 256, 512 and 16384. An engine ignores bits it does not know.
const strictMath = "4294950143"

// overlapEnv changes no shader, unlike the rest of arcEnv.
const overlapEnv = "LARP_DISPATCH_OVERLAP"

var battlemageRe = regexp.MustCompile(`(?i)\bB(5[0-9]0|[56]0)\b`)

// arcEnv are the engine's switches for an Arc card. They change its shaders, so the game and the shader build
// have to get the same ones.
func arcEnv(h Hardware) map[string]string {
	if !isArc(h) {
		return nil
	}
	m := map[string]string{
		"LARP_ASYNC_COMPUTE": "0", // owners of a B580 report crashes with it, and it gained nothing on Arc
		// Every shader pass but the three of fast math. With them Intel's compiler may drop the game's checks for
		// broken numbers, which show as purple and white sparkles on cars and white blobs on roads.
		"LARP_SHADER_OPT": strictMath,
	}
	if battlemageRe.MatchString(h.GPU) { // the owner of a B570 reports that these two remove colored speckles
		m["LARP_COHERENT_VIEWS"], m["LARP_BVH_FENCES"] = "1", "1"
		m[overlapEnv] = "0" // the game's light passes one after another, as Battlemage Unified runs them
	}
	return m
}

// useArcEnv hands arcEnv to every program Paradise starts. What the player set in Windows stays.
func useArcEnv(h Hardware) {
	for k, v := range arcEnv(h) {
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}

// shaderID names what the shaders on this PC were built for: the engine and the card's switches.
func shaderID(vodka string, h Hardware) string {
	st, err := os.Stat(vodka)
	if err != nil {
		return ""
	}
	e := arcEnv(h)
	delete(e, overlapEnv)
	return fmt.Sprintf("%s %d %d %d", filepath.Base(vodka), st.Size(), st.ModTime().Unix(), len(e))
}

// lowPageFile is true when Windows has little more memory to give than the PC's own and cannot make more:
// the page file has a fixed size or is off, or the system drive is nearly full.
func (h Hardware) lowPageFile() bool {
	return h.RAM > 0 && h.RAM < 24 && h.Commit > 0 && h.Commit < h.RAM+14 && (h.PageFixed || h.fullDrive())
}

func (h Hardware) fullDrive() bool { return h.Free > 0 && h.Free < 15 }

// fixedPages reads Windows' list of page files: true when none of them can grow by itself.
func fixedPages(list string) bool {
	for _, l := range strings.Split(list, "\x00") {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		if n := len(f); n < 3 || f[n-1] == "0" && f[n-2] == "0" { // no sizes, or both 0: Windows decides
			return false
		}
	}
	return true
}

var colorRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

// xessReport says from the game's log how Intel's frame generation went. good is false when it did not work,
// and text is empty when the log says nothing about it.
func xessReport(log string) (text string, good bool) {
	log = colorRe.ReplaceAllString(log, "")
	last := func(s string) string {
		i := strings.LastIndex(log, s)
		if i < 0 {
			return ""
		}
		l, _, _ := strings.Cut(log[i:], "\n")
		return l
	}
	if l := last("XeSS frame generation: not loaded"); l != "" {
		return "XeSS frame generation did not start: Intel's files could not be loaded. Open System, Tools, Runtime files and press Check.", false
	}
	if l := last("XeSS frame generation declined the swap chain"); strings.Contains(l, "loading:") {
		return "XeSS frame generation did not start: Intel's files could not be loaded. Open System, Tools, Runtime files and press Check.", false
	}
	if l := last("XeSS frame generation declined the swap chain"); l != "" {
		if strings.Contains(l, "no supported interpolation count") || strings.Contains(l, "create") {
			return "XeSS frame generation did not start: the graphics driver refused it. Update the driver, or choose FSR 2x in Settings, Graphics.", false
		}
		return "XeSS frame generation did not start. Close recording programs and overlays, use Borderless, and turn off HDR in Windows. Then try again.", false
	}
	if strings.Count(log, "XeSS frame generation: generating failed") >= 5 {
		return "XeSS frame generation kept failing during the game. Choose XeSS 2x or FSR 2x in Settings, Graphics.", false
	}
	if last("XeSS frame generation: its swap chain presents") != "" {
		return "XeSS frame generation was on.", true
	}
	return "", true
}

// gpuLost is true when the log says that the graphics driver stopped the game.
func gpuLost(log string) bool {
	for _, s := range []string{"0x887A0005", "0x887A0006", "DEVICE_HUNG", "DEVICE_REMOVED"} {
		if strings.Contains(strings.ToUpper(log), strings.ToUpper(s)) {
			return true
		}
	}
	return false
}

// readEnds reads a log's first and last part. A long session's log can be very large.
func readEnds(path string, part int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	if st.Size() <= 2*part {
		part = st.Size()
	}
	b := make([]byte, part)
	n, _ := f.ReadAt(b, 0)
	out := string(b[:n])
	if st.Size() > part { // only when longer than both parts together
		n, _ = f.ReadAt(b, st.Size()-part)
		out += "\n" + string(b[:n])
	}
	return out
}

// realLight is what Real FPS puts in place of the player's own heavier choices. Bounced light and sun shadows
// stay at medium: at low the light flashes there.
var realLight = map[string]string{
	"global_illumination_quality": "medium", "directional_shadow_quality": "medium", "lighting_quality": "medium",
	"rt_local_shadows": "low", "rt_dynamic_shadows": "off", "rt_lod_light_shadows": "off", "shadow_particle_shadows": "off",
}

// realFPS changes the settings for the most frames the card itself makes. In the log of an Arc B570 each million
// pixels cost about 30 ms a frame, so the size of the picture inside counts the most.
func realFPS(m map[string]string, o Options, h Hardware) map[string]string {
	if !isArc(h) {
		return m
	}
	if !o.Real {
		if _, set := m["rt_local_shadows"]; !set {
			m["rt_local_shadows"] = "!low"
		}
		return m
	}
	for _, set := range []map[string]string{lightLighting, lightWorld, realLight} {
		for k, v := range set {
			m[k] = strings.TrimPrefix(v, "?")
		}
	}
	m["upscaler_mode"] = "ultra performance"
	return m
}
