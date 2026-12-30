package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// sampleLoad measures the PC for the bars on the Home page. The page asks only while it is seen.
var meter struct {
	sync.Mutex
	idle, total uint64
	nvml        *syscall.LazyDLL
	dev         uintptr
	tried       bool
}

func sampleLoad(h Hardware) Load {
	meter.Lock()
	defer meter.Unlock()
	l := Load{-1, -1, -1, -1}
	var idle, kern, user syscall.Filetime
	pTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kern)), uintptr(unsafe.Pointer(&user)))
	q := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	i, t := q(idle), q(kern)+q(user) // kernel time includes idle time
	if meter.total != 0 && t > meter.total {
		l.CPU = 100 * (1 - float64(i-meter.idle)/float64(t-meter.total))
	}
	meter.idle, meter.total = i, t
	m := memStatus{}
	m.size = uint32(unsafe.Sizeof(m))
	pMem.Call(uintptr(unsafe.Pointer(&m)))
	l.RAM = float64(m.load)
	if !meter.tried {
		meter.tried = true
		nvmlStart()
	}
	if meter.nvml != nil {
		var u [2]uint32
		if r, _, _ := meter.nvml.NewProc("nvmlDeviceGetUtilizationRates").Call(meter.dev, uintptr(unsafe.Pointer(&u))); uint32(r) == 0 {
			l.GPU = float64(u[0])
		}
		var v [3]uint64
		if r, _, _ := meter.nvml.NewProc("nvmlDeviceGetMemoryInfo").Call(meter.dev, uintptr(unsafe.Pointer(&v))); uint32(r) == 0 && v[0] > 0 {
			l.VRAM = 100 * float64(v[2]) / float64(v[0])
		}
	} else {
		samplePDH(&l, h.VRAM)
	}
	return l
}

func nvmlStart() {
	d := syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "nvml.dll"))
	for _, n := range []string{"nvmlInit_v2", "nvmlDeviceGetHandleByIndex_v2", "nvmlDeviceGetUtilizationRates", "nvmlDeviceGetMemoryInfo"} {
		if d.NewProc(n).Find() != nil {
			return
		}
	}
	if r, _, _ := d.NewProc("nvmlInit_v2").Call(); uint32(r) != 0 {
		return
	}
	var h uintptr
	if r, _, _ := d.NewProc("nvmlDeviceGetHandleByIndex_v2").Call(0, uintptr(unsafe.Pointer(&h))); uint32(r) == 0 {
		meter.dev, meter.nvml = h, d
	}
}

var (
	pdh       = syscall.NewLazyDLL("pdh.dll")
	pdhQuery  uintptr
	pdhLoad   uintptr
	pdhMem    uintptr
	pdhTried  bool
	engineRe  = regexp.MustCompile(`(luid_\w+_phys_\d+_eng_\d+)_engtype_`)
	adapterRe = regexp.MustCompile(`luid_\w+_phys_\d+`)
)

type pdhItem struct {
	name   *uint16
	status uint32
	_      uint32
	val    float64
}

func pdhValues(c uintptr, each func(string, float64)) {
	var size, n uint32
	f := pdh.NewProc("PdhGetFormattedCounterArrayW")
	if r, _, _ := f.Call(c, 0x200, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), 0); uint32(r) != 0x800007D2 || size == 0 {
		return
	}
	size += 4096
	buf := make([]uint64, size/8+1)
	if r, _, _ := f.Call(c, 0x200, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return
	}
	for _, it := range unsafe.Slice((*pdhItem)(unsafe.Pointer(&buf[0])), n) {
		if it.status <= 1 && it.name != nil {
			each(wstr(it.name), it.val)
		}
	}
}

func samplePDH(l *Load, vram float64) {
	if !pdhTried {
		pdhTried = true
		if pdh.NewProc("PdhAddEnglishCounterW").Find() != nil {
			return
		}
		if r, _, _ := pdh.NewProc("PdhOpenQueryW").Call(0, 0, uintptr(unsafe.Pointer(&pdhQuery))); r != 0 {
			pdhQuery = 0
			return
		}
		add := pdh.NewProc("PdhAddEnglishCounterW")
		add.Call(pdhQuery, uintptr(unsafe.Pointer(w16(`\GPU Engine(*)\Utilization Percentage`))), 0, uintptr(unsafe.Pointer(&pdhLoad)))
		add.Call(pdhQuery, uintptr(unsafe.Pointer(w16(`\GPU Adapter Memory(*)\Dedicated Usage`))), 0, uintptr(unsafe.Pointer(&pdhMem)))
	}
	if pdhQuery == 0 || pdhLoad == 0 {
		return
	}
	if r, _, _ := pdh.NewProc("PdhCollectQueryData").Call(pdhQuery); r != 0 {
		return
	}
	engines := map[string]float64{}
	pdhValues(pdhLoad, func(n string, v float64) {
		if m := engineRe.FindStringSubmatch(n); m != nil {
			engines[m[1]] += v
		}
	})
	if len(engines) > 0 {
		l.GPU = 0
		for _, v := range engines {
			l.GPU = max(l.GPU, min(100, v))
		}
	}
	if pdhMem != 0 && vram > 0 {
		used := map[string]float64{}
		pdhValues(pdhMem, func(n string, v float64) { used[adapterRe.FindString(n)] += v })
		most := 0.0 // the gaming card is the one in use
		for _, v := range used {
			most = max(most, v)
		}
		if len(used) > 0 {
			l.VRAM = min(100, most/(1<<30)/vram*100)
		}
	}
}

// windowsEvents asks Windows for its notes since a moment. It takes a second at most and needs no rights.
func windowsEvents(since time.Time) []event {
	ms := time.Since(since).Milliseconds() + 5000
	when := fmt.Sprintf("TimeCreated[timediff(@SystemTime) <= %d]", ms)
	var out []event
	for _, q := range [][2]string{
		{"Application", "*[System[(Provider[@Name='Application Error'] or Provider[@Name='Application Hang']) and " + when + "]]"},
		{"System", "*[System[(Level=1 or Level=2 or Level=3) and " + when + "]]"},
	} {
		c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "wevtutil.exe"), "qe", q[0], "/q:"+q[1], "/c:300", "/rd:true", "/f:xml")
		c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow}
		t := time.AfterFunc(15*time.Second, func() {
			if c.Process != nil {
				c.Process.Kill()
			}
		})
		b, _ := c.Output()
		t.Stop()
		out = append(out, parseEvents(b, engineExe, "Paradise.exe")...)
	}
	return out
}

// watchSelf keeps what Go prints when Paradise crashes. It returns what the last crash left.
func watchSelf(dir string) (left string, at time.Time) {
	own := filepath.Join(dir, "launcher-crash.txt")
	os.MkdirAll(dir, 0o755)
	if left = strings.TrimSpace(tailOf(own, 512<<10)); left != "" {
		at = time.Now()
		if st, err := os.Stat(own); err == nil {
			at = st.ModTime()
		}
	}
	os.Truncate(own, 0) // not renamed or removed: a virus scanner or another Paradise may have it open
	if f, err := os.OpenFile(own, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		debug.SetCrashOutput(f, debug.CrashOptions{})
		f.Close()
	}
	return
}

// lookBack runs once at the start: did Paradise crash, or did the PC stop during a game?
func (a *App) lookBack(left string, at time.Time) {
	var p Playing
	b, err := os.ReadFile(playingFile(a.dir))
	was := err == nil && json.Unmarshal(b, &p) == nil && !p.Start.IsZero()
	if a.idle() == nil {
		os.Remove(playingFile(a.dir))
	} else {
		was = false // the game was started just now
	}
	if left != "" {
		os.WriteFile(filepath.Join(a.dir, "last-launcher-crash.txt"), []byte(left), 0o644)
		a.tell(true, "Paradise crashed the last time.", "Press Save crash report in Engine, Diagnostics, and send it.")
		return
	}
	if !was || findGame(filepath.Join(a.conf().Engine, "native", engineExe)) != nil || findGame(filepath.Join(a.conf().Engine, engineExe)) != nil {
		return
	}
	for _, e := range windowsEvents(p.Start) {
		s := strings.ToLower(e.Source)
		if strings.HasSuffix(s, "kernel-power") || strings.HasSuffix(s, "systemerrorreporting") {
			if _, err := a.report(whyPC, "Windows stopped or restarted, so the game had no chance to say why.", "Update the graphics driver and check the PC for heat. An overclock can cause this too.", 0, p.Start); err == nil {
				a.tell(true, "The PC stopped while the game was running.", "Paradise saved a crash report. Check the PC for heat, and remove any overclock.")
			}
			return
		}
	}
}
