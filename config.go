package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Config is Paradise's own memory. It lies in %LOCALAPPDATA%\Paradise\paradise.json. ParadiseMP reads the first
// two values and Opt["mods"].
type Config struct {
	Engine   string   `json:"tequila"` // the chosen Tequila folder
	Game     string   `json:"game"`    // the chosen game_scarlett_master.exe
	Opt      Options  `json:"options"`
	Preset   string   `json:"preset"`
	Custom   []Preset `json:"presets"`
	Lang     string   `json:"language"`
	Look     Look     `json:"look"`
	Minimise bool     `json:"minimise"` // while the game runs
	Boost    bool     `json:"boost"`    // the game goes first
	Backup   bool     `json:"backup"`   // copy the saves at every start
	Updates  bool     `json:"updates"`  // look for updates at the start
	Tests    bool     `json:"tests"`    // also show test versions of Tequila
	Dev      bool     `json:"dev"`      // also ask the test page of Tequila's makers. Off until the player wants it
	Notify   bool     `json:"notify"`
	Seen     string   `json:"seen"`      // the version whose news were shown
	Hash     string   `json:"gameHash"`  // stamp|hash of the game, so it is read only once
	Verified string   `json:"verified"`  // stamp|result of the last full check of Tequila
	Profile  string   `json:"nvprofile"` // build whose NVIDIA profile is set
	Prepared string   `json:"prepared"`  // build and driver the Classic shaders were made for
	Left     int      `json:"left"`      // Classic shaders the last game left unbuilt for the card, -1 when it never ran since they were translated
	Pack     string   `json:"pack"`      // build that Native's render.pack was made for
	Lost     bool     `json:"lost"`      // the last game lost the graphics card
	Last     *Played  `json:"last"`
	History  []Event  `json:"history"` // installs, updates and rollbacks
}

type Look struct {
	Accent string `json:"accent"` // "purple", "blue" or "cyan"
	Glass  bool   `json:"glass"`
	Motion bool   `json:"motion"`
	Dense  bool   `json:"dense"`
}

type Played struct {
	When string `json:"when"`
	Took int    `json:"minutes"`
	Mode string `json:"mode"`
	End  string `json:"end"` // "" when it ended well
}

type Event struct {
	When string `json:"when"`
	What string `json:"what"`
}

func freshConfig() Config {
	return Config{Opt: Options{}, Lang: "", Look: Look{"purple", true, true, false}, Minimise: true, Boost: false, Backup: true, Updates: true, Notify: true, Custom: []Preset{}}
}

func configFile(dir string) string { return filepath.Join(dir, "paradise.json") }

// loadConfig reads the configuration. The first time it takes the chosen game over from Paradise 1; that file stays.
func loadConfig(dir string) Config {
	c := freshConfig()
	b, err := os.ReadFile(configFile(dir))
	if err != nil || json.Unmarshal(b, &c) != nil {
		if err == nil { // damaged: keep it to look at, and start fresh
			os.Rename(configFile(dir), configFile(dir)+".damaged")
			c = freshConfig()
		}
		var old struct{ Game string }
		if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil && json.Unmarshal(b, &old) == nil && strings.EqualFold(filepath.Base(old.Game), gameExe) {
			c.Game = old.Game
		}
	}
	if c.Opt == nil {
		c.Opt = Options{}
	}
	for k, v := range c.Opt {
		if o := optionOf[k]; o == nil || !o.valid(v) {
			delete(c.Opt, k)
		}
	}
	return c
}

func (c Config) save(dir string) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(configFile(dir), b)
}

// folderOf is a folder of Tequila's: beside the program when it is there, else in the player's app data.
func folderOf(engine, local, name string) string {
	if p := filepath.Join(engine, name); engine != "" && isDir(p) {
		return p
	}
	return filepath.Join(local, "larp", name)
}
