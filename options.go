package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Option is one launch option of Tequila. This table is the only place an option is described: the pages
// draw it, and launchEnv gives it to the engine. An option without an effect fails the tests.
type Option struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	About   string   `json:"about"`
	Page    string   `json:"page"`
	Group   string   `json:"group"`
	Default string   `json:"def"`
	Choices []string `json:"choices"` // empty: a number between Min and Max, or "auto". With both, a number is taken too
	Min     int      `json:"min"`
	Max     int      `json:"max"`
	Unit    string   `json:"unit"`
	Engine  string   `json:"engine"` // only this version reads it
	Since   string   `json:"since"`  // the first Tequila that knows it
}

var onOff = []string{"on", "off"}

var options = []Option{
	{Key: "engine", Label: "Engine mode", Page: "engine", Group: "Mode", Default: "classic", Choices: []string{"native", "classic"},
		About: "Native makes a Windows program from your own game and runs that. Classic runs the console version and translates it while you play."},
	{Key: "console", Label: "Console profile", Page: "play", Group: "Start", Default: "auto", Choices: []string{"auto", "series-s", "series-x"},
		About: "How much memory the game may use for textures. Auto takes Series X from 11 GB of video memory."},
	{Key: "skip_intro", Label: "Skip intro", Page: "play", Group: "Start", Default: "on", Choices: onOff, About: "Goes straight to the menu."},
	{Key: "fast_startup", Label: "Fast startup", Page: "play", Group: "Start", Default: "on", Choices: onOff, Engine: "native", About: "Loads parts of the game while the first screens are shown."},
	{Key: "lazy_pipelines", Label: "Quick shader start", Page: "play", Group: "Start", Default: "auto", Choices: []string{"auto", "on", "off"}, Engine: "classic", About: "On prepares only what was drawn before: it starts sooner, but can stop for some seconds in new places. Auto does this until the shaders are prepared."},
	{Key: "hide_banner", Label: "Hide the compiling bar", Page: "play", Group: "Start", Default: "off", Choices: onOff, About: "Hides the \"Compiling pipelines\" bar in the game."},
	{Key: "overlay", Label: "Performance overlay", Page: "play", Group: "Start", Default: "off", Choices: onOff, About: "Shows FPS and frame times in the game."},
	{Key: "mods", Label: "Load mods", Page: "play", Group: "Start", Default: "on", Choices: onOff, About: "Off starts the game without any mod. Your mods stay installed."},

	{Key: "frame_cap", Label: "Total FPS cap", Page: "graphics", Group: "Display", Default: "off", Choices: []string{"off", "auto", "30", "60", "90", "120", "144", "165", "180", "240"}, Min: 10, Max: 1000,
		About: "Counts generated frames too. Auto stays just under your screen's refresh rate. You can also choose any number from 10 to 1000."},
	{Key: "vsync", Label: "V-Sync", Page: "graphics", Group: "Display", Default: "off", Choices: onOff, About: "No tearing, but more input delay."},
	{Key: "tearing", Label: "Allow tearing", Page: "graphics", Group: "Display", Default: "on", Choices: onOff, About: "Shows each frame at once. Needed for G-Sync and FreeSync without V-Sync."},
	{Key: "resolution", Label: "Output resolution", Page: "graphics", Group: "Display", Default: "default", About: "Auto takes the largest size of the game that your screen can show. You can also type your own, such as 3440x1440."},
	{Key: "display", Label: "Monitor", Page: "graphics", Group: "Display", Default: "default", Choices: append([]string{"default"}, numbers(1, 16)...), About: "The monitor the game opens on."},
	{Key: "ultrawide", Label: "Ultrawide fix", Page: "graphics", Group: "Display", Default: "off", Choices: onOff, About: "Widens the view on 21:9, 32:10 and 32:9 screens instead of cutting it."},

	{Key: "dlss_preset", Label: "DLSS model preset", Page: "graphics", Group: "Upscaling", Default: "default", Choices: []string{"default", "O", "N", "M", "L", "K", "J", "E", "D", "C", "B", "A"}, About: "Which DLSS model makes the picture. Default lets Tequila choose."},
	{Key: "rr_preset", Label: "Ray Reconstruction model", Page: "graphics", Group: "Ray tracing", Default: "default", Choices: []string{"default", "D", "E", "F"}, About: "Which Ray Reconstruction model is used. Default is model D, with the least ghosting behind cars."},
	{Key: "dlss_int8", Label: "DLSS INT8 for RTX 20 and 30", Page: "graphics", Group: "Upscaling", Default: "off", Choices: []string{"off", "auto-precision", "auto-performance", "m-int8", "m-perf", "l-int8", "l-perf"}, Engine: "classic",
		About: "A lighter DLSS model for older RTX cards. Works only when you have put the DLSS INT8 package in Tequila's dlss-int8 folder yourself."},
	{Key: "mfg_unlocker", Label: "Use MFG Unlocker", Page: "graphics", Group: "Frame generation", Default: "off", Choices: onOff,
		About: "For 3x and 4x on RTX 20, 30 and 40. Works only when you have put MFGUnlocker.dll in Tequila's mfg folder yourself."},
	{Key: "optiscaler", Label: "OptiScaler frame generation", Page: "graphics", Group: "Frame generation", Default: "off", Choices: []string{"off", "2x", "3x", "4x", "5x", "6x"},
		About: "Experimental. XeSS frames through OptiScaler and dlssg-to-xefg (build 37), on NVIDIA, AMD and Intel. Works only when both are in Tequila's folder. Turns DLSS INT8 and MFG Unlocker off while it is on."},
	{Key: "fg_fill_gaps", Label: "Fill gaps at camera cuts", Page: "graphics", Group: "Frame generation", Default: "off", Choices: onOff, Engine: "native", Since: "1.1.0",
		About: "Experimental, for DLSS frame generation. Shows the last picture once more when a frame comes late. Turn it off if the game hitches regularly."},
	{Key: "fg_camera", Label: "Frame generation camera", Page: "graphics", Group: "Frame generation", Default: "real", Choices: []string{"real", "projection"}, About: "Projection can help when generated frames wobble."},

	{Key: "mip_bias", Label: "Texture sharpness mode", Page: "graphics", Group: "Textures", Default: "stable", Choices: []string{"stable", "auto-soft", "auto", "off"}, Engine: "classic", About: "How fine textures are chosen while upscaling. Stable flickers least."},
	{Key: "sharp_shadows", Label: "Sharp shadows", Page: "graphics", Group: "Shadows", Default: "off", Choices: onOff, About: "Sharper sun shadows, and sharper lamp shadows at night."},
	{Key: "rr_water", Label: "Water in Ray Reconstruction", Page: "graphics", Group: "Ray tracing", Default: "off", Choices: onOff, Since: "1.1.0",
		About: "Can calm water that flickers at night. Only with Ray Reconstruction. Not tested in Classic."},
	{Key: "fine_hair", Label: "Finer hair", Page: "graphics", Group: "Textures", Default: "on", Choices: onOff, Engine: "native", Since: "1.1.0",
		About: "Thinner hair with less blur close up, with DLSS or DLAA. A change makes two shaders again at the next start."},
	{Key: "console_detail", Label: "Console-level detail", Page: "graphics", Group: "Textures", Default: "off", Choices: onOff, Engine: "native", Since: "1.1.0",
		About: "On draws and loads only as far and as fine as a console. That is lighter for your PC."},
	{Key: "steady_light", Label: "Steady indirect light", Page: "graphics", Group: "Ray tracing", Default: "off", Choices: onOff, Engine: "native", About: "Less flicker in light from other surfaces."},
	{Key: "rt_far_objects", Label: "Far objects in reflections", Page: "graphics", Group: "Ray tracing", Default: "off", Choices: onOff, Engine: "native", About: "Cars and people show in ray-traced reflections from farther away."},
	{Key: "fog_filter", Label: "Fog and smoke filter", Page: "graphics", Group: "Effects", Default: "default", Choices: []string{"default", "on", "off"}, Engine: "native", About: "Smooths fog and smoke. Default follows the menu in the game."},
	{Key: "weather_fix", Label: "Weather fix", Page: "graphics", Group: "Effects", Default: "on", Choices: onOff, About: "Correct rain and changing weather."},
	{Key: "rain_barriers", Label: "Rain barriers", Page: "graphics", Group: "Effects", Default: "auto", Choices: []string{"auto", "off"}, Engine: "classic", About: "Leave on Auto, unless rain costs you many FPS."},
	{Key: "amd_foliage", Label: "Radeon foliage fix", Page: "graphics", Group: "Foliage", Default: "off", Choices: onOff, About: "Fewer dark, jagged outlines around trees. Made for RX 6000, experimental on RX 7000 and 9000. A change can make shaders again. Turn it off if the driver crashes."},
	{Key: "rdna2_shadows", Label: "Radeon shadow fix", Page: "graphics", Group: "Shadows", Default: "on", Choices: onOff, Engine: "native", About: "Correct ray-traced shadows on Radeon RX 6000 to 9000."},
	{Key: "water_sparkles", Label: "Radeon water fix", Page: "graphics", Group: "Effects", Default: "off", Choices: onOff, Engine: "native", About: "Removes sparkles on water on Radeon. Turns async compute off, which can cost FPS."},
	{Key: "fsr_motion", Label: "Better FSR motion", Page: "graphics", Group: "Frame generation", Default: "off", Choices: onOff, Engine: "native", About: "Experimental. Cleaner FSR frame generation on Radeon."},

	{Key: "stream_budget", Label: "Texture memory for the game", Page: "engine", Group: "Memory", Default: "auto", Min: 512, Max: 32768, Unit: "MB", About: "Auto fits most cards. Too much makes the game stutter or stop."},
	{Key: "card_budget", Label: "Video memory limit", Page: "engine", Group: "Memory", Default: "auto", Min: 2048, Max: 49152, Unit: "MB", About: "The most video memory Tequila uses. For PCs that record or stream while playing."},
	{Key: "kept_mips", Label: "Texture cache in video memory", Page: "engine", Group: "Memory", Default: "auto", Min: 0, Max: 8192, Unit: "MB", Engine: "classic", About: "Auto on 8 to 12 GB cards. Up to 2048 MB on 16 GB and more."},
	{Key: "texture_policy", Label: "Texture loading", Page: "engine", Group: "Memory", Default: "auto", Choices: []string{"auto", "vram", "full"}, Engine: "classic", About: "VRAM keeps textures within the memory of your card. Full always loads all of them."},
	{Key: "dstorage_cache", Label: "Texture cache on the drive", Page: "engine", Group: "Memory", Default: "auto", Min: 0, Max: 512, Unit: "GB", About: "Unpacked textures are kept for faster loading. 0 keeps none."},
	{Key: "memory_governor", Label: "Aggressive memory governor", Page: "engine", Group: "Memory", Default: "off", Choices: onOff, Engine: "native", Since: "1.1.0",
		About: "Frees unused textures early. Try it when the game stutters because video memory runs short, most likely with 6 or 8 GB."},
	{Key: "smooth_turns", Label: "Extra smoothing when turning", Page: "engine", Group: "Memory", Default: "off", Choices: onOff, Engine: "native", Since: "1.1.0",
		About: "Spreads texture work over more frames when the camera turns fast. Textures may get sharp a little later."},
	{Key: "workers", Label: "Drawing threads", Page: "engine", Group: "Scheduling", Default: "auto", Choices: []string{"auto", "5", "6", "7", "8"}, About: "How many processor threads prepare the picture. More than 5 turns the game's async compute off."},
	{Key: "async_compute", Label: "Async compute", Page: "engine", Group: "Scheduling", Default: "on", Choices: onOff, About: "Lets the graphics card overlap work."},
	{Key: "quad_prewarm", Label: "Prepare shaders ahead", Page: "engine", Group: "Shaders", Default: "auto", Choices: []string{"auto", "on", "off"}, Engine: "classic", About: "Less stutter, but needs much memory. Auto turns it on from 40 GB of RAM."},
	{Key: "prepare_mode", Label: "Shader preparation", Page: "engine", Group: "Shaders", Default: "fast", Choices: []string{"fast", "balanced", "full"}, Engine: "classic", About: "Fast translates the shaders. Balanced and Full also build pipelines, which takes longer and stutters less."},

	{Key: "keyboard_mouse", Label: "Keyboard and mouse", Page: "settings", Group: "Input", Default: "on", Choices: onOff, About: "Off leaves the game to controllers."},
	{Key: "pad_chord", Label: "Controller menu buttons", Page: "settings", Group: "Input", Default: "off", Choices: []string{"off", "LB+RB", "LS+RS", "View+Menu"}, Engine: "native", About: "Opens Tequila's menu with a controller."},
	{Key: "ds_triggers", Label: "DualSense triggers", Page: "settings", Group: "Input", Default: "on", Choices: onOff, About: "Adaptive triggers. Steam Input has to be off for this controller."},
	{Key: "ds_strength", Label: "Trigger strength", Page: "settings", Group: "Input", Default: "strong", Choices: []string{"strong", "medium", "weak", "off"}, About: "How hard the DualSense triggers push back."},
	{Key: "ds_haptics", Label: "DualSense vibration", Page: "settings", Group: "Input", Default: "on", Choices: onOff, About: "Fine vibration, best over USB."},
	{Key: "ds_gain", Label: "Vibration strength", Page: "settings", Group: "Input", Default: "auto", Min: -24, Max: 24, Unit: "dB", About: "0 is the usual strength."},
	{Key: "ds_speaker", Label: "DualSense speaker", Page: "settings", Group: "Input", Default: "off", Choices: []string{"off", "police", "all"}, About: "Police plays only the police radio on the controller."},
	{Key: "ds_phone_calls", Label: "Phone calls on the controller", Page: "settings", Group: "Input", Default: "off", Choices: onOff, Engine: "native", Since: "1.1.0", About: "Plays the voices of calls on the DualSense speaker. Needs DualSense speaker on All."},
	{Key: "ds_feel", Label: "PS5 trigger feel", Page: "settings", Group: "Input", Default: "auto", Choices: []string{"auto", "on", "off"}, About: "Triggers as on the PS5."},
	{Key: "ds_lightbar", Label: "DualSense light bar", Page: "settings", Group: "Input", Default: "dynamic", Choices: []string{"dynamic", "off", "blue", "red", "amber", "magenta", "white"}, About: "Dynamic follows the game, such as police lights."},
	{Key: "xbox_triggers", Label: "Xbox trigger vibration", Page: "settings", Group: "Input", Default: "on", Choices: onOff, About: "The small motors in the triggers."},
	{Key: "trophies", Label: "Trophies", Page: "settings", Group: "In the game", Default: "on", Choices: onOff, About: "Keeps your trophies on this PC and shows them."},
}

var optionOf = func() map[string]*Option {
	m := map[string]*Option{}
	for i := range options {
		m[options[i].Key] = &options[i]
	}
	return m
}()

func numbers(a, b int) (s []string) {
	for ; a <= b; a++ {
		s = append(s, strconv.Itoa(a))
	}
	return
}

var sizeRE = regexp.MustCompile(`^([1-9]\d{2,3})x([1-9]\d{2,3})$`)

// valid tells whether Tequila takes this value.
func (o *Option) valid(v string) bool {
	if v == o.Default {
		return true
	}
	if o.Key == "resolution" {
		m := sizeRE.FindStringSubmatch(v)
		if m == nil {
			return false
		}
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		return w >= 640 && w <= 7680 && h >= 360 && h <= 4320 && w%2 == 0 && h%2 == 0
	}
	if len(o.Choices) > 0 {
		for _, c := range o.Choices {
			if c == v {
				return true
			}
		}
		if o.Max == 0 {
			return false
		}
	}
	n, err := strconv.Atoi(v)
	return err == nil && strconv.Itoa(n) == v && n >= o.Min && n <= o.Max
}

type Options map[string]string

func (o Options) get(k string) string {
	d := optionOf[k]
	if v, ok := o[k]; ok && d.valid(v) {
		return v
	}
	return d.Default
}

// ---- what the engine is started with ----

// Launch is all that decides a start.
type Launch struct {
	Dir, Game, Data, Cache, Logs string
	Opt                          Options
	Ini                          Values // the settings as they are now
	HW                           Hardware
	Lang                         string
	Join                         bool // a server was chosen in ParadiseMP
	Prepared                     bool // the Classic shaders are made
	Lost                         bool // the last game lost the graphics card
	Bindings                     string
	Old                          bool   // Tequila is older than 1.1.0
	Chosen                       string // the resolution chosen in the game's own menu
}

func (l Launch) native() bool { return l.Opt.get("engine") == "native" }

func (l Launch) console() string {
	if c := l.Opt.get("console"); c != "auto" {
		return c
	}
	if l.HW.VRAM >= 11 {
		return "series-x"
	}
	return "series-s"
}

// budget is the texture memory to ask for. More than two thirds of a small card is left out, as Tequila does.
func (l Launch) budget() string {
	v := l.Opt.get("stream_budget")
	if n, _ := strconv.Atoi(v); n > 0 && l.HW.VRAM >= 3.5 && l.HW.VRAM < 10 && float64(n) > l.HW.VRAM*1024*2/3 {
		return "auto"
	}
	return v
}

// args are the words after tequila.exe that start the game.
func (l Launch) args() []string {
	a := []string{"run", l.Game, "--execute", "--console", l.console()}
	if v := l.budget(); v != "auto" {
		a = append(a, "--stream-budget", v)
	}
	if v := l.Opt.get("card_budget"); v != "auto" {
		a = append(a, "--card-budget", v)
	}
	a = append(a, "--")
	if l.Opt.get("skip_intro") == "on" {
		a = append(a, "-skipToIIS")
	}
	return a
}

// shaderArgs prepare the shaders without starting the game.
func (l Launch) shaderArgs() []string {
	a := []string{"prepare-shaders", filepath.Dir(l.Game)}
	switch {
	case l.native():
		a = append(a, "--native")
	case l.Opt.get("prepare_mode") == "balanced":
		a = append(a, "--prepare-mode", "balanced")
	case l.Opt.get("prepare_mode") == "full":
		a = append(a, "--pipelines")
	}
	return a
}

// overlayTheme gives Tequila's menu in the game the colors of Paradise. Its second color, "warn", is the end of every gradient.
const overlayTheme = "obsidian;bg=#07080d;bg-elevated=#10111f;surface=#191b2f;surface-hover=#262a4a;border=#2a2e4c;border-strong=#6d5cf0;fg=#f4f5fb;fg-muted=#b4b9d2;fg-subtle=#7f86a6;accent=#8b5cf6;accent-fg=#ffffff;ok=#7dd8f0;warn=#3b82f6;danger=#fb7185"

func (l Launch) fgx() string { // how often XeSS frame generation multiplies, or ""
	if l.Ini["frame_generator"] == "xess" {
		switch v := l.Ini["frame_generation"]; v {
		case "2x", "3x", "4x":
			return v[:1]
		}
	}
	return ""
}

// vars are the variables for Tequila. Shaders are prepared with the part that changes them.
func (l Launch) vars(shaders bool) map[string]string {
	o := func(k string) string { return l.Opt.get(k) }
	on := func(k string) bool { return o(k) == "on" }
	bit := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	native, now := l.native(), !l.Old
	v := map[string]string{
		"LARP_LOG": "info", "NO_COLOR": "1", "LARP_GAME_DIR": filepath.Dir(l.Game), "LARP_CACHE_DIR": l.Cache, "LARP_DATA_DIR": l.Data,
	}
	if shaders && native || !shaders {
		v["LARP_ENGINE"] = o("engine")
		v["LARP_OVERLAY_THEME"] = overlayTheme
	}
	if native {
		v["LARP_STEADY_INDIRECT_LIGHT"] = bit(on("steady_light"))
		if !on("rdna2_shadows") {
			v["LARP_RDNA2_BENT_CONES"], v["LARP_RDNA2_NIGHT_SHADOWS"] = "0", "0"
		}
		if now && !on("memory_governor") {
			v["LARP_MEMORY_GOVERNOR"] = "watch" // not 0: it still has to find memory that Windows keeps off the card
		}
		if now && on("smooth_turns") {
			v["LARP_PC_TURN_SMOOTH"] = "1" // never 0: that has no end to waiting
		}
		if now && !on("fine_hair") {
			v["LARP_PC_RENDER_HAIR"] = "0"
		}
	}
	if now && on("rr_water") {
		v["LARP_RR_WATER"] = "1"
	}
	if on("amd_foliage") && (now || !native) {
		v["LARP_KILLS_GO_ON"] = "all"
	}
	if shaders && native {
		if on("water_sparkles") {
			v["LARP_ASYNC_COMPUTE"] = "0"
		}
	} else {
		v["LARP_SHADER_REPLACE"] = filepath.Join(l.Dir, "shader-replace")
		if !shaders || o("prepare_mode") == "balanced" {
			l.pictureVars(v)
		}
	}
	if native {
		v["LARP_CONSOLE"] = l.console()
		if b := l.budget(); b != "auto" {
			v["LARP_STREAM_BUDGET_MB"] = b
		}
		if b := o("card_budget"); b != "auto" {
			v["LARP_CARD_BUDGET_MB"] = b
		}
		if on("skip_intro") && l.Ini["skip_intro"] != "all" {
			v["LARP_SKIP_INTRO"] = "on"
		}
		if c := o("pad_chord"); c != "off" {
			v["LARP_PAD_MENU_CHORD"] = c
		}
		if !on("fast_startup") {
			v["LARP_FAST_STARTUP"] = "0"
		}
		v["LARP_LOG_FILE"] = filepath.Join(l.Logs, "tequila.log")
	}
	if shaders {
		return v
	}
	if native {
		if f := o("fog_filter"); f != "default" {
			v["LARP_FOG_FILTER"] = bit(f == "on")
		}
		v["LARP_RT_FAR_OBJECTS"] = bit(on("rt_far_objects"))
		if on("fsr_motion") {
			v["LARP_FSR_FG_MOTION"] = "1"
		}
		if now && on("console_detail") {
			for _, k := range consoleDetail {
				v[k] = "0"
			}
		}
		if now && on("fg_fill_gaps") {
			v["LARP_PC_FG_FILL_GAPS"] = "1"
		}
		if now && on("ds_phone_calls") && o("ds_speaker") == "all" {
			v["LARP_DS_PHONE_CALLS"] = "1"
		}
	}
	if l.Bindings != "" {
		v["LARP_MNK_BINDINGS"] = l.Bindings
	}
	if l.Lang != "" {
		v["LARP_LANGUAGE"] = l.Lang
	}
	if o("fg_camera") == "projection" {
		v["LARP_FG_CAMERA"] = "projection"
	}
	if c := o("frame_cap"); c != "off" {
		v["LARP_FRAME_CAP"] = c
	}
	if d := o("display"); d != "default" {
		v["LARP_DISPLAY"] = d
	}
	v["LARP_SUBRENDER_WORKERS"] = o("workers")
	v["LARP_LAZY_PIPELINES"] = bit(on("lazy_pipelines") || o("lazy_pipelines") == "auto" && !l.Prepared)
	v["LARP_PERF_OVERLAY"] = bit(on("overlay"))
	if on("hide_banner") {
		v["LARP_HIDE_PIPELINE_BANNER"] = "1"
	}
	if on("sharp_shadows") {
		v["LARP_SHADOW_FIX"] = "1"
	}
	if on("trophies") {
		v["LARP_ACHIEVEMENTS"] = "1"
	}
	if !on("keyboard_mouse") {
		v["LARP_MNK"] = "0"
	}
	if !on("tearing") {
		v["LARP_NO_TEARING"] = "1"
	}
	if on("vsync") {
		v["LARP_VSYNC"] = "1"
	}
	if !on("async_compute") || native && on("water_sparkles") {
		v["LARP_ASYNC_COMPUTE"] = "0"
	}
	v["LARP_WEATHER_FIX"] = bit(on("weather_fix"))
	if !on("ds_triggers") {
		v["LARP_DS_TRIGGERS"] = "0"
	}
	if !on("ds_haptics") {
		v["LARP_DS_HAPTICS"] = "0"
	}
	v["LARP_DS_SPEAKER"] = map[string]string{"off": "0", "all": "1", "police": "police"}[o("ds_speaker")]
	if f := o("ds_feel"); f != "auto" {
		v["LARP_DS_PS5_FEEL"] = f
	}
	if g := o("ds_gain"); g != "auto" {
		v["LARP_HAPTICS_GAIN_DB"] = g
	}
	v["LARP_DS_TRIGGER_STRENGTH"] = o("ds_strength")
	if c := o("ds_lightbar"); c != "dynamic" {
		v["LARP_DS_LIGHTBAR"] = c
	}
	if !on("xbox_triggers") {
		v["LARP_IMPULSE_TRIGGERS"] = "0"
	}
	if k := o("kept_mips"); k != "auto" {
		v["LARP_KEPT_MIPS_MB"] = k
	}
	if p := o("texture_policy"); p != "auto" {
		v["LARP_TEXTURE_POLICY"] = p
	}
	v["LARP_QUAD_PREWARM"] = bit(on("quad_prewarm") || o("quad_prewarm") == "auto" && l.HW.RAM >= 40)
	if o("rain_barriers") == "off" {
		v["LARP_RAIN_BARRIERS"] = "off"
	}
	if c := o("dstorage_cache"); c != "auto" {
		v["LARP_DSTORAGE_CACHE_GB"] = c
	}
	if !on("mods") {
		v["LARP_NO_MODS"] = "1"
	}
	if trueKeys(filepath.Dir(l.Game)) {
		v["LARP_MOUSE_RAW_THREAD"] = "0"
	}
	if l.Lost {
		v["LARP_D3D12_DRED"] = "hw"
		if native {
			v["LARP_D3D12_DRED"] = "faults"
		}
	}
	if l.Join {
		v["SIXM_LAUNCH_JOIN"] = "1"
	}
	return v
}

// consoleDetail is what Native draws finer or farther than a console does.
var consoleDetail = strings.Fields("LARP_MODEL_DETAIL LARP_PEOPLE_DETAIL LARP_TEXTURE_DISTANCE LARP_TEXTURES_AT_SPEED LARP_RT_TREE_DISTANCE LARP_TREE_CHANGE LARP_TREE_FADE LARP_TREE_FAR_FADE LARP_LOD_GRADIENT LARP_FADE_IN")

// gameSizes are the sizes the game has itself, the largest first.
var gameSizes = [][2]int{{3840, 2160}, {2560, 1440}, {1920, 1080}, {1664, 936}, {1280, 720}}

// screen is the one the game starts on. Only Native can be told another than the main one.
func (l Launch) screen() (w, h int) {
	n, _ := strconv.Atoi(l.Opt.get("display"))
	for _, s := range l.HW.Screens {
		if s.Main && w == 0 || l.native() && s.N == n {
			w, h = s.W, s.H
		}
	}
	return
}

// autoSize is the largest size of the game that fits the screen, at most that of the console profile. It is
// empty when nothing has to be said: the game starts at that size by itself, or the player chose one.
func (l Launch) autoSize() string {
	w, h := l.screen()
	if l.Opt.get("resolution") != "default" || l.Opt.get("ultrawide") == "on" || l.Chosen != "" || w == 0 || h == 0 {
		return ""
	}
	most := 1920
	if l.console() == "series-x" {
		most = 3840
	}
	for i, s := range gameSizes {
		if s[0] <= most && (s[0] <= w && s[1] <= h || i == len(gameSizes)-1) {
			if s[0] == most {
				return ""
			}
			return fmt.Sprintf("%dx%d", s[0], s[1])
		}
	}
	return ""
}

// outSize is the size the game starts at, for the page.
func (l Launch) outSize() string {
	if r := l.Opt.get("resolution"); r != "default" {
		return r
	}
	if l.Opt.get("ultrawide") == "on" {
		if w, h := l.screen(); w > 0 {
			return fmt.Sprintf("%dx%d", w, h)
		}
	}
	if l.console() == "series-x" {
		return first(l.Chosen, l.autoSize(), "3840x2160")
	}
	return first(l.Chosen, l.autoSize(), "1920x1080")
}

// pictureVars name the makers' files and what changes the shaders.
func (l Launch) pictureVars(v map[string]string) {
	o := func(k string) string { return l.Opt.get(k) }
	v["LARP_DLSS_PATH"] = filepath.Join(l.Dir, "dlss")
	v["LARP_FSR_PATH"] = filepath.Join(l.Dir, "fsr")
	v["LARP_XESS_PATH"] = filepath.Join(l.Dir, "xess")
	stream := filepath.Join(l.Dir, "streamline")
	if isFile(filepath.Join(stream, "sl.interposer.dll")) {
		v["LARP_STREAMLINE_DIR"] = stream
	}
	x := l.fgx()
	opti := o("optiscaler") != "off" && optiSources(l.Dir, l.HW.Vendor)
	if opti {
		v["LARP_OPTISCALER_XEFG"], v["LARP_OPTISCALER_XEFG_MULT"] = "1", o("optiscaler")[:1]
		if l.native() && !l.Old {
			v["LARP_NATIVE_STREAMLINE"] = "0"
		}
	} else if x != "" {
		v["LARP_XESS_FG"] = x
	} else if p := filepath.Join(l.Dir, "mfg", "MFGUnlocker.dll"); o("mfg_unlocker") == "on" && isFile(p) && v["LARP_STREAMLINE_DIR"] != "" {
		v["LARP_MFG_UNLOCKER"] = p
	}
	if r := o("resolution"); r != "default" {
		v["LARP_RESOLUTION"] = r
	} else if r = l.autoSize(); r != "" {
		v["LARP_RESOLUTION"] = r
	}
	if s := l.Ini["upscaler_mode"]; !l.native() && ownScale(s) { // Classic reads only the named steps from the file
		v["LARP_UPSCALER_SCALE"] = s
	}
	if p := o("dlss_preset"); p != "default" {
		v["LARP_DLSS_PRESET"] = p
	}
	if p := o("rr_preset"); p != "default" {
		v["LARP_DLSS_RR_PRESET"], v["LARP_RR_PRESET"] = p, p
	}
	if p, dir := o("dlss_int8"), filepath.Join(l.Dir, "dlss-int8"); p != "off" && !opti && !l.native() && isFile(filepath.Join(dir, "dlssg_sm86.dll")) {
		v["LARP_DLSS_INT8"], v["LARP_DLSS_INT8_DIR"] = p, dir
	}
	v["LARP_RT"] = "hardware"
	v["LARP_MIP_BIAS"] = o("mip_bias")
	if o("ultrawide") == "on" {
		v["LARP_ULTRAWIDE"] = "1"
	}
}

// trueKeys tells whether the TrueKeys mod is in the game's folder. It reads the mouse itself.
func trueKeys(dir string) bool {
	old, e1 := os.ReadFile(filepath.Join(dir, "amd_fidelityfx_loader_xbox_original.dll"))
	now, e2 := os.ReadFile(filepath.Join(dir, "amd_fidelityfx_loader_xbox.dll"))
	return e1 == nil && e2 == nil && !bytes.Equal(old, now) && bytes.Contains(bytes.ToLower(now), []byte("truekeys"))
}

// managed are the variables a start decides itself, so an old one from Windows cannot change it.
var managed = strings.Fields(`LARP_ENGINE LARP_LOG LARP_GAME_DIR LARP_CACHE_DIR LARP_SHADER_REPLACE LARP_DATA_DIR LARP_DLSS_PATH LARP_FSR_PATH
LARP_XESS_PATH LARP_STREAMLINE_DIR LARP_MNK LARP_MNK_BINDINGS LARP_OVERLAY_THEME LARP_XESS_FG LARP_MFG_UNLOCKER LARP_XEMFG LARP_OPTISCALER_XEFG
LARP_OPTISCALER_XEFG_MULT LARP_FG_CAMERA LARP_FRAME_CAP LARP_DISPLAY LARP_DLSS_PRESET LARP_DLSS_RR_PRESET LARP_RR_PRESET LARP_DLSS_INT8 LARP_DLSS_INT8_DIR
LARP_DLSS_INT8_FG_ENGINE LARP_OWNED LARP_RT LARP_RR_FORCE LARP_FOG_FILTER LARP_FORCE_RT LARP_SUBRENDER_WORKERS LARP_LAZY_PIPELINES LARP_PERF_OVERLAY
LARP_HIDE_PIPELINE_BANNER LARP_ACHIEVEMENTS LARP_ACHIEVEMENT_SIZE LARP_ACHIEVEMENT_PLACE LARP_ACHIEVEMENT_VOLUME LARP_ULTRAWIDE LARP_NO_TEARING LARP_VSYNC
LARP_ASYNC_COMPUTE LARP_WEATHER_FIX LARP_STEADY_INDIRECT_LIGHT LARP_RT_FAR_OBJECTS LARP_SHADOW_FIX LARP_PAD_MENU_CHORD LARP_DS_TRIGGERS LARP_DS_HAPTICS
LARP_HAPTICS_GAIN_DB LARP_HAPTICS_LOG LARP_DS_SPEAKER LARP_DS_SPEAKER_GAIN_DB LARP_DS_POLICE_RADIO LARP_DS_PS5_FEEL LARP_DS_TRIGGER_STRENGTH LARP_DS_LIGHTBAR
LARP_XBOX_LED LARP_IMPULSE_TRIGGERS LARP_MIP_BIAS LARP_KEPT_MIPS_MB LARP_TEXTURE_POLICY LARP_QUAD_PREWARM LARP_RAIN_BARRIERS LARP_KILLS_GO_ON
LARP_FSR_FG_MOTION LARP_RDNA2_BENT_CONES LARP_RDNA2_NIGHT_SHADOWS LARP_DSTORAGE_CACHE_GB LARP_NO_MODS LARP_MODS_DIR LARP_LANGUAGE LARP_CONSOLE
LARP_STREAM_BUDGET_MB LARP_CARD_BUDGET_MB LARP_SKIP_INTRO LARP_FAST_STARTUP LARP_LOG_FILE LARP_RR_WATER LARP_PC_RENDER_HAIR LARP_MEMORY_GOVERNOR LARP_PC_TURN_SMOOTH LARP_PC_FG_FILL_GAPS LARP_DS_PHONE_CALLS LARP_NATIVE_STREAMLINE
LARP_PROFILE LARP_SCENE LARP_SCENE_SHOTS LARP_SCENE_END LARP_BENCHMARK LARP_BENCHMARK_BACK LARP_D3D12_DRED LARP_MOUSE_RAW_THREAD SIXM_LAUNCH_JOIN NO_COLOR`)

// environ puts the variables into the environment of Windows, without what an older start left there.
func environ(base []string, set map[string]string) []string {
	drop := map[string]bool{}
	for _, k := range append(consoleDetail, managed...) {
		drop[k] = true
	}
	for _, s := range schema.Settings {
		if s.Env != "" {
			drop[s.Env] = true
		}
	}
	var out []string
	for _, e := range base {
		if k, _, _ := strings.Cut(e, "="); !drop[strings.ToUpper(k)] {
			out = append(out, e)
		}
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, k+"="+set[k])
	}
	return out
}

// ---- key bindings ----

const defaultBindings = `# Edit while the game is closed, or live via F10 -> Controls.
# Multiple keys for one button are separated by commas. Mouse1 = left, Mouse2 = right.
Sensitivity = 0.135
NativeAim = 1
AimSensitivity = 0.0015
InvertY = 0
MenuMouse = 1
Prompts = auto
KeyboardDriving = 1
VehicleAutoCenter = auto
NativeActions = 1
WheelWeaponSwitch = 1
Headlights = H
QuickThrow = G
SwitchShoulder = X
Dive = Ctrl
VehicleAim = Mouse2
Handbrake = Space
AircraftYawLeft = Q
AircraftYawRight = E
Focus = CapsLock, Mouse4
RightStickMouse = Alt
MoveUp = W
MoveDown = S
MoveLeft = A
MoveRight = D
Sprint = none
SprintMode = tap
RT = Mouse1
LT = Mouse2
A = Shift, Enter
B = R, Backspace
X = Space, X
Y = F
LB = Tab
RB = Q, Mouse5
LS = Ctrl
RS = C, Mouse3
Menu = Esc
View = V
DpadUp = Up
DpadDown = Down
DpadLeft = Left
DpadRight = E, Right
LookUp = I
LookDown = K
LookLeft = J
LookRight = L
ToggleNeuralRendering = F3
ToggleOnFoot = F5
ToggleCursorLock = F6
ToggleFirstPerson = F7
CycleAutoCenter = F8
`

// ensureBindings returns the file with the keys: the player's own beside the game, else one beside the saves.
func ensureBindings(game, data string) string {
	if p := filepath.Join(filepath.Dir(game), "bindings.ini"); isFile(p) {
		return p
	}
	p := filepath.Join(data, "bindings.ini")
	if isFile(p) || atomicWrite(p, []byte(defaultBindings)) == nil {
		return p
	}
	return ""
}

func dirSize(dir string) (n int64) {
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if i, e := d.Info(); e == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return
}

func gb(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/(1<<30)) }
