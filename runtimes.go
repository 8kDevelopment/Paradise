package main

import (
	"archive/zip"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The makers' files Tequila needs beside it. They come from the makers' own pages, and every file has to
// have the SHA-256 that Tequila 1.0.0 names. Files that are not from a maker are never downloaded.

type Part struct{ Name, Inside, Sha string }

type Runtime struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Folder string `json:"folder"`
	URL    string `json:"-"`
	Pin    string `json:"-"`
	Base   string `json:"-"`
	Files  []Part `json:"-"`
	State  string `json:"state"` // "ok", "missing" or "other"
	For    string `json:"for"`
}

//go:embed runtimes.json
var runtimesJSON []byte

var runtimes = func() (r []Runtime) {
	var in []struct {
		ID, Title, Folder, URL, Pin, Base string
		Files                             []Part
	}
	must(json.Unmarshal(runtimesJSON, &in))
	use := map[string]string{"agility": "Needed to start", "sdl": "Needed for controllers", "dlss": "DLSS upscaling", "dlss-rr": "Ray Reconstruction", "fsr": "FSR upscaling and frame generation",
		"xess": "XeSS upscaling and frame generation", "streamline": "DLSS frame generation and Reflex"}
	for _, x := range in {
		r = append(r, Runtime{ID: x.ID, Title: x.Title, Folder: x.Folder, URL: x.URL, Pin: x.Pin, Base: x.Base, Files: x.Files, For: use[x.ID]})
	}
	return
}()

var licenceName = map[string]string{"sdl": "SDL3-LICENSE.txt"} // it would lie beside Tequila's own LICENSE

func (r Runtime) path(dir string, p Part) string {
	n := p.Name
	if l := licenceName[r.ID]; l != "" && n == "LICENSE.txt" {
		n = l
	}
	return filepath.Join(dir, r.Folder, n)
}

// listRuntimes says for every package whether it is there. With hash its files are read in full.
func listRuntimes(dir string, hash bool) []Runtime {
	out := make([]Runtime, 0, len(runtimes))
	for _, r := range runtimes {
		r.State = "ok"
		for _, p := range r.Files {
			if strings.HasPrefix(p.Name, "LICENSE") {
				continue
			}
			f := r.path(dir, p)
			if !isFile(f) {
				r.State = "missing"
				break
			}
			if hash {
				if s, err := fileSHA(f); err != nil || s != p.Sha {
					r.State = "other"
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// wantRuntimes are the packages this card can use.
func wantRuntimes(h Hardware) []string {
	w := []string{"agility", "sdl", "fsr"}
	if h.Vendor == "nvidia" || h.Vendor == "" {
		w = append(w, "dlss", "dlss-rr", "streamline")
	}
	if h.Vendor != "nvidia" {
		w = append(w, "xess")
	}
	return w
}

// install downloads one package beside Tequila. Nothing is changed before all its files are checked.
func (r Runtime) install(dir string, say Progress) error {
	tmp, err := os.MkdirTemp("", "paradise-runtime-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if r.Base != "" {
		for i, p := range r.Files {
			step := func(d, t int64) { say(int64(i)*100+100*d/max(t, 1), int64(len(r.Files))*100) }
			if err := fetchChecked(r.Base+"/"+p.Name, filepath.Join(tmp, p.Name), p.Sha, 256<<20, step); err != nil {
				return err
			}
		}
	} else {
		zp := filepath.Join(tmp, "package.zip")
		if r.Pin != "" {
			err = fetchChecked(r.URL, zp, r.Pin, 1<<30, say)
		} else {
			err = fetch(r.URL, zp, 1<<30, say) // the files inside are checked
		}
		if err != nil {
			return err
		}
		if err := takeParts(zp, tmp, r.Files); err != nil {
			return err
		}
	}
	for _, p := range r.Files {
		b, err := os.ReadFile(filepath.Join(tmp, p.Name))
		if err != nil {
			return err
		}
		to := r.path(dir, p)
		if s, err := fileSHA(to); err == nil && s == p.Sha {
			continue
		}
		if err := atomicWrite(to, b); err != nil {
			return errors.New(p.Name + " could not be written. Close the game and try again")
		}
	}
	return nil
}

func takeParts(zp, dst string, want []Part) error {
	z, err := zip.OpenReader(zp)
	if err != nil {
		return errors.New("the download is damaged. Try again")
	}
	defer z.Close()
	for _, p := range want {
		ok := false
		for _, f := range z.File {
			if !strings.EqualFold(strings.ReplaceAll(f.Name, `\`, "/"), p.Inside) {
				continue
			}
			in, err := f.Open()
			if err != nil {
				return err
			}
			to := filepath.Join(dst, p.Name)
			o, err := os.Create(to)
			if err == nil {
				_, err = io.Copy(o, io.LimitReader(in, 256<<20))
				if e := o.Close(); err == nil {
					err = e
				}
			}
			in.Close()
			if err != nil {
				return err
			}
			if s, _ := fileSHA(to); s != p.Sha {
				return errSum
			}
			ok = true
			break
		}
		if !ok {
			return errors.New(p.Name + " is not in the download")
		}
	}
	return nil
}
