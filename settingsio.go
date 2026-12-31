package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// All settings in one file: to keep, to share, and as a copy before Tequila or an import changes something.

const (
	packStem = "paradise-settings-"
	packTime = "2006-01-02_15-04-05"
	packKeep = 20
)

// SettingsPack is such a file. An export leaves out what belongs to this PC. A backup holds everything.
type SettingsPack struct {
	Format   string   `json:"paradiseSettings"`
	Made     string   `json:"made"`
	Paradise string   `json:"paradise"`
	Tequila  string   `json:"tequila"`
	Ini      Values   `json:"settings"`
	Opt      Options  `json:"options"`
	Presets  []Preset `json:"presets"`
	Keys     string   `json:"keys"`           // the text of bindings.ini
	Text     *string  `json:"file,omitempty"` // only in a backup: settings.ini as it was
	Why      string   `json:"why,omitempty"`  // only in a backup
}

func packName(now time.Time) string { return packStem + now.Format(packTime) + ".json" }

func (a *App) pack(whole bool, why string, now time.Time) (SettingsPack, error) {
	c := a.conf()
	text, err := readText(iniPath(a.data()))
	if err != nil {
		return SettingsPack{}, err
	}
	p := SettingsPack{Format: "1", Made: now.Format("2006-01-02 15:04"), Paradise: appVersion, Tequila: inspect(c.Engine).Version, Ini: Values{}, Opt: Options{}, Presets: c.Custom, Keys: a.keysText(), Why: why}
	for k, v := range readIni(text) {
		if whole || !notShared[k] && !settingOf[k].Free {
			p.Ini[k] = v
		}
	}
	for k, v := range c.Opt {
		if whole || !notShared[k] {
			p.Opt[k] = v
		}
	}
	if whole {
		p.Text = &text
	}
	return p, nil
}

// backupAll keeps everything as it is now. Nothing is changed when this fails.
func (a *App) backupAll(why string, now time.Time) (string, error) {
	p, err := a.pack(true, why, now)
	if err != nil {
		return "", err
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	name := packName(now)
	for i := 2; isFile(filepath.Join(a.iniBackups(), name)); i++ { // two in one second
		name = strings.TrimSuffix(packName(now), ".json") + fmt.Sprintf("-%d.json", i)
	}
	if err := atomicWrite(filepath.Join(a.iniBackups(), name), b); err != nil {
		return "", errors.New("the backup of your settings could not be made, so nothing was changed: " + err.Error())
	}
	if l := a.packs(); len(l) > packKeep {
		for _, o := range l[packKeep:] {
			os.Remove(filepath.Join(a.iniBackups(), o.Name))
		}
	}
	return name, nil
}

type PackLine struct {
	Name    string `json:"name"`
	When    string `json:"when"`
	Why     string `json:"why"`
	Tequila string `json:"tequila"`
}

func (a *App) packs() []PackLine {
	out := []PackLine{}
	m, _ := filepath.Glob(filepath.Join(a.iniBackups(), packStem+"*.json"))
	sort.Sort(sort.Reverse(sort.StringSlice(m)))
	for _, f := range m {
		b, err := os.ReadFile(f)
		var p SettingsPack
		if err == nil && json.Unmarshal(b, &p) == nil && p.Format != "" {
			out = append(out, PackLine{filepath.Base(f), p.Made, p.Why, p.Tequila})
		}
	}
	return out
}

// readPack reads a file of Paradise, or one that Tequila's own launcher exported. left are the values nobody knows.
func readPack(b []byte) (p SettingsPack, left int, err error) {
	var t struct {
		Format   string
		Version  int
		Tequila  string
		Launch   map[string]any
		Settings map[string]string
	}
	switch {
	case len(b) > 4<<20:
	case json.Unmarshal(b, &t) == nil && t.Format == "tequila-settings":
		if t.Version > 1 {
			return p, 0, errors.New("this file comes from a newer Tequila. Update Paradise first")
		}
		p = SettingsPack{Format: "1", Tequila: t.Tequila, Ini: Values(t.Settings), Opt: Options{}}
		left = len(t.Launch) // the choices of that launcher have other names
	default:
		json.Unmarshal(b, &p)
	}
	if p.Format == "" {
		return p, 0, errors.New("this is no file with settings of Paradise or Tequila")
	}
	ini, opt := Values{}, Options{}
	for k, v := range p.Ini {
		s := settingOf[k]
		if s == nil || s.Launch || !s.Free && s.value(v) == "" || strings.ContainsAny(v, ";#\r\n") || len(v) > 256 {
			left++
			continue
		}
		ini[k] = s.value(v)
	}
	for k, v := range p.Opt {
		if o := optionOf[k]; o == nil || !o.valid(v) {
			left++
			continue
		}
		opt[k] = v
	}
	own := []Preset{}
	for _, x := range p.Presets {
		x.Name = clean(x.Name, 40)
		b, _ := json.Marshal(presetFile{"1", x.Name, x.Ini, x.Opt})
		if q, _, err := importPreset(b); err == nil && x.Name != "" && len(own) < 100 {
			q.ID, q.About = "my"+modID(q.Name)[:8], clean(x.About, 60)
			own = append(own, q)
		}
	}
	p.Ini, p.Opt, p.Presets = ini, opt, own
	return p, left, nil
}

// takePack uses a file. A backup of this PC comes back whole; anything else only as far as this PC can do it.
func (a *App) takePack(p SettingsPack, whole bool, now time.Time) (skip []string, err error) {
	c, h := a.conf(), a.hard()
	if c.Engine == "" {
		return nil, errors.New("connect Tequila first")
	}
	if _, err := a.backupAll("Before an import", now); err != nil {
		return nil, err
	}
	old, err := readText(iniPath(a.data()))
	if err != nil {
		return nil, err
	}
	opt := Options{}
	if whole && p.Text != nil {
		if err := atomicWrite(iniPath(a.data()), []byte(*p.Text)); err != nil {
			return nil, err
		}
		for k, v := range p.Opt {
			opt[k] = v
		}
	} else {
		files := have(c.Engine)
		for k, v := range c.Opt {
			if notShared[k] {
				opt[k] = v
			}
		}
		for k, v := range p.Opt {
			if !notShared[k] {
				opt[k] = v
			}
		}
		l := locks(h, files, opt)
		l.lockSteps(h, files, opt, p.Ini)
		for k, v := range opt {
			if v != optionOf[k].Default && l.why("+"+k, v) != "" {
				skip = append(skip, optionOf[k].Label)
				delete(opt, k)
			}
		}
		change := Values{}
		for k := range readIni(old) {
			if !notShared[k] && !settingOf[k].Free {
				change[k] = usual
			}
		}
		for k, v := range p.Ini {
			switch {
			case notShared[k] || settingOf[k].Free:
			case l.why(k, v) != "":
				skip = append(skip, first(settingOf[k].Label, k))
			default:
				change[k] = v
			}
		}
		if err := saveIni(a.data(), a.iniBackups(), change, now); err != nil {
			return nil, err
		}
	}
	if p.Keys != "" {
		if err := a.saveKeys(p.Keys, now); err != nil {
			skip = append(skip, "Keys ("+err.Error()+")")
		}
	}
	err = a.edit(func(c *Config) {
		c.Opt, c.Preset = opt, ""
		for _, q := range p.Presets {
			l := []Preset{}
			for _, o := range c.Custom {
				if o.ID != q.ID {
					l = append(l, o)
				}
			}
			c.Custom = append(l, q)
		}
	})
	if err != nil { // both or none
		atomicWrite(iniPath(a.data()), []byte(old))
	}
	sortStrings(skip)
	return skip, err
}

// migrate fits the player's settings to a new Tequila. Nothing is reset: values the new version does not know
// stay in the file, where Tequila passes over them, and only lines that overrule each other become one.
func (a *App) migrate(now time.Time) (did []string, err error) {
	text, err := readText(iniPath(a.data()))
	if err != nil {
		return nil, err
	}
	if t, n := tidyIni(text); n > 0 {
		if err := atomicWrite(iniPath(a.data()), []byte(t)); err != nil {
			return nil, err
		}
		did = append(did, fmt.Sprintf("%d double lines removed", n))
	}
	c := a.conf()
	if c.Opt.get("optiscaler") != "off" && c.Opt.get("dlss_int8") != "off" { // both together stop the game
		did = append(did, "DLSS INT8 turned off, because OptiScaler is on")
		err = a.edit(func(c *Config) { c.Opt = with(c.Opt, "dlss_int8", "off") })
	}
	return did, err
}

// ---- the buttons ----

func settingsExport(a *App, _ In) (any, error) {
	if err := a.needUI(); err != nil {
		return nil, err
	}
	now := time.Now()
	p, err := a.pack(false, "", now)
	if err != nil {
		return nil, err
	}
	to := a.ui.SaveFile("Save your settings", packName(now))
	if to == "" {
		return nil, nil
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	if err := atomicWrite(to, b); err != nil {
		return nil, err
	}
	a.tell(false, "Your settings are exported.", filepath.Base(to))
	return nil, nil
}

func settingsImport(a *App, _ In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	if err := a.needUI(); err != nil {
		return nil, err
	}
	f := a.ui.PickFile("Choose a file with settings", "*.json")
	if f == "" {
		return nil, nil
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, err
	}
	return a.importNow(b, false)
}

func (a *App) importNow(b []byte, whole bool) (any, error) {
	p, left, err := readPack(b)
	if err != nil {
		return nil, err
	}
	skip, err := a.takePack(p, whole, time.Now())
	if err != nil {
		return nil, err
	}
	hint := "Your settings from before are kept under Settings, Backups."
	if len(skip) > 0 {
		hint = "Not possible on this PC: " + strings.Join(skip, ", ") + ". " + hint
	}
	if left > 0 {
		hint = fmt.Sprintf("%d values that this Tequila does not know were left out. ", left) + hint
	}
	a.tell(false, "The settings are in place.", hint)
	return nil, nil
}

func settingsBackup(a *App, _ In) (any, error) {
	if _, err := a.backupAll("Made by hand", time.Now()); err != nil {
		return nil, err
	}
	a.tell(false, "Your settings are backed up.", "")
	return nil, nil
}

func settingsRestore(a *App, in In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	for _, l := range a.packs() {
		if l.Name == in.s("name") {
			b, err := os.ReadFile(filepath.Join(a.iniBackups(), l.Name))
			if err != nil {
				return nil, err
			}
			return a.importNow(b, true)
		}
	}
	return nil, errors.New("this backup is not there any more")
}
