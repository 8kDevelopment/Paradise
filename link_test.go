package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLinks(t *testing.T) {
	for s, want := range map[string]int{"paradise:update-mods": linkMods, "PARADISE://update-mods/": linkMods, "paradise:homestead": linkHome, "paradise:homestead?x=C:\\evil.zip": linkNone,
		"paradise:play": linkNone, "https://x/paradise:homestead": linkNone, "": linkNone} {
		if linkAction(s) != want {
			t.Error(s, linkAction(s))
		}
	}
	d, app := t.TempDir(), t.TempDir()
	exe := filepath.Join(d, "vodka.exe")
	conf := func(p, target string) {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(`{"theme":{},"paths":{"gameDir":"x","larpExe":`+strconv.Quote(target)+`}}`), 0o644)
	}
	c := filepath.Join(app, "app.skuza.vodka", "launcher-config.json")
	if coreVodka("", app) != "" {
		t.Fatal("no settings yet")
	}
	conf(c, exe)
	if coreVodka("", app) != "" {
		t.Fatal("missing file used")
	}
	os.WriteFile(exe, nil, 0o644)
	if coreVodka("", app) != exe {
		t.Fatal(coreVodka("", app))
	}
	for _, n := range []string{"vodka-launcher.exe", "cmd.exe"} {
		p := filepath.Join(d, n)
		os.WriteFile(p, nil, 0o644)
		conf(c, p)
		if coreVodka("", app) != "" {
			t.Fatal(n)
		}
	}
	// A portable Paradise Core keeps its settings beside vodka.exe.
	mine := filepath.Join(t.TempDir(), "vodka.exe")
	os.WriteFile(mine, nil, 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(mine), "vodka-portable.txt"), nil, 0o644)
	conf(filepath.Join(filepath.Dir(mine), "launcher-config.json"), mine)
	conf(c, exe)
	if coreVodka(mine, app) != mine {
		t.Fatal(coreVodka(mine, app))
	}
}

func TestInZip(t *testing.T) {
	tmp := `C:\Users\A B\AppData\Local\Temp`
	for p, want := range map[string]bool{tmp + `\Rar$EXa1.2.rartemp\Paradise-Core\vodka.exe`: true, `D:\vodka-win64\vodka.exe`: false, `C:\Users\A B\AppData\Local\Temperature\vodka.exe`: false} {
		if inZip(p, tmp) != want {
			t.Error(p)
		}
	}
	if inZip(`D:\x\vodka.exe`, "") {
		t.Error("no temp folder")
	}
}

func TestCore(t *testing.T) {
	d, app, temp := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "zip")
	write := func(p string, core bool) string {
		name := ".data"
		if core {
			name = ".paradis"
		}
		return peFile(p, name, []byte("the word .paradis in a file does not count"))
	}
	old, core := write(filepath.Join(d, "old", "vodka.exe"), false), write(filepath.Join(d, "core", "vodka.exe"), true)
	if isCore(old) || !isCore(core) || isCore("") || isCore(filepath.Join(d, "none.exe")) {
		t.Fatal("wrong file recognised")
	}
	for _, x := range []struct{ using, here, refused, want string }{
		{old, filepath.Dir(core), "", core}, {"", filepath.Dir(core), "", core}, {old, filepath.Dir(core), core, ""},
		{core, filepath.Dir(core), "", ""}, {old, filepath.Dir(old), "", ""}, {core, filepath.Dir(old), "", ""},
	} {
		if got := offerCore(x.using, x.here, x.refused, app, temp); got != x.want {
			t.Errorf("%+v: %s", x, got)
		}
	}
	// The one Paradise Core's launcher uses is found too, but never one inside a zip.
	c := filepath.Join(app, "app.skuza.vodka", "launcher-config.json")
	os.MkdirAll(filepath.Dir(c), 0o755)
	os.WriteFile(c, []byte(`{"paths":{"larpExe":`+strconv.Quote(core)+`}}`), 0o644)
	if got := offerCore(old, d, "", app, temp); got != core {
		t.Fatal(got)
	}
	z := write(filepath.Join(temp, "Rar$EX", "vodka.exe"), true)
	if got := offerCore(old, filepath.Dir(z), core, app, temp); got != "" {
		t.Fatal(got)
	}
}

// peFile writes a tiny Windows program with one part.
func peFile(p, name string, data []byte) string {
	b := make([]byte, 0x200)
	copy(b, "MZ")
	b[0x3c] = 0x40
	copy(b[0x40:], "PE\x00\x00\x64\x86\x01")
	h := b[0x58:]
	copy(h, name)
	binary.LittleEndian.PutUint32(h[8:], uint32(len(data)))
	binary.LittleEndian.PutUint32(h[16:], uint32(len(data)))
	binary.LittleEndian.PutUint32(h[20:], 0x200)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, append(b, data...), 0o644)
	return p
}

func TestCoreFromSource(t *testing.T) {
	d := t.TempDir()
	if !isCore(peFile(filepath.Join(d, "a.exe"), ".rsrc", append([]byte("icons"), coreName...))) || isCore(peFile(filepath.Join(d, "b.exe"), ".rsrc", []byte("Vodka"))) {
		t.Fatal("source build not recognised")
	}
	for p, want := range map[string]bool{"CORE_BUILT": true, "CORE_PATCHED": true, "CORE_PLAIN": false} {
		if f := os.Getenv(p); f != "" && isCore(f) != want {
			t.Error(p, f)
		}
	}
}

func TestSameConsole(t *testing.T) {
	a := strings.Join(launchArgs("g", Options{}), " ")
	if !strings.Contains(a, "--console series-s") || !strings.Contains(shaderArgs(false), "--console series-s") || strings.Contains(shaderArgs(true), "console") {
		t.Fatal(a, shaderArgs(false))
	}
}

func TestJoinEnv(t *testing.T) {
	d, now := t.TempDir(), time.Now()
	has := func(at time.Time) bool {
		e := joinEnv([]string{"A=1", "sixm_launch_join=1"}, d, at)
		if e[0] != "A=1" || len(e) > 2 {
			t.Fatal(e)
		}
		return len(e) == 2 && e[1] == "SIXM_LAUNCH_JOIN=1"
	}
	if has(now) {
		t.Fatal("no request, but asked to join")
	}
	os.MkdirAll(filepath.Dir(joinFile(d)), 0o755)
	os.WriteFile(joinFile(d), []byte("h:1 x free"), 0o644)
	if !has(now) || has(now.Add(20*time.Minute)) {
		t.Fatal("fresh and old requests are mixed up")
	}
}
