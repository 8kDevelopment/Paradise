package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type storySave struct {
	File string
	Size int64
	Sha  string
}

//go:embed assets/saves.json
var savesJSON []byte

func loadStories() (s []storySave) {
	json.Unmarshal(savesJSON, &s)
	return
}

func (s storySave) Title() string {
	n := strings.TrimRight(strings.TrimSuffix(s.File, ".zip"), "!")
	if strings.HasPrefix(n, "%") {
		p, _, _ := strings.Cut(n[1:], " ")
		return "Story " + p + "%"
	}
	return n
}

// get returns the save, from the PC when it is there already. Its SHA-256 is always checked.
func (s storySave) get(cache string) (string, error) {
	p := filepath.Join(cache, s.File)
	if h, err := fileSHA(p); err == nil && h == s.Sha {
		return p, nil
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	esc := strings.NewReplacer("%", "%25", " ", "%20", "!", "%21").Replace(s.File)
	var err error
	for _, ref := range []string{"v3.5.13", "main"} {
		if err = fetchChecked("https://raw.githubusercontent.com/isaac-btw/AmericasLauncher/"+ref+"/saves/"+esc, p, s.Sha, 32<<20, nil); err == nil {
			return p, nil
		}
	}
	return "", err
}
