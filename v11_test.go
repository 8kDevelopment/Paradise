package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func folderTree(t *testing.T, dir string) map[string]string {
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			b, _ := os.ReadFile(p)
			r, _ := filepath.Rel(dir, p)
			out[filepath.ToSlash(r)] = sumOf(b)
		}
		return nil
	})
	return out
}

// The real update of a player: 1.0.0 with his files, to 1.1.0, and back.
func TestRealUpdate(t *testing.T) {
	old, now := os.Getenv("TEQUILA_OLD_ZIP"), os.Getenv("TEQUILA_ZIP")
	if old == "" || now == "" {
		t.Skip("the zips are not here")
	}
	a, d := testApp(t)
	dir := filepath.Join(d, "T")
	say := func(string, int64, int64) {}
	r, err := zipCheck(old, nil)
	if err != nil || r.Version != "1.0.0" {
		t.Fatal(r, err)
	}
	if _, err := a.putEngine(old, r.Sha, r.Version, dir, say); err != nil {
		t.Fatal(err)
	}
	files := have(dir)
	if !files["old"] || locks(a.hard(), files, Options{"engine": "native"}).lockAny("+fine_hair") == "" {
		t.Error("1.0.0 must not offer what only 1.1.0 knows")
	}
	put(t, filepath.Join(dir, "native", "render.pack"), []byte("made"))
	put(t, filepath.Join(dir, "mods", "mine.dll"), fakePE(true, "m"))
	put(t, filepath.Join(dir, "dlss", "nvngx_dlss.dll"), []byte("nv"))
	put(t, iniPath(a.data()), []byte("[picture]\r\nupscaler = fsr\r\nupscaler = dlss\r\nmine = 7\r\nhdr_tonemap = photopic_drt\r\n"))
	put(t, filepath.Join(a.saves(), "SARC0015"), []byte("save"))
	a.edit(func(c *Config) {
		c.Opt = Options{"optiscaler": "3x", "dlss_int8": "auto-precision", "workers": "7", "frame_cap": "120"}
	})
	r, err = zipCheck(now, nil)
	if err != nil || r.Version != "1.1.0" || r.Build != known.Build {
		t.Fatal(r, err)
	}
	s, err := a.putEngine(now, r.Sha, r.Version, dir, say)
	if err != nil || !strings.Contains(s, "as before") {
		t.Fatal(s, err)
	}
	e := look(dir)
	if e.Version != "1.1.0" || e.Build != "156812b6f3e6-20261231111311" || !e.Pack {
		t.Fatalf("%+v", e)
	}
	if e = verify(dir, e, nil); e.Official != "yes" {
		t.Fatal(e.Changed)
	}
	text, _ := readText(iniPath(a.data()))
	if text != "[picture]\r\nupscaler = dlss\r\nmine = 7\r\nhdr_tonemap = photopic_drt\r\n" {
		t.Errorf("settings: %q", text)
	}
	if o := a.conf().Opt; o["optiscaler"] != "3x" || o.get("dlss_int8") != "off" || o["workers"] != "7" || o["frame_cap"] != "120" {
		t.Error("options", o)
	}
	for _, f := range []string{"mods/mine.dll", "dlss/nvngx_dlss.dll", "native/render.pack"} {
		if !isFile(filepath.Join(dir, f)) {
			t.Error("gone:", f)
		}
	}
	if p := a.packs(); len(p) != 1 || p[0].Why != "Before Tequila 1.1.0" || p[0].Tequila != "1.0.0" {
		t.Error("backup", p)
	}
	l, _ := engineList(a, nil)
	x := l.([]EngineLine)
	if len(x) != 2 || !x[0].Here || x[0].Version != "1.1.0" || x[1].Version != "1.0.0" || x[1].Local != "e5ae11a553eb-20261230034931" {
		t.Errorf("version menu: %+v", x)
	}
	if e, err = rollBack(dir, x[1].Local, time.Now()); err != nil || e.Version != "1.0.0" {
		t.Fatal(e, err)
	}
	if e = verify(dir, e, nil); e.Official != "yes" {
		t.Fatal("1.0.0 is mixed after going back", e.Changed)
	}
	if e, err = rollBack(dir, known.Build, time.Now().Add(time.Second)); err != nil || verify(dir, e, nil).Official != "yes" {
		t.Fatal("and forward again", err)
	}
	// the Tequila that came with Paradise updates the connected one without a download
	var z bytes.Buffer
	if zipFolder(&z, dir, known.Files, func(int64, int64) {}) != nil {
		t.Error("a good folder was refused")
	}
	put(t, filepath.Join(d, "one.zip"), z.Bytes())
	sha, _ := fileSHA(filepath.Join(d, "one.zip"))
	if _, err := a.putEngine(filepath.Join(d, "one.zip"), sha, known.Version, dir, say); err != nil || verify(dir, look(dir), nil).Official != "yes" {
		t.Error("from a folder", err)
	}
	put(t, filepath.Join(d, "bad", engineExe), []byte("x"))
	if zipFolder(&z, filepath.Join(d, "bad"), known.Files, func(int64, int64) {}) == nil {
		t.Error("took a folder that is not complete")
	}
	// a damaged zip changes nothing
	b, _ := os.ReadFile(now)
	b[len(b)/2] ^= 1
	bad := filepath.Join(d, "bad.zip")
	put(t, bad, b)
	before := folderTree(t, dir)
	if _, err := zipCheck(bad, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Error("took a damaged zip", err)
	}
	if _, err := a.putEngine(bad, known.Zip, "1.1.0", dir, say); err == nil || !reflect.DeepEqual(before, folderTree(t, dir)) {
		t.Error("a damaged zip changed files", err)
	}
}

func (l Locks) lockAny(k string) string { return first(l[k]["!"], l[k]["*"]) }

func TestDevReleases(t *testing.T) {
	sha := "sha256:" + strings.Repeat("c", 64)
	rel := func(v string) release { return release{Tag: v, Assets: []asset{{Name: zipName, Digest: sha, Size: 5}}} }
	l := engineReleases([]release{rel("v1.2.0")}, []release{rel("v1.2.0"), rel("v1.3.0-rc1"), rel("v1.3.0")})
	if len(l) != 3 || l[0].Version != "1.3.0" || !l[0].Dev || !l[0].Test || !strings.Contains(l[0].URL, "Ememas07/tequila") || l[2].Dev || !strings.Contains(l[2].URL, "recompdev/tequila") {
		t.Errorf("%+v", l)
	}
	a, _ := testApp(t)
	a.online.engine, a.online.dev = []release{rel("v0.8.0")}, []release{rel("v9.0.0")}
	if a.conf().Dev || a.view().Update != nil {
		t.Error("a test build was offered without being asked for")
	}
	a.edit(func(c *Config) { c.Dev = true })
	if u := a.view().Update; u == nil || u.Version != "9.0.0" {
		t.Error("the player's choice does nothing")
	}
}

func TestNewVars(t *testing.T) {
	l := Launch{Dir: "/t", Game: "/g/" + gameExe, Data: "/d", Cache: "/c", Logs: "/l", Opt: Options{"engine": "native"}, Ini: Values{}, HW: rtx50()}
	has := func(l Launch, shaders bool, k, want string) {
		t.Helper()
		if got, ok := l.vars(shaders)[k]; got != want || ok != (want != "") {
			t.Errorf("%s = %q, not %q (shaders %v, %v)", k, got, want, shaders, l.Opt)
		}
	}
	for _, sh := range []bool{false, true} {
		has(l, sh, "LARP_MEMORY_GOVERNOR", "watch")
		has(l, sh, "LARP_PC_RENDER_HAIR", "")
		has(l, sh, "LARP_PC_TURN_SMOOTH", "")
		x := l
		x.Opt = Options{"engine": "native", "memory_governor": "on", "fine_hair": "off", "smooth_turns": "on", "rr_water": "on", "amd_foliage": "on"}
		has(x, sh, "LARP_MEMORY_GOVERNOR", "")
		has(x, sh, "LARP_PC_RENDER_HAIR", "0")
		has(x, sh, "LARP_PC_TURN_SMOOTH", "1")
		has(x, sh, "LARP_RR_WATER", "1")
		has(x, sh, "LARP_KILLS_GO_ON", "all")
		x.Old = true // Tequila 1.0.0 knows none of these
		for _, k := range []string{"LARP_MEMORY_GOVERNOR", "LARP_PC_RENDER_HAIR", "LARP_PC_TURN_SMOOTH", "LARP_RR_WATER", "LARP_KILLS_GO_ON"} {
			has(x, sh, k, "")
		}
	}
	has(l, false, "LARP_MESH_PACK", "") // off by itself in 1.1.0
	l.Opt = with(l.Opt, "console_detail", "on")
	for _, k := range consoleDetail {
		has(l, false, k, "0")
	}
	c := l
	c.Opt = Options{"engine": "classic", "memory_governor": "off", "amd_foliage": "on"}
	has(c, false, "LARP_MEMORY_GOVERNOR", "")
	has(c, true, "LARP_KILLS_GO_ON", "all")
	c.Ini = Values{"upscaler_mode": "0.75"}
	has(c, false, "LARP_UPSCALER_SCALE", "0.75")
	c.Ini = Values{"upscaler_mode": "quality"}
	has(c, false, "LARP_UPSCALER_SCALE", "")
	l.Ini = Values{"upscaler_mode": "0.75"}
	has(l, false, "LARP_UPSCALER_SCALE", "") // Native reads the file
	for v, ok := range map[string]bool{"10": true, "33": true, "1000": true, "9": false, "1001": false, "033": false, "33.5": false, "auto": true, "off": true} {
		if optionOf["frame_cap"].valid(v) != ok {
			t.Error("frame cap", v)
		}
	}
	for v, ok := range map[string]bool{"0.33": true, "0.75": true, "1.0": true, "0.32": false, "1.01": false, "75": false, "NaN": false, "quality": true} {
		if (settingOf["upscaler_mode"].value(v) != "") != ok {
			t.Error("render scale", v)
		}
	}
	if settingOf["draw_scale"].value("0.75") != "" {
		t.Error("only the upscaler takes any part")
	}
}

func TestAutoSize(t *testing.T) {
	for _, x := range []struct {
		console, engine, display string
		screens                  []Screen
		ini, want                string
	}{
		{"series-x", "classic", "default", []Screen{{1, 2560, 1440, true}}, "", "2560x1440"},
		{"series-x", "classic", "default", []Screen{{1, 1920, 1080, true}}, "", "1920x1080"},
		{"series-x", "classic", "default", []Screen{{1, 3440, 1440, true}}, "", "2560x1440"},
		{"series-x", "classic", "default", []Screen{{1, 1600, 900, true}}, "", "1280x720"},
		{"series-x", "classic", "default", []Screen{{1, 1080, 1920, true}}, "", "1280x720"},
		{"series-x", "classic", "default", []Screen{{1, 3840, 2160, true}}, "", ""},
		{"series-s", "classic", "default", []Screen{{1, 2560, 1440, true}}, "", ""},
		{"series-s", "classic", "default", []Screen{{1, 1280, 800, true}}, "", "1280x720"},
		{"series-x", "classic", "default", nil, "", ""},
		{"series-x", "native", "2", []Screen{{1, 1920, 1080, true}, {2, 2560, 1440, false}}, "", "2560x1440"},
		{"series-x", "classic", "2", []Screen{{1, 1920, 1080, true}, {2, 2560, 1440, false}}, "", "1920x1080"},
		{"series-x", "native", "9", []Screen{{1, 1920, 1080, true}}, "", "1920x1080"},
		{"series-x", "classic", "default", []Screen{{1, 2560, 1440, true}}, "[picture]\nresolution = 3840x2160\n", ""},
		{"series-x", "classic", "default", []Screen{{1, 2560, 1440, true}}, "resolution = 3840x2160\nresolution = default\n", "2560x1440"},
	} {
		h := rtx50()
		h.Screens = x.screens
		l := Launch{Dir: "/t", Game: "/g/" + gameExe, Opt: Options{"console": x.console, "engine": x.engine, "display": x.display}, Ini: Values{}, HW: h, Chosen: chosenSize(x.ini)}
		if got := l.vars(false)["LARP_RESOLUTION"]; got != x.want {
			t.Errorf("%+v: %q", x, got)
		}
	}
	l := Launch{Dir: "/t", Game: "/g/" + gameExe, Opt: Options{"console": "series-x", "ultrawide": "on"}, HW: Hardware{Screens: []Screen{{1, 3440, 1440, true}}}}
	if l.vars(false)["LARP_RESOLUTION"] != "" {
		t.Error("ultrawide takes the screen in the game")
	}
	l.Opt = Options{"resolution": "3440x1440"}
	if l.vars(false)["LARP_RESOLUTION"] != "3440x1440" {
		t.Error("the player's own size")
	}
}

func TestHardware11(t *testing.T) {
	for v, n := range map[float64]int{0: 0, 3.9: 4, 6: 6, 7.8: 8, 9.9: 8, 10: 10, 12: 10, 32: 10} {
		if (Hardware{VRAM: v}).tier() != n {
			t.Error(v)
		}
	}
	if !(Hardware{CPU: "AMD Ryzen 7 7800X3D 8-Core Processor", Cores: 8, Phys: 8}).smtOff() || (Hardware{CPU: "AMD Ryzen 7 7800X3D 8-Core Processor", Cores: 16, Phys: 8}).smtOff() || (Hardware{CPU: "AMD Ryzen 7 7700X", Cores: 8, Phys: 8}).smtOff() {
		t.Error("SMT")
	}
	files := map[string]bool{"optiscaler": true, "opti-stream": true, "int8": true, "mfg": true, "streamline": true, "fsr": true, "fsr-fg": true, "xess": true, "xess-fg": true}
	amd := Hardware{GPU: "AMD Radeon RX 7800 XT", Vendor: "amd", VRAM: 16, RT: 11}
	if w := locks(amd, files, Options{}).why("+optiscaler", "3x"); w != "" {
		t.Error("AMD can use it from 1.1.0 on:", w)
	}
	files["opti-stream"] = false
	if locks(amd, files, Options{}).why("+optiscaler", "3x") == "" {
		t.Error("not without all of Streamline")
	}
	old := Hardware{GPU: "NVIDIA GeForce RTX 3060", Vendor: "nvidia", VRAM: 12, RT: 11}
	if locks(old, files, Options{"optiscaler": "2x"}).why("+dlss_int8", "auto-precision") == "" || locks(old, files, Options{"dlss_int8": "m-int8"}).why("+optiscaler", "2x") == "" || locks(old, files, Options{}).why("+dlss_int8", "m-int8") != "" {
		t.Error("OptiScaler and INT8 must exclude each other, and only while one is on")
	}
	if locks(old, files, Options{}).why("depth_of_field", "cutscenes") == "" || locks(old, files, Options{"engine": "native"}).why("depth_of_field", "cutscenes") != "" {
		t.Error("cutscenes only in Native")
	}
	d := t.TempDir()
	tequilaAt(t, d, "1.1.0", buildA)
	for _, f := range optiFrom(d, "nvidia") {
		if f[0] != "" {
			put(t, f[0], []byte("x"))
		}
	}
	put(t, filepath.Join(d, "dlss-int8", "dlssg_sm86.dll"), nil)
	l := Launch{Dir: d, Game: "/g/" + gameExe, Opt: Options{"optiscaler": "4x", "dlss_int8": "m-int8"}, HW: old}
	if v := l.vars(false); v["LARP_OPTISCALER_XEFG_MULT"] != "4" || v["LARP_DLSS_INT8"] != "" || v["LARP_NATIVE_STREAMLINE"] != "" {
		t.Error(v)
	}
	l.Opt = with(l.Opt, "engine", "native")
	if l.vars(false)["LARP_NATIVE_STREAMLINE"] != "0" {
		t.Error("Native has to leave Streamline to OptiScaler")
	}
}

func TestOptiScaler11(t *testing.T) {
	d := t.TempDir()
	tequilaAt(t, d, "1.1.0", buildA)
	for _, f := range optiFrom(d, "amd") {
		if f[0] != "" {
			put(t, f[0], []byte(filepath.Base(f[0])))
		}
	}
	ini, nat := filepath.Join(d, "OptiScaler.ini"), filepath.Join(d, "native")
	clean := folderTree(t, d)
	if err := optiSync(d, false, "4x", "nvidia"); err != nil {
		t.Fatal(err)
	}
	menu := "; OptiScaler\n[Upscalers]\nDx12Upscaler = dlss\nRRUpscaler = dlssd\n\n[FrameGen]\n; which one\nEnabled = true\nFGInput = NvngxFG\nFGOutput = auto\nFGNvngxReplacement = dlssg-to-xefg\n\n[DLSSG]\nInterpolationCount = 1\nOverrideInterpolationCount = auto\nOverrideForceDMFG = true\nFramerateTargetDMFG = 60.000000\n\n[Menu]\nShortcutKey = 0x2D\n"
	put(t, ini, []byte(menu))
	if err := optiSync(d, false, "4x", "nvidia"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(ini)
	for _, w := range []string{"ShortcutKey = 0x2D\n", "FramerateTargetDMFG = 60.000000\n", "OverrideInterpolationCount = auto\n", "InterpolationCount = 3\n", "; which one\n", "[XeFG]\nInterpolationCount=3\n"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%q is not in\n%s", w, b)
		}
	}
	if m := mergeINI(string(b), optiINI(4, `.\dlss`, "nvidia")); m != string(b) {
		t.Errorf("a second merge changes it:\n%s", m)
	}
	for i := 0; i < 2; i++ {
		if err := optiSync(d, false, "off", "nvidia"); err != nil {
			t.Fatal(err)
		}
	}
	now := folderTree(t, d)
	if now[optiSaved] == "" {
		t.Error("the player's own settings are gone")
	}
	delete(now, optiSaved)
	if !reflect.DeepEqual(now, clean) {
		t.Error("something stayed", now)
	}
	if err := optiSync(d, false, "4x", "nvidia"); err != nil || isFile(filepath.Join(d, optiSaved)) {
		t.Fatal(err)
	}
	if x, _ := os.ReadFile(ini); string(x) != string(b) {
		t.Error("the settings are not back")
	}
	optiSync(d, false, "off", "nvidia")
	os.Remove(filepath.Join(d, optiSaved))
	if err := optiSync(d, true, "2x", "amd"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(nat, "OptiScaler.ini"))
	if !strings.Contains(string(b), "Dx12Upscaler=xess\r\nRRUpscaler=auto") || !strings.Contains(string(b), "FGInput=upscaler\r\nFGOutput=dlssg") || !isFile(filepath.Join(nat, "OptiScaler", "streamline", "sl.pcl.dll")) {
		t.Error("AMD", string(b))
	}
	if err := optiSync(d, true, "off", "amd"); err != nil || isDir(filepath.Join(nat, "OptiScaler")) || !reflect.DeepEqual(folderTree(t, d), clean) {
		t.Error("AMD off", err)
	}
	if optiSync(d, true, "2x", "") != nil || isFile(filepath.Join(nat, "dxgi.dll")) {
		t.Error("an unknown card must not get it")
	}
}

func TestSettingsPack(t *testing.T) {
	a, d := testApp(t)
	tequilaAt(t, filepath.Join(d, "Tequila"), "1.1.0", buildB)
	put(t, iniPath(a.data()), []byte("[picture]\r\nupscaler = dlss\r\nupscaler_mode = 0.6\r\naudio_device_name = Kopfhörer\r\nstrange = 5\r\n"))
	put(t, filepath.Join(a.data(), "bindings.ini"), []byte("MoveUp = Z\nToggleFirstPerson = F7\n"))
	a.edit(func(c *Config) {
		c.Opt = Options{"vsync": "on", "resolution": "2560x1440", "frame_cap": "77"}
	})
	presetSave(a, In{"name": "Mine"})
	when := time.Date(2026, 12, 31, 14, 5, 9, 0, time.Local)
	p, err := a.pack(false, "", when)
	if err != nil || packName(when) != "paradise-settings-2026-12-31_14-05-09.json" {
		t.Fatal(err, packName(when))
	}
	b, _ := json.Marshal(p)
	for _, no := range []string{"Kopfh", "2560x1440", "strange"} {
		if strings.Contains(string(b), no) {
			t.Error("an export tells about this PC:", no)
		}
	}
	text, _ := readText(iniPath(a.data()))
	opt := a.conf().Opt
	whole, err := a.backupAll("test", when)
	if err != nil {
		t.Fatal(err)
	}
	if x, _ := a.backupAll("test", when); x == whole {
		t.Error("two backups in one second overwrite each other")
	}
	// another player's settings on top, then the export, then the backup
	if _, err := a.importNow([]byte(`{"paradiseSettings":"1","settings":{"upscaler":"fsr","bvh_quality":"ultra","nothing":"1","texture_quality":"9"},"options":{"vsync":"off","frame_cap":"5000"},"keys":"MoveUp = W\n"}`), false); err != nil {
		t.Fatal(err)
	}
	ini, _ := loadIni(a.data())
	if ini["upscaler"] != "fsr" || ini["upscaler_mode"] != "" || ini["audio_device_name"] == "" || a.conf().Opt["resolution"] != "2560x1440" || a.conf().Opt.get("vsync") != "off" || !strings.Contains(a.keysText(), "= W") {
		t.Error("import", ini, a.conf().Opt)
	}
	if n, _ := readText(iniPath(a.data())); !strings.Contains(n, "strange = 5") {
		t.Error("a line nobody knows is gone")
	}
	if _, err := a.importNow(b, false); err != nil {
		t.Fatal(err)
	}
	if ini, _ = loadIni(a.data()); ini["upscaler"] != "dlss" || ini["upscaler_mode"] != "0.6" || a.conf().Opt["frame_cap"] != "77" || len(a.conf().Custom) != 1 || !strings.Contains(a.keysText(), "= Z") {
		t.Error("the own export", ini, a.conf().Opt, a.keysText())
	}
	a.edit(func(c *Config) { c.Opt = Options{} })
	put(t, iniPath(a.data()), nil)
	if _, err := settingsRestore(a, In{"name": whole}); err != nil {
		t.Fatal(err)
	}
	if n, _ := readText(iniPath(a.data())); n != text || !reflect.DeepEqual(a.conf().Opt, opt) {
		t.Errorf("a backup has to bring back everything: %q %v", n, a.conf().Opt)
	}
	if _, err := settingsRestore(a, In{"name": "../../x"}); err == nil {
		t.Error("left the folder")
	}
	if _, err := a.importNow([]byte(`{"format":"tequila-settings","version":1,"launch":{"vsync":true},"settings":{"upscaler":"fsr"}}`), false); err != nil {
		t.Error("a file of Tequila's launcher", err)
	}
	for _, bad := range []string{`{}`, `x`, `{"format":"tequila-settings","version":2}`} {
		if _, err := a.importNow([]byte(bad), false); err == nil {
			t.Error("took", bad)
		}
	}
	for i := 0; i < 30; i++ {
		a.backupAll("many", when.Add(time.Duration(i)*time.Minute))
	}
	if n := len(a.packs()); n != packKeep {
		t.Error("kept", n)
	}
}

func TestHotkeys(t *testing.T) {
	l := readHotkeys("MoveUp = W\nRS = F2, Shift\nToggleNeuralRendering = none\nToggleFirstPerson = F2\n[other]\nToggleOnFoot = F1\n")
	if l[0].Key != "" || l[1].Key != "F5" || l[3].Key != "F2" || l[3].Taken != "RS" || l[5].Key != "F12" {
		t.Errorf("%+v", l)
	}
	in := "# mine\r\nMoveUp = W\r\nToggleOnFoot = F5\r\ntoggleonfoot = F9\r\n\r\n[other]\r\nx = 1\r\n"
	out, err := setHotkey(in, "ToggleOnFoot", "Home")
	if err != nil || out != "# mine\r\nMoveUp = W\r\nToggleOnFoot = Home\r\n\r\n[other]\r\nx = 1\r\n" {
		t.Errorf("%q %v", out, err)
	}
	if out, _ = setHotkey(in, "Screenshot", ""); out != "# mine\r\nMoveUp = W\r\nToggleOnFoot = F5\r\ntoggleonfoot = F9\r\nScreenshot = none\r\n\r\n[other]\r\nx = 1\r\n" {
		t.Errorf("%q", out)
	}
	for _, x := range [][2]string{{"ToggleOnFoot", "F10"}, {"ToggleOnFoot", "Mouse1"}, {"ToggleOnFoot", "F6"}, {"MoveUp", "F4"}, {"ToggleOnFoot", "a=b"}} {
		if _, err := setHotkey(in, x[0], x[1]); err == nil {
			t.Error("took", x)
		}
	}
	a, d := testApp(t)
	if _, err := hotkeySet(a, In{"id": "CycleAutoCenter", "key": "F4"}); err != nil || readHotkeys(a.keysText())[4].Key != "F4" {
		t.Error(err)
	}
	put(t, filepath.Join(d, "Game", "bindings.ini"), []byte("MoveUp = W\n"))
	if _, err := hotkeySet(a, In{"id": "CycleAutoCenter", "key": "F4"}); err == nil {
		t.Error("wrote into the game folder")
	}
}

func TestBenchmark(t *testing.T) {
	if len(scenes) != 10 || scenes[0].Measured != 40 || scenes[0].Seconds < 60 {
		t.Fatalf("%+v", scenes[0])
	}
	ids := func(l ...string) []string { return l }
	one, _, err := composeScenes(ids("day-baseline"))
	if err != nil || one != scenes[0].text {
		t.Error("one scene alone is its own file")
	}
	text, names, err := composeScenes(ids("crowd-traffic", "day-baseline", "crowd-traffic"))
	if err != nil || len(names) != 2 {
		t.Fatal(names, err)
	}
	if !strings.Contains(text, "benchmark suite\nwanted 0\nempty on\nplayer hide\n\ngo north") || strings.Count(text, "\ngo ") != 5 || strings.Count(text, "empty off") != 3 || strings.Count(text, "benchmark ") != 1 {
		t.Error(text)
	}
	if _, _, err := composeScenes(ids("../x")); err == nil {
		t.Error("took a path")
	}
	sum := func(s string) (n, m int) {
		for _, w := range steps2(s) {
			if w[0] == "measure" {
				var k int
				json.Unmarshal([]byte(w[2]), &k)
				if k < 1 || k > 60 {
					t.Error("Tequila takes 1 to 60 seconds:", w)
				}
				n, m = n+k, m+1
			}
		}
		return
	}
	for _, s := range scenes {
		for _, by := range []float64{0.5, 1, 2, 3, 4} {
			x, err := scaleScene(s.text, by)
			n, _ := sum(x)
			if err != nil || float64(n) < float64(s.Measured)*by-3 || float64(n) > float64(s.Measured)*by+3 {
				t.Error(s.ID, by, n, s.Measured, err)
			}
			for _, w := range steps2(x) {
				if (w[0] == "camera" || w[0] == "glide") && (len(w) < 6 || len(w) > 7) {
					t.Error(s.ID, w)
				}
			}
		}
	}
	a, d := testApp(t)
	src := filepath.Join(d, "data", titleID)
	for _, f := range []string{"saves/SARC0001/a", "saves/SARC0015/b", "saves/sarc0015~1/c", "saves/profile", "settings.ini", "screenshots/x.png", "profiles/p2/z", "logs/l"} {
		put(t, filepath.Join(src, f), []byte(f))
	}
	before := folderTree(t, src)
	to := filepath.Join(d, "copy")
	if err := benchCopy(src, to); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for f := range folderTree(t, to) {
		got = append(got, f)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != "saves/SARC0015/b,saves/profile,saves/sarc0015~1/c,settings.ini" || !reflect.DeepEqual(before, folderTree(t, src)) {
		t.Error(got)
	}
	if os.Symlink(d, filepath.Join(src, "saves", "link")) == nil && benchCopy(src, filepath.Join(d, "copy2")) == nil {
		t.Error("followed a link")
	}
	r := filepath.Join(a.benchDir(), "20261231-140000")
	put(t, filepath.Join(r, "suite.json"), []byte(`{"Scenes":["day-baseline"],"Length":"1","Preset":"high"}`))
	put(t, filepath.Join(r, "summary.json"), []byte(`{"outcome":"completed","stops":[{"name":"north","status":"passed","measures":[{"name":"north-turn","frames":1200,"duration_ms":20000,"fps":60,"p99_ms":25,"worst_ms":40,"unfocused":false},{"name":"b","frames":600,"duration_ms":20000,"p99_ms":50,"worst_ms":100}]},{"name":"south","status":"failed","error":"no present progress"}]}`))
	x := a.benchRuns()
	if len(x) != 1 || x[0].FPS != 45 || x[0].Low != 10 || x[0].High != 60 || x[0].Avg != 22.2 || x[0].Worst != 100 || x[0].Rows[0].One != 40 || len(x[0].Failed) != 1 || x[0].When != "2026-12-31 14:00" {
		t.Errorf("%+v", x)
	}
	if a.benchWhy() == "" {
		t.Error("an old Tequila has no such benchmark")
	}
	if _, err := benchDelete(a, In{"id": ".."}); err == nil {
		t.Error("deleted something else")
	}
}

func zipBytes(files map[string][]byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, d := range files {
		w, _ := z.Create(n)
		w.Write(d)
	}
	z.Close()
	return b.Bytes()
}

func lcp1(file string, data []byte) []byte {
	b := append([]byte("LCP1"), 1, 0, 0, 0)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(file)))
	b = append(b, file...)
	b = binary.LittleEndian.AppendUint64(b, 4096)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
	o, n := sha256.Sum256([]byte("old")), sha256.Sum256(data)
	return append(append(append(b, o[:]...), n[:]...), data...)
}

func TestModManager2(t *testing.T) {
	a, _ := testApp(t)
	b := a.box()
	now := time.Now()
	tick := func() time.Time { now = now.Add(time.Second); return now }
	add := func(name string, files map[string][]byte) []string {
		t.Helper()
		p, err := planMod(name, zipBytes(files))
		if err != nil {
			t.Fatal(name, err)
		}
		notes, err := b.add(p, tick())
		if err != nil {
			t.Fatal(name, err)
		}
		return notes
	}
	by := func(n string) *Mod {
		for _, m := range b.list() {
			if m.Name == n {
				return &m
			}
		}
		return nil
	}
	on := func(f string) bool { return isFile(filepath.Join(b.Dir, filepath.FromSlash(f))) }
	base := folderTree(t, b.Dir)
	same := func(what string) {
		t.Helper()
		n := folderTree(t, b.Dir)
		for f := range n {
			if strings.HasPrefix(f, "mods/removed/") {
				delete(n, f)
			}
		}
		if !reflect.DeepEqual(n, base) {
			t.Errorf("%s: %v", what, n)
		}
	}
	lib := fakePE(true, "zlib")
	// two mods with the same library: one copy, which goes over to the other when the first is off or gone
	add("one.zip", map[string][]byte{"one.dll": fakePE(true, "1"), "zlib1.dll": lib})
	if n := add("two.zip", map[string][]byte{"two.dll": fakePE(true, "2"), "zlib1.dll": lib}); len(n) != 1 || by("two").Shares != 1 || len(by("two").Problems) != 0 {
		t.Error("shared", n, by("two"))
	}
	if err := b.set(*by("one"), false, tick()); err != nil || !on("mods/zlib1.dll") || on("mods/one.dll") || by("two").Shares != 0 || by("one").Shares != 1 {
		t.Error("handing over", err, by("one"), by("two"))
	}
	if err := b.set(*by("one"), true, tick()); err != nil || !by("one").On || len(by("one").Problems)+len(by("two").Problems) != 0 {
		t.Error(err, by("one"), by("two"))
	}
	if err := b.remove(*by("two"), tick()); err != nil || !on("mods/zlib1.dll") || by("two") != nil || by("one").Shares != 0 {
		t.Error("the owner is gone, the other keeps the library", err, by("one"))
	}
	if err := b.remove(*by("one"), tick()); err != nil || on("mods/zlib1.dll") {
		t.Error("nobody needs it any more", err)
	}
	same("both removed")
	// everything back, step by step
	for i := 0; i < 6; i++ {
		if _, err := b.undo(tick()); err != nil {
			t.Fatal("undo", i, err)
		}
	}
	same("undone")
	if len(b.load()) != 0 {
		t.Error(b.load())
	}
	if _, err := b.undo(tick()); err == nil {
		t.Error("undid nothing")
	}
	if es, _ := os.ReadDir(b.store()); len(es) != 0 {
		t.Error("libraries nobody needs stay in the store")
	}
	// a file changed by hand
	add("cool.zip", map[string][]byte{"cool.dll": fakePE(true, "c"), "cool.ini": []byte("a=1")})
	put(t, filepath.Join(b.mods(), "cool.ini"), []byte("a=2"))
	if len(by("cool").Changed) != 0 {
		t.Error("the player's settings are no change")
	}
	put(t, filepath.Join(b.mods(), "cool.dll"), fakePE(true, "patched by hand"))
	if m := by("cool"); len(m.Changed) != 1 {
		t.Error("not seen", m)
	} else if err := b.accept(*m, tick()); err != nil || len(by("cool").Changed) != 0 {
		t.Error("accept", err)
	}
	// another mod takes a file over
	n := add("newcool.zip", map[string][]byte{"cool.dll": fakePE(true, "new"), "extra.dll": fakePE(true, "e")})
	if by("cool") != nil || by("newcool") == nil || len(b.list()) != 1 {
		t.Error("replace", n, b.list())
	}
	if w, err := b.undo(tick()); err != nil || w != "Installed: newcool" || by("cool") == nil || on("mods/extra.dll") {
		t.Error("undo of a replacement", w, err)
	}
	if x, _ := os.ReadFile(filepath.Join(b.mods(), "cool.ini")); string(x) != "a=2" {
		t.Error("the settings of the mod")
	}
	b.remove(*by("cool"), tick())
	// optional parts only, with sounds
	add("horns.zip", map[string][]byte{"README.md": {1}, "optional/horn.luau": []byte(`play("horns/a.wav")`), "optional/horns/a.wav": {1, 2}})
	if !on("scripts/horn.luau") || !on("scripts/horns/a.wav") {
		t.Error("optional", folderTree(t, b.Dir))
	}
	b.remove(*by("horns"), tick())
	if p, _ := planMod("x.zip", zipBytes(map[string][]byte{"a.dll": lib, "optional/b.dll": lib})); strings.Join(p.List, ",") != "mods/a.dll" {
		t.Error("optional parts beside a mod stay out", p.List)
	}
	// patches for Native
	add("Sky.zip", map[string][]byte{"sky.patch": lcp1("levels.rpf", []byte("blue"))})
	if m := by("Sky"); m == nil || !m.On || !on("mods/compat/sky/patches/sky.patch") {
		t.Fatal("patch", b.list())
	}
	if err := b.set(*by("Sky"), false, tick()); err != nil || by("Sky").On || !on("mods/compat/sky/disabled.txt") {
		t.Error("patch off", err)
	}
	if err := b.set(*by("Sky"), true, tick()); err != nil || !by("Sky").On || on("mods/compat/sky/disabled.txt") {
		t.Error("patch on", err)
	}
	if err := b.remove(*by("Sky"), tick()); err != nil || isDir(filepath.Join(b.mods(), "compat", "sky")) {
		t.Error("patch removed", err)
	}
	os.MkdirAll(filepath.Join(b.mods(), "compat", "empty", "patches"), 0o755)
	if len(b.list()) != 0 {
		t.Error("an empty folder is no mod")
	}
	os.RemoveAll(filepath.Join(b.mods(), "compat"))
	for n, x := range map[string][]byte{"short": []byte("LCP1"), "path": lcp1("../x.rpf", []byte("a")), "exe": lcp1("game.exe", []byte("a")), "damaged": append(lcp1("a.rpf", []byte("a"))[:87], 'b')} {
		if _, err := planMod(n+".zip", zipBytes(map[string][]byte{"a.patch": x})); err == nil {
			t.Error("took the patch", n)
		}
	}
	if _, err := planMod("raw.zip", zipBytes(map[string][]byte{"levels/hash_0123456789abcdef": {1}})); err == nil || !strings.Contains(err.Error(), "raw parts") {
		t.Error("raw parts", err)
	}
	same("all removed")
	// VISE packages keep their folders
	p, err := planMod("shop.zip", zipBytes(map[string][]byte{"shop/packages/my-shop/vise.mod.json": []byte("{}"), "shop/packages/my-shop/main.luau": {1}, "shop/packages/my-shop/ui/a.png": {1}}))
	if err != nil || strings.Join(p.List, ",") != "packages/my-shop/main.luau,packages/my-shop/vise.mod.json,packages/my-shop/ui/a.png" {
		t.Error(p.List, err)
	}
	// a failure in the middle takes everything back
	put(t, filepath.Join(b.Dir, "scripts", "x.luau", "folder"), nil)
	before := folderTree(t, b.Dir)
	p, _ = planMod("half.zip", zipBytes(map[string][]byte{"a.dll": lib, "x.luau": {1}}))
	if _, err := b.add(p, tick()); err == nil || !reflect.DeepEqual(before, folderTree(t, b.Dir)) || len(b.load()) != 0 {
		t.Error("half an installation stayed", err)
	}
}

// The real packages, when they are on this PC.
func TestRealMods(t *testing.T) {
	d := os.Getenv("REAL_MODS")
	if d == "" {
		t.Skip("REAL_MODS is not set")
	}
	a, _ := testApp(t)
	b := a.box()
	now := time.Now()
	get := func(n string) ModPlan {
		x, err := os.ReadFile(filepath.Join(d, n))
		if err != nil {
			t.Fatal(err)
		}
		p, err := planMod(n, x)
		if err != nil {
			t.Fatal(n, err)
		}
		return p
	}
	base := folderTree(t, b.Dir)
	v := get("VISE-Runner-Bundle-1.2.2-windows-x64.zip")
	if _, err := b.add(v, now); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"vise_core.dll", "ViceHook.dll", "xinput1_4.dll", "vise.ini", "native/ViceHook.dll", "native/xinput1_4.dll", "plugins/vise-luau.asi", "profiles/1.0.2.1.json", "native/vise_core.dll", "native/plugins/vise-luau.asi", "native/profiles/1.0.2.1.json"} {
		if !isFile(filepath.Join(b.Dir, f)) {
			t.Error("missing", f)
		}
	}
	for f := range folderTree(t, b.Dir) {
		if strings.Contains(f, ".disabled") || strings.Contains(f, "examples") || strings.HasSuffix(f, ".ps1") || strings.HasSuffix(f, ".zip") {
			t.Error("should not be installed:", f)
		}
	}
	p := get("dazacode.phone-kit-0.3.0.zip")
	if _, err := b.add(p, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if !isFile(filepath.Join(b.Dir, "native", "plugins", "phone-kit.asi")) || !isFile(filepath.Join(b.Dir, "scripts", "phone_kit", "sdk", "phone-kit.js")) || !isFile(filepath.Join(b.Dir, "plugins", "PhoneKit", "phone-kit-host.exe")) {
		t.Error("Native needs its own copy")
	}
	for _, m := range b.list() {
		if len(m.Problems) > 0 {
			t.Error(m.Name, m.Problems)
		}
	}
	h := get("ViceHook-0.36.0-windows-x64.zip")
	if strings.Join(h.List, ",") != "mods/ViceHook.dll,mods/ViceJS.asi,mods/ViceLua.asi,mods/ViceLuau.asi,mods/ViceMenu.asi,mods/ViceModSdk.asi" {
		t.Error(h.List)
	}
	for i := 0; i < 2; i++ {
		if _, err := b.undo(now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	n := folderTree(t, b.Dir)
	for f := range n {
		if strings.HasPrefix(f, "mods/removed/") {
			delete(n, f)
		}
	}
	if !reflect.DeepEqual(n, base) {
		t.Error("undo left something")
	}
}
