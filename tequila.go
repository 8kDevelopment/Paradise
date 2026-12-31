package main

import (
	"bytes"
	"debug/pe"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The two places Paradise works with: the folder of Tequila, and the game's program. Both are chosen by the
// player. Paradise never looks for them anywhere else.

const (
	engineExe = "tequila.exe"
	gameExe   = "game_scarlett_master.exe"
	titleID   = "7952987A"
	repoName  = "recompdev/tequila"
	devRepo   = "Ememas07/tequila" // where Tequila's makers put their test builds
	zipName   = "tequila-win64.zip"
)

// Known is a release with its files and their SHA-256. The first in known.json is the one this Paradise was made for.
type Known struct {
	Version, Date, Build, Zip string
	Size                      int64
	Files                     map[string]string
}

//go:embed known.json
var knownJSON []byte

var knownAll = func() (k []Known) { must(json.Unmarshal(knownJSON, &k)); return }()

var known = knownAll[0]

func knownBuild(build string) *Known {
	for i := range knownAll {
		if knownAll[i].Build == build {
			return &knownAll[i]
		}
	}
	return nil
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return p != "" && err == nil && st.Mode().IsRegular()
}
func isDir(p string) bool { st, err := os.Stat(p); return p != "" && err == nil && st.IsDir() }

// Engine is what Paradise finds in the chosen Tequila folder.
type Engine struct {
	Dir      string   `json:"dir"`
	OK       bool     `json:"ok"`
	Problem  string   `json:"problem"`
	Version  string   `json:"version"`
	Date     string   `json:"date"` // of the release, from its own CHANGELOG.md
	Build    string   `json:"build"`
	Native   bool     `json:"native"`   // the files of the Native version are there
	Classic  bool     `json:"classic"`  // the files Classic needs are there
	Missing  []string `json:"missing"`  // files of the release that are not there
	Official string   `json:"official"` // "yes", "changed" or "unknown"
	Changed  []string `json:"changed"`
	Pack     bool     `json:"pack"` // render.pack is made
}

var buildRE = regexp.MustCompile(`[0-9a-f]{12}-20\d{12}`)

var dash20 = []byte("-20")

// readBuild finds the build ID that Tequila carries inside its program.
func readBuild(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	const step, over = 4 << 20, 64
	buf := make([]byte, step+over)
	have := 0
	count := map[string]int{}
	for {
		n, err := io.ReadFull(f, buf[have:])
		for b, at := buf[:have+n], 0; ; at++ { // a plain search is ten times faster than a pattern
			i := bytes.Index(b[at:], dash20)
			if i < 0 {
				break
			}
			if at += i; at >= 12 && at+15 <= len(b) {
				if m := b[at-12 : at+15]; buildRE.Match(m) {
					count[string(m)]++
				}
			}
		}
		if err != nil {
			break
		}
		have = copy(buf, buf[len(buf)-over:])
	}
	best := ""
	for b, n := range count {
		if best == "" || n > count[best] || n == count[best] && b > best {
			best = b
		}
	}
	if best == "" {
		return "", errors.New("no build ID was found in " + filepath.Base(p))
	}
	return best, nil
}

var headRE = regexp.MustCompile(`(?m)^## v(\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?)`)

// readVersion takes the version from Tequila's own CHANGELOG.md, whose first heading is that of the release.
func readVersion(dir, build string) string {
	if k := knownBuild(build); k != nil {
		return k.Version
	}
	b, _ := os.ReadFile(filepath.Join(dir, "CHANGELOG.md"))
	if m := headRE.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

var dateRE = regexp.MustCompile(`(?m)^## v\S+ \((20\d\d-\d\d-\d\d)\)`)

func readDate(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, "CHANGELOG.md"))
	if m := dateRE.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

func is64(p string) bool {
	f, err := pe.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	return f.Machine == pe.IMAGE_FILE_MACHINE_AMD64
}

// nativeFiles are what the Native version needs from the release.
var nativeFiles = []string{"native/tequila_native.dll", "native/tequila-native.exe", "native/D3D12/D3D12Core.dll"}

var engineMemo struct {
	sync.Mutex
	key string
	e   Engine
}

// stampOf changes whenever one of the files does.
func stampOf(files ...string) string {
	var b strings.Builder
	for _, f := range files {
		if st, err := os.Stat(f); err == nil {
			fmt.Fprintf(&b, "%s|%d|%d;", f, st.Size(), st.ModTime().UnixNano())
		} else {
			b.WriteString(f + "|-;")
		}
	}
	return b.String()
}

// inspect looks at the chosen folder. The build is read once and kept until a file changes.
func inspect(dir string) Engine {
	if dir == "" {
		return Engine{Problem: "Choose the folder of Tequila."}
	}
	exe := filepath.Join(dir, engineExe)
	watch := []string{exe, filepath.Join(dir, "shader-replace"), filepath.Join(dir, "native", "render.pack"), filepath.Join(dir, "CHANGELOG.md")}
	for _, f := range nativeFiles {
		watch = append(watch, filepath.Join(dir, filepath.FromSlash(f)))
	}
	key := stampOf(watch...)
	engineMemo.Lock()
	defer engineMemo.Unlock()
	if engineMemo.key == key {
		return engineMemo.e
	}
	e := look(dir)
	engineMemo.key, engineMemo.e = key, e
	return e
}

func look(dir string) Engine {
	e := Engine{Dir: dir, Official: "unknown"}
	exe := filepath.Join(dir, engineExe)
	switch {
	case !filepath.IsAbs(dir):
		e.Problem = "The folder needs its full path."
		return e
	case !isDir(dir):
		e.Problem = "The folder is not there any more. Choose it again."
		return e
	case !isFile(exe):
		e.Problem = "There is no tequila.exe in this folder."
		return e
	case !is64(exe):
		e.Problem = "tequila.exe is damaged. Install Tequila again."
		return e
	}
	b, err := readBuild(exe)
	if err != nil {
		e.Problem = "This tequila.exe has no build ID, so it is not a Tequila release."
		return e
	}
	e.Build, e.Version, e.Date = b, readVersion(dir, b), readDate(dir)
	e.Native, e.Classic = true, true
	for _, f := range nativeFiles {
		if !isFile(filepath.Join(dir, filepath.FromSlash(f))) {
			e.Native = false
			e.Missing = append(e.Missing, f)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "shader-replace", "*.dxil")); len(m) == 0 {
		e.Classic = false
		e.Missing = append(e.Missing, "shader-replace")
	}
	if !e.Classic && !e.Native {
		e.Problem = "Files of Tequila are missing. Extract the whole zip, or install it again."
		return e
	}
	e.Pack = isFile(filepath.Join(dir, "native", "render.pack"))
	e.OK = true
	return e
}

// verify compares every file of the release with its SHA-256.
func verify(dir string, e Engine, step func(done, all int)) Engine {
	want := installedHashes(dir, e.Build)
	if want == nil {
		e.Official = "unknown"
		return e
	}
	e.Changed, e.Official = nil, "yes"
	n := 0
	for f, sha := range want {
		n++
		if step != nil && (n%8 == 0 || n == len(want)) {
			step(n, len(want))
		}
		if skipFile(f) {
			continue
		}
		if got, err := fileSHA(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			e.Changed = append(e.Changed, f+" (missing)")
		} else if got != sha {
			e.Changed = append(e.Changed, f)
		}
	}
	if len(e.Changed) > 0 {
		e.Official = "changed"
	}
	sortStrings(e.Changed)
	return e
}

func olderThan(e Engine, v string) bool {
	return e.OK && e.Version != "" && newer(v, e.Version) && !strings.HasPrefix(e.Version, v+"-")
}

// Game is the chosen program of the game.
type Game struct {
	Path    string `json:"path"`
	OK      bool   `json:"ok"`
	Problem string `json:"problem"`
	Size    int64  `json:"size"`
	Changed string `json:"changed"`
}

// checkGame accepts one program only, by its name and its kind.
func checkGame(p string) Game {
	g := Game{Path: p}
	switch {
	case p == "":
		g.Problem = "Choose " + gameExe + " in your game folder."
	case !strings.EqualFold(filepath.Base(p), gameExe):
		g.Problem = "Paradise only works with " + gameExe + "."
	case !filepath.IsAbs(p):
		g.Problem = "The file needs its full path."
	case !isFile(p):
		g.Problem = "The file is not there any more. Choose it again."
	case !is64(p):
		g.Problem = "The file is damaged or not complete."
	default:
		st, _ := os.Stat(p)
		g.OK, g.Size, g.Changed = true, st.Size(), st.ModTime().Format("2006-01-02")
	}
	return g
}

// inside tells whether a path lies in a folder, or is that folder.
func inside(p, dir string) bool {
	r, err := filepath.Rel(dir, p)
	return err == nil && (r == "." || filepath.IsLocal(r))
}

func latestHeading(b []byte) []byte {
	if i := bytes.Index(b, []byte("\n## v")); i >= 0 {
		return b[i+1:]
	}
	return b
}

func ago(t time.Time) string { return t.Format("2006-01-02 15:04") }
