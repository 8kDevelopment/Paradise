//go:build check

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

// Only in a test build: updates the connected Tequila, goes back and forward again, and starts the game.
//   Paradise-check.exe --check2 <tequila-win64.zip> <minutes of native> <minutes of classic>

func prints(dirs ...string) map[string]string {
	m := map[string]string{}
	for _, d := range dirs {
		filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() {
				if b, err := os.ReadFile(p); err == nil {
					s := sha256.Sum256(b)
					m[p] = hex.EncodeToString(s[:8])
				}
			}
			return nil
		})
	}
	return m
}

func init() {
	if len(os.Args) != 5 || os.Args[1] != "--check2" {
		return
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Paradise")
	out := filepath.Join(dir, "check")
	os.RemoveAll(out)
	os.MkdirAll(out, 0o755)
	f, _ := os.Create(filepath.Join(out, "check.txt"))
	clean := privacy{os.Getenv("USERPROFILE"), os.Getenv("USERNAME"), os.Getenv("COMPUTERNAME")}
	t0 := time.Now()
	log := func(s string, a ...any) {
		fmt.Fprintf(f, "%6.1f  %s\r\n", time.Since(t0).Seconds(), clean.clean(fmt.Sprintf(s, a...)))
		f.Sync()
	}
	defer func() {
		if r := recover(); r != nil {
			log("PANIC %v", r)
		}
		log("END")
		os.Exit(0)
	}()
	log("version %s", appVersion)
	if h, _, _ := pFind.Call(uintptr(unsafe.Pointer(w16(className))), 0); h != 0 {
		log("Paradise is open: closing its window")
		pPost.Call(h, 0x10, 0, 0)
		time.Sleep(3 * time.Second)
	}
	a := newApp(dir, os.Getenv("LOCALAPPDATA"), checkUI{})
	before, _ := json.Marshal(a.conf())
	log("config before %s", before)
	ini := iniPath(a.data())
	iniText, _ := os.ReadFile(ini)
	mods := filepath.Join(os.Getenv("LOCALAPPDATA"), "larp", "mods-data")
	first1 := prints(a.saves(), mods)
	log("saves and mod data: %d files, settings.ini %d bytes", len(first1), len(iniText))
	compare := func(when string) {
		now := prints(a.saves(), mods)
		bad := 0
		for p, s := range first1 {
			if now[p] != s {
				bad++
				log("  CHANGED %s: %s", when, p)
			}
		}
		b, _ := os.ReadFile(ini)
		log("saves and mod data %s: %d files, %d changed or gone, settings.ini same %v", when, len(now), bad, string(b) == string(iniText))
	}
	a.hw = detect()
	a.hw.Driver = driverOf(a.hw.GPU)
	eng := a.conf().Engine
	say := func(string, int64, int64) {}
	log("engine before %+v", inspect(eng))
	sha, err := fileSHA(os.Args[2])
	log("zip %s %v official %v", sha, err, sha == known.Zip)
	s, err := a.putEngine(os.Args[2], sha, known.Version, eng, say)
	log("update: %s | %v", s, err)
	if err != nil {
		return
	}
	full := func(what string) {
		v := verify(eng, look(eng), nil)
		log("%s: %s %s, all files checked: official %s", what, look(eng).Version, look(eng).Build, v.Official)
	}
	full("after the update")
	compare("after the update")
	var ini2 []byte
	ini2, _ = os.ReadFile(ini)
	os.WriteFile(filepath.Join(out, "settings-before.txt"), iniText, 0o644)
	os.WriteFile(filepath.Join(out, "settings-after.txt"), ini2, 0o644)
	for _, x := range []string{"back", "forward"} {
		l := rollbacks(eng)
		if len(l) == 0 {
			log("%s: nothing kept", x)
			return
		}
		_, err := engineBack(a, In{"build": l[0].Build})
		log("%s to %s %v", x, l[0].Version, err)
		wait2(a, log, x, 10*time.Minute)
		full(x)
	}
	compare("after going back and forward")
	if m := missing(eng, a.hard()); len(m) > 0 {
		log("runtime files missing: %v", m)
		_, err = getRuntimes(a, In{})
		log("runtimes %v", err)
		wait2(a, log, "runtimes", 20*time.Minute)
	}
	a.job("test", "Testing", a.test)
	wait2(a, log, "test", 10*time.Minute)
	v := a.view()
	log("hardware %+v", a.hard())
	for _, x := range v.Features {
		log("  feature %d %s: %s", x.OK, x.Name, x.Why)
	}
	for _, x := range v.Checks {
		log("  check %d %s: %s", x.OK, x.Name, x.Text)
	}
	log("size %s native %+v", v.Out, v.Native)
	after, _ := json.Marshal(a.conf())
	log("config after %s", after)
	keep := a.conf().Opt
	for i, mode := range []string{"native", "classic"} {
		var min float64
		fmt.Sscan(os.Args[3+i], &min)
		if min == 0 {
			continue
		}
		log("== %s ==", mode)
		log("mode %v", a.change(nil, Options{"engine": mode}))
		if err := a.start("", false); err != nil {
			log("start: %v", err)
			continue
		}
		last, left, ran := "", -1, time.Time{}
		for t, n := time.Now(), 0; ; time.Sleep(time.Second) {
			a.mu.Lock()
			s := a.st
			a.mu.Unlock()
			m := s.Phase + " " + s.Message
			if s.Making != nil {
				m = fmt.Sprintf("%s: %s, %s, %d%%", s.Phase, s.Making.Step, s.Making.Title, s.Making.Percent)
			}
			if m != last {
				last = m
				log("  %s", m)
			}
			if !s.Active {
				log("  ended failed=%v %s | %s", s.Failed, s.Message, s.Hint)
				break
			}
			if s.Phase == "running" && ran.IsZero() {
				ran = time.Now()
			}
			if n++; n%60 == 0 {
				if left != s.Left {
					left = s.Left
					log("  shaders left %d", left)
				}
				log("  load %+v pictures %v", sampleLoad(a.hw), shots(out, fmt.Sprintf("%s-%04d", mode, n), eng))
			}
			if !ran.IsZero() && time.Since(ran) > time.Duration(min*60)*time.Second || time.Since(t) > 60*time.Minute {
				log("  stopping")
				a.runner.stop()
				wait2(a, log, "stop", time.Minute)
				break
			}
		}
		os.WriteFile(filepath.Join(out, mode+".log"), []byte(clean.clean(strings.Join(a.tail(4000), "\r\n"))), 0o644)
		time.Sleep(6 * time.Second)
	}
	a.edit(func(c *Config) { c.Opt = keep })
	compare("at the end")
}

func wait2(a *App, log func(string, ...any), what string, limit time.Duration) {
	last := ""
	for t := time.Now(); time.Since(t) < limit; time.Sleep(200 * time.Millisecond) {
		a.mu.Lock()
		s, n := a.st, a.note
		a.mu.Unlock()
		if s.Message != last {
			last = s.Message
			log("  %s: %s", what, s.Message)
		}
		if !s.Active {
			log("  %s done: failed=%v %s | %s", what, s.Failed, n.Text, n.Hint)
			return
		}
	}
	log("  %s: time is over", what)
}
