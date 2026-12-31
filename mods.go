package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Mods, in the folders Tequila reads: mods beside tequila.exe, and VISE's plugins and scripts. A mod that is
// off lies in mods\disabled, one that was taken out in mods\removed. Paradise deletes no mod for good.

const (
	offExt = ".off" // plugins and scripts have no disabled folder, and older versions of Paradise used it for all
	maxMod = 256 << 20
)

// Mod is one installed mod. Files are the paths while it is on.
type Mod struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Files    []string `json:"files"`
	Repo     string   `json:"repo,omitempty"`
	Tag      string   `json:"tag,omitempty"`
	On       bool     `json:"on"`
	Where    string   `json:"where"`
	Size     int64    `json:"size"`
	Date     string   `json:"date"`
	Known    bool     `json:"known"`   // Paradise installed it
	Changed  []string `json:"changed"` // files somebody changed since it was installed
	Shares   int      `json:"shares"`  // libraries it uses from another mod
	Problems []string `json:"problems"`
}

type modRecord struct {
	Name   string
	Files  []string
	Repo   string            `json:",omitempty"`
	Tag    string            `json:",omitempty"`
	Hash   map[string]string `json:",omitempty"` // file, SHA-256 as installed
	Shared map[string]string `json:",omitempty"` // libraries another mod brings, so that they can be taken over
}

type ModBox struct {
	Dir     string // the Tequila folder
	Records string
	Backups string
}

func (b ModBox) mods() string { return filepath.Join(b.Dir, "mods") }

// mayChange keeps Paradise out of the game folder, also through a link.
func (b ModBox) mayChange(game string) error {
	if !isFile(filepath.Join(b.Dir, engineExe)) {
		return errors.New("choose the Tequila folder first")
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return p
	}
	if game != "" {
		g := real(filepath.Dir(game))
		for _, d := range []string{b.Dir, b.mods(), filepath.Join(b.mods(), "disabled"), filepath.Join(b.mods(), "removed"), filepath.Join(b.Dir, "plugins"), filepath.Join(b.Dir, "scripts")} {
			if inside(real(d), g) {
				return errors.New("Tequila lies in the game folder, so mods are not changed. Move Tequila to a folder of its own")
			}
		}
	}
	return nil
}

func (b ModBox) load() (r []modRecord) {
	x, _ := os.ReadFile(b.Records)
	json.Unmarshal(x, &r)
	return slices.DeleteFunc(r, func(m modRecord) bool { return len(m.Files) == 0 })
}

func (b ModBox) save(r []modRecord) error {
	x, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(b.Records, x)
}

func isCode(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".dll", ".asi", ".luau":
		return true
	}
	return false
}

// offPaths are the places a file can lie in while it is off.
func (b ModBox) offPaths(f string) []string {
	if strings.EqualFold(filepath.Dir(f), b.mods()) {
		return []string{filepath.Join(b.mods(), "disabled", filepath.Base(f)), f + offExt}
	}
	return []string{f + offExt}
}

func (b ModBox) offAt(f string) string {
	for _, p := range b.offPaths(f) {
		if isFile(p) {
			return p
		}
	}
	return ""
}

func modID(f string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(f))))[:12] }

// list returns every mod, those Paradise installed as one entry each.
func (b ModBox) list() []Mod {
	out := []Mod{}
	taken := map[string]bool{}
	add := func(m Mod) {
		m.ID = modID(m.Files[0])
		m.Where = filepath.Base(filepath.Dir(m.Files[0]))
		for _, f := range m.Files {
			taken[strings.ToLower(f)] = true
			p := f
			if !isFile(p) {
				p = b.offAt(f)
			}
			if st, err := os.Stat(p); err == nil {
				m.Size += st.Size()
				if m.Date == "" {
					m.Date = st.ModTime().Format("2006-01-02")
				}
			}
		}
		out = append(out, m)
	}
	for _, r := range b.load() {
		m := Mod{Name: r.Name, Files: r.Files, Repo: r.Repo, Tag: r.Tag, Known: true, Shares: len(r.Shared), Changed: b.changedFiles(r)}
		n := 0
		plain := onlyData(r.Files)
		for _, f := range r.Files {
			if !inside(f, b.Dir) {
				n = -1 << 20
			}
			if (isActive(f) || plain) && (isFile(f) || b.offAt(f) != "") {
				n++
				m.On = m.On || isFile(f) && b.patchOff(f) == ""
			}
		}
		if n > 0 && !taken[strings.ToLower(r.Files[0])] {
			add(m)
		}
	}
	for _, d := range []struct {
		dir, exts string
		off       bool
	}{{b.mods(), ".dll.asi", false}, {filepath.Join(b.mods(), "disabled"), ".dll.asi", true}, {filepath.Join(b.Dir, "plugins"), ".asi", false}, {filepath.Join(b.Dir, "scripts"), ".luau", false}} {
		es, _ := os.ReadDir(d.dir)
		for _, e := range es {
			base := strings.TrimSuffix(e.Name(), offExt)
			ext := strings.ToLower(filepath.Ext(base))
			f := filepath.Join(d.dir, base)
			if d.off {
				f = filepath.Join(b.mods(), base)
			}
			if !e.Type().IsRegular() || ext == "" || !strings.Contains(d.exts, ext) || taken[strings.ToLower(f)] {
				continue
			}
			add(Mod{Name: strings.TrimSuffix(base, filepath.Ext(base)), Files: []string{f}, On: isFile(f)})
		}
	}
	groups, _ := filepath.Glob(filepath.Join(b.mods(), "compat", "*"))
	for _, g := range groups { // packages of patches, put there by hand or by Tequila's launcher. An empty folder is none
		fs, _ := filepath.Glob(filepath.Join(g, "patches", "*.patch"))
		fs = slices.DeleteFunc(fs, func(f string) bool { return !isFile(f) || taken[strings.ToLower(f)] })
		if len(fs) > 0 {
			add(Mod{Name: filepath.Base(g), Files: fs, On: b.patchOff(fs[0]) == ""})
		}
	}
	b.check(out)
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// rel is a path in the Tequila folder, with / and in small letters.
func rel(dir, f string) string {
	r, err := filepath.Rel(dir, f)
	if err != nil {
		return strings.ToLower(f)
	}
	return strings.ToLower(filepath.ToSlash(r))
}

// check finds what keeps mods from working.
func (b ModBox) check(l []Mod) {
	is := func(p ...string) bool { return isFile(filepath.Join(append([]string{b.Dir}, p...)...)) }
	vise := is("vise_core.dll")
	names := map[string]int{}
	for i := range l {
		for _, f := range l[i].Files {
			if isCode(f) && l[i].On && !isShared(f) && !strings.HasPrefix(rel(b.Dir, f), "native/") {
				names[strings.ToLower(filepath.Base(f))]++
			}
		}
	}
	for i := range l {
		m := &l[i]
		say := func(s string) {
			if !slices.Contains(m.Problems, s) {
				m.Problems = append(m.Problems, s)
			}
		}
		for _, f := range m.Files {
			on, off := isFile(f), b.offAt(f)
			if on && off != "" {
				say("Two copies of " + filepath.Base(f) + " exist, one on and one off.")
			}
			if isCode(f) && !on && off == "" {
				say(filepath.Base(f) + " is missing. Install the mod again.")
			}
			ext := strings.ToLower(filepath.Ext(f))
			if isPatch(f) {
				if x, err := os.ReadFile(f); err == nil && checkPatch(x) != nil {
					say(filepath.Base(f) + " is damaged, so Tequila passes over it. Install the mod again.")
				}
				continue
			}
			if on && (ext == ".dll" || ext == ".asi") && !is64DLL(f) {
				say(filepath.Base(f) + " is not a 64-bit plugin, so it cannot load.")
			}
			if isCode(f) && on && !strings.HasPrefix(rel(b.Dir, f), "native/") && names[strings.ToLower(filepath.Base(f))] > 1 {
				say("Another mod has a file with the same name. Only one of them loads.")
			}
			switch {
			case m.Where == "plugins" && !vise, m.Where == "scripts" && !vise:
				say("Needs VISE, which is not installed.")
			case ext == ".luau" && !is("plugins", "vise-luau.asi"):
				say("Needs vise-luau in the plugins folder.")
			}
		}
		low := strings.ToLower(filepath.Base(m.Files[0]))
		if m.On && low == "vicehook.dll" && vise && !slices.ContainsFunc(m.Files, func(f string) bool { return strings.EqualFold(filepath.Base(f), "vise_core.dll") }) {
			say("ViceHook and VISE both load plugins. Keep one of them on.")
		}
		if m.On && low == "sixm.dll" && !is("mods", "sixm_host.dll") {
			say("sixm_host.dll is missing. Install FasterMP again.")
		}
	}

}

func is64DLL(p string) bool {
	f, err := pe.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	return f.Machine == pe.IMAGE_FILE_MACHINE_AMD64 && f.Characteristics&pe.IMAGE_FILE_DLL != 0
}

func (b ModBox) find(id string) (Mod, error) {
	for _, m := range b.list() {
		if m.ID == id {
			return m, nil
		}
	}
	return Mod{}, errors.New("this mod is not there any more")
}

// set turns a mod on or off. All its files change, or none. Libraries that other mods use stay in place.
func (b ModBox) set(m Mod, on bool, now time.Time) error {
	word := "Turned off: "
	if on {
		word = "Turned on: "
	}
	t := b.begin(word+m.Name, now)
	l := b.load()
	mine := func(r modRecord) bool { return len(r.Files) > 0 && strings.EqualFold(r.Files[0], m.Files[0]) }
	files, plain := slices.Clone(m.Files), onlyData(m.Files)
	if !on {
		var err error
		if files, err = t.release(l, mine); err != nil {
			return t.fail(err)
		}
		if files == nil {
			files = m.Files
		}
	}
	for _, f := range files {
		if isPatch(f) {
			note := filepath.Join(filepath.Dir(filepath.Dir(f)), "disabled.txt")
			if on && isFile(note) {
				if err := t.move(note, filepath.Join(b.mods(), "removed", now.Format("20060102-150405")+" disabled.txt")); err != nil {
					return t.fail(err)
				}
			} else if !on && !isFile(note) {
				if err := t.write(note, []byte("off\r\n")); err != nil {
					return t.fail(err)
				}
			}
			continue
		}
		if !isActive(f) && !plain {
			continue
		}
		from, to := f, b.offPaths(f)[0]
		if on {
			from, to = b.offAt(f), f
		}
		if from == "" || !isFile(from) {
			continue
		}
		if on && isFile(to) && isShared(f) && quickSHA(to) == quickSHA(from) { // another mod brought the same library meanwhile
			continue
		}
		if err := t.move(from, to); err != nil {
			return t.fail(err)
		}
	}
	return t.done(l)
}

// release takes from a mod the libraries that other mods, which are on, need too. They become the owners, and the
// files stay. It returns the files that are left to the mod, or nil when the mod is none of Paradise's.
func (t *modTx) release(l []modRecord, mine func(modRecord) bool) ([]string, error) {
	at := slices.IndexFunc(l, mine)
	if at < 0 {
		return nil, nil
	}
	for i := range l {
		if i == at || !t.b.isOn(l[i]) {
			continue
		}
		for _, f := range slices.Clone(l[at].Files) {
			for k, sha := range l[i].Shared {
				if !strings.EqualFold(k, f) || !isFile(f) || quickSHA(f) != sha {
					continue
				}
				data, err := os.ReadFile(f)
				if err == nil {
					err = t.b.keepBlob(data)
				}
				if err != nil {
					return nil, err
				}
				l[at].Files = slices.DeleteFunc(slices.Clone(l[at].Files), func(x string) bool { return x == f })
				l[at].Shared = withHash(l[at].Shared, f, sha)
				l[i].Files, l[i].Hash = append(slices.Clone(l[i].Files), f), withHash(l[i].Hash, f, sha)
				l[i].Shared = without(l[i].Shared, k)
			}
		}
	}
	return l[at].Files, nil
}

func without(m map[string]string, k string) map[string]string {
	n := map[string]string{}
	for a, b := range m {
		if a != k {
			n[a] = b
		}
	}
	return n
}

var badName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// remove moves a mod's files to mods\removed, where the player can get them back.
func (b ModBox) remove(m Mod, now time.Time) error {
	t := b.begin("Removed: "+m.Name, now)
	l := b.load()
	mine := func(r modRecord) bool { return len(r.Files) > 0 && strings.EqualFold(r.Files[0], m.Files[0]) }
	files, err := t.release(l, mine)
	if err != nil {
		return t.fail(err)
	}
	if files == nil {
		files = m.Files
	}
	dst := filepath.Join(b.mods(), "removed", now.Format("20060102-150405")+" "+strings.Trim(badName.ReplaceAllString(m.Name, "_"), ". "))
	for _, f := range files {
		r, err := filepath.Rel(b.Dir, f)
		if err != nil || !filepath.IsLocal(r) {
			continue
		}
		at := []string{f}
		if isPatch(f) {
			if n := b.patchOff(f); n != "" {
				at = append(at, n)
			}
		} else {
			at = append(at, b.offPaths(f)...)
		}
		for i, p := range at {
			if !isFile(p) {
				continue
			}
			to := filepath.Join(dst, r)
			if i > 0 && isFile(to) || isPatch(f) && i > 0 {
				to = filepath.Join(dst, "off", filepath.Base(p))
			}
			if err := t.move(p, to); err != nil {
				return t.fail(err)
			}
		}
		if isPatch(f) {
			os.Remove(filepath.Dir(f)) // only when empty
			os.Remove(filepath.Dir(filepath.Dir(f)))
		}
	}
	return t.done(slices.DeleteFunc(l, mine))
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

// ---- installing ----

// ModPlan is a checked mod. Nothing of it is written before the player agrees.
type ModPlan struct {
	Name     string            `json:"name"`
	Repo     string            `json:"repo"`
	Tag      string            `json:"tag"`
	Files    map[string][]byte `json:"-"` // path in the Tequila folder, with /
	List     []string          `json:"list"`
	Left     []string          `json:"left"`     // not installed: programs, scripts for installing, documents
	Loader   []string          `json:"loader"`   // files beside tequila.exe that Windows loads on their own
	Replaces []string          `json:"replaces"` // files that are there already
	Notes    []string          `json:"notes"`    // what is different from the file as it is
}

// order makes List from Files. The code comes first, because it names the mod.
func (p *ModPlan) order() {
	p.List = nil
	for f := range p.Files {
		p.List = append(p.List, f)
	}
	low := func(f string) int { // libraries of others and the copies for Native name nothing
		switch {
		case strings.HasPrefix(f, "native/"):
			return 3
		case isActive(f) && !isShared(f):
			return 0
		case isActive(f):
			return 1
		}
		return 2
	}
	sort.Slice(p.List, func(i, j int) bool {
		if a, b := low(p.List[i]), low(p.List[j]); a != b {
			return a < b
		}
		return p.List[i] < p.List[j]
	})
}

var loaders = strings.Fields("hid.dll dinput8.dll winmm.dll version.dll xinput1_3.dll xinput1_4.dll dsound.dll winhttp.dll vise_core.dll")

// never are names that would replace a part of Tequila, of Windows' graphics or of a maker.
var never = strings.Fields("dxgi.dll d3d12.dll d3d11.dll d3d12core.dll sdl3.dll wininet.dll vcruntime140.dll d3dcompiler_47.dll tequila.exe tequila-launcher.exe tequila_native.dll")

var docRE = regexp.MustCompile(`(?i)^(licen[cs]e|readme|changelog|notice|third|credits|install|instructions|sha256sums).*|.*\.(md|pdf|url|html?|rtf|docx?)$`)

var (
	leftDirs   = strings.Fields("disabled docs tools licenses examples optional __macosx src source sdk")
	knownDirs  = strings.Fields("mods plugins scripts profiles")
	rawEntryRE = regexp.MustCompile(`^hash_[0-9a-f]{16}$`)
	soundRE    = regexp.MustCompile(`(?i)\.(wav|ogg)$`)
	programRE  = regexp.MustCompile(`(?i)\.(exe|bat|cmd|ps1|vbs|vbe|js|jse|msi|msix|com|scr|reg|lnk|py|sh|hta|sys|wsf|cpl|chm|pif|scf|jar|zip|7z|rar)$`)
)

// phoneKit is the release of Phone Kit that Tequila's makers looked at. Only its own helper program is taken.
const phoneKit = "85332443295f42342b239212cfea98dff1822609f5476ad7ac627c6690140539"

func isLeft(dir string) bool { return strings.HasPrefix(dir, ".") || slices.Contains(leftDirs, dir) }

func planMod(name string, b []byte) (ModPlan, error) {
	p := ModPlan{Name: strings.TrimSuffix(name, path.Ext(name)), Files: map[string][]byte{}}
	in := map[string][]byte{path.Base(name): b}
	if strings.EqualFold(path.Ext(name), ".zip") {
		var err error
		if in, err = readZip(b); err != nil {
			return p, err
		}
	}
	in = unwrap(in)
	names := make([]string, 0, len(in))
	for n := range in {
		names = append(names, n)
	}
	sort.Strings(names)
	dirs := func(n string) []string {
		d := strings.Split(strings.ToLower(n), "/")
		return d[:len(d)-1]
	}
	// A folder named sdk below scripts or plugins belongs to the mod.
	trusted := sumOf(b) == phoneKit
	out := func(n, x string) bool { return isLeft(x) && !(x == "sdk" && slices.Contains(dirs(n), "scripts")) }
	left := func(n string) bool { return slices.ContainsFunc(dirs(n), func(x string) bool { return out(n, x) }) }

	// A release can keep all it has in optional parts. Then those are the mod.
	only := true
	some := false
	for _, n := range names {
		if e := path.Ext(strings.ToLower(n)); e == ".dll" || e == ".asi" || e == ".luau" || e == ".lua" || e == ".patch" {
			d := slices.DeleteFunc(dirs(n), func(x string) bool { return x == "optional" || x == "examples" })
			if !left(n) {
				only = false
			} else if !slices.ContainsFunc(d, isLeft) {
				some = true
			}
		}
	}
	if only = only && some; only {
		p.Notes = append(p.Notes, "This file has only optional parts, so those are installed.")
	}
	skip := func(n string) bool {
		return slices.ContainsFunc(dirs(n), func(x string) bool { return out(n, x) && !(only && (x == "optional" || x == "examples")) })
	}

	rootDLL, vise := false, false
	plugins, packages, shallow := map[string]bool{}, map[string]bool{}, ""
	deepest := 99
	for _, n := range names {
		low := strings.ToLower(n)
		if skip(n) {
			continue
		}
		e := path.Ext(low)
		if e == ".dll" || e == ".asi" {
			rootDLL = rootDLL || !strings.Contains(n, "/")
			vise = vise || path.Base(low) == "vise_core.dll"
			if bytes.Contains(in[n], []byte("vise_plugin_init\x00")) {
				plugins[strings.TrimSuffix(low, e)] = true
			}
		}
		if e == ".dll" || e == ".asi" || e == ".luau" || e == ".lua" {
			if k := strings.Count(n, "/"); k < deepest {
				deepest, shallow = k, n[:len(n)-len(path.Base(n))]
			}
		}
		if d := dirs(n); path.Base(low) == "vise.mod.json" && len(d) >= 2 && d[len(d)-2] == "packages" {
			packages[strings.Join(d, "/")+"/"] = true
		}
	}
	// Folders of sounds that a script names go with it.
	sounds := map[string]string{}
	for _, n := range names {
		if e := path.Ext(strings.ToLower(n)); e != ".luau" && e != ".lua" || skip(n) || slices.ContainsFunc(dirs(n), func(d string) bool { return slices.Contains(knownDirs, d) }) {
			continue
		}
		at := n[:len(n)-len(path.Base(n))]
		for _, s := range names {
			if below, ok := strings.CutPrefix(s, at); ok && soundRE.MatchString(s) {
				if f, _, deep := strings.Cut(below, "/"); deep && (bytes.Contains(in[n], []byte(`"`+f+"/")) || bytes.Contains(in[n], []byte("'"+f+"/"))) {
					sounds[at+f+"/"], sounds[n] = "scripts/"+f+"/", "scripts/"+path.Base(n)
				}
			}
		}
	}

	raw, bad := 0, []string{}
	unknown := ""
	for _, n := range names {
		data, low, base := in[n], strings.ToLower(n), strings.ToLower(path.Base(n))
		ext, d := path.Ext(low), dirs(n)
		deep := len(d) > 0
		if programRE.MatchString(base) && !(trusted && (base == "phone-kit-host.exe" || ext == ".js")) || skip(n) || strings.HasPrefix(strings.ToLower(shallow), "bin/") && !strings.HasPrefix(n, shallow) {
			p.Left = append(p.Left, n)
			continue
		}
		if slices.Contains(never, base) {
			return p, errors.New("this mod wants to replace " + path.Base(n) + ", a part of Tequila or of Windows' graphics. It was not installed")
		}
		known := slices.IndexFunc(d, func(x string) bool { return slices.Contains(knownDirs, x) })
		if known < 0 {
			for k := range packages {
				if strings.HasPrefix(low, k) {
					known = strings.Count(k, "/") - 2
				}
			}
		}
		if known < 0 && rawEntryRE.MatchString(base) {
			raw++
			continue
		}
		if ext == ".patch" {
			if err := checkPatch(data); err != nil {
				bad = append(bad, path.Base(n)+" ("+err.Error()+")")
				continue
			}
			p.Files["mods/compat/"+slug(p.Name)+"/patches/"+path.Base(n)] = data
			continue
		}
		if docRE.MatchString(base) && (!deep || known >= 0 && len(d) == known+1) {
			p.Left = append(p.Left, n)
			continue
		}
		short := strings.TrimPrefix(n, shallow)
		to := ""
		if (slices.Contains(loaders, base) || vise && (base == "vicehook.dll" || base == "vise-bundle.json")) && known < 0 && (!deep || short == path.Base(n)) {
			if to = path.Base(n); ext == ".dll" {
				p.Loader = append(p.Loader, to)
			}
		}
		for k, v := range sounds {
			if to == "" && (n == k || strings.HasSuffix(k, "/") && strings.HasPrefix(n, k)) {
				to = v + strings.TrimPrefix(n, k)
			}
		}
		viseCfg := (ext == ".ini" || ext == ".json" || ext == ".toml") && plugins[strings.TrimSuffix(low, ext)]
		isPlugin := ext == ".asi" && plugins[strings.TrimSuffix(low, ext)] || viseCfg
		switch {
		case to != "":
		case isPlugin && (known < 0 || d[known] == "mods" && len(d) == known+1): // VISE loads it only from there
			to = "plugins/" + path.Base(n)
		case known >= 0:
			parts := strings.Split(n, "/")
			if d[known] == "profiles" && (!vise || ext != ".json") {
				p.Left = append(p.Left, n)
				continue
			}
			to = d[known] + "/" + strings.Join(parts[known+1:], "/")
		case base == "vise.ini", base == "vicehook.ini":
			to = path.Base(n)
		case ext == ".luau", ext == ".lua":
			to = "scripts/" + short
		case !strings.Contains(short, "/"), !deep, rootDLL, deepest < 99 && strings.HasPrefix(n, shallow) && strings.Contains(shallow, "/"):
			to = "mods/" + short
		default:
			unknown = n
			continue
		}
		if e := path.Ext(strings.ToLower(to)); (e == ".dll" || e == ".asi") && !isDLL64(data) {
			return p, errors.New(path.Base(n) + " is not a 64-bit Windows plugin")
		}
		p.Files[to] = data
	}
	if raw > 0 {
		p.Notes = append(p.Notes, fmt.Sprintf("%d raw parts of game archives (hash_…) are left out. Only Tequila's own launcher can turn them into patches.", raw))
	}
	if len(bad) > 0 {
		p.Notes = append(p.Notes, "Not used: "+strings.Join(bad, ", "))
	}
	if unknown != "" {
		return p, errors.New("the folders in this zip are not known, so it was not installed. Follow the steps of its creator")
	}
	p.order()
	switch {
	case !slices.ContainsFunc(p.List, isActive) && raw > 0:
		return p, errors.New("this mod has only raw parts of game archives (hash_…). Only Tequila's own launcher can turn them into patches")
	case !slices.ContainsFunc(p.List, isActive) && len(bad) > 0:
		return p, errors.New("the patches of this mod cannot be used: " + strings.Join(bad, ", "))
	case !slices.ContainsFunc(p.List, isActive) && !slices.ContainsFunc(p.List, func(f string) bool {
		return strings.HasPrefix(f, "packages/") || strings.HasPrefix(f, "mods/stream/") || strings.HasPrefix(f, "mods/textures/")
	}):
		return p, errors.New("there is no mod in this file")
	}
	sort.Strings(p.Left)
	return p, nil
}

func slug(s string) string {
	s = strings.Trim(regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(strings.ToLower(s), "-"), "-.")
	return first(cut(s, 60), "patch")
}

func isDLL64(b []byte) bool {
	f, err := pe.NewFile(bytes.NewReader(b))
	return err == nil && f.Machine == pe.IMAGE_FILE_MACHINE_AMD64 && f.Characteristics&pe.IMAGE_FILE_DLL != 0
}

func readZip(b []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, errors.New("the zip is damaged. Download it again")
	}
	if len(z.File) > 4000 {
		return nil, errors.New("the zip has too many files to be a mod")
	}
	out := map[string][]byte{}
	var total int64
	for _, f := range z.File {
		n := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasSuffix(n, "/") {
			continue
		}
		if !safePath(n) || !f.Mode().IsRegular() {
			return nil, errors.New("the zip has unsafe file names, so it was not installed")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		d, err := io.ReadAll(io.LimitReader(r, 2*maxMod-total+1))
		r.Close()
		if err != nil {
			return nil, errors.New("the zip is damaged. Download it again")
		}
		if total += int64(len(d)); total > 2*maxMod {
			return nil, errors.New("this mod is too large")
		}
		out[n] = d
	}
	return out, nil
}

// unwrap takes away one folder around everything.
func unwrap(in map[string][]byte) map[string][]byte {
	top := ""
	for n := range in {
		t, _, deep := strings.Cut(n, "/")
		if !deep || top != "" && t != top {
			return in
		}
		top = t
	}
	switch strings.ToLower(top) {
	case "mods", "plugins", "scripts", "profiles", "packages":
		return in
	}
	out := map[string][]byte{}
	for n, d := range in {
		out[n[len(top)+1:]] = d
	}
	return unwrap(out)
}

func isSetting(f string) bool {
	switch strings.ToLower(path.Ext(f)) {
	case ".ini", ".json", ".toml", ".cfg", ".txt":
		return true
	}
	return false
}

func (b ModBox) lookFor(p *ModPlan) {
	b.mirror(p)
	p.Replaces = nil
	for _, f := range p.List {
		to := filepath.Join(b.Dir, filepath.FromSlash(f))
		at := to
		if !isFile(at) {
			at = b.offAt(to)
		}
		if at != "" && !isSetting(f) && !strings.HasPrefix(f, "native/") && quickSHA(at) != sumOf(p.Files[f]) {
			p.Replaces = append(p.Replaces, f)
		}
	}
}

// drop leaves out what is there already: the runner of VISE or ViceHook that another mod brought, and libraries
// that a mod which is on has at the same place, byte for byte.
func (b ModBox) drop(p *ModPlan, l []modRecord, mine func(modRecord) bool) (shared map[string]string, err error) {
	shared = map[string]string{}
	left := map[string][]byte{}
	for f, d := range p.Files {
		left[f] = d
	}
	bundle := func(f string) bool {
		return slices.Contains(loaders, strings.TrimPrefix(f, "native/")) || f == "vise.ini" || f == "native/vise.ini"
	}
	own := slices.ContainsFunc(p.List, func(f string) bool { return isActive(f) && !bundle(f) && !isShared(f) })
	names := map[string]bool{}
	for _, r := range l {
		if mine(r) {
			continue
		}
		on := b.isOn(r)
		hasRunner := slices.ContainsFunc(r.Files, func(f string) bool { return rel(b.Dir, f) == "vise_core.dll" })
		_, brings := p.Files["vise_core.dll"]
		for _, f := range r.Files {
			n := rel(b.Dir, f)
			for g, data := range p.Files {
				if strings.ToLower(g) != n {
					continue
				}
				sha := sumOf(data)
				switch {
				case isShared(g) && on && isFile(f) && quickSHA(f) == sha:
					if err := b.keepBlob(data); err != nil {
						return nil, err
					}
					shared[filepath.Join(b.Dir, filepath.FromSlash(g))] = sha
					delete(left, g)
				case own && bundle(g), own && hasRunner && brings: // the same runner again
					delete(left, g)
					names[r.Name] = true
				}
			}
		}
	}
	if !slices.ContainsFunc(keysOf(left), isActive) { // it is nothing but the runner: then it is meant
		return map[string]string{}, nil
	}
	if len(shared) > 0 {
		p.Notes = append(p.Notes, fmt.Sprintf("%d libraries are used from your other mods.", len(shared)))
	}
	for n := range names {
		p.Notes = append(p.Notes, n+" already brings the same runner, so there is no second copy.")
	}
	p.Files = left
	p.order()
	return shared, nil
}

func keysOf(m map[string][]byte) (l []string) {
	for k := range m {
		l = append(l, k)
	}
	return
}

// install writes a plan. Files it replaces go to mods\removed, and settings the player has are kept. A file that
// another mod had belongs to this one from now on.
func (b ModBox) install(p ModPlan, now time.Time) error { _, err := b.add(p, now); return err }

func (b ModBox) add(p ModPlan, now time.Time) ([]string, error) {
	keep := filepath.Join(b.mods(), "removed", now.Format("20060102-150405")+" before "+strings.Trim(badName.ReplaceAllString(p.Name, "_"), ". "))
	t := b.begin("Installed: "+p.Name, now)
	fail := func(err error) ([]string, error) {
		return nil, t.fail(errors.New("the mod was not installed: " + err.Error()))
	}
	l := b.load()
	files := map[string][]byte{}
	for f, d := range p.Files {
		files[f] = d
	}
	p.Files = files
	b.mirror(&p)
	p.order()
	name := filepath.Join(b.Dir, filepath.FromSlash(p.List[0]))
	mine := func(r modRecord) bool {
		return p.Repo != "" && strings.EqualFold(r.Repo, p.Repo) || slices.ContainsFunc(r.Files, func(f string) bool { return strings.EqualFold(f, name) })
	}
	shared, err := b.drop(&p, l, mine)
	if err != nil {
		return fail(err)
	}
	wasOff := false
	rec := modRecord{Name: p.Name, Repo: p.Repo, Tag: p.Tag, Hash: map[string]string{}, Shared: shared}
	mineNow := map[string]bool{}
	for _, f := range p.List {
		to := filepath.Join(b.Dir, filepath.FromSlash(f))
		rec.Files = append(rec.Files, to)
		mineNow[strings.ToLower(to)] = true
		if isSetting(f) && isFile(to) {
			continue
		}
		sum := sumOf(p.Files[f])
		if !isSetting(f) {
			rec.Hash[to] = sum
		}
		if isFile(to) && b.offAt(to) == "" && quickSHA(to) == sum { // the same file is there already
			continue
		}
		at := []string{to}
		if !isPatch(to) {
			at = append(at, b.offPaths(to)...)
		}
		for i, old := range at {
			if !isFile(old) {
				continue
			}
			wasOff = wasOff || old != to && !strings.HasPrefix(f, "native/")
			put := filepath.Join(keep, filepath.FromSlash(f))
			if isFile(put) {
				put = filepath.Join(keep, fmt.Sprintf("other %d", i), filepath.FromSlash(f))
			}
			if err := t.move(old, put); err != nil {
				return fail(err)
			}
		}
		if err := t.write(to, p.Files[f]); err != nil {
			return fail(err)
		}
	}
	// files of the version before that the new one does not have, and files taken from others
	out := []modRecord{}
	for _, r := range l {
		if mine(r) {
			for _, f := range r.Files {
				if mineNow[strings.ToLower(f)] || shared[f] != "" || isSetting(f) {
					continue
				}
				for _, at := range append([]string{f}, b.offPaths(f)...) {
					if isFile(at) && inside(at, b.Dir) {
						if err := t.move(at, filepath.Join(keep, "old", filepath.FromSlash(rel(b.Dir, f)))); err != nil {
							return fail(err)
						}
					}
				}
			}
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(r.Files), func(f string) bool { return mineNow[strings.ToLower(f)] })
		if len(kept) != len(r.Files) {
			h := map[string]string{}
			for f, s := range r.Hash {
				if !mineNow[strings.ToLower(f)] {
					h[f] = s
				}
			}
			if r.Files, r.Hash = kept, h; !slices.ContainsFunc(kept, isActive) {
				p.Notes = append(p.Notes, r.Name+" is replaced by this mod.")
				continue
			}
		}
		out = append(out, r)
	}
	out = append(out, rec)
	if err := t.handOver(out, func(r modRecord) bool { return !b.isOn(r) }); err != nil {
		return fail(err)
	}
	if err := t.done(out); err != nil {
		return nil, err
	}
	if wasOff { // it was off before, so it stays off. Both are one step for Undo
		l := b.steps()
		if err := b.set(Mod{Name: p.Name, Files: rec.Files}, false, now); err != nil {
			return p.Notes, err
		}
		if n := b.steps(); len(n) > 1 && len(l) > 0 {
			s := l[0]
			s.Moves = append(slices.Clone(s.Moves), n[0].Moves...)
			b.keepSteps(append([]modStep{s}, l[1:]...))
		}
	}
	return p.Notes, nil
}

func (b ModBox) keepSteps(l []modStep) {
	x, _ := json.Marshal(l[:min(len(l), keepSteps)])
	atomicWrite(b.stepFile(), x)
}

// ---- the list on the internet ----

type WebMod struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Repo    string `json:"repo"`
	Host    string `json:"host"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	Likes   int    `json:"likes"`
	Yes     int    `json:"yes"`
	Total   int    `json:"total"`
}

const modListURL = "https://portwatch-vi.xyz/api/lab/mods"

var (
	repoRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*/[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)
	idRe     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	skipName = regexp.MustCompile(`(?i)(^|[-_.])(sdk|linux|macos|android|ps5|arm64|win32|x86|source|sources|src|symbols|debug|developer|installer)([-_.]|$)`)
	forges   = map[string]string{"": "github.com", "github": "github.com", "gitlab": "gitlab.com", "codefloe": "codefloe.com", "codeberg": "codeberg.org"}
)

func parseMods(b []byte) ([]WebMod, error) {
	var in struct {
		Mods []struct {
			ID, Name, Repo, Forge, Category, Status, Summary string
			Likes                                            int
			Hidden, Archived, Disabled                       bool
			Works                                            []struct {
				Build  string
				Yes, N int
			}
		}
	}
	if json.Unmarshal(b, &in) != nil {
		return nil, errors.New("the mod list could not be read")
	}
	out := []WebMod{}
	seen := map[string]bool{}
	for _, m := range in.Mods {
		host := forges[m.Forge]
		if m.Status != "listed" || m.Hidden || m.Archived || m.Disabled || host == "" || !idRe.MatchString(m.ID) || !repoRe.MatchString(m.Repo) ||
			m.Category == "launchers" || seen[m.ID] || clean(m.Name, 60) == "" {
			continue
		}
		seen[m.ID] = true
		x := WebMod{ID: m.ID, Name: clean(m.Name, 60), Repo: m.Repo, Host: host, Kind: clean(m.Category, 30), Summary: clean(m.Summary, 200), Likes: m.Likes}
		for _, w := range m.Works {
			if strings.HasPrefix(w.Build, "tequila") && w.N > 0 && w.Yes >= 0 && w.Yes <= w.N {
				x.Yes, x.Total = x.Yes+w.Yes, x.Total+w.N
			}
		}
		out = append(out, x)
	}
	good := func(m WebMod) bool { return m.Total > 0 && m.Yes*4 >= m.Total*3 }
	sort.SliceStable(out, func(i, j int) bool {
		if good(out[i]) != good(out[j]) {
			return good(out[i])
		}
		return out[i].Likes > out[j].Likes
	})
	return out, nil
}

// planWeb downloads the newest release of a mod and checks it against its SHA-256.
func planWeb(name, repo string, r release, say Progress) (ModPlan, error) {
	var pick []asset
	for _, a := range r.Assets {
		switch strings.ToLower(path.Ext(a.Name)) {
		case ".zip", ".dll", ".asi", ".luau":
			if segRe.MatchString(a.Name) && !skipName.MatchString(a.Name) && a.sha() != "" && a.Size > 0 && a.Size <= maxMod {
				pick = append(pick, a)
			}
		}
	}
	if len(pick) != 1 {
		return ModPlan{}, errors.New("this mod has several files or its own steps. Open its page, download the right file, then press Add file")
	}
	f, err := os.CreateTemp("", "paradise-mod-*")
	if err != nil {
		return ModPlan{}, err
	}
	f.Close()
	defer os.Remove(f.Name())
	if err := fetchChecked("https://github.com/"+repo+"/releases/download/"+r.Tag+"/"+pick[0].Name, f.Name(), pick[0].sha(), maxMod, say); err != nil {
		return ModPlan{}, err
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		return ModPlan{}, err
	}
	p, err := planMod(pick[0].Name, b)
	p.Name, p.Repo, p.Tag = first(name, p.Name), repo, r.Tag
	return p, err
}

// ---- backup ----

var modDirs = []string{"mods", "plugins", "scripts", "profiles", "packages", "native/mods", "native/plugins", "native/scripts", "native/profiles", "native/packages"}

func (b ModBox) backup(now time.Time) (string, error) {
	var files []string
	for _, d := range modDirs {
		filepath.WalkDir(filepath.Join(b.Dir, d), func(p string, e fs.DirEntry, err error) error {
			if err == nil && e.IsDir() && strings.EqualFold(p, filepath.Join(b.mods(), "removed")) {
				return fs.SkipDir
			}
			if err == nil && e.Type().IsRegular() {
				files = append(files, p)
			}
			return nil
		})
	}
	if len(files) == 0 {
		return "", errors.New("there are no mods to back up")
	}
	if err := os.MkdirAll(b.Backups, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(b.Backups, "mods-"+now.Format("20060102-150405")+".zip")
	f, err := os.Create(dst + ".tmp")
	if err != nil {
		return "", err
	}
	z := zip.NewWriter(f)
	for _, p := range files {
		rel, _ := filepath.Rel(b.Dir, p)
		w, e := z.Create(filepath.ToSlash(rel))
		if e == nil {
			var in *os.File
			if in, e = os.Open(p); e == nil {
				_, e = io.Copy(w, in)
				in.Close()
			}
		}
		err = errors.Join(err, e)
	}
	if err = errors.Join(err, z.Close(), f.Close()); err != nil {
		os.Remove(dst + ".tmp")
		return "", err
	}
	return dst, os.Rename(dst+".tmp", dst)
}

type ModBackup struct {
	Name string `json:"name"`
	When string `json:"when"`
	Size int64  `json:"size"`
}

func (b ModBox) backups() []ModBackup {
	out := []ModBackup{}
	m, _ := filepath.Glob(filepath.Join(b.Backups, "mods-*.zip"))
	sort.Sort(sort.Reverse(sort.StringSlice(m)))
	for _, p := range m {
		if st, err := os.Stat(p); err == nil {
			out = append(out, ModBackup{filepath.Base(p), ago(st.ModTime()), st.Size()})
		}
	}
	return out
}

// restore brings a backup back. The mods of now go to mods\removed first.
func (b ModBox) restore(name string, now time.Time) error {
	if filepath.Base(name) != name {
		return errors.New("that is no backup")
	}
	stage := filepath.Join(b.Dir, ".paradise-mods")
	os.RemoveAll(stage)
	defer os.RemoveAll(stage)
	files, err := unzip(filepath.Join(b.Backups, name), stage, maxMod, 4<<30, nil)
	if err != nil {
		return err
	}
	for f := range files {
		if !slices.ContainsFunc(modDirs, func(d string) bool { return strings.HasPrefix(f, d+"/") }) {
			return errors.New("this is not a backup of mods")
		}
	}
	keep := filepath.Join(b.mods(), "removed", now.Format("20060102-150405")+" before restore")
	for _, m := range b.list() {
		for _, f := range m.Files {
			rel, _ := filepath.Rel(b.Dir, f)
			for _, p := range append([]string{f}, b.offPaths(f)...) {
				if isFile(p) {
					if err := moveFile(p, filepath.Join(keep, rel)); err != nil {
						return errors.New(filepath.Base(p) + " is in use. Close the game first")
					}
				}
			}
		}
	}
	for f := range files {
		to := filepath.Join(b.Dir, filepath.FromSlash(f))
		if isFile(to) {
			rel, _ := filepath.Rel(b.Dir, to)
			if err := moveFile(to, filepath.Join(keep, rel)); err != nil {
				return err
			}
		}
		if err := moveFile(filepath.Join(stage, filepath.FromSlash(f)), to); err != nil {
			return err
		}
	}
	os.Remove(b.stepFile()) // earlier steps do not fit any more
	b.tidyStore()
	return nil
}

// modNews are the lines of the last game log that tell of trouble with mods.
func modNews(log string) []string {
	out := []string{}
	for _, l := range strings.Split(log, "\n") {
		low := strings.ToLower(l)
		if strings.Contains(l, "Mod key conflict: ") || strings.Contains(low, "mods") && (strings.Contains(low, "could not") || strings.Contains(low, "failed") || strings.Contains(low, "refus")) {
			s := cut(strings.TrimSpace(stampRE.ReplaceAllString(l, "")), 220)
			if !slices.Contains(out, s) && len(out) < 12 {
				out = append(out, s)
			}
		}
	}
	return out
}
