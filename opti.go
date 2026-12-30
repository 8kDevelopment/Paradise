package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// OptiScaler with dlssg-to-xefg, in the layout of Tequila 1.0.0. Its files are put into the folder of the
// engine that runs, with a list of them, and taken out again when the option is off. A file of the player's
// own is never replaced.

const (
	optiMarker = "OptiScaler/.tequila-optiscaler-xefg.txt"
	optiHead   = "# TEQUILA-OPTISCALER-XEFG v1"
	optiPlugin = "dlssg_to_xefg_intel_is_better.dll"
)

func optiFrom(dir string) [][2]string {
	return [][2]string{
		{filepath.Join(dir, "optiscaler-runtime", "OptiScaler.dll"), "dxgi.dll"},
		{"", "OptiScaler.ini"},
		{filepath.Join(dir, "xess", "libxess_fg.dll"), "OptiScaler/libxess_fg.dll"},
		{filepath.Join(dir, "xess", "libxell.dll"), "OptiScaler/libxell.dll"},
		{filepath.Join(dir, "dlssg-to-xefg", optiPlugin), "OptiScaler/custom/dlssg-to-xefg/dlssg/" + optiPlugin},
	}
}

func optiSources(dir string) bool {
	for _, f := range optiFrom(dir) {
		if f[0] != "" && !isFile(f[0]) {
			return false
		}
	}
	return true
}

func optiINI(times int, dlss string) string {
	n := min(max(times, 2), 6) - 1
	return strings.ReplaceAll(fmt.Sprintf(`; Written by Paradise for OptiScaler + dlssg-to-xefg.
; Turning this off in Paradise removes these files again.
[Upscalers]
Dx12Upscaler=dlss
RRUpscaler=dlssd

[DLSS]
Enabled=true

[FrameGen]
Enabled=true
FGInput=nvngxfg
FGOutput=auto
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
`, n, dlss), "\n", "\r\n")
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
		for _, m := range optiFrom("") {
			if strings.EqualFold(f, m[1]) {
				own[m[1]] = true
			}
		}
	}
	return own
}

func optiRemove(at string) error {
	own := optiOwned(at)
	if own == nil {
		return nil
	}
	for f := range own {
		if err := os.Remove(filepath.Join(at, filepath.FromSlash(f))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	os.Remove(filepath.Join(at, filepath.FromSlash(optiMarker)))
	for _, d := range []string{"OptiScaler/custom/dlssg-to-xefg/dlssg", "OptiScaler/custom/dlssg-to-xefg", "OptiScaler/custom", "OptiScaler"} {
		os.Remove(filepath.Join(at, filepath.FromSlash(d))) // only when empty
	}
	return nil
}

// optiSync puts the files where the chosen engine reads them, or takes them out.
func optiSync(dir string, native bool, choice string) error {
	at, other := dir, filepath.Join(dir, "native")
	if native {
		at, other = other, at
	}
	if err := optiRemove(other); err != nil {
		return err
	}
	if choice == "off" || !optiSources(dir) {
		return optiRemove(at)
	}
	own := optiOwned(at)
	files := optiFrom(dir)
	for _, f := range files {
		if p := filepath.Join(at, filepath.FromSlash(f[1])); isFile(p) && !own[f[1]] {
			return errors.New("OptiScaler was not used: " + p + " is a file of your own, and Paradise does not replace it")
		}
	}
	list := optiHead + "\r\n"
	for _, f := range files {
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
			b = []byte(optiINI(int(choice[0]-'0'), dlss))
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
