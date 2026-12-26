package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Source is a saves folder of another launcher.
type Source struct {
	Name, Dir, Mission string
	Progress           int // percent of the story, negative when unknown
	When               time.Time
}

func (s Source) line() string {
	p := []string{}
	if s.Mission != "" && !strings.ContainsFunc(s.Mission, func(r rune) bool { return r > 0x17f && (r < 0x400 || r > 0x45f) && r != '’' && r != '…' }) {
		p = append(p, s.Mission)
	}
	if s.Progress >= 0 {
		p = append(p, fmt.Sprintf("%d%% of the story", s.Progress))
	}
	return strings.Join(append(p, s.When.Format("Jan 2, 3:04 PM")), " · ")
}

// Every launcher here keeps saves as data\<title>\saves, in one shared format.
var launcherDirs = []struct{ Name, Dir string }{
	{"VODKA", "vodka"}, {"VODKA or original LARP", "larp"}, {"VODKA Continued", "vodka-continued"}, {"LarpCity", "CNF-Larp-Community"},
	{"CNF-Larp", "CNF-Larp"}, {"Larp-AMD", "CNF-Larp-AMD"}, {"Larp More Better", "larp-more-better"}, {"Gimzzy", "gimzzylarp"}, {"Tequila", "tequila"},
	{"VIctory", "victory"}, {"Darner", "darner"}, {"ReVIctory", "revictory"},
}

// findSources lists saves of other launchers, newest first. active is the folder the game uses now.
func findSources(local, roaming string, extra map[string]string, active string) (out []Source) {
	seen := map[string]bool{key(active): true}
	add := func(name, dir string) {
		for _, d := range []string{filepath.Join(dir, "data", titleID, "saves"), filepath.Join(dir, titleID, "saves")} {
			if seen[key(d)] {
				continue
			}
			if s, ok := readSource(name, d); ok {
				seen[key(d)] = true
				out = append(out, s)
			}
		}
	}
	for _, l := range launcherDirs {
		add(l.Name, filepath.Join(local, l.Dir))
	}
	add("VODKA-RDNA", filepath.Join(roaming, "app.vglalala.vodka-rdna"))
	add("Project-Kovak", filepath.Join(roaming, "app.kovak"))
	for n, d := range extra {
		add(n, d)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return
}

func key(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return strings.ToLower(filepath.Clean(p))
}

// readSource accepts a folder only when it holds real save slots.
func readSource(name, dir string) (Source, bool) {
	s := Source{Name: name, Dir: dir, Progress: -1}
	files, newest := saveTree(dir)
	s.When = newest
	slots := 0
	best := time.Time{}
	top := map[string]int{}
	head := map[string]string{}
	for _, f := range files {
		v := filepath.Dir(f)
		c := filepath.Dir(v)
		n, err := strconv.Atoi(strings.TrimPrefix(strings.ToLower(filepath.Base(v)), "v"))
		if filepath.Base(f) != "1" || err != nil || !strings.HasPrefix(strings.ToUpper(filepath.Base(c)), "SARC") {
			continue
		}
		if o, ok := top[c]; !ok || n > o {
			top[c], head[c] = n, f
		}
	}
	for _, f := range head {
		b, err := os.ReadFile(f)
		title, pct, at, ok := saveHeader(b)
		if err != nil || !ok {
			continue
		}
		slots++
		if at.After(best) {
			best, s.Mission, s.Progress, s.When = at, title, pct, at
		}
	}
	return s, slots > 0
}

// saveHeader reads the 296-byte header of a save slot: time, story progress and mission name.
func saveHeader(b []byte) (title string, percent int, at time.Time, ok bool) {
	if len(b) != 296 {
		return
	}
	sec := int64(binary.LittleEndian.Uint64(b[16:]))
	at = time.Unix(sec, 0)
	if sec < 1577836800 || sec > 4102444800 {
		return
	}
	percent = int(math.Round(float64(binary.LittleEndian.Uint32(b[24:])) / (1 << 32) * 100))
	var u []uint16
	for i := 36; i+1 < len(b); i += 2 {
		c := binary.LittleEndian.Uint16(b[i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	title = clean(string(utf16.Decode(u)), 60)
	if strings.HasPrefix(title, "(") { // "(Autosave) ", in the language of the game
		if _, rest, ok := strings.Cut(title, ") "); ok {
			title = rest
		}
	}
	return title, percent, at, true
}

// pickedSaves finds the saves folder in or around the folder the player chose.
func pickedSaves(dir string) (Source, bool) {
	for _, d := range []string{dir, filepath.Join(dir, "saves"), filepath.Join(dir, titleID, "saves"), filepath.Join(dir, "data", titleID, "saves")} {
		if strings.EqualFold(filepath.Base(d), "saves") {
			if s, ok := readSource(filepath.Base(filepath.Dir(dir)), d); ok {
				return s, true
			}
		}
	}
	return Source{}, false
}

// transfer copies saves from src over dst. The current saves are backed up and also kept beside the new ones.
func transfer(src, dst, backups string, now time.Time) error {
	if key(src) == key(dst) {
		return fmt.Errorf("these are the saves you already use")
	}
	before, err := hashTree(src)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "paradise-transfer-*.zip")
	if err != nil {
		return err
	}
	f.Close()
	defer os.Remove(f.Name())
	if err := writeZip(src, f.Name()); err != nil {
		return err
	}
	if after, err := hashTree(src); err != nil || after != before {
		return fmt.Errorf("the other game is still saving. Close it, then try again")
	}
	if isDir(dst) {
		if files, _ := saveTree(dst); len(files) > 0 {
			if _, err := makeBackup(dst, backups, now); err != nil {
				return err
			}
		}
	} else if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := restoreBackup(Backup{Path: f.Name()}, dst, now); err != nil {
		return err
	}
	if got, err := hashTree(dst); err != nil || got != before {
		return fmt.Errorf("the copy does not match. Restore your newest backup in My backups")
	}
	return nil
}
