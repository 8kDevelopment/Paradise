package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// VISE's own installer runs first. When it stops, Paradise puts the same checked files next to
// vodka.exe itself, which VISE's instructions allow, and records them the way that installer does,
// so VISE's uninstaller still works.

const viseRecord = ".vise-install-manifest.json"

var (
	sumRe    = regexp.MustCompile(`^([0-9a-fA-F]{64}) [ *](.+)$`)
	viseFile = regexp.MustCompile(`(?i)^(xinput1_4\.dll|vise_core\.dll|ViceHook\.dll|vise-bundle\.json|vise\.ini|mods/README\.txt|mods/stream/README\.txt|` +
		`plugins/locales/README\.txt|plugins/locales/[^/]+\.json|plugins/(\.disabled/)?[^/]+\.asi|profiles/[^/]+\.json|tools/[^/]+\.(py|ps1|sh|json)|scripts/.+\.(luau|png|wav))$`)
	viseKeep = regexp.MustCompile(`(?i)^(vise\.ini|mods/.+)$`) // never replaced when present
)

func hashOf(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func fileHash(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return hashOf(b)
}

// viseFiles reads the files to install and checks every one against VISE's own list.
func viseFiles(bundle string) (map[string][]byte, error) {
	b, err := os.ReadFile(filepath.Join(bundle, "SHA256SUMS.txt"))
	if err != nil {
		return nil, errors.New("the package has no checksum list")
	}
	out := map[string][]byte{}
	for _, l := range strings.Split(string(b), "\n") {
		m := sumRe.FindStringSubmatch(strings.TrimRight(l, "\r"))
		if m == nil {
			continue
		}
		rel := strings.ReplaceAll(m[2], `\`, "/")
		if !viseFile.MatchString(rel) || strings.Contains(rel, ":") || !filepath.IsLocal(filepath.FromSlash(rel)) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(bundle, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errors.New("your antivirus probably removed " + rel + ". Allow the Paradise folder in it, then try again")
		}
		if err != nil {
			return nil, err
		}
		if hashOf(data) != strings.ToLower(m[1]) {
			return nil, errors.New(rel + " was changed after the download")
		}
		out[rel] = data
	}
	if out[loaderDLL] == nil || out["vise_core.dll"] == nil {
		return nil, errors.New("the package is incomplete")
	}
	return out, nil
}

// viseReady tells whether the version in bundle is the one next to vodka.exe.
func viseReady(bundle, bin string) bool {
	for _, n := range []string{loaderDLL, "vise_core.dll"} {
		if h := fileHash(filepath.Join(bin, n)); h == "" || h != fileHash(filepath.Join(bundle, n)) {
			return false
		}
	}
	return true
}

// viseIni adds the two settings VISE's installer adds.
func viseIni(b []byte) []byte {
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, d := range [][2]string{{"[vise]", "enable_overlay = true"}, {"[luau]", "max_scripts = 32"}} {
		key := regexp.MustCompile(`(?m)^\s*` + strings.Fields(d[1])[0] + `\s*=`)
		if key.MatchString(s) {
			continue
		}
		if strings.Contains(s, d[0]+"\n") {
			s = strings.Replace(s, d[0]+"\n", d[0]+"\n"+d[1]+"\n", 1)
		} else {
			s = strings.TrimRight(s, "\n") + "\n\n" + d[0] + "\n" + d[1] + "\n"
		}
	}
	return []byte(s)
}

type viseManifest struct {
	Schema     string            `json:"schema"`
	At         string            `json:"installed_at_utc"`
	Bundle     string            `json:"bundle_name"`
	Menu       string            `json:"trainer_menu"`
	Exes       []string          `json:"runner_exes"`
	OldLoader  bool              `json:"backed_up_existing_xinput"`
	OldHook    bool              `json:"backed_up_existing_vicehook"`
	Files      []string          `json:"installed_files"`
	FileHashes map[string]string `json:"file_hashes"`
}

// copyVISE installs the files. Any failure puts everything back.
func copyVISE(bundle, exe string, now time.Time) (err error) {
	bin := filepath.Dir(exe)
	files, err := viseFiles(bundle)
	if err != nil {
		return err
	}
	var before viseManifest
	if b, e := os.ReadFile(filepath.Join(bin, viseRecord)); e == nil {
		json.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), &before)
	}
	files["vise.ini"] = viseIni(files["vise.ini"])
	if !exists(filepath.Join(bin, "ViceHook.ini")) {
		files["ViceHook.ini"] = []byte("[keys]\r\nreload_key=145\r\n") // frees Insert for VISE's menu
	}
	rec := viseManifest{Schema: "vise.installer_manifest.v1", At: now.UTC().Format(time.RFC3339Nano), Bundle: filepath.Base(bundle), Menu: "vise", Exes: []string{filepath.Base(exe)}, FileHashes: map[string]string{}}

	if h := before.FileHashes["ViceHook.ini"]; h != "" && files["ViceHook.ini"] == nil {
		rec.Files, rec.FileHashes["ViceHook.ini"] = append(rec.Files, "ViceHook.ini"), h
	}

	type step struct{ path, old, keep string } // old: the file that was there; keep: its backup name, if any
	var done []step
	defer func() {
		for i := len(done) - 1; i >= 0; i-- {
			d := done[i]
			switch {
			case err != nil:
				os.Remove(d.path)
				if d.old != "" {
					os.Rename(d.old, d.path)
				}
			case d.old != "" && d.keep == "":
				os.Remove(d.old)
			case d.old != "":
				os.Rename(d.old, d.keep)
			}
		}
	}()
	put := func(rel, dst string, data []byte) error {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		tmp := dst + ".paradise-new"
		defer os.Remove(tmp)
		if err := os.WriteFile(tmp, data, 0o644); err != nil {
			return err
		}
		s := step{path: dst}
		if h := fileHash(dst); h != "" || exists(dst) {
			s.old = dst + ".paradise-old"
			if rel != viseRecord && h != hashOf(data) && !strings.EqualFold(h, before.FileHashes[rel]) {
				s.keep = dst + ".pre-vise.bak"
				for n := 2; exists(s.keep); n++ {
					s.keep = fmt.Sprintf("%s.pre-vise.bak-%d", dst, n)
				}
			}
			os.Remove(s.old)
			if err := os.Rename(dst, s.old); err != nil {
				return err
			}
		}
		done = append(done, s)
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
		if s.keep != "" {
			rec.OldLoader = rec.OldLoader || rel == loaderDLL
			rec.OldHook = rec.OldHook || rel == "ViceHook.dll"
		}
		return nil
	}

	names := make([]string, 0, len(files))
	for rel := range files {
		names = append(names, rel)
	}
	sort.Slice(names, func(i, j int) bool { // the loader goes last, so a half-done install never loads
		if (names[i] == loaderDLL) != (names[j] == loaderDLL) {
			return names[j] == loaderDLL
		}
		return names[i] < names[j]
	})
	for _, rel := range names {
		dst := filepath.Join(bin, filepath.FromSlash(rel))
		if d := filepath.Join(filepath.Dir(dst), ".disabled", filepath.Base(dst)); strings.HasPrefix(rel, "plugins/") && !present(dst) && isFile(d) {
			dst = d // switched off by the player, so it stays off
		} else if strings.HasPrefix(rel, "plugins/") && !isFile(dst) && isFile(dst+offExt) {
			dst += offExt // switched off in Paradise
		}
		if viseKeep.MatchString(rel) && exists(dst) {
			if h := before.FileHashes[rel]; h != "" {
				rec.Files, rec.FileHashes[rel] = append(rec.Files, rel), h
			}
			continue
		}
		if err = put(rel, dst, files[rel]); err != nil {
			return err
		}
		rec.Files, rec.FileHashes[rel] = append(rec.Files, rel), hashOf(files[rel])
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err = put(viseRecord, filepath.Join(bin, viseRecord), append(b, '\n')); err != nil {
		return err
	}
	if !viseReady(bundle, bin) {
		err = errors.New("your antivirus probably removed VISE's files. Allow the VODKA folder in it, then try again")
	}
	return err
}

// whyStopped finds the reason in an installer's output.
func whyStopped(out string) string {
	lines := strings.Split(strings.ReplaceAll(out, "\r", ""), "\n")
	reason := func(from int) string {
		var s []string
		for i := from; i < len(lines); i++ {
			l := strings.TrimSpace(lines[i])
			if l == "" || i > from && strings.HasPrefix(l, "[") {
				break
			}
			s = append(s, l)
		}
		return strings.TrimSpace(strings.TrimPrefix(strings.Join(s, " "), "[ERROR]"))
	}
	for i, l := range lines {
		if strings.Contains(l, "[ERROR]") {
			return reason(i)
		}
	}
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			return reason(i)
		}
	}
	return "it gave no reason"
}

// stillRunning tells whether the installer refused because VODKA or the game is open.
func stillRunning(code int, out string) bool {
	return code == 3 && (strings.Contains(out, "currently running") || strings.Contains(out, "still running"))
}

// installVISE runs the official installer through run, and copies the files when that does not work.
func installVISE(script, exe string, run func(args []string) (int, string, error), now time.Time) error {
	bundle, bin := filepath.Dir(script), filepath.Dir(exe)
	code, out, err := run([]string{"/install", "{dir}"})
	if err == nil && code == 0 && viseReady(bundle, bin) {
		return nil
	}
	if stillRunning(code, out) {
		return errors.New("VODKA or the game is still running. Close it, also in Task Manager, then press Install again")
	}
	if errors.Is(err, errTooSlow) {
		return err // it may still be writing
	}
	if e := copyVISE(bundle, exe, now); e != nil {
		if errors.Is(e, fs.ErrPermission) {
			return errors.New("Windows does not let Paradise write to " + bin + ". Close the game, or move VODKA to a folder such as C:\\Games")
		}
		if err != nil {
			return fmt.Errorf("%v (%v)", e, err)
		}
		return fmt.Errorf("%v. VISE's installer said: %s", e, whyStopped(out))
	}
	return nil
}

var errTooSlow = errors.New("VISE's installer took too long. Restart your PC, then try again")
