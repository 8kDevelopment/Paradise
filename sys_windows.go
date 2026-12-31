package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	u32, k32  = syscall.NewLazyDLL("user32.dll"), syscall.NewLazyDLL("kernel32.dll")
	shell32   = syscall.NewLazyDLL("shell32.dll")
	pShell    = shell32.NewProc("ShellExecuteW")
	pMem      = k32.NewProc("GlobalMemoryStatusEx")
	pTimes    = k32.NewProc("GetSystemTimes")
	pSnap     = k32.NewProc("CreateToolhelp32Snapshot")
	pFirst    = k32.NewProc("Process32FirstW")
	pNext     = k32.NewProc("Process32NextW")
	pFullName = k32.NewProc("QueryFullProcessImageNameW")
)

const (
	noWindow  = 0x08000000
	aboveNorm = 0x8000
	hklm      = syscall.Handle(0x80000002)
	hkcu      = syscall.Handle(0x80000001)
)

func w16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func wstr(p *uint16) string {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

func hide(c *exec.Cmd, boost bool) {
	f := uint32(noWindow)
	if boost {
		f |= aboveNorm
	}
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: f}
}

func killTree(pid int) {
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe"), "/T", "/F", "/PID", strconv.Itoa(pid))
	hide(c, false)
	c.Run()
}

func shell(verb, file, args, dir string) bool {
	r, _, _ := pShell.Call(0, uintptr(unsafe.Pointer(w16(verb))), uintptr(unsafe.Pointer(w16(file))), uintptr(unsafe.Pointer(w16(args))), uintptr(unsafe.Pointer(w16(dir))), 1)
	return r > 32
}

func freeSpace(p string) int64 {
	for p != "" && !isDir(p) && filepath.Dir(p) != p {
		p = filepath.Dir(p)
	}
	var free uint64
	if r, _, _ := k32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(w16(p))), uintptr(unsafe.Pointer(&free)), 0, 0); r == 0 {
		return -1
	}
	return int64(free)
}

// ---- the Native game ----

type gameProc struct {
	h   syscall.Handle
	pid uint32
}

type procEntry struct {
	size, usage, pid uint32
	heap             uintptr
	mod, threads     uint32
	parent           uint32
	pri              int32
	flags            uint32
	name             [260]uint16
}

func progOf(h syscall.Handle) string {
	b := make([]uint16, 1024)
	n := uint32(len(b))
	if r, _, _ := pFullName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(b[:n])
}

// findGame looks for a running program with exactly this path.
func findGame(path string) *gameProc {
	s, _, _ := pSnap.Call(2, 0)
	if s == ^uintptr(0) {
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(s))
	e := procEntry{}
	e.size = uint32(unsafe.Sizeof(e))
	name := filepath.Base(path)
	for r, _, _ := pFirst.Call(s, uintptr(unsafe.Pointer(&e))); r != 0; r, _, _ = pNext.Call(s, uintptr(unsafe.Pointer(&e))) {
		if !strings.EqualFold(syscall.UTF16ToString(e.name[:]), name) {
			continue
		}
		h, err := syscall.OpenProcess(0x1000|0x100000|1, false, e.pid) // query, wait, end
		if err != nil {
			if h, err = syscall.OpenProcess(0x1000|0x100000, false, e.pid); err != nil {
				continue
			}
		}
		if strings.EqualFold(progOf(h), path) {
			return &gameProc{h, e.pid}
		}
		syscall.CloseHandle(h)
	}
	return nil
}

func (g *gameProc) ended() (uint32, bool) {
	if e, _ := syscall.WaitForSingleObject(g.h, 0); e == syscall.WAIT_TIMEOUT {
		return 0, false
	}
	var code uint32
	syscall.GetExitCodeProcess(g.h, &code)
	return code, true
}

func (g *gameProc) kill()  { syscall.TerminateProcess(g.h, 1) }
func (g *gameProc) close() { syscall.CloseHandle(g.h) }

// ---- hardware ----

type memStatus struct {
	size, load uint32
	v          [7]uint64
}

func regRead(root syscall.Handle, path, name string) (kind uint32, data []byte) {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, w16(path), 0, syscall.KEY_READ|0x100, &k) != nil {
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
	kind, b := regRead(hklm, path, name)
	if kind != 1 && kind != 2 || len(b) < 2 {
		return ""
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return strings.TrimSpace(syscall.UTF16ToString(u))
}

func windowsVersion() (uint32, uint32, uint32) {
	v := struct {
		size, major, minor, build, platform uint32
		csd                                 [128]uint16
	}{}
	v.size = uint32(unsafe.Sizeof(v))
	syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v)))
	return v.major, v.minor, v.build
}

// detect reads what Windows already knows. It takes a few milliseconds.
func detect() Hardware {
	h := Hardware{RT: -1, HDR: -1, Bar: -1, CPU: regString(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")}
	n, _, _ := k32.NewProc("GetActiveProcessorCount").Call(0xffff)
	h.Cores = int(n)
	maj, _, build := windowsVersion()
	h.Windows = strconv.Itoa(int(maj))
	if build >= 22000 {
		h.Windows = "11"
	}
	h.Windows += " build " + strconv.Itoa(int(build))
	m := memStatus{}
	m.size = uint32(unsafe.Sizeof(m))
	if r, _, _ := pMem.Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		h.RAM, h.Commit = math.Ceil(float64(m.v[0])/(1<<30)), math.Round(float64(m.v[2])/(1<<30))
	}
	can := k32.NewProc("IsProcessorFeaturePresent")
	r2, _, _ := can.Call(40)
	r5, _, _ := can.Call(41)
	h.AVX2, h.AVX512 = r2 != 0, r5 != 0
	h.Phys, h.Screens = physicalCores(), screens()
	for i := 0; i < 32; i++ {
		p := `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\` + strings.Repeat("0", 4-len(strconv.Itoa(i))) + strconv.Itoa(i)
		name := regString(p, "DriverDesc")
		if name == "" || vendorOf(name) == "" {
			continue
		}
		vram := 0.0
		if _, b := regRead(hklm, p, "HardwareInformation.qwMemorySize"); len(b) >= 8 {
			vram = math.Round(float64(*(*uint64)(unsafe.Pointer(&b[0])))/(1<<30)*10) / 10
		}
		if h.GPU == "" || vram > h.VRAM {
			h.GPU, h.VRAM, h.Driver, h.Vendor = name, vram, regString(p, "DriverVersion"), vendorOf(name)
		}
	}
	return h
}

// physicalCores counts the cores, without the second thread of each.
func physicalCores() (n int) {
	f := k32.NewProc("GetLogicalProcessorInformationEx")
	var size uint32
	f.Call(0, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 || size > 1<<20 {
		return 0
	}
	b := make([]byte, size)
	if r, _, _ := f.Call(0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size))); r == 0 {
		return 0
	}
	for at := 0; at+8 <= int(size); n++ {
		step := int(*(*uint32)(unsafe.Pointer(&b[at+4])))
		if step < 8 {
			break
		}
		at += step
	}
	return
}

type monitorInfo struct {
	size       uint32
	area, work [4]int32
	flags      uint32
}

var (
	monMu   sync.Mutex
	monList []monitorInfo
	monEach = syscall.NewCallback(func(m, dc, rc, _ uintptr) uintptr {
		i := monitorInfo{}
		i.size = uint32(unsafe.Sizeof(i))
		if r, _, _ := u32.NewProc("GetMonitorInfoW").Call(m, uintptr(unsafe.Pointer(&i))); r != 0 {
			monList = append(monList, i)
		}
		return 1
	})
)

// screens lists the monitors in real pixels, in the order Tequila counts them.
func screens() (out []Screen) {
	monMu.Lock()
	defer monMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	aware := u32.NewProc("SetThreadDpiAwarenessContext")
	var was uintptr
	if aware.Find() == nil {
		was, _, _ = aware.Call(^uintptr(3)) // -4: each monitor by itself
	}
	monList = nil
	u32.NewProc("EnumDisplayMonitors").Call(0, 0, monEach, 0)
	if was != 0 {
		aware.Call(was)
	}
	l := monList
	sort.SliceStable(l, func(i, j int) bool {
		if a, b := l[i].flags&1, l[j].flags&1; a != b {
			return a > b
		}
		if l[i].area[0] != l[j].area[0] {
			return l[i].area[0] < l[j].area[0]
		}
		return l[i].area[1] < l[j].area[1]
	})
	for i, m := range l {
		if w, h := int(m.area[2]-m.area[0]), int(m.area[3]-m.area[1]); w > 0 && h > 0 {
			out = append(out, Screen{i + 1, w, h, m.flags&1 != 0})
		}
	}
	return
}

// runningOf tells which of these programs run now.
func runningOf(names ...string) (out []string) {
	s, _, _ := pSnap.Call(2, 0)
	if s == ^uintptr(0) {
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(s))
	e := procEntry{}
	e.size = uint32(unsafe.Sizeof(e))
	for r, _, _ := pFirst.Call(s, uintptr(unsafe.Pointer(&e))); r != 0; r, _, _ = pNext.Call(s, uintptr(unsafe.Pointer(&e))) {
		for _, n := range names {
			if strings.EqualFold(syscall.UTF16ToString(e.name[:]), n) && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	return
}

// driverOf finds the driver version of the card Direct3D named.
func driverOf(gpu string) string {
	for i := 0; i < 32; i++ {
		p := `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\` + strings.Repeat("0", 4-len(strconv.Itoa(i))) + strconv.Itoa(i)
		if regString(p, "DriverDesc") == gpu {
			return regString(p, "DriverVersion")
		}
	}
	return ""
}

type guid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}

// ptr turns an address owned by Windows into a pointer.
func ptr(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) }

// com calls method number n of a COM object.
func com(o uintptr, n int, a ...uintptr) uintptr {
	vt := *(*uintptr)(ptr(o))
	f := *(*uintptr)(ptr(vt + uintptr(n)*8))
	r, _, _ := syscall.SyscallN(f, append([]uintptr{o}, a...)...)
	return r
}

func ok(r uintptr) bool { return int32(r) >= 0 }

// askDirect3D is the whole life of the helper process: the best card, its ray tracing and the HDR of the screen.
func askDirect3D() probe {
	p := probe{RT: -1, HDR: -1, Bar: -1}
	var fac uintptr
	idFac := guid{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	if r, _, _ := syscall.NewLazyDLL("dxgi.dll").NewProc("CreateDXGIFactory1").Call(uintptr(unsafe.Pointer(&idFac)), uintptr(unsafe.Pointer(&fac))); !ok(r) || fac == 0 {
		return p
	}
	idOut6 := guid{0x068346e8, 0xaaec, 0x4b84, [8]byte{0xad, 0xd7, 0x13, 0x7f, 0x51, 0x3f, 0x77, 0xa1}}
	var best uintptr
	most := uint64(0)
	for i := uintptr(0); i < 16; i++ {
		var ad uintptr
		if !ok(com(fac, 12, i, uintptr(unsafe.Pointer(&ad)))) || ad == 0 {
			break
		}
		var d struct {
			name                     [128]uint16
			vendor, device, sub, rev uint32
			vram, sys, shared        uint64
			luid                     uint64
			flags                    uint32
			_                        uint32
		}
		if ok(com(ad, 10, uintptr(unsafe.Pointer(&d)))) && d.flags&2 == 0 && (best == 0 || d.vram > most) {
			best, most = ad, d.vram
			p.GPU, p.Vendor, p.VRAM = syscall.UTF16ToString(d.name[:]), d.vendor, math.Round(float64(d.vram)/(1<<30)*10)/10
		}
		for o := uintptr(0); o < 16; o++ {
			var out, out6 uintptr
			if !ok(com(ad, 7, o, uintptr(unsafe.Pointer(&out)))) || out == 0 {
				break
			}
			if ok(com(out, 0, uintptr(unsafe.Pointer(&idOut6)), uintptr(unsafe.Pointer(&out6)))) && out6 != 0 {
				var x struct {
					name           [32]uint16
					rc             [4]int32
					attached, rot  uint32
					mon            uintptr
					bits, space    uint32
					prim           [8]float32
					min, max, full float32
				}
				if ok(com(out6, 27, uintptr(unsafe.Pointer(&x)))) {
					if p.HDR < 0 {
						p.HDR = 0
					}
					if x.space == 12 {
						p.HDR, p.HDRNit = 1, max(p.HDRNit, int(x.max))
					}
				}
			}
		}
	}
	if best == 0 {
		return p
	}
	idDev := guid{0x189819f1, 0x1db6, 0x4b57, [8]byte{0xbe, 0x54, 0x18, 0x21, 0x33, 0x9b, 0x85, 0xf7}}
	var dev uintptr
	if r, _, _ := syscall.NewLazyDLL("d3d12.dll").NewProc("D3D12CreateDevice").Call(best, 0xb000, uintptr(unsafe.Pointer(&idDev)), uintptr(unsafe.Pointer(&dev))); !ok(r) || dev == 0 {
		return p
	}
	var o5 struct {
		srv        int32
		passes, rt uint32
	}
	if ok(com(dev, 13, 27, uintptr(unsafe.Pointer(&o5)), unsafe.Sizeof(o5))) {
		p.RT = int(o5.rt)
	}
	var o16 struct{ bias, upload int32 }
	if ok(com(dev, 13, 45, uintptr(unsafe.Pointer(&o16)), unsafe.Sizeof(o16))) { // whether the processor sees the card's whole memory
		p.Bar = 0
		if o16.upload != 0 {
			p.Bar = 1
		}
	}
	return p
}
