package main

import (
	"errors"
	"os"
	"os/exec"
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
