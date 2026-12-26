package main

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const gameExe = "game_scarlett_master.exe"

// headIs64 is true when a file begins as a 64-bit Windows or Xbox program.
func headIs64(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 64<<10)
	n, _ := io.ReadFull(f, b)
	return isExe64(b[:n])
}

// isGame is true for the game's program. A copy with another name counts when it is as large as a game.
func isGame(p string) bool {
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(p), ".exe") || !headIs64(p) {
		return false
	}
	n := strings.ToLower(filepath.Base(p))
	return strings.HasPrefix(n, "game_scarlett_master") || st.Size() > 60<<20 && !strings.HasPrefix(n, "vodka") && !strings.HasPrefix(n, "paradise")
}

// isEngine is true for an engine, not for a launcher.
func isEngine(p string) bool {
	n := strings.ToLower(filepath.Base(p))
	return strings.HasPrefix(n, "vodka") && strings.HasSuffix(n, ".exe") && !strings.Contains(n, "launcher") && isFile(p) && headIs64(p)
}

// gameNear looks for the game in the folder of a file that is not it, and in the folders inside.
func gameNear(p string) (found string) {
	if p == "" {
		return ""
	}
	root, left := filepath.Dir(p), 20000
	if root == "." || filepath.Dir(root) == root { // not a whole drive
		q := filepath.Join(root, gameExe)
		if isGame(q) {
			return q
		}
		return ""
	}
	filepath.WalkDir(root, func(q string, d fs.DirEntry, err error) error {
		if left--; left < 0 || found != "" {
			return fs.SkipAll
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if rel, _ := filepath.Rel(root, q); strings.Count(rel, string(filepath.Separator)) >= 3 {
				return fs.SkipDir
			}
			return nil
		}
		if strings.EqualFold(d.Name(), gameExe) && isGame(q) {
			found = q
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// engineNear finds the engine beside a launcher or another file that was chosen instead.
func engineNear(p string) string {
	for _, n := range []string{"vodka.exe", "vodka-continued.exe"} {
		if q := filepath.Join(filepath.Dir(p), n); p != "" && isEngine(q) {
			return q
		}
	}
	return ""
}

// badGameLog is true when the engine says that it could not read the game's program.
func badGameLog(log string) bool {
	return strings.Contains(log, "malformed image") || strings.Contains(log, "Unknown file magic")
}
