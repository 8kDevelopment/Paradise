package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestHomestead(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "My VODKA & co")
	mods, removed := filepath.Join(bin, "mods"), filepath.Join(bin, "..", "Removed")
	put := func(p, s string) {
		p = filepath.Join(bin, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	read := func(p string) string { b, _ := os.ReadFile(filepath.Join(bin, p)); return string(b) }

	// Newest usable release: the installer app, Linux and drafts are passed over.
	files := map[string][]byte{"homestead.dll": append(dll(), "new"...), "Homestead/guide.html": []byte("guide"), "README.md": []byte("x")}
	for i := 0; i < 600; i++ {
		files[fmt.Sprintf("Homestead/pets/%d.jpg", i)] = []byte("pic")
	}
	z := mkzip(files)
	base := "https://git.gtahub.st/seven/homestead/releases/download/"
	as := func(tag string, names ...string) string {
		s := ""
		for _, n := range names {
			s += fmt.Sprintf(`,{"name":%q,"browser_download_url":"%s%s/%s"}`, n, base, tag, n)
		}
		return fmt.Sprintf(`{"tag_name":%q,"assets":[%s]}`, tag, s[1:])
	}
	sums := []byte(fmt.Sprintf("%064d  Homestead-0.4.1-pengvin.zip\n%x  Homestead-0.4.1.zip\n", 0, sha256.Sum256(z)))
	m := map[string][]byte{
		"https://git.gtahub.st/api/v1/repos/seven/homestead/releases?limit=20": []byte("[" + as("app-v1.1.0", "Homestead.exe", "SHA256SUMS.txt") + "," + as("v0.4.1", "Homestead-0.4.1-pengvin.zip", "Homestead-0.4.1.zip", "SHA256SUMS.txt") + "]"),
		base + "v0.4.1/Homestead-0.4.1.zip":                                    z,
		base + "v0.4.1/SHA256SUMS.txt":                                         sums,
	}
	serve(m)
	zp := filepath.Join(t.TempDir(), "h.zip")
	get := func() error {
		h, err := latestHomestead()
		if err != nil {
			return err
		}
		if h.Version != "0.4.1" {
			t.Fatal(h)
		}
		return h.get(zp)
	}
	if err := get(); err != nil { // from the releases page
		t.Fatal(err)
	}
	// From the maker's own list, in the exact form it has.
	m["https://git.gtahub.st/seven/homestead/raw/branch/main/update/mod.txt"] = []byte(fmt.Sprintf("Homestead mod 1\nversion 0.4.1\nsize %d\nsha256 %x\n", len(z), sha256.Sum256(z)))
	delete(m, "https://git.gtahub.st/api/v1/repos/seven/homestead/releases?limit=20")
	if err := get(); err != nil {
		t.Fatal(err)
	}

	// The ways players get it wrong: a folder too deep, a second copy, an old copy, one switched off.
	put("mods/Homestead-0.3.1/homestead.dll", "deep")
	put("mods/Homestead/homestead.dll", "inside")
	put("mods/homestead.dll", "old")
	put("mods/homestead.dll.off", "off")
	put("plugins/homestead.dll", "plugin")
	put("homestead.dll", "beside")
	put("mods/other.dll", "other")
	put("mods/Homestead/homestead.log", "log")
	put("mods/Homestead/guide.html", "old guide")
	n, err := putHomestead(zp, bin, mods, removed, fixedNow)
	if err != nil || n != 5 {
		t.Fatal(n, err)
	}
	if read("mods/homestead.dll") != string(files["homestead.dll"]) || read("mods/Homestead/guide.html") != "guide" || read("mods/Homestead/pets/599.jpg") != "pic" || read("mods/Homestead/homestead.log") != "log" || read("mods/other.dll") != "other" || present(filepath.Join(mods, "README.md")) {
		t.Fatal("wrong files", len(read("mods/homestead.dll")), read("mods/Homestead/guide.html"), read("mods/Homestead/pets/599.jpg"), read("mods/Homestead/homestead.log"), read("mods/other.dll"), present(filepath.Join(mods, "README.md")))
	}
	if l := strayHomesteads(bin, mods); len(l) != 0 {
		t.Fatal(l)
	}
	if g, _ := filepath.Glob(filepath.Join(mods, ".homestead-*")); len(g) != 0 {
		t.Fatal(g)
	}
	if c := tree(removed); strings.Count(c, "\n") != 5 || !strings.Contains(c, "=beside") || !strings.Contains(c, "=deep") {
		t.Fatal(c)
	}
	if n, err := putHomestead(zp, bin, mods, removed, fixedNow); n != 0 || err != nil { // again
		t.Fatal(n, err)
	}

	// Wrong zips change nothing.
	before := tree(bin)
	for _, f := range []map[string][]byte{{"homestead.dll": dll()}, {"homestead.dll": []byte("no"), "Homestead/a.jpg": nil}, {"a.dll": dll()}, {"homestead.dll": dll(), "Homestead/../../x": nil}} {
		os.WriteFile(zp, mkzip(f), 0o644)
		if _, err := putHomestead(zp, bin, mods, removed, fixedNow); err == nil || tree(bin) != before {
			t.Fatal("bad zip accepted")
		}
	}
	// One wrapper folder is fine.
	os.WriteFile(zp, mkzip(map[string][]byte{"Homestead-0.4.0/homestead.dll": dll(), "Homestead-0.4.0/Homestead/a.jpg": []byte("a")}), 0o644)
	if _, err := putHomestead(zp, bin, mods, removed, fixedNow); err != nil || read("mods/Homestead/a.jpg") != "a" {
		t.Fatal(err)
	}
	m[base+"v0.4.1/Homestead-0.4.1.zip"] = append(z, 1)
	if get() == nil {
		t.Fatal("changed download used")
	}

	// What its log says after a game.
	start := time.Now().Add(-time.Minute)
	log := func(s string) string {
		put("mods/Homestead/homestead.log", s)
		return homesteadTrouble(bin, mods, start)
	}
	if s := log("loaded into process 1\nanother homestead.dll already runs\nloaded into process 2\nready"); s != "" {
		t.Fatal(s)
	}
	if s := log("loaded into process 1\nanother homestead.dll already runs"); !strings.HasPrefix(s, "Two") {
		t.Fatal(s)
	}
	if s := homesteadTrouble(bin, mods, time.Now().Add(time.Hour)); !strings.Contains(s, "did not start") {
		t.Fatal(s)
	}
	os.Remove(filepath.Join(mods, homeDLL))
	if s := homesteadTrouble(bin, mods, start); s != "" {
		t.Fatal(s)
	}

	put("mods/homestead.dll", "x")
	for l, want := range map[string]string{"no image of the game's build": "1.0.2.1", "entry protection failed": "too old", "Homestead stopped: x": "with an error"} {
		if s := log("loaded into process 1\n" + l); !strings.Contains(s, want) {
			t.Fatal(l, s)
		}
	}
	// VODKA's extra mods folder, and the shared one only when the log blames a second copy.
	extra, local := filepath.Join(t.TempDir(), "extra"), t.TempDir()
	put("launcher-config.json", `{"paths":{"larpExe":"x","modsDir":`+strconv.Quote(extra)+`}}`)
	log("fine")
	if l := sharedMods(bin, mods, "", local); len(l) != 1 || l[0] != extra {
		t.Fatal(l)
	}
	log("another homestead.dll already runs")
	l2 := sharedMods(bin, mods, "", local)
	if len(l2) != 2 || l2[1] != filepath.Join(local, "larp", "mods") {
		t.Fatal(l2)
	}
	for _, d := range l2 {
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "homestead.dll"), []byte("second"), 0o644)
	}
	if l := strayHomesteads(bin, mods, l2...); len(l) != 2 {
		t.Fatal(l)
	}

	put("vise_core.dll", "x")
	for v, old := range map[string]bool{"0.9.8": true, "0.9.9": false, "0.9.10": false, "1.0.0": false} {
		if put("vise-bundle.json", `{"version":"`+v+`"}`); viseTooOld(bin) != old {
			t.Fatal(v)
		}
	}
	l := withHomestead([]Mod{{Repo: "a/1"}, {Repo: "a/2"}, {Repo: "a/3"}, {Repo: "a/4"}})
	if len(l) != 5 || l[3].Repo != homeRepo || l[4].Repo != "a/4" || len(withHomestead(l)) != 5 || len(withHomestead(nil)) != 1 {
		t.Fatal(l)
	}
	for n, ok := range map[string]bool{"Homestead-0.4.0.zip": true, "Homestead-0.4.0 (1).zip": true, "Homestead-0.2.0-rc.25.zip": true, "Homestead-0.4.0-pengvin.zip": false, "Homestead-0.4.0-windows-x64.zip": false} {
		if homeZipRe.MatchString(n) != ok {
			t.Fatal(n)
		}
	}
}
