package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ---- which version of a mod is installed, for mods that do not say so themselves ----

type modTags struct{ path string }

func (t modTags) all() map[string]string {
	m := map[string]string{}
	b, _ := os.ReadFile(t.path)
	json.Unmarshal(b, &m)
	return m
}

func (t modTags) get(bin, name string) string { return t.all()[strings.ToLower(bin+"|"+name)] }

func (t modTags) set(bin, name, tag string) error {
	m := t.all()
	m[strings.ToLower(bin+"|"+name)] = tag
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(t.path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(t.path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(t.path+".tmp", t.path)
}

// ---- Update mods ----

type modUpdater struct {
	exe, mods, records, removed, root string
	tags                              modTags
	known                             []Mod // the mod list, to find where older installs came from
	shared                            []string
	say                               func(string)
	run                               func(script string, args []string) (int, string, error)
	now                               time.Time
}

type modReport struct{ Updated, Same, Skipped, Failed []string }

func (r modReport) text() string {
	s := ""
	for _, x := range []struct {
		n string
		l []string
	}{{"Updated", r.Updated}, {"Already the newest", r.Same}, {"Not updated", r.Skipped}, {"Failed, so the old version stays", r.Failed}} {
		if len(x.l) == 0 {
			continue
		}
		s += x.n + ":\n"
		for i, m := range x.l {
			if i == 12 {
				s += fmt.Sprintf("  and %d more\n", len(x.l)-12)
				break
			}
			s += "  " + m + "\n"
		}
		s += "\n"
	}
	return strings.TrimSpace(s)
}

func (r modReport) line() string {
	switch {
	case len(r.Failed) > 0:
		return fmt.Sprintf("%d mods updated, %d failed. The failed ones keep their old version.", len(r.Updated), len(r.Failed))
	case len(r.Updated) > 0:
		return fmt.Sprintf("%d mods updated. Start the game to use them.", len(r.Updated))
	}
	return "Your mods are up to date."
}

// all updates every mod whose source is known, one after the other. One failure does not stop the rest.
func (u modUpdater) all() (r modReport) {
	bin := filepath.Dir(u.exe)
	done := func(name, from, to string, err error) {
		switch {
		case err != nil:
			r.Failed = append(r.Failed, name+": "+err.Error())
		case from == to:
			r.Same = append(r.Same, name+" "+to)
		default:
			r.Updated = append(r.Updated, strings.TrimSpace(name+" "+to))
		}
	}
	// VISE first: other mods may need the new one.
	if isFile(filepath.Join(bin, "vise_core.dll")) {
		if g := &guided[0]; !isFile(filepath.Join(bin, loaderDLL)) {
			r.Skipped = append(r.Skipped, "VISE: it is switched off")
		} else {
			u.say("Checking VISE…")
			from := viseVersion(bin)
			rel, a, err := g.release()
			to := strings.TrimPrefix(rel.Tag, "v")
			if err == nil && from != to && !newer(from, to) {
				u.say("Updating VISE to " + to + "…")
				var script string
				if script, err = g.fetchAsset(u.root, rel, a); err == nil {
					err = installVISE(script, u.exe, func(args []string) (int, string, error) { return u.run(script, args) }, u.now)
				}
			} else if err == nil {
				to = from
			}
			done("VISE", from, to, err)
		}
	}
	if k := filepath.Join(u.mods, "Kerosene.asi"); isFile(k) {
		g := &guided[1]
		if g.otherLoader(bin) != "" {
			r.Skipped = append(r.Skipped, "Kerosene: updating it would replace VISE's loader")
		} else {
			u.say("Checking Kerosene…")
			from := u.tags.get(bin, g.Name)
			rel, a, err := g.release()
			if err == nil && rel.Tag != from {
				u.say("Updating Kerosene to " + rel.Tag + "…")
				var script string
				if script, err = g.fetchAsset(u.root, rel, a); err == nil {
					if err = keepLoader(bin, u.removed, u.now); err == nil {
						code, out, e := u.run(script, g.Args)
						if err = e; err == nil && code != 0 {
							err = errors.New(whyStopped(out))
						}
					}
				}
				if err == nil {
					u.tags.set(bin, g.Name, rel.Tag)
				}
			}
			done("Kerosene", from, rel.Tag, err)
		}
	} else if isFile(k + offExt) {
		r.Skipped = append(r.Skipped, "Kerosene: it is switched off")
	}
	if h := filepath.Join(u.mods, homeDLL); isFile(h) {
		u.say("Checking Homestead…")
		from := u.tags.get(bin, homeMod.Name)
		l, err := latestHomestead()
		if err == nil && l.Version != from {
			u.say("Updating Homestead to " + l.Version + ". This is about 90 MB…")
			err = u.homestead(l)
		}
		done("Homestead", from, l.Version, err)
	} else if isFile(h + offExt) {
		r.Skipped = append(r.Skipped, "Homestead: it is switched off")
	}
	if _, v, ok := pkgAt(superPkg(bin)); ok {
		g := guidedFor(superRepo)
		u.say("Checking SuperGTA…")
		from := "v" + strings.TrimPrefix(v, "v")
		rel, a, err := g.release()
		to := rel.Tag
		if err == nil && newer(to, from) {
			u.say("Updating SuperGTA to " + to + "…")
			var script string
			if script, err = g.fetchAsset(u.root, rel, a); err == nil {
				err = installSuper(script, u.exe, u.removed, u.run, u.now)
			}
		} else if err == nil {
			to = from
		}
		done("SuperGTA", from, to, err)
	} else if exists(pkgOff(superPkg(bin))) {
		r.Skipped = append(r.Skipped, "SuperGTA: it is switched off")
	}
	for _, x := range []struct{ file, name string }{{filepath.Join(bin, guided[2].Proof), "Menyoo"}, {filepath.Join(bin, "plugins", "gta6-custom-radio.asi"), "Custom Radio"}} {
		if isFile(x.file) {
			r.Skipped = append(r.Skipped, x.name+": press Install on it in Browse, its installer asks questions")
		}
	}
	for _, m := range listMods(u.records, u.exe, u.mods) {
		if specialMod(m, bin) {
			continue
		}
		src, ok := u.source(m)
		if !ok {
			r.Skipped = append(r.Skipped, m.Name+": added by hand, so its source is not known")
			continue
		}
		u.say("Checking " + m.Name + "…")
		to, err := u.one(m, src)
		if errors.Is(err, errManual) {
			r.Skipped = append(r.Skipped, m.Name+": it needs its creator's own steps")
			continue
		}
		done(m.Name, m.Tag, to, err)
	}
	return
}

func (u modUpdater) homestead(l homeRelease) error {
	if err := os.MkdirAll(u.root, 0o755); err != nil {
		return err
	}
	zp := filepath.Join(u.root, "homestead.zip")
	defer os.Remove(zp)
	if err := l.get(zp); err != nil {
		return err
	}
	bin := filepath.Dir(u.exe)
	if _, err := putHomestead(zp, bin, u.mods, u.removed, u.now, u.shared...); err != nil {
		return err
	}
	return u.tags.set(bin, homeMod.Name, l.Version)
}

// specialMod tells whether a file belongs to a mod that all handles on its own.
func specialMod(m Installed, bin string) bool {
	n := strings.ToLower(filepath.Base(m.Files[0]))
	if n == loaderDLL || n == homeDLL || n == "vicehook.dll" || n == "kerosene.asi" || n == "gta6-custom-radio.asi" || strings.HasPrefix(n, "vise-") || strings.EqualFold(m.Pkg, superPkg(bin)) {
		return true
	}
	var v viseManifest // files VISE itself put there
	b, _ := os.ReadFile(filepath.Join(bin, viseRecord))
	json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &v)
	rel, err := filepath.Rel(bin, m.Files[0])
	for _, f := range v.Files {
		if err == nil && strings.EqualFold(filepath.ToSlash(rel), f) {
			return true
		}
	}
	return false
}

// source finds where a mod came from. Mods from before 1.9.0 are matched by the name Paradise gave them.
func (u modUpdater) source(m Installed) (Mod, bool) {
	if m.Repo != "" {
		return Mod{Name: m.Name, Repo: m.Repo, Host: "github.com"}, true
	}
	var hit []Mod
	if m.Recorded {
		for _, k := range u.known {
			if k.Name == m.Name {
				hit = append(hit, k)
			}
		}
	}
	if len(hit) != 1 {
		return Mod{}, false
	}
	return hit[0], true
}

// one updates a mod that is plain files.
func (u modUpdater) one(m Installed, src Mod) (tag string, err error) {
	if src.Host != "github.com" {
		return "", errManual
	}
	r, err := latest("https://api.github.com/repos/" + src.Repo + "/releases/latest")
	if err != nil {
		return "", err
	}
	if m.Tag != "" && r.Tag == m.Tag {
		return r.Tag, nil
	}
	u.say("Updating " + m.Name + " to " + r.Tag + "…")
	p, err := planRelease(src, r, u.exe, u.mods, m.Files...)
	if err != nil {
		return "", err
	}
	p.Name = m.Name
	if err := p.replace(m, u.removed, u.now); err != nil {
		return "", err
	}
	return r.Tag, addRecordFor(u.records, m, p.record())
}

func addRecordFor(records string, old, now Installed) error {
	var keep []Installed
	for _, r := range loadRecords(records) {
		if len(r.Files) > 0 && !strings.EqualFold(r.Files[0], old.Files[0]) {
			keep = append(keep, r)
		}
	}
	return saveRecords(records, append([]Installed{now}, keep...))
}

func isSetting(f string) bool {
	switch strings.ToLower(filepath.Ext(f)) {
	case ".ini", ".cfg", ".toml", ".json":
		return true
	}
	return false
}

// replace puts a new version over an old one. Your settings files stay, a mod that is off stays off,
// the old files go to Removed mods, and any failure puts everything back.
func (p ModPlan) replace(old Installed, removed string, now time.Time) error {
	type step struct{ from, to string }
	var moved []step
	var made []string
	undo := func(err error) error {
		for _, m := range made {
			os.Remove(m)
		}
		for i := len(moved) - 1; i >= 0; i-- {
			moveFile(moved[i].to, moved[i].from)
		}
		return err
	}
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, old.Name)
	dst := filepath.Join(removed, now.Format("20060102-150405")+" "+strings.Trim(name, ". ")+" old version")
	keep := map[string]bool{}
	for f := range p.Files {
		if isSetting(f) && isFile(f) {
			keep[strings.ToLower(f)] = true
		}
	}
	for _, f := range old.Files {
		if isSetting(f) {
			continue // also settings the new version no longer ships
		}
		for _, x := range []string{f, f + offExt} {
			if !isFile(x) {
				continue
			}
			to := filepath.Join(dst, filepath.Base(filepath.Dir(x)), filepath.Base(x))
			for n := 2; exists(to); n++ {
				to = filepath.Join(dst, fmt.Sprintf("%s-%d", filepath.Base(filepath.Dir(x)), n), filepath.Base(x))
			}
			if err := moveFile(x, to); err != nil {
				return undo(errors.New("its files are in use. Close the game, then try again"))
			}
			moved = append(moved, step{x, to})
		}
	}
	for _, f := range p.Paths() {
		if keep[strings.ToLower(f)] {
			continue
		}
		to := f
		if !old.On && isCode(filepath.ToSlash(f)) {
			to += offExt
		}
		err := os.MkdirAll(filepath.Dir(to), 0o755)
		if err == nil {
			var o *os.File
			if o, err = os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
				made = append(made, to)
				_, err = o.Write(p.Files[f])
				if c := o.Close(); err == nil {
					err = c
				}
			}
		}
		if err != nil {
			return undo(err)
		}
	}
	return nil
}

// ---- taking mods along to another VODKA folder ----

var viseSide = []string{loaderDLL, "vise_core.dll", "ViceHook.dll", "ViceHook.ini", "vise.ini", "vise-bundle.json", viseRecord}

// hasMods tells whether a VODKA folder has mods that another one lacks.
func hasMods(records, oldExe, newExe string) bool {
	if oldExe == "" || newExe == "" || strings.EqualFold(filepath.Dir(oldExe), filepath.Dir(newExe)) {
		return false
	}
	at := func(e string) int { return len(listMods(records, e, filepath.Join(filepath.Dir(e), "mods"))) }
	return at(oldExe) > at(newExe)
}

// bringMods copies the mods of one VODKA folder to another. Files the new folder has are never replaced,
// and the old folder stays as it is.
func bringMods(oldBin, newBin, records string) (n int, err error) {
	one := func(from, to string) error {
		if exists(to) || exists(to+offExt) || strings.HasSuffix(to, offExt) && exists(strings.TrimSuffix(to, offExt)) {
			return nil
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
		n++
		return nil
	}
	dirs, files := []string{"mods", "plugins", "scripts", "packages"}, []string{}
	skip := map[string]bool{} // a package the new folder has too: two versions must not mix
	for _, m := range listPackages(oldBin) {
		id := filepath.Base(m.Pkg)
		if to := filepath.Join(newBin, "packages", id); exists(to) || exists(pkgOff(to)) {
			skip[m.Pkg], skip[pkgOff(m.Pkg)], skip[filepath.Join(oldBin, "mods", "stream", id)] = true, true, true
		}
	}
	switch {
	case isFile(filepath.Join(oldBin, "vise_core.dll")) && !exists(filepath.Join(newBin, "vise_core.dll")) && !present(filepath.Join(newBin, loaderDLL)):
		dirs, files = append(dirs, "profiles", "tools"), viseSide
	case !isFile(filepath.Join(newBin, "vise_core.dll")):
		files = []string{loaderDLL} // another loader, such as Kerosene's
	}
	for _, f := range files {
		for _, x := range []string{f, f + offExt} {
			if isFile(filepath.Join(oldBin, x)) {
				if err := one(filepath.Join(oldBin, x), filepath.Join(newBin, x)); err != nil {
					return n, err
				}
			}
		}
	}
	for _, d := range dirs {
		root := filepath.Join(oldBin, d)
		err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				if p == root && errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if skip[p] {
				return filepath.SkipDir
			}
			if !e.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(oldBin, p)
			if err != nil {
				return err
			}
			return one(p, filepath.Join(newBin, rel))
		})
		if err != nil {
			return n, err
		}
	}
	var add []Installed
	list := loadRecords(records)
	for _, r := range list {
		m := r
		m.Files = nil
		for _, f := range r.Files {
			if !within(f, oldBin) {
				m.Files = nil
				break
			}
			rel, _ := filepath.Rel(oldBin, f)
			m.Files = append(m.Files, filepath.Join(newBin, rel))
		}
		if len(m.Files) == 0 || !present(m.Files[0]) {
			continue
		}
		dup := false
		for _, o := range list {
			dup = dup || len(o.Files) > 0 && strings.EqualFold(o.Files[0], m.Files[0])
		}
		if !dup {
			add = append(add, m)
		}
	}
	if len(add) > 0 {
		err = saveRecords(records, append(add, list...))
	}
	return n, err
}

func copyFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if c := out.Close(); err == nil {
		err = c
	}
	if err != nil {
		os.Remove(to)
	}
	return err
}
