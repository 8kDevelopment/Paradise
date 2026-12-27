package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The test program plays the part of the server when it is started under the server's name.
func TestMain(m *testing.M) {
	if strings.EqualFold(filepath.Base(os.Args[0]), serverExe) {
		standIn()
		return
	}
	if runtime.GOOS != "windows" {
		exeMark = "\x7fE"
	}
	os.Exit(m.Run())
}

func standIn() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version":
			fmt.Println("sixm-server stand-in 1")
		case "--check-config":
			fmt.Println("config ok")
		}
		return
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	os.WriteFile("saved.txt", []byte("on"), 0o644)
	fmt.Println("12:00:00 builds: same_build=true: only FasterMP build 212 gets in, a game on another build changes to it by itself")
	fmt.Println("12:00:00 resources: 47 started in 1.0 s on 8 threads")
	fmt.Print("\x1b[32mlistening\x1b[0m on UDP\r\ncertificate fingerprint: " + strings.Repeat("0aF9", 16) + "\n")
	in := make(chan string)
	go func() {
		s := bufio.NewScanner(os.Stdin)
		for s.Scan() {
			in <- s.Text()
		}
	}()
	for {
		select {
		case <-stop:
			fmt.Println("clean stop")
			os.WriteFile("saved.txt", []byte("off"), 0o644)
			return
		case s := <-in:
			switch s {
			case "invite":
				fmt.Println("connect sixm-ab12-cd34-ef56")
			case "crash":
				fmt.Println("it broke")
				os.Exit(3)
			default:
				fmt.Println("got " + s)
			}
		}
	}
}

func TestToml(t *testing.T) {
	c := parseToml("# my file\r\nwho = \"home\" # why\nold = '''a'''\n\n[list]\nname = \"A \\\"b\\\" # c\"\ntags = [\n  \"rp\", # ] no\n  'x',\n]\n\n[convars]\nname = \"other\"\n")
	if c.str("", "who", "") != "home" || c.str("list", "name", "") != `A "b" # c` || !reflect.DeepEqual(c.list("list", "tags"), []string{"rp", "x"}) || c.str("", "name", "none") != "none" {
		t.Fatal(c.str("", "who", ""), c.str("list", "name", ""), c.list("list", "tags"))
	}
	for _, e := range []error{c.set("list", "tags", []string{"a"}), c.set("", "max_players", 9), c.set("list", "name", "Ünï <3 \\ \"q\""), c.set("new", "k", true), c.set("list", "story", true), c.set("", "traffic", 1.0)} {
		if e != nil {
			t.Fatal(e)
		}
	}
	if c.set("", "old", "x") == nil {
		t.Fatal("a text over several lines was changed")
	}
	want := "# my file\nwho = \"home\" # why\nold = '''a'''\nmax_players = 9\ntraffic = 1.0\n\n[list]\nname = \"Ünï <3 \\\\ \\\"q\\\"\"\ntags = [\"a\"]\nstory = true\n\n[convars]\nname = \"other\"\n\n[new]\nk = true\n"
	if c.String() != want {
		t.Fatalf("got\n%s", c)
	}
	if parseToml(c.String()).str("list", "name", "") != "Ünï <3 \\ \"q\"" {
		t.Fatal("name changed")
	}
}

func zipOf(files map[string]string) *bytes.Buffer {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, s := range files {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	return &b
}

func TestHost(t *testing.T) {
	a, err := newApp(filepath.Join(t.TempDir(), "cfg"))
	if err != nil {
		t.Fatal(err)
	}
	h := newHost(filepath.Join(t.TempDir(), "with a space"))
	a.servers, a.host = h, "x:1"
	defer h.endAll()
	send := func(method, path string, body []byte, want int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Host = a.host
		r.Header.Set("X-Paradise", a.token)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	js := func(v any) []byte { b, _ := json.Marshal(v); return b }
	do := func(id, what, arg string, on bool, want int) map[string]any {
		t.Helper()
		return send("POST", "/api/host/do", js(map[string]any{"id": id, "do": what, "arg": arg, "on": on}), want)
	}
	self, _ := os.Executable()
	exe, _ := os.ReadFile(self)
	exe = append(exe, "\x00caching_sha2_password\x00"...)

	// the program
	send("POST", "/api/host/create", js(map[string]any{"name": "A", "who": "home", "max_players": 4}), 400)
	send("POST", "/api/host/program", []byte("hello"), 400)
	send("POST", "/api/host/program", zipOf(map[string]string{"sixm.dll": "MZ"}).Bytes(), 400)
	send("POST", "/api/host/program", zipOf(map[string]string{"s/" + serverExe: "text"}).Bytes(), 400)
	send("POST", "/api/host/program", zipOf(map[string]string{"s/" + serverExe: exeMark, "s/../../../evil.txt": "x"}).Bytes(), 400)
	if v := send("POST", "/api/host/program", zipOf(map[string]string{"s/" + serverExe: string(exe), "s/resources/chat/resource.toml": "description = \"Chat\"\n", "s/server.toml": "x=1", "s/sixm-server.key": "secret"}).Bytes(), 200); v["version"] != "sixm-server stand-in 1" {
		t.Fatal(v)
	}
	if up, _ := filepath.Glob(filepath.Join(h.dir, "upload-*")); len(up) > 0 {
		t.Fatal("uploads stay behind")
	}

	// a server
	id := send("POST", "/api/host/create", js(map[string]any{"name": "Paradise Freeroam!", "who": "friends", "max_players": 4}), 200)["id"].(string)
	two := send("POST", "/api/host/create", js(map[string]any{"name": "Paradise Freeroam", "who": "home", "max_players": 4}), 200)["id"].(string)
	if id != "paradise-freeroam" || two != "paradise-freeroam-2" || isFile(filepath.Join(h.folder(id), "sixm-server.key")) {
		t.Fatal(id, two)
	}
	look := func(id string) map[string]any { t.Helper(); return send("GET", "/api/host/server?id="+id, nil, 200) }
	set := look(two)["settings"].(map[string]any)
	if set["port"] != 30121.0 || set["who"] != "home" || set["max_players"] != 4.0 || set["traffic"] != .6 {
		t.Fatal(set)
	}
	c, _ := h.config(id)
	free, _ := net.ListenPacket("udp4", "0.0.0.0:0")
	port := free.LocalAddr().(*net.UDPAddr).Port
	s := readSettings(c)
	s.Port, s.Tags, s.Welcome, s.Anticheat = port, []string{" RP ", ""}, "Hi {name}", "log"
	send("POST", "/api/host/settings?id="+id, js(s), 200)
	c, _ = h.config(id)
	if g := readSettings(c); g.Port != port || g.Tags[0] != "rp" || len(g.Tags) != 1 || g.Welcome != "Hi {name}" || g.Anticheat != "log" || strings.Contains(c.String(), "traffic") {
		t.Fatalf("%+v\n%s", g, c)
	}
	s.Time = "25:00"
	send("POST", "/api/host/settings?id="+id, js(s), 400)
	send("GET", "/api/host/server?id=..", nil, 400)

	// running
	do(id, "start", "", false, 400) // the port is taken
	free.Close()
	do(id, "start", "", false, 200)
	do(id, "start", "", false, 400)
	text := func(id string) string {
		var b strings.Builder
		for _, l := range send("GET", "/api/host/console?after=0&id="+id, nil, 200)["lines"].([]any) {
			b.WriteString(l.(map[string]any)["text"].(string) + "\n")
		}
		return b.String()
	}
	wait := func(id, want string) {
		t.Helper()
		for i := 0; i < 200; i++ {
			if strings.Contains(text(id), want) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("no %q in\n%s", want, text(id))
	}
	wait(id, "listening on UDP\n")
	do(id, "command", "say hello world", false, 200)
	wait(id, "> say hello world\ngot say hello world")
	do(id, "command", "a\nb", false, 400)
	wait(id, "connect sixm-ab12-cd34-ef56") // asked for by itself
	if d := look(id); d["invite"] != "sixm-ab12-cd34-ef56" || d["fingerprint"] != strings.Repeat("0af9", 16) || d["state"] != "running" || !h.busy() {
		t.Fatal(d)
	}
	do(id, "delete", "", false, 400)

	// resources, while it runs
	send("POST", "/api/host/import?name=x.zip&id="+id, zipOf(map[string]string{"readme.txt": "x"}).Bytes(), 400)
	send("POST", "/api/host/import?name=x.zip&id="+id, zipOf(map[string]string{"p/resource.toml": "", "p/../../../../out.txt": "x"}).Bytes(), 400)
	r := send("POST", "/api/host/import?name=pack.zip&id="+id, zipOf(map[string]string{"main/cars/fxmanifest.lua": "x", "main/cars/a/fxmanifest.lua": "x", "main/races/resource.toml": "autostart = true\n"}).Bytes(), 200)
	if fmt.Sprint(r["names"]) != "[cars races]" {
		t.Fatal(r)
	}
	r = send("POST", "/api/host/import?name=my+shop+1.0.zip&id="+id, zipOf(map[string]string{"resource.toml": "", "a.luau": "x"}).Bytes(), 200)
	if fmt.Sprint(r["names"]) != "[my_shop_1_0]" {
		t.Fatal(r)
	}
	send("POST", "/api/host/import?name=x.zip&id="+id, zipOf(map[string]string{"cars/fxmanifest.lua": ""}).Bytes(), 400)
	wait(id, "got start races")
	on := func() string {
		out := ""
		for _, r := range h.resources(id) {
			out += fmt.Sprintf("%s=%v ", r.Name, r.On)
		}
		return out
	}
	do(id, "resource", "cars", false, 200)
	do(id, "resource", "chat", false, 200)
	do(id, "resource", "../..", false, 400)
	if on() != "cars=false chat=false my_shop_1_0=true races=true " {
		t.Fatal(on())
	}
	wait(id, "got stop chat")
	do(id, "resource", "cars", true, 200)
	do(id, "resource", "chat", true, 200)
	if on() != "cars=true chat=true my_shop_1_0=true races=true " {
		t.Fatal(on())
	}

	// stopping the clean way
	begin := time.Now()
	do(id, "restart", "", false, 200)
	if b, _ := os.ReadFile(filepath.Join(h.folder(id), consoleLog+".old")); !strings.Contains(string(b), "clean stop") {
		t.Fatalf("Ctrl+C did not reach the server (%v):\n%s", time.Since(begin), b)
	}
	wait(id, "listening on UDP\n")
	do(id, "stop", "", false, 200)
	if d := look(id); d["state"] != "stopped" || h.busy() || !strings.Contains(text(id), "clean stop\nThe server has stopped.") {
		t.Fatal(d["state"], text(id))
	}
	if b, _ := os.ReadFile(filepath.Join(h.folder(id), "saved.txt")); string(b) != "off" {
		t.Fatalf("saved.txt is %q", b)
	}
	do(id, "command", "players", false, 400)
	do(id, "start", "", false, 200)
	wait(id, "listening on UDP\n")
	do(id, "command", "crash", false, 200)
	wait(id, "closed by itself")
	if !strings.Contains(do(id, "check", "", false, 200)["text"].(string), "config ok") {
		t.Fatal("check")
	}

	// logo
	pic := func(w, h int) []byte {
		var b bytes.Buffer
		png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
		return b.Bytes()
	}
	send("POST", "/api/host/icon?id="+id, pic(128, 64), 400)
	send("POST", "/api/host/icon?id="+id, pic(128, 128), 200)
	if look(id)["icon"].(float64) == 0 {
		t.Fatal("no logo")
	}

	// backups
	do(id, "backup", "", false, 200)
	do(id, "resource", "races", false, 200)
	os.WriteFile(filepath.Join(h.folder(id), "saved.txt"), []byte("later"), 0o644)
	name := h.backupList(id)[0].Name
	do(id, "restore", `..\x.zip`, false, 400)
	do(id, "restore", name, false, 200)
	if b, _ := os.ReadFile(filepath.Join(h.folder(id), "saved.txt")); string(b) != "on" || !strings.Contains(on(), "races=true") || len(h.backupList(id)) != 2 {
		t.Fatal(string(b), on(), h.backupList(id))
	}

	// a backup while it runs: the server pauses, so its database is whole
	do(id, "start", "", false, 200)
	wait(id, "listening on UDP\n")
	before := len(h.backupList(id))
	time.Sleep(1100 * time.Millisecond) // names have seconds, and the newest has to be first below
	do(id, "backup", "", false, 200)
	if len(h.backupList(id)) != before+1 {
		t.Fatal("not exactly one new backup")
	}
	if h.state(id) != "running" {
		t.Fatal("not started again")
	}
	z, err := zip.OpenReader(filepath.Join(h.backups(id), h.backupList(id)[0].Name))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := z.Open("saved.txt")
	if s, _ := bufio.NewReader(b).ReadString(0); s != "off" {
		t.Fatalf("copied while it was in use: %q", s)
	}
	z.Close()
	do(id, "stop", "", false, 200)

	// the database page
	os.MkdirAll(filepath.Join(h.folder(id), "data", "db"), 0o755)
	os.WriteFile(filepath.Join(h.folder(id), "data", "db", "shop.db"), []byte("SQLite format 3\x00 and more"), 0o644)
	os.WriteFile(filepath.Join(h.folder(id), "data", "db", "no.db"), []byte("something else here"), 0o644)
	page := func() map[string]any { t.Helper(); return send("GET", "/api/host/database?id="+id, nil, 200) }
	if f := page()["files"].([]any); len(f) != 1 || f[0].(map[string]any)["name"] != "data/db/shop.db" {
		t.Fatal(f)
	}
	if r := send("POST", "/api/host/sql?name=..%2FMy+dump.sql&id="+id, []byte("CREATE TABLE a (b INT);"), 200); r["file"] != "My_dump.sql" || !isFile(filepath.Join(h.folder(id), "My_dump.sql")) {
		t.Fatal(r)
	}
	send("POST", "/api/host/sql?name=a.sql&id="+id, []byte{0x1f, 0x8b, 0, 0}, 400)
	db := func(what string, d DBServer, want int) map[string]any {
		t.Helper()
		return send("POST", "/api/host/database?id="+id, js(map[string]any{"do": what, "server": d}), want)
	}
	mine := DBServer{Kind: "mariadb", Host: "localhost", Port: 3307, User: "o@k", Password: "p:/@\"#", Prefix: "vice"}
	db("save", mine, 200)
	raw, _ := os.ReadFile(filepath.Join(h.folder(id), "server.toml"))
	if d := readDB(parseToml(string(raw))); d == nil || d.Password != mine.Password || d.User != mine.User || d.Port != 3307 || d.Prefix != "vice" {
		t.Fatalf("%+v\n%s", d, raw)
	}
	if got := js(page()); bytes.Contains(got, []byte("p:/@")) || bytes.Contains(got, []byte("p%3A")) || !bytes.Contains(got, []byte(`"has_password":true`)) {
		t.Fatalf("%s", got)
	}
	mine.Password = ""
	mine.Prefix = "other"
	db("save", mine, 200)
	mine.Host = "evil.example"
	db("save", mine, 400) // an old password never goes to a new address
	mine.Prefix = "a`b"
	db("test", mine, 400)
	db("builtin", DBServer{}, 200)
	raw, _ = os.ReadFile(filepath.Join(h.folder(id), "server.toml"))
	if strings.Contains(string(raw), "mariadb") || isFile(filepath.Join(h.folder(id), "server.toml.bak")) || page()["server"] != nil {
		t.Fatalf("%s", raw)
	}
	h.able = map[string]Abilities{}
	plain := filepath.Join(h.folder(two), serverExe)
	os.WriteFile(plain, []byte(exeMark+" db restore <file> [snapshot] puts it back\x00db import <resource> <dump.sql>\x00 MySQL.query mysql://"), 0o755)
	if a := h.abilities(plain); a.MySQL || a.Usage["restore"] != "db restore <file> [snapshot]" || a.Usage["import"] != "db import <resource> <dump.sql>" {
		t.Fatalf("%+v", a)
	}
	send("POST", "/api/host/database?id="+two, js(map[string]any{"do": "save", "server": DBServer{Kind: "mysql", Host: "h", Port: 1, User: "u", Prefix: "p"}}), 400)

	// a newer program
	send("POST", "/api/host/program", append(append([]byte{}, exe...), "newer"...), 200)
	if look(id)["newer"] != true {
		t.Fatal("no update shown")
	}
	do(id, "update", "", false, 200)
	if look(id)["newer"] != false {
		t.Fatal("not updated")
	}
	do(id, "delete", "", false, 200)
	if got := h.list(); len(got) != 1 || got[0] != two {
		t.Fatal(got)
	}
	do("server-x", "start", "", false, 400)
}

func TestOneWindow(t *testing.T) {
	f := filepath.Join(t.TempDir(), "window.txt")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ParadiseMP "+version) }))
	defer srv.Close()
	os.WriteFile(f, []byte(strings.TrimPrefix(srv.URL, "http://")), 0o600)
	if openOne(f) != srv.URL+"/" {
		t.Fatal("the running one was not found")
	}
	for _, s := range []string{"evil.com:80", "127.0.0.1:1", ""} {
		os.WriteFile(f, []byte(s), 0o600)
		if openOne(f) != "" {
			t.Fatal(s)
		}
	}
}

func TestGreet(t *testing.T) {
	serve := func(b []byte) int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			if c, err := l.Accept(); err == nil {
				c.Write(b)
				time.Sleep(200 * time.Millisecond)
				c.Close()
			}
		}()
		return l.Addr().(*net.TCPAddr).Port
	}
	pack := func(s string) []byte { return append([]byte{byte(len(s)), 0, 0, 0}, s...) }
	for in, want := range map[string]string{"\x0a5.5.5-10.11.6-MariaDB\x00rest": "MariaDB 10.11.6-MariaDB", "\x0a11.4.14-MariaDB\x00r": "MariaDB 11.4.14-MariaDB", "\x0a8.4.0\x00r": "MySQL 8.4.0"} {
		if v, err := greet("127.0.0.1", serve(pack(in))); v != want || err != nil {
			t.Error(v, err)
		}
	}
	for in, want := range map[string]string{"\x0a5.5.5-10.4.1-MariaDB\x00r": "10.6 or newer", "\x0a5.7.44\x00r": "MySQL 8", "\xff\x6a\x04Host is not allowed": "refused this PC: Host is not allowed", "hello": "not MySQL"} {
		if _, err := greet("127.0.0.1", serve(pack(in))); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(want, err)
		}
	}
	if _, err := greet("127.0.0.1", serve([]byte("HTTP/1.1 200 OK\r\n"))); err == nil {
		t.Error("a web server was accepted")
	}
}
