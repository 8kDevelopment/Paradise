//go:build check

package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Only in a test build (-tags check): does by itself what a player does, and writes down what happened.
//   Paradise-check.exe --check <folder for Tequila> <minutes of classic> <minutes of native>

type checkUI struct{ window }

var checkFolder string

func (checkUI) PickFolder(string) string { return checkFolder }
func (checkUI) Minimise()                {}
func (checkUI) Restore()                 {}
func (checkUI) Reveal(string)            {}

func init() {
	if len(os.Args) == 3 && os.Args[1] == "--stop" { // ends the game of an earlier test, by its exact path
		for _, p := range []string{filepath.Join(os.Args[2], "native", engineExe), filepath.Join(os.Args[2], engineExe)} {
			if g := findGame(p); g != nil {
				g.kill()
			}
		}
		os.Exit(0)
	}
	if len(os.Args) < 5 || os.Args[1] != "--check" {
		return
	}
	dir := filepath.Join(os.Getenv("LOCALAPPDATA"), "Paradise")
	out := filepath.Join(dir, "check")
	os.RemoveAll(out)
	os.MkdirAll(out, 0o755)
	f, _ := os.Create(filepath.Join(out, "check.txt"))
	t0 := time.Now()
	log := func(s string, a ...any) {
		fmt.Fprintf(f, "%6.1f  %s\r\n", time.Since(t0).Seconds(), fmt.Sprintf(s, a...))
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
		log("window: %v", shot(h, filepath.Join(out, "window.png")))
		pPost.Call(h, 0x10, 0, 0)
		time.Sleep(2 * time.Second)
	}
	checkFolder = os.Args[2]
	os.MkdirAll(checkFolder, 0o755)
	a := newApp(dir, os.Getenv("LOCALAPPDATA"), checkUI{})
	a.hw = detect()
	a.edit(func(c *Config) { c.Boost = false })
	self, _ := os.Executable()
	c := exec.Command(self, "--probe")
	hide(c, false)
	b, err := c.Output()
	log("probe %v %s", err, b)
	a.hw.take(b)
	a.hw.Driver = driverOf(a.hw.GPU)
	log("hardware %+v", a.hw)
	wait := func(what string, limit time.Duration) Status {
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
				return s
			}
		}
		log("  %s: time is over", what)
		return Status{Failed: true}
	}
	log("game chosen: %+v", checkGame(a.conf().Game))
	if e := inspect(a.conf().Engine); !e.OK {
		_, err = engineInstall(a, In{"new": true})
		log("install %v", err)
		if err != nil || wait("install", 15*time.Minute).Failed {
			return
		}
	}
	_, err = getRuntimes(a, In{})
	log("runtimes %v", err)
	if err != nil || wait("runtimes", 20*time.Minute).Failed {
		return
	}
	log("test %v", a.job("test", "Testing", a.test))
	if wait("test", 10*time.Minute).Failed {
		return
	}
	v := a.view()
	log("engine %+v", v.Engine)
	log("verified %s fit %s", v.Verified, v.Fit)
	for _, x := range v.Features {
		log("  feature %d %s: %s", x.OK, x.Name, x.Why)
	}
	for _, x := range v.Checks {
		log("  check %d %s: %s", x.OK, x.Name, x.Text)
	}
	log("native %+v cache %d preset %q", v.Native, v.Cache, v.Active)
	keep := a.conf().Opt
	if len(os.Args) > 5 {
		var min float64
		fmt.Sscan(os.Args[5], &min)
		log("== prepare classic, %v minutes ==", min)
		a.change(nil, Options{"engine": "classic"})
		log("start %v", a.job("shaders", "Preparing shaders", a.ready(a.prepare)))
		for t, n := time.Now(), 0; ; time.Sleep(time.Second) {
			a.mu.Lock()
			s := a.st
			a.mu.Unlock()
			if n++; n%20 == 1 || !s.Active {
				log("  %s %d/%d active %v failed %v | %s", s.Message, s.Done, s.Total, s.Active, s.Failed, strings.Join(a.tail(1), " "))
			}
			if !s.Active {
				break
			}
			if time.Since(t) > time.Duration(min*60)*time.Second {
				a.runner.stop()
				wait("prepare", time.Minute)
				break
			}
		}
		log("prepared %v", a.prepared())
	}
	for i, mode := range []string{"classic", "native"} {
		var min float64
		fmt.Sscan(os.Args[3+i], &min)
		if min == 0 {
			continue
		}
		log("== %s ==", mode)
		log("mode %v", a.change(nil, Options{"engine": mode}))
		if err := a.play(); err != nil {
			log("play: %v", err)
			continue
		}
		last, ran := "", time.Time{}
		for t, n := time.Now(), 0; ; time.Sleep(time.Second) {
			a.mu.Lock()
			s := a.st
			a.mu.Unlock()
			m := s.Phase + " " + s.Message
			if s.Making != nil {
				m = fmt.Sprintf("%s: %s, %s, %d%%, play now %v", s.Phase, s.Making.Step, s.Making.Title, s.Making.Percent, s.Making.CanPlay)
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
			if n++; n%30 == 0 && n <= 1200 {
				log("  load %+v pictures %v", sampleLoad(a.hw), shots(out, fmt.Sprintf("%s-%03d", mode, n), v.Engine.Dir))
			}
			if !ran.IsZero() && time.Since(ran) > time.Duration(min*60)*time.Second || time.Since(t) > 12*time.Minute && s.Making == nil {
				log("  stopping")
				a.runner.stop()
				wait("stop", time.Minute)
				break
			}
		}
		l := a.tail(3000)
		os.WriteFile(filepath.Join(out, mode+".log"), []byte(privacy{os.Getenv("USERPROFILE"), os.Getenv("USERNAME"), os.Getenv("COMPUTERNAME")}.clean(strings.Join(l, "\r\n"))), 0o644)
		time.Sleep(6 * time.Second)
	}
	a.edit(func(c *Config) { c.Opt = keep })
	b, _ = json.MarshalIndent(a.conf(), "", " ")
	log("config %s", b)
}

var shotN atomic.Int32

// shots takes a picture of every window that belongs to a program in Tequila's folder, and of no other.
func shots(out, name, dir string) (n int) {
	cb := syscall.NewCallback(func(h, _ uintptr) uintptr {
		if v, _, _ := u32.NewProc("IsWindowVisible").Call(h); v == 0 {
			return 1
		}
		var pid uint32
		u32.NewProc("GetWindowThreadProcessId").Call(h, uintptr(unsafe.Pointer(&pid)))
		p, err := syscall.OpenProcess(0x1000, false, pid)
		if err != nil {
			return 1
		}
		defer syscall.CloseHandle(p)
		if inside(progOf(p), dir) && shot(h, filepath.Join(out, fmt.Sprintf("%s-%d.png", name, n))) == nil {
			n++
		}
		return 1
	})
	u32.NewProc("EnumWindows").Call(cb, 0)
	return
}

func shot(h uintptr, file string) error {
	w, ht := clientSize(h)
	if w < 50 || ht < 50 {
		return fmt.Errorf("no size")
	}
	g := syscall.NewLazyDLL("gdi32.dll")
	dc, _, _ := u32.NewProc("GetDC").Call(0)
	defer u32.NewProc("ReleaseDC").Call(0, dc)
	m, _, _ := g.NewProc("CreateCompatibleDC").Call(dc)
	defer g.NewProc("DeleteDC").Call(m)
	bi := struct {
		size         uint32
		w, h         int32
		planes, bits uint16
		comp, img    uint32
		xp, yp       int32
		used, imp    uint32
	}{size: 40, w: w, h: -ht, planes: 1, bits: 32}
	var bits uintptr
	bm, _, _ := g.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bm == 0 {
		return fmt.Errorf("no bitmap")
	}
	defer g.NewProc("DeleteObject").Call(bm)
	g.NewProc("SelectObject").Call(m, bm)
	if r, _, _ := u32.NewProc("PrintWindow").Call(h, m, 3); r == 0 {
		return fmt.Errorf("no picture")
	}
	src := unsafe.Slice((*byte)(ptr(bits)), int(w)*int(ht)*4)
	k := max(1, int(w)/1280)
	im := image.NewRGBA(image.Rect(0, 0, int(w)/k, int(ht)/k))
	for y := 0; y < im.Rect.Dy(); y++ {
		for x := 0; x < im.Rect.Dx(); x++ {
			s, d := (y*k*int(w)+x*k)*4, im.PixOffset(x, y)
			im.Pix[d], im.Pix[d+1], im.Pix[d+2], im.Pix[d+3] = src[s+2], src[s+1], src[s], 255
		}
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, im)
}
