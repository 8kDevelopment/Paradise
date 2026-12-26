package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// VISE packages: one folder per mod in packages, with a vise.mod.json. VISE says to switch one off by
// moving the whole folder to packages/.disabled, and some mods stop when a single file is renamed.

const pkgFile = "vise.mod.json"

var pkgIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// pkgAt reads the package in dir. ok is false when it is not one.
func pkgAt(dir string) (name, version string, ok bool) {
	id := filepath.Base(dir)
	b, err := os.ReadFile(filepath.Join(dir, pkgFile))
	var v struct{ ID, Name, Version string }
	if err != nil || !pkgIDRe.MatchString(id) || json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &v) != nil || v.ID != id {
		return "", "", false
	}
	if name = clean(v.Name, 60); name == "" {
		name = id
	}
	return name, clean(v.Version, 20), true
}

func pkgOff(on string) string {
	return filepath.Join(filepath.Dir(on), ".disabled", filepath.Base(on))
}

func listPackages(bin string) (out []Installed) {
	root, seen := filepath.Join(bin, "packages"), map[string]bool{}
	for _, d := range []string{root, filepath.Join(root, ".disabled")} {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			n, v, ok := "", "", false
			if e.IsDir() {
				n, v, ok = pkgAt(filepath.Join(d, e.Name()))
			}
			if k := strings.ToLower(e.Name()); ok && !seen[k] {
				seen[k] = true
				p := filepath.Join(root, e.Name())
				if v != "" {
					v = "v" + strings.TrimPrefix(v, "v")
				}
				out = append(out, Installed{Name: n, Tag: v, Files: []string{filepath.Join(p, pkgFile)}, Pkg: p, On: d == root, Where: "packages"})
			}
		}
	}
	return
}

var errInUse = errors.New("its files are in use. Close the game, then try again")

func switchPackage(on string, turnOn bool) error {
	from, to := on, pkgOff(on)
	if turnOn {
		from, to = to, from
	}
	if exists(to) {
		return errors.New("two copies of " + filepath.Base(on) + " exist. Remove one in the packages folder")
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Rename(from, to) != nil {
		return errInUse
	}
	return nil
}

// removePackage moves a package and its models to a folder where the player can still get them back.
func removePackage(on, dst string) error {
	bin := filepath.Dir(filepath.Dir(on))
	for _, p := range []string{filepath.Join(bin, "mods", "stream", filepath.Base(on)), pkgOff(on), on} { // the package last, so a failure can be tried again
		if rel, err := filepath.Rel(bin, p); err != nil {
			return err
		} else if exists(p) {
			if err := moveTree(p, filepath.Join(dst, rel)); err != nil {
				return err
			}
		}
	}
	return nil
}

// moveTree moves a folder, also to another drive. When it fails, the folder is where it was.
func moveTree(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Rename(from, to) == nil {
		return nil
	}
	hold := from + ".paradise-old"
	if os.Rename(from, hold) != nil { // fails while any file in it is open
		return errInUse
	}
	if err := copyTree(hold, to); err != nil {
		os.RemoveAll(to)
		os.Rename(hold, from)
		return err
	}
	os.RemoveAll(hold)
	return nil
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		if !e.Type().IsRegular() {
			return errors.New(e.Name() + " is a link, not a file")
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		return copyFile(p, filepath.Join(to, rel))
	})
}

// sameTree returns the first file of from that is missing or different in to.
func sameTree(from, to string) (bad string) {
	filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if h := fileHash(p); h == "" || h != fileHash(filepath.Join(to, rel)) {
			bad = filepath.Join(to, rel)
			return fs.SkipAll
		}
		return nil
	})
	return
}

// ---- SuperGTA by DannyMZ ----
//
// Its INSTALL.cmd stops while any program in the VODKA folder runs, and that can be Paradise itself.
// So Paradise does what the README lists under INSTALL BY HAND, and checks every file the same way.

const (
	superID   = "superman"
	superRepo = "iDannyMZ/SuperGTA"
	superVISE = "0.9.10"
)

var (
	superParts = []string{"packages/superman", "mods/stream/superman"}
	superOld   = []string{"mods/scripts/superman_pose", "plugins/scripts/superman_pose", // left by versions up to 1.1.0
		"mods/superman_fov.asi", "mods/superman_gore.asi", "mods/superman_guard.asi", "mods/superman_view.asi",
		"plugins/superman_fov.asi", "plugins/superman_gore.asi", "plugins/superman_guard.asi", "plugins/superman_view.asi"}
	superNeeds = []string{"vise_core.dll", "ViceHook.dll", "plugins/vise-luau.asi", "plugins/vise-vfs.asi"}
	scanWait   = 1500 * time.Millisecond // a virus scanner that takes a file away has done it by then
)

func superPkg(bin string) string { return filepath.Join(bin, "packages", superID) }

// isSuperZip recognises the mod's zip under any name.
func isSuperZip(p string) bool {
	z, err := zip.OpenReader(p)
	if err != nil {
		return false
	}
	defer z.Close()
	pkg, cmd := false, false
	for _, f := range z.File {
		n := "/" + strings.ToLower(strings.ReplaceAll(f.Name, `\`, "/"))
		pkg = pkg || strings.HasSuffix(n, "/packages/superman/"+pkgFile)
		cmd = cmd || strings.HasSuffix(n, "/install.cmd")
	}
	return pkg && cmd
}

// viseLacks says what is missing for the mod, or "".
func viseLacks(bin string) string {
	for _, f := range append([]string{loaderDLL}, superNeeds...) {
		if !isFile(filepath.Join(bin, filepath.FromSlash(f))) {
			return f + " is missing"
		}
	}
	if v := viseVersion(bin); v != superVISE && !newer(v, superVISE) {
		return "VISE is older than " + superVISE
	}
	return ""
}

// viseBack switches the parts of VISE that the mod needs on again.
func viseBack(bin string) error {
	if !present(filepath.Join(bin, "vise_core.dll")) {
		return nil // whatever is here is not VISE
	}
	if err := loaderOn(bin); err != nil {
		return err
	}
	for _, n := range superNeeds {
		f := filepath.Join(bin, filepath.FromSlash(n))
		for _, off := range []string{f + offExt, filepath.Join(filepath.Dir(f), ".disabled", filepath.Base(f))} {
			if !exists(f) && isFile(off) {
				if err := os.Rename(off, f); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// installSuper installs or updates the mod from its unpacked package. script is the INSTALL.cmd in it.
func installSuper(script, exe, removed string, run func(script string, args []string) (int, string, error), now time.Time) error {
	src, bin := filepath.Dir(script), filepath.Dir(exe)
	if _, _, ok := pkgAt(superPkg(src)); !ok || !exists(filepath.Join(src, "mods", "stream", superID)) {
		return errors.New("its package is incomplete. Your antivirus may have removed a part of it")
	}
	if err := viseBack(bin); err != nil {
		return superErr(err, bin)
	}
	if viseLacks(bin) != "" { // the package brings the VISE its maker tested
		z, _ := filepath.Glob(filepath.Join(src, "setup", "VISE-Runner-Bundle-*.zip"))
		if len(z) != 1 {
			return errors.New("it needs VISE " + superVISE + " or newer. Press Install on VISE first, then try again")
		}
		dir := filepath.Join(src, "setup", "vise")
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
		if err := unzipTo(z[0], dir, 512<<20); err != nil {
			return err
		}
		vs := findFile(dir, guided[0].Script)
		if vs == "" {
			return errors.New("the VISE in its package is incomplete")
		}
		if err := keepLoader(bin, removed, now); err != nil {
			return superErr(err, bin)
		}
		if err := installVISE(vs, exe, func(args []string) (int, string, error) { return run(vs, args) }, now); err != nil {
			return err
		}
		if err := viseBack(bin); err != nil { // an update leaves switched-off parts off
			return superErr(err, bin)
		}
		if s := viseLacks(bin); s != "" {
			return errors.New("VISE is not complete: " + s + ". Press Install on VISE, then try again")
		}
	}
	return superErr(putSuper(src, bin), bin)
}

func superErr(err error, bin string) error {
	if errors.Is(err, fs.ErrPermission) {
		return errors.New("Windows does not let Paradise write to " + bin + ". Close the game, or move VODKA to a folder such as C:\\Games")
	}
	return err
}

// putSuper swaps the old version for the new one. Any failure puts everything back.
func putSuper(src, bin string) (err error) {
	hold := filepath.Join(bin, "supergta-old")
	if exists(hold) { // Paradise was closed half-way last time
		if exists(superPkg(bin)) {
			err = os.RemoveAll(hold)
		} else {
			err = moveTree(hold, hold+time.Now().Format("-20060102-150405"))
		}
		if err != nil {
			return errInUse
		}
	}
	var old []string
	add := func(root string, rels ...string) {
		for _, r := range rels {
			p := filepath.Join(root, filepath.FromSlash(r))
			for _, x := range []string{p, p + offExt} {
				if exists(x) {
					old = append(old, x)
				}
			}
		}
	}
	add(bin, superParts...)
	add(bin, "packages/.disabled/"+superID)
	add(bin, superOld...)
	if strings.EqualFold(filepath.Base(bin), "bin") { // some versions of the game's program keep mods beside bin
		up := filepath.Dir(bin)
		add(up, superParts[1])
		for _, r := range superOld {
			if strings.HasPrefix(r, "mods/") {
				add(up, r)
			}
		}
	}
	var moved [][2]string
	copying := false
	defer func() {
		if err == nil {
			os.RemoveAll(hold)
			return
		}
		if copying {
			for _, r := range superParts {
				os.RemoveAll(filepath.Join(bin, filepath.FromSlash(r)))
			}
		}
		back := true
		for i := len(moved) - 1; i >= 0; i-- {
			back = os.Rename(moved[i][1], moved[i][0]) == nil && back
		}
		if back {
			os.RemoveAll(hold)
		}
	}()
	for i, p := range old {
		if err = os.MkdirAll(hold, 0o755); err != nil {
			return err
		}
		to := filepath.Join(hold, strconv.Itoa(i)+"_"+filepath.Base(p))
		if os.Rename(p, to) != nil {
			return errInUse
		}
		moved = append(moved, [2]string{p, to})
	}
	copying = true
	for _, r := range superParts {
		r = filepath.FromSlash(r)
		if err = copyTree(filepath.Join(src, r), filepath.Join(bin, r)); err != nil {
			return err
		}
	}
	time.Sleep(scanWait)
	for _, r := range superParts {
		r = filepath.FromSlash(r)
		if bad := sameTree(filepath.Join(src, r), filepath.Join(bin, r)); bad != "" {
			return errors.New("your antivirus probably removed " + filepath.Base(bad) + ". Allow the VODKA folder in it, then try again")
		}
	}
	return superINI(filepath.Join(bin, "vise.ini"))
}

var (
	overlayRe = regexp.MustCompile(`(?im)^([ \t]*enable_overlay[ \t]*=[ \t]*)(false|0|no|off)\b`)
	compatRe  = regexp.MustCompile(`(?im)^([ \t]*frame_gen_compat[ \t]*=[ \t]*)safe\b`)
)

// superINI changes the two lines of vise.ini that would hide the mod's menu.
func superINI(p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil // VISE writes a new one
	}
	n := compatRe.ReplaceAll(overlayRe.ReplaceAll(b, []byte("${1}true")), []byte("${1}auto"))
	if string(n) == string(b) {
		return nil
	}
	if err := os.WriteFile(p+".before-supergta", b, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(p+".paradise-new", n, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".paradise-new", p)
}
