package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func superZip(ver string, more map[string][]byte) []byte {
	m := map[string][]byte{"INSTALL.cmd": []byte("rem"), "packages/superman/vise.mod.json": []byte(`{"id":"superman","name":"SuperGTA","version":"` + ver + `","entry":"scripts/main.luau"}`),
		"packages/superman/scripts/main.luau": []byte("-- " + ver), "packages/superman/plugins/superman_guard.asi": dll(), "mods/stream/superman/fly.zcd": []byte("fly " + ver)}
	for k, v := range more {
		m[k] = v
	}
	return mkzip(m)
}

func TestSuperGTA(t *testing.T) {
	scanWait = 0
	side, bin := t.TempDir(), filepath.Join(t.TempDir(), "My VODKA & more")
	exe, removed := filepath.Join(bin, "vodka.exe"), filepath.Join(side, "Removed")
	put := func(p, s string) {
		p = filepath.Join(bin, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	read := func(p string) string { b, _ := os.ReadFile(filepath.Join(bin, p)); return string(b) }
	g := guidedFor("idannymz/supergta")
	if g == nil || guidedZip("SuperGTA-v1.2.0-by-DannyMZ (2).zip") != g || guidedZip("SuperGTAfake.zip") != nil || !segRe.MatchString("SuperGTA-v1.2.0-by-DannyMZ.zip") {
		t.Fatal("SuperGTA is not recognised")
	}
	unpack := func(b []byte) string {
		zp := filepath.Join(side, "any name.zip")
		os.WriteFile(zp, b, 0o644)
		if !isSuperZip(zp) {
			t.Fatal("renamed zip not recognised")
		}
		s, err := g.unpack(zp, filepath.Join(side, "inst"))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	noRun := func(string, []string) (int, string, error) { return -1, "", errors.New("VISE's installer was started") }
	install := func(b []byte) error { return installSuper(unpack(b), exe, removed, noRun, fixedNow) }
	put("vodka.exe", "")
	// Without VISE, and without one in the package, nothing changes.
	before := tree(bin)
	if err := install(superZip("1.2.0", nil)); err == nil || tree(bin) != before {
		t.Fatal(err)
	}
	// VISE is there but partly switched off, by Paradise and by VISE's own tools.
	put("xinput1_4.dll.off", "l")
	put("vise_core.dll", "c")
	put("ViceHook.dll", "h")
	put("plugins/vise-luau.asi.off", "p")
	put("plugins/.disabled/vise-vfs.asi", "p")
	put("vise-bundle.json", `{"version":"0.9.10"}`)
	put("vise.ini", "[vise]\r\nenable_overlay = false\r\nframe_gen_compat=safe\r\nother = false\r\n")
	put("mods/superman_guard.asi", "old") // from 1.1.0
	put("mods/superman_settings.ini", "mine")
	put("superman_settings.ini", "mine")
	put("mods/other.dll", "o")
	if err := install(superZip("1.1.5", nil)); err != nil {
		t.Fatal(err)
	}
	if read("vise.ini") != "[vise]\r\nenable_overlay = true\r\nframe_gen_compat=auto\r\nother = false\r\n" || !strings.Contains(read("vise.ini.before-supergta"), "= false\r\nframe") {
		t.Fatal(read("vise.ini"))
	}
	if exists(filepath.Join(bin, "mods", "superman_guard.asi")) || read("superman_settings.ini") != "mine" || read("mods/superman_settings.ini") != "mine" || read("mods/other.dll") != "o" ||
		read("mods/stream/superman/fly.zcd") != "fly 1.1.5" || exists(filepath.Join(bin, "supergta-old")) || viseLacks(bin) != "" {
		t.Fatal(tree(bin))
	}
	list := func() Installed {
		for _, m := range listMods(filepath.Join(side, "none"), exe, filepath.Join(bin, "mods")) {
			if m.Pkg != "" {
				return m
			}
		}
		return Installed{}
	}
	m := list()
	if m.Name != "SuperGTA" || m.Tag != "v1.1.5" || !m.On || !strings.Contains(strings.Join(needVISE([]Installed{m}), ""), "SuperGTA") {
		t.Fatalf("%+v", m)
	}
	// Off and on move the whole folder.
	on := tree(bin)
	if err := switchMod(m, false); err != nil || list().On || !exists(filepath.Join(bin, "packages", ".disabled", "superman", "scripts", "main.luau")) {
		t.Fatal(err, tree(bin))
	}
	if err := switchMod(list(), true); err != nil || tree(bin) != on {
		t.Fatal(err)
	}
	// A failed update puts the old version back.
	src := unpack(superZip("1.2.0", nil))
	os.Symlink("x", filepath.Join(filepath.Dir(src), "mods", "stream", "superman", "z.zcd"))
	if err := installSuper(src, exe, removed, noRun, fixedNow); err == nil || tree(bin) != on {
		t.Fatal(err, tree(bin))
	}
	// Update mods brings the newest version, and does nothing the second time.
	z, n := superZip("1.2.0", nil), "SuperGTA-v1.2.0-by-DannyMZ.zip"
	serve(map[string][]byte{"https://api.github.com/repos/iDannyMZ/SuperGTA/releases/latest": []byte(fmt.Sprintf(`{"tag_name":"v1.2.0","assets":[{"name":%q,"size":%d,"state":"uploaded","digest":"sha256:%x"}]}`, n, len(z), sha256.Sum256(z))),
		"https://github.com/iDannyMZ/SuperGTA/releases/download/v1.2.0/" + n: z})
	u := modUpdater{exe: exe, mods: filepath.Join(bin, "mods"), records: filepath.Join(side, "none"), removed: removed, root: filepath.Join(side, "up"), tags: modTags{filepath.Join(side, "v.json")}, say: func(string) {}, now: fixedNow, run: noRun}
	if r := u.all(); !strings.Contains(fmt.Sprint(r.Updated), "SuperGTA v1.2.0") || read("packages/superman/scripts/main.luau") != "-- 1.2.0" {
		t.Fatalf("%+v", r)
	}
	if r := u.all(); !strings.Contains(fmt.Sprint(r.Same), "SuperGTA v1.2.0") || strings.Contains(fmt.Sprint(r.Skipped), "SuperGTA") {
		t.Fatalf("%+v", r)
	}
	// It comes along to a new VODKA folder, but two versions never mix.
	next := t.TempDir()
	if _, err := bringMods(bin, next, filepath.Join(side, "none")); err != nil || sameTree(superPkg(bin), superPkg(next)) != "" || !isFile(filepath.Join(next, "mods", "stream", "superman", "fly.zcd")) {
		t.Fatal(err)
	}
	other := t.TempDir()
	os.MkdirAll(superPkg(other), 0o755)
	if _, err := bringMods(bin, other, filepath.Join(side, "none")); err != nil || isFile(filepath.Join(superPkg(other), pkgFile)) || exists(filepath.Join(other, "mods", "stream", "superman")) || !isFile(filepath.Join(other, "mods", "other.dll")) {
		t.Fatal(err, tree(other))
	}
	// Remove keeps everything in one place, and the settings stay.
	if err := removeMod(list(), filepath.Join(side, "none"), removed, fixedNow); err != nil || list().Pkg != "" || exists(filepath.Join(bin, "mods", "stream", "superman")) || read("superman_settings.ini") != "mine" {
		t.Fatal(err, tree(bin))
	}
	if !isFile(filepath.Join(removed, "20261225-100000 SuperGTA", "packages", "superman", pkgFile)) || !isFile(filepath.Join(removed, "20261225-100000 SuperGTA", "mods", "stream", "superman", "fly.zcd")) {
		t.Fatal(tree(removed))
	}
}

// TestRealSuperGTA installs the real package when SUPERZIP names it.
func TestRealSuperGTA(t *testing.T) {
	zp := os.Getenv("SUPERZIP")
	if zp == "" {
		t.Skip("no package")
	}
	bin, side := t.TempDir(), t.TempDir()
	exe := filepath.Join(bin, "vodka.exe")
	os.WriteFile(exe, nil, 0o644)
	if !isSuperZip(zp) {
		t.Fatal("not recognised")
	}
	s, err := guidedFor(superRepo).unpack(zp, side)
	if err != nil {
		t.Fatal(err)
	}
	ran := false // VISE's installer cannot run here, so this is also the way it goes when that one stops
	if err := installSuper(s, exe, side, func(string, []string) (int, string, error) { ran = true; return 1, "[ERROR] stopped", nil }, fixedNow); err != nil {
		t.Fatal(err)
	}
	if !ran || viseLacks(bin) != "" || sameTree(superPkg(filepath.Dir(s)), superPkg(bin)) != "" || sameTree(filepath.Join(filepath.Dir(s), "mods", "stream"), filepath.Join(bin, "mods", "stream", "superman", "..")) != "" {
		t.Fatal(viseLacks(bin))
	}
	for _, m := range listMods("", exe, filepath.Join(bin, "mods")) {
		t.Log(m.Name, m.Tag, m.On, m.Where)
	}
	b, _ := os.ReadFile(filepath.Join(bin, "vise-bundle.json"))
	t.Log(strings.Contains(string(b), `"packages"`))
}
