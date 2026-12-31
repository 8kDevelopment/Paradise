//go:build check

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"
)

// Only in a test build: closes an open Paradise window, opens Paradise.exe beside it and takes a picture of its window.
func init() {
	if len(os.Args) != 2 || os.Args[1] != "--look" {
		return
	}
	out := filepath.Join(os.Getenv("LOCALAPPDATA"), "Paradise", "check")
	f, _ := os.Create(filepath.Join(out, "look.txt"))
	find := func() uintptr { h, _, _ := pFind.Call(uintptr(unsafe.Pointer(w16(className))), 0); return h }
	if h := find(); h != 0 {
		fmt.Fprintf(f, "closing the open window\r\n")
		pPost.Call(h, 0x10, 0, 0)
		time.Sleep(4 * time.Second)
	}
	self, _ := os.Executable()
	fmt.Fprintf(f, "still open: %v\r\n", find() != 0)
	c := exec.Command(filepath.Join(filepath.Dir(self), "Paradise.exe"))
	fmt.Fprintf(f, "start: %v\r\n", c.Start())
	time.Sleep(15 * time.Second)
	h := find()
	fmt.Fprintf(f, "window: %v picture: %v\r\n", h != 0, shot(h, filepath.Join(out, "window.png")))
	f.Close()
	os.Exit(0)
}
