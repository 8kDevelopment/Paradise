package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Everything needed to play through Paradise.exe, which owns the engine, the game file and the graphics settings.
// ParadiseMP only finds it, says which server was chosen, and starts it with --play.

var (
	inviteRE = regexp.MustCompile(`^sixm(-[A-Za-z0-9]{4}){3}$`)
	pinRE    = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)
)

func validTarget(s string) bool { return validAddress(s) || inviteRE.MatchString(s) }

func isFile(p string) bool {
	st, err := os.Stat(p)
	return p != "" && err == nil && st.Mode().IsRegular()
}

func firstFile(paths ...string) string {
	for _, p := range paths {
		if isFile(p) {
			return p
		}
	}
	return ""
}

// Setup is what the page shows under "Ready to play".
type Setup struct {
	Paradise string `json:"paradise"` // full path of Paradise.exe
	Engine   string `json:"engine"`   // folder of the engine
	Game     bool   `json:"game"`     // the game file is chosen in Paradise
	Mod      bool   `json:"mod"`      // the multiplayer mod is in the engine's mods folder
	ModsOn   bool   `json:"mods_on"`  // mods are not switched off in Paradise
	ModOld   string `json:"mod_old"`  // why the mod has to be installed again, or ""
	ModBuild int    `json:"mod_build"`
	info     ModInfo
}

func (a *App) setup() Setup {
	var c struct {
		Tequila, Game string
		Options       map[string]string
	}
	if b, err := os.ReadFile(filepath.Join(a.local, "Paradise", "paradise.json")); err == nil {
		json.Unmarshal(b, &c)
	}
	// Paradise 2 names its engine folder. Before it was opened once, Tequila can lie beside the two programs.
	engine := ""
	for _, d := range []string{c.Tequila, filepath.Join(a.here, "Tequila")} {
		if d != "" && engine == "" {
			engine = firstFile(filepath.Join(d, "tequila.exe"))
		}
	}
	s := Setup{Game: isFile(c.Game), ModsOn: c.Options["mods"] != "off"}
	look := []string{filepath.Join(a.here, "Paradise.exe"), filepath.Join(a.here, "Paradise", "Paradise.exe")}
	if engine != "" {
		s.Engine = filepath.Dir(engine)
		look = append(look, filepath.Join(s.Engine, "Paradise.exe"))
		mods := filepath.Join(s.Engine, "mods")
		if m := os.Getenv("LARP_MODS_DIR"); m != "" {
			mods = m
		}
		s.Mod = isFile(filepath.Join(mods, "sixm.dll")) && isFile(filepath.Join(mods, "sixm_host.dll"))
		if s.Mod {
			s.info = readMod(mods)
			s.ModBuild, s.ModOld = s.info.Build, s.info.old(s.Engine)
		}
	}
	if s.Paradise = firstFile(look...); s.Paradise == "" {
		s.Paradise = storedParadise(filepath.Join(a.local, "Paradise", "launcher"))
	}
	return s
}

// storedParadise returns the newest of the copies Paradise keeps of itself.
func storedParadise(dir string) string {
	best, at := "", "0.0.0"
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		v, ok := strings.CutPrefix(e.Name(), "Paradise-")
		if v, ok2 := strings.CutSuffix(v, ".exe"); ok && ok2 && newer(v, at) {
			best, at = filepath.Join(dir, e.Name()), v
		}
	}
	return best
}

// missing says what the player still has to do, or "".
func (s Setup) missing(server bool) string {
	switch {
	case s.Paradise == "":
		return "Paradise.exe was not found. Put it in the same folder as ParadiseMP.exe."
	case s.Engine == "":
		return "Tequila is not set up. Open Paradise and press Connect Tequila."
	case !s.Game:
		return "Open Paradise and press Connect the game first."
	case server && !s.Mod:
		return "The multiplayer mod is missing. Put sixm.dll and sixm_host.dll in " + filepath.Join(s.Engine, "mods") + "."
	case server && !s.ModsOn:
		return "Mods are switched off in Paradise. Open Paradise and turn them on, then press Play again."
	}
	return ""
}

func serverMode(s Server) string {
	n := strings.ToLower(strings.TrimSpace(s.Name))
	switch {
	case s.Mode == "free" || s.Mode == "story" || s.Mode == "any":
		return s.Mode
	case strings.HasSuffix(n, " (free roam)"):
		return "free"
	case strings.HasSuffix(n, " (story mode)"):
		return "story"
	}
	return "any"
}

func (a *App) joinFile() string {
	return filepath.Join(a.local, "larp", "mods-data", "sixm", "launch-join.txt")
}

// choose leaves the chosen server for the multiplayer mod. The mod checks that it is the same server by
// its fingerprint, so without one the player joins inside the game. An old choice never stays behind.
func (a *App) choose(s *Server) (bool, error) {
	if err := os.Remove(a.joinFile()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if s == nil || !validAddress(s.Address) || !pinRE.MatchString(s.Fingerprint) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(a.joinFile()), 0o755); err != nil {
		return false, err
	}
	tmp := a.joinFile() + ".tmp"
	if err := os.WriteFile(tmp, []byte(s.Address+" "+strings.ToLower(s.Fingerprint)+" "+serverMode(*s)+"\n"), 0o600); err != nil {
		return false, err
	}
	return true, os.Rename(tmp, a.joinFile())
}
