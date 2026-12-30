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
	Known    bool     `json:"known"` // Paradise installed it
	Problems []string `json:"problems"`
}

type modRecord struct {
	Name  string
	Files []string
	Repo  string `json:",omitempty"`
	Tag   string `json:",omitempty"`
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
		m := Mod{Name: r.Name, Files: r.Files, Repo: r.Repo, Tag: r.Tag, Known: true}
		n := 0
		for _, f := range r.Files {
			if !inside(f, b.Dir) {
				n = -1 << 20
			}
			if isCode(f) && (isFile(f) || b.offAt(f) != "") {
				n++
				m.On = m.On || isFile(f)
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
	b.check(out)
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// check finds what keeps mods from working.
func (b ModBox) check(l []Mod) {
	is := func(p ...string) bool { return isFile(filepath.Join(append([]string{b.Dir}, p...)...)) }
	vise := is("vise_core.dll")
	names := map[string]int{}
	for i := range l {
		for _, f := range l[i].Files {
			if isCode(f) && l[i].On {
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
			if on && (ext == ".dll" || ext == ".asi") && !is64DLL(f) {
				say(filepath.Base(f) + " is not a 64-bit plugin, so it cannot load.")
			}
			if isCode(f) && on && names[strings.ToLower(filepath.Base(f))] > 1 {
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
		if m.On && low == "vicehook.dll" && vise {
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

// set turns a mod on or off. All its files change, or none.
func (b ModBox) set(m Mod, on bool) error {
	var did [][2]string
	for _, f := range m.Files {
		if !isCode(f) {
			continue
		}
		from, to := f, b.offPaths(f)[0]
		if on {
			from, to = b.offAt(f), f
		}
		if from == "" || !isFile(from) {
			continue
		}
		err := os.MkdirAll(filepath.Dir(to), 0o755)
		if err == nil && isFile(to) {
			err = errors.New("two copies of " + filepath.Base(f) + " exist. Remove one first")
		}
		if err == nil {
			err = os.Rename(from, to)
		}
		if err != nil {
			for _, d := range did {
				os.Rename(d[1], d[0])
			}
			return err
		}
		did = append(did, [2]string{from, to})
	}
	return nil
}

// remove moves a mod's files to mods\removed, where the player can get them back.
func (b ModBox) remove(m Mod, now time.Time) error {
	name := strings.Trim(regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`).ReplaceAllString(m.Name, "_"), ". ")
	dst := filepath.Join(b.mods(), "removed", now.Format("20060102-150405")+" "+name)
	for _, f := range m.Files {
		rel, err := filepath.Rel(b.Dir, f)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		for _, p := range append([]string{f}, b.offPaths(f)...) {
			if isFile(p) {
				if err := moveFile(p, filepath.Join(dst, rel)); err != nil {
					return errors.New(filepath.Base(p) + " is in use. Close the game first")
				}
			}
		}
	}
	r := b.load()
	r = slices.DeleteFunc(r, func(x modRecord) bool { return strings.EqualFold(x.Files[0], m.Files[0]) })
	return b.save(r)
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
}

var loaders = strings.Fields("hid.dll dinput8.dll winmm.dll version.dll xinput1_3.dll xinput1_4.dll dsound.dll winhttp.dll vise_core.dll")

// never are names that would replace a part of Tequila, of Windows' graphics or of a maker.
var never = strings.Fields("dxgi.dll d3d12.dll d3d11.dll d3d12core.dll sdl3.dll wininet.dll vcruntime140.dll d3dcompiler_47.dll tequila.exe tequila-launcher.exe tequila_native.dll")

var docRE = regexp.MustCompile(`(?i)^(licen[cs]e|readme|changelog|notice|third|credits|install|instructions|sha256sums).*|.*\.(md|pdf|url|html?|rtf|docx?)$`)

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
	rootDLL := false
	for n := range in {
		if !strings.Contains(n, "/") && (strings.EqualFold(path.Ext(n), ".dll") || strings.EqualFold(path.Ext(n), ".asi")) {
			rootDLL = true
		}
	}
	code := 0
	for n, data := range in {
		low, base := strings.ToLower(n), strings.ToLower(path.Base(n))
		ext := path.Ext(low)
		top, rest, deep := strings.Cut(low, "/")
		if deep && top == "bin" {
			low, n = rest, n[4:]
			top, _, deep = strings.Cut(low, "/")
		}
		switch ext {
		case ".exe", ".bat", ".cmd", ".ps1", ".vbs", ".js", ".msi", ".com", ".scr", ".reg", ".lnk", ".py", ".sh":
			p.Left = append(p.Left, n)
			continue
		}
		if slices.Contains(never, base) {
			return p, errors.New("this mod wants to replace " + path.Base(n) + ", a part of Tequila or of Windows' graphics. It was not installed")
		}
		if !deep && docRE.MatchString(base) || deep && (top == "docs" || top == "licenses" || top == "src" || top == "source") {
			p.Left = append(p.Left, n)
			continue
		}
		to := n
		switch {
		case deep && (top == "mods" || top == "plugins" || top == "scripts"):
			to = top + n[len(top):]
		case !deep && slices.Contains(loaders, base):
			p.Loader = append(p.Loader, path.Base(n))
		case !deep && base == "vise.ini":
		case !deep && ext == ".luau":
			to = "scripts/" + n
		case !deep && ext == ".asi" && bytes.Contains(data, []byte("vise_plugin_init\x00")):
			to = "plugins/" + n
		case !deep, deep && rootDLL:
			to = "mods/" + n
		default:
			return p, errors.New("the folders in this zip are not known, so it was not installed. Follow the steps of its creator")
		}
		if e := path.Ext(strings.ToLower(to)); e == ".dll" || e == ".asi" {
			if !isDLL64(data) {
				return p, errors.New(path.Base(n) + " is not a 64-bit Windows plugin")
			}
		}
		if isCode(to) {
			code++
		}
		p.Files[to] = data
	}
	if code == 0 {
		return p, errors.New("there is no mod in this file")
	}
	for f := range p.Files {
		p.List = append(p.List, f)
	}
	sort.Slice(p.List, func(i, j int) bool { // the code first, because it names the mod
		if a, b := isCode(p.List[i]), isCode(p.List[j]); a != b {
			return a
		}
		return p.List[i] < p.List[j]
	})
	sort.Strings(p.Left)
	return p, nil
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
	case "mods", "plugins", "scripts", "bin":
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
	p.Replaces = nil
	for _, f := range p.List {
		to := filepath.Join(b.Dir, filepath.FromSlash(f))
		if (isFile(to) || b.offAt(to) != "") && !isSetting(f) {
			p.Replaces = append(p.Replaces, f)
		}
	}
}

// install writes a plan. Files it replaces go to mods\removed, and settings the player has are kept.
func (b ModBox) install(p ModPlan, now time.Time) error {
	keep := filepath.Join(b.mods(), "removed", now.Format("20060102-150405")+" before "+strings.Trim(regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`).ReplaceAllString(p.Name, "_"), ". "))
	var made []string
	var moved [][2]string
	undo := func(err error) error {
		for _, f := range made {
			os.Remove(f)
		}
		for i := len(moved) - 1; i >= 0; i-- {
			os.Rename(moved[i][1], moved[i][0])
		}
		return errors.New("the mod was not installed: " + err.Error())
	}
	wasOff := false
	files := []string{}
	for _, f := range p.List {
		to := filepath.Join(b.Dir, filepath.FromSlash(f))
		files = append(files, to)
		if isSetting(f) && isFile(to) {
			continue
		}
		for _, old := range append([]string{to}, b.offPaths(to)...) {
			if !isFile(old) {
				continue
			}
			wasOff = wasOff || old != to
			rel, _ := filepath.Rel(b.Dir, to)
			at := filepath.Join(keep, rel)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				return undo(err)
			}
			if err := os.Rename(old, at); err != nil {
				return undo(errors.New(filepath.Base(old) + " is in use. Close the game first"))
			}
			moved = append(moved, [2]string{old, at})
		}
		if err := atomicWrite(to, p.Files[f]); err != nil {
			return undo(err)
		}
		made = append(made, to)
	}
	rec := slices.DeleteFunc(b.load(), func(r modRecord) bool {
		return slices.ContainsFunc(r.Files, func(f string) bool { return strings.EqualFold(f, files[0]) })
	})
	if err := b.save(append(rec, modRecord{p.Name, files, p.Repo, p.Tag})); err != nil {
		return undo(err)
	}
	if wasOff {
		return b.set(Mod{Files: files}, false)
	}
	return nil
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

var modDirs = []string{"mods", "plugins", "scripts"}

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
		if a, _, _ := strings.Cut(f, "/"); !slices.Contains(modDirs, a) {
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
