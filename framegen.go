package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// maker is whose graphics card this is. NVIDIA is also what an unset choice says, so the card found decides then.
func maker(brand int, h Hardware) int {
	if brand == nvidia {
		return brandOf(h.GPU)
	}
	return brand
}

var rtx50Re = regexp.MustCompile(`(?i)RTX (PRO )?50[5-9]0`)

func isArc(h Hardware) bool {
	k := gpuKind(h.GPU)
	return k == "arcb" || k == "arca"
}

// needsArc is true for an Arc card with an engine that has none of the Intel corrections.
func needsArc(h Hardware, vodka string) bool { return isArc(h) && !arcReady(vodka) }

var arcMemo struct {
	path string
	mod  time.Time
	size int64
	ok   bool
}

// arcReady tells whether an engine has the corrections for Intel Arc: the names of two of their switches are in it.
func arcReady(vodka string) bool {
	if vodkaID(vodka) == ownArc || strings.Contains(strings.ToLower(strings.ReplaceAll(vodka, "\\", "/")), "/versions/"+oldArcID+"/") {
		return true
	}
	st, err := os.Stat(vodka)
	if err != nil || st.Size() > 200<<20 {
		return false
	}
	if m := &arcMemo; m.path != vodka || m.size != st.Size() || !m.mod.Equal(st.ModTime()) {
		b, err := os.ReadFile(vodka)
		if err != nil {
			return false
		}
		m.path, m.size, m.mod = vodka, st.Size(), st.ModTime()
		m.ok = bytes.Contains(b, []byte("LARP_SIZED_CONSTANTS")) && bytes.Contains(b, []byte("LARP_MESH_REST"))
	}
	return arcMemo.ok
}

// genChoices are the kinds of frame generation this card can run, "" being Auto.
// NVIDIA: 2x from RTX 40 and 4x from RTX 50. FSR: 2x on any card. XeSS: 2x on any card and 4x on Arc.
func genChoices(h Hardware, vodka string) []string {
	if vodkaID(vodka) == "vodka-gtx" {
		return []string{"", "fsr 2x"}
	}
	switch {
	case isArc(h):
		return []string{"", "xess 2x", "xess 3x", "xess 4x", "fsr 2x"}
	case rtx50Re.MatchString(h.GPU):
		return []string{"", "dlss 2x", "dlss 3x", "dlss 4x", "fsr 2x", "xess 2x"}
	case gpuKind(h.GPU) == "rtx4":
		return []string{"", "dlss 2x", "fsr 2x", "xess 2x"}
	}
	return []string{"", "fsr 2x", "xess 2x"}
}

func (o *Options) stepGen(up bool, list []string) {
	i := max(0, slices.Index(list, o.Gen))
	if up {
		i = min(i+1, len(list)-1)
	} else {
		i = max(i-1, 0)
	}
	o.Gen = list[i]
}

func genName(g string) string {
	return strings.NewReplacer("dlss", "DLSS", "fsr", "FSR", "xess", "XeSS").Replace(g)
}

func genAbout(g string) string {
	switch {
	case g == "":
		return "Paradise picks the best frame generation for your graphics card, at 2x."
	case g == "fsr 2x":
		return "AMD FSR, one extra frame. It uses FSR 4 on cards that have it (RX 9000) and FSR 3.1 on all others."
	case strings.HasPrefix(g, "xess"):
		return "Intel XeSS " + strings.TrimPrefix(g, "xess ") + ". Works on every maker's cards at 2x, and up to 4x on Intel Arc."
	}
	return "NVIDIA DLSS " + strings.TrimPrefix(g, "dlss ") + ". More generated frames look smoother but do not lower the delay."
}

// chooseGen puts the player's kind of frame generation in the settings, when the profile has it on.
func chooseGen(m map[string]string, o Options, h Hardware, vodka string) map[string]string {
	if m["frame_generation"] == "off" || o.Gen == "" || !slices.Contains(genChoices(h, vodka), o.Gen) {
		return m
	}
	m["frame_generator"], m["frame_generation"], _ = strings.Cut(o.Gen, " ")
	if m["frame_generator"] == "xess" && h.oldArc(genDriver) { // its driver has no more
		m["frame_generation"] = "2x"
	}
	if o.VSync { // 60 on screen from fewer than 30 real frames plays badly
		m["frame_generation"] = "2x"
	}
	return m
}

// genFiles are the files the chosen frame generation needs beside the engine.
func genFiles(m map[string]string) []string {
	if m["frame_generation"] != "off" {
		switch m["frame_generator"] {
		case "fsr":
			return []string{filepath.Join("fsr", "amd_fidelityfx_framegeneration_dx12.dll")}
		case "xess": // the second one is Intel's low latency, which frame generation does not start without
			return []string{filepath.Join("xess", "libxess_fg.dll"), filepath.Join("xess", "libxell.dll")}
		}
	}
	return nil
}

// xessRate is the number XeSS needs to know before the game's window exists.
func xessRate(m map[string]string) string {
	if m["frame_generator"] != "xess" || m["frame_generation"] == "off" {
		return ""
	}
	return strings.TrimSuffix(m["frame_generation"], "x")
}

// components are the makers' files to check for and download.
func components(brand int, h Hardware, m map[string]string) string {
	c := [3]string{"D3D12,DLSS,DLSSRR,Streamline,FSR,SDL3", "D3D12,FSR,SDL3", "D3D12,XeSS,SDL3"}[maker(brand, h)]
	if g := map[string]string{"fsr": "FSR", "xess": "XeSS"}[m["frame_generator"]]; g != "" && genFiles(m) != nil && !strings.Contains(c, g) {
		c += "," + g
	}
	return c
}
