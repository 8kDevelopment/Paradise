package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func classOf(pid int) uintptr {
	h, err := syscall.OpenProcess(0x1000, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	c, _, _ := k32.NewProc("GetPriorityClass").Call(uintptr(h))
	return c
}

func TestPriority(t *testing.T) {
	d := t.TempDir()
	self, _ := os.Executable()
	h := newHost(d)
	defer h.endAll()
	os.MkdirAll(h.folder("a"), 0o755)
	os.WriteFile(filepath.Join(h.folder("a"), "server.toml"), []byte("bind = \"0.0.0.0:31977\"\n"), 0o644)
	if err := copyFile(self, filepath.Join(h.folder("a"), serverExe)); err != nil {
		t.Fatal(err)
	}
	if err := h.start("a"); err != nil {
		t.Fatal(err)
	}
	pid, got := h.get("a").cmd.Process.Pid, uintptr(0)
	for i := 0; i < 100 && got != high; i++ {
		time.Sleep(50 * time.Millisecond)
		got = classOf(pid)
	}
	if got != high || classOf(os.Getpid()) != aboveNormal {
		t.Fatalf("server %#x, ParadiseMP %#x", got, classOf(os.Getpid()))
	}
	c := exec.Command("ping.exe", "-n", "5", "127.0.0.1")
	hide(c)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Process.Kill()
	before := classOf(c.Process.Pid)
	if priority(c.Process.Pid, high); classOf(c.Process.Pid) != before {
		t.Fatal("changed another program")
	}
	t.Logf("server %#x, other program %#x", got, before)
}
