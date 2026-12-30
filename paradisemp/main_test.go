package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAddress(t *testing.T) {
	for _, s := range []string{"play.site.com:30120", "10.0.0.1:1", "[::1]:22005", "a:65535"} {
		if !validAddress(s) {
			t.Error("should accept", s)
		}
	}
	for _, s := range []string{"", "host", "host:0", "host:70000", "-x:80", "a b:80", "h:80 --evil", "h:80&calc", "http://h:80"} {
		if validAddress(s) {
			t.Error("should reject", s)
		}
	}
}

func TestArgs(t *testing.T) {
	got, err := buildArgs(`--connect {address} --name {name} "a b"`, "h:80", "Two Words")
	want := []string{"--connect", "h:80", "--name", "Two Words", "a b"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	if _, err := buildArgs(`"x`, "", ""); err == nil {
		t.Fatal("unclosed quote accepted")
	}
}

func TestNewer(t *testing.T) {
	if !newer("0.1.10", "0.1.9") || newer("0.1.0", "0.1.0") || newer("junk", "0.1.0") {
		t.Fatal("version comparison")
	}
}

func call(a *App, method, path, body, token, host string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = host
	r.Header.Set("X-Paradise", token)
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	return w
}

func TestGuardsAndPlay(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.host = "127.0.0.1:5"
	if call(a, "GET", "/api/state", "", "bad", a.host).Code != 403 || call(a, "GET", "/", "", "", "evil.com").Code != 403 {
		t.Fatal("guards are open")
	}
	out := filepath.Join(dir, "out")
	game := filepath.Join(dir, "game.sh")
	os.WriteFile(game, []byte("#!/bin/sh\nprintf '%s|' \"$@\" > "+out+"\n"), 0o755)
	if w := call(a, "POST", "/api/play", `{"address":"h:80"}`, a.token, a.host); w.Code != 400 {
		t.Fatal("played without settings")
	}
	w := call(a, "POST", "/api/settings", `{"player_name":"Two Words","game_path":"`+game+`","custom":true,"args":"--connect {address} --name {name}","favorites":["h:80"]}`, a.token, a.host)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := call(a, "POST", "/api/play", `{"address":"h:80"}`, a.token, a.host); w.Code != 200 {
		t.Fatal(w.Body)
	}
	time.Sleep(300 * time.Millisecond)
	b, _ := os.ReadFile(out)
	if string(b) != "--connect|h:80|--name|Two Words|" {
		t.Fatalf("game got %q", b)
	}
	again, _ := newApp(dir)
	if again.settings.PlayerName != "Two Words" || len(again.settings.Favorites) != 1 {
		t.Fatal("settings were not kept")
	}
}

func TestRemoteFeedAndStatus(t *testing.T) {
	var site *httptest.Server
	site = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/status" {
			w.Write([]byte(`{"players":7,"max_players":64}`))
			return
		}
		w.Write([]byte(`{"servers":[{"name":"A","address":"h:80","status_url":"` + site.URL + `/status"},{"name":"bad","address":"h:80 --x"}],"update":{"version":"9.0.0","url":"https://example.com/d"}}`))
	}))
	defer site.Close()
	a, _ := newApp(t.TempDir())
	a.host, a.brand.FeedURL = "x:1", site.URL
	s := call(a, "GET", "/api/state", "", a.token, a.host).Body.String()
	if !strings.Contains(s, `"update_ready":true`) || strings.Contains(s, "--x") {
		t.Fatal(s)
	}
	if s := call(a, "GET", "/api/status?address=h:80", "", a.token, a.host).Body.String(); !strings.Contains(s, `"players":7`) {
		t.Fatal(s)
	}
}

func TestPlayThroughParadise(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(filepath.Join(dir, "cfg"))
	if err != nil {
		t.Fatal(err)
	}
	a.host, a.local, a.here = "x:1", filepath.Join(dir, "local"), filepath.Join(dir, "ParadiseMP-Launcher")
	put := func(p, body string) string {
		p = filepath.Join(dir, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o755)
		return p
	}
	play := func(addr string) (int, string) {
		w := call(a, "POST", "/api/play", `{"address":"`+addr+`"}`, a.token, a.host)
		return w.Code, w.Body.String()
	}
	pin := strings.Repeat("aB", 32)
	a.feed.Servers = []Server{{Name: "Mine (free roam)", Address: "h:80", Fingerprint: pin}, {Name: "Plain", Address: "p:80"}}
	step := func(want string) {
		t.Helper()
		if c, b := play("h:80"); c != 400 || !strings.Contains(b, want) {
			t.Fatal(c, b)
		}
	}
	step("Paradise.exe was not found")
	put("local/Paradise/launcher/Paradise-1.9.0.exe", "")
	put("local/Paradise/launcher/Paradise-1.20.0.exe", "")
	if p := a.setup().Paradise; filepath.Base(p) != "Paradise-1.20.0.exe" {
		t.Fatal("newest copy not used: ", p)
	}
	out := filepath.Join(dir, "out")
	put("ParadiseMP-Launcher/Paradise.exe", "#!/bin/sh\nprintf '%s|%s' \"$*\" \"$SIXM_LAUNCH_JOIN\" > "+out+"\n")
	step("Tequila is not set up")
	engine := put("ParadiseMP-Launcher/Tequila/tequila.exe", "")
	if a.setup().Engine != filepath.Dir(engine) {
		t.Fatal("the folder next door was not found")
	}
	step("Connect the game")
	game := put("game_scarlett_master.exe", "")
	put("local/Paradise/paradise.json", `{"game":"`+game+`","tequila":"`+filepath.Dir(engine)+`","options":{"mods":"off"}}`)
	step("multiplayer mod is missing")
	put("ParadiseMP-Launcher/Tequila/mods/sixm.dll", "")
	put("ParadiseMP-Launcher/Tequila/mods/sixm_host.dll", "")
	step("switched off")
	put("local/Paradise/paradise.json", `{"game":"`+game+`","tequila":"`+filepath.Dir(engine)+`","options":{"mods":"on"}}`)

	ran := func(want string) {
		t.Helper()
		for i := 0; i < 50; i++ {
			if b, _ := os.ReadFile(out); string(b) == want {
				os.Remove(out)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		b, _ := os.ReadFile(out)
		t.Fatalf("Paradise got %q, not %q", b, want)
	}
	if c, b := play("h:80"); c != 200 || !strings.Contains(b, `"auto":true`) {
		t.Fatal(c, b)
	}
	ran("--play|1")
	if b, _ := os.ReadFile(a.joinFile()); string(b) != "h:80 "+strings.ToLower(pin)+" free\n" {
		t.Fatalf("%q", b)
	}
	for _, addr := range []string{"p:80", "other.com:5", "sixm-ab12-cd34-ef56", ""} { // the old choice must be gone
		if c, b := play(addr); c != 200 || !strings.Contains(b, `"auto":false`) {
			t.Fatal(addr, c, b)
		}
		ran("--play|")
		if isFile(a.joinFile()) {
			t.Fatal("an old choice stayed for ", addr)
		}
	}
	for _, bad := range []string{"x.invalid:80", "sixm-ab12", "h:80 --evil"} {
		if c, _ := play(bad); c != 400 {
			t.Fatal("accepted ", bad)
		}
	}
	if w := call(a, "POST", "/api/paradise", "", a.token, a.host); w.Code != 200 {
		t.Fatal(w.Body)
	}
	ran("|")
}

func TestModes(t *testing.T) {
	for want, s := range map[string]Server{"free": {Name: "A (Free Roam)"}, "story": {Name: "A (story mode)"}, "any": {Name: "A"}} {
		if serverMode(s) != want {
			t.Error(s.Name, serverMode(s))
		}
	}
}
