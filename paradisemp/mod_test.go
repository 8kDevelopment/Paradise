package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMod(t *testing.T) {
	d := t.TempDir()
	put := func(n, s string, at time.Time) {
		p := filepath.Join(d, n)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, at, at)
	}
	if m := readMod(d); m != (ModInfo{}) {
		t.Fatal(m)
	}
	then := time.Date(2026, 12, 26, 21, 0, 0, 0, time.UTC)
	old, now := "MZ"+string(modOldHome), "MZ"+string(modOldHome)+"x"+string(modNewHome)
	put("sixm.dll", old, then)
	if m := readMod(d); !m.Stuck || m.Build != 0 || !strings.Contains(m.old(`D:\e`), "an old build") || m.differs(212, `D:\e`) == "" || m.differs(0, "") != "" {
		t.Fatal(m)
	}
	long := strings.Repeat("x", 100<<10) + "\n"
	put("sixm-host.log", "2026-12-25T14:55:51.789881Z  INFO yours is build 111.\n"+long+"2026-12-27T14:55:51.789881Z  INFO mod: [sixm] net: refused: This server runs SixM build 212, yours is build 197. Everyone\n", then)
	m := readMod(d)
	if m.Build != 197 || !strings.Contains(m.differs(212, `D:\e`), "build 212 and your game has build 197") || m.differs(197, "") != "" {
		t.Fatal(m)
	}
	put("sixm.dll", now, then.Add(48*time.Hour)) // another file since then: the log's build is not its build
	if m := readMod(d); m != (ModInfo{}) || m.old("") != "" || m.differs(212, "") != "" {
		t.Fatal(m)
	}
	put(".sixm-launcher-state.json", `{"build":212,"sha256":"`+fmt.Sprintf("%x", sha256.Sum256([]byte(now)))+`"}`, then)
	if m := readMod(d); m != (ModInfo{Build: 212}) || m.differs(212, "") != "" || !strings.Contains(m.differs(213, ""), "by itself") {
		t.Fatal(m)
	}
	put("sixm.dll", now+"y", then) // the note is about another file
	if m := readMod(d); m.Build == 212 {
		t.Fatal(m)
	}
	for s, want := range map[string]int{
		"14:01:07 builds: same_build=true: only FasterMP build 212 gets in, a game on another build changes to it by itself": 212,
		"14:01:07 builds: same_build=false min_build=198":                                                                    0} {
		if n := number(runsRE, s); n != want {
			t.Fatal(s, n)
		}
	}
	if !readyRE.MatchString("09:01:28 14:01:28 resources: 47 started in 20.8 s on 8 threads") {
		t.Fatal("ready line")
	}
}

// TestModFile reads a real mod file. Set MODFILE to its folder.
func TestModFile(t *testing.T) {
	if d := os.Getenv("MODFILE"); d != "" {
		m := readMod(d)
		t.Logf("%+v %q %q", m, m.old(`D:\vodka-win64`), m.differs(212, `D:\vodka-win64`))
	}
}

func TestLocalServer(t *testing.T) {
	r := &run{port: 30120, invite: "sixm-ab12-cd34-ef56", alive: true, build: 212}
	h := newHost(t.TempDir())
	h.runs["a"] = r
	for s, want := range map[string]int{"SIXM-ab12-cd34-ef56": 212, "127.0.0.1:30120": 212, "localhost:30120": 212, "[::1]:30120": 212, "127.0.0.1:30121": 0, "a.com:30120": 0, "sixm-aaaa-cd34-ef56": 0, "": 0} {
		if n := h.buildAt(s); n != want {
			t.Fatal(s, n)
		}
	}
	r.alive = false
	if h.buildAt("127.0.0.1:30120") != 0 {
		t.Fatal("a stopped server counts")
	}
}
