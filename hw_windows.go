package main

import (
	"math"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const hklm = syscall.Handle(0x80000002)

func regRead(path, name string) (kind uint32, data []byte) {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(hklm, w16(path), 0, syscall.KEY_READ|0x100, &k) != nil {
		return 0, nil
	}
	defer syscall.RegCloseKey(k)
	var n uint32
	if syscall.RegQueryValueEx(k, w16(name), nil, &kind, nil, &n) != nil || n == 0 || n > 4096 {
		return 0, nil
	}
	data = make([]byte, n)
	if syscall.RegQueryValueEx(k, w16(name), nil, &kind, &data[0], &n) != nil {
		return 0, nil
	}
	return kind, data[:n]
}

func regString(path, name string) string {
	kind, b := regRead(path, name)
	if kind != 1 && kind != 2 || len(b) < 2 {
		return ""
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return strings.TrimSpace(syscall.UTF16ToString(u))
}

type displayDevice struct {
	size  uint32
	name  [32]uint16
	str   [128]uint16
	flags uint32
	id    [128]uint16
	key   [128]uint16
}

func detect() Hardware {
	h := Hardware{CPU: regString(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")}
	r, _, _ := k32.NewProc("IsProcessorFeaturePresent").Call(40)
	h.AVX2 = r != 0
	cores(&h)

	m := memStatus{}
	m.size = uint32(unsafe.Sizeof(m))
	if r, _, _ := pMem.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		h.RAM = math.Ceil(float64(m.v[0]) / (1 << 30))
		h.Commit = float64(m.v[2]) / (1 << 30)
	}
	if kind, b := regRead(`SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`, "PagingFiles"); kind == 7 {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		h.PageFixed = fixedPages(string(utf16.Decode(u)))
	}
	var free uint64
	if r, _, _ := k32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(w16(os.Getenv("SystemDrive")+`\`))), uintptr(unsafe.Pointer(&free)), 0, 0); r != 0 {
		h.Free = float64(free) / (1 << 30)
	}

	// Cards Windows uses right now. Old driver entries stay in the registry, so names must match.
	active := map[string]bool{}
	for i := uintptr(0); i < 32; i++ {
		d := displayDevice{}
		d.size = uint32(unsafe.Sizeof(d))
		if r, _, _ := u32.NewProc("EnumDisplayDevicesW").Call(0, i, uintptr(unsafe.Pointer(&d)), 0); r == 0 {
			break
		}
		active[syscall.UTF16ToString(d.str[:])] = true
	}
	best := -1.0
	for i := 0; i < 32; i++ {
		p := `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\00` + string(rune('0'+i/10)) + string(rune('0'+i%10))
		name := regString(p, "DriverDesc")
		if name == "" || !active[name] || gpuKind(name) == "" {
			continue
		}
		vram := 0.0
		if _, b := regRead(p, "HardwareInformation.qwMemorySize"); len(b) >= 8 {
			vram = math.Round(float64(*(*uint64)(unsafe.Pointer(&b[0]))) / (1 << 30))
		}
		if s := gpuRank(name, vram); s > best {
			best, h.GPU, h.VRAM, h.Driver = s, name, vram, regString(p, "DriverVersion")
		}
	}
	return h
}

// cores counts processor cores, the fast ones among them, and sockets.
func cores(h *Hardware) {
	p := k32.NewProc("GetLogicalProcessorInformationEx")
	info := func(kind uintptr, each func(b []byte)) {
		var n uint32
		p.Call(kind, 0, uintptr(unsafe.Pointer(&n)))
		if n == 0 {
			return
		}
		buf := make([]uint64, n/8+1) // aligned
		if r, _, _ := p.Call(kind, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
			return
		}
		b := unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), n)
		for len(b) >= 48 {
			size := *(*uint32)(unsafe.Pointer(&b[4]))
			if size < 48 || int(size) > len(b) {
				return
			}
			each(b[:size])
			b = b[size:]
		}
	}
	class := map[byte]int{}
	info(0, func(b []byte) { h.Cores++; class[b[9]]++ })
	if len(class) > 1 {
		top := byte(0)
		for c := range class {
			top = max(top, c)
		}
		h.Fast = class[top]
	}
	// The first socket's processors, when each socket fits in one group.
	info(3, func(b []byte) {
		h.Sockets++
		groups := *(*uint16)(unsafe.Pointer(&b[30]))
		mask, group := *(*uint64)(unsafe.Pointer(&b[32])), *(*uint16)(unsafe.Pointer(&b[40]))
		if h.Sockets == 1 && groups == 1 && group == 0 {
			h.Socket0 = uintptr(mask)
		} else if group != 0 || groups > 1 {
			h.Socket0 = 0
		}
	})
}

// keepSocket holds the game on one processor of a two-socket board, where memory is nearest.
func keepSocket(pid uint32) {
	if hw.Sockets < 2 || hw.Socket0 == 0 || hw.Cores/hw.Sockets < 6 {
		return
	}
	if p, err := syscall.OpenProcess(0x0600, false, pid); err == nil {
		k32.NewProc("SetProcessAffinityMask").Call(uintptr(p), hw.Socket0)
		syscall.CloseHandle(p)
	}
}

// trim gives memory back to Windows while Paradise is minimised.
func trim() {
	debug.FreeOSMemory()
	me, _ := syscall.GetCurrentProcess()
	k32.NewProc("SetProcessWorkingSetSize").Call(uintptr(me), ^uintptr(0), ^uintptr(0))
}

// ---- GPU load for Radeon and Intel, from Windows' own counters ----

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

func wstr(p *uint16) string {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

func samplePDH() {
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
		app.GPU = 0
		for _, v := range engines {
			app.GPU = max(app.GPU, min(100, v))
		}
	}
	if pdhMem != 0 && hw.VRAM > 0 {
		used := map[string]float64{}
		pdhValues(pdhMem, func(n string, v float64) { used[adapterRe.FindString(n)] += v })
		most := 0.0 // the gaming card is the one in use
		for _, v := range used {
			most = max(most, v)
		}
		if len(used) > 0 {
			app.VRAM = min(100, most/(1<<30)/hw.VRAM*100)
		}
	}
}
