package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The keys of Tequila's own functions, as lines in bindings.ini. A game control on the same key has it first.

type Hotkey struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	About string `json:"about"`
	Usual string `json:"usual"`
	Key   string `json:"key"` // "" when it is off
	Taken string `json:"taken"`
}

var hotkeys = []Hotkey{
	{ID: "ToggleNeuralRendering", Label: "Neural Rendering", About: "Turns DLSS 5 Neural Rendering on or off.", Usual: "F3"},
	{ID: "ToggleOnFoot", Label: "Keyboard driving", About: "Changes the keys between driving and walking.", Usual: "F5"},
	{ID: "ToggleCursorLock", Label: "Release the mouse", About: "Lets the mouse leave the game window, and takes it back.", Usual: "F6"},
	{ID: "ToggleFirstPerson", Label: "First person", About: "Changes between first and third person.", Usual: "F7"},
	{ID: "CycleAutoCenter", Label: "Vehicle camera", About: "Goes through the ways the camera centers behind a car.", Usual: "F8"},
	{ID: "Screenshot", Label: "Screenshot", About: "Saves a picture as PNG. Only in Native mode.", Usual: "F12"},
}

var keyRE = regexp.MustCompile(`(?i)^([A-Z0-9]|F([1-9]|1[0-2])|Num[0-9]|Backspace|Tab|Enter|[LR]?Shift|[LR]?Ctrl|CapsLock|Esc|Space|PageUp|PageDown|End|Home|Insert|Delete|Left|Up|Right|Down)$`)

// binding reads one line of the file. Lines in a section belong to another tool.
func bindingLines(text string, each func(i int, key, val string)) {
	for i, l := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		s := strings.TrimSpace(l)
		if strings.HasPrefix(s, "[") {
			return
		}
		if s == "" || s[0] == '#' || s[0] == ';' {
			continue
		}
		if k, v, ok := strings.Cut(s, "="); ok {
			v, _, _ = strings.Cut(v, "#")
			v, _, _ = strings.Cut(v, ";")
			each(i, strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
}

func sides(k string) []string {
	k = strings.ToLower(k)
	if k == "shift" || k == "ctrl" {
		return []string{"l" + k, "r" + k}
	}
	return []string{k}
}

func readHotkeys(text string) []Hotkey {
	at, others := map[string]string{}, map[string]string{} // others: key, the control that has it
	bindingLines(text, func(_ int, k, v string) {
		for _, h := range hotkeys {
			if strings.EqualFold(k, h.ID) {
				if strings.EqualFold(v, "none") {
					v = ""
				}
				at[h.ID] = v + "\x00" // there is a line, even an empty one
				return
			}
		}
		for _, x := range strings.Split(v, ",") {
			for _, s := range sides(strings.TrimSpace(x)) {
				if s != "" && s != "none" {
					others[s] = k
				}
			}
		}
	})
	out := make([]Hotkey, len(hotkeys))
	for i, h := range hotkeys {
		h.Key = h.Usual
		if v, ok := at[h.ID]; ok {
			h.Key = strings.TrimSuffix(v, "\x00")
		}
		for _, x := range strings.Split(h.Key, ",") {
			for _, s := range sides(strings.TrimSpace(x)) {
				if c := others[s]; c != "" && keyRE.MatchString(s) {
					h.Taken = c
				}
			}
		}
		out[i] = h
	}
	return out
}

// setHotkey changes one line of the file and leaves every other as it is.
func setHotkey(text, id, key string) (string, error) {
	var h *Hotkey
	for i := range hotkeys {
		if hotkeys[i].ID == id {
			h = &hotkeys[i]
		}
	}
	switch {
	case h == nil:
		return "", errors.New("Tequila has no such key")
	case key != "" && (!keyRE.MatchString(key) || strings.EqualFold(key, "F10")):
		return "", errors.New("this key cannot be used. F10 opens Tequila's menu, and the mouse belongs to the game")
	}
	if key != "" {
		for _, o := range readHotkeys(text) {
			if o.ID != id && strings.EqualFold(o.Key, key) {
				return "", errors.New(key + " is already used for " + o.Label)
			}
		}
	}
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	line := id + " = " + first(key, "none")
	drop, put := map[int]bool{}, -1
	bindingLines(strings.Join(lines, "\n"), func(i int, k, _ string) {
		if strings.EqualFold(k, id) {
			drop[i], put = true, i
		}
	})
	if put < 0 { // before the first section, or at the end
		put = len(lines)
		for i, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), "[") {
				put = i
				break
			}
		}
		for put > 0 && strings.TrimSpace(lines[put-1]) == "" {
			put--
		}
		lines = append(lines[:put], append([]string{line}, lines[put:]...)...)
		return strings.Join(lines, nl), nil
	}
	var out []string
	for i, l := range lines {
		if i == put {
			out = append(out, line)
		} else if !drop[i] {
			out = append(out, l)
		}
	}
	return strings.Join(out, nl), nil
}

func (a *App) keysFile() string {
	c := a.conf()
	if c.Game == "" {
		return filepath.Join(a.data(), "bindings.ini")
	}
	return ensureBindings(c.Game, a.data())
}

func (a *App) keysText() string {
	t, _ := readText(a.keysFile())
	if len(t) > 64<<10 {
		return ""
	}
	return t
}

// saveKeys writes the file and keeps the one before. A file in the game folder is the player's to change.
func (a *App) saveKeys(text string, now time.Time) error {
	if len(text) > 64<<10 || strings.ContainsRune(text, 0) {
		return errors.New("this is no list of keys")
	}
	p := a.keysFile()
	if g := a.conf().Game; g != "" && inside(p, filepath.Dir(g)) {
		return errors.New("your keys are in bindings.ini in the game folder, and Paradise changes nothing there. Move that file away first")
	}
	old, err := readText(p)
	if err != nil {
		return err
	}
	if old == text {
		return nil
	}
	if old != "" {
		if err := atomicWrite(filepath.Join(a.iniBackups(), "keys-"+now.Format("20060102-150405")+".ini"), []byte(old)); err != nil {
			return err
		}
		if m, _ := filepath.Glob(filepath.Join(a.iniBackups(), "keys-*.ini")); len(m) > keepIni {
			sortStrings(m)
			for _, f := range m[:len(m)-keepIni] {
				os.Remove(f)
			}
		}
	}
	return atomicWrite(p, []byte(text))
}

func hotkeySet(a *App, in In) (any, error) {
	t, err := setHotkey(a.keysText(), in.s("id"), in.s("key"))
	if err != nil {
		return nil, err
	}
	defer a.changed()
	return nil, a.saveKeys(t, time.Now())
}
