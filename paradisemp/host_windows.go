package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	k32     = syscall.NewLazyDLL("kernel32.dll")
	jobOnce sync.Once
	job     uintptr
	ctrlMu  sync.Mutex
)

// hide gives a server its own console without a window, so Ctrl+C can reach it later.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// tie ends the server if ParadiseMP is killed, so none keeps running where nobody can stop it.
func tie(p *os.Process) {
	jobOnce.Do(func() {
		h, _, _ := k32.NewProc("CreateJobObjectW").Call(0, 0)
		if h == 0 {
			return
		}
		var info struct {
			PerProcess, PerJob int64
			Flags              uint32
			_                  uint32
			MinSet, MaxSet     uintptr
			Active             uint32
			_                  uint32
			Affinity           uintptr
			Priority, Sched    uint32
			IO                 [6]uint64
			Mem                [4]uintptr
		}
		info.Flags = 0x2000 // KILL_ON_JOB_CLOSE
		if r, _, _ := k32.NewProc("SetInformationJobObject").Call(h, 9, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); r != 0 {
			job = h
		}
	})
	if job == 0 {
		return
	}
	if h, err := syscall.OpenProcess(0x0101, false, uint32(p.Pid)); err == nil { // SET_QUOTA | TERMINATE
		k32.NewProc("AssignProcessToJobObject").Call(job, uintptr(h))
		syscall.CloseHandle(h)
	}
}

// priority sets how soon a server gets the processor. It also tells Windows 11 not to slow it down for
// having no window, and to keep its short waits short.
func priority(pid int, class uintptr) {
	h, err := syscall.OpenProcess(0x1200, false, uint32(pid)) // SET_INFORMATION | QUERY_LIMITED_INFORMATION
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	buf, n := make([]uint16, 1024), uint32(1024)
	if r, _, _ := k32.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 ||
		!strings.EqualFold(filepath.Base(syscall.UTF16ToString(buf[:n])), serverExe) {
		return // a helper of the server, or another program that got the number since
	}
	k32.NewProc("SetPriorityClass").Call(uintptr(h), class)
	if set := k32.NewProc("SetProcessInformation"); set.Find() == nil { // PROCESS_POWER_THROTTLING_STATE
		s := [3]uint32{1, 0x5, 0}
		if r, _, _ := set.Call(uintptr(h), 4, uintptr(unsafe.Pointer(&s)), 12); r == 0 { // Windows 10 does not know the timer part
			s[1] = 1
			set.Call(uintptr(h), 4, uintptr(unsafe.Pointer(&s)), 12)
		}
	}
}

// Paradise starts the game above normal. A server at normal then waits for the game on a small processor,
// and stops its own scripts for taking too long. While it loads it is as important as the game, and once it
// runs it goes first: from then on it needs very little.
const (
	aboveNormal = 0x8000
	high        = 0x80
)

func ease(pid int) {
	me, _, _ := k32.NewProc("GetCurrentProcess").Call()
	k32.NewProc("SetPriorityClass").Call(me, aboveNormal) // ParadiseMP reads the server's console, which must not fill up
	priority(pid, aboveNormal)
}

func quicken(pid int) {
	priority(pid, high)
	if job == 0 {
		return
	}
	var l struct { // a server that updated itself runs as a new process of the same job
		Assigned, Listed uint32
		IDs              [256]uintptr
	}
	if r, _, _ := k32.NewProc("QueryInformationJobObject").Call(job, 3, uintptr(unsafe.Pointer(&l)), unsafe.Sizeof(l), 0); r != 0 {
		for _, id := range l.IDs[:min(l.Listed, 256)] {
			if int(id) != pid {
				priority(int(id), high)
			}
		}
	}
}

// interrupt sends Ctrl+C, the way the server's own guide says to stop it.
func interrupt(p *os.Process) error {
	ctrlMu.Lock()
	defer ctrlMu.Unlock()
	free, handler := k32.NewProc("FreeConsole"), k32.NewProc("SetConsoleCtrlHandler")
	free.Call()
	if r, _, err := k32.NewProc("AttachConsole").Call(uintptr(p.Pid)); r == 0 {
		return err
	}
	defer free.Call()
	handler.Call(0, 1) // not for ParadiseMP itself
	r, _, err := k32.NewProc("GenerateConsoleCtrlEvent").Call(0, 0)
	k32.NewProc("Sleep").Call(300) // the signal arrives in another thread
	handler.Call(0, 0)
	if r == 0 {
		if err == nil {
			err = errors.New("no signal")
		}
		return err
	}
	return nil
}

func openPath(p string, text bool) error {
	if text {
		return exec.Command("notepad.exe", p).Start()
	}
	return exec.Command("explorer.exe", p).Start()
}
