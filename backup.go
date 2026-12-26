package main

import (
	"archive/zip"
	"compress/flate"
	"crypto/sha256"

	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const keepBackups = 10

type Backup struct {
	Path string
	When time.Time
	Size int64
}

var errNoSaves = errors.New("no saves found yet")

func saveTree(dir string) (files []string, newest time.Time) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, p)
			if i, e := d.Info(); e == nil && i.ModTime().After(newest) {
				newest = i.ModTime()
			}
		}
		return nil
	})
	return
}

// savesDir picks the saves folder that was written to last.
func savesDir(roots []string) string {
	best, at := "", time.Time{}
	for _, r := range roots {
		d := filepath.Join(r, titleID, "saves")
		if f, t := saveTree(d); len(f) > 0 && (best == "" || t.After(at)) {
			best, at = d, t
		}
	}
	return best
}

func hashTree(dir string) (string, error) {
	files, _ := saveTree(dir)
	if len(files) == 0 {
		return "", errNoSaves
	}
	h := sha256.New()
	for _, p := range files {
		rel, _ := filepath.Rel(dir, p)
		f, err := os.Open(p)
		if err != nil {
			return "", err
		}
		fh := sha256.New()
		_, err = io.Copy(fh, f)
		f.Close()
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%x\n", filepath.ToSlash(rel), fh.Sum(nil))
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:12], nil
}

func listBackups(root string) (out []Backup) {
	m, _ := filepath.Glob(filepath.Join(root, "saves-*.zip"))
	for _, p := range m {
		parts := strings.Split(strings.TrimSuffix(filepath.Base(p), ".zip"), "-")
		if len(parts) != 4 {
			continue
		}
		t, err := time.ParseInLocation("20060102150405", parts[1]+parts[2], time.Local)
		st, e2 := os.Stat(p)
		if err == nil && e2 == nil {
			out = append(out, Backup{p, t, st.Size()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return
}

// makeBackup zips the saves. It returns false when the newest backup already matches.
func makeBackup(saves, root string, now time.Time) (bool, error) {
	if saves == "" {
		return false, errNoSaves
	}
	sum, err := hashTree(saves)
	if err != nil {
		return false, err
	}
	old := listBackups(root)
	if len(old) > 0 && strings.HasSuffix(old[0].Path, "-"+sum+".zip") {
		return false, nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return false, err
	}
	dst := filepath.Join(root, "saves-"+now.Format("20060102-150405")+"-"+sum+".zip")
	tmp := dst + ".tmp"
	defer os.Remove(tmp)
	if err := writeZip(saves, tmp); err != nil {
		return false, err
	}
	// The game may have saved halfway through. Keep only a copy of one consistent state.
	if again, err := hashTree(saves); err != nil || again != sum {
		return false, errors.New("the game was saving, try again in a moment")
	}
	if err := os.Rename(tmp, dst); err != nil {
		return false, err
	}
	if l := listBackups(root); len(l) > keepBackups {
		for _, b := range l[keepBackups:] {
			os.Remove(b.Path)
		}
	}
	return true, nil
}

func writeZip(dir, dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	files, _ := saveTree(dir)
	for _, p := range files {
		rel, _ := filepath.Rel(dir, p)
		w, err := z.Create("saves/" + filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, in)
		in.Close()
		if err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Sync()
}

// restoreBackup swaps the saves for a backup. The current saves are kept in a folder beside them.
func restoreBackup(b Backup, saves string, now time.Time) error {
	if saves == "" {
		return errNoSaves
	}
	stage := saves + ".restoring"
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	z, err := zip.OpenReader(b.Path)
	if err != nil {
		return err
	}
	defer z.Close()
	n := 0
	for _, e := range z.File {
		// Story saves come from different zip tools: "Saves/" and "saves\\" both occur.
		name := strings.ReplaceAll(e.Name, "\\", "/")
		if len(name) < 7 || !strings.EqualFold(name[:6], "saves/") || strings.HasSuffix(name, "/") {
			continue
		}
		rel := name[6:]
		if !filepath.IsLocal(filepath.FromSlash(rel)) {
			return errors.New("the backup has an unsafe file name")
		}
		p := filepath.Join(stage, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		in, err := e.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(p)
		if err == nil {
			_, err = io.Copy(out, in) // also checks the zip's checksum
			if c := out.Close(); err == nil {
				err = c
			}
		}
		in.Close()
		if err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return errors.New("the backup is empty")
	}
	kept := saves + ".replaced-" + now.Format("20060102-150405")
	if !isDir(saves) { // a story save before the first own save
		return os.Rename(stage, saves)
	}
	if err := os.Rename(saves, kept); err != nil {
		return err
	}
	if err := os.Rename(stage, saves); err != nil {
		os.Rename(kept, saves)
		return err
	}
	return nil
}
