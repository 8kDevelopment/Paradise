// ParadiseMP launcher: a small local web UI in a single executable.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const version = "0.5.3"

//go:embed ui brand.json feed.example.json
var files embed.FS

type Brand struct {
	FeedURL     string `json:"feed_url"`
	Website     string `json:"website"`
	DefaultArgs string `json:"default_args"`
}

type Server struct {
	Name        string   `json:"name"`
	Address     string   `json:"address"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	MaxPlayers  int      `json:"max_players"`
	StatusURL   string   `json:"status_url"`
	Fingerprint string   `json:"fingerprint"` // lets the game join by itself
	Mode        string   `json:"mode"`        // free, story or any
}

type News struct {
	Title string `json:"title"`
	Date  string `json:"date"`
	Body  string `json:"body"`
}

type Update struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Notes   string `json:"notes"`
}

type Feed struct {
	Servers []Server `json:"servers"`
	News    []News   `json:"news"`
	Update  Update   `json:"update"`
}

type Settings struct {
	PlayerName string   `json:"player_name"`
	Custom     bool     `json:"custom"` // start GamePath instead of Paradise
	GamePath   string   `json:"game_path"`
	Args       string   `json:"args"`
	Favorites  []string `json:"favorites"`
}

type App struct {
	mu       sync.Mutex
	brand    Brand
	settings Settings
	path     string
	here     string // folder of ParadiseMP.exe
	local    string // %LocalAppData%
	servers  *Host
	feed     Feed
	token    string
	host     string
	conns    int
	lastGone time.Time
}

var (
	addressRE = regexp.MustCompile(`^(\[[0-9A-Fa-f:]+\]|[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?):([0-9]{1,5})$`)
	nameRE    = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}_ .-]{0,31}$`)
	client    = &http.Client{Timeout: 6 * time.Second}
)

func validAddress(a string) bool {
	m := addressRE.FindStringSubmatch(a)
	if m == nil {
		return false
	}
	p, err := strconv.Atoi(m[3])
	return err == nil && p > 0 && p < 65536
}

// webURL accepts https anywhere and plain http only when allowed.
func webURL(s string, allowHTTP bool) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return false
	}
	h := u.Hostname()
	local := h == "localhost" || h == "127.0.0.1"
	return u.Scheme == "https" || (u.Scheme == "http" && (allowHTTP || local))
}

// buildArgs splits the template first and fills it in second, so a value
// containing spaces can never turn into extra arguments.
func buildArgs(template, address, name string) ([]string, error) {
	var parts []string
	var cur strings.Builder
	quoted, started := false, false
	for _, r := range template {
		switch {
		case r == '"':
			quoted, started = !quoted, true
		case (r == ' ' || r == '\t') && !quoted:
			if started {
				parts = append(parts, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if quoted {
		return nil, errors.New("the launch options have an unclosed quote")
	}
	if started {
		parts = append(parts, cur.String())
	}
	fill := strings.NewReplacer("{address}", address, "{name}", name)
	for i := range parts {
		parts[i] = fill.Replace(parts[i])
	}
	return parts, nil
}

func newer(remote, local string) bool {
	parse := func(s string) (out [3]int, ok bool) {
		p := strings.Split(strings.TrimPrefix(s, "v"), ".")
		if len(p) != 3 {
			return out, false
		}
		for i := range p {
			n, err := strconv.Atoi(p[i])
			if err != nil {
				return out, false
			}
			out[i] = n
		}
		return out, true
	}
	r, ok1 := parse(remote)
	l, ok2 := parse(local)
	if !ok1 || !ok2 {
		return false
	}
	for i := range r {
		if r[i] != l[i] {
			return r[i] > l[i]
		}
	}
	return false
}

func getJSON(u string, limit int64, out any) error {
	res, err := client.Get(u)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("the site answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, limit)).Decode(out)
}

func cleanFeed(f Feed) Feed {
	good := []Server{}
	seen := map[string]bool{}
	for _, s := range f.Servers {
		if validTarget(s.Address) && s.Name != "" && !seen[s.Address] {
			seen[s.Address] = true
			good = append(good, s)
		}
	}
	f.Servers = good
	if !webURL(f.Update.URL, false) {
		f.Update.URL = ""
	}
	return f
}

func (a *App) loadFeed() (Feed, bool, error) {
	if a.brand.FeedURL != "" {
		if !webURL(a.brand.FeedURL, false) {
			return Feed{}, false, errors.New("feed_url must start with https://")
		}
		var f Feed
		if err := getJSON(a.brand.FeedURL, 2<<20, &f); err != nil {
			return Feed{}, false, err
		}
		return cleanFeed(f), false, nil
	}
	raw, _ := files.ReadFile("feed.example.json")
	var f Feed
	err := json.Unmarshal(raw, &f)
	return cleanFeed(f), true, err
}

func (a *App) save() error {
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(a.settings, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.path)
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(400)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (a *App) state(w http.ResponseWriter, _ *http.Request) {
	feed, example, err := a.loadFeed()
	a.mu.Lock()
	defer a.mu.Unlock()
	msg := ""
	if err != nil {
		msg = "Couldn't load the server list. Check your connection, then refresh."
		log.Print("feed: ", err)
		feed = a.feed
	} else {
		a.feed = feed
	}
	reply(w, map[string]any{
		"version": version, "settings": a.settings, "setup": a.setup(), "servers": feed.Servers, "news": feed.News,
		"example": example, "feed_error": msg, "website": a.brand.Website,
		"update": feed.Update, "update_ready": newer(feed.Update.Version, version) && feed.Update.URL != "",
	})
}

func (a *App) saveSettings(w http.ResponseWriter, r *http.Request) {
	var s Settings
	if json.NewDecoder(r.Body).Decode(&s) != nil {
		fail(w, "Those settings couldn't be read.")
		return
	}
	s.PlayerName = strings.TrimSpace(s.PlayerName)
	s.GamePath = strings.Trim(strings.TrimSpace(s.GamePath), `"`)
	if s.PlayerName != "" && !nameRE.MatchString(s.PlayerName) {
		fail(w, "Use 1 to 32 letters, numbers, spaces, dots, dashes or underscores for your name.")
		return
	}
	if s.GamePath != "" {
		if info, err := os.Stat(s.GamePath); err != nil || info.IsDir() || !filepath.IsAbs(s.GamePath) {
			fail(w, "No program was found at that path. Enter the full path to the .exe file.")
			return
		}
	}
	if _, err := buildArgs(s.Args, "", ""); err != nil {
		fail(w, "The launch options have an unclosed quote.")
		return
	}
	favs := []string{}
	for _, f := range s.Favorites {
		if validTarget(f) && len(favs) < 500 {
			favs = append(favs, f)
		}
	}
	s.Favorites = favs
	a.mu.Lock()
	defer a.mu.Unlock()
	old := a.settings
	a.settings = s
	if err := a.save(); err != nil {
		a.settings = old
		fail(w, "Settings couldn't be saved: "+err.Error())
		return
	}
	reply(w, a.settings)
}

// status looks up a server from the loaded feed; the page can't pass a URL.
func (a *App) status(w http.ResponseWriter, r *http.Request) {
	addr, target := r.URL.Query().Get("address"), ""
	a.mu.Lock()
	for _, s := range a.feed.Servers {
		if s.Address == addr {
			target = s.StatusURL
		}
	}
	a.mu.Unlock()
	if !webURL(target, true) {
		reply(w, map[string]any{"known": false})
		return
	}
	var st struct {
		Players    int `json:"players"`
		MaxPlayers int `json:"max_players"`
	}
	begin := time.Now()
	if err := getJSON(target, 64<<10, &st); err != nil {
		reply(w, map[string]any{"known": true, "online": false})
		return
	}
	reply(w, map[string]any{"known": true, "online": true, "players": st.Players, "max_players": st.MaxPlayers, "ms": time.Since(begin).Milliseconds()})
}

func (a *App) play(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Address string `json:"address"` // empty starts the game without a server
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil || (q.Address != "" && !validTarget(q.Address)) {
		fail(w, "Enter an address like play.yourserver.com:30120, or an invite code like sixm-ab12-cd34-ef56.")
		return
	}
	host, _, _ := net.SplitHostPort(q.Address)
	if strings.HasSuffix(strings.ToLower(host), ".invalid") {
		fail(w, "This is only an example server. Add your own servers to your server list first.")
		return
	}
	a.mu.Lock()
	s := a.settings
	var server *Server
	for i := range a.feed.Servers {
		if q.Address != "" && a.feed.Servers[i].Address == q.Address {
			c := a.feed.Servers[i]
			server = &c
		}
	}
	a.mu.Unlock()
	if s.Custom {
		a.playCustom(w, s, q.Address)
		return
	}
	set := a.setup()
	if msg := set.missing(q.Address != ""); msg != "" {
		fail(w, msg)
		return
	}
	if n := a.servers.buildAt(q.Address); n > 0 && set.info.Stuck && set.info.Build != n {
		fail(w, set.info.differs(n, set.Engine))
		return
	}
	auto, err := a.choose(server)
	if err != nil {
		log.Print("join file: ", err)
		fail(w, "The server choice couldn't be saved: "+err.Error())
		return
	}
	cmd := exec.Command(set.Paradise, "--play")
	cmd.Dir = filepath.Dir(set.Paradise)
	if auto { // Paradise before 1.21.0 only passes this on
		cmd.Env = append(os.Environ(), "SIXM_LAUNCH_JOIN=1")
	}
	if err := cmd.Start(); err != nil {
		fail(w, "Paradise couldn't start: "+err.Error())
		return
	}
	go cmd.Wait()
	reply(w, map[string]bool{"started": true, "auto": auto})
}

// playCustom starts a program of the player's own choice with the launch options.
func (a *App) playCustom(w http.ResponseWriter, s Settings, address string) {
	if s.GamePath == "" || s.PlayerName == "" || address == "" {
		fail(w, "Your own program needs a path, a player name and a server. Check Settings.")
		return
	}
	args, err := buildArgs(s.Args, address, s.PlayerName)
	if err != nil {
		fail(w, err.Error())
		return
	}
	cmd := exec.Command(s.GamePath, args...)
	cmd.Dir = filepath.Dir(s.GamePath)
	if err := cmd.Start(); err != nil {
		fail(w, "The game couldn't start: "+err.Error())
		return
	}
	go cmd.Wait()
	reply(w, map[string]bool{"started": true, "custom": true})
}

// openParadise opens Paradise for graphics, mods, saves and the game file.
func (a *App) openParadise(w http.ResponseWriter, _ *http.Request) {
	p := a.setup().Paradise
	if p == "" {
		fail(w, Setup{}.missing(false))
		return
	}
	cmd := exec.Command(p)
	cmd.Dir = filepath.Dir(p)
	if err := cmd.Start(); err != nil {
		fail(w, "Paradise couldn't open: "+err.Error())
		return
	}
	go cmd.Wait()
	reply(w, map[string]bool{"ok": true})
}

func (a *App) openLink(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	target := a.brand.Website
	switch r.URL.Query().Get("which") {
	case "update":
		target = a.feed.Update.URL
	case "server": // the makers' own page, with the download and their guide
		target = "https://fastermp.app/docs/hosting"
	}
	a.mu.Unlock()
	if !webURL(target, false) {
		fail(w, "No link is set.")
		return
	}
	openBrowser(target)
	reply(w, map[string]bool{"ok": true})
}

// alive stays open while the window is open, so closing it ends the launcher.
func (a *App) alive(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	a.conns++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.conns--
		a.lastGone = time.Now()
		a.mu.Unlock()
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, ": hello\n\n")
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	<-r.Context().Done()
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		b, _ := files.ReadFile("ui/index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		io.WriteString(w, strings.Replace(string(b), "__TOKEN__", a.token, 1))
	})
	for _, n := range []string{"app.js", "host.js", "style.css", "logo.svg", "scene.svg"} {
		mux.HandleFunc("GET /"+n, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, files, "ui/"+n) })
	}
	mux.HandleFunc("GET /alive", a.alive)
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ParadiseMP "+version) })
	mux.HandleFunc("GET /host/icon", a.servers.icon)
	limit := func(p string, max int64, h http.HandlerFunc) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Paradise")), []byte(a.token)) != 1 {
				http.Error(w, "forbidden", 403)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, max)
			h(w, r)
		})
	}
	api := func(p string, h http.HandlerFunc) { limit(p, 64<<10, h) }
	api("GET /api/host", a.servers.overview)
	api("GET /api/host/server", a.servers.detail)
	api("GET /api/host/console", a.servers.console)
	api("POST /api/host/create", a.servers.make)
	api("POST /api/host/settings", a.servers.change)
	api("POST /api/host/do", a.servers.act)
	api("GET /api/host/database", a.servers.dbPage)
	api("POST /api/host/database", a.servers.dbSet)
	limit("POST /api/host/sql", 1<<30, a.servers.uploadSQL)
	limit("POST /api/host/program", 400<<20, a.servers.uploadProgram)
	limit("POST /api/host/import", 1<<30, a.servers.uploadResource)
	api("POST /api/host/icon", a.servers.uploadIcon)
	api("GET /api/state", a.state)
	api("GET /api/status", a.status)
	api("GET /api/setup", func(w http.ResponseWriter, _ *http.Request) { reply(w, a.setup()) })
	api("POST /api/settings", a.saveSettings)
	api("POST /api/play", a.play)
	api("POST /api/open", a.openLink)
	api("POST /api/paradise", a.openParadise)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host { // stops other websites reaching the launcher
			http.Error(w, "forbidden", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func openBrowser(u string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		exec.Command("open", u).Start()
	default:
		exec.Command("xdg-open", u).Start()
	}
}

func openWindow(u string) {
	if runtime.GOOS == "windows" {
		for _, base := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
			edge := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
			if _, err := os.Stat(edge); err == nil && exec.Command(edge, "--app="+u, "--window-size=1180,780").Start() == nil {
				return
			}
		}
	}
	openBrowser(u)
}

func newApp(dir string) (*App, error) {
	a := &App{path: filepath.Join(dir, "settings.json")}
	raw, _ := files.ReadFile("brand.json")
	if err := json.Unmarshal(raw, &a.brand); err != nil {
		return nil, err
	}
	a.local, _ = os.UserCacheDir() // %LocalAppData% on Windows
	a.servers = newHost(filepath.Join(a.local, "ParadiseMP"))
	a.servers.mod = func() (ModInfo, string) {
		s := a.setup()
		return s.info, s.Engine
	}
	if exe, err := os.Executable(); err == nil {
		a.here = filepath.Dir(exe)
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "paradise.json")); err == nil {
			if err := json.Unmarshal(b, &a.brand); err != nil {
				return nil, fmt.Errorf("paradise.json: %w", err)
			}
		}
	}
	a.settings = Settings{Args: a.brand.DefaultArgs, Favorites: []string{}}
	if b, err := os.ReadFile(a.path); err == nil {
		if err := json.Unmarshal(b, &a.settings); err != nil {
			log.Print("settings file is damaged, using defaults: ", err)
		}
	}
	t := make([]byte, 24)
	if _, err := rand.Read(t); err != nil {
		return nil, err
	}
	a.token = hex.EncodeToString(t)
	return a, nil
}

// openOne returns the address of a ParadiseMP that is already running, or "".
func openOne(file string) string {
	b, err := os.ReadFile(file)
	if err != nil || !regexp.MustCompile(`^127\.0\.0\.1:[0-9]{2,5}$`).Match(b) {
		return ""
	}
	u := "http://" + string(b) + "/"
	res, err := (&http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}}).Get(u + "ping")
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if s, _ := io.ReadAll(io.LimitReader(res.Body, 100)); string(s) != "ParadiseMP "+version {
		return ""
	}
	return u
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	dir = filepath.Join(dir, "ParadiseMP")
	os.MkdirAll(dir, 0o755)
	if f, err := os.Create(filepath.Join(dir, "launcher.log")); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
		if runtime.GOOS == "windows" {
			log.SetOutput(f)
		}
	}
	here := filepath.Join(dir, "window.txt")
	if u := openOne(here); u != "" { // a server may still be running behind a closed window
		openWindow(u)
		return
	}
	a, err := newApp(dir)
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	a.host = ln.Addr().String()
	srv := &http.Server{Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	u := "http://" + a.host + "/"
	log.Print("running at ", u)
	os.WriteFile(here, []byte(a.host), 0o600)
	if os.Getenv("PARADISE_NO_WINDOW") == "" {
		openWindow(u)
	}
	a.lastGone = time.Now().Add(60 * time.Second)
	for range time.Tick(time.Second) {
		a.mu.Lock()
		done := a.conns == 0 && time.Since(a.lastGone) > 8*time.Second
		a.mu.Unlock()
		if done && !a.servers.busy() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			srv.Shutdown(ctx)
			cancel()
			return
		}
	}
}
