package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const offExt = ".off" // VODKA and VISE only load .dll, .asi and .luau

// Installed is a mod in the game's folders. Files are the paths while it is switched on.
type Installed struct {
	Name  string
	Files []string
	Repo  string `json:",omitempty"` // where it came from, and which version
	Tag   string `json:",omitempty"`
	On    bool   `json:"-"`
	Where string `json:"-"`
	Pkg   string `json:"-"` // the folder of a VISE package while it is switched on
	// Recorded is true when Paradise installed it.
	Recorded bool `json:"-"`
}

func loadRecords(p string) (r []Installed) {
	b, _ := os.ReadFile(p)
	json.Unmarshal(b, &r)
	return
}

func saveRecords(p string, r []Installed) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

func addRecord(p string, m Installed) error {
	r := []Installed{m}
	for _, o := range loadRecords(p) {
		if !strings.EqualFold(o.Files[0], m.Files[0]) {
			r = append(r, o)
		}
	}
	return saveRecords(p, r)
}

func exists(f string) bool { _, err := os.Lstat(f); return err == nil }

func present(f string) bool { return isFile(f) || isFile(f+offExt) }

// listMods returns mods Paradise installed as one entry each, and every other mod file on its own.
func listMods(records, exe, mods string) (out []Installed) {
	bin := filepath.Dir(exe)
	taken := map[string]bool{}
	for _, r := range loadRecords(records) {
		n, on, mine := 0, false, len(r.Files) > 0
		for _, f := range r.Files {
			if !within(f, mods) && !within(f, filepath.Join(bin, "plugins")) && !within(f, filepath.Join(bin, "scripts")) {
				mine = false // belongs to another VODKA version
			}
		}
		if !mine {
			continue
		}
		for _, f := range r.Files {
			if isCode(filepath.ToSlash(f)) && present(f) {
				n++
				on = on || isFile(f)
			}
		}
		if n == 0 {
			continue
		}
		for _, f := range r.Files {
			taken[strings.ToLower(f)] = true
		}
		r.Recorded = true
		r.On, r.Where = on, filepath.Base(filepath.Dir(r.Files[0]))
		out = append(out, r)
	}
	if l := filepath.Join(bin, loaderDLL); isFile(filepath.Join(bin, "vise_core.dll")) && present(l) {
		out = append(out, Installed{Name: "VISE", Files: []string{l}, On: isFile(l), Where: "the VODKA folder"})
	}
	for _, d := range []struct{ dir, exts string }{{mods, ".dll.asi"}, {filepath.Join(bin, "plugins"), ".asi"}, {filepath.Join(bin, "scripts"), ".luau"}} {
		es, _ := os.ReadDir(d.dir)
		for _, e := range es {
			base := strings.TrimSuffix(e.Name(), offExt)
			ext := strings.ToLower(filepath.Ext(base))
			f := filepath.Join(d.dir, base)
			if !e.Type().IsRegular() || ext == "" || !strings.Contains(d.exts, ext) || taken[strings.ToLower(f)] {
				continue
			}
			taken[strings.ToLower(f)] = true
			out = append(out, Installed{Name: strings.TrimSuffix(base, filepath.Ext(base)), Files: []string{f}, On: isFile(f), Where: filepath.Base(d.dir)})
		}
	}
	out = append(out, listPackages(bin)...)
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return
}

func within(f, dir string) bool {
	r, err := filepath.Rel(dir, f)
	return err == nil && r != "." && filepath.IsLocal(r)
}

// needVISE names the mods that stop working without VISE.
func needVISE(l []Installed) (names []string) {
	for _, m := range l {
		if m.Pkg != "" || (m.Where == "plugins" || m.Where == "scripts") && !strings.HasPrefix(strings.ToLower(filepath.Base(m.Files[0])), "vise") {
			names = append(names, m.Name)
		}
	}
	return
}

// switchMod turns a mod on or off by renaming its code files. All of them change, or none.
func switchMod(m Installed, on bool) error {
	if m.Pkg != "" {
		return switchPackage(m.Pkg, on)
	}
	type move struct{ from, to string }
	var did []move
	for _, f := range m.Files {
		if !isCode(filepath.ToSlash(f)) {
			continue
		}
		v := move{f, f + offExt}
		if on {
			v = move{v.to, v.from}
		}
		if !isFile(v.from) {
			continue
		}
		err := error(nil)
		if isFile(v.to) {
			err = errors.New("two copies of " + filepath.Base(f) + " exist. Remove one in the mods folder")
		} else {
			err = os.Rename(v.from, v.to)
		}
		if err != nil {
			for _, d := range did {
				os.Rename(d.to, d.from)
			}
			return err
		}
		did = append(did, v)
	}
	return nil
}

// removeMod moves a mod's files to a folder where the player can still get them back.
func removeMod(m Installed, records, bin string, now time.Time) error {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, m.Name)
	dst := filepath.Join(bin, now.Format("20060102-150405")+" "+strings.Trim(name, ". "))
	if m.Pkg != "" {
		return removePackage(m.Pkg, dst)
	}
	for _, f := range m.Files {
		for _, p := range []string{f, f + offExt} {
			if !isFile(p) {
				continue
			}
			to := filepath.Join(dst, filepath.Base(filepath.Dir(p)), filepath.Base(p))
			if err := moveFile(p, to); err != nil {
				return err
			}
		}
	}
	var keep []Installed
	for _, r := range loadRecords(records) {
		if len(r.Files) > 0 && !strings.EqualFold(r.Files[0], m.Files[0]) {
			keep = append(keep, r)
		}
	}
	return saveRecords(records, keep)
}

func moveFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Rename(from, to) == nil {
		return nil
	}
	in, err := os.Open(from) // another drive
	if err != nil {
		return err
	}
	out, err := os.Create(to)
	if err == nil {
		_, err = io.Copy(out, in)
		if c := out.Close(); err == nil {
			err = c
		}
	}
	in.Close()
	if err != nil {
		os.Remove(to)
		return err
	}
	return os.Remove(from)
}

// record describes an installed plan, code files first.
func (p ModPlan) record() Installed {
	m := Installed{Name: p.Name, Files: p.Paths(), Repo: p.Repo, Tag: p.Tag}
	sort.SliceStable(m.Files, func(i, j int) bool {
		return isCode(filepath.ToSlash(m.Files[i])) && !isCode(filepath.ToSlash(m.Files[j]))
	})
	return m
}
