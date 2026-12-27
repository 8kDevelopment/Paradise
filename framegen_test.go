package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFrameGen(t *testing.T) {
	for gpu, want := range map[string]string{
		"NVIDIA GeForce RTX 5050":               ",dlss 2x,dlss 3x,dlss 4x,fsr 2x,xess 2x",
		"NVIDIA GeForce RTX 5070 Ti Laptop GPU": ",dlss 2x,dlss 3x,dlss 4x,fsr 2x,xess 2x",
		"NVIDIA RTX 5000 Ada Generation":        ",fsr 2x,xess 2x",
		"NVIDIA GeForce RTX 4060":               ",dlss 2x,fsr 2x,xess 2x",
		"NVIDIA GeForce RTX 3060":               ",fsr 2x,xess 2x",
		"AMD Radeon RX 9070 XT":                 ",fsr 2x,xess 2x",
		"AMD Radeon RX 6700 XT":                 ",fsr 2x,xess 2x",
		"Intel(R) Arc(TM) B580 Graphics":        ",xess 2x,xess 3x,xess 4x,fsr 2x",
		"Intel(R) Arc(TM) A770 Graphics":        ",xess 2x,xess 3x,xess 4x,fsr 2x",
		"Intel(R) Arc(TM) B390 GPU":             ",xess 2x,xess 3x,xess 4x,fsr 2x",
		"Intel(R) UHD Graphics 770":             ",fsr 2x,xess 2x",
		"":                                      ",fsr 2x,xess 2x",
	} {
		h := Hardware{GPU: gpu, VRAM: 12, RAM: 32, Cores: 8, Sockets: 1, AVX2: true}
		list := genChoices(h, "")
		if strings.Join(list, ",") != want {
			t.Error(gpu, list)
		}
		for _, g := range list {
			for p := range profiles {
				for _, on := range []bool{true, false} {
					for _, vs := range []bool{true, false} {
						m := chooseGen(settingsFor(p, on, nvidia, h, ""), Options{Gen: g, VSync: vs}, h, "")
						c := "," + components(nvidia, h, m) + ","
						off := !on || !profiles[p].FrameGen
						if off != (m["frame_generation"] == "off") || off && (genFiles(m) != nil || xessRate(m) != "") {
							t.Fatal(gpu, g, p, on, m)
						}
						if off {
							continue
						}
						if g != "" && !vs && g != m["frame_generator"]+" "+m["frame_generation"] || vs && m["frame_generation"] != "2x" {
							t.Fatal(gpu, g, vs, m)
						}
						need := map[string]string{"fsr": ",FSR,", "xess": ",XeSS,", "dlss": ",Streamline,"}[m["frame_generator"]]
						if !strings.Contains(c, need) || strings.Count(c, need) != 1 {
							t.Fatal(gpu, g, c)
						}
						if (xessRate(m) != "") != (m["frame_generator"] == "xess") {
							t.Fatal(gpu, g, xessRate(m))
						}
					}
				}
			}
		}
	}
	h := Hardware{GPU: "Intel(R) Arc(TM) B580 Graphics"}
	o := Options{}
	for _, w := range []string{"xess 2x", "xess 3x", "xess 4x", "fsr 2x", "fsr 2x"} {
		if o.stepGen(true, genChoices(h, "")); o.Gen != w {
			t.Fatal(o.Gen, w)
		}
	}
	o.Gen = "xess 4x"
	if m := chooseGen(settingsFor(0, true, intel, h, ""), o, h, ""); xessRate(m) != "4" {
		t.Fatal(m)
	}
	// A choice kept from another card falls back to what this one can do.
	rtx := Hardware{GPU: "NVIDIA GeForce RTX 5050"}
	if m := chooseGen(settingsFor(0, true, nvidia, rtx, ""), o, rtx, ""); m["frame_generator"] != "dlss" || m["frame_generation"] != "2x" {
		t.Fatal(m)
	}
	if !needsArc(h, `D:\x\vodka.exe`) || needsArc(h, `C:\p\versions\vodka-arc\vodka.exe`) || needsArc(h, `C:\p\versions\paradise-arc\vodka.exe`) || needsArc(rtx, "") {
		t.Fatal("needsArc")
	}
	if components(nvidia, h, map[string]string{"frame_generation": "off"}) != "D3D12,XeSS,SDL3" {
		t.Fatal("Arc files with an unset maker")
	}
	old := hw
	defer func() { hw = old }()
	hw = h
	if e := launchEnv(nil, `D:\x\vodka.exe`, defaultOptions(), "", false); !slices.Contains(e, "LARP_ASYNC_COMPUTE=0") {
		t.Fatal(e)
	}
	if e := launchEnv([]string{"LARP_XESS_FG=4"}, `C:\p\versions\vodka-arc\vodka.exe`, defaultOptions(), "", false); !slices.Contains(e, "LARP_ASYNC_COMPUTE=0") || !slices.Contains(e, "LARP_XESS_FG=4") {
		t.Fatal(e)
	}
}

func TestArcReady(t *testing.T) {
	p := filepath.Join(t.TempDir(), "vodka.exe")
	arc := Hardware{GPU: "Intel(R) Arc(TM) B580 Graphics", AVX2: true, RAM: 32}
	write := func(s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("MZ an engine without the corrections LARP_LIST_CUT")
	if arcReady(p) || !needsArc(arc, p) || !strings.Contains(arc.advice(p), "Arc support") {
		t.Fatal("old engine")
	}
	write("MZ.. LARP_SIZED_CONSTANTSLARP_LIST_CUTLARP_MESH_REST ..") // replaced at the same path
	if !arcReady(p) || needsArc(arc, p) || arc.advice(p) != "" {
		t.Fatal("new engine")
	}
	os.Remove(p)
	if arcReady(p) || arcReady("") {
		t.Fatal("no file")
	}
	for path, want := range map[string]bool{os.Getenv("ARC_EXE"): true, os.Getenv("PLAIN_EXE"): false} {
		if path != "" && arcReady(path) != want {
			t.Error(path)
		}
	}
}
