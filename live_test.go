package main

import "os/exec"

func linuxCurl(url, dst string, max int64) error {
	return exec.Command("curl", "-sSLf", "-o", dst, url).Run()
}
