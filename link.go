package main

import (
	"bytes"
	"debug/pe"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Paradise Core's launcher has two buttons that open these links. A web page could open them too,
// so a link never carries a path or a name, and every action still asks first.
const (
	linkNone = iota
	linkMods
	linkHome
	linkPlay // only for --play, which other programs on this PC use. No link gives it
)

func linkAction(s string) int {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(strings.Replace(s, "paradise://", "paradise:", 1), "/")
	switch s {
	case "paradise:update-mods":
		return linkMods
	case "paradise:homestead":
		return linkHome
	}
	return linkNone
}

// inZip reports whether a program was started from inside a zip, in a folder that is deleted again.
func inZip(p, temp string) bool {
	p, temp = strings.ToLower(p), strings.ToLower(strings.TrimRight(temp, `\/`))
	return temp != "" && (strings.HasPrefix(p, temp+`\`) || strings.HasPrefix(p, temp+"/")) || strings.Contains(p, `\appdata\local\temp\`)
}

// coreVodka returns the vodka.exe that Paradise Core's launcher starts, or "".
func coreVodka(mine, appData string) string {
	var at []string
	if d := filepath.Dir(mine); mine != "" && isFile(filepath.Join(d, "vodka-portable.txt")) {
		at = append(at, filepath.Join(d, "launcher-config.json"))
	}
	for _, p := range append(at, filepath.Join(appData, "app.skuza.vodka", "launcher-config.json")) {
		var c struct{ Paths struct{ LarpExe string } }
		b, err := os.ReadFile(p)
		if err != nil || json.Unmarshal(b, &c) != nil || !filepath.IsAbs(c.Paths.LarpExe) {
			continue
		}
		n := strings.ToLower(filepath.Base(c.Paths.LarpExe))
		if strings.HasPrefix(n, "vodka") && strings.HasSuffix(n, ".exe") && !strings.Contains(n, "launcher") && isFile(c.Paths.LarpExe) {
			return c.Paths.LarpExe
		}
	}
	return ""
}

// coreMemo keeps the last answer of isCore, which the Play page asks for on every drawing.
var coreMemo struct {
	path string
	ok   bool
}

// isCore tells whether a vodka.exe is Paradise Core's: the patched one has an extra part named .paradis,
// and the one built from source has the name Paradise Core in the texts Windows shows.
func isCore(p string) bool {
	if p == "" || p == coreMemo.path {
		return p != "" && coreMemo.ok
	}
	coreMemo.path, coreMemo.ok = p, readCore(p)
	return coreMemo.ok
}

func readCore(p string) bool {
	f, err := pe.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	for _, s := range f.Sections {
		switch {
		case s.Name == ".paradis":
			return true
		case s.Name == ".rsrc" && s.Size < 4<<20:
			b, _ := s.Data()
			return bytes.Contains(b, coreName)
		}
	}
	return false
}

// coreName is "Paradise Core" the way Windows stores such texts.
var coreName = []byte("P\x00a\x00r\x00a\x00d\x00i\x00s\x00e\x00 \x00C\x00o\x00r\x00e\x00")

// offerCore returns the Paradise Core to suggest instead of the vodka.exe in use, or "".
// here is Paradise's own folder, and refused the one the player said no to.
func offerCore(using, here, refused, appData, temp string) string {
	if isCore(using) {
		return ""
	}
	for _, p := range []string{filepath.Join(here, "vodka.exe"), coreVodka("", appData)} {
		if p != "" && !strings.EqualFold(p, using) && !strings.EqualFold(p, refused) && !inZip(p, temp) && isCore(p) {
			return p
		}
	}
	return ""
}

// joinFile is where ParadiseMP leaves the server to join, for the multiplayer mod in the mods folder.
func joinFile(local string) string {
	return filepath.Join(local, "larp", "mods-data", "sixm", "launch-join.txt")
}

// joinEnv tells the mod to read that file, but only for a request that is still fresh: the mod drops
// one older than 15 minutes, and without a request it must start the normal way.
func joinEnv(env []string, local string, now time.Time) []string {
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		if k, _, _ := strings.Cut(e, "="); !strings.EqualFold(k, "SIXM_LAUNCH_JOIN") {
			out = append(out, e)
		}
	}
	if st, err := os.Stat(joinFile(local)); local != "" && err == nil && st.Mode().IsRegular() && st.Size() <= 512 && now.Sub(st.ModTime()) < 14*time.Minute {
		out = append(out, "SIXM_LAUNCH_JOIN=1")
	}
	return out
}
