package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dll() []byte {
	b := make([]byte, 0x80)
	copy(b, "MZ")
	b[0x3c] = 0x40
	copy(b[0x40:], "PE\x00\x00\x64\x86")
	b[0x40+23] = 0x20
	return b
}

func mkzip(f map[string][]byte) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, d := range f {
		w, _ := z.Create(n)
		w.Write(d)
	}
	z.Close()
	return b.Bytes()
}

func serve(m map[string][]byte) {
	fetch = func(url, dst string, max int64) error {
		if d, ok := m[url]; ok {
			return os.WriteFile(dst, d, 0o644)
		}
		return errors.New("404 " + url)
	}
}

func ghRelease(name string, d []byte) []byte {
	return []byte(fmt.Sprintf(`{"tag_name":"v1","assets":[{"name":%q,"size":%d,"state":"uploaded","digest":"sha256:%x"}]}`, name, len(d), sha256.Sum256(d)))
}

func TestModInstall(t *testing.T) {
	try := func(name string, body, sent []byte, prep func(bin string)) (ModPlan, string, error) {
		bin := t.TempDir()
		if prep != nil {
			prep(bin)
		}
		serve(map[string][]byte{"https://api.github.com/repos/a/b/releases/latest": ghRelease(name, body),
			"https://github.com/a/b/releases/download/v1/" + name: sent})
		p, err := planMod(Mod{Name: "M", Repo: "a/b", Host: "github.com"}, filepath.Join(bin, "vodka.exe"), filepath.Join(bin, "mods"))
		return p, bin, err
	}
	good := mkzip(map[string][]byte{"Cool-1.0/mods/cool.dll": dll(), "Cool-1.0/mods/cool.ini": []byte("x"), "Cool-1.0/README.md": nil})
	p, bin, err := try("cool.zip", good, good, nil)
	if err != nil || len(p.Files) != 2 || p.install() != nil || !isFile(filepath.Join(bin, "mods", "cool.dll")) {
		t.Fatal(err, p.Paths())
	}
	if p.install() == nil {
		t.Fatal("overwrote an existing mod")
	}
	if !isFile(filepath.Join(bin, "mods", "cool.dll")) {
		t.Fatal("failed install removed the old mod")
	}
	if _, _, err := try("cool.dll", dll(), append(dll(), 1), nil); err == nil {
		t.Fatal("wrong checksum accepted")
	}
	for n, z := range map[string]map[string][]byte{
		"traversal": {"mods/../../evil.dll": dll()}, "proxy": {"mods/version.dll": dll()}, "exe": {"mods/a.dll": dll(), "setup.exe": dll()},
		"not a dll": {"mods/a.dll": []byte("MZ")}, "no code": {"mods/a.ini": nil}, "drive": {"C:/a.dll": dll()}, "asi without loader": {"a.asi": dll()},
	} {
		b := mkzip(z)
		if p, _, err := try("x.zip", b, b, nil); err == nil {
			t.Error("accepted", n, p.Paths())
		}
	}
	vise := func(bin string) {
		os.WriteFile(filepath.Join(bin, "vise.ini"), nil, 0o644)
		os.WriteFile(filepath.Join(bin, "vise_core.dll"), nil, 0o644)
	}
	if p, bin, err := try("a.asi", dll(), dll(), vise); err != nil || p.Paths()[0] != filepath.Join(bin, "plugins", "a.asi") {
		t.Fatal(err)
	}
}

func TestModList(t *testing.T) {
	m, err := parseMods([]byte(`{"mods":[{"id":"x","name":"Low","repo":"a/b","forge":"github","status":"listed","likes":9,"works":[]},
	{"id":"y","name":"Works","repo":"c/d","status":"listed","likes":1,"category":"fun","summary":"Rain\nstuff","works":[{"build":"vodka","yes":3,"n":3}]},
	{"id":"z","name":"Hidden","repo":"a/b","status":"removed"},{"id":"q","name":"Bad","repo":"../x","status":"listed"}]}`))
	if err != nil || len(m) != 2 || m[0].Name != "Works" || m[0].Summary != "Rain stuff" || len(filterMods(m, "rain")) != 1 {
		t.Fatal(err, m)
	}
}

func TestVersions(t *testing.T) {
	root := t.TempDir()
	z := mkzip(map[string][]byte{"vodka-rdna/vodka.exe": []byte("new"), "vodka-rdna/shader-replace/a": nil})
	rel := `{"tag_name":"v2","assets":[{"name":"vodka-rdna-win64.zip","browser_download_url":"https://h/z"},{"name":"vodka-nr-win64.zip","browser_download_url":"https://h/n"},{"name":"SHA256SUMS.txt","browser_download_url":"https://h/s"}]}`
	files := map[string][]byte{forge + "api/v1/repos/VGLALALA/vodka-rdna/releases/latest": []byte(rel), "https://h/z": z,
		"https://h/s": []byte(fmt.Sprintf("%x  vodka-rdna-win64.zip\n", sha256.Sum256(z)))}
	serve(files)
	p, err := getVersion(root, versions[1])
	if err != nil || !isFile(p) {
		t.Fatal(p, err)
	}
	sv := filepath.Join(filepath.Dir(p), "data", "s")
	os.MkdirAll(filepath.Dir(sv), 0o755)
	os.WriteFile(sv, []byte("mine"), 0o644)
	if p, err = getVersion(root, versions[1]); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(sv); string(b) != "mine" || isDir(filepath.Join(root, "vodka-rdna.old")) {
		t.Fatal("player data lost in update")
	}
	files["https://h/z"] = append([]byte{0}, z...)
	if _, err = getVersion(root, versions[1]); err == nil || !isFile(p) {
		t.Fatal("bad download used")
	}
}

func TestStories(t *testing.T) {
	src, _ := filepath.Glob("/home/claude/amsrc/A*/saves")
	if len(stories) != 11 || len(src) == 0 {
		t.Skip("story saves not on this machine")
	}
	serve(nil)
	for _, s := range stories {
		d := t.TempDir()
		p, err := s.get(filepath.Join(d, "c"), src[0])
		if err != nil {
			t.Fatal(s.File, err)
		}
		dst := filepath.Join(d, "saves")
		if err := restoreBackup(Backup{Path: p}, dst, fixedNow); err != nil {
			t.Fatal(s.File, err)
		}
		if f, _ := saveTree(dst); len(f) < 3 || !strings.Contains(f[0], "0009000000000001") {
			t.Fatal(s.File, len(f))
		}
	}
}

func TestTranslationsFit(t *testing.T) {
	setLang("en")
	c := newCanvas("1")
	for _, l := range languages {
		c.language(l.ID)
		if len(l.S) != len(languages[0].S) {
			t.Fatal(l.ID)
		}
		for i, s := range l.S {
			for _, r := range s {
				if _, a := c.fonts["small~"].G[string(r)]; !a && !thaiMark(r) {
					if _, b := c.ext["small"].G[string(r)]; !b {
						ok := false
						for k := range c.ext["small"].G {
							ok = ok || strings.HasPrefix(k, string(r))
						}
						if !ok {
							t.Errorf("%s: no letter %q in %q", l.ID, r, s)
						}
					}
				}
			}
			max := 430.0
			switch {
			case i < 6:
				max = 80
			case i >= 12 && i <= 16 || i >= 23 && i <= 37:
				max = 188
			case i == 39 || i == 40:
				max = 126
			case i >= 41 && i <= 51:
				max = 116
			case i == 18:
				max = 72
			}
			if w := c.width("small", s); w > max {
				t.Errorf("%s #%d %.0f>%.0f %q", l.ID, i, w, max, s)
			}
		}
	}
	setLang("en")
}

func TestOwnArc(t *testing.T) {
	i := 0
	for versions[i].ID != ownArc {
		i++
	}
	v, root := versions[i], filepath.Join(t.TempDir(), "versions")
	list, base := "https://api.github.com/repos/"+v.Repo+"/releases?per_page=100", "https://github.com/"+v.Repo+"/releases/download/"
	pinned := base + arcTag + "/Paradise-Core-Arc-TEST.zip"
	serve(map[string][]byte{})
	if u, s, g := arcRelease(v.Repo); u != pinned || s != arcSHA || g != arcTag {
		t.Fatal("no fallback", u, s, g)
	}
	z := mkzip(map[string][]byte{"Paradise-Core-Arc/vodka.exe": []byte("new"), "Paradise-Core-Arc/Paradise.exe": []byte("old launcher"), "Paradise-Core-Arc/shader-replace/a": nil})
	sum := fmt.Sprintf("%x", sha256.Sum256(z))
	rel := func(tag, name, sha string, draft bool) string {
		return fmt.Sprintf(`{"tag_name":%q,"draft":%v,"prerelease":true,"assets":[{"name":%q,"digest":"sha256:%s","browser_download_url":"https://evil/x"}]}`, tag, draft, name, sha)
	}
	files := map[string][]byte{base + "core-0.9.2-v15.1/Paradise-Core-Arc.zip": z}
	set := func(r ...string) { files[list] = []byte("[" + strings.Join(r, ",") + "]") }
	serve(files)
	set(rel("core-0.9.2-v8", "Paradise-Core.zip", sum, false), rel("core-0.9.2-v12.1", "Paradise-Core-Arc-TEST.zip", sum, false), rel("core-0.9.2-v16", "Paradise-Core.zip", sum, false),
		rel("core-0.9.2-v17", "Paradise-Core-Arc.zip", sum, true), rel("core-0.9.2-v18", "Paradise-Core-Arc.zip", "", false), rel("v99.0.0", "Paradise-Core-Arc.zip", sum, false))
	if u, _, _ := arcRelease(v.Repo); u != pinned {
		t.Fatal("wrong release", u)
	}
	set(rel("core-0.9.2-v15.1", "Paradise-Core-Arc.zip", sum, false), rel("core-0.9.2-v15", "Paradise-Core-Arc.zip", sum, false))
	p, err := getVersion(root, v)
	if err != nil || !isFile(p) || isFile(filepath.Join(filepath.Dir(p), "Paradise.exe")) || !isFile(filepath.Join(filepath.Dir(p), "shader-replace", "a")) {
		t.Fatal(p, err)
	}
	arc := Hardware{GPU: "Intel(R) Arc(TM) B570 Graphics"}
	if needsArc(arc, p) || !needsArc(arc, filepath.Join(root, "x", "vodka.exe")) {
		t.Fatal("asks again after the switch")
	}
	if g := arcTagOf(filepath.Dir(p)); g != "core-0.9.2-v15.1" || arcTagOf(root) != "core-0.9.2-v14" || !newerCore(g, "core-0.9.2-v15") || newerCore(g, g) || newerCore("v9", g) {
		t.Fatal("release not kept", g)
	}
	keys := filepath.Join(filepath.Dir(p), "bindings.ini")
	os.WriteFile(keys, []byte("mine"), 0o644)
	os.MkdirAll(filepath.Join(filepath.Dir(p), "xess"), 0o755)
	if p, err = getVersion(root, v); err != nil || !isFile(keys) || !isDir(filepath.Join(filepath.Dir(p), "xess")) || isDir(filepath.Join(root, ownArc+".old")) {
		t.Fatal("update lost the player's files", err)
	}
	files[base+"core-0.9.2-v15.1/Paradise-Core-Arc.zip"] = append([]byte{0}, z...)
	if _, err := getVersion(root, v); err == nil || !isFile(p) {
		t.Fatal("bad download used")
	}
}

// TestLiveArc gets the real engine from GitHub. Set LIVEARC=1 to run it.
func TestLiveArc(t *testing.T) {
	if os.Getenv("LIVEARC") == "" {
		t.Skip()
	}
	fetch = linuxCurl
	root := t.TempDir()
	p, err := getVersion(root, version{ID: ownArc, Repo: "8kDevelopment/Paradise"})
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "plain", "vodka.exe") // the same engine outside of the versions folder, so its contents decide
	os.MkdirAll(filepath.Dir(other), 0o755)
	b, _ := os.ReadFile(p)
	os.WriteFile(other, b, 0o644)
	es, _ := os.ReadDir(filepath.Dir(p))
	t.Log(p, len(b), isCore(p), arcReady(other), es)
	if !isCore(p) || !arcReady(other) || isFile(filepath.Join(filepath.Dir(p), "Paradise.exe")) {
		t.Fatal("not the Arc engine")
	}
}
