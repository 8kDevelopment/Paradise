package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Hardware is what Paradise found in this PC. Empty fields mean unknown.
type Hardware struct {
	CPU, GPU, Driver     string // Driver: the graphics driver's version
	Cores, Fast, Sockets int    // Fast: performance cores on chips that mix two kinds
	AVX2                 bool
	VRAM, RAM, Commit    float64 // GB. Commit: RAM plus page file
	Free                 float64 // GB free on the system drive
	PageFixed            bool    // the page file cannot grow
	Socket0              uintptr // processors of the first socket, on two-socket boards
}

var hw = Hardware{AVX2: true}

var (
	ryzenRe = regexp.MustCompile(`Ryzen (?:Threadripper )?(?:AI )?\d+ (?:PRO )?(?:HX )?(\d{3,4})([A-Z0-9]*)`)
	coreRe  = regexp.MustCompile(`i[3579]-?\s?(\d{4,5})([A-Z]*)`)
	ultraRe = regexp.MustCompile(`Ultra (?:X)?[3579] (\d{3})`)
	noiseRe = regexp.MustCompile(`\((R|TM|r|tm)\)|®|™|NVIDIA |GeForce |AMD |ATI |Intel |Genuine | CPU| Processor| \w+-Core| w/.*| with .*| @.*|\d+th Gen |\d+nd Gen `)
)

func shortName(s string) string {
	return strings.Join(strings.Fields(noiseRe.ReplaceAllString(s, " ")), " ")
}

// cpu names the platform and gives an age-adjusted generation: 0 old, 1 middle, 2 recent.
func (h Hardware) cpu() (platform string, gen int) {
	s := noiseRe.ReplaceAllString(h.CPU, " ")
	s = strings.Join(strings.Fields(s), " ")
	switch {
	case strings.Contains(s, "Threadripper"):
		return "Threadripper", 1
	case strings.Contains(s, "EPYC"):
		return "EPYC", 1
	case strings.Contains(s, "Ryzen"):
		m := ryzenRe.FindStringSubmatch(s)
		if m == nil || len(m[1]) == 3 || strings.Contains(s, "Ryzen AI") {
			return "Ryzen", 2
		}
		n, _ := strconv.Atoi(m[1])
		gen := 2
		switch {
		case n < 3000 || n >= 3000 && n < 4000 && strings.HasPrefix(m[2], "G"): // Zen and Zen+
			gen = 0
		case n < 5000 || n == 5500 || n < 6000 && strings.HasPrefix(m[2], "G"): // the last two have half the cache
			gen = 1
		}
		if x := strings.TrimPrefix(m[2], "X3D"); strings.HasPrefix(x, "U") || strings.HasPrefix(x, "H") {
			return "Ryzen laptop", min(gen, 1)
		}
		if n < 6000 {
			return "AM4", gen
		}
		return "AM5", gen
	case ultraRe.MatchString(s):
		return "Core Ultra", 2
	case strings.Contains(s, "Xeon"):
		return "Xeon", 0
	}
	if m := coreRe.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		g := n / 1000
		if len(m[1]) == 4 && m[1][0] == '1' { // laptop names such as i7-1165G7
			g = n / 100
		}
		gen := 0
		if g >= 12 {
			gen = 2
		} else if g >= 8 {
			gen = 1
		}
		return fmt.Sprintf("Core gen %d", g), gen
	}
	return "", 0
}

// level says how much CPU work the settings may ask for: 0 light, 1 medium, 2 full.
func (h Hardware) level() int {
	_, gen := h.cpu()
	n := h.Cores / max(1, h.Sockets) // one socket does the work
	if h.Fast > 0 {
		n = h.Fast + (n-h.Fast)/4 // a small core counts for a quarter
	}
	switch {
	case n <= 4:
		return 0
	case gen == 2 && n >= 6:
		return 2
	case gen == 1 && n >= 8, gen == 2, gen == 1, n >= 8:
		return 1
	}
	return 0
}

var numRe = regexp.MustCompile(`\b(\d{3,4})\b`)

var (
	arcBRe = regexp.MustCompile(`\bB\d{2,3}\b|\b1[34]0V\b`) // B570, B580, Pro B50, B390, 140V
	arcARe = regexp.MustCompile(`\bA\d{2,3}M?\b`)
)

// The three makers a player can choose between.
const (
	nvidia = iota
	amd
	intel
)

func brandOf(gpu string) int {
	switch gpuKind(gpu) {
	case "rdna", "radeon":
		return amd
	case "arcb", "arca", "intel":
		return intel
	}
	return nvidia
}

func gpuKind(name string) string {
	s := strings.ToUpper(name)
	n := 0
	if m := numRe.FindString(s); m != "" {
		n, _ = strconv.Atoi(m)
	} else if m := regexp.MustCompile(`\d{3,4}`).FindString(s); m != "" {
		n, _ = strconv.Atoi(m)
	}
	switch {
	case strings.Contains(s, "RTX"):
		if n >= 4000 && n < 10000 && !strings.Contains(s, "QUADRO") && !strings.Contains(s, " A") {
			return "rtx4"
		}
		return "rtx"
	case strings.Contains(s, "GTX 10") || strings.Contains(s, "GT 10"):
		return "gtx10"
	case strings.Contains(s, "NVIDIA") || strings.Contains(s, "GEFORCE") || strings.Contains(s, "GTX") || strings.Contains(s, "QUADRO"):
		return "gtx"
	case strings.Contains(s, "RADEON") || strings.Contains(s, "AMD"):
		if strings.Contains(s, "RX") && n >= 6000 || regexp.MustCompile(`\b[678][0-9]0M\b|80[456]0S`).MatchString(s) {
			return "rdna"
		}
		return "radeon"
	case strings.Contains(s, "ARC") && arcBRe.MatchString(s):
		return "arcb"
	case strings.Contains(s, "ARC") && (strings.Contains(s, "INTEL") || arcARe.MatchString(s)):
		return "arca" // first generation, and the graphics inside Core Ultra
	case strings.Contains(s, "INTEL"):
		return "intel"
	}
	return ""
}

// betterGPU ranks graphics cards, so the gaming card wins over a built-in one.
func gpuRank(name string, vram float64) float64 {
	r := map[string]float64{"rtx4": 500, "rtx": 400, "rdna": 300, "gtx10": 200, "gtx": 150, "arcb": 250, "arca": 140, "radeon": 100, "intel": 50}[gpuKind(name)]
	if regexp.MustCompile(`(?i)\d0M\b`).MatchString(name) {
		r -= 170
	}
	return r + vram
}

func vodkaID(exe string) string {
	for _, v := range versions {
		if strings.Contains(strings.ToLower(strings.ReplaceAll(exe, "\\", "/")), "/versions/"+v.ID+"/") {
			return v.ID
		}
	}
	return ""
}

// advice returns what this PC needs before the game can start, or "".
func (h Hardware) advice(vodka string) string {
	id := vodkaID(vodka)
	switch k := gpuKind(h.GPU); {
	case !h.AVX2:
		return "Your processor has no AVX2, which every VODKA version here needs. The separate SandyPascal project is made for such chips."
	case k == "gtx10" && id != "vodka-gtx":
		return "Your GTX card needs PascalVODKA. Get it in Versions, then press Use."
	case k == "gtx" && id != "vodka-gtx":
		return "VODKA needs an RTX card. PascalVODKA in Versions may start on yours, but it was only tested on the GTX 10 series."
	case k == "rdna" && id != "vodka-rdna":
		return "Your Radeon card needs VODKA-RDNA. Get it in Versions, then press Use."
	case k == "radeon":
		return "Your Radeon card is older than the RX 6000 series, which VODKA-RDNA needs. The game may not start."
	case needsArc(h, vodka):
		return "Your Intel Arc graphics need an engine with Arc support: Paradise Core for Intel Arc in System, Versions."
	case k == "arca":
		return "Arc support has not been tested on your Arc model yet. The game may not start."
	case k == "intel":
		return "Intel UHD, HD and Iris graphics cannot run this game. An Intel Arc, GeForce RTX or Radeon RX 6000 card is needed."
	case h.lowPageFile(), h.RAM > 0 && h.RAM < 12 && h.Commit < h.RAM+15:
		return "With this much RAM, let Windows manage the page file and keep 20 GB free on the system drive, or the game can run out of memory."
	case h.oldArc(arcDriver):
		return "Your Intel driver is old. Install the newest one from Intel for the fewest crashes."
	}
	return ""
}

func (h Hardware) lines() (cpu, gpu string) {
	p, _ := h.cpu()
	parts := []string{}
	if h.CPU != "" {
		parts = append(parts, shortName(h.CPU))
	}
	if strings.HasPrefix(p, "AM") {
		parts = append(parts, p)
	}
	if h.Cores > 0 {
		parts = append(parts, fmt.Sprintf("%d cores", h.Cores))
	}
	cpu, parts = strings.Join(parts, " · "), nil
	if h.GPU != "" {
		g := shortName(h.GPU)
		if h.VRAM > 0 {
			g += fmt.Sprintf(" %.0f GB", h.VRAM)
		}
		parts = append(parts, g)
	}
	if h.RAM > 0 {
		parts = append(parts, fmt.Sprintf("%.0f GB RAM", h.RAM))
	}
	return cpu, strings.Join(parts, " · ")
}

// Crowd, traffic and view distance for each profile, from light to strong processors.
var worldLoad = [4][3][3]string{
	{{"40%", "40%", "50%"}, {"65%", "65%", "70%"}, {"100%", "100%", "100%"}},
	{{"10%", "25%", "30%"}, {"25%", "40%", "40%"}, {"50%", "50%", "60%"}},
	{{"40%", "40%", "50%"}, {"75%", "75%", "80%"}, {"100%", "100%", "100%"}},
	{{"10%", "25%", "30%"}, {"25%", "40%", "40%"}, {"50%", "50%", "60%"}},
}

// lightLighting is lighting for a weak PC, after Battlemage Unified's measured profile. Bounced light and sun
// shadows stay at medium: at low the light flashes and the sun's shadows go out. The rest is what costs the most.
// The "?" keeps a player's own choice from F10.
var lightLighting = map[string]string{
	"global_illumination_quality": "?medium", "directional_shadow_quality": "?medium", "lighting_quality": "?medium",
	"local_shadow_quality": "?low", "shadow_soft_shadows": "?low", "volumetrics_quality": "?low", "volumetrics_lighting_quality": "?low",
	"water_reflection_ssr": "?off", "water_reflection_res_x": "?512", "water_reflection_res_y": "?256",
}

// lightWorld is the rest of that profile, for Highest FPS: what costs the card much and is missed the least.
var lightWorld = map[string]string{
	"reflection_quality": "?low", "mirror_quality": "?low", "rt_directional_shadows": "?low", "water_quality": "?low", "water_lighting_quality": "?low",
	"volumetrics_raymarch_resolution_unclamped": "?off", "shadow_grass_shadows": "?low", "shadow_long_shadows": "?off", "shadow_particle_shadows": "?off",
	"subsurface_scatter_quality": "?low", "particle_quality": "?low", "decal_quality": "?low", "tessellation": "?low", "pom_quality": "?low",
	"grass_lod": "?0.5", "tree_quality": "?low", "hair_simulation_quality": "?low",
}

// resetLight gives back what an earlier profile made light and this one does not. "!" names the value to look for,
// so a setting the player has changed since stays.
func resetLight(m map[string]string) {
	for _, set := range []map[string]string{lightLighting, lightWorld} {
		for k, v := range set {
			if _, used := m[k]; !used {
				m[k] = "!" + v[1:]
			}
		}
	}
}

func settingsFor(p int, frameGen bool, brand int, h Hardware, vodka string) map[string]string {
	m := map[string]string{
		"upscaler": "dlss", "reflex": "on", "texture_detail": "1 level down",
		"motion_blur": "off", "display_mode": "borderless", "vignette": "off", "depth_of_field": "off", "rt_dynamic_shadows": "off", "rt_lod_light_shadows": "off",
	}
	for k, v := range profiles[p].Set {
		m[k] = v
	}
	lv := 0
	if h.Cores > 0 {
		lv = h.level()
	}
	if isArc(h) && lv > 0 && (h.Cores < 6 || p != 1 && h.RAM < 24) { // Intel's driver needs more of the processor for each frame. At Highest FPS six cores have room, the card is the limit there
		lv--
	}
	if h.RAM > 0 && h.RAM < 12 {
		lv = 0
	}
	w := worldLoad[p][lv]
	m["crowd_density"], m["traffic_density"], m["draw_scale"] = w[0], w[1], w[2]

	switch {
	case h.VRAM > 0 && h.VRAM < 7, h.RAM > 0 && h.RAM < 12:
		m["texture_detail"] = "2 levels down"
	case h.VRAM >= 11 && (h.RAM == 0 || h.RAM >= 15):
		m["texture_detail"] = "full"
	}

	kind, gen := gpuKind(h.GPU), "dlss"
	if brand == intel || brand == nvidia && brandOf(h.GPU) == intel {
		m["upscaler"], gen = "xess", "xess"
		delete(m, "reflex")
		if m["upscaler_mode"] == "quality" {
			m["upscaler_mode"] = "balanced"
		}
		if m["texture_detail"] == "full" {
			m["texture_detail"] = "1 level down"
		}
		if isArc(h) && h.VRAM > 0 && (h.VRAM < 9 || h.VRAM < 11 && (p == 1 || p == 3)) {
			m["texture_detail"] = "2 levels down" // full video memory makes the game stop for seconds
		}
		if p == 1 || p == 3 { // Highest FPS and Low delay: the setting that gains the most on Arc
			m["upscaler_mode"] = "performance"
		}
		if h.VRAM > 0 && h.VRAM < 7 { // built-in graphics share the PC's memory
			m["upscaler_mode"] = "performance"
		}
	} else if brand == amd || brandOf(h.GPU) == amd {
		m["upscaler"], gen = "fsr", "fsr"
		delete(m, "reflex")
	} else if kind == "rtx" { // NVIDIA's own frame generation needs an RTX 40 or 50
		gen = "fsr"
	} else if kind == "gtx10" || kind == "gtx" {
		m["upscaler"], gen = "fsr", "fsr"
		if vodkaID(vodka) == "vodka-gtx" {
			gen = "mvfg"
		}
	}
	if p == 1 || lv == 0 && h.Cores > 0 || h.VRAM > 0 && h.VRAM < 7 || h.RAM > 0 && h.RAM < 12 {
		for k, v := range lightLighting {
			m[k] = v
		}
	}
	if p == 1 {
		for k, v := range lightWorld {
			m[k] = v
		}
	}
	if isArc(h) { // low lets the light flash there, and ultra breaks it up
		m["global_illumination_quality"], m["directional_shadow_quality"] = "~medium", "?medium"
	}
	m["frame_generation"] = "off"
	if frameGen && profiles[p].FrameGen {
		m["frame_generator"], m["frame_generation"] = gen, "2x"
	}
	return m
}

// hardwareEnv sets VODKA's thread and memory options for this PC.
func hardwareEnv(h Hardware) map[string]string {
	m := map[string]string{}
	n := h.Cores
	if h.Fast > 0 {
		n = h.Fast
	}
	switch {
	case n <= 4: // also when unknown
		m["LARP_IN_WORLD_PIPELINE_WORKERS"] = "2"
	case n <= 6:
		m["LARP_IN_WORLD_PIPELINE_WORKERS"] = "3"
	case n <= 8:
		m["LARP_IN_WORLD_PIPELINE_WORKERS"] = "4"
	}
	if h.RAM > 0 && h.RAM < 24 { // stop optional copies before Windows starts swapping
		m["LARP_HOST_RAM_FLOOR_MB"] = "768"
		if h.RAM <= 16 {
			m["LARP_HOST_RAM_FLOOR_MB"] = "1536"
		}
	}
	if h.RAM > 0 && h.RAM < 12 { // load shaders as needed, not all at the start
		m["LARP_LAZY_PIPELINES"] = "1"
	}
	return m
}

// frameCap is the frame rate the game itself aims for. V-Sync shows 60 at most, so with one generated
// frame after every real one the game makes 30.
func frameCap(p int, frameGen bool, o Options) string {
	switch {
	case o.Unlock:
		return "1000" // the highest VODKA takes. It ignores 0, which left the cap at 60
	case o.VSync && frameGen && profiles[p].FrameGen:
		return "30"
	case o.VSync && o.Limit > 60:
		return "60"
	case o.Limit > 0:
		return strconv.Itoa(o.Limit)
	}
	return profiles[p].Set["frame_rate"]
}
