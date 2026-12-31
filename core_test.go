package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// fakePE is the smallest file that counts as a 64-bit program or plugin.
func fakePE(dll bool, extra string) []byte {
	b := make([]byte, 0x200)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x80)
	copy(b[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[0x84:], 0x8664)
	binary.LittleEndian.PutUint16(b[0x94:], 240)
	f := uint16(0x22)
	if dll {
		f |= 0x2000
	}
	binary.LittleEndian.PutUint16(b[0x96:], f)
	binary.LittleEndian.PutUint16(b[0x98:], 0x20b)
	binary.LittleEndian.PutUint32(b[0x98+108:], 16)
	return append(b, extra...)
}

func put(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func parts(version, build string) map[string][]byte {
	return map[string][]byte{"tequila.exe": fakePE(false, "TEQUILA "+build+" x"), "native/tequila_native.dll": fakePE(true, version), "native/tequila-native.exe": fakePE(false, version),
		"native/D3D12/D3D12Core.dll": fakePE(true, ""), "shader-replace/a.dxil": []byte(version), "CHANGELOG.md": []byte("# Changelog\n\n## v" + version + " (2026)\n\n- x\n")}
}

func tequilaAt(t *testing.T, dir, version, build string) {
	for f, b := range parts(version, build) {
		put(t, filepath.Join(dir, f), b)
	}
}

func zipOf(t *testing.T, p string, files map[string][]byte) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, d := range files {
		w, _ := z.Create(n)
		w.Write(d)
	}
	z.Close()
	put(t, p, b.Bytes())
	s, _ := fileSHA(p)
	return s
}

const buildA, buildB = "aaaaaaaaaaaa-20261201000000", "bbbbbbbbbbbb-20261231000000"

func rtx50() Hardware {
	return Hardware{GPU: "NVIDIA GeForce RTX 5050", Vendor: "nvidia", VRAM: 7.8, RAM: 32, Commit: 40, RT: 12, HDR: 0, Cores: 8}
}

func testApp(t *testing.T) (*App, string) {
	d := t.TempDir()
	eng, game := filepath.Join(d, "Tequila"), filepath.Join(d, "Game", gameExe)
	tequilaAt(t, eng, "0.9.0", buildA)
	put(t, game, fakePE(false, "game"))
	for _, f := range strings.Fields("D3D12/D3D12Core.dll SDL3.dll dlss/nvngx_dlss.dll dlss/nvngx_dlssd.dll fsr/amd_fidelityfx_loader_dx12.dll fsr/amd_fidelityfx_upscaler_dx12.dll fsr/amd_fidelityfx_framegeneration_dx12.dll streamline/sl.interposer.dll streamline/nvngx_dlssg.dll") {
		put(t, filepath.Join(eng, f), []byte("x"))
	}
	a := newApp(filepath.Join(d, "Local", "Paradise"), filepath.Join(d, "Local"), nil)
	a.hw = rtx50()
	if err := a.setEngine(eng); err != nil {
		t.Fatal(err)
	}
	if err := a.setGame(game); err != nil {
		t.Fatal(err)
	}
	return a, d
}

func TestBlake3(t *testing.T) {
	for n, want := range map[int]string{0: "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262", 1024: "42214739f095a406f3fc83deb889744ac00df831c10daa55189b5d121c855af7",
		1025: "d00278ae47eb27b34faecf67b4fe263f82d5412916c1ffd97c8cb7fb814b8444", 2049: "5f4d72f40d7a5f82b15ca2b2e44b1de3c2ef86c426c95c1af0b6879522563030", 102400: "bc3e3d41a1146b069abffad3c0d44860cf664390afce4d9661f7902e7943e085"} {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i % 251)
		}
		p := filepath.Join(t.TempDir(), "x")
		put(t, p, b)
		if got, err := blake3(p); err != nil || got != want {
			t.Errorf("%d bytes: %s %v", n, got, err)
		}
	}
}

// The real release, when it is on this PC.
func TestRealRelease(t *testing.T) {
	dir := os.Getenv("TEQUILA_DIR")
	if dir == "" {
		t.Skip("TEQUILA_DIR is not set")
	}
	e := look(dir)
	if !e.OK || e.Version != "1.1.0" || e.Date != "2026-12-31" || e.Build != "156812b6f3e6-20261231111311" || !e.Native || !e.Classic || len(e.Missing) > 0 {
		t.Fatalf("%+v", e)
	}
	if e = verify(dir, e, nil); e.Official != "yes" {
		t.Fatalf("%+v", e)
	}
	zp := os.Getenv("TEQUILA_ZIP")
	r, err := zipCheck(zp, nil)
	if err != nil || r.Version != "1.1.0" || r.Sha != "9c0351a85e716320be1e4ea5a320f755bcdf99bf065fac2903d67f9c13cc340a" {
		t.Fatal(r, err)
	}
	manifests = t.TempDir()
	to := filepath.Join(t.TempDir(), "Tequila")
	e, err = installEngine(zp, r.Sha, r.Version, to, filepath.Join(t.TempDir(), gameExe), time.Now(), func(string, int64, int64) {})
	if err != nil || !e.OK || e.Version != "1.1.0" {
		t.Fatal(e, err)
	}
	if e = verify(to, e, nil); e.Official != "yes" {
		t.Fatalf("%+v", e.Changed)
	}
	put(t, filepath.Join(to, "README.md"), []byte("changed"))
	if e = verify(to, e, nil); e.Official != "changed" || len(e.Changed) != 1 {
		t.Fatalf("%+v", e.Changed)
	}
}

func TestConnection(t *testing.T) {
	a, d := testApp(t)
	for _, bad := range []string{filepath.Join(d, "Game"), filepath.Join(d, "nowhere"), "relative", ""} {
		if a.setEngine(bad) == nil {
			t.Error("took as Tequila:", bad)
		}
	}
	for _, n := range []string{"GTA5.exe", "PlayGTAV.exe", "FiveM.exe", "game_scarlett_master.exe.bak", "tequila.exe"} {
		p := filepath.Join(d, "Game", n)
		put(t, p, fakePE(false, ""))
		if err := a.setGame(p); err == nil {
			t.Error("took as the game:", n)
		}
	}
	if err := a.setEngine(filepath.Join(d, "Tequila", engineExe)); err != nil {
		t.Error("the program in the folder:", err)
	}
	b, _ := os.ReadFile(configFile(a.dir))
	c := loadConfig(a.dir)
	if c.Engine != filepath.Join(d, "Tequila") || c.Game != filepath.Join(d, "Game", gameExe) {
		t.Error("not kept:", string(b))
	}
	os.Rename(filepath.Join(d, "Tequila"), filepath.Join(d, "Moved"))
	if v := a.view(); v.Engine.OK || !strings.Contains(v.Engine.Problem, "Choose it again") {
		t.Errorf("moved folder: %+v", v.Engine)
	}
	if a.play() == nil {
		t.Error("started without Tequila")
	}
	if err := a.setEngine(filepath.Join(d, "Moved")); err != nil {
		t.Error(err)
	}
}

func TestConfigTakesOver(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "config.json"), []byte(`{"Game":"D:/x/game_scarlett_master.exe","Other":"C:/v/x.exe"}`))
	if c := loadConfig(d); filepath.Base(filepath.ToSlash(c.Game)) != gameExe || c.Engine != "" {
		t.Errorf("%+v", c)
	}
	put(t, configFile(d), []byte(`{"options":{"engine":"native","nothing":"1","frame_cap":"7"}}`))
	if c := loadConfig(d); !reflect.DeepEqual(c.Opt, Options{"engine": "native"}) || !c.Backup {
		t.Errorf("%+v", c)
	}
	put(t, configFile(d), []byte(`{broken`))
	if c := loadConfig(d); c.Look.Accent != "purple" || !isFile(configFile(d)+".damaged") {
		t.Error("a damaged file must be kept")
	}
}

func TestIni(t *testing.T) {
	in := "\ufeff; mine\r\n[picture]\r\nupscaler = DLSS ; note\r\nupscaler=fsr\r\nunknown_key = 7\r\n\r\n[untested]\r\ntexture_quality = high\r\n"
	out, err := writeIni(in, Values{"upscaler": "xess", "vignette": "off", "texture_quality": usual, "water_quality": "ultra"})
	if err != nil {
		t.Fatal(err)
	}
	want := "\ufeff; mine\r\n[picture]\r\n; note\r\nupscaler = xess\r\nunknown_key = 7\r\nvignette = off\r\n\r\n[untested]\r\nwater_quality = ultra\r\n"
	if out != want {
		t.Errorf("got\n%q\nwant\n%q", out, want)
	}
	if again, _ := writeIni(out, Values{"upscaler": "xess"}); again != out {
		t.Error("a second write changed something")
	}
	for k, v := range map[string]string{"upscaler": "best", "nothing": "1", "resolution": "1920x1080"} {
		if _, err := writeIni("", Values{k: v}); err == nil {
			t.Error("took", k, v)
		}
	}
	d := t.TempDir()
	data, bak := filepath.Join(d, "data"), filepath.Join(d, "bak")
	now := time.Now()
	saveIni(data, bak, Values{"upscaler": "fsr"}, now)
	saveIni(data, bak, Values{"upscaler": "xess"}, now.Add(time.Second))
	if err := restoreIni(data, bak, filepath.Base(iniCopies(bak)[0]), now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if v, _ := loadIni(data); v["upscaler"] != "fsr" || len(iniCopies(bak)) != 2 {
		t.Error("restore", v, iniCopies(bak))
	}
	if restoreIni(data, bak, "../x.ini", now) == nil {
		t.Error("left the folder")
	}
}

// Every setting that a page offers has to be one Tequila takes, in all its values.
func TestEverySetting(t *testing.T) {
	if len(schema.Settings) != 221 {
		t.Fatal(len(schema.Settings))
	}
	for _, s := range schema.Settings {
		if s.Launch {
			continue
		}
		for _, c := range s.Choices {
			x, err := writeIni("", Values{s.Key: c})
			if err != nil || readIni(x)[s.Key] != c {
				t.Errorf("%s = %s: %v %q", s.Key, c, err, x)
			}
		}
	}
}

// Every option has to change what Tequila is started with. This finds a button without an effect.
func TestEveryOption(t *testing.T) {
	d := t.TempDir()
	tequilaAt(t, d, "1.0.0", buildA)
	for _, f := range []string{"mfg/MFGUnlocker.dll", "streamline/sl.interposer.dll", "dlss-int8/dlssg_sm86.dll", "optiscaler-runtime/OptiScaler.dll", "xess/libxess_fg.dll", "xess/libxell.dll", "dlssg-to-xefg/" + optiPlugin} {
		put(t, filepath.Join(d, f), []byte("x"))
	}
	game := filepath.Join(d, "g", gameExe)
	hw := rtx50()
	hw.RAM = 64 // so that "on" and "auto" of prewarm are told apart below
	prep := false
	of := func(o Options, h Hardware) string {
		l := Launch{Dir: d, Game: game, Data: d + "/data", Cache: d + "/cache", Logs: d + "/logs", Opt: o, Ini: Values{}, HW: h, Prepared: o["lazy_pipelines"] == "on" || prep}
		x := environ([]string{"PATH=x", "LARP_VSYNC=1", "LARP_OWNED=1"}, l.vars(false))
		for _, e := range x {
			if strings.HasPrefix(e, "LARP_OWNED") {
				t.Fatal("an old variable stayed")
			}
		}
		return strings.Join(append(append(x, l.args()...), l.shaderArgs()...), "\n")
	}
	for _, o := range options {
		eng := first(o.Engine, "classic")
		if o.Key == "engine" {
			eng = "classic"
		}
		base := Options{"engine": eng}
		if o.Key == "ds_phone_calls" {
			base["ds_speaker"] = "all"
		}
		vals := o.Choices
		if len(vals) == 0 {
			vals = []string{fmt.Sprint(max(o.Min, 1))}
			if o.Key == "resolution" {
				vals = []string{"3440x1440"}
			}
		}
		for _, v := range vals {
			if !o.valid(v) {
				t.Errorf("%s does not take %s", o.Key, v)
			}
			if v == o.Default || o.Key == "engine" && v == eng || o.Key == "mods" && v == "on" {
				continue
			}
			h := hw
			if o.Key == "quad_prewarm" && v == "on" || o.Key == "console" && v == "series-x" || o.Key == "stream_budget" {
				h.RAM, h.VRAM = 16, 6
			} else if o.Key == "console" {
				h.VRAM = 16
			}
			prep = o.Key == "lazy_pipelines" && v == "on"
			if of(with(base, o.Key, v), h) == of(base, h) {
				t.Errorf("%s = %s changes nothing", o.Key, v)
			}
		}
		if o.valid("nonsense") || len(o.Choices) == 0 && o.valid("999999") {
			t.Errorf("%s takes nonsense", o.Key)
		}
	}
}

func TestLaunchArgs(t *testing.T) {
	l := Launch{Dir: "/t", Game: "/g/" + gameExe, Data: "/d", Cache: "/c", Logs: "/l", Opt: Options{"stream_budget": "3000", "card_budget": "6000"}, Ini: Values{"frame_generator": "xess", "frame_generation": "3x"}, HW: rtx50()}
	want := "run /g/game_scarlett_master.exe --execute --console series-s --stream-budget 3000 --card-budget 6000 -- -skipToIIS"
	if got := strings.Join(l.args(), " "); got != want {
		t.Error(got)
	}
	v := l.vars(false)
	for k, w := range map[string]string{"LARP_ENGINE": "classic", "LARP_GAME_DIR": "/g", "LARP_DATA_DIR": "/d", "LARP_CACHE_DIR": "/c", "LARP_XESS_FG": "3", "LARP_RT": "hardware", "LARP_SUBRENDER_WORKERS": "auto", "LARP_DS_SPEAKER": "0", "LARP_WEATHER_FIX": "1"} {
		if v[k] != w {
			t.Errorf("%s = %q, not %q", k, v[k], w)
		}
	}
	if v["LARP_LOG_FILE"] != "" {
		t.Error("Classic writes to the pipe")
	}
	l.Opt = Options{"stream_budget": "7000", "engine": "native"}
	if v = l.vars(false); v["LARP_STREAM_BUDGET_MB"] != "" || v["LARP_CONSOLE"] != "series-s" || v["LARP_LOG_FILE"] != filepath.Join("/l", "tequila.log") || v["LARP_SKIP_INTRO"] != "on" {
		t.Error("a budget too large for the card stayed", v)
	}
	if got := strings.Join(l.shaderArgs(), " "); got != "prepare-shaders /g --native" {
		t.Error(got)
	}
	// Tequila's launcher prepares Native without these
	if v = l.vars(true); v["LARP_SHADER_REPLACE"] != "" || v["LARP_ENGINE"] != "native" || v["LARP_VSYNC"] != "" {
		t.Error(v)
	}
}

func TestLocks(t *testing.T) {
	all := map[string]bool{}
	for k := range have(t.TempDir()) {
		all[k] = k != "mfg" && k != "nr" && k != "warp" && k != "int8" && k != "optiscaler" && k != "old"
	}
	try := func(gpu, vendor string, ini Values, key, val string, free bool) {
		h := Hardware{GPU: gpu, Vendor: vendor, VRAM: 12, RT: 11, HDR: 1}
		l := locks(h, all, Options{})
		l.lockSteps(h, all, Options{}, ini)
		if (l.why(key, val) == "") != free {
			t.Errorf("%s: %s = %s free: %v (%s)", gpu, key, val, !free, l.why(key, val))
		}
	}
	try("NVIDIA GeForce RTX 5050", "nvidia", Values{}, "frame_generation", "4x", true)
	try("NVIDIA GeForce RTX 4070", "nvidia", Values{}, "frame_generation", "2x", true)
	try("NVIDIA GeForce RTX 4070", "nvidia", Values{}, "frame_generation", "3x", false)
	try("NVIDIA GeForce RTX 3060", "nvidia", Values{"frame_generator": "fsr"}, "frame_generation", "2x", true)
	try("NVIDIA GeForce RTX 3060", "nvidia", Values{"frame_generator": "dlss"}, "frame_generation", "2x", false)
	try("NVIDIA GeForce GTX 1660 Ti", "nvidia", Values{}, "upscaler", "dlss", false)
	try("NVIDIA GeForce GTX 1660 Ti", "nvidia", Values{}, "upscaler", "fsr", true)
	try("AMD Radeon RX 7800 XT", "amd", Values{}, "reflex", "on", false)
	try("AMD Radeon RX 7800 XT", "amd", Values{}, "reflex", "off", true)
	try("Intel(R) Arc(TM) B570 Graphics", "intel", Values{"frame_generator": "xess"}, "frame_generation", "4x", true)
	try("Intel(R) Arc(TM) B570 Graphics", "intel", Values{}, "ray_reconstruction", "on", false)
	try("NVIDIA GeForce RTX 5050", "nvidia", Values{}, "+rr_preset", "E", true) // the option, not the Native setting of that name
	try("NVIDIA GeForce RTX 5050", "nvidia", Values{}, "+amd_foliage", "on", false)
	try("NVIDIA GeForce RTX 5050", "nvidia", Values{}, "neural_rendering", "on", false)
	for g, n := range map[string]int{"NVIDIA GeForce RTX 5050": 50, "NVIDIA GeForce RTX 4060 Laptop GPU": 40, "NVIDIA GeForce RTX 2080 Ti": 20, "NVIDIA GeForce GTX 1660": 0, "NVIDIA RTX A2000": 1} {
		if got := (Hardware{GPU: g, Vendor: "nvidia"}).rtx(); got != n {
			t.Error(g, got)
		}
	}
}

func TestPresets(t *testing.T) {
	files := map[string]bool{"dlss": true, "dlss-rr": true, "streamline": true, "fsr": true, "fsr-fg": true, "xess": true, "xess-fg": true}
	cards := []Hardware{rtx50(), {GPU: "AMD Radeon RX 9070 XT", Vendor: "amd", VRAM: 16, RT: 11, HDR: 1}, {GPU: "Intel(R) Arc(TM) B570 Graphics", Vendor: "intel", VRAM: 10, RT: 11, HDR: 0}, {GPU: "NVIDIA GeForce RTX 5090", Vendor: "nvidia", VRAM: 32, RT: 12, HDR: 1}}
	for _, h := range cards {
		seen := map[string]string{}
		for _, n := range presetNames {
			p, _, err := buildPreset(n[0], h, files, Options{})
			if err != nil {
				t.Fatal(err)
			}
			text, err := writeIni("", p.Ini)
			if err != nil {
				t.Errorf("%s %s: %v", h.GPU, n[0], err)
			}
			if o := seen[text]; o != "" && h.VRAM > 12 {
				t.Errorf("%s: %s is the same as %s", h.GPU, n[0], o)
			}
			seen[text] = n[0]
			l := locks(h, files, func() Options {
				if p.Opt["engine"] != "" {
					return p.Opt
				}
				return Options{}
			}())
			for k, v := range p.Ini {
				if w := l.why(k, v); w != "" {
					t.Errorf("%s %s sets %s = %s: %s", h.GPU, n[0], k, v, w)
				}
			}
			for k := range own {
				if p.Ini[k] != "" {
					t.Errorf("%s changes the player's %s", n[0], k)
				}
			}
			ini := Values{}
			for k, v := range p.Ini {
				if v != usual {
					ini[k] = v
				}
			}
			if !p.matches(ini, func() Options {
				o := with(p.Opt, "vsync", "on")
				return with(o, "engine", first(p.Opt["engine"], "classic"))
			}()) {
				t.Errorf("%s is not found again", n[0])
			}
		}
	}
	a, _ := testApp(t)
	put(t, iniPath(a.data()), []byte("[picture]\r\nframe_generation = 2x\r\nmine = 1\r\n"))
	if _, err := presetApply(a, In{"id": "ultra"}); err != nil {
		t.Fatal(err)
	}
	ini, _ := loadIni(a.data())
	text, _ := readText(iniPath(a.data()))
	if ini["texture_quality"] != "ultra" || ini["frame_generation"] != "2x" || !strings.Contains(text, "mine = 1") || a.view().Active != "ultra" {
		t.Error(ini, a.view().Active)
	}
	if _, err := presetSave(a, In{"name": "Mine"}); err != nil {
		t.Fatal(err)
	}
	p, _, _ := a.preset(a.conf().Preset)
	q, left, err := importPreset(exportPreset(p))
	if err != nil || left != 0 || !reflect.DeepEqual(q.Ini, p.Ini) {
		t.Error("export and import differ", left, err)
	}
	presetApply(a, In{"id": "low"})
	presetApply(a, In{"id": a.conf().Preset})
	if _, err := presetApply(a, In{"id": "my" + modID("Mine")[:8]}); err != nil || a.view().Active == "" {
		t.Error("own preset", err)
	}
	if n, _ := loadIni(a.data()); !reflect.DeepEqual(n, ini) {
		t.Error("the own preset gives other settings")
	}
	if _, _, err := importPreset([]byte(`{"a":1}`)); err == nil {
		t.Error("took a foreign file")
	}
	if _, left, _ := importPreset([]byte(`{"paradisePreset":"1","settings":{"upscaler":"dlss","x":"1","vignette":"maybe"}}`)); left != 2 {
		t.Error(left)
	}
	if _, err := presetReset(a, nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := loadIni(a.data()); len(n) != 0 {
		t.Error("reset", n)
	}
	if _, err := presetUndo(a, In{}); err != nil {
		t.Fatal(err)
	}
	if n, _ := loadIni(a.data()); !reflect.DeepEqual(n, ini) {
		t.Error("undo")
	}
}

func TestInstallAndRollback(t *testing.T) {
	d := t.TempDir()
	manifests = filepath.Join(d, "m")
	dir, game := filepath.Join(d, "Tequila"), filepath.Join(d, "Game", gameExe)
	put(t, game, fakePE(false, ""))
	quiet := func(string, int64, int64) {}
	a := parts("1.1.0", buildA)
	a["old-only.txt"] = []byte("1")
	za := filepath.Join(d, "a.zip")
	sa := zipOf(t, za, a)
	if _, err := installEngine(za, strings.Repeat("0", 64), "1.1.0", dir, game, time.Now(), quiet); err == nil || isDir(dir) {
		t.Fatal("a wrong SHA-256 was installed", err)
	}
	if _, err := installEngine(za, sa, "1.1.0", filepath.Join(d, "Game", "Tequila"), game, time.Now(), quiet); err == nil {
		t.Fatal("installed into the game folder")
	}
	put(t, filepath.Join(d, "Other", "letter.txt"), nil)
	if _, err := installEngine(za, sa, "1.1.0", filepath.Join(d, "Other"), game, time.Now(), quiet); err == nil {
		t.Fatal("installed into a foreign folder")
	}
	if e, err := installEngine(za, sa, "1.1.0", dir, game, time.Now(), quiet); err != nil || e.Version != "1.1.0" {
		t.Fatal(e, err)
	}
	put(t, filepath.Join(dir, "mods", "my.dll"), []byte("m"))
	put(t, filepath.Join(dir, "native", "render.pack"), []byte("pack"))
	put(t, filepath.Join(dir, "data", titleID, "settings.ini"), []byte("s"))
	b := parts("1.2.0", buildB)
	b["new-only.txt"] = []byte("2")
	zb := filepath.Join(d, "b.zip")
	sb := zipOf(t, zb, b)
	delete(b, "tequila.exe")
	zc := filepath.Join(d, "c.zip")
	if _, err := installEngine(zc, zipOf(t, zc, b), "1.2.0", dir, game, time.Now(), quiet); err == nil || look(dir).Version != "1.1.0" {
		t.Fatal("an incomplete version replaced a good one", err)
	}
	if e, err := installEngine(zb, sb, "1.2.0", dir, game, time.Now(), quiet); err != nil || e.Version != "1.2.0" {
		t.Fatal(e, err)
	}
	keep := func(when string) {
		for _, f := range []string{"mods/my.dll", "native/render.pack", "data/" + titleID + "/settings.ini"} {
			if !isFile(filepath.Join(dir, f)) {
				t.Error(when, "lost", f)
			}
		}
	}
	keep("the update")
	if isFile(filepath.Join(dir, "old-only.txt")) || isDir(filepath.Join(dir, stageDir)) {
		t.Error("old files stayed")
	}
	l := rollbacks(dir)
	if len(l) != 1 || l[0].Version != "1.1.0" {
		t.Fatal(l)
	}
	if e, err := rollBack(dir, buildA, time.Now().Add(time.Second)); err != nil || e.Version != "1.1.0" || !isFile(filepath.Join(dir, "old-only.txt")) || isFile(filepath.Join(dir, "new-only.txt")) {
		t.Fatal(e, err)
	}
	keep("the rollback")
	if e := verify(dir, look(dir), nil); e.Official != "yes" {
		t.Error("after the rollback", e.Changed)
	}
	if l = rollbacks(dir); len(l) != 1 || l[0].Version != "1.2.0" {
		t.Error("the newer version can come back", l)
	}
	if _, err := rollBack(dir, buildB, time.Now().Add(2*time.Second)); err != nil || look(dir).Version != "1.2.0" {
		t.Error("forward again", err)
	}
	if _, err := zipCheck(zb, nil); err == nil {
		t.Error("an unknown zip passed")
	}
}

func TestUnsafeZip(t *testing.T) {
	for _, n := range []string{"../x", "a/../../x", "C:/x", "a/con.txt", "/x", "a\\..\\..\\x", "a. /b"} {
		p := filepath.Join(t.TempDir(), "z.zip")
		zipOf(t, p, map[string][]byte{n: {1}})
		if _, err := unzip(p, filepath.Join(t.TempDir(), "o"), 1<<20, 1<<20, nil); err == nil {
			t.Error("extracted", n)
		}
	}
}

func TestVersions(t *testing.T) {
	for _, x := range [][2]string{{"1.0.1", "1.0.0"}, {"v1.10.0", "1.9.9"}, {"1.0.0", "1.0.0-rc2"}, {"1.0.0-rc2", "1.0.0-rc1"}, {"2.0.0", "1.26.0"}} {
		if !newer(x[0], x[1]) || newer(x[1], x[0]) {
			t.Error(x)
		}
	}
	sha := "sha256:" + strings.Repeat("a", 64)
	l := engineReleases([]release{{Tag: "v1.2.0-rc1", Assets: []asset{{Name: zipName, Digest: sha, Size: 5}}}, {Tag: "v1.0.0", Assets: []asset{{Name: zipName, Digest: sha, Size: 5}}},
		{Tag: "v0.9.0", Assets: []asset{{Name: zipName, Size: 5}}}, {Tag: "v0.8.0", Assets: []asset{{Name: zipName, Digest: "sha256:" + strings.Repeat("b", 64), Size: 5}}}}, nil)
	if len(l) != 2 || !l[0].Test || l[1].Version != "0.8.0" {
		t.Errorf("a 1.0.0 with another SHA-256 and one without must not be offered: %+v", l)
	}
}

func TestRunner(t *testing.T) {
	d := t.TempDir()
	sh := filepath.Join(d, "tequila.sh")
	put(t, sh, []byte("#!/bin/sh\necho 'PROGRESS 3/10'\necho \"env $LARP_ENGINE\"\necho 'native: not used: wrong game' >&2\nif [ \"$1\" = wait ]; then sleep 30; fi\nexit $2\n"))
	os.Chmod(sh, 0o755)
	var got []string
	st := Status{}
	r := Runner{Line: func(s string) { got = append(got, s) }, State: func(f func(*Status)) { f(&st) }}
	x, err := r.start(run{exe: sh, dir: d, args: []string{"go", "78"}, env: []string{"LARP_ENGINE=classic", "PATH=/bin:/usr/bin"}})
	if err != nil || x.Code != 78 || st.Done != 3 || st.Total != 10 || x.Found.NotNative != "wrong game" || !strings.Contains(strings.Join(got, "\n"), "env classic") {
		t.Fatal(x, err, st, got)
	}
	if what, _ := explain("play", x, ""); !strings.Contains(what, "ray tracing") {
		t.Error(what)
	}
	time.AfterFunc(300*time.Millisecond, r.stop)
	x, err = r.start(run{exe: sh, dir: d, args: []string{"wait", "0"}, env: os.Environ()})
	if err != nil || !x.Cancelled || x.Took > 10*time.Second {
		t.Error(x, err)
	}
	if what, _ := explain("play", x, ""); what != "" {
		t.Error("a stopped game is no crash:", what)
	}
}

func TestNoBar(t *testing.T) {
	a, _ := testApp(t)
	a.hw.Bar = 0
	a.change(nil, Options{"engine": "native"})
	for _, c := range a.checks() {
		if c.Name == "Native mode" && (c.OK != 2 || !strings.Contains(c.Text, "Resizable BAR")) {
			t.Error(c)
		}
	}
}

func TestMaking(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "state.json"), []byte(`{"phase":"pack","title":"Preparing","about":"a","stepLine":"Step 1 of 3","countLine":"12 / 900","doingLine":"x","percent":7,"indeterminate":false,"canPlayNow":true,"playLabel":"Play now","playAbout":"b","begins":false,"hastens":false}`))
	if m := readMaking(d); m == nil || m.Percent != 7 || m.Step != "Step 1 of 3" || !m.CanPlay {
		t.Fatalf("%+v", m)
	}
	a, _ := testApp(t)
	a.st = Status{Kind: "play", Phase: "making", Active: true}
	if _, err := stopRun(a, In{}); err == nil {
		t.Error("the rebuild was stopped without a question")
	}
	if readMaking(filepath.Join(d, "none")) != nil {
		t.Error("nothing is made")
	}
}

func TestExplain(t *testing.T) {
	for _, x := range []struct {
		r     Result
		tail  string
		words string
	}{
		{Result{Code: 0x887A0006}, "", "driver"}, {Result{Code: 1, Found: Findings{Err: "D3D12 0x887E0003"}}, "", "Direct3D"}, {Result{Code: 0xC0000005}, "x os error 1455", "memory"},
		{Result{Code: 0x80000003}, "+0x2237178", "appdata0"}, {Result{Code: 0xC0000135}, "", "missing"}, {Result{Code: 77}, "", "0x0000004D"}, {Result{Found: Findings{Cannot: "no room"}, Code: 1}, "", "no room"},
	} {
		if what, try := explain("play", x.r, x.tail); !strings.Contains(what, x.words) || try == "" {
			t.Errorf("%+v: %s | %s", x.r, what, try)
		}
	}
	if w, _ := explain("play", Result{}, ""); w != "" {
		t.Error(w)
	}
}

func TestNativeFiles(t *testing.T) {
	d := t.TempDir()
	dir, cache := filepath.Join(d, "T"), filepath.Join(d, "c")
	tequilaAt(t, dir, "1.0.0", buildA)
	for _, f := range []string{"native/render.pack", "native/tequila.exe", "native/making/x"} {
		put(t, filepath.Join(dir, f), []byte("12345"))
	}
	for _, f := range []string{"pipelines/pc/a", "pipelines/blobs.bin", "shaders/aa/b", "textures/x"} {
		put(t, filepath.Join(cache, f), []byte("12345"))
	}
	if s := nativeState(dir, cache, ""); !s.Made || s.Size != 15 {
		t.Errorf("%+v", s)
	}
	if s := nativeState(dir, cache, buildA); !s.Made || s.Stale {
		t.Errorf("%+v", s)
	}
	if s := nativeState(dir, cache, buildB); s.Made || !s.Stale || s.Needed > 8<<30 { // Tequila was updated
		t.Errorf("%+v", s)
	}
	later := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(dir, "native", "tequila_native.dll"), later, later)
	if s := nativeState(dir, cache, ""); !s.Stale {
		t.Error("the pack is older than Tequila", s)
	}
	if n, err := cleanNative(dir, cache); err != nil || n != 20 || !look(dir).OK || !isFile(filepath.Join(cache, "shaders/aa/b")) || isDir(filepath.Join(cache, "pipelines/pc")) {
		t.Error(n, err)
	}
	put(t, filepath.Join(cache, "pipelines/pc/a"), []byte("1"))
	if n, err := cleanClassic(cache); err != nil || n != 10 || !isFile(filepath.Join(cache, "pipelines/pc/a")) || !isFile(filepath.Join(cache, "textures/x")) {
		t.Error(n, err)
	}
}

func TestOptiScaler(t *testing.T) {
	d := t.TempDir()
	tequilaAt(t, d, "1.0.0", buildA)
	for _, f := range optiFrom(d, "nvidia") {
		if f[0] != "" {
			put(t, f[0], []byte(filepath.Base(f[0])))
		}
	}
	if err := optiSync(d, false, "3x", "nvidia"); err != nil || !isFile(filepath.Join(d, "dxgi.dll")) {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(d, "OptiScaler.ini"))
	if !strings.Contains(string(b), "InterpolationCount=2\r\n") || !strings.Contains(string(b), `NvngxDlssPath=.\dlss`) {
		t.Error(string(b))
	}
	if err := optiSync(d, true, "2x", "nvidia"); err != nil || isFile(filepath.Join(d, "dxgi.dll")) || !isFile(filepath.Join(d, "native", "dxgi.dll")) {
		t.Error("the other engine", err)
	}
	if err := optiSync(d, true, "off", "nvidia"); err != nil || isFile(filepath.Join(d, "native", "dxgi.dll")) || isDir(filepath.Join(d, "native", "OptiScaler")) || !look(d).Native {
		t.Error("off", err)
	}
	put(t, filepath.Join(d, "dxgi.dll"), []byte("the player's"))
	if optiSync(d, false, "2x", "nvidia") == nil {
		t.Error("replaced a file of the player")
	}
	optiSync(d, false, "off", "nvidia")
	if b, _ := os.ReadFile(filepath.Join(d, "dxgi.dll")); string(b) != "the player's" {
		t.Error("the player's file is gone")
	}
}

func TestMods(t *testing.T) {
	a, d := testApp(t)
	b := a.box()
	dll := fakePE(true, "one")
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	for n, x := range map[string][]byte{"Pack/cool.dll": dll, "Pack/cool.ini": []byte("a=1"), "Pack/Cool/pic.png": {1}, "Pack/README.md": {1}, "Pack/setup.exe": {1}} {
		f, _ := w.Create(n)
		f.Write(x)
	}
	w.Close()
	p, err := planMod("cool-1.zip", z.Bytes())
	if err != nil || strings.Join(p.List, ",") != "mods/cool.dll,mods/Cool/pic.png,mods/cool.ini" || len(p.Left) != 2 {
		t.Fatalf("%+v %v", p.List, err)
	}
	now := time.Now()
	if err := b.install(p, now); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(b.mods(), "hand.asi"), fakePE(true, ""))
	put(t, filepath.Join(b.mods(), "old.dll"+offExt), dll)
	put(t, filepath.Join(b.mods(), "bad.dll"), []byte("text"))
	l := b.list()
	if len(l) != 4 {
		t.Fatalf("%+v", l)
	}
	by := func(n string) Mod {
		for _, m := range b.list() {
			if m.Name == n {
				return m
			}
		}
		t.Fatal("no mod", n)
		return Mod{}
	}
	if m := by("bad"); len(m.Problems) == 0 {
		t.Error("a text file as .dll must be reported")
	}
	if m := by("old"); m.On {
		t.Error("off")
	} else if b.set(m, true, time.Now()); !by("old").On {
		t.Error("switched on from the old way")
	}
	if err := b.set(by("cool-1"), false, time.Now()); err != nil || !isFile(filepath.Join(b.mods(), "disabled", "cool.dll")) || by("cool-1").On {
		t.Error("off", err)
	}
	put(t, filepath.Join(b.mods(), "cool.ini"), []byte("a=2"))
	p.Files["mods/cool.dll"] = fakePE(true, "two")
	if err := b.install(p, now.Add(time.Second)); err != nil || by("cool-1").On {
		t.Error("an update switched the mod on", err)
	}
	if x, _ := os.ReadFile(filepath.Join(b.mods(), "cool.ini")); string(x) != "a=2" {
		t.Error("the player's settings of the mod are gone")
	}
	if b.set(by("cool-1"), true, time.Now()); !by("cool-1").On {
		t.Error("on")
	}
	zp, err := b.backup(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.remove(by("cool-1"), now.Add(2*time.Second)); err != nil || isFile(filepath.Join(b.mods(), "cool.dll")) {
		t.Error("remove", err)
	}
	if m, _ := filepath.Glob(filepath.Join(b.mods(), "removed", "*", "mods", "cool.dll")); len(m) == 0 {
		t.Error("a removed mod must be kept")
	}
	if err := b.restore(filepath.Base(zp), now.Add(3*time.Second)); err != nil || !isFile(filepath.Join(b.mods(), "cool.dll")) || !isFile(filepath.Join(b.mods(), "hand.asi")) {
		t.Error("restore", err)
	}
	for n, x := range map[string]map[string][]byte{"dxgi": {"dxgi.dll": dll}, "engine": {"tequila.exe": dll, "a.dll": dll}, "text": {"readme.txt": {1}}, "deep": {"weird/x.dll": dll, "other/y.txt": {1}}, "x86": {"a.dll": []byte("MZ")}} {
		var z bytes.Buffer
		w := zip.NewWriter(&z)
		for f, y := range x {
			q, _ := w.Create(f)
			q.Write(y)
		}
		w.Close()
		p, err := planMod("x.zip", z.Bytes())
		if err == nil && n != "engine" || n == "engine" && len(p.Left) != 1 {
			t.Errorf("%s: %v %v", n, p.List, err)
		}
	}
	if p, err := planMod("v.zip", func() []byte {
		var z bytes.Buffer
		w := zip.NewWriter(&z)
		for _, f := range []string{"hid.dll", "vise_core.dll", "plugins/a.asi"} {
			q, _ := w.Create(f)
			q.Write(dll)
		}
		w.Close()
		return z.Bytes()
	}()); err != nil || len(p.Loader) != 2 {
		t.Error("a loader has to be named before the yes", p.Loader, err)
	}
	in := ModBox{Dir: filepath.Join(d, "Game", "Tequila")}
	put(t, filepath.Join(in.Dir, engineExe), nil)
	if in.mayChange(a.conf().Game) == nil {
		t.Error("changed mods in the game folder")
	}
}

func TestServer(t *testing.T) {
	a, _ := testApp(t)
	s, err := serve(a)
	if err != nil {
		t.Fatal(err)
	}
	call := func(url, origin, host, body string) (int, string) {
		q, _ := http.NewRequest("POST", url, strings.NewReader(body))
		if origin != "" {
			q.Header.Set("Origin", origin)
		}
		if host != "" {
			q.Host = host
		}
		r, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if c, b := call(s.url()+"api/state", "", "", ""); c != 200 || !strings.Contains(b, `"ok":true`) {
		t.Fatal(c, b[:min(len(b), 300)])
	}
	for _, x := range [][3]string{{"http://" + s.host + "/api/state", "", ""}, {"http://" + s.host + "/wrong/api/state", "", ""}, {s.url() + "api/state", "https://evil.example", ""}, {s.url() + "api/state", "", "evil.example"}} {
		if c, _ := call(x[0], x[1], x[2], ""); c != 404 {
			t.Error("reached", x, c)
		}
	}
	for _, x := range [][2]string{{"set", `{"ini":{"upscaler":"nonsense"}}`}, {"set", `{"opt":{"engine":"other"}}`}, {"set", `{"ini":{"reflex":"warp"}}`}, {"nothing", ``}, {"path", `{"what":"game","path":"C:/GTA5.exe"}`}, {"stop", `{}`}, {"browse", `{"what":"engine"}`}} {
		if _, b := call(s.url()+"api/"+x[0], "", "", x[1]); !strings.Contains(b, `"ok":false`) || !strings.Contains(b, `"error"`) {
			t.Error(x, b)
		}
	}
	if _, b := call(s.url()+"api/set", "", "", `{"ini":{"vignette":"off"},"opt":{"engine":"native"}}`); !strings.Contains(b, `"ok":true`) {
		t.Error(b)
	}
	if v := a.view(); v.Ini["vignette"] != "off" || v.Config.Opt["engine"] != "native" {
		t.Error("not kept")
	}
	if _, err := json.Marshal(a.view()); err != nil {
		t.Error(err)
	}
}

func TestSavesKeep(t *testing.T) {
	a, _ := testApp(t)
	put(t, filepath.Join(a.saves(), "SARC1", "v1", "1"), make([]byte, 296))
	if _, err := saveBackup(a, nil); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(a.saves(), "SARC1", "v1", "1"), []byte("newer"))
	l := listBackups(a.saveBackups())
	if _, err := saveRestore(a, In{"name": filepath.Base(l[0].Path)}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(a.saves(), "SARC1", "v1", "1")); len(b) != 296 || len(listBackups(a.saveBackups())) != 2 {
		t.Error("restore must keep both")
	}
}

func TestEndedWell(t *testing.T) {
	if !endedWell("x\ntitle: suspending (window gone) routines=2\ny") || endedWell("title: suspending (window gone)\nlarp: unhandled exception 0xc0000005 at x") || endedWell("x") {
		t.Error("a closed window is no crash")
	}
}

func TestPrivacy(t *testing.T) {
	p := privacy{`C:\Users\Jane Doe`, "Jane Doe", "JANES-PC"}
	s := p.clean(`C:\Users\Jane Doe\x JANES-PC password=abc 203.0.113.7:3000 a@b.com sixm-AAAA-BBBB-CCCC`)
	for _, x := range []string{"Jane", "JANES", "abc", "203.0", "a@b", "AAAA"} {
		if strings.Contains(s, x) {
			t.Error(x, "stayed in", s)
		}
	}
}

func TestSelfUpdate(t *testing.T) {
	p := os.Getenv("REALAPP")
	if p == "" {
		t.Skip("REALAPP is not set")
	}
	if _, v, err := readApp(p); err != nil || v != appVersion {
		t.Fatal(v, err)
	}
}

func TestOwnTequila(t *testing.T) {
	d := t.TempDir()
	a := newApp(filepath.Join(d, "L", "Paradise"), filepath.Join(d, "L"), nil)
	if a.connectOwn(filepath.Join(d, "Tequila")) {
		t.Error("connected nothing")
	}
	tequilaAt(t, filepath.Join(d, "Tequila"), "1.0.0", buildA)
	if !a.connectOwn(filepath.Join(d, "Tequila")) || !a.view().Engine.OK {
		t.Error("the Tequila beside Paradise is not used")
	}
	tequilaAt(t, filepath.Join(d, "Other"), "1.0.0", buildB)
	if a.connectOwn(filepath.Join(d, "Other")) {
		t.Error("replaced the player's choice")
	}
	if !strings.HasPrefix(overlayTheme, "obsidian;") || strings.Contains(overlayTheme, "fbbf24") {
		t.Error("the menu in the game needs Paradise's colors")
	}
}

func TestShadersLeft(t *testing.T) {
	var f Findings
	f.read("INFO larp_gpu::host: 59.6 fps, 9 draws/frame; dropped per frame: 0 without a host pipeline (23399 being made), 0 indirect executions")
	if !f.Counted || f.Left != 23399 {
		t.Fatal(f)
	}
	a := &App{cfg: freshConfig()}
	if a.unbuilt() {
		t.Error("a new player has nothing unfinished")
	}
	for n, want := range map[int]bool{-1: true, 23399: true, 40: false} {
		if a.cfg.Left = n; a.unbuilt() != want {
			t.Error(n)
		}
	}
}
