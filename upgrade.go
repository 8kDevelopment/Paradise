package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Installing, updating and rolling back Tequila. The new files are downloaded, checked against their SHA-256,
// extracted beside the old ones and looked through first. Only then the old files are moved to a folder of
// their own, from where they can be brought back. The player's files are not part of a release, so they stay.

const (
	rollDir  = ".paradise-rollback"
	stageDir = ".paradise-new"
	keepRoll = 3
)

var numRE = regexp.MustCompile(`^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})(?:-([0-9A-Za-z.]+))?$`)

// newer tells whether version a is newer than b. A test version is older than the finished one.
func newer(a, b string) bool {
	x, y := numRE.FindStringSubmatch(a), numRE.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			return p > q
		}
	}
	if x[4] == "" || y[4] == "" {
		return x[4] == "" && y[4] != ""
	}
	return x[4] > y[4]
}

// EngineRelease is a version of Tequila that can be installed.
type EngineRelease struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	Notes   string `json:"notes"`
	Sha     string `json:"sha"`
	URL     string `json:"-"`
	Size    int64  `json:"size"`
	Test    bool   `json:"test"`
	Dev     bool   `json:"dev"`   // from the test page of Tequila's makers
	Build   string `json:"build"` // when it is known before the download
}

// engineReleases lists the releases that have a SHA-256. dev are the test builds, only there when the player asked for them.
func engineReleases(l, dev []release) (out []EngineRelease) {
	out = releasesFrom(repoName, l)
	for _, r := range releasesFrom(devRepo, dev) {
		if !slices.ContainsFunc(out, func(o EngineRelease) bool { return o.Version == r.Version }) {
			r.Dev, r.Test = true, true
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return newer(out[i].Version, out[j].Version) })
	return
}

func releasesFrom(repo string, l []release) (out []EngineRelease) {
	for _, r := range l {
		a := r.find(zipName)
		if r.Draft || a == nil || a.sha() == "" || !numRE.MatchString(r.Tag) || a.Size <= 0 || a.Size > 256<<20 {
			continue
		}
		v := strings.TrimPrefix(r.Tag, "v")
		if slices.ContainsFunc(knownAll, func(k Known) bool { return v == k.Version && a.sha() != k.Zip }) { // these are known for certain
			continue
		}
		out = append(out, EngineRelease{Version: v, Date: r.Published.Format("2006-01-02"), Notes: r.Body, Sha: a.sha(), Size: a.Size, Test: r.Prerelease || strings.Contains(v, "-"),
			URL: "https://github.com/" + repo + "/releases/download/" + r.Tag + "/" + zipName})
	}
	return
}

// skipFile is true for files of a release that Tequila or the player changes.
func skipFile(f string) bool {
	f = strings.ToLower(f)
	return strings.HasPrefix(f, "mods/") || strings.HasPrefix(f, "data/") || strings.HasPrefix(f, "cache/") || strings.HasSuffix(f, ".ini")
}

// Manifest are the files of an installed release.
type Manifest struct {
	Version, Build, Zip string
	Files               map[string]string
	When                time.Time
}

var manifests string // the folder where Paradise keeps them

func manifestFile(build string) string { return filepath.Join(manifests, "tequila-"+build+".json") }

func readManifest(build string) *Manifest {
	if k := knownBuild(build); k != nil {
		return &Manifest{Version: k.Version, Build: k.Build, Zip: k.Zip, Files: k.Files}
	}
	var m Manifest
	b, err := os.ReadFile(manifestFile(build))
	if err != nil || !buildRE.MatchString(build) || json.Unmarshal(b, &m) != nil || m.Build != build || len(m.Files) == 0 {
		return nil
	}
	return &m
}

func installedHashes(dir, build string) map[string]string {
	if m := readManifest(build); m != nil {
		return m.Files
	}
	return nil
}

// Rollback is an older version that can be brought back.
type Rollback struct {
	Build   string `json:"build"`
	Version string `json:"version"`
	When    string `json:"when"`
	dir     string
	files   []string
}

type rollNote struct {
	Version, Build string
	Files          []string // moved here
	Added          []string // new in the version after it
	When           time.Time
}

func rollbacks(dir string) (out []Rollback) {
	m, _ := filepath.Glob(filepath.Join(dir, rollDir, "*", "rollback.json"))
	for _, p := range m {
		var n rollNote
		b, err := os.ReadFile(p)
		if err != nil || json.Unmarshal(b, &n) != nil || n.Build == "" {
			continue
		}
		out = append(out, Rollback{n.Build, n.Version, ago(n.When), filepath.Dir(p), n.Files})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].When > out[j].When })
	return
}

// zipCheck makes sure that a zip is an official release. list are the releases of Tequila, when they are known.
func zipCheck(p string, list []EngineRelease) (EngineRelease, error) {
	sha, err := fileSHA(p)
	if err != nil {
		return EngineRelease{}, err
	}
	for _, k := range knownAll {
		if sha == k.Zip {
			return EngineRelease{Version: k.Version, Sha: sha, Build: k.Build}, nil
		}
	}
	for _, r := range list {
		if r.Sha == sha {
			return r, nil
		}
	}
	return EngineRelease{}, errors.New("this zip is not an official Tequila release: its SHA-256 " + sha[:12] + "… is not on the list. Nothing was installed")
}

// mayInstall says whether Tequila may be put into this folder.
func mayInstall(dir, game string) error {
	switch {
	case !filepath.IsAbs(dir):
		return errors.New("choose a folder first")
	case filepath.Dir(dir) == dir:
		return errors.New("choose a folder, not a whole drive")
	case game != "" && inside(dir, filepath.Dir(game)):
		return errors.New("Tequila must not be in the game folder. Choose another folder")
	case isFile(filepath.Join(dir, gameExe)):
		return errors.New("this is a game folder. Choose another folder")
	}
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) || err == nil && len(es) == 0 || isFile(filepath.Join(dir, engineExe)) {
		return nil
	}
	if err != nil {
		return err
	}
	return errors.New("this folder has other files in it. Choose an empty folder")
}

// installEngine puts a checked zip into dir. sha is that of the zip, checked again right before it is opened.
func installEngine(zp, sha, version, dir, game string, now time.Time, say func(string, int64, int64)) (Engine, error) {
	var none Engine
	if err := mayInstall(dir, game); err != nil {
		return none, err
	}
	say("Checking the SHA-256", 0, 0)
	if got, err := fileSHA(zp); err != nil || got != sha {
		return none, errSum
	}
	if free := freeSpace(dir); free >= 0 && free < 600<<20 {
		return none, errors.New("there is not enough room on this drive")
	}
	fresh := !isDir(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return none, errors.New("Windows did not allow writing to this folder. Choose another one")
	}
	stage := filepath.Join(dir, stageDir)
	if err := os.RemoveAll(stage); err != nil {
		return none, err
	}
	defer func() {
		os.RemoveAll(stage)
		if fresh {
			os.Remove(dir) // only when nothing was installed
		}
	}()
	files, err := unzip(zp, stage, 128<<20, 512<<20, func(d, t int64) { say("Extracting", d, t) })
	if err != nil {
		return none, err
	}
	say("Checking the new version", 0, 0)
	e := look(stage)
	if !e.OK || !e.Native || !e.Classic {
		return none, errors.New("the new version is not complete, so the old one stays: " + first(e.Problem, strings.Join(e.Missing, ", ")))
	}
	if version != "" && e.Version != "" && e.Version != version {
		return none, errors.New("the zip holds " + e.Version + ", not " + version + ". The old version stays")
	}
	say("Installing", 0, 0)
	old := look(dir)
	if err := swapIn(dir, stage, old, first(version, e.Version), e.Build, files, now); err != nil {
		return none, err
	}
	b, _ := json.MarshalIndent(Manifest{first(version, e.Version), e.Build, sha, files, now}, "", " ")
	atomicWrite(manifestFile(e.Build), b)
	return look(dir), nil
}

// swapIn moves the files of the old release away and the new ones in. Any error puts everything back.
func swapIn(dir, stage string, old Engine, version, build string, files map[string]string, now time.Time) error {
	var names []string
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	away := map[string]bool{}
	for _, f := range names {
		if isFile(filepath.Join(dir, filepath.FromSlash(f))) {
			away[f] = true
		}
	}
	if m := readManifest(old.Build); m != nil { // files the new version does not have any more
		for f := range m.Files {
			if _, ok := files[f]; !ok && !skipFile(f) && isFile(filepath.Join(dir, filepath.FromSlash(f))) {
				away[f] = true
			}
		}
	}
	keep := filepath.Join(dir, rollDir, now.Format("20060102-150405"))
	type step struct{ from, to string }
	var did []step
	undo := func(err error) error {
		for i := len(did) - 1; i >= 0; i-- {
			if e := os.Rename(did[i].to, did[i].from); e != nil {
				return errors.New("the update failed, and " + filepath.Base(did[i].from) + " could not be put back. Your old files are in " + keep)
			}
		}
		os.RemoveAll(keep)
		return errors.New("a file is in use, so the old version stays. Close the game and try again (" + err.Error() + ")")
	}
	move := func(from, to string) error {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		did = append(did, step{from, to})
		return nil
	}
	note := rollNote{Version: old.Version, Build: old.Build, When: now}
	for f := range away {
		note.Files = append(note.Files, f)
	}
	sort.Strings(note.Files)
	for _, f := range names {
		if !away[f] {
			note.Added = append(note.Added, f)
		}
	}
	for _, f := range note.Files {
		p := filepath.FromSlash(f)
		if err := move(filepath.Join(dir, p), filepath.Join(keep, p)); err != nil {
			return undo(err)
		}
	}
	for _, f := range names {
		p := filepath.FromSlash(f)
		if err := move(filepath.Join(stage, p), filepath.Join(dir, p)); err != nil {
			return undo(err)
		}
	}
	if e := look(dir); !e.OK || e.Build != build {
		return undo(errors.New(first(e.Problem, "the new version could not be read")))
	}
	if len(note.Files) > 0 && old.Build != "" {
		b, _ := json.MarshalIndent(note, "", " ")
		if err := atomicWrite(filepath.Join(keep, "rollback.json"), b); err != nil {
			return undo(err)
		}
	}
	if l := rollbacks(dir); len(l) > keepRoll {
		for _, r := range l[keepRoll:] {
			os.RemoveAll(r.dir)
		}
	}
	return nil
}

// rollBack brings an older version back. The version of now is kept the same way, so this can be undone.
func rollBack(dir, build string, now time.Time) (Engine, error) {
	for _, r := range rollbacks(dir) {
		if r.Build != build {
			continue
		}
		old := look(dir)
		files := map[string]string{}
		for _, f := range r.files {
			files[f] = ""
		}
		if err := swapIn(dir, r.dir, old, r.Version, r.Build, files, now); err != nil {
			return Engine{}, err
		}
		os.RemoveAll(r.dir)
		return look(dir), nil
	}
	return Engine{}, errors.New("this version is not on this PC any more")
}
