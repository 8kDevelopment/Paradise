package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Guided is a mod that comes with its own installer, because its files belong next to vodka.exe.
// Paradise downloads the maker's package, checks it, and runs that installer.
type Guided struct {
	Name, Repo string
	Zip        *regexp.Regexp // the package for VODKA in a release
	Script     string
	Args       []string // {dir} is the folder of vodka.exe
	Proof      string   // a file that exists once it is installed, when known
	Loader     bool     // brings its own xinput1_4.dll
	Pre        bool     // its current versions are marked as previews
	About      string
}

const loaderDLL = "xinput1_4.dll"

var guided = []Guided{
	{"VISE", "letilav0/VISE", regexp.MustCompile(`^VISE-Runner-Bundle-.*-windows-x64\.zip$`), "Install-VISE.cmd", []string{"/install", "{dir}"}, "vise_core.dll", true, false,
		"VISE is a mod loader. Many other mods need it."},
	{"Kerosene", "ACDevkit/Kerosene", regexp.MustCompile(`(?i)^Kerosene-.+-larp\.zip$`), "install.bat", []string{"{dir}", "/y", "/nopause"}, loaderDLL, true, true,
		"Kerosene is a mod menu for the story mode."},
	{"Menyoo", "joeplenty/menyoo-dx12", regexp.MustCompile(`(?i)^Menyoo-DX12-v[\d.]+-Windows-x64\.zip$`), "Install-Menyoo.cmd", []string{"-GameDir", "{dir}", "-Mode", "trainer"}, "Uninstall-Menyoo.cmd", false, false,
		"Menyoo is a trainer. Paradise installs its solo version."},
	{"SuperGTA", superRepo, regexp.MustCompile(`(?i)^SuperGTA\b.*\.zip$`), "INSTALL.cmd", nil, "packages/superman/vise.mod.json", false, false,
		"SuperGTA by DannyMZ gives you superpowers in the story mode. It runs on VISE, which Paradise adds if yours is missing or old."},
}

func guidedFor(repo string) *Guided {
	for i := range guided {
		if strings.EqualFold(guided[i].Repo, repo) {
			return &guided[i]
		}
	}
	return nil
}

// guidedZip recognises a package the player downloaded in a browser.
func guidedZip(name string) *Guided {
	for i := range guided {
		if guided[i].Zip.MatchString(regexp.MustCompile(` ?\(\d+\)\.zip$`).ReplaceAllString(name, ".zip")) {
			return &guided[i]
		}
	}
	return nil
}

func (g *Guided) release() (release, asset, error) {
	var list []release
	if g.Pre {
		b, err := fetchBytes("https://api.github.com/repos/"+g.Repo+"/releases?per_page=20", 8<<20)
		if err != nil {
			return release{}, asset{}, err
		}
		if json.Unmarshal(b, &list) != nil {
			return release{}, asset{}, errors.New("its list of versions could not be read")
		}
	} else {
		r, err := latest("https://api.github.com/repos/" + g.Repo + "/releases/latest")
		if err != nil {
			return release{}, asset{}, err
		}
		list = []release{r}
	}
	for _, r := range list {
		if r.Draft || !segRe.MatchString(r.Tag) {
			continue
		}
		for _, a := range r.Assets {
			if g.Zip.MatchString(a.Name) && segRe.MatchString(a.Name) && a.sha() != "" && a.Size > 0 && a.Size <= maxMod {
				return r, a, nil
			}
		}
	}
	return release{}, asset{}, errors.New("its newest version has no package for VODKA that can be checked")
}

// fetch downloads the newest package and returns the path of its installer.
func (g *Guided) fetch(root string) (string, error) {
	r, a, err := g.release()
	if err != nil {
		return "", err
	}
	return g.fetchAsset(root, r, a)
}

func (g *Guided) fetchAsset(root string, r release, a asset) (string, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	zp := filepath.Join(root, g.Name+".zip")
	defer os.Remove(zp)
	if err := fetchChecked("https://github.com/"+g.Repo+"/releases/download/"+r.Tag+"/"+a.Name, zp, a.sha(), maxMod); err != nil {
		return "", err
	}
	return g.unpack(zp, root)
}

func (g *Guided) unpack(zp, root string) (string, error) {
	dir := filepath.Join(root, g.Name)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := unzipTo(zp, dir, 512<<20); err != nil {
		return "", err
	}
	if s := findFile(dir, g.Script); s != "" {
		return s, nil
	}
	return "", errors.New("its package has no " + g.Script)
}

// findFile returns the file with this name that is nearest to the top.
func findFile(dir, name string) (found string) {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, e error) error {
		if e == nil && !d.IsDir() && strings.EqualFold(d.Name(), name) &&
			(found == "" || strings.Count(p, string(filepath.Separator)) < strings.Count(found, string(filepath.Separator))) {
			found = p
		}
		return nil
	})
	return
}

// pauseLine keeps the window open when the installer fails, so its message can be read.
func pauseLine(script string, args []string, dir string) string {
	s := cmdLine(script, args, dir)
	return strings.Replace(s, `/c ""`, `/c "call "`, 1)[:len(s)+4] + ` || (pause & exit 1)"`
}

// cmdLine builds the arguments for cmd.exe. Folders are quoted, so spaces are safe; options are
// not, because batch files often compare them as plain text.
func cmdLine(script string, args []string, dir string) string {
	s := `/d /s /c ""` + script + `"`
	if strings.HasSuffix(dir, `\`) {
		dir += "." // D:\ would swallow the closing quote
	}
	for _, a := range args {
		if a == "{dir}" {
			a = `"` + dir + `"`
		}
		s += " " + a
	}
	return s + `"`
}

// otherLoader names the loader that is already next to vodka.exe, when g would replace it.
func (g *Guided) otherLoader(bin string) string {
	if g.Repo == superRepo {
		g = &guided[0] // it brings VISE
	}
	if !g.Loader || !present(filepath.Join(bin, loaderDLL)) {
		return ""
	}
	vise := isFile(filepath.Join(bin, "vise_core.dll"))
	switch {
	case g.Name == "VISE" && vise, g.Name != "VISE" && !vise:
		return "" // its own, from before
	case vise:
		return "VISE"
	}
	return "another mod loader, probably Kerosene's"
}

// keepLoader copies the current loader aside, so it can be put back by hand.
func keepLoader(bin, to string, now time.Time) error {
	for _, n := range []string{loaderDLL, loaderDLL + offExt} {
		b, err := os.ReadFile(filepath.Join(bin, n))
		if err != nil {
			continue
		}
		d := filepath.Join(to, now.Format("20060102-150405")+" loader")
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, n), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// loaderOn makes a switched-off loader active again, because installers look for its real name.
func loaderOn(bin string) error {
	f := filepath.Join(bin, loaderDLL)
	if !isFile(f + offExt) {
		return nil
	}
	if isFile(f) {
		return os.Remove(f + offExt) // an older copy; keepLoader has saved it
	}
	return os.Rename(f+offExt, f)
}

// result explains how an installer ended. ok is false when the mod is not there.
func (g *Guided) result(bin string, code uint32) (text string, ok bool) {
	there := g.Proof == "" || isFile(filepath.Join(bin, g.Proof))
	switch {
	case code == 0 && there:
		return g.Name + " is installed. Start the game to use it.", true
	}
	return g.Name + "'s own installer stopped before it finished. Close the game and try again, or click its name to open its page.", false
}
