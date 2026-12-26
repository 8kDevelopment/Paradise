package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sample0 = "[picture]\r\n; Values: default, native, ultra quality, quality, balanced, performance, ultra performance. Takes effect at once.\r\nupscaler_mode = performance\r\n; Values: default, 20, 30, 40, 60. LARP_FRAME_RATE wins.\r\nframe_rate = default\r\n; Crowd density.\r\n; Values: default, 0%, 10%, 25%, 40%, 50%. Takes effect at once.\r\ncrowd_density = 100%\r\n; Values: default, 100%. x\r\ntraffic_density = 100%\r\ngamma = 12\r\n"

func TestEdit(t *testing.T) {
	out, n := editINI(sample0, settingsFor(0, true, nvidia, Hardware{}, ""))
	if n != 3 {
		t.Fatal(n, out)
	}
	for _, s := range []string{"upscaler_mode = quality\r\n", "frame_rate = 60\r\n", "crowd_density = 40%\r\n", "traffic_density = 100%\r\n", "gamma = 12\r\n"} {
		if !strings.Contains(out, s) {
			t.Error("missing", s)
		}
	}
}

func TestApplyBackup(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "larp", "data", titleID)
	os.MkdirAll(p, 0o755)
	f := filepath.Join(p, "settings.ini")
	os.WriteFile(f, []byte(sample0), 0o644)
	fs := settingsFiles(filepath.Join(d, "v", "vodka.exe"), "", d)
	if len(fs) != 1 {
		t.Fatal(fs)
	}
	for i := 0; i < 3; i++ {
		if _, e := applySettings(fs, settingsFor(i, true, nvidia, Hardware{}, "")); e != nil {
			t.Fatal(e)
		}
	}
	b, _ := os.ReadFile(f + ".before-paradise")
	if string(b) != sample0 {
		t.Fatal("backup changed")
	}
	if settingsFor(2, true, nvidia, Hardware{}, "")["frame_generation"] != "off" {
		t.Fatal("steady 30")
	}
}

func TestLaunch(t *testing.T) {
	o := defaultOptions()
	if s := strings.Join(launchArgs("g.exe", o), " "); s != "run g.exe --execute --console series-s -- -skipToIIS" {
		t.Fatal(s)
	}
	o.StreamMem, o.Async, o.Mods, o.RainFix = true, false, false, false
	if s := strings.Join(launchArgs("g.exe", o), " "); !strings.HasSuffix(s, "--stream-budget 3400 -- -skipToIIS") {
		t.Fatal(s)
	}
	e := "\n" + strings.Join(launchEnv([]string{"PATH=x", "larp_rain_fix=1"}, "/v/vodka-continued.exe", o, "60", true), "\n") + "\n"
	for _, w := range []string{"PATH=x", "LARP_ASYNC_COMPUTE=0", "LARP_NO_MODS=1", "LARP_WEATHER_FIX=1", "LARP_FRAME_RATE=60", "LARP_DATA_DIR=" + filepath.Join("/v", "data")} {
		if !strings.Contains(e, "\n"+w+"\n") {
			t.Error("missing", w)
		}
	}
	if strings.Contains(strings.ToUpper(e), "RAIN_FIX") || strings.Contains(e, "OWNED") {
		t.Error(e)
	}
}

func TestBackups(t *testing.T) {
	d := t.TempDir()
	r, bk := filepath.Join(d, "data"), filepath.Join(d, "bk")
	sv := filepath.Join(r, titleID, "saves")
	put := func(s string) {
		os.MkdirAll(filepath.Join(sv, "a"), 0o755)
		os.WriteFile(filepath.Join(sv, "a", "slot"), []byte(s), 0o644)
	}
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
	if _, e := makeBackup(savesDir([]string{r}), bk, now); e == nil {
		t.Fatal("no saves should fail")
	}
	put("one")
	if ok, e := makeBackup(savesDir([]string{r}), bk, now); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if ok, _ := makeBackup(sv, bk, now.Add(time.Minute)); ok {
		t.Fatal("unchanged saves were backed up again")
	}
	first := listBackups(bk)[0]
	put("two")
	if e := restoreBackup(first, sv, now); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(filepath.Join(sv, "a", "slot")); string(b) != "one" {
		t.Fatal(string(b))
	}
	if b, _ := os.ReadFile(filepath.Join(sv+".replaced-20261225-100000", "a", "slot")); string(b) != "two" {
		t.Fatal("current saves lost")
	}
	os.WriteFile(first.Path, []byte("broken"), 0o644)
	if restoreBackup(first, sv, now) == nil {
		t.Fatal("broken zip accepted")
	}
	if b, _ := os.ReadFile(filepath.Join(sv, "a", "slot")); string(b) != "one" {
		t.Fatal("saves touched by a broken backup")
	}
	for i := 0; i < 15; i++ {
		put(strings.Repeat("x", i+1))
		makeBackup(sv, bk, now.Add(time.Duration(i+2)*time.Minute))
	}
	if n := len(listBackups(bk)); n != keepBackups {
		t.Fatal(n)
	}
}

var fixedNow = time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
