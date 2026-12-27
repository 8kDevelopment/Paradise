package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ModInfo is what can be told about the player's FasterMP mod without running it.
type ModInfo struct {
	Build int  // 0: unknown
	Stuck bool // it only looks for updates at an address that is switched off, so it can never update itself
}

var (
	modNewHome = []byte("https://fastermp.app/downloads")
	modOldHome = []byte("https://github.com/traidy2222/FasterMP/releases/latest/download")
	yoursRE    = regexp.MustCompile(`\byours is build (\d{1,6})\b`)
	runsRE     = regexp.MustCompile(`\bbuilds: .*\bFasterMP build (\d{1,6})\b`)
	buildRE    = regexp.MustCompile(`(?i)\bbuild\s*[:=]?\s*(\d{1,6})\b`)
	readyRE    = regexp.MustCompile(`\bresources: \d+ started in\b`)

	modMu   sync.Mutex
	modMemo struct {
		key   string
		sha   string
		stuck bool
	}
)

func number(re *regexp.Regexp, s string) int {
	if m := re.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// readMod looks at the mod in a mods folder. The file is read once and again only after it changed.
func readMod(mods string) (m ModInfo) {
	p := filepath.Join(mods, "sixm.dll")
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 512<<20 {
		return
	}
	modMu.Lock()
	defer modMu.Unlock()
	if key := fmt.Sprint(p, st.Size(), st.ModTime().UnixNano()); modMemo.key != key {
		b, err := os.ReadFile(p)
		if err != nil {
			return
		}
		modMemo.key, modMemo.sha = key, fmt.Sprintf("%x", sha256.Sum256(b))
		modMemo.stuck = bytes.Contains(b, modOldHome) && !bytes.Contains(b, modNewHome)
	}
	m.Stuck = modMemo.stuck
	// FasterMP's launcher notes the build beside the file it installed.
	var note struct {
		Build int
		Sha   string `json:"sha256"`
	}
	if b, err := os.ReadFile(filepath.Join(mods, ".sixm-launcher-state.json")); err == nil && json.Unmarshal(b, &note) == nil && strings.EqualFold(note.Sha, modMemo.sha) {
		m.Build = note.Build
		return
	}
	// Otherwise the mod's log has it after a server refused it. Older lines are about another file.
	f, err := os.Open(filepath.Join(mods, "sixm-host.log"))
	if err != nil {
		return
	}
	defer f.Close()
	if ls, err := f.Stat(); err != nil || ls.Size() > 64<<20 {
		return
	}
	s := bufio.NewScanner(f)
	s.Buffer(nil, 4<<20)
	for s.Scan() {
		if n := number(yoursRE, s.Text()); n > 0 {
			when, _, _ := strings.Cut(s.Text(), " ")
			if at, err := time.Parse(time.RFC3339Nano, when); err == nil && at.After(st.ModTime()) {
				m.Build = n
			}
		}
	}
	return
}

func (m ModInfo) name() string {
	if m.Build > 0 {
		return fmt.Sprintf("build %d", m.Build)
	}
	return "an old build"
}

const modFix = "Close the game, open the FasterMP launcher, choose this engine folder and install again: "

// old says what is wrong with a mod that cannot update itself, or "".
func (m ModInfo) old(engine string) string {
	if !m.Stuck {
		return ""
	}
	return "Your FasterMP mod is " + m.name() + " and can no longer update itself, so servers with a newer build refuse it. " + modFix + engine
}

// differs says that the player's own game does not fit a server on this PC, or "". build is the server's.
func (m ModInfo) differs(build int, engine string) string {
	switch {
	case build == 0 || m.Build == build || m.Build == 0 && !m.Stuck:
		return ""
	case m.Stuck:
		return fmt.Sprintf("Your game can't join this server yet. The server has FasterMP build %d and your game has %s, which can no longer update itself. ", build, m.name()) + modFix + engine
	}
	return fmt.Sprintf("This server has FasterMP build %d and your game has build %d. The game changes to the server's build by itself when you join.", build, m.Build)
}

// local tells whether an address the player picked is this running server. r.mu is held.
func (r *run) local(address string) bool {
	if r.invite != "" && strings.EqualFold(r.invite, address) {
		return true
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != strconv.Itoa(r.port) {
		return false
	}
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
}

// buildAt returns the build that a server running on this PC insists on, when address is that server. 0: not known.
func (h *Host) buildAt(address string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.runs {
		r.mu.Lock()
		n, ok := r.build, r.alive && r.local(address)
		r.mu.Unlock()
		if ok {
			return n
		}
	}
	return 0
}
