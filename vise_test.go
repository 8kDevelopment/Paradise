package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func viseBundle(t *testing.T) (script string, files map[string]string) {
	d := filepath.Join(t.TempDir(), "VISE-Runner-Bundle-9.9.9-windows-x64")
	files = map[string]string{loaderDLL: "loader", "vise_core.dll": "core", "ViceHook.dll": "hook", "vise.ini": "[vise]\ntick_hz = 60\n", "vise-bundle.json": "{}",
		"plugins/vise-menu.asi": "menu", "scripts/lib/a.luau": "a", "mods/README.txt": "read", "README.md": "no", "Install-VISE.cmd": "rem"}
	sums := ""
	for n, s := range files {
		p := filepath.Join(d, n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
		sums += hashOf([]byte(s)) + "  " + n + "\n"
	}
	os.WriteFile(filepath.Join(d, "SHA256SUMS.txt"), []byte(sums), 0o644)
	return filepath.Join(d, "Install-VISE.cmd"), files
}

func tree(d string) string {
	s := ""
	filepath.WalkDir(d, func(p string, e os.DirEntry, _ error) error {
		if !e.IsDir() {
			b, _ := os.ReadFile(p)
			r, _ := filepath.Rel(d, p)
			s += r + "=" + string(b) + "\n"
		}
		return nil
	})
	return s
}

func TestInstallVISE(t *testing.T) {
	script, _ := viseBundle(t)
	bin := filepath.Join(t.TempDir(), "My Games & more")
	os.MkdirAll(filepath.Join(bin, "plugins"), 0o755)
	exe := filepath.Join(bin, "vodka.exe")
	os.WriteFile(exe, []byte("x"), 0o644)
	os.WriteFile(filepath.Join(bin, loaderDLL), []byte("other loader"), 0o644)
	os.WriteFile(filepath.Join(bin, "plugins", "mine.asi"), []byte("mine"), 0o644)
	stops := func(code int, out string) func([]string) (int, string, error) {
		return func([]string) (int, string, error) { return code, out, nil }
	}
	start := tree(bin)

	// Open game: nothing is touched.
	if err := installVISE(script, exe, stops(3, "[WARN] Runner is currently running from this folder"), fixedNow); err == nil || !strings.Contains(err.Error(), "still running") || tree(bin) != start {
		t.Fatal(err)
	}
	if err := installVISE(script, exe, func([]string) (int, string, error) { return -1, "", errTooSlow }, fixedNow); !errors.Is(err, errTooSlow) || tree(bin) != start {
		t.Fatal(err)
	}
	// A file that cannot be written: everything goes back.
	os.MkdirAll(filepath.Join(bin, "vise_core.dll.paradise-new", "x"), 0o755)
	mid := tree(bin)
	if err := installVISE(script, exe, stops(1, "x\n  [ERROR] Install failed: some reason\n      that wraps\n\n[!] more"), fixedNow); err == nil || !strings.HasSuffix(err.Error(), "Install failed: some reason that wraps") || tree(bin) != mid {
		t.Fatal(err, tree(bin))
	}
	os.RemoveAll(filepath.Join(bin, "vise_core.dll.paradise-new"))

	// The installer stops, or says it worked but put the files elsewhere: Paradise finishes the job.
	for i, run := range []func([]string) (int, string, error){stops(1, "[ERROR] no"), stops(0, "installed in bin")} {
		os.Remove(filepath.Join(bin, "vise_core.dll"))
		if err := installVISE(script, exe, run, fixedNow); err != nil {
			t.Fatal(i, err)
		}
	}
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(bin, n)); return string(b) }
	if read(loaderDLL) != "loader" || read(loaderDLL+".pre-vise.bak") != "other loader" || read("plugins/mine.asi") != "mine" || read("README.md") != "" || !strings.Contains(read("vise.ini"), "enable_overlay = true") {
		t.Fatal(tree(bin))
	}
	if present(filepath.Join(bin, loaderDLL+".pre-vise.bak-2")) || strings.Contains(tree(bin), "paradise-") {
		t.Fatal("left-overs", tree(bin))
	}
	var m viseManifest
	if json.Unmarshal([]byte(read(viseRecord)), &m) != nil || m.FileHashes["vise_core.dll"] != hashOf([]byte("core")) || len(m.Files) != len(m.FileHashes) {
		t.Fatal(m)
	}
	// Your own settings stay, switched-off plugins stay off.
	os.WriteFile(filepath.Join(bin, "vise.ini"), []byte("mine"), 0o644)
	os.MkdirAll(filepath.Join(bin, "plugins", ".disabled"), 0o755)
	os.Rename(filepath.Join(bin, "plugins", "vise-menu.asi"), filepath.Join(bin, "plugins", ".disabled", "vise-menu.asi"))
	if err := copyVISE(filepath.Dir(script), exe, fixedNow); err != nil || read("vise.ini") != "mine" || read("plugins/vise-menu.asi") != "" || read("plugins/.disabled/vise-menu.asi") != "menu" {
		t.Fatal(err, tree(bin))
	}
	os.Rename(filepath.Join(bin, "plugins", ".disabled", "vise-menu.asi"), filepath.Join(bin, "plugins", "vise-menu.asi.off"))
	os.WriteFile(filepath.Join(bin, "scripts", "lib", "a.luau.off"), []byte("mine"), 0o644)
	os.Remove(filepath.Join(bin, "scripts", "lib", "a.luau"))
	if err := copyVISE(filepath.Dir(script), exe, fixedNow); err != nil || read("plugins/vise-menu.asi") != "" || read("plugins/vise-menu.asi.off") != "menu" || read("scripts/lib/a.luau") != "a" {
		t.Fatal(err, tree(bin))
	}
	// A file that antivirus took, or that was changed, stops it.
	os.WriteFile(filepath.Join(filepath.Dir(script), "ViceHook.dll"), []byte("bad"), 0o644)
	if err := copyVISE(filepath.Dir(script), exe, fixedNow); err == nil {
		t.Fatal("changed file used")
	}
	os.Remove(filepath.Join(filepath.Dir(script), "ViceHook.dll"))
	if err := copyVISE(filepath.Dir(script), exe, fixedNow); err == nil || !strings.Contains(err.Error(), "antivirus") {
		t.Fatal(err)
	}
}

// Runs against a real VISE package: VISEZIP=path go test -run RealVISE
func TestRealVISE(t *testing.T) {
	z := os.Getenv("VISEZIP")
	if z == "" {
		t.Skip()
	}
	script, err := guided[0].unpack(z, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	exe := filepath.Join(bin, "vodka.exe")
	for i := 0; i < 2; i++ {
		if err := installVISE(script, exe, func([]string) (int, string, error) { return 1, "", nil }, fixedNow); err != nil {
			t.Fatal(err)
		}
	}
	var m viseManifest
	b, _ := os.ReadFile(filepath.Join(bin, viseRecord))
	json.Unmarshal(b, &m)
	ini, _ := os.ReadFile(filepath.Join(bin, "vise.ini"))
	bak, _ := filepath.Glob(filepath.Join(bin, "*bak*"))
	fmt.Println(len(m.Files), "files", len(bak), "backups", m.FileHashes["ViceHook.ini"] != "", len(ini))
}
