package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Paradise goes online only for what the player asks for: updates, runtime files, mods and patch notes.

var web = &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if r.URL.Scheme != "https" || len(via) > 8 {
		return errors.New("the download was sent to an unsafe address")
	}
	return nil
}}

// Progress tells how far something is.
type Progress func(done, total int64)

var errNet = errors.New("no connection. Check your internet and try again")

// fetch downloads to a file. It is a variable, so the tests need no network.
var fetch = func(url, dst string, limit int64, say Progress) error {
	if !strings.HasPrefix(url, "https://") {
		return errors.New("only https is used")
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stuck := time.AfterFunc(45*time.Second, stop)
	defer stuck.Stop()
	q, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	q.Header.Set("User-Agent", "Paradise/"+appVersion)
	r, err := web.Do(q)
	if err != nil {
		return errNet
	}
	defer r.Body.Close()
	switch {
	case r.StatusCode == 403 || r.StatusCode == 429:
		return errors.New("the server wants a pause. Try again in some minutes")
	case r.StatusCode == 404:
		return errors.New("the file is not on the server any more")
	case r.StatusCode != 200:
		return fmt.Errorf("the server answered %d", r.StatusCode)
	case r.ContentLength > limit:
		return errors.New("the download is larger than expected")
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	buf := make([]byte, 256<<10)
	var n int64
	for err == nil {
		var k int
		k, err = r.Body.Read(buf)
		stuck.Reset(45 * time.Second)
		if k > 0 {
			if _, e := f.Write(buf[:k]); e != nil {
				err = e
				break
			}
			if n += int64(k); n > limit {
				err = errors.New("the download is larger than expected")
			}
			if say != nil {
				say(n, r.ContentLength)
			}
		}
	}
	if e := f.Close(); err == io.EOF {
		err = e
	} else if ctx.Err() != nil {
		err = errNet
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}

func fetchBytes(url string, limit int64) ([]byte, error) {
	f, err := os.CreateTemp("", "paradise-*")
	if err != nil {
		return nil, err
	}
	f.Close()
	defer os.Remove(f.Name())
	if err := fetch(url, f.Name(), limit, nil); err != nil {
		return nil, err
	}
	return os.ReadFile(f.Name())
}

var errSum = errors.New("the download does not match its published SHA-256, so it was not used. Try again later")

func fetchChecked(url, dst, sha string, limit int64, say Progress) error {
	if len(sha) != 64 {
		return errors.New("this download has no published SHA-256, so it was not used")
	}
	if err := fetch(url, dst, limit, say); err != nil {
		return err
	}
	if got, err := fileSHA(dst); err != nil || !strings.EqualFold(got, sha) {
		os.Remove(dst)
		return errSum
	}
	return nil
}

// ---- GitHub releases ----

type asset struct {
	Name   string
	URL    string `json:"browser_download_url"`
	Size   int64
	Digest string
	State  string
}

type release struct {
	Tag               string `json:"tag_name"`
	Name, Body        string
	Draft, Prerelease bool
	Published         time.Time `json:"published_at"`
	Assets            []asset
}

func (a asset) sha() string {
	h, ok := strings.CutPrefix(strings.ToLower(a.Digest), "sha256:")
	if !ok || len(h) != 64 {
		return ""
	}
	return h
}

func (r release) find(name string) *asset {
	for i := range r.Assets {
		if r.Assets[i].Name == name {
			return &r.Assets[i]
		}
	}
	return nil
}

func releasesOf(repo string) ([]release, error) {
	b, err := fetchBytes("https://api.github.com/repos/"+repo+"/releases?per_page=30", 12<<20)
	if err != nil {
		return nil, err
	}
	var out []release
	if json.Unmarshal(b, &out) != nil {
		return nil, errors.New("the list of versions could not be read")
	}
	return out, nil
}

func latest(repo string) (release, error) {
	var r release
	b, err := fetchBytes("https://api.github.com/repos/"+repo+"/releases/latest", 4<<20)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(b, &r) != nil || !segRe.MatchString(r.Tag) || r.Draft {
		return r, errors.New("no usable release was found")
	}
	return r, nil
}

// ---- zips ----

var deviceRe = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)

// safePath accepts only plain names inside a folder, as Windows writes them.
func safePath(p string) bool {
	if p == "" || len(p) > 240 {
		return false
	}
	for _, s := range strings.Split(p, "/") {
		if s == "" || s != strings.TrimSpace(s) || s == "." || s == ".." || s[len(s)-1] == '.' || strings.ContainsAny(s, "\\:*?\"<>|") || deviceRe.MatchString(s) {
			return false
		}
		for _, r := range s {
			if r < 32 || r >= 0x200b && r <= 0x206f {
				return false
			}
		}
	}
	return true
}

// unzip extracts a zip into a new folder and returns the SHA-256 of every file.
func unzip(src, dst string, one, all int64, say Progress) (map[string]string, error) {
	z, err := zip.OpenReader(src)
	if err != nil {
		return nil, errors.New("the zip is damaged. Download it again")
	}
	defer z.Close()
	out := map[string]string{}
	seen := map[string]bool{}
	var total, want int64
	for _, f := range z.File {
		want += int64(f.UncompressedSize64)
	}
	if want > all || len(z.File) > 20000 {
		return nil, errors.New("the zip is larger than expected")
	}
	for _, f := range z.File {
		n := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasSuffix(n, "/") {
			continue
		}
		if !safePath(n) || !f.Mode().IsRegular() || seen[strings.ToLower(n)] {
			return nil, errors.New("the zip has unsafe file names, so nothing was installed")
		}
		seen[strings.ToLower(n)] = true
		p := filepath.Join(dst, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		in, err := f.Open()
		if err != nil {
			return nil, err
		}
		o, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		h := sha256.New()
		var k int64
		if err == nil {
			k, err = io.Copy(io.MultiWriter(o, h), io.LimitReader(in, one+1))
			if c := o.Close(); err == nil {
				err = c
			}
		}
		in.Close()
		if err != nil {
			return nil, fmt.Errorf("%s could not be extracted: %w", n, err)
		}
		if total += k; k > one || total > all {
			return nil, errors.New("the zip is larger than expected")
		}
		out[n] = fmt.Sprintf("%x", h.Sum(nil))
		if say != nil {
			say(total, want)
		}
	}
	return out, nil
}

func clean(s string, n int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return ' '
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

var segRe = regexp.MustCompile(`^[A-Za-z0-9_.+-]+$`)
