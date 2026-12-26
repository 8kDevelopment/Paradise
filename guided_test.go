package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestGuided(t *testing.T) {
	g := guidedFor("Letilav0/vise")
	if g == nil || guidedFor("a/b") != nil || guidedZip("VISE-Runner-Bundle-0.2.1-windows-x64 (1).zip") != g || guidedZip("VISE-Offline-Luau-0.2.1-windows-x64.zip") != nil || guidedZip("cool.zip") != nil {
		t.Fatal("wrong package recognised")
	}
	z := mkzip(map[string][]byte{"VISE/Install-VISE.cmd": []byte("rem"), "VISE/bin/xinput1_4.dll": dll(), "VISE/docs/old/Install-VISE.cmd": []byte("old")})
	n := "VISE-Runner-Bundle-0.2.1-windows-x64.zip"
	rel := func(sha string) []byte {
		return []byte(fmt.Sprintf(`{"tag_name":"v0.2.1","assets":[{"name":"VISE-Offline-Luau-0.2.1-windows-x64.zip","size":9,"digest":"sha256:%s"},{"name":%q,"size":%d,"digest":"sha256:%s"}]}`, sha, n, len(z), sha))
	}
	m := map[string][]byte{"https://api.github.com/repos/letilav0/VISE/releases/latest": rel(fmt.Sprintf("%x", sha256.Sum256(z))),
		"https://github.com/letilav0/VISE/releases/download/v0.2.1/" + n: z}
	serve(m)
	root := filepath.Join(t.TempDir(), "with space")
	s, err := g.fetch(root)
	if err != nil || s != filepath.Join(root, "VISE", "VISE", "Install-VISE.cmd") {
		t.Fatal(s, err)
	}
	if c := cmdLine(`C:\A B\i.cmd`, g.Args, `D:\My Games & more\v`); c != `/d /s /c ""C:\A B\i.cmd" /install "D:\My Games & more\v""` {
		t.Fatal(c)
	}
	if c := cmdLine(`C:\i.cmd`, guided[1].Args, `D:\`); c != `/d /s /c ""C:\i.cmd" "D:\." /y /nopause"` {
		t.Fatal(c)
	}
	if c := pauseLine(`C:\A B\i.cmd`, guided[1].Args, `D:\x y`); c != `/d /s /c "call "C:\A B\i.cmd" "D:\x y" /y /nopause || (pause & exit 1)"` {
		t.Fatal(c)
	}
	m["https://github.com/letilav0/VISE/releases/download/v0.2.1/"+n] = append(z, 1)
	if _, err := g.fetch(root); err == nil {
		t.Fatal("changed package used")
	}
	m["https://api.github.com/repos/letilav0/VISE/releases/latest"] = rel("")
	if _, err := g.fetch(root); err == nil {
		t.Fatal("package without a checksum used")
	}
	k := guidedFor("acdevkit/kerosene") // only preview versions exist
	kz := mkzip(map[string][]byte{"install.bat": nil})
	serve(map[string][]byte{"https://api.github.com/repos/ACDevkit/Kerosene/releases?per_page=20": []byte(fmt.Sprintf(`[{"tag_name":"v1-alpha","prerelease":true,"assets":[{"name":"Kerosene-1-victory-darner.zip","size":5,"digest":"sha256:%x"},{"name":"Kerosene-1-larp.zip","size":5,"digest":"sha256:%x"}]}]`, sha256.Sum256(nil), sha256.Sum256(kz))),
		"https://github.com/ACDevkit/Kerosene/releases/download/v1-alpha/Kerosene-1-larp.zip": kz})
	if _, err := k.fetch(root); err != nil {
		t.Fatal(err)
	}
}

func TestLoaders(t *testing.T) {
	d := t.TempDir()
	vise, ker, men := &guided[0], &guided[1], &guided[2]
	put := func(n string) {
		os.MkdirAll(filepath.Dir(filepath.Join(d, n)), 0o755)
		os.WriteFile(filepath.Join(d, n), dll(), 0o644)
	}
	if vise.otherLoader(d) != "" {
		t.Fatal("empty folder")
	}
	if s, ok := vise.result(d, 0); ok {
		t.Fatal("claims success without the file", s)
	}
	put(loaderDLL)
	if vise.otherLoader(d) == "" || ker.otherLoader(d) != "" || men.otherLoader(d) != "" {
		t.Fatal("Kerosene's loader")
	}
	put("vise_core.dll")
	if vise.otherLoader(d) != "" || ker.otherLoader(d) != "VISE" {
		t.Fatal("VISE's loader")
	}
	if _, ok := vise.result(d, 0); !ok {
		t.Fatal("installed but not reported")
	}
	if err := keepLoader(d, filepath.Join(d, "kept"), fixedNow); err != nil || !isFile(filepath.Join(d, "kept", "20261225-100000 loader", loaderDLL)) {
		t.Fatal(err)
	}
	put("plugins/vise-luau.asi")
	put("plugins/radio.asi")
	l := listMods(filepath.Join(d, "none"), filepath.Join(d, "vodka.exe"), filepath.Join(d, "mods"))
	if n := needVISE(l); len(l) != 3 || len(n) != 1 || n[0] != "radio" {
		t.Fatal(l, n)
	}
	for _, m := range l {
		if m.Name == "VISE" {
			if switchMod(m, false) != nil || isFile(filepath.Join(d, loaderDLL)) {
				t.Fatal("VISE did not switch off")
			}
		}
	}
	if l = listMods(filepath.Join(d, "none"), filepath.Join(d, "vodka.exe"), filepath.Join(d, "mods")); len(l) != 3 {
		t.Fatal("VISE vanished while off")
	}
	if loaderOn(d) != nil || !isFile(filepath.Join(d, loaderDLL)) || isFile(filepath.Join(d, loaderDLL+offExt)) {
		t.Fatal("VISE did not come back on")
	}
	os.WriteFile(filepath.Join(d, loaderDLL+offExt), []byte("old"), 0o644)
	if loaderOn(d) != nil || isFile(filepath.Join(d, loaderDLL+offExt)) || !isFile(filepath.Join(d, loaderDLL)) {
		t.Fatal("old copy left behind")
	}
}
