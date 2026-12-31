//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

type gameProc struct{ done bool }

func (g *gameProc) ended() (uint32, bool) { return 0, true }
func (g *gameProc) kill()                 {}
func (g *gameProc) close()                {}
func findGame(string) *gameProc           { return nil }
func hide(c *exec.Cmd, _ bool)            { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
func killTree(pid int)                    { syscall.Kill(-pid, syscall.SIGKILL) }
func freeSpace(string) int64              { return -1 }
func main()                               { serveForTest() }

func windowsEvents(time.Time) []event { return nil }
func detect() Hardware                { return Hardware{RT: -1, HDR: -1} }
func runningOf(...string) []string    { return nil }
func screens() []Screen               { return []Screen{{1, 2560, 1440, true}} }
func sampleLoad(Hardware) Load        { return Load{12, 41, 8, 22} }

// serveForTest shows the pages without Windows, to look at them while they are made:
//
//	paradise <data folder> <tequila folder> <game file>
func serveForTest() {
	if len(os.Args) < 2 {
		fmt.Println("Paradise runs on Windows. Build it with GOOS=windows.")
		return
	}
	a := newApp(filepath.Join(os.Args[1], "Paradise"), os.Args[1], nil)
	a.hw = Hardware{CPU: "AMD Ryzen 5 1400 Quad-Core Processor", Cores: 8, RAM: 32, Commit: 48, GPU: "NVIDIA GeForce RTX 5050", Vendor: "nvidia", VRAM: 7.8, Driver: "32.0.16.1234", RT: 12, HDR: 0, Bar: 1, Windows: "11 build 26300", Probed: true, AVX2: true, Phys: 4, Screens: screens()}
	if len(os.Args) > 3 {
		fmt.Println(a.setEngine(os.Args[2]), a.setGame(os.Args[3]))
	}
	s, err := serve(a)
	if err != nil {
		panic(err)
	}
	fmt.Println(s.url())
	select {}
}
