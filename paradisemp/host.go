package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The Host page runs FasterMP servers on this PC. The server program is not part of ParadiseMP:
// the owner downloads it from its makers and gives it to ParadiseMP once.

const (
	serverExe  = "sixm-server.exe"
	consoleLog = "paradise-console.log"
	keepLines  = 3000
)

var (
	idRE       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	resourceRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,48}$`)
	ansiRE     = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07]*\x07")
	inviteFind = regexp.MustCompile(`\bsixm(?:-[A-Za-z0-9]{4}){3}\b`)
	pinFind    = regexp.MustCompile(`(?i)(?:fingerprint|certificate)[^0-9a-f]+([0-9a-f]{64})\b`)
	clockRE    = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	exeMark    = "MZ"
	manifests  = []string{"resource.toml", "fxmanifest.lua", "__resource.lua"}
)

type Host struct {
	mu   sync.Mutex
	dir  string // %LocalAppData%\ParadiseMP
	runs map[string]*run
	vers map[string]string // answers of --version
	able map[string]Abilities
	mod  func() (ModInfo, string) // the mod of the player on this PC and the folder of the engine
	stop time.Duration            // how long a server may take to end by itself
}

func newHost(dir string) *Host {
	return &Host{dir: dir, runs: map[string]*run{}, vers: map[string]string{}, able: map[string]Abilities{}, stop: 20 * time.Second}
}

func (h *Host) program() string         { return filepath.Join(h.dir, "server-program") }
func (h *Host) folder(id string) string { return filepath.Join(h.dir, "servers", id) }
func (h *Host) backups(id string) string {
	return filepath.Join(h.dir, "backups", id)
}

// ---- a running server ----

type line struct {
	N    int    `json:"n"`
	Text string `json:"text"`
	Kind string `json:"kind,omitempty"` // "in" typed here, "note" from ParadiseMP
}

type run struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	in       io.WriteCloser
	file     *os.File
	lines    []line
	next     int
	part     string // text without a line end yet, such as a question
	started  time.Time
	ended    chan struct{}
	alive    bool
	stopping bool
	port     int
	invite   string
	pin      string
	build    int // the only FasterMP build it lets in, from its own console. 0: not known, or it takes others too
}

func (r *run) add(kind, text string) { // r.mu is held
	r.next++
	r.lines = append(r.lines, line{r.next, text, kind})
	if len(r.lines) > keepLines {
		r.lines = append([]line(nil), r.lines[len(r.lines)-keepLines*3/4:]...)
	}
	if r.file != nil {
		fmt.Fprintf(r.file, "%s %s\r\n", time.Now().Format("15:04:05"), text)
	}
	if kind == "" {
		if s := inviteFind.FindString(text); s != "" {
			r.invite = s
		}
		if m := pinFind.FindStringSubmatch(text); m != nil {
			r.pin = strings.ToLower(m[1])
		}
		if strings.Contains(text, " builds: ") {
			r.build = number(runsRE, text)
		}
		if readyRE.MatchString(text) { // also after the server updated itself and started again
			go quicken(r.cmd.Process.Pid)
		}
	}
}

func (r *run) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.part += string(p)
	for {
		i := strings.IndexByte(r.part, '\n')
		if i < 0 {
			break
		}
		s := strings.TrimRight(r.part[:i], "\r")
		r.part = r.part[i+1:]
		if j := strings.LastIndexByte(s, '\r'); j >= 0 {
			s = s[j+1:]
		}
		r.add("", tidy(s))
	}
	if len(r.part) > 16<<10 {
		r.add("", tidy(r.part))
		r.part = ""
	}
	return len(p), nil
}

func tidy(s string) string {
	s = strings.ToValidUTF8(ansiRE.ReplaceAllString(s, ""), "?")
	if len(s) > 4000 {
		s = strings.ToValidUTF8(s[:4000], "") + "…"
	}
	return s
}

func (h *Host) get(id string) *run {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.runs[id]
}

func (h *Host) state(id string) string {
	r := h.get(id)
	if r == nil {
		return "stopped"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case !r.alive:
		return "stopped"
	case r.stopping:
		return "stopping"
	}
	return "running"
}

func (h *Host) busy() bool {
	h.mu.Lock()
	var all []*run
	for _, r := range h.runs {
		all = append(all, r)
	}
	h.mu.Unlock()
	for _, r := range all {
		r.mu.Lock()
		on := r.alive
		r.mu.Unlock()
		if on {
			return true
		}
	}
	return false
}

func (h *Host) start(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	t, err := h.config(id)
	if err != nil {
		return err
	}
	exe, port := filepath.Join(h.folder(id), serverExe), portOf(t)
	if !isFile(exe) {
		return errors.New("The server program is missing in this server's folder. Your antivirus may have taken it away.")
	}
	for other, r := range h.runs {
		r.mu.Lock()
		on, p := r.alive, r.port
		r.mu.Unlock()
		if on && other == id {
			return errors.New("This server is already running.")
		}
		if on && p == port {
			return fmt.Errorf("Another server already uses port %d. Choose another port in Settings.", port)
		}
	}
	if c, err := net.ListenPacket("udp4", fmt.Sprintf("0.0.0.0:%d", port)); err != nil {
		return fmt.Errorf("Another program already uses port %d. Close it, or choose another port in Settings.", port)
	} else {
		c.Close()
	}
	cmd := exec.Command(exe)
	cmd.Dir = h.folder(id)
	hide(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	r := &run{cmd: cmd, in: in, started: time.Now(), ended: make(chan struct{}), alive: true, port: port}
	if old := h.runs[id]; old != nil { // numbers go on, so an open page misses nothing
		r.next = old.next
	}
	cmd.Stdout, cmd.Stderr = r, r
	logFile := filepath.Join(h.folder(id), consoleLog)
	os.Rename(logFile, logFile+".old")
	r.file, _ = os.Create(logFile)
	r.mu.Lock()
	r.add("note", "Starting…")
	r.mu.Unlock()
	if err := cmd.Start(); err != nil {
		if r.file != nil {
			r.file.Close()
		}
		return fmt.Errorf("The server couldn't start: %w", err)
	}
	tie(cmd.Process)
	ease(cmd.Process.Pid)
	h.runs[id] = r
	go func() {
		err := cmd.Wait()
		r.mu.Lock()
		if r.part != "" {
			r.add("", tidy(r.part))
			r.part = ""
		}
		if r.stopping || err == nil {
			r.add("note", "The server has stopped.")
		} else {
			r.add("note", "The server closed by itself ("+err.Error()+"). The lines above say why.")
		}
		r.alive = false
		if r.file != nil {
			r.file.Close()
			r.file = nil
		}
		r.mu.Unlock()
		close(r.ended)
	}()
	if who := t.str("", "who", ""); who == "friends" || who == "private" || who == "everyone" {
		go func() { // the invite code never changes, so it is shown without asking
			select {
			case <-r.ended:
			case <-time.After(6 * time.Second):
				r.mu.Lock()
				need := r.invite == ""
				r.mu.Unlock()
				if need {
					r.send("invite")
				}
			}
		}()
	}
	return nil
}

func (r *run) send(s string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.alive {
		return errors.New("The server is not running.")
	}
	r.add("in", "> "+s)
	in := r.in
	go io.WriteString(in, s+"\n") // a server that does not read must not hold up the page
	return nil
}

func (h *Host) end(id string) error {
	r := h.get(id)
	if r == nil {
		return nil
	}
	r.mu.Lock()
	if !r.alive || r.stopping {
		on := r.alive
		r.mu.Unlock()
		if on {
			<-r.ended
		}
		return nil
	}
	r.stopping = true
	r.add("note", "Stopping…")
	r.mu.Unlock()
	for i := 1; ; i++ { // a server that has only just started may not listen yet
		err := interrupt(r.cmd.Process)
		if err == nil {
			break
		}
		log.Print("stop: ", err)
		if i == 5 {
			r.cmd.Process.Kill()
			break
		}
		select {
		case <-r.ended:
			return nil
		case <-time.After(300 * time.Millisecond):
		}
	}
	select {
	case <-r.ended:
	case <-time.After(h.stop):
		r.mu.Lock()
		r.add("note", "It took too long, so it was ended.")
		r.mu.Unlock()
		r.cmd.Process.Kill()
		<-r.ended
	}
	return nil
}

func (h *Host) endAll() {
	h.mu.Lock()
	var ids []string
	for id := range h.runs {
		ids = append(ids, id)
	}
	h.mu.Unlock()
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() { defer wg.Done(); h.end(id) }()
	}
	wg.Wait()
}

// ---- settings ----

func (h *Host) config(id string) (*toml, error) {
	b, err := os.ReadFile(filepath.Join(h.folder(id), "server.toml"))
	if err != nil {
		return nil, errors.New("server.toml could not be read in this server's folder.")
	}
	return parseToml(string(b)), nil
}

func writeSafe(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (h *Host) saveConfig(id string, t *toml) error {
	p := filepath.Join(h.folder(id), "server.toml")
	if old, err := os.ReadFile(p); err == nil {
		os.WriteFile(p+".bak", old, 0o644)
	}
	return writeSafe(p, []byte(t.String()))
}

func portOf(t *toml) int {
	if _, p, err := net.SplitHostPort(t.str("", "bind", "")); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return 30120
}

type HostSettings struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Story       bool     `json:"story"`
	Public      string   `json:"public"`
	Who         string   `json:"who"`
	Port        int      `json:"port"`
	OpenPort    bool     `json:"open_port"`
	MaxPlayers  int      `json:"max_players"`
	SameBuild   bool     `json:"same_build"`
	Welcome     string   `json:"welcome"`
	Time        string   `json:"time"`
	Weather     string   `json:"weather"`
	Ambient     bool     `json:"ambient"`
	Traffic     float64  `json:"traffic"`
	People      float64  `json:"people"`
	Cops        bool     `json:"cops"`
	Wanted      bool     `json:"wanted"`
	Nameplates  bool     `json:"nameplates"`
	Anticheat   string   `json:"anticheat"`
}

func readSettings(t *toml) HostSettings {
	s := HostSettings{
		Name: t.str("list", "name", ""), Description: t.str("list", "description", ""), Tags: t.list("list", "tags"),
		Story: t.flag("list", "story", false), Public: t.str("list", "public", ""), Who: t.str("", "who", "home"), Port: portOf(t),
		OpenPort: t.flag("", "open_port", true), MaxPlayers: int(t.num("", "max_players", 64)), Welcome: t.str("", "welcome", ""),
		SameBuild: t.flag("", "same_build", t.raw("", "min_build") == ""),
		Time:      t.str("", "time", "12:00"), Weather: t.str("", "weather", "cycle"), Ambient: t.flag("", "ambient", true),
		Traffic: t.num("", "traffic", .6), People: t.num("", "people", 1), Cops: t.flag("", "cops", true), Wanted: t.flag("", "wanted", true),
		Nameplates: t.flag("", "nameplates", true), Anticheat: t.str("", "anticheat", "off"),
	}
	if s.Who == "private" {
		s.Who = "friends"
	}
	if t.flag("", "anticheat", false) { // true means the same as log
		s.Anticheat = "log"
	}
	return s
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (s *HostSettings) check() error {
	s.Name, s.Description, s.Welcome, s.Public = oneLine(s.Name), oneLine(s.Description), strings.TrimSpace(s.Welcome), strings.TrimSpace(s.Public)
	tags := []string{}
	for _, t := range s.Tags {
		if t = strings.ToLower(oneLine(t)); t != "" && len([]rune(t)) <= 24 && len(tags) < 8 {
			tags = append(tags, t)
		}
	}
	s.Tags = tags
	switch {
	case s.Name == "" || len([]rune(s.Name)) > 48:
		return errors.New("Give the server a name of 1 to 48 characters.")
	case len([]rune(s.Description)) > 300:
		return errors.New("The description can have 300 characters.")
	case len([]rune(s.Welcome)) > 300:
		return errors.New("The welcome message can have 300 characters.")
	case s.Who != "home" && s.Who != "friends" && s.Who != "everyone":
		return errors.New("Choose who can join.")
	case s.Port < 1024 || s.Port > 65535:
		return errors.New("Choose a port from 1024 to 65535. The usual one is 30120.")
	case s.MaxPlayers < 1 || s.MaxPlayers > 1024:
		return errors.New("Choose 1 to 1024 players.")
	case !clockRE.MatchString(s.Time):
		return errors.New("Write the time like 18:30.")
	case s.Weather == "" || len(s.Weather) > 40 || strings.ContainsAny(s.Weather, "\"\\\n"):
		return errors.New("Choose a weather.")
	case s.Traffic < 0 || s.Traffic > 1 || s.People < 0 || s.People > 1:
		return errors.New("Traffic and people go from 0 to 100 percent.")
	case s.Anticheat != "off" && s.Anticheat != "log" && s.Anticheat != "kick":
		return errors.New("Choose an anticheat setting.")
	case s.Public != "" && !validAddress(s.Public):
		return errors.New("Write the public address like play.yourserver.com:30120, or leave it empty.")
	}
	return nil
}

func (s HostSettings) write(t *toml) error {
	old := readSettings(t)
	set := func(changed bool, section, key string, v any) error {
		if !changed && t.raw(section, key) != "" || !changed && section == "" {
			return nil // a value that stays the default is not written
		}
		return t.set(section, key, v)
	}
	host, _, err := net.SplitHostPort(t.str("", "bind", ""))
	if err != nil || host == "" {
		host = "0.0.0.0"
	}
	return errors.Join(
		set(old.Who != s.Who || t.raw("", "who") == "", "", "who", s.Who),
		set(old.Port != s.Port, "", "bind", net.JoinHostPort(host, strconv.Itoa(s.Port))),
		set(old.OpenPort != s.OpenPort, "", "open_port", s.OpenPort),
		set(old.MaxPlayers != s.MaxPlayers, "", "max_players", s.MaxPlayers),
		set(old.SameBuild != s.SameBuild, "", "same_build", s.SameBuild),
		set(old.Welcome != s.Welcome, "", "welcome", s.Welcome),
		set(old.Time != s.Time, "", "time", s.Time),
		set(old.Weather != s.Weather, "", "weather", s.Weather),
		set(old.Ambient != s.Ambient, "", "ambient", s.Ambient),
		set(old.Traffic != s.Traffic, "", "traffic", s.Traffic),
		set(old.People != s.People, "", "people", s.People),
		set(old.Cops != s.Cops, "", "cops", s.Cops),
		set(old.Wanted != s.Wanted, "", "wanted", s.Wanted),
		set(old.Nameplates != s.Nameplates, "", "nameplates", s.Nameplates),
		set(old.Anticheat != s.Anticheat, "", "anticheat", s.Anticheat),
		set(old.Name != s.Name, "list", "name", s.Name),
		set(old.Description != s.Description, "list", "description", s.Description),
		set(strings.Join(old.Tags, "\n") != strings.Join(s.Tags, "\n"), "list", "tags", s.Tags),
		set(old.Story != s.Story, "list", "story", s.Story),
		func() error {
			if s.Public == "" && t.raw("list", "public") == "" {
				return nil
			}
			return set(old.Public != s.Public, "list", "public", s.Public)
		}(),
	)
}

// ---- files ----

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

func copyDir(from, to string, skip func(rel string) bool) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if rel == "." || !d.IsDir() && !d.Type().IsRegular() {
			return nil
		}
		if skip != nil && skip(filepath.ToSlash(rel)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		return copyFile(p, filepath.Join(to, rel))
	})
}

func zipName(f *zip.File) string { return strings.ReplaceAll(f.Name, `\`, "/") }

// unpack writes the files under prefix to dst. Nothing can land outside of dst.
func unpack(files []*zip.File, prefix, dst string, limit int64) error {
	count := 0
	for _, f := range files {
		n, ok := strings.CutPrefix(zipName(f), prefix)
		if !ok || n == "" || strings.HasSuffix(n, "/") {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(n)) || strings.ContainsAny(n, ":*?\"<>|\x00") {
			return errors.New("The zip has a file with an unsafe name: " + n)
		}
		if !f.Mode().IsRegular() {
			continue
		}
		if count++; count > 30000 {
			return errors.New("The zip has too many files.")
		}
		p := filepath.Join(dst, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			in.Close()
			return err
		}
		w, err := io.Copy(out, io.LimitReader(in, limit+1))
		err = errors.Join(err, in.Close(), out.Close())
		if limit -= w; limit < 0 {
			return errors.New("The zip is too big.")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// receive keeps an upload in a file, so a big one needs no memory.
func (h *Host) receive(r io.Reader) (string, error) {
	if err := os.MkdirAll(h.dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(h.dir, "upload-*")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, r)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", errors.New("The file could not be read completely, or it is too big.")
	}
	return f.Name(), nil
}

// takeProgram accepts the server's zip, or its .exe on its own.
func (h *Host) takeProgram(up string) error {
	head := make([]byte, 2)
	f, err := os.Open(up)
	if err != nil {
		return err
	}
	io.ReadFull(f, head)
	f.Close()
	tmp := h.program() + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	switch string(head) {
	case exeMark:
		if err := copyFile(up, filepath.Join(tmp, serverExe)); err != nil {
			return err
		}
	case "PK":
		z, err := zip.OpenReader(up)
		if err != nil {
			return errors.New("This zip is damaged. Download it again.")
		}
		defer z.Close()
		prefix, found := "", false
		for _, f := range z.File {
			if n := zipName(f); strings.EqualFold(path.Base(n), serverExe) && (!found || len(n) < len(prefix)+len(serverExe)) {
				prefix, found = n[:len(n)-len(serverExe)], true
			}
		}
		if !found {
			return errors.New("There is no " + serverExe + " in this zip. Choose the FasterMP server zip for Windows, not the player mod.")
		}
		if err := unpack(z.File, prefix, tmp, 2<<30); err != nil {
			return err
		}
	default:
		return errors.New("Choose the FasterMP server zip, or " + serverExe + ".")
	}
	if b, _ := os.ReadFile(filepath.Join(tmp, serverExe)); !bytes.HasPrefix(b, []byte(exeMark)) {
		return errors.New("The " + serverExe + " in this file is not a Windows program.")
	}
	if err := os.RemoveAll(h.program()); err != nil {
		return err
	}
	return os.Rename(tmp, h.program())
}

func (h *Host) version(exe string) string {
	st, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	key := fmt.Sprint(exe, st.Size(), st.ModTime().UnixNano())
	h.mu.Lock()
	v, ok := h.vers[key]
	h.mu.Unlock()
	if ok {
		return v
	}
	out, _ := h.ask(exe, 8*time.Second, "--version")
	v, _, _ = strings.Cut(strings.TrimSpace(out), "\n")
	if len(v) > 120 {
		v = v[:120]
	}
	h.mu.Lock()
	h.vers[key] = strings.TrimSpace(v)
	h.mu.Unlock()
	return strings.TrimSpace(v)
}

func (h *Host) ask(exe string, max time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), max)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir, cmd.WaitDelay = filepath.Dir(exe), time.Second
	hide(cmd)
	b, err := cmd.CombinedOutput()
	if len(b) > 6000 {
		b = b[:6000]
	}
	return tidy(strings.ReplaceAll(string(b), "\r\n", "\n")), err
}

func sameFile(a, b string) bool {
	x, e1 := os.Stat(a)
	y, e2 := os.Stat(b)
	if e1 != nil || e2 != nil || x.Size() != y.Size() {
		return false
	}
	m, _ := os.ReadFile(a)
	n, _ := os.ReadFile(b)
	return bytes.Equal(m, n)
}

func (h *Host) list() (ids []string) {
	es, _ := os.ReadDir(filepath.Join(h.dir, "servers"))
	for _, e := range es {
		if e.IsDir() && idRE.MatchString(e.Name()) && isFile(filepath.Join(h.folder(e.Name()), "server.toml")) {
			ids = append(ids, e.Name())
		}
	}
	return
}

func (h *Host) create(s HostSettings) (string, error) {
	if !isFile(filepath.Join(h.program(), serverExe)) {
		return "", errors.New("Add the server program first.")
	}
	used := map[int]bool{}
	for _, id := range h.list() {
		if t, err := h.config(id); err == nil {
			used[portOf(t)] = true
		}
	}
	for s.Port = 30120; used[s.Port]; s.Port++ {
	}
	if err := s.check(); err != nil {
		return "", err
	}
	base := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(s.Name), "-"), "-")
	if base = strings.Trim(base[:min(len(base), 30)], "-"); base == "" {
		base = "server"
	}
	id := base
	for i := 2; ; i++ {
		if _, err := os.Stat(h.folder(id)); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = base + "-" + strconv.Itoa(i)
	}
	t := parseToml("# Settings of this FasterMP server, made by ParadiseMP.\n# Every other setting of the server can be added here too: ParadiseMP leaves it as it is.\n")
	if err := s.write(t); err != nil {
		return "", err
	}
	tmp := h.folder(id) + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	err := copyDir(h.program(), tmp, func(rel string) bool { // each server gets its own identity
		return rel == "server.toml" || strings.HasSuffix(rel, ".key") || strings.HasSuffix(rel, ".cert") || rel == "admins.txt"
	})
	if err == nil {
		err = os.MkdirAll(filepath.Join(tmp, "resources"), 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(tmp, "server.toml"), []byte(t.String()), 0o644)
	}
	if err == nil {
		err = os.Rename(tmp, h.folder(id))
	}
	return id, err
}

// ---- resources ----

type Resource struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	On   bool   `json:"on"`
}

const offDir = "resources-off"

func manifestIn(dir string) string {
	for _, m := range manifests {
		if isFile(filepath.Join(dir, m)) {
			return m
		}
	}
	return ""
}

func (h *Host) resources(id string) []Resource {
	out := []Resource{}
	for _, d := range []string{"resources", offDir} {
		es, _ := os.ReadDir(filepath.Join(h.folder(id), d))
		for _, e := range es {
			dir := filepath.Join(h.folder(id), d, e.Name())
			m := manifestIn(dir)
			if !e.IsDir() || m == "" || !resourceRE.MatchString(e.Name()) {
				continue
			}
			r := Resource{Name: e.Name(), Kind: "FiveM script", On: d == "resources"}
			if m == "resource.toml" {
				b, _ := os.ReadFile(filepath.Join(dir, m))
				t := parseToml(string(b))
				r.Kind, r.Text, r.On = "FasterMP", t.str("", "description", ""), r.On && t.flag("", "autostart", true)
			}
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (h *Host) turn(id, name string, on bool) error {
	if !resourceRE.MatchString(name) {
		return errors.New("That is not a resource of this server.")
	}
	live, off := filepath.Join(h.folder(id), "resources", name), filepath.Join(h.folder(id), offDir, name)
	r := h.get(id)
	tell := func(s string) {
		if r != nil {
			r.send(s)
		}
	}
	if on && manifestIn(live) == "" && manifestIn(off) != "" {
		if err := os.Rename(off, live); err != nil {
			return err
		}
		tell("refresh")
	}
	switch manifestIn(live) {
	case "":
		return errors.New("That is not a resource of this server.")
	case "resource.toml":
		p := filepath.Join(live, "resource.toml")
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		t := parseToml(string(b))
		if t.flag("", "autostart", true) != on {
			if err := t.set("", "autostart", on); err != nil {
				return err
			}
			if err := writeSafe(p, []byte(t.String())); err != nil {
				return err
			}
		}
	default: // a FiveM script has no such setting, so it waits in another folder
		if !on {
			tell("stop " + name)
			if err := os.MkdirAll(filepath.Dir(off), 0o755); err != nil {
				return err
			}
			if err := os.Rename(live, off); err != nil {
				return errors.New("The script is in use. Stop the server first, then turn it off.")
			}
			tell("refresh")
			return nil
		}
	}
	if on {
		tell("start " + name)
	} else {
		tell("stop " + name)
	}
	return nil
}

func (h *Host) importZip(id, up, name string) ([]string, error) {
	z, err := zip.OpenReader(up)
	if err != nil {
		return nil, errors.New("Choose a .zip with a resource in it. You can also copy its folder into resources yourself.")
	}
	defer z.Close()
	dirs := map[string]bool{}
	for _, f := range z.File {
		n := zipName(f)
		for _, m := range manifests {
			if path.Base(n) == m {
				dirs[strings.TrimSuffix(n, m)] = true
			}
		}
	}
	type item struct{ prefix, name string }
	var found []item
	for d := range dirs {
		inside := false
		for o := range dirs {
			inside = inside || o != d && strings.HasPrefix(d, o)
		}
		if inside {
			continue
		}
		n := path.Base(strings.TrimSuffix(d, "/"))
		if d == "" {
			n = regexp.MustCompile(`[^A-Za-z0-9_-]+`).ReplaceAllString(strings.TrimSuffix(name, filepath.Ext(name)), "_")
		}
		if !resourceRE.MatchString(n) {
			return nil, errors.New("The folder name " + n + " can't be used. Use only letters, digits, - and _.")
		}
		found = append(found, item{d, n})
	}
	if len(found) == 0 {
		return nil, errors.New("There is no resource in this zip. A resource has a resource.toml or fxmanifest.lua.")
	}
	sort.Slice(found, func(i, j int) bool { return found[i].name < found[j].name })
	seen := map[string]bool{}
	for _, f := range found {
		k := strings.ToLower(f.name)
		_, e1 := os.Stat(filepath.Join(h.folder(id), "resources", f.name))
		_, e2 := os.Stat(filepath.Join(h.folder(id), offDir, f.name))
		if seen[k] || e1 == nil || e2 == nil {
			return nil, errors.New("There is already a resource named " + f.name + ". Remove its folder first.")
		}
		seen[k] = true
	}
	tmp := filepath.Join(h.folder(id), ".import")
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	for _, f := range found {
		if err := unpack(z.File, f.prefix, filepath.Join(tmp, f.name), 2<<30); err != nil {
			return nil, err
		}
	}
	var names []string
	os.MkdirAll(filepath.Join(h.folder(id), "resources"), 0o755)
	for _, f := range found {
		if err := os.Rename(filepath.Join(tmp, f.name), filepath.Join(h.folder(id), "resources", f.name)); err != nil {
			return names, err
		}
		names = append(names, f.name)
	}
	if r := h.get(id); r != nil && h.state(id) == "running" {
		r.send("refresh")
		for _, n := range names {
			r.send("start " + n)
		}
	}
	return names, nil
}

// ---- backups ----

type Backup struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Time int64  `json:"time"`
}

var backupRE = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}_[0-9]{6}(-before-restore)?(-[0-9]+)?\.zip$`)

func (h *Host) backupList(id string) []Backup {
	out := []Backup{}
	es, _ := os.ReadDir(h.backups(id))
	for _, e := range es {
		if i, err := e.Info(); err == nil && backupRE.MatchString(e.Name()) {
			out = append(out, Backup{e.Name(), i.Size(), i.ModTime().Unix()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

// backup keeps everything of a server but the program and the console's text.
func (h *Host) backup(id, tag string) error {
	if err := os.MkdirAll(h.backups(id), 0o755); err != nil {
		return err
	}
	base := time.Now().Format("2006-01-02_150405") + tag
	name := filepath.Join(h.backups(id), base+".zip")
	for i := 2; isFile(name); i++ {
		name = filepath.Join(h.backups(id), fmt.Sprintf("%s-%d.zip", base, i))
	}
	f, err := os.Create(name + ".tmp")
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	root := h.folder(id)
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, serverExe) || strings.HasPrefix(rel, consoleLog) || strings.HasPrefix(rel, ".import/") {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		w, err := z.Create(rel)
		if err == nil {
			_, err = io.Copy(w, in)
		}
		return err
	})
	if err = errors.Join(err, z.Close(), f.Close()); err != nil {
		os.Remove(name + ".tmp")
		return err
	}
	return os.Rename(name+".tmp", name)
}

func (h *Host) restore(id, name string) error {
	if !backupRE.MatchString(name) {
		return errors.New("That backup does not exist.")
	}
	z, err := zip.OpenReader(filepath.Join(h.backups(id), name))
	if err != nil {
		return errors.New("That backup can't be opened.")
	}
	defer z.Close()
	for _, f := range z.File { // read it all once, so a damaged one changes nothing
		r, err := f.Open()
		if err == nil {
			_, err = io.Copy(io.Discard, r)
			r.Close()
		}
		if err != nil {
			return errors.New("That backup is damaged. Nothing was changed.")
		}
	}
	if err := h.backup(id, "-before-restore"); err != nil {
		return err
	}
	for _, d := range []string{"resources", offDir} { // scripts go back to exactly what they were
		if err := os.RemoveAll(filepath.Join(h.folder(id), d)); err != nil {
			return err
		}
	}
	os.MkdirAll(filepath.Join(h.folder(id), "resources"), 0o755)
	return unpack(z.File, "", h.folder(id), 8<<30)
}

// ---- pages ----

func say(err error) string {
	s := err.Error()
	if s == errHand.Error() {
		return "One value is written in a way ParadiseMP can't change. Edit it in server.toml."
	}
	return s
}

func (h *Host) id(w http.ResponseWriter, id string) bool {
	if idRE.MatchString(id) && isFile(filepath.Join(h.folder(id), "server.toml")) {
		return true
	}
	fail(w, "This server is not there any more.")
	return false
}

func (h *Host) overview(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		State string `json:"state"`
	}
	out := []item{}
	for _, id := range h.list() {
		if t, err := h.config(id); err == nil {
			out = append(out, item{id, t.str("list", "name", id), h.state(id)})
		}
	}
	exe := filepath.Join(h.program(), serverExe)
	reply(w, map[string]any{"servers": out, "program": isFile(exe), "version": h.version(exe)})
}

func (h *Host) detail(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !h.id(w, id) {
		return
	}
	t, err := h.config(id)
	if err != nil {
		fail(w, say(err))
		return
	}
	d := map[string]any{"id": id, "state": h.state(id), "settings": readSettings(t), "resources": h.resources(id), "backups": h.backupList(id),
		"folder": h.folder(id), "icon": int64(0), "newer": false, "invite": "", "fingerprint": "", "started": int64(0), "build": 0, "differs": ""}
	if st, err := os.Stat(filepath.Join(h.folder(id), "icon.png")); err == nil && t.raw("list", "icon") != "" {
		d["icon"] = st.ModTime().UnixMilli()
	}
	have := filepath.Join(h.folder(id), serverExe)
	d["version"] = h.version(have)
	if p := filepath.Join(h.program(), serverExe); isFile(p) && !sameFile(p, have) {
		d["newer"] = true
	}
	if run := h.get(id); run != nil {
		run.mu.Lock()
		d["invite"], d["fingerprint"] = run.invite, run.pin
		build := 0
		if run.alive {
			d["started"], build = run.started.Unix(), run.build
		}
		run.mu.Unlock()
		if d["build"] = build; build > 0 && h.mod != nil {
			m, engine := h.mod()
			d["differs"] = m.differs(build, engine)
		}
	}
	reply(w, d)
}

func (h *Host) console(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.Atoi(r.URL.Query().Get("after"))
	id := r.URL.Query().Get("id")
	out, part, invite, pin, build := []line{}, "", "", "", 0
	if run := h.get(id); run != nil {
		run.mu.Lock()
		i := sort.Search(len(run.lines), func(i int) bool { return run.lines[i].N > after })
		out, part, invite, pin = append(out, run.lines[i:]...), tidy(run.part), run.invite, run.pin
		if run.alive {
			build = run.build
		}
		run.mu.Unlock()
	}
	reply(w, map[string]any{"lines": out, "part": part, "state": h.state(id), "invite": invite, "fingerprint": pin, "build": build})
}

func (h *Host) make(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Name       string `json:"name"`
		Who        string `json:"who"`
		MaxPlayers int    `json:"max_players"`
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		fail(w, "That couldn't be read.")
		return
	}
	s := readSettings(parseToml(""))
	s.Name, s.Who, s.MaxPlayers = q.Name, q.Who, q.MaxPlayers
	id, err := h.create(s)
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]string{"id": id})
}

func (h *Host) change(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var s HostSettings
	if !h.id(w, id) {
		return
	}
	if json.NewDecoder(r.Body).Decode(&s) != nil {
		fail(w, "Those settings couldn't be read.")
		return
	}
	t, err := h.config(id)
	if err == nil {
		if err = s.check(); err == nil {
			if err = s.write(t); err == nil {
				err = h.saveConfig(id, t)
			}
		}
	}
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]bool{"restart": h.state(id) == "running"})
}

func (h *Host) act(w http.ResponseWriter, r *http.Request) {
	var q struct {
		ID, Do, Arg string
		On          bool
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil || !h.id(w, q.ID) {
		return
	}
	stopped := h.state(q.ID) == "stopped"
	if !stopped && (q.Do == "restore" || q.Do == "delete" || q.Do == "update") {
		fail(w, "Stop the server first.")
		return
	}
	var err error
	msg := ""
	dir := h.folder(q.ID)
	switch q.Do {
	case "start":
		err = h.start(q.ID)
	case "stop":
		err = h.end(q.ID)
	case "restart":
		if err = h.end(q.ID); err == nil {
			err = h.start(q.ID)
		}
	case "command":
		s := strings.TrimSpace(q.Arg)
		if s == "" || len(s) > 500 || strings.ContainsAny(s, "\r\n") {
			err = errors.New("Type a command first.")
		} else if run := h.get(q.ID); run == nil {
			err = errors.New("The server is not running.")
		} else {
			err = run.send(s)
		}
	case "resource":
		err = h.turn(q.ID, q.Arg, q.On)
	case "backup": // a database that is being written to can't be copied safely, so the server pauses
		if err = h.end(q.ID); err == nil {
			err = h.backup(q.ID, "")
			if !stopped {
				err = errors.Join(err, h.start(q.ID))
			}
		}
	case "restore":
		err = h.restore(q.ID, q.Arg)
	case "check":
		msg, err = h.ask(filepath.Join(dir, serverExe), 20*time.Second, "--check-config")
		if err != nil {
			err = errors.New("The server found a problem: " + strings.TrimSpace(msg+" "+err.Error()))
		}
	case "update":
		have := filepath.Join(dir, serverExe)
		os.Remove(have + ".old")
		os.Rename(have, have+".old")
		if err = copyFile(filepath.Join(h.program(), serverExe), have); err != nil {
			os.Rename(have+".old", have)
		}
	case "delete":
		to := filepath.Join(h.dir, "deleted", q.ID+"-"+time.Now().Format("2006-01-02_150405"))
		if err = os.MkdirAll(filepath.Dir(to), 0o755); err == nil {
			err = os.Rename(dir, to)
		}
		msg = to
	case "open":
		p, text := map[string]string{"folder": dir, "resources": filepath.Join(dir, "resources"), "settings": filepath.Join(dir, "server.toml"),
			"admins": filepath.Join(dir, "admins.txt"), "backups": h.backups(q.ID)}[q.Arg], q.Arg == "settings" || q.Arg == "admins"
		if q.Arg == "backups" {
			os.MkdirAll(p, 0o755)
		}
		if p == "" {
			err = errors.New("There is nothing to open.")
		} else if _, e := os.Stat(p); e != nil {
			err = errors.New("This file is made when the server starts for the first time.")
		} else {
			err = openPath(p, text)
		}
	default:
		err = errors.New("Unknown action.")
	}
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]string{"text": msg})
}

func (h *Host) uploadProgram(w http.ResponseWriter, r *http.Request) {
	up, err := h.receive(r.Body)
	if err == nil {
		defer os.Remove(up)
		err = h.takeProgram(up)
	}
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]string{"version": h.version(filepath.Join(h.program(), serverExe))})
}

func (h *Host) uploadResource(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !h.id(w, id) {
		return
	}
	up, err := h.receive(r.Body)
	var names []string
	if err == nil {
		defer os.Remove(up)
		names, err = h.importZip(id, up, r.URL.Query().Get("name"))
	}
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]any{"names": names})
}

func (h *Host) uploadIcon(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !h.id(w, id) {
		return
	}
	b, err := io.ReadAll(r.Body)
	if c, e := png.DecodeConfig(bytes.NewReader(b)); err != nil || e != nil || len(b) > 16<<10 || c.Width != c.Height || c.Width > 256 {
		fail(w, "This picture can't be used as a logo.")
		return
	}
	t, err := h.config(id)
	if err == nil {
		if err = os.WriteFile(filepath.Join(h.folder(id), "icon.png"), b, 0o644); err == nil {
			if err = t.set("list", "icon", "icon.png"); err == nil {
				err = h.saveConfig(id, t)
			}
		}
	}
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]bool{"ok": true})
}

func (h *Host) icon(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !idRE.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, filepath.Join(h.folder(id), "icon.png"))
}
