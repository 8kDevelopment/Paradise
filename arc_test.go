package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestArcPC(t *testing.T) {
	b570 := Hardware{CPU: "AMD Ryzen 5 5600G with Radeon Graphics", GPU: "Intel(R) Arc(TM) B570 Graphics", Driver: "32.0.101.8424", Cores: 6, Sockets: 1, AVX2: true, VRAM: 10, RAM: 16, Commit: 18}
	for d, want := range map[string][2]bool{"32.0.101.8424": {true, true}, "32.0.101.9175": {false, true}, "32.0.101.9261": {}, "31.0.101.5972": {true, true}, "32.0.200.100": {}, "": {}} {
		h := b570
		h.Driver = d
		if h.oldArc(genDriver) != want[0] || h.oldArc(arcDriver) != want[1] {
			t.Error(d)
		}
		m := chooseGen(settingsFor(0, true, nvidia, h, ""), Options{Gen: "xess 4x"}, h, "")
		if rate := xessRate(m); (rate == "2") != want[0] {
			t.Error(d, rate)
		}
	}
	other := b570
	other.GPU = "NVIDIA GeForce RTX 5050"
	if other.oldArc(arcDriver) || arcEnv(other, "") != nil {
		t.Error("only for Arc")
	}
	for gpu, n := range map[string]int{"Intel(R) Arc(TM) B570 Graphics": 5, "Intel(R) Arc(TM) B580 Graphics": 5, "Intel(R) Arc(TM) Pro B50 Graphics": 5, "Intel(R) Arc(TM) B390 GPU": 2, "Intel(R) Arc(TM) A770 Graphics": 2, "Intel(R) UHD Graphics 770": 0} {
		if e := arcEnv(Hardware{GPU: gpu}, ""); len(e) != n {
			t.Error(gpu, e)
		}
	}
	if n, err := strconv.ParseUint(strictMath, 10, 32); err != nil || uint32(n) != ^uint32(256|512|16384) {
		t.Error("strictMath", n, err)
	}
	// The PC in the report: a six-core APU, 16 GB and a B570.
	m := settingsFor(0, true, nvidia, b570, "")
	if m["crowd_density"] != "40%" || m["draw_scale"] != "50%" || m["texture_detail"] != "1 level down" || m["upscaler"] != "xess" {
		t.Error(m)
	}
	if m := settingsFor(1, true, nvidia, b570, ""); m["upscaler_mode"] != "performance" {
		t.Error(m)
	}
	if e := hardwareEnv(b570); e["LARP_IN_WORLD_PIPELINE_WORKERS"] != "3" || e["LARP_HOST_RAM_FLOOR_MB"] != "1536" {
		t.Error(e)
	}
	if f := genFiles(m); len(f) != 2 || !slices.Contains(f, filepath.Join("xess", "libxell.dll")) {
		t.Error(f)
	}
	for list, fixed := range map[string]bool{"?:\\pagefile.sys\x00\x00": false, "C:\\pagefile.sys 0 0\x00": false, "C:\\pagefile.sys 2048 4096\x00\x00": true, "\x00": true, "C:\\p.sys 16 16\x00D:\\p.sys 0 0\x00": false} {
		if fixedPages(list) != fixed {
			t.Errorf("%q", list)
		}
	}
	b570.Free = 200
	if b570.lowPageFile() {
		t.Error("a page file that grows")
	}
	if b570.PageFixed = true; !b570.lowPageFile() {
		t.Error("a fixed page file")
	}
	b570.PageFixed, b570.Free = false, 6
	if !b570.lowPageFile() {
		t.Error("a full drive")
	}
}

func TestXessReport(t *testing.T) {
	for log, want := range map[string]struct {
		has  string
		good bool
	}{
		"nothing": {"", true},
		"\x1b[32m INFO\x1b[0m XeSS frame generation: its swap chain presents multiplier=4\n":                                                        {"was on", true},
		"WARN \x1b[2mlarp_gpu::xefg\x1b[0m: XeSS frame generation: not loaded; frames are presented as they are why=x\n":                            {"could not be loaded", false},
		"WARN XeSS frame generation declined the swap chain, using plain presentation why=no supported interpolation count\n":                       {"driver refused", false},
		"WARN XeSS frame generation declined the swap chain, using plain presentation why=initialization (-7)\n":                                    {"overlays", false},
		"XeSS frame generation: its swap chain presents\n" + strings.Repeat("XeSS frame generation: generating failed; paused for this frame\n", 6): {"kept failing", false},
	} {
		if s, good := xessReport(log); good != want.good || !strings.Contains(s, want.has) || (s == "") != (want.has == "") {
			t.Errorf("%q: %q %v", log, s, good)
		}
	}
	if !gpuLost("error 0x887a0006") || gpuLost("fine") {
		t.Error("gpuLost")
	}
	p := filepath.Join(t.TempDir(), "log")
	os.WriteFile(p, []byte("first"+strings.Repeat("-", 100)+"last"), 0o644)
	if s := readEnds(p, 10); !strings.HasPrefix(s, "first") || !strings.HasSuffix(s, "last") || len(s) != 21 {
		t.Error(s)
	}
	if s := readEnds(p, 1000); len(s) != 109 {
		t.Error(len(s))
	}
}

func TestLightLighting(t *testing.T) {
	weak := Hardware{CPU: "AMD Ryzen 5 1400 Quad-Core Processor", GPU: "NVIDIA GeForce RTX 5050", Cores: 4, Sockets: 1, VRAM: 8, RAM: 32}
	strong := Hardware{CPU: "AMD Ryzen 7 9800X3D 8-Core Processor", GPU: "NVIDIA GeForce RTX 4090", Cores: 8, Sockets: 1, VRAM: 24, RAM: 64}
	if m := settingsFor(0, true, nvidia, strong, ""); m["lighting_quality"] != "" || m["global_illumination_quality"] != "" {
		t.Error("a strong PC keeps its lighting", m)
	}
	m := settingsFor(0, true, nvidia, weak, "")
	const list = "; Values: default, low, medium, high, ultra.\n"
	in := list + "global_illumination_quality = low\n" + list + "directional_shadow_quality = default\n" + list + "lighting_quality = high\n" + list + "local_shadow_quality = default\n; Values: default, off, on.\nwater_reflection_ssr = on\n"
	out, _ := editINI(in, m)
	for _, w := range []string{"global_illumination_quality = medium\n", "directional_shadow_quality = medium\n", "lighting_quality = high\n", "local_shadow_quality = low\n", "water_reflection_ssr = on\n"} {
		if !strings.Contains(out, w) {
			t.Error(w, out)
		}
	}
	if strings.Contains(out, "?") {
		t.Error(out)
	}
}

func TestHighestFPS(t *testing.T) {
	strong := Hardware{CPU: "AMD Ryzen 7 9800X3D 8-Core Processor", GPU: "NVIDIA GeForce RTX 4090", Cores: 8, Sockets: 1, VRAM: 24, RAM: 64}
	const list = "; Values: low, medium, high, ultra. Next start.\n"
	in := list + "reflection_quality = default\n" + list + "tree_quality = high\n" + list + "global_illumination_quality = default\n; Values: 0.25, 0.5, 1.\ngrass_lod = default\n; Values: quality, balanced, performance.\nupscaler_mode = default\n"
	fast, _ := editINI(in, settingsFor(1, true, nvidia, strong, ""))
	for _, w := range []string{"reflection_quality = low\n", "tree_quality = high\n", "global_illumination_quality = medium\n", "grass_lod = 0.5\n", "upscaler_mode = performance\n"} {
		if !strings.Contains(fast, w) {
			t.Error(w, fast)
		}
	}
	// Back on Balanced the game's own values return, and what the player chose since stays.
	m := settingsFor(0, true, nvidia, strong, "")
	resetLight(m)
	back, _ := editINI(strings.Replace(fast, "grass_lod = 0.5", "grass_lod = 1", 1), m)
	for _, w := range []string{"reflection_quality = default\n", "tree_quality = high\n", "global_illumination_quality = default\n", "grass_lod = 1\n", "upscaler_mode = quality\n"} {
		if !strings.Contains(back, w) {
			t.Error(w, back)
		}
	}
	// On the same profile nothing is given back.
	m = settingsFor(1, true, nvidia, strong, "")
	resetLight(m)
	if again, n := editINI(fast, m); again != fast || strings.ContainsAny(again, "!?") {
		t.Error(n, again)
	}
}

func TestArcKeepsThePicture(t *testing.T) {
	const list = "; Values: default, low, medium, high, ultra.\n"
	arc := Hardware{GPU: "Intel(R) Arc(TM) B570 Graphics", Cores: 6, Sockets: 1, VRAM: 10, RAM: 16}
	for now, want := range map[string]string{"low": "medium", "ultra": "medium", "default": "medium", "medium": "medium", "high": "high"} {
		for p := range profiles {
			if out, _ := editINI(list+"global_illumination_quality = "+now+"\n", settingsFor(p, true, nvidia, arc, "")); !strings.Contains(out, "= "+want+"\n") {
				t.Error(p, now, out)
			}
		}
	}
	for _, c := range []struct {
		vram float64
		p    int
		want string
	}{{10, 0, "1 level down"}, {10, 1, "2 levels down"}, {10, 3, "2 levels down"}, {8, 0, "2 levels down"}, {12, 1, "1 level down"}} {
		arc.VRAM = c.vram
		if m := settingsFor(c.p, true, nvidia, arc, ""); m["texture_detail"] != c.want {
			t.Error(c, m["texture_detail"])
		}
	}
}

func TestRealFPS(t *testing.T) {
	h := Hardware{CPU: "AMD Ryzen 5 5600G with Radeon Graphics", Cores: 6, Sockets: 1, AVX2: true, GPU: "Intel(R) Arc(TM) B570 Graphics", VRAM: 10, RAM: 16}
	ini := "global_illumination_quality = high\nrt_local_shadows = high\nsubsurface_scatter_quality = high\ntree_quality = medium\nshadow_particle_shadows = on\nupscaler_mode = performance\nframe_generation = 3x\ndraw_scale = 30%\nfov = 80\n"
	set := func(o Options, gen bool, src string) string {
		out, _ := editINI(src, realFPS(chooseGen(settingsFor(1, gen, intel, h, ""), o, h, ""), o, h))
		return out
	}
	real := set(Options{Real: true}, false, ini)
	want := "global_illumination_quality = medium\nrt_local_shadows = low\nsubsurface_scatter_quality = low\ntree_quality = low\nshadow_particle_shadows = off\nupscaler_mode = ultra performance\nframe_generation = off\ndraw_scale = 40%\nfov = 80\n"
	if real != want {
		t.Fatal(real)
	}
	if s := set(Options{}, true, ini); !strings.Contains(s, "global_illumination_quality = high") || !strings.Contains(s, "rt_local_shadows = high") || !strings.Contains(s, "upscaler_mode = performance") {
		t.Fatal("own choices lost", s)
	}
	if s := set(Options{}, true, real); !strings.Contains(s, "rt_local_shadows = default") || !strings.Contains(s, "upscaler_mode = performance") || !strings.Contains(s, "frame_generation = 2x") {
		t.Fatal("not given back", s)
	}
	h.GPU = "NVIDIA GeForce RTX 5050"
	if m := realFPS(map[string]string{"upscaler_mode": "quality"}, Options{Real: true}, h); m["upscaler_mode"] != "ultra performance" || m["tree_quality"] != "low" {
		t.Fatal("it is for every card", m)
	}
	if m := realFPS(map[string]string{}, Options{}, h); len(m) != 0 {
		t.Fatal("the player's own choice", m)
	}
	if m := realFPS(map[string]string{}, Options{WasReal: true}, h); m["rt_local_shadows"] != "!low" {
		t.Fatal("not given back", m)
	}
}

func TestNewArcEngine(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "vodka.exe")
	h := Hardware{GPU: "Intel(R) Arc(TM) B570 Graphics"}
	t.Setenv(overlapEnv, "x")
	os.Unsetenv(overlapEnv)
	t.Setenv("LARP_SHADER_OPT", "x")
	os.Unsetenv("LARP_SHADER_OPT")
	t.Setenv("LARP_COHERENT_VIEWS", "1") // the player's own
	put := func(tag string) { os.WriteFile(filepath.Join(dir, arcTagFile), []byte(tag+"\n"), 0o644) }
	put("core-0.9.2-v15")
	if newArc(exe) || newArc("") {
		t.Error("15 is an old one")
	}
	useArcEnv(h, exe)
	if os.Getenv("LARP_SHADER_OPT") != strictMath || os.Getenv(overlapEnv) != "0" {
		t.Error("switches of version 15")
	}
	for _, tag := range []string{"core-0.9.2-v16", "core-0.9.2-v16.1", "core-0.9.2-v17"} {
		put(tag)
		if !newArc(exe) {
			t.Error(tag)
		}
		useArcEnv(h, exe)
		if _, set := os.LookupEnv("LARP_SHADER_OPT"); set || os.Getenv(overlapEnv) != "skinning" || os.Getenv("LARP_COHERENT_VIEWS") != "1" {
			t.Error("the switches of the older engine have to go", tag)
		}
	}
	if e := arcEnv(Hardware{GPU: "NVIDIA GeForce RTX 5050"}, exe); e != nil {
		t.Error(e)
	}
	if shaderList([]string{dir}) {
		t.Error("no list yet")
	}
	os.MkdirAll(filepath.Join(dir, "pipelines"), 0o755)
	os.WriteFile(filepath.Join(dir, "pipelines", "created-pipelines.bin"), make([]byte, 2<<20), 0o644)
	if !shaderList([]string{"nowhere", dir}) {
		t.Error("the list is there")
	}
	line := "WARN larp_gpu::host: host device: discrete Intel Arc GPU without D3D12 GPU_UPLOAD heaps — Resizable BAR (ReBAR) appears to be OFF (or Windows is older than 11 24H2)"
	if !barOff(line) || barOff("rebar_gpu_upload=true") {
		t.Error("ReBAR")
	}
}

func TestArcPlay(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "vodka.exe")
	arc := Hardware{GPU: "Intel(R) Arc(TM) B570 Graphics"}
	all := Options{Real: true, Full: true}
	if m := arcPlay(arc, exe, all); m != nil {
		t.Error("the old engine", m)
	}
	os.WriteFile(filepath.Join(dir, arcTagFile), []byte("core-0.9.2-v16\n"), 0o644)
	if m := arcPlay(arc, exe, all); m["LARP_RT"] != "gi" || m[overlapEnv] != "all" {
		t.Error(m)
	}
	if m := arcPlay(arc, exe, Options{}); len(m) != 0 {
		t.Error(m)
	}
	if m := arcPlay(Hardware{GPU: "NVIDIA GeForce RTX 5050"}, exe, all); m != nil {
		t.Error(m)
	}
	old := hw
	defer func() { hw = old }()
	hw = arc
	n := 0
	for _, e := range launchEnv([]string{overlapEnv + "=skinning"}, exe, all, "", false) {
		if strings.HasPrefix(e, overlapEnv+"=") {
			n++
			if e != overlapEnv+"=all" {
				t.Error(e)
			}
		}
	}
	if n != 1 {
		t.Error("set", n, "times")
	}
	if m := realFPS(map[string]string{}, Options{Real: true, Scale: "ultra quality"}, arc); m["upscaler_mode"] != "ultra quality" || m["tree_quality"] != "low" {
		t.Error(m)
	}
	var o Options
	for range 9 {
		o.stepScale(true)
	}
	if o.Scale != "ultra quality" {
		t.Error(o.Scale)
	}
	for range 9 {
		o.stepScale(false)
	}
	if o.Scale != "" {
		t.Error(o.Scale)
	}
}

func TestLargest(t *testing.T) {
	got := largest(map[string]uint64{"a": 2 << 30, "b": 100 << 20, "c": 3 << 30, "d": 500 << 20, "e": 1 << 30, "f": 600 << 20})
	if strings.Join(got, "|") != "c: 3.0 GB|a: 2.0 GB|e: 1.0 GB|f: 0.6 GB" {
		t.Error(got)
	}
}
