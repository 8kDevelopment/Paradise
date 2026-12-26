package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The table is the engine's own list.
func TestEngineSets(t *testing.T) {
	b, err := os.ReadFile("tools/get-runtimes.ps1")
	if err != nil {
		t.Fatal(err)
	}
	ps := strings.ToLower(string(b))
	n := 0
	for _, s := range engineSets {
		if !strings.Contains(ps, strings.ToLower("Label = '"+s.Label+"'")) || s.Archive != "" && (!strings.Contains(ps, strings.ToLower(s.Archive)) || !strings.Contains(ps, s.ArchiveSHA)) {
			t.Error(s.ID)
		}
		if (s.Archive == "") == (s.Base == "") || !strings.HasPrefix(s.Archive+s.Base, "https://") || len(s.Files) == 0 {
			t.Error(s.ID, "source")
		}
		for _, f := range s.Files {
			n++
			if !strings.Contains(ps, strings.ToLower("'"+f.Name+"' '")+f.SHA+"'") || len(f.SHA) != 64 || !filepath.IsLocal(f.Name) {
				t.Error(s.ID, f)
			}
		}
	}
	if n != 29 && n < 25 {
		t.Error(n)
	}
	// Everything a card can ask for is in the table.
	for _, gpu := range []string{"NVIDIA GeForce RTX 5050", "NVIDIA GeForce RTX 3060", "AMD Radeon RX 9070 XT", "Intel(R) Arc(TM) B570 Graphics", ""} {
		h := Hardware{GPU: gpu}
		for _, g := range genChoices(h, "") {
			for _, id := range strings.Split(components(nvidia, h, chooseGen(settingsFor(0, true, nvidia, h, ""), Options{Gen: g}, h, "")), ",") {
				found := false
				for _, s := range engineSets {
					found = found || s.ID == id
				}
				if !found {
					t.Error(gpu, g, id)
				}
			}
		}
	}
}

func TestGetter(t *testing.T) {
	old, oldMirrors := engineSets, mirrors
	defer func() { engineSets, mirrors = old, oldMirrors }()
	core, xe := append(dll(), make([]byte, 200<<10)...), append(dll(), make([]byte, 150<<10)...)
	hash := func(b []byte) string {
		p := filepath.Join(t.TempDir(), "x")
		os.WriteFile(p, b, 0o644)
		s, _ := fileSHA(p)
		return s
	}
	z1, z2 := mkzip(map[string][]byte{"build/x64/D3D12Core.dll": core, "L.txt": []byte("l")}), mkzip(map[string][]byte{"bin/libxess_fg.dll": xe})
	engineSets = []engineSet{
		{"D3D12", "Core", "D3D12", "https://a/core.1.nupkg", hash(z1), "", []engineFile{{"D3D12Core.dll", hash(core), "build/x64/D3D12Core.dll"}, {"LICENSE.txt", hash([]byte("l")), "L.txt"}}},
		{"XeSS", "XeSS", "xess", "https://a/xess.zip", hash(z2), "", []engineFile{{"libxess_fg.dll", hash(xe), "bin/libxess_fg.dll"}}},
		{"FSR", "FSR", "fsr", "", "", "https://a/raw", []engineFile{{"sub/a.dll", hash(xe), "signed/a.dll"}}},
	}
	mirrors = map[string]string{"https://a/core.1.nupkg": "https://b/core"}
	files := map[string][]byte{"https://a/core.1.nupkg": z1, "https://a/xess.zip": z2, "https://a/raw/signed/a.dll": xe}
	calls := 0
	from := func(m map[string][]byte) func(string, string, int64) error {
		return func(u, dst string, _ int64) error {
			calls++
			if b, ok := m[u]; ok {
				return os.WriteFile(dst, b, 0o644)
			}
			return curlError(35)
		}
	}
	var log strings.Builder
	mk := func(have []string, r ...func(string, string, int64) error) getter {
		return getter{dir: filepath.Join(t.TempDir(), "My engine (3)"), have: have, routes: r, say: func(string) {}, log: func(s string) { log.WriteString(s + "\n") }}
	}
	full := func(g getter) bool {
		return same(filepath.Join(g.dir, "D3D12", "D3D12Core.dll"), hash(core)) && same(filepath.Join(g.dir, "xess", "libxess_fg.dll"), hash(xe)) && same(filepath.Join(g.dir, "fsr", "sub", "a.dll"), hash(xe))
	}
	const ids = "D3D12,XeSS,FSR"
	none := from(nil)

	first := mk(nil, from(files))
	if bad := first.all(ids); len(bad) != 0 || !full(first) || calls != 3 {
		t.Fatal(bad, calls)
	}
	if left, _ := filepath.Glob(filepath.Join(first.dir, "*", "*.part")); len(left) != 0 {
		t.Error(left)
	}
	calls = 0
	if bad := first.all(ids); len(bad) != 0 || calls != 0 {
		t.Error("nothing was missing", bad, calls)
	}
	// The second way works when the first is blocked, and when it brings a damaged file.
	g := mk(nil, none, from(map[string][]byte{"https://a/core.1.nupkg": []byte("junk")}), from(files))
	if bad := g.all(ids); len(bad) != 0 || !full(g) {
		t.Error(bad)
	}
	// The mirror.
	g = mk(nil, from(map[string][]byte{"https://b/core": z1}))
	bad := g.all(ids)
	if len(bad) != 2 || bad[0].Set.ID != "XeSS" || !same(filepath.Join(g.dir, "D3D12", "D3D12Core.dll"), hash(core)) || !strings.Contains(bad[0].Err.Error(), "secure connection") {
		t.Error("one failure must not stop the others", bad)
	}
	// Another engine on the PC has the files, so nothing is downloaded.
	g = mk([]string{first.dir}, none)
	if bad := g.all(ids); len(bad) != 0 || !full(g) {
		t.Error(bad)
	}
	// The player saved the archive with a browser.
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "Core.1 (1).nupkg"), z1, 0o644)
	os.WriteFile(filepath.Join(d, "xess.zip"), []byte("half a file"), 0o644)
	g = mk([]string{d}, none)
	if bad := g.all("D3D12,XeSS"); len(bad) != 1 || bad[0].Set.ID != "XeSS" {
		t.Error(bad)
	}
	// Play accepts another version of a file. The player's own check replaces it, and an empty file never counts.
	p := filepath.Join(first.dir, "xess", "libxess_fg.dll")
	os.WriteFile(p, append(xe, 1), 0o644)
	first.routes = []func(string, string, int64) error{none}
	if bad := first.all(ids); len(bad) != 0 {
		t.Error(bad)
	}
	first.routes, first.check = []func(string, string, int64) error{from(files)}, true
	if bad := first.all(ids); len(bad) != 0 || !full(first) {
		t.Error(bad)
	}
	os.WriteFile(p, nil, 0o644)
	first.check = false
	if bad := first.all(ids); len(bad) != 0 || !full(first) {
		t.Error("empty file", bad)
	}
	if !strings.Contains(log.String(), "way 1") {
		t.Error(log.String())
	}
	if e := placeError("X", os.ErrPermission).Error(); !strings.Contains(e, "write to X") {
		t.Error(e)
	}
	if e := placeError("X", errors.New("The process cannot access the file because it is being used by another process.")).Error(); !strings.Contains(e, "in use") {
		t.Error(e)
	}
}

// Real downloads: LIVE=1 go test -run TestLiveFiles
func TestLiveFiles(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip()
	}
	have := t.TempDir()
	g := getter{dir: t.TempDir(), have: []string{have}, routes: []func(string, string, int64) error{linuxCurl}, say: func(s string) { t.Log(s) }, log: func(s string) { t.Log(s) }}
	for _, p := range g.all(regexp.MustCompile(`\s`).ReplaceAllString(os.Getenv("LIVE"), "")) {
		t.Error(p.Set.Label, p.Err)
	}
	for _, s := range engineSets {
		for _, f := range s.Files {
			if p := filepath.Join(g.dir, s.Folder, f.Name); isFile(p) {
				t.Log("ok", s.Folder, f.Name, same(p, f.SHA))
			}
		}
	}
}
