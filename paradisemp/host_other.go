//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func hide(*exec.Cmd)                {}
func tie(*os.Process)               {}
func ease(int)                      {}
func quicken(int)                   {}
func interrupt(p *os.Process) error { return p.Signal(os.Interrupt) }
func openPath(p string, _ bool) error {
	return exec.Command("xdg-open", p).Start()
}
