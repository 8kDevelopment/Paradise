package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The window shows a page that Paradise serves to itself. Only this PC can reach it, and only with the secret
// in its address, so no website and no other user can press a button here.

//go:embed ui
var uiFiles embed.FS

// Server is that page.
type Server struct {
	a      *App
	secret string
	host   string
	l      net.Listener
}

func serve(a *App) (*Server, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	b := make([]byte, 24)
	rand.Read(b)
	s := &Server{a: a, secret: hex.EncodeToString(b), host: l.Addr().String(), l: l}
	go (&http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}).Serve(l)
	return s, nil
}

func (s *Server) url() string { return "http://" + s.host + "/" + s.secret + "/" }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	p, ok := strings.CutPrefix(r.URL.Path, "/"+s.secret+"/")
	if !ok || r.Host != s.host || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+s.host {
		http.Error(w, "not here", http.StatusNotFound)
		return
	}
	switch {
	case p == "events":
		s.events(w, r)
	case strings.HasPrefix(p, "api/"):
		s.api(w, r, p[4:])
	default:
		if p == "" {
			p = "index.html"
		}
		f, _ := fs.Sub(uiFiles, "ui")
		b, err := fs.ReadFile(f, path.Clean(p))
		if err != nil {
			http.Error(w, "not here", http.StatusNotFound)
			return
		}
		h.Set("Content-Type", map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png"}[path.Ext(p)])
		w.Write(b)
	}
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	c := make(chan struct{}, 1)
	s.a.mu.Lock()
	s.a.subs[c] = true
	s.a.mu.Unlock()
	defer func() {
		s.a.mu.Lock()
		delete(s.a.subs, c)
		s.a.mu.Unlock()
	}()
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		fmt.Fprint(w, "data: 1\n\n")
		f.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-c:
			time.Sleep(60 * time.Millisecond) // several changes at once are one message
		case <-beat.C:
		}
	}
}

func (s *Server) api(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method != "POST" {
		http.Error(w, "post", http.StatusMethodNotAllowed)
		return
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return
	}
	var out any
	if f := actions[name]; f == nil {
		err = errors.New("Paradise has no action " + name)
	} else {
		in := In{}
		if len(b) > 0 {
			err = json.Unmarshal(b, &in)
		}
		if err == nil {
			out, err = f(s.a, in)
		}
	}
	x := map[string]any{"ok": err == nil, "data": out}
	if err != nil {
		x["error"] = sentence(err)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(x)
}

// In are the words a page sends with an action.
type In map[string]any

func (i In) s(k string) string { v, _ := i[k].(string); return v }
func (i In) b(k string) bool   { v, _ := i[k].(bool); return v }
func (i In) m(k string) map[string]string {
	out := map[string]string{}
	if m, ok := i[k].(map[string]any); ok {
		for a, b := range m {
			if t, ok := b.(string); ok {
				out[a] = t
			}
		}
	}
	return out
}

// View is everything the pages show.
type View struct {
	Version   string            `json:"version"`
	Config    Config            `json:"config"`
	Hardware  Hardware          `json:"hardware"`
	Engine    Engine            `json:"engine"`
	Game      Game              `json:"game"`
	Fit       string            `json:"fit"`
	Verified  string            `json:"verified"`
	Changed   []string          `json:"changed"`
	Status    Status            `json:"status"`
	Notice    Notice            `json:"notice"`
	Ini       Values            `json:"ini"`
	Locks     Locks             `json:"locks"`
	Features  []Feature         `json:"features"`
	Runtimes  []Runtime         `json:"runtimes"`
	Wanted    []string          `json:"wanted"`
	Checks    []Check           `json:"checks"`
	Native    NativeState       `json:"native"`
	Cache     int64             `json:"cache"`
	Presets   []PresetLine      `json:"presets"`
	Active    string            `json:"active"` // the preset that fits the settings of now
	Undo      int               `json:"undo"`
	Rollbacks []Rollback        `json:"rollbacks"`
	Update    *EngineRelease    `json:"update"`
	AppUpdate *Release          `json:"appUpdate"`
	Checked   string            `json:"checked"`
	NetError  string            `json:"netError"`
	Folders   map[string]string `json:"folders"`
	Dev       bool              `json:"dev"`
	Left      int               `json:"left"`   // Classic shaders still to be built, -1 when that is not known yet
	Bundle    string            `json:"bundle"` // a newer Tequila that came with this Paradise
	Out       string            `json:"out"`    // the size the game starts at
}

type PresetLine struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about"`
	Own   bool   `json:"own"`
	Skip  string `json:"skip"` // what this PC leaves out
}

func (a *App) preset(id string) (Preset, []string, error) {
	c := a.conf()
	for _, p := range c.Custom {
		if p.ID == id {
			return p, nil, nil
		}
	}
	if id == "now" {
		ini, err := loadIni(a.data())
		return Preset{ID: "now", Name: "Your settings now", Ini: ini, Opt: c.Opt}, nil, err
	}
	return buildPreset(id, a.hard(), have(c.Engine), c.Opt)
}

func (a *App) view() View {
	c, h := a.conf(), a.hard()
	e, g := inspect(c.Engine), checkGame(c.Game)
	files := have(c.Engine)
	ini, err := loadIni(a.data())
	if err != nil {
		ini = Values{}
	}
	l := locks(h, files, c.Opt)
	l.lockSteps(h, files, c.Opt, ini)
	v := View{Version: appVersion, Config: c, Hardware: h, Engine: e, Game: g, Fit: a.nativeFit(), Ini: ini, Locks: l, Wanted: wantRuntimes(h), Checks: a.checks(), Runtimes: listRuntimes(c.Engine, false),
		Undo: len(iniCopies(a.iniBackups())), Folders: map[string]string{"data": a.data(), "cache": a.cache(), "paradise": a.dir, "saves": a.saves()}}
	v.Verified, v.Changed = a.verified()
	if a.unbuilt() {
		v.Left = a.conf().Left
	}
	v.Out, v.Bundle = a.launch().outSize(), a.bundled()
	v.Features = features(h, files, e, g, v.Fit, c.Opt)
	if e.OK {
		v.Native, v.Cache = nativeState(c.Engine, a.cache(), c.Pack), a.cacheSize()
		v.Rollbacks = rollbacks(c.Engine)
	}
	for _, n := range presetNames {
		p, skip, _ := buildPreset(n[0], h, files, c.Opt)
		x := PresetLine{ID: n[0], Name: n[1], About: n[2]}
		if len(skip) > 0 {
			x.Skip = strings.Join(skip, ", ")
		}
		v.Presets = append(v.Presets, x)
		if v.Active == "" && p.matches(ini, c.Opt) {
			v.Active = n[0]
		}
	}
	for _, p := range c.Custom {
		v.Presets = append(v.Presets, PresetLine{ID: p.ID, Name: p.Name, About: p.About, Own: true})
		if c.Preset == p.ID && p.matches(ini, c.Opt) {
			v.Active = p.ID
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	v.Status, v.Notice, v.Dev = a.st, a.note, a.dev != nil
	if !a.online.at.IsZero() {
		v.Checked = ago(a.online.at)
	}
	v.NetError = a.online.err
	for _, r := range engineReleases(a.online.engine, a.online.dev) {
		if v.Bundle == "" && e.OK && (!r.Test || r.Dev && a.cfg.Dev || a.cfg.Tests && !r.Dev) && newer(r.Version, first(e.Version, "0.0.0")) {
			v.Update = &r
			break
		}
	}
	for _, r := range appReleases(appRepo, a.online.app) {
		if newer(r.Version, appVersion) {
			v.AppUpdate = &r
		}
		break
	}
	return v
}

const appRepo = "8kDevelopment/Paradise"

// lookOnline reads the lists of versions of Tequila and Paradise.
func (a *App) lookOnline() error {
	e, err := releasesOf(repoName)
	p, err2 := releasesOf(appRepo)
	var dev []release
	if a.conf().Dev {
		dev, _ = releasesOf(devRepo) // when it does not answer, the finished versions still count
	}
	a.mu.Lock()
	if err == nil {
		a.online.engine = e
	}
	if err2 == nil {
		a.online.app = p
	}
	a.online.dev = dev
	a.online.err = ""
	if x := errors.Join(err, err2); x != nil {
		if err == nil {
			err = err2
		}
		a.online.err = sentence(err)
	} else {
		a.online.at = time.Now()
	}
	a.mu.Unlock()
	a.changed()
	return err
}

func (a *App) idle() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st.Active {
		return errBusy(a.st.Kind)
	}
	return nil
}

// change writes settings and options after a look at whether this PC and Tequila take them.
func (a *App) change(ini Values, opt Options) error {
	c, h := a.conf(), a.hard()
	files := have(c.Engine)
	now, err := loadIni(a.data())
	if err != nil {
		return err
	}
	next := c.Opt
	for k, v := range opt {
		o := optionOf[k]
		if o == nil || !o.valid(v) {
			return errors.New("Tequila does not take this value")
		}
		next = with(next, k, v)
	}
	l := locks(h, files, next)
	mix := Values{}
	for k, v := range now {
		mix[k] = v
	}
	for k, v := range ini {
		mix[k] = v
	}
	l.lockSteps(h, files, next, mix)
	for k, v := range opt {
		if w := l.why("+"+k, v); w != "" && v != optionOf[k].Default {
			return errors.New(optionOf[k].Label + ": " + w)
		}
	}
	for k, v := range ini {
		if w := l.why(k, v); w != "" {
			return errors.New(settingOf[k].Label + ": " + w)
		}
	}
	// a step the new generator cannot make goes down to what it can
	if ini["frame_generator"] != "" && ini["frame_generation"] == "" {
		for v := now["frame_generation"]; v != "" && v != "off" && l.why("frame_generation", v) != ""; {
			v = map[string]string{"4x": "3x", "3x": "2x", "2x": "off"}[v]
			ini["frame_generation"] = v
		}
	}
	if len(ini) > 0 {
		if c.Engine == "" {
			return errors.New("connect Tequila first")
		}
		if err := saveIni(a.data(), a.iniBackups(), ini, time.Now()); err != nil {
			return err
		}
	}
	return a.edit(func(c *Config) {
		for k, v := range opt {
			c.Opt = with(c.Opt, k, v)
		}
	})
}

// Release notes for the Patch Notes page.
type Note struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	Text    string `json:"text"`
	Now     bool   `json:"now"`
	Test    bool   `json:"test"`
	Here    bool   `json:"here"`
}

//go:embed CHANGELOG.txt
var ownLog string

func (a *App) patchNotes() map[string]any {
	c := a.conf()
	e := inspect(c.Engine)
	a.mu.Lock()
	rel, app := engineReleases(a.online.engine, a.online.dev), appReleases(appRepo, a.online.app)
	a.mu.Unlock()
	teq := []Note{}
	for _, r := range rel {
		if !r.Test || c.Tests {
			teq = append(teq, Note{r.Version, r.Date, cut(r.Notes, 60000), r.Version == e.Version, r.Test, false})
		}
	}
	if len(teq) == 0 && e.OK { // without internet: the notes that came with Tequila
		b, _ := os.ReadFile(filepath.Join(c.Engine, "CHANGELOG.md"))
		for i, p := range strings.Split("\n"+string(b), "\n## v") {
			if i == 0 || i > 12 {
				continue
			}
			h, t, _ := strings.Cut(p, "\n")
			v, _, _ := strings.Cut(strings.TrimSpace(h), " ")
			teq = append(teq, Note{Version: v, Text: cut(strings.TrimSpace(t), 60000), Now: v == e.Version})
		}
	}
	own := []Note{}
	text := strings.ReplaceAll(ownLog, "\r\n", "\n")
	for _, p := range strings.Split(text, "\n\n") {
		h, t, ok := strings.Cut(strings.TrimSpace(p), "\n")
		if ok && numRE.MatchString(h) {
			own = append(own, Note{Version: h, Text: t, Now: h == appVersion})
		}
	}
	for i := range own {
		for _, r := range app {
			if r.Version == own[i].Version {
				own[i].Date = r.Date
			}
		}
	}
	for _, r := range app {
		if !slices.ContainsFunc(own, func(n Note) bool { return n.Version == r.Version }) {
			own = append(own, Note{Version: r.Version, Date: r.Date, Text: cut(r.Notes, 20000)})
		}
	}
	slices.SortStableFunc(own, func(x, y Note) int {
		if newer(x.Version, y.Version) {
			return -1
		} else if newer(y.Version, x.Version) {
			return 1
		}
		return 0
	})
	return map[string]any{"tequila": teq, "paradise": own, "history": c.History}
}
