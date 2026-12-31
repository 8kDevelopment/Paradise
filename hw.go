package main

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strings"
)

// Hardware is what decides which settings this PC can use.
type Hardware struct {
	CPU     string   `json:"cpu"`
	Cores   int      `json:"cores"`
	RAM     float64  `json:"ram"`
	Commit  float64  `json:"commit"`
	GPU     string   `json:"gpu"`
	Vendor  string   `json:"vendor"` // "nvidia", "amd", "intel" or ""
	VRAM    float64  `json:"vram"`
	Driver  string   `json:"driver"`
	RT      int      `json:"rt"`  // the DXR tier times ten, 0 none, -1 unknown
	HDR     int      `json:"hdr"` // 1 on in Windows, 0 off, -1 unknown
	Bar     int      `json:"bar"` // 1 Resizable BAR works, 0 not, -1 unknown
	HDRNits int      `json:"hdrNits"`
	Windows string   `json:"windows"`
	Probed  bool     `json:"probed"`
	AVX2    bool     `json:"avx2"`
	AVX512  bool     `json:"avx512"`
	Phys    int      `json:"physical"` // cores without the second threads, 0 unknown
	Screens []Screen `json:"screens"`
}

// Screen is a monitor, numbered as Tequila numbers them: the main one first, then from left to right.
type Screen struct {
	N    int  `json:"n"`
	W    int  `json:"w"`
	H    int  `json:"h"`
	Main bool `json:"main"`
}

// tier is the memory class Tequila has rules of its own for: 4, 6, 8 or 10 GB and more.
func (h Hardware) tier() int {
	switch {
	case h.VRAM <= 0:
		return 0
	case h.VRAM < 5:
		return 4
	case h.VRAM < 7:
		return 6
	case h.VRAM < 10:
		return 8
	}
	return 10
}

var x3dRE = regexp.MustCompile(`(?i)\b(5500|5600|5700|5800|7500|7600|7800|7900|7950|9800|9850|9900|9950)X3D\b|\b(7945|9955)HX3D\b`)

// smtOff is true for an X3D processor that shows one thread for each core, although it has two.
func (h Hardware) smtOff() bool { return x3dRE.MatchString(h.CPU) && h.Phys > 1 && h.Phys == h.Cores }

// probe is what the short helper process prints. It asks Direct3D, so its memory is gone when it ends.
type probe struct {
	GPU                  string
	Vendor               uint32
	VRAM                 float64
	RT, HDR, HDRNit, Bar int
}

func (h *Hardware) take(b []byte) bool {
	var p probe
	if json.Unmarshal(b, &p) != nil || p.GPU == "" {
		return false
	}
	h.GPU, h.VRAM, h.RT, h.HDR, h.HDRNits, h.Bar, h.Probed = p.GPU, p.VRAM, p.RT, p.HDR, p.HDRNit, p.Bar, true
	h.Vendor = map[uint32]string{0x10de: "nvidia", 0x1002: "amd", 0x8086: "intel"}[p.Vendor]
	return true
}

func vendorOf(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "nvidia"), strings.Contains(n, "geforce"):
		return "nvidia"
	case strings.Contains(n, "radeon"), strings.Contains(n, "amd"):
		return "amd"
	case strings.Contains(n, "intel"), strings.Contains(n, "arc"):
		return "intel"
	}
	return ""
}

// rtx is the series of an RTX card: 20, 30, 40, 50, or 0.
func (h Hardware) rtx() int {
	if h.Vendor != "nvidia" {
		return 0
	}
	if m := regexp.MustCompile(`(?i)\bRTX\s*([2-9])0[5-9]0\b`).FindStringSubmatch(h.GPU); m != nil {
		return int(m[1][0]-'0') * 10
	}
	if strings.Contains(strings.ToUpper(h.GPU), "RTX") {
		return 1 // a workstation card
	}
	return 0
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

// Feature is one line of the compatibility list.
type Feature struct {
	Name string `json:"name"`
	OK   int    `json:"ok"` // 1 yes, 0 no, 2 needs something first, -1 unknown
	Why  string `json:"why"`
}

// have tells which files of the makers are in Tequila's folder.
func have(dir string) map[string]bool {
	is := func(p ...string) bool { return isFile(filepath.Join(append([]string{dir}, p...)...)) }
	return map[string]bool{
		"agility": is("D3D12", "D3D12Core.dll"), "sdl": is("SDL3.dll"), "dlss": is("dlss", "nvngx_dlss.dll"), "dlss-rr": is("dlss", "nvngx_dlssd.dll"),
		"fsr": is("fsr", "amd_fidelityfx_upscaler_dx12.dll") && is("fsr", "amd_fidelityfx_loader_dx12.dll"), "fsr-fg": is("fsr", "amd_fidelityfx_framegeneration_dx12.dll"),
		"xess": is("xess", "libxess.dll"), "xess-fg": is("xess", "libxess_fg.dll") && is("xess", "libxell.dll"),
		"streamline": is("streamline", "sl.interposer.dll") && is("streamline", "nvngx_dlssg.dll"), "mfg": is("mfg", "MFGUnlocker.dll"), "int8": is("dlss-int8", "dlssg_sm86.dll"),
		"dtx": is("dlssg-to-xefg", optiPlugin), "nr": is("dlss", "nvngx_dlssnr.dll") || is("dlss-nr-compat", "nvngx_dlssnr.dll"), "warp": is("dlss", "nvngx_latewarp.dll"), "optiscaler": optiSources(dir, "nvidia"), "opti-stream": optiStream(dir) != "", "old": dir != "" && olderThan(inspect(dir), "1.1.0"),
	}
}

// Locks say why a value cannot be used on this PC: setting, or + and option, then value ("*" is every value but off), then the reason.
type Locks map[string]map[string]string

func (l Locks) add(key, value, why string) {
	if l[key] == nil {
		l[key] = map[string]string{}
	}
	if l[key][value] == "" {
		l[key][value] = why
	}
}

// why returns the reason a value cannot be used, or "".
func (l Locks) why(key, value string) string {
	if value == "off" || value == usual {
		return ""
	}
	if ownScale(value) && l[key]["0."] != "" {
		return l[key]["0."]
	}
	if w := l[key][value]; w != "" {
		return w
	}
	return l[key]["*"]
}

const getFiles = "Its files are missing. Press Install in Engine, Runtime files."

// locks work out what this card and these files allow.
func locks(h Hardware, files map[string]bool, opt Options) Locks {
	l := Locks{}
	rtx, native := h.rtx(), opt.get("engine") == "native"
	needNV := "Needs an NVIDIA RTX card."
	if h.Vendor != "" && rtx == 0 {
		l.add("upscaler", "dlss", needNV)
		l.add("ray_reconstruction", "*", needNV)
		l.add("beer_rr", "*", needNV)
		l.add("frame_generator", "dlss", needNV)
		l.add("neural_rendering", "*", needNV)
		for _, k := range []string{"+dlss_preset", "+rr_preset", "+dlss_int8", "+mfg_unlocker"} {
			l.add(k, "*", needNV)
		}
	}
	if h.Vendor != "" && h.Vendor != "nvidia" {
		l.add("reflex", "*", "Needs an NVIDIA card.")
		l.add("frame_warp", "*", "Needs an NVIDIA card.")
		if !files["optiscaler"] {
			l.add("+optiscaler", "*", "OptiScaler and dlssg-to-xefg are not in Tequila's folder.")
		} else if !files["opti-stream"] {
			l.add("+optiscaler", "*", "On this card it also needs all files of NVIDIA Streamline. Install them in Engine, Runtime files.")
		}
	}
	if rtx > 0 {
		if !files["dlss"] {
			l.add("upscaler", "dlss", getFiles)
		}
		if !files["dlss-rr"] {
			l.add("ray_reconstruction", "*", getFiles)
			l.add("beer_rr", "*", getFiles)
		}
		if !files["streamline"] {
			l.add("frame_generator", "dlss", getFiles)
		}
		if rtx < 40 && rtx > 1 && !files["mfg"] {
			l.add("frame_generator", "dlss", "DLSS frame generation needs an RTX 40 or 50. Use FSR here.")
		}
		if !files["nr"] {
			l.add("neural_rendering", "*", "Needs NVIDIA's DLSS 5 file nvngx_dlssnr.dll in Tequila's dlss folder. Paradise does not download it.")
		}
		if rtx >= 40 {
			l.add("+dlss_int8", "*", "Only for RTX 20 and 30.")
		} else if !files["int8"] {
			l.add("+dlss_int8", "*", "The DLSS INT8 package is not in Tequila's folder.")
		}
		if rtx >= 50 {
			l.add("+mfg_unlocker", "*", "Your card has 3x and 4x without it.")
		} else if !files["mfg"] {
			l.add("+mfg_unlocker", "*", "MFGUnlocker.dll is not in Tequila's mfg folder.")
		}
	}
	if h.Vendor == "nvidia" {
		if !files["warp"] {
			l.add("frame_warp", "*", "Needs nvngx_latewarp.dll in Tequila's dlss folder. Paradise does not download it.")
		}
		if !files["optiscaler"] {
			l.add("+optiscaler", "*", "OptiScaler and dlssg-to-xefg are not in Tequila's folder.")
		}
	}
	if !files["fsr"] {
		l.add("upscaler", "fsr", getFiles)
	}
	if !files["fsr-fg"] {
		l.add("frame_generator", "fsr", getFiles)
	}
	if !files["xess"] {
		l.add("upscaler", "xess", getFiles)
	}
	if !files["xess-fg"] {
		l.add("frame_generator", "xess", getFiles)
	}
	if h.Vendor != "amd" && h.Vendor != "" {
		for _, k := range []string{"+amd_foliage", "+rdna2_shadows", "+water_sparkles", "+fsr_motion", "fsr4_int8"} {
			l.add(k, "*", "Only for AMD Radeon.")
		}
	}
	if opt.get("optiscaler") != "off" { // both would make the frames, and the game stops
		l.add("+dlss_int8", "*", "Not together with OptiScaler frame generation.")
		l.add("+mfg_unlocker", "*", "Not together with OptiScaler frame generation.")
	} else if opt.get("dlss_int8") != "off" {
		l.add("+optiscaler", "*", "Not together with DLSS INT8.")
	}
	if opt.get("ds_speaker") != "all" {
		l.add("+ds_phone_calls", "*", "Needs DualSense speaker on All.")
	}
	if !native {
		l.add("depth_of_field", "cutscenes", "Only in Native mode.")
	}
	if files["old"] {
		why := "Needs Tequila 1.1.0 or newer. Update it in Engine."
		for _, o := range options {
			if o.Since != "" {
				l.add("+"+o.Key, "!", why)
			}
		}
		l.add("third_person_fov", "!", why)
		l.add("depth_of_field", "cutscenes", why)
		l.add("upscaler_mode", "0.", why)
	}
	if h.RT == 0 {
		why := "Your card has no hardware ray tracing."
		for _, k := range []string{"path_tracing", "rt_directional_shadows", "rt_local_shadows", "rt_lod_light_shadows", "rt_dynamic_shadows", "standalone_rtao", "bvh_quality"} {
			l.add(k, "*", why)
		}
	}
	if h.HDR == 0 {
		l.add("hdr", "*", "HDR is off in Windows, or your screen has none. Turn it on in Windows under Settings, Display.")
	}
	for _, s := range schema.Settings {
		if s.Native && !native {
			l.add(s.Key, "!", "Only in Native mode.")
		}
	}
	for _, o := range options {
		if o.Engine != "" && (o.Engine == "native") != native {
			l.add("+"+o.Key, "!", "Only in "+title(o.Engine)+" mode.")
		}
	}
	return l
}

func title(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// multi says how often each generator can multiply frames on this card. Every other step is locked.
func multi(h Hardware, files map[string]bool, opt Options, generator string) int {
	switch generator {
	case "fsr":
		return 2
	case "xess":
		if h.Vendor == "intel" {
			return 4
		}
		return 2
	}
	switch r := h.rtx(); {
	case r >= 50, r > 0 && files["mfg"] && opt.get("mfg_unlocker") == "on":
		return 4
	case r == 40:
		return 2
	}
	return 0
}

// generatorOf is the frame generator Tequila uses for this choice.
func generatorOf(h Hardware, files map[string]bool, opt Options, v string) string {
	if v != "" && v != usual {
		return v
	}
	if multi(h, files, opt, "dlss") > 0 && files["streamline"] {
		return "dlss"
	}
	return "fsr"
}

// lockSteps adds what depends on the chosen generator.
func (l Locks) lockSteps(h Hardware, files map[string]bool, opt Options, ini Values) {
	g := generatorOf(h, files, opt, ini["frame_generator"])
	most := multi(h, files, opt, g)
	name := map[string]string{"dlss": "DLSS", "fsr": "FSR", "xess": "XeSS"}[g]
	for i, v := range []string{"2x", "3x", "4x"} {
		switch {
		case !files[map[string]string{"dlss": "streamline", "fsr": "fsr-fg", "xess": "xess-fg"}[g]]:
			l.add("frame_generation", v, getFiles)
		case most == 0:
			l.add("frame_generation", v, "DLSS frame generation needs an RTX 40 or 50. Choose FSR as the generator.")
		case i+2 > most:
			l.add("frame_generation", v, name+" makes at most "+string(rune('0'+most))+"x on your card.")
		}
	}
}

// features is the compatibility list on the Engine page.
func features(h Hardware, files map[string]bool, e Engine, g Game, native string, opt Options) (out []Feature) {
	add := func(name string, ok int, why string) { out = append(out, Feature{name, ok, why}) }
	yes := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	switch {
	case h.RT < 0:
		add("Ray tracing (DXR)", -1, "Not checked yet")
	case h.RT == 0:
		add("Ray tracing (DXR)", 0, "Your card has none, and Tequila needs it")
	default:
		add("Ray tracing (DXR)", 1, "Tier "+string(rune('0'+h.RT/10))+"."+string(rune('0'+h.RT%10)))
	}
	add("Path tracing", yes(h.RT >= 11 && opt.get("engine") == "native"), map[bool]string{true: "Ready in Native mode", false: "Needs Native mode and DXR 1.1"}[h.RT >= 11 && opt.get("engine") == "native"])
	rt := h.rtx()
	file := func(name string, card bool, f, no string) {
		switch {
		case !card:
			add(name, 0, no)
		case !files[f]:
			add(name, 2, "Install its files first")
		default:
			add(name, 1, "Ready")
		}
	}
	file("DLSS", rt > 0, "dlss", "Needs an NVIDIA RTX card")
	file("DLSS Ray Reconstruction", rt > 0, "dlss-rr", "Needs an NVIDIA RTX card")
	if n := multi(h, files, opt, "dlss"); n > 0 {
		file("DLSS frame generation up to "+string(rune('0'+n))+"x", true, "streamline", "")
	} else {
		add("DLSS frame generation", 0, "Needs an RTX 40 or 50")
	}
	file("NVIDIA Reflex", h.Vendor == "nvidia", "streamline", "Needs an NVIDIA card")
	file("DLSS 5 Neural Rendering", rt > 0, "nr", "Needs an NVIDIA RTX card")
	if last := &out[len(out)-1]; last.OK == 2 {
		last.Why = "NVIDIA's file is not in the dlss folder"
	}
	file("FSR", true, "fsr", "")
	file("FSR frame generation 2x", true, "fsr-fg", "")
	file("XeSS", true, "xess", "")
	file("XeSS frame generation up to "+string(rune('0'+multi(h, files, opt, "xess")))+"x", true, "xess-fg", "")
	file("OptiScaler with XeSS frames up to 6x", true, "optiscaler", "")
	if last := &out[len(out)-1]; last.OK == 2 {
		last.Why = "Not in Tequila's folder"
	}
	switch h.HDR {
	case 1:
		add("HDR", 1, "On in Windows")
	case 0:
		add("HDR", 2, "Off in Windows, or your screen has none")
	default:
		add("HDR", -1, "Not checked yet")
	}
	switch {
	case !e.OK || !e.Native:
		add("Native mode", 0, "Files of Tequila are missing")
	case !g.OK:
		add("Native mode", -1, "Choose the game first")
	case h.Bar == 0:
		add("Native mode", 0, "Resizable BAR is off, and Native needs it")
	case native == "yes":
		add("Native mode", 1, "Your game version fits (1.0.2.1)")
	case native == "no":
		add("Native mode", 0, "Your game is another version. Native needs 1.0.2.1")
	default:
		add("Native mode", -1, "Press Test connection to check your game version")
	}
	add("AVX-512", map[bool]int{true: 1, false: -1}[h.AVX512], map[bool]string{true: "Ready", false: "AVX2"}[h.AVX512])
	if t := h.tier(); t > 0 {
		add("Video memory class", 1, fmt.Sprintf("%d GB", t)+map[bool]string{true: "+"}[t == 10])
	}
	add("Classic mode", yes(e.OK && e.Classic), map[bool]string{true: "Ready", false: "Files of Tequila are missing"}[e.OK && e.Classic])
	return
}

// noBar is what a player is told whose PC cannot run Native because of that.
const noBar = "Native needs Resizable BAR, and it does not work on this PC. Turn on Above 4G Decoding and Resizable BAR in the BIOS and turn CSM off. Some older mainboards and processors cannot do it. Until then Classic runs."

// gameBuild is the game version Native is made for.
const gameBuild = "b99f876b74d4a77f03af5f878223b27bd647b5c35a79d5decd9f716504239e93"
