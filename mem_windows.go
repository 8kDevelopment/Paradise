package main

import (
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

// freeRAM is the memory Windows can give out now, in GB. 0: unknown.
func freeRAM() float64 {
	var m struct {
		size, load                                                     uint32
		total, avail, totalPage, availPage, totalVirt, availVirt, extd uint64
	}
	m.size = uint32(unsafe.Sizeof(m))
	if r, _, _ := pMem.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0
	}
	return float64(m.avail) / (1 << 30)
}

// systemPrograms belong to Windows or to playing, so nobody is told to close them.
var systemPrograms = []string{"explorer", "dwm", "svchost", "memory compression", "registry", "system", "msmpeng", "searchhost", "searchindexer",
	"startmenuexperiencehost", "shellexperiencehost", "textinputhost", "csrss", "lsass", "services", "winlogon", "sihost", "ctfmon", "taskmgr",
	"paradise", "paradisemp", "vodka", "sixm", "fastermp", "steam", "discord", "secure system", "vmmem", "runtimebroker", "applicationframehost"}

// bigPrograms names up to four programs that use 400 MB or more, the largest first.
func bigPrograms() []string {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snap)
	info := k32.NewProc("K32GetProcessMemoryInfo")
	use := map[string]uint64{}
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		n := syscall.UTF16ToString(e.ExeFile[:])
		if len(n) > 4 && strings.EqualFold(n[len(n)-4:], ".exe") {
			n = n[:len(n)-4]
		}
		if slices.Contains(systemPrograms, strings.ToLower(n)) {
			continue
		}
		h, err := syscall.OpenProcess(0x1000, false, e.ProcessID) // only what Task Manager shows
		if err != nil {
			continue
		}
		var c struct {
			cb, faults                                                                  uint32
			peak, now, peakPaged, paged, peakNonPaged, nonPaged, pagefile, peakPagefile uintptr
		}
		c.cb = uint32(unsafe.Sizeof(c))
		if r, _, _ := info.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); r != 0 {
			use[n] += uint64(c.now)
		}
		syscall.CloseHandle(h)
	}
	return largest(use)
}
