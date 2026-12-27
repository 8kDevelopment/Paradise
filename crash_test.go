package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const goodEnd = "x\n2026-12-27T10:10:07.387049Z  INFO larp_hle::modules::lifecycle: title: suspending (window closed) routines=2\n2026-12-27T10:10:08.490321Z  INFO larp_hle::modules::lifecycle: title: calling TerminateProcess wine=false\n"

func fault(code, at string, frames ...string) string {
	s := "2026-12-27T10:00:00.1Z  INFO before\nlarp: unhandled exception " + code + " at " + at + " (read 0x0: free)\n  rax 0x1\n"
	for i, f := range frames {
		s += fmt.Sprintf("  #%-2d %s\n", i, f)
	}
	return s
}

func TestCrashed(t *testing.T) {
	bad := fault("0xc0000005", "vodka.exe+0x12")
	for _, x := range []struct {
		code uint32
		log  string
		want bool
	}{{0, goodEnd, false}, {1, goodEnd, false}, {0, "", false}, {1, "", true}, {0xC0000005, bad, true}, {0, bad, true}, {0xC0000005, goodEnd + bad, true},
		{0, "larp: repeated first-chance exception 0xc0000005 at a.dll+0x1 seen 9 times\n", false}} {
		if crashed(x.code, x.log) != x.want {
			t.Error(x.code, x.log)
		}
	}
}

func TestCause(t *testing.T) {
	for want, c := range map[string]Crash{
		"mod: sixm.":           {Log: fault("0xc0000005", "ntdll.dll+0x1", "ntdll.dll+0x1", "sixm-25884-0.dll+0x14053ba"), Mods: []string{"six", "sixm", "vise"}},
		"driver (nvwgf2umx":    {Log: fault("0xc0000005", "nvwgf2umx.dll+0x460b97")},
		"frame generation":     {Log: fault("0xc0000005", "sl.dlss_g.dll+0x4")},
		"driver stopped":       {Code: 0xC0000005, Events: []event{{Source: "Display", ID: 4101}}},
		"out of memory":        {Code: 1, Events: []event{{Source: "Microsoft-Windows-Resource-Exhaustion-Detector", ID: 2004}}},
		"internal error":       {Code: 101, Log: "larp: panic on thread Some(\"x\"): boom\n"},
		"closed by force":      {Code: 1, Log: "all fine\n"},
		"in game.dll":          {Code: 0xC0000005, Events: []event{{Source: "Application Error", ID: 1000, Data: []string{"vodka.exe", "1", "2", "game.dll"}}}},
		"not clear yet":        {Code: 0xC0000005},
		"damaged or not compl": {Code: 1, Log: "Error: malformed image: Unknown file magic"},
		"Paradise itself":      {Why: whyApp},
		"No crash was found":   {Why: whyAsked, Log: goodEnd},
		"RivaTuner":            {Log: fault("0xc0000005", "RTSSHooks64.dll+0x4")},
		"Windows stopped":      {Why: whyPC, Events: []event{{Source: "Microsoft-Windows-Kernel-Power", ID: 41}}},
	} {
		if got, try := c.cause(); !strings.Contains(got, want) || try == "" {
			t.Errorf("want %q, got %q", want, got)
		}
	}
}

func TestPrivate(t *testing.T) {
	p := privacy{`C:\Users\Jane O'Dow Smith`, "Jane O'Dow Smith", "JANES-PC"}
	in := `dir=C:\Users\Jane O'Dow Smith\AppData "c:\\users\\jane o'dow smith\\x" file:///C:/Users/Jane%20X/y user "jane o'dow smith" on JANES-PC S-1-5-21-11-22-33-1001 ` +
		`connect 81.22.33.44:30120 peer=81.22.33.45 local 127.0.0.1:80 [2a02:1:2::9]:30120 sixm-ab12-cd34-ef56 me.x@mail.co.uk mysql://root:hunter2@db/x password = "hunter2" token=hunter2 ` +
		`driver="32.0.16.2147" build 1.0.2.1 thread sixm-25884-0.dll+0x1 D:\Games\vodka.exe` + "\x1b[32mgreen\x1b[0m"
	got := p.clean(in)
	for _, bad := range []string{"jane", "Smith", "81.22", "2a02", "ab12", "mail.co", "hunter2", "11-22-33", "\x1b"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(bad)) {
			t.Errorf("%q is still in %s", bad, got)
		}
	}
	for _, good := range []string{`C:\Users\PLAYER\AppData`, "127.0.0.1:80", "32.0.16.2147", "1.0.2.1", "sixm-25884-0.dll+0x1", `D:\Games\vodka.exe`, "green", "IP:30120"} {
		if !strings.Contains(got, good) {
			t.Errorf("%q is missing in %s", good, got)
		}
	}
	if s := (privacy{`C:\Users\Al`, "Al", "PC"}).clean(`Al C:\Users\Al\x all calls PC`); s != `Al C:\Users\PLAYER\x all calls PC` {
		t.Error(s)
	}
}

func TestReport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Crash reports")
	log := goodEnd + strings.Repeat("2026-12-27T10:00:00Z ERROR gpu: out of memory 12\n", 5) + fault("0xc0000005", `C:\Users\Jane\mods\sixm-9-0.dll+0x5`, "vodka.exe+0x1")
	c := Crash{Why: whyGame, Code: 0xC0000005, Coded: true, Took: 95 * time.Second, At: time.Now(), Log: log, Mods: []string{"sixm"}, Facts: [][2]string{{"Memory", "32 GB"}},
		Events: []event{{Source: "Display", ID: 4101, At: time.Now(), Data: []string{"nvlddmkm"}}}, Files: []extra{{"engine settings 1.txt", "a=1\r\nb=2\n"}, {"empty.txt", ""}}}
	p, err := c.write(dir)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		got[f.Name] = string(b)
	}
	z.Close()
	if len(got) != 3 || got["engine settings 1.txt"] != "a=1\r\nb=2\r\n" || strings.Contains(got["game log.txt"], "Jane") {
		t.Fatal(got)
	}
	for _, s := range []string{"mod: sixm.", "0xC0000005", "1m35s", "32 GB", "Display 4101", "(5 times)", "#0  vodka.exe+0x1"} {
		if !strings.Contains(got["report.txt"], s) {
			t.Errorf("%q is missing in\n%s", s, got["report.txt"])
		}
	}
	for i := 0; i < keepReports+5; i++ {
		if p, err = c.write(dir); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := os.ReadDir(dir)
	if len(l) != keepReports || !isFile(p) {
		t.Fatal(len(l))
	}
}

func TestEvents(t *testing.T) {
	x := func(src string, id int, data ...string) string {
		return fmt.Sprintf(`<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='%s'/><EventID Qualifiers='0'>%d</EventID><Level>2</Level><TimeCreated SystemTime='2026-12-27T10:00:00.1234567Z'/><Computer>JANES-PC</Computer></System><EventData><Data>%s</Data></EventData></Event>`, src, id, strings.Join(data, "</Data><Data Name='x'>"))
	}
	got := parseEvents([]byte(x("Application Error", 1000, "vodka.exe", "0.9", "1", "nvwgf2umx.dll")+x("Application Error", 1000, "other.exe")+"\r\n"+x("Display", 4101, "nvlddmkm")+
		x("Service Control Manager", 7000, "secret")+x("Microsoft-Windows-Kernel-Power", 41)+x("Microsoft-Windows-Kernel-Power", 172)+x("Microsoft-Windows-Resource-Exhaustion-Detector", 2004, "chrome.exe")), "vodka.exe", "Paradise.exe")
	s := fmt.Sprint(got)
	if len(got) != 4 || got[0].Data[3] != "nvwgf2umx.dll" || got[0].At.IsZero() || strings.Contains(s, "chrome") || strings.Contains(s, "JANES") || strings.Contains(s, "other") {
		t.Fatal(s)
	}
	if parseEvents([]byte("Access is denied.")) != nil && len(parseEvents([]byte("Access is denied."))) > 0 {
		t.Fatal("made up an event")
	}
}

func TestChangedSetting(t *testing.T) {
	line := "settings       given at once to the title's settings manager (thread 9720): shadow_particle_shadows=on\n"
	crash := "larp: first-chance exception 0xc0000005 at larp-image-b99f876b74d4a77f.dll+0x7b5799 (read 0x8: nothing mapped there)\n  #0  larp-image-b99f876b74d4a77f.dll+0x7b5799\nlarp: unhandled exception 0xc0000005 at larp-image-b99f876b74d4a77f.dll+0x7b5799 (read 0x8: nothing mapped there)\n"
	c := Crash{Why: whyGame, Code: 0xC0000005, Log: "x\n" + line + crash}
	if w, try := c.cause(); !strings.Contains(w, "Particle shadows (set to on)") || try == "" {
		t.Fatal(w)
	}
	c.Log = line + strings.Repeat("frame\n", 9) + crash
	if w, _ := c.cause(); strings.Contains(w, "Particle") {
		t.Fatal("blamed an old change", w)
	}
}

// TestRealLog reads a player's log. Set GAMELOG to it.
func TestRealLog(t *testing.T) {
	if p := os.Getenv("GAMELOG"); p != "" {
		b, _ := os.ReadFile(p)
		c := Crash{Why: whyGame, Code: 0xC0000005, Log: string(b)}
		w, try := c.cause()
		t.Log(w, "|", try)
	}
}
