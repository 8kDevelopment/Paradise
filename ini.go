package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "embed"
	"encoding/json"
)

// Setting is one line of Tequila's settings.ini. The list comes out of Tequila's own source (tools/tequila.py).
type Setting struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	About    string   `json:"about"`
	Choices  []string `json:"choices"`
	Usual    string   `json:"usual"`
	Advanced bool     `json:"advanced"`
	Launch   bool     `json:"launch"` // set by a variable at the start, not in the file
	Native   bool     `json:"native"` // only the Native version reads it
	Free     bool     `json:"free"`
	When     string   `json:"when"`
	Env      string   `json:"env"`
}

//go:embed schema.json
var schemaJSON []byte

var schema = func() (s struct {
	Settings         []Setting
	PS5Pro, PS5ProRT map[string]string
}) {
	must(json.Unmarshal(schemaJSON, &s))
	return
}()

var settingOf = func() map[string]*Setting {
	m := map[string]*Setting{}
	for i := range schema.Settings {
		m[schema.Settings[i].Key] = &schema.Settings[i]
	}
	return m
}()

type Values map[string]string

// ownScale tells whether an upscaler mode is a part of the width, such as 0.75, and none of the named steps.
func ownScale(v string) bool {
	n, err := strconv.ParseFloat(v, 64)
	return err == nil && n >= 0.33 && n <= 1 && scaleRE.MatchString(v)
}

var scaleRE = regexp.MustCompile(`^(0?\.\d{1,4}|1(\.0+)?)$`)

const usual = "default"

// value returns the text the file has to hold for v, or "" when v is none of the choices.
func (s *Setting) value(v string) string {
	v = strings.TrimSpace(v)
	if strings.EqualFold(v, usual) {
		return usual
	}
	if s.Free {
		return v
	}
	for _, c := range s.Choices {
		if strings.EqualFold(c, v) {
			return c
		}
	}
	if s.Key == "upscaler_mode" && ownScale(v) {
		return v
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		for _, c := range s.Choices {
			if m, err := strconv.ParseFloat(c, 64); err == nil && m == n {
				return c
			}
		}
	}
	return ""
}

func entry(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if line == "" || strings.ContainsRune(";#[", rune(line[0])) {
		return
	}
	k, v, ok := strings.Cut(line, "=")
	if i := strings.IndexAny(v, ";#"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(k), strings.TrimSpace(v), ok
}

func readIni(text string) Values {
	out := Values{}
	for _, l := range strings.Split(text, "\n") {
		k, v, ok := entry(l)
		s := settingOf[k]
		if !ok || s == nil || s.Launch {
			continue
		}
		if v = s.value(v); v == usual {
			delete(out, k)
		} else if v != "" {
			out[k] = v
		}
	}
	return out
}

func comment(line string) string {
	_, v, _ := strings.Cut(line, "=")
	if i := strings.IndexAny(v, ";#"); i >= 0 {
		return v[i:]
	}
	return ""
}

// writeIni changes settings in the text of settings.ini. Every other line and every remark stays.
func writeIni(text string, change Values) (string, error) {
	for k, v := range change {
		s := settingOf[k]
		if s == nil || s.Launch {
			return "", errors.New("Tequila has no setting " + k)
		}
		if s.value(v) != v || v == "" {
			return "", errors.New(s.Label + " cannot be " + v)
		}
	}
	bom := strings.HasPrefix(text, "\ufeff")
	text = strings.TrimPrefix(text, "\ufeff")
	nl := "\n"
	if text == "" || strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	var lines []string
	if t := strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"); t != "" {
		lines = strings.Split(t, "\n")
	}
	last := map[string]int{}
	for i, l := range lines {
		if k, _, ok := entry(l); ok {
			last[k] = i
		}
	}
	done := map[string]bool{}
	var out []string
	for i, l := range lines {
		k, _, ok := entry(l)
		v, mine := change[k]
		if !ok || !mine {
			out = append(out, l)
			continue
		}
		c := comment(l)
		if v == usual || last[k] != i {
			if c != "" {
				out = append(out, c)
			}
			continue
		}
		head, _, _ := strings.Cut(l, "=")
		if c != "" {
			c = " " + c
		}
		out, done[k] = append(out, strings.TrimRight(head, " \t")+" = "+v+c), true
	}
	for _, sec := range []struct {
		name string
		adv  bool
	}{{"[picture]", false}, {"[untested]", true}} {
		var add []string
		for _, s := range schema.Settings {
			if v, ok := change[s.Key]; ok && v != usual && !done[s.Key] && s.Advanced == sec.adv {
				add = append(add, s.Key+" = "+v)
			}
		}
		if len(add) == 0 {
			continue
		}
		at := -1
		for i, l := range out {
			if strings.EqualFold(strings.TrimSpace(l), sec.name) {
				at = i
			}
		}
		if at < 0 {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			out = append(append(out, sec.name), add...)
			continue
		}
		end := at + 1
		for i := at + 1; i < len(out) && !strings.HasPrefix(strings.TrimSpace(out[i]), "["); i++ {
			if _, _, ok := entry(out[i]); ok {
				end = i + 1
			}
		}
		out = append(out[:end], append(add, out[end:]...)...)
	}
	s := strings.Join(out, nl)
	if s != "" {
		s += nl
	}
	if bom {
		s = "\ufeff" + s
	}
	return s, nil
}

func iniPath(data string) string { return filepath.Join(data, titleID, "settings.ini") }

func readText(p string) (string, error) {
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// chosenSize is the resolution chosen in the game's own menu, which counts before the one for the screen.
func chosenSize(text string) (size string) {
	for _, l := range strings.Split(text, "\n") {
		if k, v, ok := entry(l); ok && k == "resolution" {
			if strings.EqualFold(v, usual) {
				size = ""
			} else if v = strings.ToLower(v); optionOf["resolution"].valid(v) {
				size = v
			}
		}
	}
	return
}

// tidyIni takes lines out that a later line of the same setting overrules. The last one counts, as in the game.
func tidyIni(text string) (string, int) {
	lines := strings.Split(text, "\n")
	last := map[string]int{}
	for i, l := range lines {
		if k, _, ok := entry(l); ok && settingOf[k] != nil {
			last[k] = i
		}
	}
	out, n := []string{}, 0
	for i, l := range lines {
		if k, _, ok := entry(l); ok && settingOf[k] != nil && last[k] != i {
			n++
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n"), n
}

func loadIni(data string) (Values, error) {
	t, err := readText(iniPath(data))
	return readIni(t), err
}

// atomicWrite replaces a file as a whole, or leaves the old one.
func atomicWrite(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".paradise-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), p)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

const keepIni = 20

// saveIni changes the player's settings and keeps the file as it was in backups.
func saveIni(data, backups string, change Values, now time.Time) error {
	if len(change) == 0 {
		return nil
	}
	p := iniPath(data)
	old, err := readText(p)
	if err != nil {
		return err
	}
	text, err := writeIni(old, change)
	if err != nil || text == old {
		return err
	}
	if old != "" {
		if err := keepIniCopy(backups, old, now); err != nil {
			return errors.New("the backup of your settings could not be made, so nothing was changed: " + err.Error())
		}
	}
	return atomicWrite(p, []byte(text))
}

func iniCopies(dir string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, "settings-*.ini"))
	sortStrings(m)
	for i, j := 0, len(m)-1; i < j; i, j = i+1, j-1 {
		m[i], m[j] = m[j], m[i]
	}
	return m // newest first
}

func keepIniCopy(dir, text string, now time.Time) error {
	all := iniCopies(dir)
	if len(all) > 0 {
		if b, err := os.ReadFile(all[0]); err == nil && string(b) == text {
			return nil
		}
	}
	if err := atomicWrite(filepath.Join(dir, "settings-"+now.Format("20060102-150405.000")+".ini"), []byte(text)); err != nil {
		return err
	}
	if len(all) >= keepIni {
		for _, p := range all[keepIni-1:] {
			os.Remove(p)
		}
	}
	return nil
}

// restoreIni brings back a kept copy. The settings of now are kept too, so this can be undone.
func restoreIni(data, backups, name string, now time.Time) error {
	if filepath.Base(name) != name {
		return errors.New("that is no backup")
	}
	b, err := os.ReadFile(filepath.Join(backups, name))
	if err != nil {
		return err
	}
	if old, _ := readText(iniPath(data)); old != "" {
		if err := keepIniCopy(backups, old, now); err != nil {
			return err
		}
	}
	return atomicWrite(iniPath(data), b)
}
