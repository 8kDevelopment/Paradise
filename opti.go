package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// OptiScaler with dlssg-to-xefg, in the layout of Tequila 1.1.0. Its files are put into the folder of the
// engine that runs, with a list of them, and taken out again when the option is off. A file of the player's
// own is never replaced, and what the player saved in OptiScaler's own menu stays.

const (
	optiMarker = "OptiScaler/.tequila-optiscaler-xefg.txt"
	optiHead   = "# TEQUILA-OPTISCALER-XEFG v1"
	optiPlugin = "dlssg_to_xefg_intel_is_better.dll"
	optiSaved  = "OptiScaler.saved.ini"
	optiBuild  = "b33753405d17fe92963ad09e829c07e47d9420da353def267921c20160f20064" // build 37 of the plugin
)

var optiStreamFiles = []string{"sl.interposer.dll", "sl.common.dll", "sl.dlss_g.dll", "sl.reflex.dll", "sl.pcl.dll", "nvngx_dlssg.dll"}

// optiStream is the folder with all of Streamline, which AMD and Intel cards need for this, or "".
func optiStream(dir string) string {
	s := filepath.Join(dir, "streamline")
	for _, f := range optiStreamFiles {
		if !isFile(filepath.Join(s, f)) {
			return ""
		}
	}
	return s
}

// optiFrom lists the files: where they come from, and where they go. NVIDIA cards need no Streamline here.
func optiFrom(dir, vendor string) [][2]string {
	l := [][2]string{
		{filepath.Join(dir, "optiscaler-runtime", "OptiScaler.dll"), "dxgi.dll"},
		{"", "OptiScaler.ini"},
		{filepath.Join(dir, "xess", "libxess_fg.dll"), "OptiScaler/libxess_fg.dll"},
		{filepath.Join(dir, "xess", "libxell.dll"), "OptiScaler/libxell.dll"},
		{filepath.Join(dir, "dlssg-to-xefg", optiPlugin), "OptiScaler/custom/dlssg-to-xefg/dlssg/" + optiPlugin},
	}
	if vendor != "nvidia" {
		for _, f := range optiStreamFiles {
			l = append(l, [2]string{filepath.Join(dir, "streamline", f), "OptiScaler/streamline/" + f})
		}
	}
	return l
}

// optiSources tells whether everything is there for this card. A card of an unknown maker gets none of it.
func optiSources(dir, vendor string) bool {
	if vendor == "" {
		return false
	}
	for _, f := range optiFrom(dir, vendor) {
		if f[0] != "" && !isFile(f[0]) {
			return false
		}
	}
	return true
}

func optiINI(times int, dlss, vendor string) string {
	n := min(max(times, 2), 6) - 1
	up, rr, in, out := "dlss", "dlssd", "nvngxfg", "auto"
	if vendor != "nvidia" {
		up, rr, in, out = "xess", "auto", "upscaler", "dlssg"
	}
	return strings.ReplaceAll(fmt.Sprintf(`; Written by Paradise for OptiScaler + dlssg-to-xefg.
; Turning this off in Paradise removes these files again.
[Upscalers]
Dx12Upscaler=%[3]s
RRUpscaler=%[4]s

[DLSS]
Enabled=true

[FrameGen]
Enabled=true
FGInput=%[5]s
FGOutput=%[6]s
FGNvngxReplacement=dlssg-to-xefg

[DLSSG]
InterpolationCount=%[1]d
OverrideInterpolationCount=%[1]d

[XeFG]
InterpolationCount=%[1]d
OverrideInterpolationCount=%[1]d

[Spoofing]
Dxgi=false
SpoofHAGS=true

[Libraries]
OptiDllPath=.\OptiScaler
NvngxDlssPath=%[2]s
NvngxFeaturePath=%[2]s
XeFGPath=.\OptiScaler\libxess_fg.dll
XeLLPath=.\OptiScaler\libxell.dll

[Log]
LogToFile=true
LogLevel=2
SingleFile=true
`, n, dlss, up, rr, in, out), "\n", "\r\n")
}

type iniEntry struct{ sec, key, val string }

func iniSection(line string) (string, bool) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if !strings.HasPrefix(line, "[") {
		return "", false
	}
	n, _, ok := strings.Cut(line[1:], "]")
	return strings.TrimSpace(n), ok
}

func iniPair(line string) (string, string, bool) {
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if line == "" || strings.ContainsRune(";#[", rune(line[0])) {
		return "", "", false
	}
	k, v, ok := strings.Cut(line, "=")
	return strings.TrimSpace(k), strings.TrimSpace(v), ok
}

func iniEntries(text string) (out []iniEntry) {
	at := ""
	for _, l := range strings.Split(text, "\n") {
		if s, ok := iniSection(l); ok {
			at = s
		} else if k, v, ok := iniPair(l); ok {
			out = append(out, iniEntry{at, k, v})
		}
	}
	return
}

// mergeINI puts the entries of ours into now. Every other line of the player's stays. With OptiScaler's own
// Dynamic MFG on, how often frames multiply is the player's choice too.
func mergeINI(now, ours string) string {
	nl := "\r\n"
	if strings.Contains(now, "\n") && !strings.Contains(now, "\r\n") {
		nl = "\n"
	}
	dynamic := false
	for _, e := range iniEntries(now) {
		if strings.EqualFold(e.sec, "DLSSG") && strings.EqualFold(e.key, "OverrideForceDMFG") {
			dynamic = strings.EqualFold(e.val, "true") || e.val == "1"
		}
	}
	want := iniEntries(ours)
	have := make([]bool, len(want))
	var lines []string
	if t := strings.TrimRight(strings.ReplaceAll(now, "\r\n", "\n"), "\n"); strings.TrimSpace(t) != "" {
		lines = strings.Split(t, "\n")
	}
	at, end := "", map[string]int{}
	for i, l := range lines {
		if s, ok := iniSection(l); ok {
			at = s
			if _, twice := end[strings.ToLower(at)]; !twice {
				end[strings.ToLower(at)] = i
			}
			continue
		}
		if strings.TrimSpace(l) != "" && at != "" {
			end[strings.ToLower(at)] = i
		}
		k, v, ok := iniPair(l)
		if !ok {
			continue
		}
		for n, w := range want {
			if !strings.EqualFold(w.sec, at) || !strings.EqualFold(w.key, k) {
				continue
			}
			have[n] = true
			if w.val == v || dynamic && strings.EqualFold(at, "DLSSG") && strings.EqualFold(k, "OverrideInterpolationCount") {
				break
			}
			eq := strings.Index(l, "=") + 1
			for eq < len(l) && (l[eq] == ' ' || l[eq] == '\t') {
				eq++
			}
			lines[i] = l[:eq] + w.val
			break
		}
	}
	add := map[string][]string{}
	var order []string
	for n, w := range want {
		if have[n] {
			continue
		}
		s := strings.ToLower(w.sec)
		if add[s] == nil {
			order = append(order, w.sec)
		}
		add[s] = append(add[s], w.key+"="+w.val)
	}
	var out []string
	for i, l := range lines {
		out = append(out, l)
		for s, n := range end {
			if n == i {
				out = append(out, add[s]...)
				delete(add, s)
			}
		}
	}
	for _, s := range order {
		if l := add[strings.ToLower(s)]; l != nil {
			if len(out) > 0 {
				out = append(out, "")
			}
			out = append(append(out, "["+s+"]"), l...)
		}
	}
	return strings.Join(out, nl) + nl
}

// optiOwn tells whether the file holds anything that Paradise or Tequila did not write.
func optiOwn(text string) bool {
	ours := iniEntries(optiINI(2, "", "nvidia"))
	for _, e := range iniEntries(text) {
		if !slices.ContainsFunc(ours, func(o iniEntry) bool { return strings.EqualFold(o.sec, e.sec) && strings.EqualFold(o.key, e.key) }) {
			return true
		}
	}
	return false
}

// optiOwned lists what was put into this folder, or nothing.
func optiOwned(at string) map[string]bool {
	b, _ := os.ReadFile(filepath.Join(at, filepath.FromSlash(optiMarker)))
	l := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if l[0] != optiHead {
		return nil
	}
	own := map[string]bool{}
	for _, f := range l[1:] {
		for _, m := range optiFrom("", "") {
			if strings.EqualFold(f, m[1]) {
				own[m[1]] = true
			}
		}
	}
	return own
}

// optiRemove takes the files out. Every one is tried, and the list stays when one could not be removed.
func optiRemove(at string) error {
	own := optiOwned(at)
	if own == nil {
		return nil
	}
	stuck := []string{}
	for f := range own {
		p := filepath.Join(at, filepath.FromSlash(f))
		if f == "OptiScaler.ini" {
			if b, err := os.ReadFile(p); err == nil && optiOwn(string(b)) {
				os.Remove(filepath.Join(at, optiSaved))
				if os.Rename(p, filepath.Join(at, optiSaved)) == nil {
					continue
				}
			}
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			stuck = append(stuck, filepath.Base(p))
		}
	}
	if len(stuck) == 0 {
		os.Remove(filepath.Join(at, filepath.FromSlash(optiMarker)))
	}
	for _, d := range []string{"OptiScaler/streamline", "OptiScaler/custom/dlssg-to-xefg/dlssg", "OptiScaler/custom/dlssg-to-xefg", "OptiScaler/custom", "OptiScaler"} {
		os.Remove(filepath.Join(at, filepath.FromSlash(d))) // only when empty
	}
	if len(stuck) > 0 {
		sortStrings(stuck)
		return errors.New("OptiScaler may still load, because these files are in use: " + strings.Join(stuck, ", ") + ". Close the game and try again")
	}
	return nil
}

// optiSync puts the files where the chosen engine reads them, or takes them out.
func optiSync(dir string, native bool, choice, vendor string) error {
	at, other := dir, filepath.Join(dir, "native")
	if native {
		at, other = other, at
	}
	if err := optiRemove(other); err != nil {
		return err
	}
	if choice == "off" || !optiSources(dir, vendor) {
		return optiRemove(at)
	}
	own := optiOwned(at)
	files := optiFrom(dir, vendor)
	for _, f := range files {
		if p := filepath.Join(at, filepath.FromSlash(f[1])); isFile(p) && !own[f[1]] {
			return errors.New("OptiScaler was not used: " + p + " is a file of your own, and Paradise does not replace it")
		}
	}
	list := optiHead + "\r\n"
	for _, f := range optiFrom(dir, "") { // all of them, so that nothing is left behind after a change of the card
		list += f[1] + "\r\n"
	}
	if err := atomicWrite(filepath.Join(at, filepath.FromSlash(optiMarker)), []byte(list)); err != nil {
		return err
	}
	for _, f := range files {
		p, b := filepath.Join(at, filepath.FromSlash(f[1])), []byte(nil)
		if f[0] == "" {
			dlss := `.\dlss`
			if native {
				dlss = `..\dlss`
			}
			ours := optiINI(int(choice[0]-'0'), dlss, vendor)
			b = []byte(ours)
			old, err := os.ReadFile(p)
			if errors.Is(err, os.ErrNotExist) {
				if old, err = os.ReadFile(filepath.Join(at, optiSaved)); err == nil {
					defer os.Remove(filepath.Join(at, optiSaved))
				}
			} else if err != nil {
				return errors.New("OptiScaler.ini could not be read: " + err.Error())
			}
			switch {
			case bytes.IndexByte(old, 0) >= 0: // no text: put aside
				if err := os.Rename(p, filepath.Join(at, optiSaved)); err != nil {
					return err
				}
			case len(bytes.TrimSpace(old)) > 0 && utf8.Valid(old) && optiOwn(string(old)):
				b = []byte(mergeINI(string(old), ours))
			case len(bytes.TrimSpace(old)) > 0 && !utf8.Valid(old): // another code page: bytes stay as they are
				b = fromLatin(mergeINI(toLatin(old), ours))
			}
		} else {
			var err error
			if b, err = os.ReadFile(f[0]); err != nil {
				return err
			}
		}
		if now, err := os.ReadFile(p); err == nil && bytes.Equal(now, b) {
			continue
		}
		if err := atomicWrite(p, b); err != nil {
			return err
		}
	}
	return nil
}

func toLatin(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func fromLatin(s string) []byte {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		b = append(b, byte(r))
	}
	return b
}
