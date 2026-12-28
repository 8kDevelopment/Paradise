package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const appVersion = "1.26.0"

// whatsNew is shown at the bottom the first time a new version starts.
const whatsNew = "New: Upscaling quality in Settings, Graphics, also with Real FPS on."

// Found again inside the .exe, so a file's version is known without running it.
var versionMark = "PARADISE-LAUNCHER/" + appVersion + "/"

var (
	markRe  = regexp.MustCompile(`PARADISE-LAUNCHER/(\d{1,4}\.\d{1,4}\.\d{1,4})/`)
	verRe   = regexp.MustCompile(`^v?(\d{1,4})\.(\d{1,4})\.(\d{1,4})$`)
	ghRe    = regexp.MustCompile(`^(?:https://github\.com/)?([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+?)(?:\.git)?/?$`)
	storeRe = regexp.MustCompile(`^Paradise-(\d+\.\d+\.\d+)\.exe$`)
)

const maxApp = 64 << 20

// Release is a launcher version the player can switch to.
type Release struct {
	Version, File, URL, Sha string // File when it is on this PC, URL when it must be downloaded
}

func newer(a, b string) bool { // is a newer than b
	x, y := verRe.FindStringSubmatch(a), verRe.FindStringSubmatch(b)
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
	return false
}

// updateRepo reads update.txt: the GitHub project that publishes new versions.
func updateRepo(dirs ...string) string {
	for _, d := range dirs {
		b, err := os.ReadFile(filepath.Join(d, "update.txt"))
		if err != nil {
			continue
		}
		for _, l := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
			l = strings.TrimSpace(l)
			if l == "" || l[0] == '#' {
				continue
			}
			if m := ghRe.FindStringSubmatch(l); m != nil && repoRe.MatchString(m[1]) {
				return m[1]
			}
		}
	}
	return ""
}

func listReleases(repo string) ([]Release, error) {
	b, err := fetchBytes("https://api.github.com/repos/"+repo+"/releases?per_page=30", 8<<20)
	if err != nil {
		return nil, err
	}
	var in []release
	if json.Unmarshal(b, &in) != nil {
		return nil, errors.New("the list of versions could not be read")
	}
	var out []Release
	for _, r := range in {
		if r.Draft || r.Prerelease || !verRe.MatchString(r.Tag) {
			continue
		}
		for _, a := range r.Assets {
			if a.Name == "Paradise.zip" && a.sha() != "" && a.Size > 0 && a.Size <= maxApp {
				out = append(out, Release{Version: strings.TrimPrefix(r.Tag, "v"), URL: "https://github.com/" + repo + "/releases/download/" + r.Tag + "/Paradise.zip", Sha: a.sha()})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return newer(out[i].Version, out[j].Version) })
	return out, nil
}

// readApp takes Paradise.exe, or a zip that holds it, and proves it is a Paradise for 64-bit Windows.
func readApp(p string) (exe []byte, version string, err error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, "", err
	}
	if st.Size() > maxApp {
		return nil, "", errors.New("this file is too large to be Paradise")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, "", err
	}
	if bytes.HasPrefix(b, []byte("PK")) {
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, "", errors.New("the zip is damaged. Download it again")
		}
		b = nil
		for _, f := range z.File {
			n := f.Name[strings.LastIndexAny(f.Name, `/\`)+1:]
			if !strings.EqualFold(n, "Paradise.exe") {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return nil, "", err
			}
			b, err = io.ReadAll(io.LimitReader(r, maxApp+1))
			r.Close()
			if err != nil {
				return nil, "", errors.New("the zip is damaged. Download it again")
			}
			break
		}
	}
	m := markRe.FindSubmatch(b)
	if m == nil || !isExe64(b) || len(b) > maxApp {
		return nil, "", errors.New("this file is not Paradise 1.6.0 or newer")
	}
	return b, string(m[1]), nil
}

func isExe64(b []byte) bool {
	if len(b) < 0x40 || b[0] != 'M' || b[1] != 'Z' {
		return false
	}
	o := int64(binary.LittleEndian.Uint32(b[0x3c:]))
	return o+24 <= int64(len(b)) && string(b[o:o+4]) == "PE\x00\x00" && binary.LittleEndian.Uint16(b[o+4:]) == 0x8664 &&
		binary.LittleEndian.Uint16(b[o+22:])&0x2002 == 2
}

// keepSelf stores a copy of the running version, so it can be brought back later.
func keepSelf(self, store string) error {
	p := filepath.Join(store, "Paradise-"+appVersion+".exe")
	if a, e1 := os.Stat(self); e1 == nil {
		if b, e2 := os.Stat(p); e2 == nil && a.Size() == b.Size() {
			return nil
		}
	}
	b, v, err := readApp(self)
	if err != nil || v != appVersion {
		return err
	}
	if err := os.MkdirAll(store, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(p+".tmp", p); err != nil {
		return err
	}
	if l := storedApps(store); len(l) > 8 {
		for _, r := range l[8:] {
			os.Remove(r.File)
		}
	}
	return nil
}

func storedApps(store string) (out []Release) {
	es, _ := os.ReadDir(store)
	for _, e := range es {
		if m := storeRe.FindStringSubmatch(e.Name()); m != nil {
			out = append(out, Release{Version: m[1], File: filepath.Join(store, e.Name())})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return newer(out[i].Version, out[j].Version) })
	return
}

// olderApps lists versions before cur, one entry each. Copies on this PC win over downloads.
func olderApps(cur string, stored, online []Release) (out []Release) {
	seen := map[string]bool{}
	for _, r := range append(append([]Release{}, stored...), online...) {
		if newer(cur, r.Version) && !seen[r.Version] {
			seen[r.Version] = true
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return newer(out[i].Version, out[j].Version) })
	return
}

// newestApp finds the newest version after cur. A copy on this PC wins over the same version online.
func newestApp(cur string, stored, online []Release) (best Release) {
	for _, r := range append(append([]Release{}, stored...), online...) {
		if newer(r.Version, cur) && (best.Version == "" || newer(r.Version, best.Version)) {
			best = r
		}
	}
	return
}

func (r Release) get() ([]byte, error) {
	p := r.File
	if p == "" {
		f, err := os.CreateTemp("", "paradise-app-*.zip")
		if err != nil {
			return nil, err
		}
		f.Close()
		p = f.Name()
		defer os.Remove(p)
		if err := fetchChecked(r.URL, p, r.Sha, maxApp); err != nil {
			return nil, err
		}
	}
	b, v, err := readApp(p)
	if err == nil && v != r.Version {
		err = errors.New("the file is version " + v + ", not " + r.Version)
	}
	return b, err
}

// swapApp replaces the running .exe. Windows allows renaming it while it runs, and any failure puts it back.
func swapApp(self string, exe []byte) error {
	tmp, old := self+".new", self+".old"
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, exe, 0o755); err != nil {
		return errors.New("Paradise cannot write to its own folder. Move it to a folder such as Documents")
	}
	if b, err := os.ReadFile(tmp); err != nil || !bytes.Equal(b, exe) {
		return errors.New("the new version was not written correctly. Is the drive full?")
	}
	os.Remove(old)
	if err := os.Rename(self, old); err != nil {
		return err
	}
	if err := os.Rename(tmp, self); err != nil {
		os.Rename(old, self)
		return err
	}
	return nil
}
