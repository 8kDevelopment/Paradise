package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCPUs(t *testing.T) {
	for _, x := range []struct {
		name        string
		cores, fast int
		platform    string
		level       int
	}{
		{"AMD Ryzen 5 1400 Quad-Core Processor           ", 4, 0, "AM4", 0},
		{"AMD Ryzen 5 3600 6-Core Processor", 6, 0, "AM4", 1},
		{"AMD Ryzen 7 5800X3D 8-Core Processor", 8, 0, "AM4", 2},
		{"AMD Ryzen 5 5600G with Radeon Graphics", 6, 0, "AM4", 1},
		{"AMD Ryzen 5 7600X 6-Core Processor", 6, 0, "AM5", 2},
		{"AMD Ryzen 7 9800X3D 8-Core Processor", 8, 0, "AM5", 2},
		{"AMD Ryzen 7 8700G w/ Radeon 780M Graphics", 8, 0, "AM5", 2},
		{"AMD Ryzen 7 5800H with Radeon Graphics", 8, 0, "Ryzen laptop", 1},
		{"Intel(R) Core(TM) i5-4460  CPU @ 3.20GHz", 4, 0, "Core gen 4", 0},
		{"Intel(R) Core(TM) i7-9700K CPU @ 3.60GHz", 8, 0, "Core gen 9", 1},
		{"12th Gen Intel(R) Core(TM) i5-12400F", 6, 0, "Core gen 12", 2},
		{"13th Gen Intel(R) Core(TM) i9-13900K", 24, 8, "Core gen 13", 2},
		{"11th Gen Intel(R) Core(TM) i7-1165G7 @ 2.80GHz", 4, 0, "Core gen 11", 0},
		{"Intel(R) Core(TM) Ultra 7 265K", 20, 8, "Core Ultra", 2},
		{"Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz", 14, 0, "Xeon", 1},
		{"Intel(R) Xeon(R) CPU E3-1231 v3 @ 3.40GHz", 4, 0, "Xeon", 0},
		{"", 0, 0, "", 0},
	} {
		h := Hardware{CPU: x.name, Cores: x.cores, Fast: x.fast, Sockets: 1, AVX2: true}
		if p, _ := h.cpu(); p != x.platform || h.level() != x.level {
			t.Errorf("%s: %s level %d", x.name, p, h.level())
		}
	}
}

func TestGPUs(t *testing.T) {
	for n, k := range map[string]string{
		"NVIDIA GeForce RTX 5050": "rtx4", "NVIDIA GeForce RTX 4060 Laptop GPU": "rtx4", "NVIDIA GeForce RTX 3060": "rtx", "Quadro RTX 4000": "rtx",
		"NVIDIA RTX A2000": "rtx", "NVIDIA GeForce GTX 1080 Ti": "gtx10", "NVIDIA GeForce GTX 1050": "gtx10", "NVIDIA GeForce GTX 1660 SUPER": "gtx", "NVIDIA GeForce GTX 970": "gtx",
		"AMD Radeon RX 6600": "rdna", "AMD Radeon RX 7900 XTX": "rdna", "AMD Radeon RX 9070 XT": "rdna", "AMD Radeon 780M Graphics": "rdna",
		"Radeon RX 580 Series": "radeon", "AMD Radeon RX 5700 XT": "radeon", "AMD Radeon(TM) Graphics": "radeon",
		"Intel(R) Arc(TM) A770 Graphics": "arca", "Intel(R) Arc(TM) A380 Graphics": "arca", "Intel(R) Arc(TM) A370M Graphics": "arca", "Intel(R) Arc(TM) B570 Graphics": "arcb", "Intel(R) Arc(TM) B580 Graphics": "arcb",
		"Intel(R) Arc(TM) Pro B50 Graphics": "arcb", "Intel(R) Arc(TM) B390 GPU": "arcb", "Intel(R) Arc(TM) 140V GPU (16GB)": "arcb", "Intel(R) Arc(TM) Graphics": "arca", "Intel(R) Iris(R) Xe Graphics": "intel", "Intel(R) UHD Graphics 630": "intel", "Microsoft Basic Display Adapter": "",
	} {
		if g := gpuKind(n); g != k {
			t.Errorf("%s: %s", n, g)
		}
	}
	if gpuRank("AMD Radeon 780M Graphics", 0) > gpuRank("NVIDIA GeForce GTX 1080", 8) {
		t.Error("built-in graphics beat a gaming card")
	}
}

func TestTuning(t *testing.T) {
	mine := Hardware{CPU: "AMD Ryzen 5 1400 Quad-Core Processor", GPU: "NVIDIA GeForce RTX 5050", Cores: 4, Sockets: 1, AVX2: true, VRAM: 8, RAM: 32, Commit: 40}
	m := settingsFor(0, true, nvidia, mine, "")
	if m["crowd_density"] != "40%" || m["frame_generator"] != "dlss" || m["frame_generation"] != "2x" || m["texture_detail"] != "1 level down" || mine.advice("") != "" {
		t.Fatal(m, mine.advice(""))
	}
	if q := settingsFor(3, true, nvidia, mine, ""); q["frame_generation"] != "off" || q["reflex"] != "boost" || q["frame_rate"] != "60" {
		t.Fatal(q)
	}
	// Every combination must use values VODKA's own settings file lists.
	ok := map[string]string{"frame_rate": "30,60", "upscaler": "dlss,fsr,xess", "upscaler_mode": "quality,balanced,performance", "frame_generator": "dlss,fsr,mvfg,xess", "frame_generation": "off,2x", "reflex": "on,boost",
		"crowd_density": "10%,25%,40%,50%,65%,75%,100%", "traffic_density": "25%,40%,50%,65%,75%,100%", "draw_scale": "30%,40%,50%,60%,70%,80%,100%", "texture_detail": "full,1 level down,2 levels down"}
	for _, ram := range []float64{0, 8, 16, 32, 64} {
		for _, g := range []string{"", "NVIDIA GeForce RTX 5090", "NVIDIA GeForce RTX 2060", "NVIDIA GeForce GTX 1080", "AMD Radeon RX 6600", "Intel(R) Arc(TM) B570 Graphics", "Intel(R) Arc(TM) A750 Graphics"} {
			for _, c := range []int{0, 4, 8, 16} {
				for p := range profiles {
					h := Hardware{CPU: "AMD Ryzen 7 7700", GPU: g, Cores: c, Sockets: 1, AVX2: true, RAM: ram, VRAM: 8}
					for k, v := range settingsFor(p, true, nvidia, h, "/x/versions/vodka-gtx/vodka.exe") {
						if l, has := ok[k]; has && !strings.Contains(","+l+",", ","+v+",") {
							t.Errorf("%s=%s", k, v)
						}
					}
				}
			}
		}
	}
	h8 := mine
	h8.RAM, h8.Commit = 8, 12
	if s := settingsFor(0, true, nvidia, h8, ""); s["texture_detail"] != "2 levels down" || hardwareEnv(h8)["LARP_LAZY_PIPELINES"] != "1" || h8.advice("") == "" {
		t.Error("8 GB", s)
	}
	big := Hardware{CPU: "AMD Ryzen 7 9800X3D 8-Core Processor", GPU: "NVIDIA GeForce RTX 4090", Cores: 8, Sockets: 1, VRAM: 24, RAM: 64, AVX2: true}
	if s := settingsFor(0, true, nvidia, big, ""); s["crowd_density"] != "100%" || s["texture_detail"] != "full" || len(hardwareEnv(big)) != 1 {
		t.Error("64 GB", s, hardwareEnv(big))
	}
	radeon := Hardware{GPU: "AMD Radeon RX 7800 XT", AVX2: true}
	if s := settingsFor(0, true, amd, radeon, ""); s["upscaler"] != "fsr" || s["reflex"] != "" || radeon.advice(`C:\x\versions\vodka-rdna\vodka.exe`) != "" || radeon.advice("") == "" {
		t.Error("Radeon", s)
	}
}

func TestEnvUnlock(t *testing.T) {
	o := defaultOptions()
	o.Unlock = true
	e := strings.Join(launchEnv(nil, "/v/vodka.exe", o, frameCap(0, true, o), true), "\n") + "\n"
	if strings.Count(e, "LARP_FRAME_RATE=") != 1 || !strings.Contains(e, "LARP_FRAME_RATE=1000\n") || !strings.Contains(e, "LARP_FRAME_PACING=0\n") || !strings.Contains(e, "LARP_CONTROLS=mnk\n") {
		t.Fatal(e)
	}
}

// VODKA only takes 1 to 1000. It ignores anything else and keeps the cap at 60.
func TestFrameCap(t *testing.T) {
	for p := range profiles {
		for _, fg := range []bool{false, true} {
			for _, o := range []Options{{}, {VSync: true}, {Unlock: true}, {Limit: 240}, {Limit: 260}, {Limit: 260, VSync: true}} {
				n, err := strconv.Atoi(frameCap(p, fg, o))
				if err != nil || n < 1 || n > 1000 || o.Unlock != (n == 1000) || o.Limit > 0 && !o.VSync && n != o.Limit || o.VSync && n > 60 {
					t.Errorf("profile %d: %d %v", p, n, err)
				}
			}
		}
	}
}

func raw(addr, req string) string {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err.Error()
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	io.WriteString(c, req)
	b, _ := io.ReadAll(bufio.NewReader(c))
	return string(b)
}

func TestDevHost(t *testing.T) {
	d := t.TempDir()
	a, err := newScript(d)
	b, err2 := newScript(d)
	if err != nil || err2 != nil || a != "myscript" || b != "myscript2" {
		t.Fatal(a, b, err, err2)
	}
	res := filepath.Join(d, "resources")
	if n, bad := checkScripts(res, filepath.Join(d, "server.cfg")); n != 2 || len(bad) != 0 {
		t.Fatal(n, bad)
	}
	os.Remove(filepath.Join(res, "[local]", "myscript", "server.lua"))
	if _, bad := checkScripts(res, filepath.Join(d, "server.cfg")); len(bad) != 1 || !strings.Contains(bad[0], "server.lua is missing") {
		t.Fatal(bad)
	}
	os.WriteFile(filepath.Join(d, "secret.txt"), []byte("SECRET"), 0o644)
	os.Symlink(filepath.Join(d, "secret.txt"), filepath.Join(res, "[local]", "myscript", "link.txt"))
	s, err := startDev(res, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer s.stop()
	at := s.l.Addr().String()
	get := func(p string) string { return raw(at, "GET "+p+" HTTP/1.1\r\nHost: "+at+"\r\n\r\n") }
	if r := get("/"); !strings.Contains(r, "/s/myscript/html/index.html") {
		t.Fatal(r)
	}
	if r := get("/s/myscript/html/index.html"); !strings.Contains(r, "200 OK") || !strings.Contains(r, "GetParentResourceName=()=>R") {
		t.Fatal(r)
	}
	for _, p := range []string{"/s/myscript/../../../secret.txt", "/s/myscript/%2e%2e/%2e%2e/%2e%2e/secret.txt", "/s/myscript/..%5c..%5c..%5csecret.txt", "/s/myscript/link.txt", "/s/myscript/", "/s/nope/a", "/%zz", "/s/myscript/C:/x"} {
		if r := get(p); strings.Contains(r, "SECRET") || strings.Contains(r, "200 OK") {
			t.Error("served", p)
		}
	}
	if r := raw(at, "GET / HTTP/1.1\r\nHost: evil.example\r\n\r\n"); !strings.Contains(r, "403") {
		t.Error("other host name accepted")
	}
	if r := raw(at, "POST /cb/myscript/close HTTP/1.1\r\nHost: "+at+"\r\nOrigin: https://evil.example\r\nContent-Length: 2\r\n\r\n{}"); !strings.Contains(r, "403") {
		t.Error("other website accepted")
	}
	if r := raw(at, "POST /cb/myscript/close HTTP/1.1\r\nHost: "+at+"\r\nContent-Length: 2\r\n\r\n{}"); !strings.Contains(r, `"ok": true`) {
		t.Error(r)
	}
	if _, err := startDev(res, at); err == nil {
		t.Error("port used twice")
	}
}

func TestKeyboard(t *testing.T) {
	setLang("en")
	for _, a := range []App{{}, {Tab: 1}, {Tab: 2, SaveView: 1}, {Tab: 2}, {Tab: 2, SaveView: 2, Sources: make([]Source, 9)}, {Tab: 3, Shown: make([]Mod, 9)}, {Tab: 3, ModView: 1, Installed: make([]Installed, 9)}, {Tab: tabSite}, {Tab: tabOld}, {Tab: tabOld, Older: make([]Release, 5)}, {Tab: tabOld, Older: make([]Release, 9)}, {Tab: tabOld, Page: 1, Older: make([]Release, 9)}, {Tab: 4}, {Tab: 5}, {Tab: tabSix}, {Tab: tabSite, Web: siteMods}, {Tab: tabLang}, {Tab: tabFiles}, {Menu: true}, {Tab: 5, Menu: true}} {
		n, seen := len(layout(&a)), map[int]bool{}
		for i := 0; i < n; i++ {
			a.Focus = step(&a, false)
			seen[a.Focus] = true
		}
		if len(seen) != n {
			t.Errorf("tab %d: reached %d of %d", a.Tab, len(seen), n)
		}
		for x, p := range layout(&a) {
			for y, q := range layout(&a) {
				if x < y && p.x < q.x+q.w && q.x < p.x+p.w && p.y < q.y+q.h && q.y < p.y+p.h {
					t.Errorf("tab %d: %d and %d overlap", a.Tab, x, y)
				}
			}
			if p.x < 0 || p.y < 0 || p.x+p.w > W || p.y+p.h > H {
				t.Errorf("tab %d: %d outside", a.Tab, x)
			}
		}
	}
}

func TestDevForBrowser(t *testing.T) {
	d := os.Getenv("DEVDIR")
	if d == "" {
		t.Skip()
	}
	newScript(d)
	s, err := startDev(filepath.Join(d, "resources"), devAddr)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(40 * time.Second)
	s.mu.Lock()
	fmt.Println(s.log)
}

func TestArc(t *testing.T) {
	b570 := Hardware{CPU: "AMD Ryzen 5 7600", GPU: "Intel(R) Arc(TM) B570 Graphics", Cores: 6, Sockets: 1, AVX2: true, VRAM: 10, RAM: 32}
	if brandOf(b570.GPU) != intel || !strings.Contains(b570.advice(""), "Arc support") || b570.advice(`C:\p\versions\vodka-arc\vodka.exe`) != "" {
		t.Fatal(b570.advice(""))
	}
	s := settingsFor(0, true, intel, b570, "")
	if s["upscaler"] != "xess" || s["frame_generator"] != "xess" || s["frame_generation"] != "2x" || s["reflex"] != "" || s["texture_detail"] != "1 level down" || s["upscaler_mode"] != "balanced" {
		t.Fatal(s)
	}
	if s := settingsFor(3, true, intel, b570, ""); s["reflex"] != "" || s["frame_generation"] != "off" {
		t.Fatal(s)
	}
	if gpuRank("Intel(R) UHD Graphics 770", 0) > gpuRank("Intel(R) Arc(TM) A380 Graphics", 6) || gpuRank("Intel(R) Arc(TM) Graphics", 0) > gpuRank("NVIDIA GeForce RTX 4060", 8) || gpuRank("AMD Radeon(TM) Graphics", 0) > gpuRank("Intel(R) Arc(TM) B570 Graphics", 10) {
		t.Fatal("wrong card chosen")
	}
	if (Hardware{AVX2: true, GPU: "Intel(R) UHD Graphics 630"}).advice(`C:\p\versions\vodka-arc\vodka.exe`) == "" {
		t.Fatal("no warning for UHD")
	}
}

func TestVSync(t *testing.T) {
	o := defaultOptions()
	o.VSync = true
	for p, want := range []string{"30", "30", "30", "60"} { // 2x generated frames turn 30 into 60
		if c := frameCap(p, true, o); c != want {
			t.Error(p, c)
		}
	}
	if frameCap(0, false, o) != "60" || frameCap(2, false, o) != "30" {
		t.Error("without generated frames")
	}
	e := "\n" + strings.Join(launchEnv([]string{"LARP_FRAME_RATE=40"}, "/v/vodka.exe", o, frameCap(0, false, o), false), "\n") + "\n"
	if !strings.Contains(e, "\nLARP_VSYNC=1\n") || !strings.Contains(e, "\nLARP_FRAME_RATE=60\n") || strings.Contains(e, "RATE=40") {
		t.Error(e)
	}
}

func TestLimit(t *testing.T) {
	o := Options{Unlock: true, VSync: true}
	for _, want := range []int{30, 60, 120, 240, 260, 260} {
		o.stepLimit(true)
		if o.Limit != want || o.Unlock || o.VSync != (want <= 60) {
			t.Fatal(want, o)
		}
	}
	e := strings.Join(launchEnv(nil, "/v/vodka.exe", o, frameCap(0, false, o), false), "\n") + "\n"
	if !strings.Contains(e, "LARP_FRAME_RATE=260\n") {
		t.Fatal(e)
	}
	for range 9 {
		o.stepLimit(false)
	}
	if o.Limit != 0 || frameCap(0, false, o) != profiles[0].Set["frame_rate"] {
		t.Fatal(o)
	}
}
