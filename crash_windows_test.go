package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// Paradise's own crash is written down, and found at the next start.
func TestOwnCrash(t *testing.T) {
	if d := os.Getenv("PARADISE_TEST_CRASH"); d != "" {
		dataDir = d
		watchSelf()
		go func() { panic("test crash") }()
		time.Sleep(5 * time.Second)
		return
	}
	dataDir = t.TempDir()
	self, _ := os.Executable()
	c := exec.Command(self, "-test.run", "TestOwnCrash")
	c.Env = append(os.Environ(), "PARADISE_TEST_CRASH="+dataDir)
	out, err := c.CombinedOutput()
	if err == nil {
		t.Fatal("it did not crash")
	}
	defer debug.SetCrashOutput(nil, debug.CrashOptions{}) // or the folder can't be removed
	st, serr := os.Stat(ownCrash())
	t.Log(err, serr, st != nil && st.Size() > 0, len(out), strings.Contains(string(out), "test crash"))
	left, at := watchSelf()
	if !strings.Contains(left, "test crash") || !strings.Contains(left, "goroutine") || time.Since(at) > time.Minute {
		t.Fatalf("%v %q", at, left)
	}
	if left, _ := watchSelf(); left != "" {
		t.Fatal("reported twice")
	}
}

func TestWindowsNotes(t *testing.T) {
	start := time.Now()
	all := windowsEvents(time.Now().Add(-30*24*time.Hour), "vodka.exe")
	t.Logf("%d notes in 30 days, %v", len(all), time.Since(start))
	kinds := map[string]int{}
	for _, e := range all {
		kinds[e.Source]++
		if e.At.IsZero() {
			t.Error("no time: ", e)
		}
	}
	t.Log(kinds)
	if m, _, b := windowsVersion(); m < 10 || b < 10000 {
		t.Error(m, b)
	}
}

func TestStillRuns(t *testing.T) {
	me := filepath.Base(os.Args[0])
	if !stillRuns(&Playing{os.Getpid(), time.Now(), me}) || stillRuns(&Playing{os.Getpid(), time.Now(), "vodka.exe"}) {
		t.Fatal("wrong answer about a running program")
	}
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "where.exe"), "cmd")
	c.Run()
	if stillRuns(&Playing{c.Process.Pid, time.Now(), "where.exe"}) {
		t.Fatal("an ended program still runs")
	}
}

// The whole way from a game that ends with a fault to the zip.
func TestFullReport(t *testing.T) {
	dataDir = t.TempDir()
	hw = detect()
	app.Vodka = filepath.Join(dataDir, "vodka.exe")
	app.Game = filepath.Join(dataDir, "game.exe")
	os.WriteFile(app.Vodka, []byte("MZ"), 0o644)
	os.MkdirAll(modsDir(), 0o755)
	os.WriteFile(filepath.Join(modsDir(), "sixm.dll"), []byte("MZ"), 0o644)
	os.WriteFile(filepath.Join(modsDir(), "sixm.log"), []byte("from "+os.Getenv("USERPROFILE")), 0o644)
	os.WriteFile(filepath.Join(dataDir, "paradise.log"), []byte(fault("0xc0000005", "ntdll.dll+0x1", "sixm-1-0.dll+0x2")), 0o644)
	start := time.Now().Add(-time.Minute)
	c := snapshot(whyGame, start)
	c.Code, c.Coded, c.Took = 0xC0000005, true, time.Minute
	c.fill(app.Vodka, modsDir(), nil, start)
	p, err := c.write(reportDir())
	if err != nil {
		t.Fatal(err)
	}
	s := c.Private.clean(c.text())
	if !strings.Contains(s, "mod: sixm.") || !strings.Contains(s, "Graphics card") || len(c.Files) == 0 {
		t.Fatal(s)
	}
	if u := os.Getenv("USERNAME"); len(u) > 3 && strings.Contains(strings.ToLower(s), strings.ToLower(u)) {
		t.Fatal("the name is in the report")
	}
	t.Log(filepath.Base(p), "\n"+s)
}
