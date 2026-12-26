package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func header(title string, pct float64, at time.Time) []byte {
	b := make([]byte, 296)
	binary.LittleEndian.PutUint64(b[16:], uint64(at.Unix()))
	binary.LittleEndian.PutUint32(b[24:], uint32(pct*(1<<32)))
	for i, c := range utf16.Encode([]rune(title)) {
		binary.LittleEndian.PutUint16(b[36+2*i:], c)
	}
	return b
}

func putSave(dir, slot string, v int, h []byte) {
	d := filepath.Join(dir, "0009000000000001", "p", slot, fmt.Sprintf("v%d", v))
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "0"), []byte(slot), 0o644)
	os.WriteFile(filepath.Join(d, "1"), h, 0o644)
}

func TestTransfer(t *testing.T) {
	d := t.TempDir()
	local, roam := filepath.Join(d, "L"), filepath.Join(d, "R")
	mine := filepath.Join(local, "larp", "data", titleID, "saves")
	other := filepath.Join(local, "CNF-Larp-Community", "data", titleID, "saves")
	putSave(mine, "SARC0000~a", 1, header("Start", .01, fixedNow.Add(-time.Hour)))
	putSave(other, "SARC0001~b", 2, header("Old one", .30, fixedNow.Add(-9*time.Hour)))
	putSave(other, "SARC0001~b", 10, header("(Autosave) Dubious Provenance", .42, fixedNow))
	os.MkdirAll(filepath.Join(local, "tequila", "data", titleID, "saves"), 0o755) // empty
	os.MkdirAll(filepath.Join(local, "darner", "data", titleID, "saves", "x"), 0o755)
	os.WriteFile(filepath.Join(local, "darner", "data", titleID, "saves", "x", "1"), []byte("junk"), 0o644)
	s := findSources(local, roam, map[string]string{"again": filepath.Join(local, "CNF-Larp-Community")}, mine)
	if len(s) != 1 || s[0].Name != "LarpCity" || s[0].Mission != "Dubious Provenance" || s[0].Progress != 42 {
		t.Fatalf("%+v", s)
	}
	bk := filepath.Join(d, "bk")
	was, _ := hashTree(mine)
	src, _ := hashTree(other)
	if err := transfer(other, mine, bk, fixedNow); err != nil {
		t.Fatal(err)
	}
	now, _ := hashTree(mine)
	still, _ := hashTree(other)
	if now != src || still != src || len(listBackups(bk)) != 1 {
		t.Fatal("copy, source or backup is wrong")
	}
	if err := restoreBackup(listBackups(bk)[0], mine, fixedNow.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if h, _ := hashTree(mine); h != was {
		t.Fatal("going back failed")
	}
	if transfer(mine, mine, bk, fixedNow) == nil {
		t.Fatal("copied onto itself")
	}
	fresh := filepath.Join(d, "new", titleID, "saves") // a player with no saves here yet
	if err := transfer(other, fresh, bk, fixedNow); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{other, filepath.Dir(other), filepath.Join(local, "CNF-Larp-Community"), filepath.Join(local, "CNF-Larp-Community", "data", titleID)} {
		if _, ok := pickedSaves(p); !ok {
			t.Error("not found from", p)
		}
	}
	if _, ok := pickedSaves(d); ok {
		t.Error("accepted a wrong folder")
	}
}

func TestActiveRoot(t *testing.T) {
	d := t.TempDir()
	r := dataRoots(filepath.Join(d, "x", "vodka.exe"), "", d)
	if activeRoot(r) != filepath.Join(d, "larp", "data") {
		t.Fatal(activeRoot(r))
	}
	putSave(filepath.Join(d, "vodka", "data", titleID, "saves"), "SARC0000~a", 1, header("A", .1, fixedNow))
	if activeRoot(r) != filepath.Join(d, "vodka", "data") {
		t.Fatal(activeRoot(r))
	}
	putSave(filepath.Join(d, "x", "data", titleID, "saves"), "SARC0000~a", 1, header("A", .1, fixedNow))
	if activeRoot(dataRoots(filepath.Join(d, "x", "vodka.exe"), "", d)) != filepath.Join(d, "x", "data") {
		t.Fatal("portable folder ignored")
	}
}

func TestRealStorySaves(t *testing.T) {
	src, _ := filepath.Glob("/home/claude/amsrc/A*/saves")
	if len(src) == 0 {
		t.Skip()
	}
	for _, s := range stories {
		dst := filepath.Join(t.TempDir(), "saves")
		if err := restoreBackup(Backup{Path: filepath.Join(src[0], s.File)}, dst, fixedNow); err != nil {
			t.Fatal(err)
		}
		r, ok := readSource("x", dst)
		if !ok {
			t.Error("no slots in", s.File)
		}
		if testing.Verbose() {
			fmt.Println(s.File, "=>", r.line())
		}
	}
}

func TestModManager(t *testing.T) {
	d := t.TempDir()
	exe, mods, rec := filepath.Join(d, "vodka.exe"), filepath.Join(d, "mods"), filepath.Join(d, "p", "mods.json")
	p := ModPlan{Name: "Cool cars", Files: map[string][]byte{filepath.Join(mods, "a.ini"): []byte("i"), filepath.Join(mods, "cool.dll"): dll(), filepath.Join(mods, "sub", "b.dll"): dll()}}
	if err := p.install(); err != nil {
		t.Fatal(err)
	}
	addRecord(rec, p.record())
	os.WriteFile(filepath.Join(mods, "Trainer.asi"), dll(), 0o644)
	os.WriteFile(filepath.Join(mods, "notes.txt"), nil, 0o644)
	os.MkdirAll(filepath.Join(d, "plugins"), 0o755)
	os.WriteFile(filepath.Join(d, "plugins", "radio.asi"), dll(), 0o644)
	l := listMods(rec, exe, mods)
	if len(l) != 3 || l[0].Name != "Cool cars" || !l[0].On || len(l[0].Files) != 3 {
		t.Fatalf("%+v", l)
	}
	if err := switchMod(l[0], false); err != nil || isFile(filepath.Join(mods, "cool.dll")) || !isFile(filepath.Join(mods, "a.ini")) || isFile(filepath.Join(mods, "sub", "b.dll")) {
		t.Fatal("off", err)
	}
	if l = listMods(rec, exe, mods); len(l) != 3 || l[0].On {
		t.Fatalf("%+v", l)
	}
	os.WriteFile(filepath.Join(mods, "sub", "b.dll"), []byte("mine"), 0o644) // a clash must change nothing
	if switchMod(l[0], true) == nil || isFile(filepath.Join(mods, "cool.dll")) {
		t.Fatal("half switched")
	}
	os.Remove(filepath.Join(mods, "sub", "b.dll"))
	if err := switchMod(l[0], true); err != nil || !isFile(filepath.Join(mods, "cool.dll")) {
		t.Fatal("on", err)
	}
	if err := removeMod(l[0], rec, filepath.Join(d, "gone"), fixedNow); err != nil {
		t.Fatal(err)
	}
	if l = listMods(rec, exe, mods); len(l) != 2 || !isFile(filepath.Join(d, "gone", "20261225-100000 Cool cars", "mods", "cool.dll")) || !isFile(filepath.Join(mods, "notes.txt")) {
		t.Fatalf("%+v", l)
	}
	if o := listMods(rec, filepath.Join(d, "other", "vodka.exe"), filepath.Join(d, "other", "mods")); len(o) != 0 {
		t.Fatal(o)
	}
}

func fakeApp(v string) []byte {
	b := append(dll(), []byte("xx PARADISE-LAUNCHER/"+v+"/ yy")...)
	b[0x40+22], b[0x40+23] = 0x22, 0
	return b
}

func TestUpdate(t *testing.T) {
	if !newer("1.10.0", "1.9.9") || newer("1.6.0", "1.6.0") || newer("x", "1.0.0") || !newer("v2.0.0", "1.9.0") {
		t.Fatal("version order")
	}
	d := t.TempDir()
	for in, want := range map[string]string{"# c\r\n\r\nMe/Paradise\r\n": "Me/Paradise", "https://github.com/Me/Paradise.git": "Me/Paradise", "# only notes": "", "https://evil.example/a/b": "", "a/b/c": ""} {
		os.WriteFile(filepath.Join(d, "update.txt"), []byte(in), 0o644)
		if g := updateRepo(d); g != want {
			t.Errorf("%q: %q", in, g)
		}
	}
	z := mkzip(map[string][]byte{"Paradise/README.txt": nil, "Paradise/Paradise.exe": fakeApp("99.7.0")})
	rel := func(tag, sha string) string {
		return fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":"Paradise.zip","size":%d,"digest":"sha256:%s"}]}`, tag, len(z), sha)
	}
	good := fmt.Sprintf("%x", sha256.Sum256(z))
	files := map[string][]byte{"https://api.github.com/repos/Me/P/releases?per_page=30": []byte("[" + rel("v1.5.0", good) + "," + rel("v99.7.0", good) + "," + rel("nightly", good) + "]"),
		"https://github.com/Me/P/releases/download/v99.7.0/Paradise.zip": z, "https://github.com/Me/P/releases/download/v1.5.0/Paradise.zip": z}
	serve(files)
	l, err := listReleases("Me/P")
	if err != nil || len(l) != 2 || l[0].Version != "99.7.0" {
		t.Fatal(l, err)
	}
	b, err := l[0].get()
	if err != nil || !bytes.Equal(b, fakeApp("99.7.0")) {
		t.Fatal(err)
	}
	if _, err := l[1].get(); err == nil {
		t.Fatal("a file with the wrong version was accepted")
	}
	files["https://github.com/Me/P/releases/download/v99.7.0/Paradise.zip"] = append(z, 0)
	if _, err := l[0].get(); err == nil {
		t.Fatal("a changed download was accepted")
	}
	self := filepath.Join(d, "Paradise.exe")
	os.WriteFile(self, fakeApp(appVersion), 0o755)
	st := filepath.Join(d, "store")
	if err := keepSelf(self, st); err != nil || len(storedApps(st)) != 1 {
		t.Fatal(err)
	}
	if err := swapApp(self, b); err != nil {
		t.Fatal(err)
	}
	if _, v, _ := readApp(self); v != "99.7.0" || isFile(self+".new") || !isFile(self+".old") {
		t.Fatal("not swapped", v)
	}
	if o := olderApps("99.7.0", storedApps(st), l); len(o) != 2 || o[0].Version != appVersion || o[0].File == "" || o[1].Version != "1.5.0" {
		t.Fatalf("%+v", o)
	}
	for _, bad := range [][]byte{nil, []byte("MZ"), dll(), []byte("PK\x03\x04junk"), mkzip(map[string][]byte{"a.exe": fakeApp("1.0.0")})} {
		p := filepath.Join(d, "bad")
		os.WriteFile(p, bad, 0o644)
		if _, _, err := readApp(p); err == nil {
			t.Error("accepted a wrong file")
		}
	}
	if p := os.Getenv("REALAPP"); p != "" {
		if _, v, err := readApp(p); v != appVersion || err != nil {
			t.Fatal("real app:", v, err)
		}
	}
}

func TestWarm(t *testing.T) {
	d := t.TempDir()
	for i := 0; i < 4; i++ {
		os.WriteFile(filepath.Join(d, fmt.Sprint(i)), make([]byte, 1000), 0o644)
	}
	if n := warm([]string{d, filepath.Join(d, "none")}, 2500, func() bool { return false }); n != 2000 {
		t.Fatal(n)
	}
	if n := warm([]string{d}, 9999, func() bool { return true }); n != 0 {
		t.Fatal("did not stop")
	}
	if e := strings.Join(launchEnv(nil, "/v/vodka.exe", defaultOptions(), "", false), " "); !strings.Contains(e, "LARP_LAZY_PIPELINES=1") {
		t.Fatal(e)
	}
}

func TestNewest(t *testing.T) {
	on := []Release{{Version: "1.9.0", URL: "u"}, {Version: "1.10.0", URL: "u"}, {Version: "1.6.0", URL: "u"}}
	if r := newestApp("1.7.0", []Release{{Version: "1.10.0", File: "f"}}, on); r.Version != "1.10.0" || r.File != "f" {
		t.Fatal(r)
	}
	if r := newestApp("1.10.0", nil, on); r.Version != "" {
		t.Fatal(r)
	}
	a := App{Tab: tabOld, Older: make([]Release, 11)}
	if a.pages() != 3 || a.oldRows() != 5 {
		t.Fatal(a.pages(), a.oldRows())
	}
	if a.Page = 2; a.oldRows() != 1 {
		t.Fatal(a.oldRows())
	}
}
