package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type action func(a *App, in In) (any, error)

// actions are all buttons of the pages. Each does its real work here.
var actions map[string]action

func init() {
	actions = map[string]action{
		"state": func(a *App, _ In) (any, error) { return a.view(), nil },
		"schema": func(a *App, _ In) (any, error) {
			return map[string]any{"settings": schema.Settings, "options": options, "words": words[a.conf().Lang], "languages": languages}, nil
		},
		"load": func(a *App, _ In) (any, error) { return sampleLoad(a.hard()), nil },
		"log":  func(a *App, _ In) (any, error) { return a.logText(), nil },

		"browse":     browse,
		"path":       typed,
		"disconnect": func(a *App, in In) (any, error) { return nil, a.edit(func(c *Config) { forget(c, in.s("what")) }) },
		"test":       func(a *App, _ In) (any, error) { return nil, a.job("test", "Testing the connection", a.test) },

		"set":    func(a *App, in In) (any, error) { return nil, a.change(in.m("ini"), in.m("opt")) },
		"config": configure,

		"play":     func(a *App, in In) (any, error) { q, _ := in["quick"].(bool); return nil, a.start("", q) },
		"stop":     stopRun,
		"making":   func(a *App, in In) (any, error) { return nil, makingAct(a, in.s("do")) },
		"prepare":  func(a *App, _ In) (any, error) { return nil, a.job("shaders", "Preparing shaders", a.ready(a.prepare)) },
		"nvidia":   nvidiaNow,
		"clean":    cleanUp,
		"runtimes": getRuntimes,

		"engine-check":    func(a *App, _ In) (any, error) { return nil, a.lookOnline() },
		"engine-install":  engineInstall,
		"engine-zip":      engineZip,
		"engine-rollback": engineBack,
		"engine-repair":   engineRepair,

		"preset-apply":   presetApply,
		"preset-save":    presetSave,
		"preset-delete":  presetDelete,
		"preset-export":  presetExport,
		"preset-import":  presetImport,
		"preset-compare": presetCompare,
		"preset-undo":    presetUndo,
		"preset-reset":   presetReset,
		"ini-backups":    func(a *App, _ In) (any, error) { return iniList(a), nil },

		"settings-export":  settingsExport,
		"settings-import":  settingsImport,
		"settings-backup":  settingsBackup,
		"settings-restore": settingsRestore,
		"settings-packs":   func(a *App, _ In) (any, error) { return a.packs(), nil },
		"hotkeys":          func(a *App, _ In) (any, error) { return readHotkeys(a.keysText()), nil },
		"hotkey":           hotkeySet,
		"bench":            benchState,
		"bench-start":      benchStart,
		"bench-delete":     benchDelete,
		"engine-list":      engineList,
		"engine-bundle":    engineBundle,

		"mods":         func(a *App, _ In) (any, error) { return modsNow(a), nil },
		"mod-set":      modSet,
		"mod-remove":   modRemove,
		"mod-undo":     modUndo,
		"mod-accept":   modAccept,
		"mod-file":     modFile,
		"mod-yes":      modYes,
		"mod-no":       func(a *App, _ In) (any, error) { a.mu.Lock(); a.plan = nil; a.mu.Unlock(); return nil, nil },
		"mod-list":     modList,
		"mod-get":      modGet,
		"mod-updates":  modUpdates,
		"mod-backup":   modBackup,
		"mod-restore":  modRestore,
		"saves":        savesNow,
		"save-backup":  saveBackup,
		"save-restore": saveRestore,
		"save-story":   saveStory,
		"save-find":    saveFind,
		"save-import":  saveImport,

		"app-update": appUpdate,
		"app-file":   appFile,
		"app-list":   func(a *App, _ In) (any, error) { return a.appVersions(), nil },
		"notes":      func(a *App, _ In) (any, error) { return a.patchNotes(), nil },
		"report":     reportNow,
		"open":       openThing,
		"dev":        devAct,
	}
}

func (a *App) needUI() error {
	if a.ui == nil {
		return errors.New("this needs the window of Paradise")
	}
	return nil
}

// ready runs a job only when both places are connected.
func (a *App) ready(f func(func(string, int64, int64)) (string, error)) func(func(string, int64, int64)) (string, error) {
	return func(say func(string, int64, int64)) (string, error) {
		c := a.conf()
		if e := inspect(c.Engine); !e.OK {
			return "", errors.New("Tequila: " + e.Problem)
		}
		if g := checkGame(c.Game); !g.OK {
			return "", errors.New("the game: " + g.Problem)
		}
		return f(say)
	}
}

func browse(a *App, in In) (any, error) {
	if err := a.needUI(); err != nil {
		return nil, err
	}
	switch in.s("what") {
	case "engine":
		p := a.ui.PickFolder("Choose the folder with tequila.exe")
		if p == "" {
			return false, nil
		}
		return true, a.setEngine(p)
	case "game":
		p := a.ui.PickFile("Choose "+gameExe, gameExe)
		if p == "" {
			return false, nil
		}
		return true, a.setGame(p)
	}
	return nil, errors.New("choose what to connect")
}

func typed(a *App, in In) (any, error) {
	p := filepath.Clean(strings.Trim(strings.TrimSpace(in.s("path")), `"`))
	if in.s("what") == "engine" {
		return nil, a.setEngine(p)
	}
	return nil, a.setGame(p)
}

func forget(c *Config, what string) {
	if what == "engine" {
		c.Engine, c.Verified = "", ""
	} else {
		c.Game, c.Hash = "", ""
	}
}

func configure(a *App, in In) (any, error) {
	return nil, a.edit(func(c *Config) {
		for k, p := range map[string]*bool{"minimise": &c.Minimise, "boost": &c.Boost, "backup": &c.Backup, "updates": &c.Updates, "tests": &c.Tests, "dev": &c.Dev, "notify": &c.Notify,
			"glass": &c.Look.Glass, "motion": &c.Look.Motion, "dense": &c.Look.Dense} {
			if v, ok := in[k].(bool); ok {
				*p = v
			}
		}
		switch v := in.s("accent"); v {
		case "purple", "blue", "cyan":
			c.Look.Accent = v
		}
		if v, ok := in["language"].(string); ok && (v == "" || words[v] != nil || v == "en") {
			c.Lang = v
		}
		if v := in.s("seen"); v == appVersion {
			c.Seen = v
		}
	})
}

// ---- running ----

func stopRun(a *App, in In) (any, error) {
	a.mu.Lock()
	st := a.st
	a.mu.Unlock()
	if !st.Active || st.Kind != "play" && st.Kind != "shaders" {
		return nil, errors.New("nothing is running that can be stopped")
	}
	if st.Phase == "making" { // in order, so that what is done stays
		if !in.b("sure") {
			return nil, errors.New("Native is building its shaders. Let it finish")
		}
		if a.runner.act("quit") == nil {
			time.AfterFunc(20*time.Second, func() {
				a.mu.Lock()
				on := a.st.Active && a.st.Since.Equal(st.Since)
				a.mu.Unlock()
				if on {
					a.runner.stop()
				}
			})
			return nil, nil
		}
	}
	a.runner.stop()
	return nil, nil
}

func makingAct(a *App, do string) error {
	a.mu.Lock()
	m, kind := a.st.Making, a.st.Kind
	a.mu.Unlock()
	if do != "play" || m == nil || !m.CanPlay || kind != "play" {
		return errors.New("the game cannot start yet")
	}
	return a.runner.act("play")
}

func nvidiaNow(a *App, _ In) (any, error) {
	if a.hard().Vendor != "nvidia" {
		return nil, errors.New("this is only for NVIDIA cards")
	}
	if e := inspect(a.conf().Engine); !e.OK {
		return nil, errors.New(e.Problem)
	}
	return nil, a.job("profile", "Setting the NVIDIA profile", func(func(string, int64, int64)) (string, error) { return a.nvidia(a.launch(), true) })
}

// cleanUp frees space. Each part has its own button, because the shaders have to be made again after it.
func cleanUp(a *App, in In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	c := a.conf()
	if !inspect(c.Engine).OK {
		return nil, errors.New("connect Tequila first")
	}
	what := in.s("what")
	if what != "native" && what != "classic" {
		return nil, errors.New("choose what to delete")
	}
	if findGame(filepath.Join(c.Engine, "native", engineExe)) != nil {
		return nil, errors.New("the game is still running. Close it first")
	}
	return nil, a.job("clean", "Deleting shaders", func(func(string, int64, int64)) (string, error) {
		defer func() { sizeMemo.Lock(); sizeMemo.at = time.Time{}; sizeMemo.Unlock() }()
		var n int64
		var err error
		if what == "native" {
			n, err = cleanNative(c.Engine, a.cache())
		} else {
			n, err = cleanClassic(a.cache())
			a.edit(func(c *Config) { c.Prepared = "" })
		}
		if err != nil {
			return "", err
		}
		return gb(n) + " freed. The next start makes these shaders again.", nil
	})
}

// cleanClassic deletes the translated shaders and pipelines of Classic, and nothing else in the folder.
func cleanClassic(cache string) (n int64, err error) {
	es, _ := os.ReadDir(filepath.Join(cache, "pipelines"))
	del := []string{filepath.Join(cache, "shaders")}
	for _, e := range es {
		if !strings.EqualFold(e.Name(), "pc") { // that is Native's
			del = append(del, filepath.Join(cache, "pipelines", e.Name()))
		}
	}
	for _, d := range del {
		k := dirSize(d)
		if err := os.RemoveAll(d); err != nil {
			return n, errors.New("a file is in use. Close the game first")
		}
		n += k
	}
	return
}

func getRuntimes(a *App, in In) (any, error) {
	c := a.conf()
	if !inspect(c.Engine).OK {
		return nil, errors.New("connect Tequila first")
	}
	one := in.s("id")
	return nil, a.job("runtimes", "Checking the runtime files", func(say func(string, int64, int64)) (string, error) { return a.fillRuntimes(one, say) })
}

// fillRuntimes installs one package, or with no name all that this card can use.
func (a *App) fillRuntimes(one string, say func(string, int64, int64)) (string, error) {
	c := a.conf()
	want := map[string]bool{}
	for _, w := range wantRuntimes(a.hard()) {
		want[w] = one == ""
	}
	if one != "" {
		want[one] = true
	}
	n := 0
	for _, r := range listRuntimes(c.Engine, true) {
		if !want[r.ID] || r.State == "ok" {
			continue
		}
		if err := r.install(c.Engine, func(d, t int64) { say("Downloading "+r.Title, d, t) }); err != nil {
			return "", errors.New(r.Title + ": " + err.Error())
		}
		n++
	}
	if n == 0 {
		return "The runtime files are complete.", nil
	}
	a.edit(func(c *Config) { c.log(fmt.Sprintf("%d runtime packages installed", n)) })
	return fmt.Sprintf("%d packages installed and checked.", n), nil
}

// ---- versions of Tequila ----

// where asks for the folder of a new installation, or takes the one that is connected.
func (a *App) where(in In) (string, error) {
	c := a.conf()
	if !in.b("new") && look(c.Engine).OK {
		return c.Engine, nil
	}
	if in.b("setup") { // beside Paradise, without a question, when that is possible
		if p := a.ownTequila(); mayInstall(p, c.Game) == nil && canWrite(filepath.Dir(p)) {
			return p, nil
		}
	}
	if err := a.needUI(); err != nil {
		return "", err
	}
	p := a.ui.PickFolder("Choose where Tequila goes. It gets a folder of its own there.")
	if p == "" {
		return "", nil
	}
	if es, err := os.ReadDir(p); (err != nil || len(es) > 0) && !isFile(filepath.Join(p, engineExe)) {
		p = filepath.Join(p, "Tequila")
	}
	return p, mayInstall(p, c.Game)
}

// ownTequila is the folder beside Paradise.exe. Paradise-Full.zip has Tequila there already.
func (a *App) ownTequila() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(self), "Tequila")
}

func canWrite(dir string) bool {
	f, err := os.CreateTemp(dir, ".paradise-*")
	if err != nil {
		return false
	}
	f.Close()
	return os.Remove(f.Name()) == nil
}

// bundled is the Tequila that came with this Paradise, when it is newer than the one that is connected.
func (a *App) bundled() string {
	own, c := a.ownTequila(), a.conf()
	if own == "" || c.Engine == "" || strings.EqualFold(filepath.Clean(own), filepath.Clean(c.Engine)) {
		return ""
	}
	n, e := look1(own), inspect(c.Engine)
	if !e.OK || n != known.Build || !newer(known.Version, first(e.Version, "0.0.0")) {
		return ""
	}
	return known.Version
}

var ownMemo struct {
	sync.Mutex
	key, build string
}

// look1 reads the build of the Tequila beside Paradise once.
func look1(dir string) string {
	k := stampOf(filepath.Join(dir, engineExe))
	ownMemo.Lock()
	defer ownMemo.Unlock()
	if ownMemo.key != k {
		ownMemo.key, ownMemo.build = k, look(dir).Build
	}
	return ownMemo.build
}

// engineBundle updates the connected Tequila with the one beside Paradise, without a download. Every file is
// checked against its SHA-256 first.
func engineBundle(a *App, _ In) (any, error) {
	if a.bundled() == "" {
		return nil, errors.New("your Tequila is as new as the one beside Paradise")
	}
	dir, own := a.conf().Engine, a.ownTequila()
	return nil, a.job("engine", "Checking the SHA-256", func(say func(string, int64, int64)) (string, error) {
		f, err := os.CreateTemp("", "paradise-tequila-*.zip")
		if err != nil {
			return "", err
		}
		defer os.Remove(f.Name())
		err = zipFolder(f, own, known.Files, func(d, t int64) { say("Checking the files of Tequila", d, t) })
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return "", err
		}
		sha, err := fileSHA(f.Name())
		if err != nil {
			return "", err
		}
		return a.putEngine(f.Name(), sha, known.Version, dir, say)
	})
}

// zipFolder packs exactly these files, and only when each has its SHA-256.
func zipFolder(w io.Writer, dir string, files map[string]string, say Progress) error {
	z := zip.NewWriter(w)
	n := int64(0)
	for name, sha := range files {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || sumOf(b) != sha {
			return errors.New("the Tequila beside Paradise is not complete: " + name + ". Extract Paradise-Full.zip again")
		}
		o, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err == nil {
			_, err = o.Write(b)
		}
		if err != nil {
			return err
		}
		n++
		say(n, int64(len(files)))
	}
	return z.Close()
}

// connectOwn connects the Tequila that came with Paradise, when none was chosen yet. It looks nowhere else.
func (a *App) connectOwn(dir string) bool {
	return a.conf().Engine == "" && look(dir).OK && a.setEngine(dir) == nil
}

func (a *App) putEngine(zp, sha, version, dir string, say func(string, int64, int64)) (string, error) {
	c := a.conf()
	if findGame(filepath.Join(dir, "native", engineExe)) != nil {
		return "", errors.New("the game is still running. Close it first")
	}
	old := look(dir)
	if old.OK { // the settings as they were with the old version
		say("Backing up your settings", 0, 0)
		if _, err := a.backupAll("Before Tequila "+first(version, "update"), time.Now()); err != nil {
			return "", err
		}
	}
	e, err := installEngine(zp, sha, version, dir, c.Game, time.Now(), say)
	if err != nil {
		return "", err
	}
	a.edit(func(c *Config) {
		c.Engine, c.Verified = dir, ""
		if old.OK && old.Build != e.Build {
			c.log("Tequila updated from " + first(old.Version, old.Build) + " to " + first(e.Version, e.Build))
		} else {
			c.log("Tequila " + first(e.Version, e.Build) + " installed")
		}
	})
	did, err := a.migrate(time.Now())
	if err != nil {
		return "", errors.New("Tequila is installed, but your settings could not be fitted: " + err.Error())
	}
	if len(did) > 0 {
		a.edit(func(c *Config) { c.log("Settings: " + strings.Join(did, ", ")) })
	}
	v := a.engineStamp() + "|yes|"
	a.edit(func(c *Config) { c.Verified = v })
	s := "Tequila " + first(e.Version, e.Build) + " is installed and connected."
	if old.OK && old.Build != e.Build {
		s += " The next start makes changed shaders again. Your settings, mods and saves are as before."
	}
	if m := missing(dir, a.hard()); len(m) > 0 {
		s += " Now install the runtime files."
	}
	return s, nil
}

func engineInstall(a *App, in In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	dir, err := a.where(in)
	if err != nil || dir == "" {
		return nil, err
	}
	want := in.s("version")
	return nil, a.job("engine", "Looking for the version", func(say func(string, int64, int64)) (string, error) {
		if err := a.lookOnline(); err != nil {
			return "", err
		}
		a.mu.Lock()
		l := engineReleases(a.online.engine, a.online.dev)
		a.mu.Unlock()
		for _, r := range l {
			if r.Version != want && !(want == "" && !r.Test) || r.Dev && !a.conf().Dev || newer("1.0.0", r.Version) {
				continue
			}
			f, err := os.CreateTemp("", "paradise-tequila-*.zip")
			if err != nil {
				return "", err
			}
			f.Close()
			defer os.Remove(f.Name())
			if err := fetchChecked(r.URL, f.Name(), r.Sha, 256<<20, func(d, t int64) { say("Downloading Tequila "+r.Version, d, t) }); err != nil {
				return "", err
			}
			s, err := a.putEngine(f.Name(), r.Sha, r.Version, dir, say)
			if err == nil && in.b("setup") {
				if _, err = a.fillRuntimes("", say); err == nil {
					s = "Tequila " + r.Version + " is ready with all its files."
				}
			}
			return s, err
		}
		return "", errors.New("this version is not on Tequila's page")
	})
}

func engineZip(a *App, in In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	if err := a.needUI(); err != nil {
		return nil, err
	}
	zp := a.ui.PickFile("Choose "+zipName, "*.zip")
	if zp == "" {
		return nil, nil
	}
	dir, err := a.where(in)
	if err != nil || dir == "" {
		return nil, err
	}
	return nil, a.job("engine", "Checking the SHA-256", func(say func(string, int64, int64)) (string, error) {
		a.mu.Lock()
		l := engineReleases(a.online.engine, a.online.dev)
		a.mu.Unlock()
		r, err := zipCheck(zp, l)
		if err != nil && len(l) == 0 && a.lookOnline() == nil {
			a.mu.Lock()
			l = engineReleases(a.online.engine, a.online.dev)
			a.mu.Unlock()
			r, err = zipCheck(zp, l)
		}
		if err != nil {
			return "", err
		}
		return a.putEngine(zp, r.Sha, r.Version, dir, say)
	})
}

// EngineLine is one version in the version menu.
type EngineLine struct {
	EngineRelease
	Here  bool   `json:"here"`  // it is the one that is installed
	Local string `json:"local"` // the build that is still on this PC, for going back without a download
}

// engineList is the version menu: what can be downloaded, and what is still on this PC.
func engineList(a *App, _ In) (any, error) {
	c := a.conf()
	e := inspect(c.Engine)
	a.mu.Lock()
	l := engineReleases(a.online.engine, a.online.dev)
	a.mu.Unlock()
	back := map[string]string{}
	for _, r := range rollbacks(c.Engine) {
		if back[r.Version] == "" {
			back[r.Version] = r.Build
		}
	}
	out := []EngineLine{}
	add := func(r EngineRelease) {
		for _, k := range knownAll {
			if k.Version == r.Version {
				r.Build = k.Build
			}
		}
		r.Notes = ""
		out = append(out, EngineLine{r, e.OK && r.Version == e.Version, back[r.Version]})
		delete(back, r.Version)
	}
	for _, r := range l {
		if newer("1.0.0", r.Version) || r.Test && !r.Dev && !c.Tests || r.Dev && !c.Dev {
			continue
		}
		add(r)
	}
	for v, b := range back { // without internet these are all
		add(EngineRelease{Version: v, Build: b})
		out[len(out)-1].Local = b
	}
	if e.OK && !slices.ContainsFunc(out, func(x EngineLine) bool { return x.Here }) {
		add(EngineRelease{Version: e.Version, Build: e.Build, Date: e.Date})
	}
	sort.SliceStable(out, func(i, j int) bool { return newer(out[i].Version, out[j].Version) })
	return out, nil
}

func engineRepair(a *App, _ In) (any, error) {
	c := a.conf()
	v := ""
	if e := look(c.Engine); e.OK {
		v = e.Version
	}
	if v == "" {
		v = known.Version
	}
	return engineInstall(a, In{"version": v})
}

func engineBack(a *App, in In) (any, error) {
	c := a.conf()
	build := in.s("build")
	return nil, a.job("engine", "Going back to the older version", func(func(string, int64, int64)) (string, error) {
		if findGame(filepath.Join(c.Engine, "native", engineExe)) != nil {
			return "", errors.New("the game is still running. Close it first")
		}
		e, err := rollBack(c.Engine, build, time.Now())
		if err != nil {
			return "", err
		}
		a.edit(func(c *Config) { c.Verified = ""; c.log("Switched to Tequila " + first(e.Version, e.Build)) })
		return "Tequila " + first(e.Version, e.Build) + " is back.", nil
	})
}

// ---- presets ----

func presetApply(a *App, in In) (any, error) {
	id := in.s("id")
	p, skip, err := a.preset(id)
	if err != nil {
		return nil, err
	}
	c, h := a.conf(), a.hard()
	files := have(c.Engine)
	ini := Values{}
	now, err := loadIni(a.data())
	if err != nil {
		return nil, err
	}
	opt := Options{}
	next := c.Opt
	for k, v := range p.Opt {
		opt[k] = v
		next = with(next, k, v)
	}
	l := locks(h, files, next)
	l.lockSteps(h, files, next, p.Ini)
	if p.Own { // everything a saved preset does not name goes to its default
		for k := range now {
			if s := settingOf[k]; s != nil && !s.Free && !notShared[k] {
				ini[k] = usual
			}
		}
	}
	for k, v := range p.Ini {
		if w := l.why(k, v); w != "" {
			skip = append(skip, settingOf[k].Label)
			v = usual
		}
		ini[k] = v
	}
	for k, v := range opt {
		if l.why("+"+k, v) != "" && v != optionOf[k].Default {
			skip = append(skip, optionOf[k].Label)
			delete(opt, k)
		}
	}
	if u := upscalerFor(h, files); !p.Own && u != "" && (now["upscaler"] == "" || l.why("upscaler", now["upscaler"]) != "") {
		ini["upscaler"] = u
	}
	if c.Engine == "" {
		return nil, errors.New("connect Tequila first")
	}
	if err := saveIni(a.data(), a.iniBackups(), ini, time.Now()); err != nil {
		return nil, err
	}
	err = a.edit(func(c *Config) {
		c.Preset = id
		for k, v := range opt {
			c.Opt = with(c.Opt, k, v)
		}
	})
	sort.Strings(skip)
	s := p.Name + " is applied."
	hint := ""
	if len(skip) > 0 {
		hint = "Not possible on this PC: " + strings.Join(skip, ", ") + "."
	}
	if err == nil {
		a.tell(false, s, hint)
	}
	return map[string]any{"skipped": skip}, err
}

func (a *App) addPreset(p Preset) error {
	return a.edit(func(c *Config) {
		p.ID, p.Own = "my"+modID(p.Name)[:8], true
		l := []Preset{}
		for _, o := range c.Custom {
			if o.ID != p.ID {
				l = append(l, o)
			}
		}
		c.Custom = append(l, p)
	})
}

func presetSave(a *App, in In) (any, error) {
	n := clean(in.s("name"), 40)
	if n == "" {
		return nil, errors.New("give the preset a name")
	}
	p, _, err := a.preset("now")
	if err != nil {
		return nil, err
	}
	p.Name, p.About = n, "Saved "+time.Now().Format("2006-01-02")
	for k := range notShared {
		delete(p.Ini, k)
	}
	opt := Options{}
	for k, v := range p.Opt {
		if !notShared[k] {
			opt[k] = v
		}
	}
	p.Opt = opt
	if err := a.addPreset(p); err != nil {
		return nil, err
	}
	a.tell(false, n+" is saved.", "")
	return nil, a.edit(func(c *Config) { c.Preset = "my" + modID(n)[:8] })
}

func presetDelete(a *App, in In) (any, error) {
	return nil, a.edit(func(c *Config) {
		l := []Preset{}
		for _, o := range c.Custom {
			if o.ID != in.s("id") {
				l = append(l, o)
			}
		}
		c.Custom = l
	})
}

func presetExport(a *App, in In) (any, error) {
	p, _, err := a.preset(in.s("id"))
	if err == nil {
		err = a.needUI()
	}
	if err != nil {
		return nil, err
	}
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, p.Name)
	to := a.ui.SaveFile("Save the preset", name+".paradise.json")
	if to == "" {
		return nil, nil
	}
	if err := atomicWrite(to, exportPreset(p)); err != nil {
		return nil, err
	}
	a.tell(false, p.Name+" is exported.", "")
	return nil, nil
}

func presetImport(a *App, _ In) (any, error) {
	if err := a.needUI(); err != nil {
		return nil, err
	}
	f := a.ui.PickFile("Choose a preset", "*.json")
	if f == "" {
		return nil, nil
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, err
	}
	p, left, err := importPreset(b)
	if err != nil {
		return nil, err
	}
	p.About = "Imported " + time.Now().Format("2006-01-02")
	if err := a.addPreset(p); err != nil {
		return nil, err
	}
	hint := "Press Apply to use it."
	if left > 0 {
		hint = fmt.Sprintf("%d values that this Tequila does not know were left out. ", left) + hint
	}
	a.tell(false, p.Name+" is imported.", hint)
	return nil, nil
}

func presetCompare(a *App, in In) (any, error) {
	x, _, err := a.preset(in.s("a"))
	if err != nil {
		return nil, err
	}
	y, _, err := a.preset(in.s("b"))
	if err != nil {
		return nil, err
	}
	if !x.Own && x.ID != "now" || !y.Own && y.ID != "now" { // Paradise's presets change only their own settings
		only := x
		if x.ID == "now" || x.Own {
			only = y
		}
		for _, p := range []*Preset{&x, &y} {
			ini := Values{}
			for k := range only.Ini {
				ini[k] = p.Ini[k]
			}
			p.Ini = ini
			if len(only.Opt) == 0 {
				p.Opt = nil
			} else {
				o := Options{}
				for k := range only.Opt {
					o[k] = p.Opt.get(k)
				}
				p.Opt = o
			}
		}
	}
	d := compare(x, y)
	if d == nil {
		d = []Diff{}
	}
	return map[string]any{"a": x.Name, "b": y.Name, "rows": d}, nil
}

type IniCopy struct {
	Name string `json:"name"`
	When string `json:"when"`
}

func iniList(a *App) []IniCopy {
	out := []IniCopy{}
	for _, p := range iniCopies(a.iniBackups()) {
		if st, err := os.Stat(p); err == nil {
			out = append(out, IniCopy{filepath.Base(p), ago(st.ModTime())})
		}
	}
	return out
}

func presetUndo(a *App, in In) (any, error) {
	l := iniCopies(a.iniBackups())
	if len(l) == 0 {
		return nil, errors.New("there are no earlier settings yet")
	}
	n := in.s("name")
	if n == "" {
		n = filepath.Base(l[0])
	}
	if err := a.idle(); err != nil {
		return nil, err
	}
	if err := restoreIni(a.data(), a.iniBackups(), n, time.Now()); err != nil {
		return nil, err
	}
	a.tell(false, "Your earlier settings are back.", "")
	return nil, nil
}

func presetReset(a *App, _ In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	now, err := loadIni(a.data())
	if err != nil {
		return nil, err
	}
	v := Values{}
	for k := range now {
		v[k] = usual
	}
	if err := saveIni(a.data(), a.iniBackups(), v, time.Now()); err != nil {
		return nil, err
	}
	err = a.edit(func(c *Config) {
		o := Options{}
		for _, k := range []string{"engine", "display"} { // no picture setting
			if v, ok := c.Opt[k]; ok {
				o[k] = v
			}
		}
		c.Opt, c.Preset = o, ""
	})
	if err == nil {
		a.tell(false, "All settings are back to Tequila's defaults.", "Restore previous brings the old ones back.")
	}
	return nil, err
}

// ---- mods ----

type ModsView struct {
	Mods    []Mod       `json:"mods"`
	Backups []ModBackup `json:"backups"`
	News    []string    `json:"news"`
	Plan    *ModPlan    `json:"plan"`
	Undo    string      `json:"undo"` // what the last step was
	Dir     string      `json:"dir"`
	Blocked string      `json:"blocked"`
}

func modsNow(a *App) ModsView {
	c := a.conf()
	v := ModsView{Mods: []Mod{}, Backups: a.box().backups(), News: []string{}}
	if !inspect(c.Engine).OK {
		v.Blocked = "Connect Tequila first."
		return v
	}
	v.Mods, v.Dir = a.box().list(), a.box().mods()
	if s := a.box().steps(); len(s) > 0 {
		v.Undo = s[0].What
	}
	if err := a.box().mayChange(c.Game); err != nil {
		v.Blocked = sentence(err)
	}
	v.News = modNews(tailOf(filepath.Join(a.logs(), "paradise.log"), 1<<20) + "\n" + tailOf(filepath.Join(a.logs(), "tequila-native.log"), 1<<20))
	a.mu.Lock()
	v.Plan = a.plan
	a.mu.Unlock()
	return v
}

// modsFree checks that mods may be changed now.
func (a *App) modsFree() error {
	if err := a.idle(); err != nil {
		return err
	}
	return a.box().mayChange(a.conf().Game)
}

func modSet(a *App, in In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	m, err := a.box().find(in.s("id"))
	if err != nil {
		return nil, err
	}
	defer a.changed()
	return nil, a.box().set(m, in.b("on"), time.Now())
}

func modRemove(a *App, in In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	m, err := a.box().find(in.s("id"))
	if err != nil {
		return nil, err
	}
	if err := a.box().remove(m, time.Now()); err != nil {
		return nil, err
	}
	a.tell(false, m.Name+" is removed.", "Its files are in mods\\removed.")
	return nil, nil
}

func modUndo(a *App, _ In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	what, err := a.box().undo(time.Now())
	if err != nil {
		return nil, err
	}
	a.tell(false, "Taken back.", what)
	return nil, nil
}

func modAccept(a *App, in In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	m, err := a.box().find(in.s("id"))
	if err != nil {
		return nil, err
	}
	if err := a.box().accept(m, time.Now()); err != nil {
		return nil, err
	}
	a.tell(false, "The changes are accepted.", m.Name)
	return nil, nil
}

func (a *App) offer(p ModPlan) {
	a.box().lookFor(&p)
	a.mu.Lock()
	a.plan = &p
	a.mu.Unlock()
	a.changed()
}

func modFile(a *App, in In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	if err := a.needUI(); err != nil {
		return nil, err
	}
	f := a.ui.PickFile("Choose a mod", "*.zip;*.dll;*.asi;*.luau")
	if f == "" {
		return nil, nil
	}
	st, err := os.Stat(f)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxMod {
		return nil, errors.New("this file is too large to be a mod")
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, err
	}
	p, err := planMod(filepath.Base(f), b)
	if err != nil {
		return nil, err
	}
	a.offer(p)
	return nil, nil
}

func modYes(a *App, _ In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	p := a.plan
	a.plan = nil
	a.mu.Unlock()
	if p == nil {
		return nil, errors.New("no mod is waiting")
	}
	notes, err := a.box().add(*p, time.Now())
	if err != nil {
		return nil, err
	}
	a.edit(func(c *Config) { c.log("Mod installed: " + strings.TrimSpace(p.Name+" "+p.Tag)) })
	a.tell(false, p.Name+" is installed.", strings.TrimSpace("It loads at the next start of the game. "+strings.Join(notes, " ")))
	return nil, nil
}

func modList(a *App, in In) (any, error) {
	a.mu.Lock()
	l := a.webMods
	a.mu.Unlock()
	if l == nil || in.b("again") {
		b, err := fetchBytes(modListURL, 16<<20)
		if err != nil {
			return nil, errors.New("the mod list: " + err.Error())
		}
		if l, err = parseMods(b); err != nil {
			return nil, err
		}
		a.mu.Lock()
		a.webMods = l
		a.mu.Unlock()
	}
	return l, nil
}

func modGet(a *App, in In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	var m WebMod
	for _, x := range a.webMods {
		if x.ID == in.s("id") {
			m = x
		}
	}
	a.mu.Unlock()
	if m.ID == "" {
		return nil, errors.New("this mod is not on the list any more")
	}
	if m.Host != "github.com" {
		return nil, errors.New("this mod is not on GitHub, so Paradise cannot check it. Open its page, download it, then press Add file")
	}
	return nil, a.job("mod", "Looking for "+m.Name, func(say func(string, int64, int64)) (string, error) {
		r, err := latest(m.Repo)
		if err != nil {
			return "", err
		}
		p, err := planWeb(m.Name, m.Repo, r, func(d, t int64) { say("Downloading "+m.Name, d, t) })
		if err != nil {
			return "", err
		}
		a.offer(p)
		return "", nil
	})
}

func modUpdates(a *App, _ In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	return nil, a.job("mod", "Checking your mods", func(say func(string, int64, int64)) (string, error) {
		done, bad, same := []string{}, []string{}, 0
		for _, m := range a.box().list() {
			if m.Repo == "" || !m.Known {
				continue
			}
			say("Checking "+m.Name, 0, 0)
			r, err := latest(m.Repo)
			if err == nil && r.Tag == m.Tag {
				same++
				continue
			}
			var p ModPlan
			if err == nil {
				p, err = planWeb(m.Name, m.Repo, r, func(d, t int64) { say("Updating "+m.Name, d, t) })
			}
			if err == nil && len(p.Loader) > 0 && !m.On {
				err = errors.New("it is off")
			}
			if err == nil {
				err = a.box().install(p, time.Now())
			}
			if err != nil {
				bad = append(bad, m.Name+" ("+err.Error()+")")
			} else {
				done = append(done, m.Name+" "+r.Tag)
			}
		}
		if len(done) > 0 {
			a.edit(func(c *Config) { c.log("Mods updated: " + strings.Join(done, ", ")) })
		}
		switch {
		case len(bad) > 0:
			return "", fmt.Errorf("%d mods updated. These keep their old version: %s", len(done), strings.Join(bad, ", "))
		case len(done) > 0:
			return "Updated: " + strings.Join(done, ", ") + ".", nil
		case same > 0:
			return "Your mods are up to date.", nil
		}
		return "None of your mods came from the list, so there is nothing to compare.", nil
	})
}

func modBackup(a *App, _ In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	return nil, a.job("mod", "Backing up your mods", func(func(string, int64, int64)) (string, error) {
		_, err := a.box().backup(time.Now())
		return "Your mods are backed up.", err
	})
}

func modRestore(a *App, in In) (any, error) {
	if err := a.modsFree(); err != nil {
		return nil, err
	}
	return nil, a.job("mod", "Restoring your mods", func(func(string, int64, int64)) (string, error) {
		return "Your mods are back. The ones from before are in mods\\removed.", a.box().restore(in.s("name"), time.Now())
	})
}

// ---- saves ----

func savesNow(a *App, _ In) (any, error) {
	type line struct {
		Name string `json:"name"`
		When string `json:"when"`
		Size int64  `json:"size"`
	}
	out := struct {
		Now     string   `json:"now"`
		Backups []line   `json:"backups"`
		Stories []string `json:"stories"`
	}{Backups: []line{}, Stories: []string{}}
	if s, ok := readSource("", a.saves()); ok {
		out.Now = s.line()
	}
	for _, b := range listBackups(a.saveBackups()) {
		out.Backups = append(out.Backups, line{filepath.Base(b.Path), ago(b.When), b.Size})
	}
	for _, s := range loadStories() {
		out.Stories = append(out.Stories, s.Title())
	}
	return out, nil
}

func saveBackup(a *App, _ In) (any, error) {
	if !isDir(a.saves()) {
		return nil, errNoSaves
	}
	made, err := makeBackup(a.saves(), a.saveBackups(), time.Now())
	if err != nil {
		return nil, err
	}
	if made {
		a.tell(false, "Your saves are backed up.", "")
	} else {
		a.tell(false, "The newest backup is already the same.", "")
	}
	return nil, nil
}

func (a *App) putSaves(b Backup) error {
	if err := a.idle(); err != nil {
		return err
	}
	if files, _ := saveTree(a.saves()); len(files) > 0 {
		if _, err := makeBackup(a.saves(), a.saveBackups(), time.Now()); err != nil {
			return err
		}
	}
	os.MkdirAll(filepath.Dir(a.saves()), 0o755)
	return restoreBackup(b, a.saves(), time.Now())
}

func saveRestore(a *App, in In) (any, error) {
	for _, b := range listBackups(a.saveBackups()) {
		if filepath.Base(b.Path) == in.s("name") {
			if err := a.putSaves(b); err != nil {
				return nil, err
			}
			a.tell(false, "The backup is restored.", "Your saves from before are kept too.")
			return nil, nil
		}
	}
	return nil, errors.New("this backup is not there any more")
}

func saveStory(a *App, in In) (any, error) {
	for _, s := range loadStories() {
		if s.Title() == in.s("title") {
			return nil, a.job("saves", "Getting "+s.Title(), func(say func(string, int64, int64)) (string, error) {
				p, err := s.get(filepath.Join(a.dir, "Story saves"))
				if err != nil {
					return "", err
				}
				a.mu.Lock()
				a.st.Active = false // putSaves asks whether something runs
				a.mu.Unlock()
				return s.Title() + " is in place. Your own saves are backed up.", a.putSaves(Backup{Path: p})
			})
		}
	}
	return nil, errors.New("this save is not on the list")
}

func saveFind(a *App, _ In) (any, error) {
	type line struct {
		Dir  string `json:"dir"`
		Name string `json:"name"`
		Text string `json:"text"`
	}
	out := []line{}
	for _, s := range findSources([]string{a.local, filepath.Join(filepath.Dir(a.local), "Roaming")}, a.saves()) {
		out = append(out, line{s.Dir, s.Name, s.line()})
	}
	return out, nil
}

func saveImport(a *App, in In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	d := in.s("dir")
	if d == "" {
		if err := a.needUI(); err != nil {
			return nil, err
		}
		if d = a.ui.PickFolder("Choose the folder with the saves"); d == "" {
			return nil, nil
		}
	}
	s, ok := pickedSaves(d)
	if !ok {
		return nil, errors.New("there are no saves in this folder")
	}
	if err := transfer(s.Dir, a.saves(), a.saveBackups(), time.Now()); err != nil {
		return nil, err
	}
	a.tell(false, "The saves are in place.", "Your saves from before are backed up.")
	return nil, nil
}

// ---- Paradise itself ----

func (a *App) store() string { return filepath.Join(a.dir, "launcher") }

func (a *App) appVersions() []Release {
	a.mu.Lock()
	on := appReleases(appRepo, a.online.app)
	a.mu.Unlock()
	out := olderApps(appVersion, storedApps(a.store()), on)
	if out == nil {
		out = []Release{}
	}
	return out
}

func (a *App) become(exe []byte, v string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := keepSelf(self, a.store()); err != nil {
		return err
	}
	if err := swapApp(self, exe); err != nil {
		return err
	}
	a.edit(func(c *Config) { c.log("Paradise " + appVersion + " changed to " + v) })
	if a.ui != nil {
		time.AfterFunc(300*time.Millisecond, func() { a.ui.Restart("--updated") })
	}
	return nil
}

func appUpdate(a *App, in In) (any, error) {
	want := in.s("version")
	return nil, a.job("app", "Looking for the version", func(say func(string, int64, int64)) (string, error) {
		err := a.lookOnline()
		a.mu.Lock()
		on := appReleases(appRepo, a.online.app)
		a.mu.Unlock()
		var r Release
		if want == "" {
			r = newestApp(appVersion, nil, on)
		}
		for _, x := range append(storedApps(a.store()), on...) {
			if want != "" && x.Version == want && r.Version == "" {
				r = x
			}
		}
		if r.Version == "" {
			if err != nil {
				return "", err
			}
			if want == "" {
				return "You have the newest Paradise.", nil
			}
			return "", errors.New("this version is not there any more")
		}
		b, err := r.get(func(d, t int64) { say("Downloading Paradise "+r.Version, d, t) })
		if err != nil {
			return "", err
		}
		return "Paradise " + r.Version + " is installed. It starts again now.", a.become(b, r.Version)
	})
}

func appFile(a *App, _ In) (any, error) {
	if err := a.idle(); err != nil {
		return nil, err
	}
	if err := a.needUI(); err != nil {
		return nil, err
	}
	f := a.ui.PickFile("Choose Paradise.exe or Paradise.zip", "*.exe;*.zip")
	if f == "" {
		return nil, nil
	}
	b, v, err := readApp(f)
	if err != nil {
		return nil, err
	}
	if v == appVersion {
		return nil, errors.New("this is the version you have")
	}
	return nil, a.become(b, v)
}

// ---- the rest ----

func (a *App) logText() map[string]any {
	a.mu.Lock()
	l := strings.Join(a.lines[max(0, len(a.lines)-400):], "\n")
	a.mu.Unlock()
	if l == "" {
		l = tailOf(filepath.Join(a.logs(), "paradise.log"), 40<<10)
	}
	return map[string]any{"text": l, "missing": tailOf(filepath.Join(a.conf().Engine, "native", "render.pack.missing.txt"), 16<<10)}
}

func reportNow(a *App, _ In) (any, error) {
	since := time.Now().Add(-time.Hour)
	p, err := a.report(whyAsked, "", "", 0, since)
	if err != nil {
		return nil, err
	}
	if a.ui != nil {
		a.ui.Reveal(p)
	}
	a.tell(false, "The report is saved. Send the marked zip.", "Your name, PC name, IP addresses and passwords are taken out.")
	return nil, nil
}

// openThing opens a folder or a page that Paradise names itself. A page cannot give a path or an address.
func openThing(a *App, in In) (any, error) {
	if err := a.needUI(); err != nil {
		return nil, err
	}
	c := a.conf()
	at := map[string]string{"engine": c.Engine, "mods": a.box().mods(), "removed": filepath.Join(a.box().mods(), "removed"), "saves": filepath.Dir(a.saves()), "savebackups": a.saveBackups(),
		"logs": a.logs(), "reports": filepath.Join(a.dir, "Crash reports"), "paradise": a.dir, "cache": a.cache(), "bench": a.benchDir(), "scripts": filepath.Join(a.devDir(), "resources")}
	if g := filepath.Dir(c.Game); c.Game != "" {
		at["game"] = g
	}
	urls := map[string]string{"tequila-page": "https://github.com/" + repoName + "/releases", "paradise-page": "https://github.com/" + appRepo + "/releases", "mods-site": "https://gta6-mods.fr/en/",
		"sixm-site": "https://getsixm.com/", "dev": "http://" + devAddr + "/"}
	w := in.s("what")
	if w == "keys" {
		if c.Game == "" {
			return nil, errors.New("connect the game first")
		}
		a.ui.Open(ensureBindings(c.Game, a.data()))
		return nil, nil
	}
	if w == "mod-page" {
		a.mu.Lock()
		defer a.mu.Unlock()
		for _, m := range a.webMods {
			if m.ID == in.s("id") {
				a.ui.Open("https://" + m.Host + "/" + m.Repo)
				return nil, nil
			}
		}
		return nil, errors.New("this mod has no page")
	}
	if u := urls[w]; u != "" {
		a.ui.Open(u)
		return nil, nil
	}
	p := at[w]
	if p == "" || p == "." {
		return nil, errors.New("connect Tequila and the game first")
	}
	os.MkdirAll(p, 0o755)
	a.ui.Open(p)
	return nil, nil
}

func (a *App) devDir() string { return filepath.Join(a.dir, "SixM test server") }

// devAct is the tester for the pages of SixM scripts.
func devAct(a *App, in In) (any, error) {
	d := a.devDir()
	switch in.s("do") {
	case "start":
		if err := makeProject(d); err != nil {
			return nil, err
		}
		s, err := startDev(filepath.Join(d, "resources"), devAddr)
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		old := a.dev
		a.dev = s
		a.mu.Unlock()
		if old != nil {
			old.stop()
		}
	case "stop":
		a.mu.Lock()
		s := a.dev
		a.dev = nil
		a.mu.Unlock()
		if s != nil {
			s.stop()
		}
	case "new":
		if err := makeProject(d); err != nil {
			return nil, err
		}
		n, err := newScript(d)
		if err != nil {
			return nil, err
		}
		a.tell(false, "Script "+filepath.Base(n)+" is made.", "")
	case "check":
		n, bad := checkScripts(filepath.Join(d, "resources"), filepath.Join(d, "server.cfg"))
		if len(bad) > 0 {
			return nil, errors.New(strings.Join(bad[:min(len(bad), 4)], ". "))
		}
		a.tell(false, fmt.Sprintf("%d scripts checked, no mistakes found.", n), "")
	}
	a.changed()
	return nil, nil
}
