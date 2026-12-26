package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Homestead is homestead.dll with a Homestead folder of pictures beside it, both directly in the
// mods folder. It is published on GTA HUB with a checksum list, so it gets its own installer.

const (
	homeRepo = "seven/homestead"
	homeDLL  = "homestead.dll"
	homeDir  = "Homestead"
	homeVISE = "0.9.9" // the first VISE whose maker says it no longer crashes Homestead
)

var (
	homeMod   = Mod{ID: "homestead", Name: "Homestead", Repo: homeRepo, Host: "git.gtahub.st", Category: "scripts", Summary: "Buy and furnish homes. Install also updates or repairs it."}
	homeAnyRe = regexp.MustCompile(`(?i)^homestead.*\.zip$`)
	homeZipRe = regexp.MustCompile(`(?i)^Homestead-(\d+\.\d+\.\d+)(-rc\.\d+)?( ?\(\d+\))?\.zip$`)
)

// withHomestead adds Homestead to the mod list when the list does not have it.
func withHomestead(l []Mod) []Mod {
	for _, m := range l {
		if strings.EqualFold(m.Repo, homeRepo) {
			return l
		}
	}
	n := min(3, len(l)) // on the first page
	return append(append(append([]Mod{}, l[:n]...), homeMod), l[n:]...)
}

const homeBase = forge + homeRepo + "/"

// homeRelease is one version of Homestead, as its maker's update list describes it.
type homeRelease struct {
	Version, Sha string
	Size         int64
}

var homeListRe = regexp.MustCompile(`(?s)^Homestead mod 1\s+version (\d+\.\d+\.\d+(?:-rc\.\d+)?)\s+size (\d+)\s+sha256 ([0-9a-f]{64})\s*$`)

// latestHomestead reads that list. Its releases page is the second choice.
func latestHomestead() (homeRelease, error) {
	b, err := fetchBytes(homeBase+"raw/branch/main/update/mod.txt", 4096)
	if err == nil {
		if m := homeListRe.FindStringSubmatch(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", ""))); m != nil {
			n, _ := strconv.ParseInt(m[2], 10, 64)
			return homeRelease{m[1], m[3], n}, nil
		}
	}
	return homesteadFromReleases()
}

func (h homeRelease) get(dst string) error {
	if h.Size > 512<<20 {
		return errors.New("the Homestead download is larger than expected")
	}
	return fetchChecked(homeBase+"releases/download/v"+h.Version+"/Homestead-"+h.Version+".zip", dst, h.Sha, 512<<20)
}

func homesteadFromReleases() (none homeRelease, err error) {
	b, err := fetchBytes(forge+"api/v1/repos/"+homeRepo+"/releases?limit=20", 8<<20)
	if err != nil {
		return none, err
	}
	var list []release
	if json.Unmarshal(b, &list) != nil {
		return none, errors.New("Homestead's list of versions could not be read")
	}
	for _, r := range list {
		var sums, name string
		var size int64
		for _, a := range r.Assets {
			if !strings.HasPrefix(a.URL, homeBase) {
				continue
			}
			if homeZipRe.MatchString(a.Name) {
				name, size = a.Name, a.Size
			} else if a.Name == "SHA256SUMS.txt" {
				sums = a.URL
			}
		}
		ver := strings.TrimPrefix(r.Tag, "v")
		if r.Draft || name != "Homestead-"+ver+".zip" || sums == "" {
			continue
		}
		b, err := fetchBytes(sums, 1<<20)
		if err != nil {
			return none, err
		}
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name && len(f[0]) == 64 {
				return homeRelease{ver, f[0], size}, nil
			}
		}
		return none, errors.New("Homestead's newest version has no checksum, so it was not used")
	}
	return none, errors.New("no Homestead download was found")
}

var errNoHome = errors.New("this zip has no homestead.dll. It is not the mod itself")

// sharedMods lists mods folders outside the VODKA folder that the game may also load from: the extra
// folder set in VODKA's launcher, and the shared one when Homestead's log says a second copy ran.
func sharedMods(bin, mods, appData, local string) (out []string) {
	for _, p := range []string{filepath.Join(bin, "launcher-config.json"), filepath.Join(appData, "app.skuza.vodka", "launcher-config.json")} {
		var c struct{ Paths struct{ ModsDir string } }
		b, err := os.ReadFile(p)
		if err == nil && json.Unmarshal(b, &c) == nil && filepath.IsAbs(c.Paths.ModsDir) && !strings.EqualFold(filepath.Clean(c.Paths.ModsDir), filepath.Clean(mods)) {
			out = append(out, c.Paths.ModsDir)
		}
	}
	if local != "" && strings.Contains(lastHomeLog(mods), "another homestead.dll") {
		out = append(out, filepath.Join(local, "larp", "mods"))
	}
	return
}

// lastHomeLog returns what Homestead wrote at its last start, in lower case.
func lastHomeLog(mods string) string {
	b, _ := tail(filepath.Join(mods, homeDir, "homestead.log"), 256<<10)
	s := strings.ToLower(string(b))
	if i := strings.LastIndex(s, "loaded into process"); i >= 0 {
		s = s[i:]
	}
	return s
}

// strayHomesteads finds every other copy near vodka.exe. A second copy stops the first one from working.
func strayHomesteads(bin, mods string, shared ...string) (out []string) {
	right := strings.ToLower(filepath.Join(mods, homeDLL))
	seen := map[string]bool{}
	for _, root := range append([]string{bin, mods, filepath.Join(bin, "mods"), filepath.Join(bin, "plugins"), filepath.Join(bin, "bin", "mods")}, shared...) {
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			if d.IsDir() {
				if n := strings.Count(rel, string(filepath.Separator)); rel != "." && (root == bin || n >= 3) {
					return filepath.SkipDir
				}
				return nil
			}
			low := strings.ToLower(p)
			if n := strings.ToLower(d.Name()); (n == homeDLL || strings.HasPrefix(n, homeDLL+".")) && low != right && !seen[low] {
				seen[low] = true
				out = append(out, p)
			}
			return nil
		})
	}
	return
}

// putHomestead unpacks the zip into the mods folder. Any failure leaves the old version as it was.
func putHomestead(zp, bin, mods, removed string, now time.Time, shared ...string) (moved int, err error) {
	z, err := zip.OpenReader(zp)
	if err != nil {
		return 0, errors.New("the zip is damaged. Download it again")
	}
	defer z.Close()
	prefix, found := "", false
	for _, f := range z.File {
		n := strings.ReplaceAll(f.Name, `\`, "/")
		i := strings.LastIndex(n, "/") + 1
		if strings.EqualFold(n[i:], homeDLL) && (!found || i < len(prefix)) {
			prefix, found = n[:i], true
		}
	}
	if !found {
		return 0, errNoHome
	}
	if err := os.MkdirAll(mods, 0o755); err != nil {
		return 0, err
	}
	stage, err := os.MkdirTemp(mods, ".homestead-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(stage)
	var total int64
	pics := 0
	for _, f := range z.File {
		rel, ok := strings.CutPrefix(strings.ReplaceAll(f.Name, `\`, "/"), prefix)
		if !ok || rel == "" || strings.HasSuffix(rel, "/") {
			continue
		}
		dll := strings.EqualFold(rel, homeDLL)
		if !dll && !strings.EqualFold(area(rel), homeDir) {
			continue // readme and licences
		}
		if !safePath(rel) || !f.Mode().IsRegular() {
			return 0, errors.New("this mod's zip has unsafe file names, so it was not installed")
		}
		if dll {
			rel = homeDLL
		} else {
			rel, pics = homeDir+rel[len(homeDir):], pics+1
		}
		n, err := unzipOne(f, filepath.Join(stage, filepath.FromSlash(rel)), 1<<30-total)
		if err != nil {
			return 0, err
		}
		total += n
	}
	head := make([]byte, 4096)
	if h, err := os.Open(filepath.Join(stage, homeDLL)); err == nil {
		n, _ := io.ReadFull(h, head)
		head = head[:n]
		h.Close()
	}
	if pics == 0 || !isDLL64(head) {
		return 0, errors.New("this is not a complete Homestead zip")
	}

	// Its log and any file of yours in the old folder come along.
	dir, dll := filepath.Join(mods, homeDir), filepath.Join(mods, homeDLL)
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil || !d.Type().IsRegular() || strings.EqualFold(d.Name(), homeDLL) {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if to := filepath.Join(stage, homeDir, rel); !exists(to) && err == nil {
			if b, e := os.ReadFile(p); e == nil && os.MkdirAll(filepath.Dir(to), 0o755) == nil {
				err = os.WriteFile(to, b, 0o644)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	// Other copies go to Removed mods first, in case they are wanted back.
	dst := filepath.Join(removed, now.Format("20060102-150405")+" Homestead copies")
	for _, p := range strayHomesteads(bin, mods, shared...) {
		if strings.HasPrefix(p, stage) {
			continue
		}
		rel, e := filepath.Rel(bin, p)
		if e != nil || !filepath.IsLocal(rel) {
			rel = filepath.Join(fmt.Sprintf("other folder %d", moved+1), filepath.Base(p))
		}
		if err := moveFile(p, filepath.Join(dst, rel)); err != nil {
			return moved, errors.New("another copy could not be moved: " + p + ". Close the game, then try again")
		}
		moved++
	}

	type step struct{ from, to string }
	var did []step
	mv := func(from, to string) error {
		if !exists(from) {
			return nil
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		did = append(did, step{from, to})
		return nil
	}
	for _, s := range []step{{dll, filepath.Join(stage, "old.dll")}, {dir, filepath.Join(stage, "old")},
		{filepath.Join(stage, homeDir), dir}, {filepath.Join(stage, homeDLL), dll}} { // the .dll goes last
		if err := mv(s.from, s.to); err != nil {
			for i := len(did) - 1; i >= 0; i-- {
				os.Rename(did[i].to, did[i].from)
			}
			return moved, errors.New("Homestead's files are in use. Close the game, then try again")
		}
	}
	if !isFile(dll) {
		return moved, errors.New("your antivirus probably removed homestead.dll. Allow the VODKA folder in it, then try again")
	}
	return moved, nil
}

func unzipOne(f *zip.File, to string, max int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return 0, err
	}
	in, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(in, max+1))
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil && n > max {
		err = errors.New("the zip is too large")
	}
	return n, err
}

// viseVersion reads the version of the VISE next to vodka.exe, or "".
func viseVersion(bin string) string {
	b, err := os.ReadFile(filepath.Join(bin, "vise-bundle.json"))
	var v struct{ Version string }
	if err != nil || !isFile(filepath.Join(bin, "vise_core.dll")) || json.Unmarshal(b, &v) != nil {
		return ""
	}
	return v.Version
}

func viseTooOld(bin string) bool { return newer(homeVISE, viseVersion(bin)) }

// homesteadTrouble reads Homestead's own log after a game and says what went wrong, or "".
func homesteadTrouble(bin, mods string, started time.Time) string {
	if !isFile(filepath.Join(mods, homeDLL)) {
		return ""
	}
	p := filepath.Join(mods, homeDir, "homestead.log")
	st, err := os.Stat(p)
	if err != nil || st.ModTime().Before(started) {
		return "Homestead did not start with the game. Press Install on it in Mods to repair it."
	}
	s := lastHomeLog(mods)
	switch {
	case strings.Contains(s, "no image of the game's build"):
		return "Homestead only works with game build 1.0.2.1. Your game files are another build."
	case strings.Contains(s, "entry protection failed"):
		return "Your Homestead is too old for this game. Press Update mods in Mods, Installed."
	case strings.Contains(s, "another homestead.dll"):
		return "Two copies of Homestead are installed. Press Install on it in Mods to repair it."
	case strings.Contains(s, "older homestead setup"):
		return "An old Homestead setup is still active. Open its Homestead.exe and choose Update."
	case strings.Contains(s, "homestead stopped:"):
		return "Homestead stopped with an error. Details: homestead.log in mods, Homestead."
	}
	return ""
}

func tail(p string, n int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > n {
		f.Seek(-n, io.SeekEnd)
	}
	return io.ReadAll(io.LimitReader(f, n))
}
