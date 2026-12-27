package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"archive/zip"
	"bytes"
	"encoding/binary"
)

// fetch downloads url to dst. Windows' own curl does the work, so Paradise needs no network code of its own.
var fetch func(url, dst string, max int64) error

func fetchBytes(url string, max int64) ([]byte, error) {
	f, err := os.CreateTemp("", "paradise-*")
	if err != nil {
		return nil, err
	}
	f.Close()
	defer os.Remove(f.Name())
	if err := fetch(url, f.Name(), max); err != nil {
		return nil, err
	}
	return os.ReadFile(f.Name())
}

func fileSHA(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func fetchChecked(url, dst, sha string, max int64) error {
	if err := fetch(url, dst, max); err != nil {
		return err
	}
	if got, err := fileSHA(dst); err != nil || !strings.EqualFold(got, sha) {
		os.Remove(dst)
		return errors.New("the download does not match its published checksum, so it was not used")
	}
	return nil
}

// ---- mod browser ----

type Mod struct {
	ID, Name, Repo, Host, Category, Summary string
	Likes, Yes, Total                       int
}

var (
	repoRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*/[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)
	idRe     = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	segRe    = regexp.MustCompile(`^[A-Za-z0-9_.+-]+$`)
	skipName = regexp.MustCompile(`(?i)(^|[-_.])(sdk|linux|macos|android|ps5|arm64|win32|x86|source|sources|src|symbols|debug|developer|installer)([-_.]|$)`)
	forges   = map[string]string{"": "github.com", "github": "github.com", "gitlab": "gitlab.com", "codefloe": "codefloe.com", "codeberg": "codeberg.org"}
)

func clean(s string, max int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return ' '
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

func parseMods(b []byte) ([]Mod, error) {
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
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, errors.New("the mod list could not be read")
	}
	var out []Mod
	seen := map[string]bool{}
	for _, m := range in.Mods {
		host := forges[m.Forge]
		if m.Status != "listed" || m.Hidden || m.Archived || m.Disabled || host == "" || !idRe.MatchString(m.ID) ||
			!repoRe.MatchString(m.Repo) || m.Category == "launchers" || seen[m.ID] || clean(m.Name, 60) == "" {
			continue
		}
		seen[m.ID] = true
		x := Mod{ID: m.ID, Name: clean(m.Name, 60), Repo: m.Repo, Host: host, Category: m.Category, Summary: clean(m.Summary, 200), Likes: m.Likes}
		for _, w := range m.Works {
			if strings.HasPrefix(w.Build, "vodka") && w.N > 0 && w.Yes >= 0 && w.Yes <= w.N {
				x.Yes += w.Yes
				x.Total += w.N
			}
		}
		out = append(out, x)
	}
	good := func(m Mod) bool { return m.Total > 0 && m.Yes*4 >= m.Total*3 }
	sort.SliceStable(out, func(i, j int) bool {
		if good(out[i]) != good(out[j]) {
			return good(out[i])
		}
		return out[i].Likes > out[j].Likes
	})
	return out, nil
}

func filterMods(all []Mod, q string) (out []Mod) {
	q = strings.ToLower(strings.TrimSpace(q))
	for _, m := range all {
		if q == "" || strings.Contains(strings.ToLower(m.Name+" "+m.Repo+" "+m.Category+" "+m.Summary), q) {
			out = append(out, m)
		}
	}
	return
}

type asset struct {
	Name   string
	URL    string `json:"browser_download_url"`
	Size   int64
	Digest string
	State  string
}
type release struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []asset
}

func (a asset) sha() string {
	h, ok := strings.CutPrefix(strings.ToLower(a.Digest), "sha256:")
	if !ok || len(h) != 64 {
		return ""
	}
	return h
}

func latest(api string) (release, error) {
	var r release
	b, err := fetchBytes(api, 4<<20)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(b, &r) != nil || !segRe.MatchString(r.Tag) || r.Draft {
		return r, errors.New("no usable release was found")
	}
	return r, nil
}

const maxMod = 128 << 20

var errManual = errors.New("this mod needs its creator's own steps")

// ModPlan is a checked mod, ready to be written.
type ModPlan struct {
	Name, Repo, Tag string
	Files           map[string][]byte // full path to contents
}

func (p ModPlan) Paths() (s []string) {
	for k := range p.Files {
		s = append(s, k)
	}
	sort.Strings(s)
	return
}

func planMod(m Mod, exe, mods string) (ModPlan, error) {
	if m.Host != "github.com" {
		return ModPlan{}, errManual
	}
	r, err := latest("https://api.github.com/repos/" + m.Repo + "/releases/latest")
	if err != nil {
		return ModPlan{}, err
	}
	return planRelease(m, r, exe, mods)
}

// planRelease plans the files of one version. own are files of the version it replaces.
func planRelease(m Mod, r release, exe, mods string, own ...string) (ModPlan, error) {
	var pick []asset
	for _, a := range r.Assets {
		switch strings.ToLower(path.Ext(a.Name)) {
		case ".zip", ".dll", ".asi", ".luau":
			if a.State == "uploaded" && segRe.MatchString(a.Name) && !skipName.MatchString(a.Name) && a.sha() != "" && a.Size > 0 && a.Size <= maxMod {
				pick = append(pick, a)
			}
		}
	}
	if len(pick) != 1 {
		return ModPlan{}, errManual // none, or several to choose from
	}
	f, err := os.CreateTemp("", "paradise-mod-*")
	if err != nil {
		return ModPlan{}, err
	}
	f.Close()
	defer os.Remove(f.Name())
	url := "https://github.com/" + m.Repo + "/releases/download/" + r.Tag + "/" + pick[0].Name
	if err := fetchChecked(url, f.Name(), pick[0].sha(), maxMod); err != nil {
		return ModPlan{}, err
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		return ModPlan{}, err
	}
	p, err := planFile(m.Name, pick[0].Name, b, exe, mods, own...)
	p.Repo, p.Tag = m.Repo, r.Tag
	return p, err
}

// planFile checks one mod file or zip and decides where its parts go.
func planFile(title, name string, b []byte, exe, mods string, own ...string) (ModPlan, error) {
	mine := map[string]bool{}
	for _, f := range own {
		mine[strings.ToLower(f)] = true
	}
	var err error
	files := map[string][]byte{name: b}
	if strings.EqualFold(path.Ext(name), ".zip") {
		if files, err = modZip(b); err != nil {
			return ModPlan{}, err
		}
	}
	p := ModPlan{Name: title, Files: map[string][]byte{}}
	code := map[string]bool{}
	for rel, data := range files {
		dst, err := modTarget(rel, exe, mods)
		if err != nil {
			return p, err
		}
		if isCode(rel) {
			code[area(rel)] = true
			if !strings.EqualFold(path.Ext(rel), ".luau") && !isDLL64(data) {
				return p, errors.New("this mod is not a 64-bit Windows plugin")
			}
		}
		if _, err := os.Lstat(dst); !mine[strings.ToLower(dst)] && (err == nil || isFile(dst+offExt)) {
			return p, errors.New("you already have " + filepath.Base(dst) + ". Remove the old one first")
		}
		p.Files[dst] = data
	}
	for rel := range files {
		if !code[area(rel)] {
			return p, errManual
		}
	}
	if len(p.Files) == 0 {
		return p, errManual
	}
	return p, nil
}

func (p ModPlan) install() error {
	var made []string
	for _, dst := range p.Paths() {
		err := os.MkdirAll(filepath.Dir(dst), 0o755)
		var f *os.File
		if err == nil {
			f, err = os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		}
		if err == nil {
			made = append(made, dst)
			_, err = f.Write(p.Files[dst])
			if c := f.Close(); err == nil {
				err = c
			}
		}
		if err != nil {
			for _, m := range made {
				os.Remove(m)
			}
			return err
		}
	}
	return nil
}

func area(rel string) string {
	a, _, ok := strings.Cut(rel, "/")
	if !ok {
		return ""
	}
	return strings.ToLower(a)
}

func isCode(rel string) bool {
	switch strings.ToLower(path.Ext(rel)) {
	case ".dll", ".asi", ".luau":
		return true
	}
	return false
}

func isDLL64(b []byte) bool {
	if len(b) < 0x40 || b[0] != 'M' || b[1] != 'Z' {
		return false
	}
	o := int64(binary.LittleEndian.Uint32(b[0x3c:]))
	if o+24 > int64(len(b)) || string(b[o:o+4]) != "PE\x00\x00" {
		return false
	}
	return binary.LittleEndian.Uint16(b[o+4:]) == 0x8664 && binary.LittleEndian.Uint16(b[o+22:])&0x2000 != 0
}

var deviceRe = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)

func safePath(p string) bool {
	if p == "" || len(p) > 240 {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if s == "" || s != strings.TrimSpace(s) || s[0] == '.' || s[len(s)-1] == '.' || strings.ContainsAny(s, "\\:*?\"<>|") || deviceRe.MatchString(s) {
			return false
		}
		for _, r := range s {
			if r < 32 || r >= 0x200b && r <= 0x206f {
				return false
			}
		}
	}
	return true
}

func modZip(b []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) > 512 {
		return nil, errManual
	}
	files := map[string]*zip.File{}
	var names []string
	for _, f := range z.File {
		n := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasSuffix(n, "/") {
			continue
		}
		if !safePath(n) || !f.Mode().IsRegular() {
			return nil, errors.New("this mod's zip has unsafe file names, so it was not installed")
		}
		files[n] = f
		names = append(names, n)
	}
	known := func(s string) bool {
		switch strings.ToLower(s) {
		case "bin", "mods", "plugins", "scripts", "larp":
			return true
		}
		return false
	}
	// Releases often sit in one wrapper folder.
	wrap := ""
	if len(names) > 0 {
		if w, _, ok := strings.Cut(names[0], "/"); ok && !known(w) {
			all, inner := true, false
			for _, n := range names {
				rest, ok := strings.CutPrefix(n, w+"/")
				all = all && ok
				inner = inner || known(area(rest))
			}
			if all && inner {
				wrap = w + "/"
			}
		}
	}
	out := map[string][]byte{}
	var total int64
	for _, n := range names {
		rel := strings.TrimPrefix(n, wrap)
		low := strings.ToLower(rel)
		switch area(rel) {
		case "source", "src", "licenses", "docs":
			continue
		case "bin":
			rel = rel[4:]
			if a := area(rel); a != "plugins" && a != "scripts" {
				return nil, errManual
			}
		case "larp":
			rel = rel[5:]
			if area(rel) != "mods" {
				return nil, errManual
			}
		case "":
			base := strings.TrimSuffix(low, path.Ext(low))
			if ext := path.Ext(low); ext == ".md" || ext == "" || ext == ".txt" && (strings.HasPrefix(base, "license") || strings.HasPrefix(base, "readme") || strings.HasPrefix(base, "changelog") || strings.HasPrefix(base, "notice") || strings.HasPrefix(base, "third")) {
				continue
			}
		}
		if !isCode(rel) {
			switch strings.ToLower(path.Ext(rel)) {
			case ".ini", ".json", ".toml", ".cfg", ".txt", ".png", ".dds", ".wav":
			default:
				return nil, errManual
			}
		}
		f, err := files[n].Open()
		if err != nil {
			return nil, err
		}
		d, err := io.ReadAll(io.LimitReader(f, 192<<20-total+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if total += int64(len(d)); total > 192<<20 {
			return nil, errors.New("this mod is too large")
		}
		out[rel] = d
	}
	return out, nil
}

// modTarget decides where a file goes. Anything that would replace a loader is left to the user.
func modTarget(rel, exe, mods string) (string, error) {
	bin := filepath.Dir(exe)
	vise := isFile(filepath.Join(bin, "vise.ini")) && isFile(filepath.Join(bin, "vise_core.dll"))
	hook := isFile(filepath.Join(mods, "ViceHook.dll"))
	switch strings.ToLower(path.Base(rel)) {
	case "hid.dll", "dinput8.dll", "dxgi.dll", "d3d12.dll", "d3d11.dll", "winmm.dll", "version.dll", "xinput1_3.dll", "xinput1_4.dll",
		"dsound.dll", "winhttp.dll", "wininet.dll", "vcruntime140.dll", "d3dcompiler_47.dll", "vise_core.dll":
		return "", errManual
	}
	a, ext, name := area(rel), strings.ToLower(path.Ext(rel)), rel
	if a != "" {
		name = rel[len(a)+1:]
	} else {
		switch {
		case ext == ".dll", ext == ".asi" && hook && !vise:
			a = "mods"
		case ext == ".asi" && vise && !hook:
			a = "plugins"
		case ext == ".luau":
			a = "scripts"
		case ext == ".asi":
			return "", errors.New("this mod needs a mod loader first. Search for VISE here, press Install, then try again")
		default:
			return "", errManual
		}
	}
	if ext == ".luau" && a != "scripts" || ext == ".asi" && a == "scripts" || ext == ".dll" && a != "mods" {
		return "", errManual
	}
	switch a {
	case "mods":
		if ext == ".asi" && !hook {
			return "", errors.New("this mod needs ViceHook in your mods folder first")
		}
		return filepath.Join(mods, filepath.FromSlash(name)), nil
	case "plugins", "scripts":
		if !vise || ext == ".luau" && !isFile(filepath.Join(bin, "plugins", "vise-luau.asi")) {
			return "", errors.New("this mod needs VISE first. Search for VISE here, press Install, then try again")
		}
		return filepath.Join(bin, a, filepath.FromSlash(name)), nil
	}
	return "", errManual
}

// ---- zip helper for whole packages ----

func unzipTo(src, dst string, max int64) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	var total int64
	for _, f := range z.File {
		n := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasSuffix(n, "/") {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(n)) || strings.Contains(n, ":") || !f.Mode().IsRegular() {
			return errors.New("the zip has unsafe file names")
		}
		p := filepath.Join(dst, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(p)
		var k int64
		if err == nil {
			k, err = io.Copy(out, io.LimitReader(in, max-total+1))
			if c := out.Close(); err == nil {
				err = c
			}
		}
		in.Close()
		if err != nil {
			return err
		}
		if total += k; total > max {
			return errors.New("the zip is too large")
		}
	}
	return nil
}

// ---- radio ----

const radioScript = "Install-GTA6-Custom-Radio.cmd"

func radioPackage(root string) (string, error) {
	r, err := latest("https://api.github.com/repos/kunaiss/GTA-6-Custom-Radio-Station/releases/latest")
	if err != nil {
		return "", err
	}
	for _, a := range r.Assets {
		if a.Name != "GTA6-Custom-Radio.zip" || a.sha() == "" {
			continue
		}
		dir := filepath.Join(root, r.Tag)
		os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		zp := filepath.Join(dir, "radio.zip")
		if err := fetchChecked("https://github.com/kunaiss/GTA-6-Custom-Radio-Station/releases/download/"+r.Tag+"/"+a.Name, zp, a.sha(), maxMod); err != nil {
			return "", err
		}
		err := unzipTo(zp, dir, 512<<20)
		os.Remove(zp)
		if err != nil {
			return "", err
		}
		found := ""
		filepath.WalkDir(dir, func(p string, d os.DirEntry, e error) error {
			if e == nil && strings.EqualFold(d.Name(), radioScript) && (found == "" || len(p) < len(found)) {
				found = p
			}
			return nil
		})
		if found != "" {
			return found, nil
		}
	}
	return "", errors.New("the radio release has no installer Paradise can check")
}

// ---- story saves ----

type storySave struct {
	File string
	Size int64
	Sha  string
}

//go:embed assets/saves.json
var savesJSON []byte

func loadStories() (s []storySave) {
	json.Unmarshal(savesJSON, &s)
	return
}

func (s storySave) Title() string {
	n := strings.TrimRight(strings.TrimSuffix(s.File, ".zip"), "!")
	if strings.HasPrefix(n, "%") {
		p, _, _ := strings.Cut(n[1:], " ")
		return "Story " + p + "%"
	}
	return n
}

func (s storySave) get(cache, local string) (string, error) {
	for _, d := range []string{cache, local} {
		p := filepath.Join(d, s.File)
		if h, err := fileSHA(p); err == nil && h == s.Sha {
			return p, nil
		}
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	esc := strings.NewReplacer("%", "%25", " ", "%20", "!", "%21").Replace(s.File)
	p := filepath.Join(cache, s.File)
	var err error
	for _, ref := range []string{"v3.5.13", "main"} {
		if err = fetchChecked("https://raw.githubusercontent.com/isaac-btw/AmericasLauncher/"+ref+"/saves/"+esc, p, s.Sha, 32<<20); err == nil {
			return p, nil
		}
	}
	return "", err
}

// ---- VODKA versions ----

type version struct{ ID, Name, Line, Repo string }

// canBuild is false where the source alone does not give a proven working copy.
func (v version) canBuild() bool { return v.ID != "vodka-gtx" && v.ID != ownArc }

// from names the place a version is downloaded from.
func (v version) from() string {
	if v.ID == ownArc {
		return "github.com/" + v.Repo
	}
	return "git.gtahub.st/" + v.Repo
}

var versions = []version{
	{"vodka", "VODKA 0.9.2", "NVIDIA RTX. The last official version.", "github/git.vodka.build--skuza--vodka"},
	{"vodka-rdna", "VODKA-RDNA", "AMD Radeon RX 6000 or newer. Community version.", "VGLALALA/vodka-rdna"},
	{"vodka-gtx", "PascalVODKA", "NVIDIA GTX 10 series, 6 GB or more. Community version.", "CheatoOfficial/pascalvodka"},
	{ownArc, "Paradise Core for Intel Arc", "Intel Arc. Our own engine with the Arc corrections. Still a test.", "8kDevelopment/Paradise"},
	{"vodka-continued", "VODKA Continued", "NVIDIA RTX. A community continuation of VODKA.", "ClemEsBot1/vodka-continued"},
}

// ownArc is Paradise Core with the corrections for Intel Arc. oldArcID is the community engine that
// Paradise up to 1.22.0 downloaded. It has corrections too, so players who have it can go on with it.
const (
	ownArc   = "paradise-arc"
	oldArcID = "vodka-arc"
)

// The Arc engine that was the newest when this Paradise was made, for when GitHub's list cannot be read.
const (
	arcTag = "core-0.9.2-v14"
	arcSHA = "28ead4901a0a129cb4ee920ad09a635080d163087d443da1787445061f73a808"
)

var coreTagRe = regexp.MustCompile(`^core-(\d{1,4}\.\d{1,4}\.\d{1,4})-v(\d{1,4})(?:\.(\d{1,4}))?$`)

func ownArcAt() int {
	return slices.IndexFunc(versions, func(v version) bool { return v.ID == ownArc })
}

// coreNumber makes a release's tag one that newer can compare: core-0.9.2-v12.1 is 902.12.1.
func coreNumber(tag string) string {
	m := coreTagRe.FindStringSubmatch(tag)
	if m == nil {
		return ""
	}
	n := 0
	for _, x := range strings.Split(m[1], ".") {
		k, _ := strconv.Atoi(x)
		n = n*100 + k
	}
	if m[3] == "" {
		m[3] = "0"
	}
	return fmt.Sprintf("%d.%s.%s", n, m[2], m[3])
}

func newerCore(a, b string) bool {
	x, y := coreNumber(a), coreNumber(b)
	return x != "" && y != "" && newer(x, y)
}

// arcTagFile keeps which release an Arc engine came from. Paradise 1.23.0 wrote none, and only version 14 was out.
const arcTagFile = "paradise-release.txt"

func arcTagOf(dir string) string {
	if b, err := os.ReadFile(filepath.Join(dir, arcTagFile)); err == nil && coreNumber(strings.TrimSpace(string(b))) != "" {
		return strings.TrimSpace(string(b))
	}
	return "core-0.9.2-v14"
}

// arcRelease finds the newest Paradise Core for Intel Arc: its address, SHA-256 and tag.
func arcRelease(repo string) (url, sha, tag string) {
	at := func(tag, name string) string {
		return "https://github.com/" + repo + "/releases/download/" + tag + "/" + name
	}
	tag = arcTag
	url, sha = at(arcTag, "Paradise-Core-Arc-TEST.zip"), arcSHA
	b, err := fetchBytes("https://api.github.com/repos/"+repo+"/releases?per_page=100", 8<<20)
	var in []release
	if err != nil || json.Unmarshal(b, &in) != nil {
		return
	}
	for _, r := range in {
		if r.Draft || !newerCore(r.Tag, tag) {
			continue
		}
		for _, a := range r.Assets {
			if strings.HasPrefix(a.Name, "Paradise-Core-Arc") && strings.HasSuffix(a.Name, ".zip") && segRe.MatchString(a.Name) && a.sha() != "" {
				url, sha, tag = at(r.Tag, a.Name), a.sha(), r.Tag
			}
		}
	}
	return
}

const forge = "https://git.gtahub.st/"

func versionExe(root, id string) string {
	d := filepath.Join(root, id)
	names := []string{"vodka-continued.exe", "vodka.exe"}
	if p, _ := hw.cpu(); id == "vodka-rdna" && p == "AM5" && regexp.MustCompile(`Ryzen \d 9\d{3}`).MatchString(hw.CPU) {
		names = append([]string{"vodka-znver5.exe"}, names...) // built for Zen 5
	}
	for _, n := range names {
		if p := filepath.Join(d, n); isFile(p) {
			return p
		}
	}
	return ""
}

func getVersion(root string, v version) (string, error) {
	if v.ID == ownArc {
		url, sha, tag := arcRelease(v.Repo)
		p, err := putVersion(root, v.ID, url, sha)
		if err == nil {
			os.WriteFile(filepath.Join(filepath.Dir(p), arcTagFile), []byte(tag+"\n"), 0o644)
		}
		return p, err
	}
	api := forge + "api/v1/repos/"
	if v.ID == "vodka-gtx" {
		api = "https://api.github.com/repos/"
	}
	r, err := latest(api + v.Repo + "/releases/latest")
	if err != nil {
		return "", err
	}
	var z, sums *asset
	for i := range r.Assets {
		a := &r.Assets[i]
		n := strings.ToLower(a.Name)
		if n == "sha256sums.txt" {
			sums = a
		}
		if strings.HasSuffix(n, ".zip") && strings.Contains(n, "win") && !strings.Contains(n, "-nr-") && (z == nil || len(a.Name) < len(z.Name)) {
			z = a
		}
	}
	if z == nil || sums == nil || !strings.HasPrefix(z.URL, "https://") || !strings.HasPrefix(sums.URL, "https://") {
		return "", errors.New("this version has no Windows download with a checksum right now")
	}
	b, err := fetchBytes(sums.URL, 1<<20)
	if err != nil {
		return "", err
	}
	sha := ""
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == z.Name && len(f[0]) == 64 {
			sha = f[0]
		}
	}
	if sha == "" {
		return "", errors.New("the checksum for this version is missing, so it was not downloaded")
	}
	return putVersion(root, v.ID, z.URL, sha)
}

// putVersion downloads a version's zip, checks it and puts it in place.
func putVersion(root, id, url, sha string) (string, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	zp, stage := filepath.Join(root, id+".zip"), filepath.Join(root, id+".new")
	defer os.Remove(zp)
	defer os.RemoveAll(stage)
	os.RemoveAll(stage)
	if err := fetchChecked(url, zp, sha, 2<<30); err != nil {
		return "", err
	}
	if err := unzipTo(zp, stage, 6<<30); err != nil {
		return "", err
	}
	if id == ownArc { // the zip has a launcher of its own. The Paradise that runs now is the only one needed
		filepath.WalkDir(stage, func(p string, d os.DirEntry, e error) error {
			if e == nil && d.Type().IsRegular() && strings.EqualFold(d.Name(), "Paradise.exe") {
				os.Remove(p)
			}
			return nil
		})
	}
	return swapVersion(root, id, stage)
}

// swapVersion puts a new version in place and carries saves, mods and caches over.
func swapVersion(root, id, stage string) (string, error) {
	top := ""
	filepath.WalkDir(stage, func(p string, d os.DirEntry, e error) error {
		if e == nil && (d.Name() == "vodka.exe" || d.Name() == "vodka-continued.exe") && (top == "" || len(filepath.Dir(p)) < len(top)) {
			top = filepath.Dir(p)
		}
		return nil
	})
	if top == "" {
		return "", errors.New("the download has no vodka.exe")
	}
	cur, old := filepath.Join(root, id), filepath.Join(root, id+".old")
	had := isDir(cur)
	if had {
		if isDir(old) {
			for _, k := range []string{"data", "mods", "cache"} {
				if isDir(filepath.Join(old, k)) {
					return "", errors.New("an earlier update left your files in " + old + ". Move them out first")
				}
			}
			if err := os.RemoveAll(old); err != nil {
				return "", err
			}
		}
		if err := os.Rename(cur, old); err != nil {
			return "", err
		}
	}
	if err := os.Rename(top, cur); err != nil {
		if had {
			os.Rename(old, cur)
		}
		return "", err
	}
	if had {
		for _, k := range []string{"data", "mods", "cache"} {
			from, to := filepath.Join(old, k), filepath.Join(cur, k)
			if !isDir(from) {
				continue
			}
			if isDir(to) {
				if err := os.Rename(to, to+".shipped"); err != nil {
					return "", err
				}
			}
			if err := os.Rename(from, to); err != nil {
				return "", errors.New("your " + k + " folder is still in " + old)
			}
		}
		if _, err := bringMods(old, cur, ""); err != nil { // VISE, plugins and scripts sit beside vodka.exe
			return "", errors.New("some of your mods are still in " + old + ": " + err.Error())
		}
		if id == ownArc { // key bindings and the makers' files, which its zip does not have
			es, _ := os.ReadDir(old)
			for _, e := range es {
				if to := filepath.Join(cur, e.Name()); !exists(to) && e.Name() != arcTagFile {
					os.Rename(filepath.Join(old, e.Name()), to)
				}
			}
		}
		os.RemoveAll(old)
	}
	return versionExe(root, id), nil
}
