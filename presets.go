package main

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// The presets. High is Tequila's own PS5 Pro preset, and Ray Tracing its PS5 Pro RT preset. The others change
// the same settings in steps. What the player chose for the screen, frame generation and the camera stays.

type Preset struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	About string  `json:"about"`
	Own   bool    `json:"own"`
	Ini   Values  `json:"ini"`
	Opt   Options `json:"opt"`
}

var presetNames = [][3]string{
	{"verylow", "Very Low", "For cards that are too slow for the rest. Emptier streets and simple light."},
	{"low", "Low", "High FPS on 6 to 8 GB cards."},
	{"medium", "Medium", "A good start for 8 GB cards."},
	{"high", "High", "Tequila's PS5 Pro preset, fitted to your card."},
	{"veryhigh", "Very High", "Finer shadows, fog and textures. From 12 GB."},
	{"ultra", "Ultra", "The top level of most settings. From 16 GB."},
	{"extreme", "Extreme", "Ultra with longer view distances and native resolution."},
	{"cinematic", "Cinematic", "For pictures and videos: full detail, depth of field and motion blur."},
	{"raytracing", "Ray Tracing", "Tequila's PS5 Pro RT preset: shadows of the sun and lamps are ray traced."},
	{"pathtracing", "Path Tracing", "All light is ray traced. Needs Native mode and a very strong card."},
}

// steps are the values from Very Low to Extreme. Cinematic uses those of Extreme.
var steps = func() map[string][7]string {
	m := map[string][7]string{}
	for _, l := range strings.Split(`upscaler_mode performance performance balanced quality quality quality native
texture_quality medium medium high high ultra ultra ultra
texture_streaming_quality low medium medium high high ultra ultra
vehicle_max_texture_quality medium high high ultra ultra ultra ultra
ped_max_texture_quality medium high high ultra ultra ultra ultra
ped_prop_max_texture_quality medium high high ultra ultra ultra ultra
weapon_max_texture_quality medium high high high ultra ultra ultra
decal_quality medium medium high high high ultra ultra
directional_shadow_quality low medium medium high high ultra ultra
local_shadow_quality low low medium high high high ultra
shadow_soft_shadows low medium medium high high ultra ultra
shadow_grass_shadows low low medium high high ultra ultra
shadow_alpha_shadow_quality low medium medium high high ultra ultra
shadow_long_shadows off off on on on on on
shadow_particle_shadows off off on on on on on
global_illumination_quality low medium medium high high ultra ultra
reflection_quality low medium medium high high ultra ultra
mirror_quality low medium medium high high ultra ultra
rt_directional_shadows low low low low low medium high
rt_lod_light_shadows off off on on on on on
rt_dynamic_shadows off off on on on on on
bvh_quality medium medium high ultra ultra ultra ultra
lighting_quality high high high high high ultra ultra
particle_quality low medium medium high high ultra ultra
volumetrics_quality low low medium medium high high ultra
volumetrics_lighting_quality low low medium medium high high ultra
water_quality low medium medium high high ultra ultra
water_lighting_quality low medium medium high high ultra ultra
water_simulation_quality low medium medium high high ultra ultra
water_surface_wave_sim_quality low medium medium high high ultra ultra
tessellation low medium medium high high ultra ultra
pom_quality low medium medium high high ultra ultra
subsurface_scatter_quality low medium medium high high ultra ultra
fur_display_quality low medium medium high high ultra ultra
hair_simulation_quality low medium medium high high ultra ultra
hair_gpu_memory_budget low medium medium high high ultra ultra
deepsurface_quality low medium medium high high ultra ultra
tree_quality low medium high default default ultra ultra
imposter_quality low medium high default default ultra ultra
grass_lod 0.5 0.75 default default 1.5 1.5 2
lod_scale 0.75 default default default default 1.5 1.5
vehicle_hd_count 0 1 2 2 3 4 6
draw_scale 70% 80% 90% 100% 100% 125% 150%
crowd_density 50% 75% default default default default default
traffic_density 50% 75% default default default default default
beer_rr off off off on on on on
ray_reconstruction off off off on on on on`, "\n") {
		w := strings.Fields(l)
		m[w[0]] = [7]string(w[1:])
	}
	return m
}()

// own are settings that say what the player likes. A preset leaves them alone once they are chosen.
var own = map[string]bool{"frame_generation": true, "frame_generator": true, "frame_rate": true, "first_person": true, "reflex": true, "desired_fps": true, "upscaler": true}

func presetValues(id string) Values {
	v := Values{}
	for k, x := range schema.PS5Pro {
		if !own[k] {
			v[k] = x
		}
	}
	for k, s := range steps {
		if v[k] == "" {
			v[k] = s[3]
		}
	}
	v["path_tracing"], v["depth_of_field"] = "off", usual
	step := func(i int) {
		for k, s := range steps {
			v[k] = s[i]
		}
	}
	switch id {
	case "verylow":
		step(0)
	case "low":
		step(1)
	case "medium":
		step(2)
	case "high":
	case "veryhigh":
		step(4)
	case "ultra":
		step(5)
	case "extreme":
		step(6)
	case "cinematic":
		step(6)
		v["depth_of_field"], v["motion_blur"], v["full_reflections"] = "on", "on", "on"
		v["upscaler_mode"] = "native"
	case "raytracing", "pathtracing":
		for k, x := range schema.PS5ProRT {
			if !own[k] {
				v[k] = x
			}
		}
		if id == "pathtracing" {
			v["path_tracing"], v["upscaler_mode"] = "full", "performance"
		}
	default:
		return nil
	}
	return v
}

// buildPreset makes a preset for this card: what it cannot do is set to what it can. skipped names those.
func buildPreset(id string, h Hardware, files map[string]bool, opt Options) (p Preset, skipped []string, err error) {
	v := presetValues(id)
	if v == nil {
		return p, nil, errors.New("there is no preset " + id)
	}
	for _, n := range presetNames {
		if n[0] == id {
			p.ID, p.Name, p.About = n[0], n[1], n[2]
		}
	}
	p.Opt = Options{"steady_light": "off"}
	if v["steady_indirect_light"] == "on" { // the option of the same name decides this
		p.Opt["steady_light"] = "on"
	}
	delete(v, "steady_indirect_light")
	if id == "pathtracing" {
		opt = with(opt, "engine", "native")
		p.Opt["engine"] = "native"
	}
	// Tequila's own rules for small and other cards
	if h.VRAM < 14 && (v["texture_streaming_quality"] == "high" || v["texture_streaming_quality"] == "ultra") {
		v["texture_streaming_quality"] = "medium"
	}
	if h.Vendor != "nvidia" || h.VRAM < 10 {
		v["ray_reconstruction"], v["beer_rr"] = "off", "off"
	}
	if opt.get("console") == "series-s" || opt.get("console") == "auto" && h.VRAM < 11 {
		if v["upscaler_mode"] == "native" { // the Series S profile stops the game with it
			v["upscaler_mode"] = "ultra quality"
		}
	}
	l := locks(h, files, opt)
	for k, x := range v {
		if w := l.why(k, x); w != "" {
			v[k] = "off"
			if settingOf[k].value("off") == "" {
				v[k] = usual
			}
			skipped = append(skipped, settingOf[k].Label)
		}
		if settingOf[k].Native && opt.get("engine") != "native" && (v[k] == "off" || v[k] == usual) {
			v[k] = usual
		}
	}
	sort.Strings(skipped)
	p.Ini = v
	return p, skipped, nil
}

func with(o Options, k, v string) Options {
	n := Options{}
	for a, b := range o {
		n[a] = b
	}
	n[k] = v
	return n
}

// upscalerFor is the upscaler that fits the card, for a player who never chose one.
func upscalerFor(h Hardware, files map[string]bool) string {
	switch {
	case h.rtx() > 0 && files["dlss"]:
		return "dlss"
	case h.Vendor == "intel" && files["xess"]:
		return "xess"
	case files["fsr"]:
		return "fsr"
	}
	return ""
}

// matches tells whether the settings of now are those of a preset.
func (p Preset) matches(ini Values, opt Options) bool {
	for k, v := range p.Ini {
		n := ini[k]
		if n == "" {
			n = usual
		}
		if n != v {
			return false
		}
	}
	for k, v := range p.Opt {
		if opt.get(k) != v {
			return false
		}
	}
	return true
}

// Diff is one line of a comparison.
type Diff struct{ Key, Label, A, B string }

func compare(a, b Preset) (out []Diff) {
	keys := map[string]bool{}
	for k := range a.Ini {
		keys[k] = true
	}
	for k := range b.Ini {
		keys[k] = true
	}
	get := func(v Values, k string) string {
		if v[k] == "" {
			return usual
		}
		return v[k]
	}
	for k := range keys {
		if x, y := get(a.Ini, k), get(b.Ini, k); x != y && settingOf[k] != nil {
			out = append(out, Diff{k, first(settingOf[k].Label, k), x, y})
		}
	}
	for _, o := range options {
		if x, y := a.Opt.get(o.Key), b.Opt.get(o.Key); x != y {
			out = append(out, Diff{o.Key, o.Label, x, y})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return
}

type presetFile struct {
	Paradise string  `json:"paradisePreset"`
	Name     string  `json:"name"`
	Ini      Values  `json:"settings"`
	Opt      Options `json:"options"`
}

// notShared stay on this PC: they belong to its screens and devices.
var notShared = map[string]bool{"display": true, "resolution": true, "adapter": true, "audio_device": true, "audio_device_name": true}

func exportPreset(p Preset) []byte {
	f := presetFile{"1", p.Name, Values{}, Options{}}
	for k, v := range p.Ini {
		if !notShared[k] {
			f.Ini[k] = v
		}
	}
	for k, v := range p.Opt {
		if !notShared[k] {
			f.Opt[k] = v
		}
	}
	b, _ := json.MarshalIndent(f, "", "  ")
	return b
}

// importPreset reads a preset file of anybody. What Tequila does not know is left out.
func importPreset(b []byte) (p Preset, left int, err error) {
	var f presetFile
	if len(b) > 1<<20 || json.Unmarshal(b, &f) != nil || f.Paradise == "" {
		return p, 0, errors.New("this is not a Paradise preset")
	}
	p = Preset{Name: first(clean(f.Name, 40), "Imported"), Own: true, Ini: Values{}, Opt: Options{}}
	for k, v := range f.Ini {
		if s := settingOf[k]; s == nil || s.Launch || s.Free || notShared[k] || s.value(v) == "" {
			left++
		} else {
			p.Ini[k] = s.value(v)
		}
	}
	for k, v := range f.Opt {
		if o := optionOf[k]; o == nil || notShared[k] || !o.valid(v) {
			left++
		} else {
			p.Opt[k] = v
		}
	}
	if len(p.Ini)+len(p.Opt) == 0 {
		return p, left, errors.New("this preset has no settings Tequila knows")
	}
	return p, left, nil
}
