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

func TestUpdateMods(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "VODKA")
	mods, side := filepath.Join(bin, "mods"), t.TempDir()
	exe, rec := filepath.Join(bin, "vodka.exe"), filepath.Join(side, "mods.json")
	put := func(p, s string) {
		p = filepath.Join(bin, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	read := func(p string) string { b, _ := os.ReadFile(filepath.Join(bin, p)); return string(b) }
	v2 := append(dll(), "v2"...)
	gh := func(tag, name string, b []byte) []byte {
		return []byte(fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":%q,"size":%d,"state":"uploaded","digest":"sha256:%x"}]}`, tag, name, len(b), sha256.Sum256(b)))
	}
	car := mkzip(map[string][]byte{"mods/cool.dll": v2, "mods/cool.ini": []byte("new settings"), "mods/cool2.dll": v2})
	hz := mkzip(map[string][]byte{"homestead.dll": v2, "Homestead/GUIDE.md": []byte("g")})
	api, dl := "https://api.github.com/repos/", "https://github.com/"
	web := map[string][]byte{
		api + "a/cool/releases/latest":                            gh("v2", "cool.zip", car),
		dl + "a/cool/releases/download/v2/cool.zip":               car,
		api + "a/off/releases/latest":                             gh("v2", "off.dll", v2),
		dl + "a/off/releases/download/v2/off.dll":                 v2,
		api + "a/same/releases/latest":                            gh("v1", "same.dll", v2),
		api + "a/bad/releases/latest":                             gh("v2", "bad.dll", v2),
		dl + "a/bad/releases/download/v2/bad.dll":                 []byte("tampered"),
		homeBase + "raw/branch/main/update/mod.txt":               []byte(fmt.Sprintf("Homestead mod 1\nversion 0.4.1\nsize %d\nsha256 %x\n", len(hz), sha256.Sum256(hz))),
		homeBase + "releases/download/v0.4.1/Homestead-0.4.1.zip": hz,
	}
	serve(web)
	put("mods/cool.dll", "v1")
	put("mods/gone.dll", "v1")
	put("mods/cool.ini", "my settings")
	put("mods/off.dll.off", "v1")
	put("mods/same.dll", "v1")
	put("mods/bad.dll", "v1")
	put("mods/hand.dll", "v1")
	put("mods/homestead.dll", "v1")
	f := func(n ...string) (o []string) {
		for _, x := range n {
			o = append(o, filepath.Join(mods, x))
		}
		return
	}
	saveRecords(rec, []Installed{{Name: "Cool cars", Files: f("cool.dll", "gone.dll", "cool.ini")}, {Name: "Off", Files: f("off.dll"), Repo: "a/off", Tag: "v1"},
		{Name: "Same", Files: f("same.dll"), Repo: "a/same", Tag: "v1"}, {Name: "Bad", Files: f("bad.dll"), Repo: "a/bad", Tag: "v1"}})
	u := modUpdater{exe: exe, mods: mods, records: rec, removed: filepath.Join(side, "Removed"), root: filepath.Join(side, "inst"), tags: modTags{filepath.Join(side, "v.json")},
		known: []Mod{{Name: "Cool cars", Repo: "a/cool", Host: "github.com"}}, say: func(string) {}, now: fixedNow,
		run: func(string, []string) (int, string, error) { return 1, "", errors.New("not used") }}
	r := u.all()
	if fmt.Sprint(r.Updated) != "[Homestead 0.4.1 Cool cars v2 Off v2]" || fmt.Sprint(r.Same) != "[Same v1]" || len(r.Failed) != 1 || !strings.HasPrefix(r.Failed[0], "Bad: ") || len(r.Skipped) != 1 || !strings.HasPrefix(r.Skipped[0], "hand:") {
		t.Fatalf("%+v", r)
	}
	if read("mods/cool.dll") != string(v2) || read("mods/cool2.dll") != string(v2) || read("mods/cool.ini") != "my settings" || exists(filepath.Join(mods, "gone.dll")) {
		t.Fatal(tree(bin))
	}
	if exists(filepath.Join(mods, "off.dll")) || read("mods/off.dll.off") != string(v2) || read("mods/bad.dll") != "v1" || read("mods/hand.dll") != "v1" || read("mods/Homestead/GUIDE.md") != "g" {
		t.Fatal(tree(bin))
	}
	if c := tree(u.removed); !strings.Contains(c, "gone.dll=v1") || !strings.Contains(c, "cool.dll=v1") {
		t.Fatal(c)
	}
	if r = u.all(); len(r.Updated) != 0 || len(r.Same) != 4 { // a second run has nothing left to do
		t.Fatalf("%+v", r)
	}
	// A new version that would write over somebody else's file changes nothing.
	clash := mkzip(map[string][]byte{"mods/cool.dll": v2, "mods/hand.dll": v2})
	web[api+"a/cool/releases/latest"], web[dl+"a/cool/releases/download/v3/cool.zip"] = gh("v3", "cool.zip", clash), clash
	before := tree(bin)
	if r = u.all(); len(r.Failed) != 2 || tree(bin) != before {
		t.Fatalf("%+v", r)
	}
	if s := r.text(); !strings.Contains(s, "Failed, so the old version stays:\n") {
		t.Fatal(s)
	}
	// Half-way failure: everything goes back.
	p := ModPlan{Name: "Cool cars", Files: map[string][]byte{filepath.Join(mods, "cool.dll"): v2, filepath.Join(mods, "hand.dll", "x.dll"): v2}}
	if err := p.replace(Installed{Name: "Cool cars", On: true, Files: f("cool.dll", "cool2.dll", "cool.ini")}, u.removed, fixedNow.Add(1e9)); err == nil || tree(bin) != before {
		t.Fatal(err, tree(bin))
	}
}

func TestBringMods(t *testing.T) {
	d := t.TempDir()
	old, now, rec := filepath.Join(d, "0.9.1"), filepath.Join(d, "0.9.2"), filepath.Join(d, "r.json")
	put := func(p, s string) {
		p = filepath.Join(d, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	for _, p := range []string{"0.9.1/vodka.exe", "0.9.1/mods/a.dll", "0.9.1/mods/b.dll.off", "0.9.1/mods/Homestead/pets/1.jpg", "0.9.1/plugins/x.asi", "0.9.1/scripts/get-runtimes.ps1", "0.9.1/scripts/lib/a.luau",
		"0.9.1/xinput1_4.dll", "0.9.1/vise_core.dll", "0.9.1/vise.ini", "0.9.1/profiles/1.json"} {
		put(p, "old")
	}
	put("0.9.2/vodka.exe", "new")
	put("0.9.2/scripts/get-runtimes.ps1", "new")
	put("0.9.2/mods/b.dll", "mine")
	saveRecords(rec, []Installed{{Name: "A", Files: []string{filepath.Join(old, "mods", "a.dll")}, Repo: "o/a", Tag: "v1"}})
	if !hasMods(rec, filepath.Join(old, "vodka.exe"), filepath.Join(now, "vodka.exe")) || hasMods(rec, filepath.Join(now, "vodka.exe"), filepath.Join(old, "vodka.exe")) {
		t.Fatal("wrong folder has the mods")
	}
	before := tree(old)
	n, err := bringMods(old, now, rec)
	if err != nil || n != 8 || tree(old) != before {
		t.Fatal(n, err, tree(now))
	}
	c := tree(now)
	if !strings.Contains(c, "vodka.exe=new") || !strings.Contains(c, "get-runtimes.ps1=new") || !strings.Contains(c, "b.dll=mine") || strings.Contains(c, "b.dll.off") || !strings.Contains(c, "vise_core.dll=old") {
		t.Fatal(c)
	}
	l := listMods(rec, filepath.Join(now, "vodka.exe"), filepath.Join(now, "mods"))
	ok := false
	for _, m := range l {
		ok = ok || m.Name == "A" && m.Repo == "o/a" && m.Recorded
	}
	if !ok {
		t.Fatal(l)
	}
	if n, err := bringMods(old, now, rec); n != 0 || err != nil || len(loadRecords(rec)) != 2 {
		t.Fatal(n, err)
	}
	// Updating VODKA in Paradise keeps VISE and plugins, not only the mods folder.
	root := filepath.Join(d, "versions")
	put("versions/vodka/vodka.exe", "1")
	put("versions/vodka/mods/a.dll", "m")
	put("versions/vodka/plugins/x.asi", "p")
	put("versions/vodka/xinput1_4.dll", "l")
	put("versions/vodka/vise_core.dll", "c")
	put("versions/vodka.new/vodka.exe", "2")
	if _, err := swapVersion(root, "vodka", filepath.Join(root, "vodka.new")); err != nil {
		t.Fatal(err)
	}
	if c := tree(filepath.Join(root, "vodka")); !strings.Contains(c, "vodka.exe=2") || !strings.Contains(c, "x.asi=p") || !strings.Contains(c, "xinput1_4.dll=l") || !strings.Contains(c, "a.dll=m") || exists(filepath.Join(root, "vodka.old")) {
		t.Fatal(c)
	}
}
