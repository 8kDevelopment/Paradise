package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Every change of mods is one step that can be taken back: files are only moved or added, never deleted, and
// the list from before is kept. A step that fails half way takes itself back.

type modStep struct {
	What  string      `json:"what"`
	When  string      `json:"when"`
	Moves [][2]string `json:"moves"` // from, to
	Made  [][2]string `json:"made"`  // path, SHA-256
	Old   []modRecord `json:"old"`
}

const keepSteps = 12

type modTx struct {
	b    ModBox
	step modStep
}

func (b ModBox) begin(what string, now time.Time) *modTx {
	return &modTx{b, modStep{What: what, When: ago(now), Old: b.load()}}
}

func (t *modTx) move(from, to string) error {
	if isFile(to) {
		return errors.New("two copies of " + filepath.Base(to) + " exist. Remove one first")
	}
	if err := moveFile(from, to); err != nil {
		return errors.New(filepath.Base(from) + " is in use. Close the game first")
	}
	t.step.Moves = append(t.step.Moves, [2]string{from, to})
	return nil
}

func (t *modTx) write(to string, data []byte) error {
	if err := atomicWrite(to, data); err != nil {
		return err
	}
	t.step.Made = append(t.step.Made, [2]string{to, sumOf(data)})
	return nil
}

// back takes the files of a step back. Files the step made go to aside, unless somebody changed them since.
func (s modStep) back(aside string) error {
	for i := len(s.Made) - 1; i >= 0; i-- {
		p := s.Made[i][0]
		if !isFile(p) {
			continue
		}
		if aside == "" {
			os.Remove(p)
		} else if err := moveFile(p, filepath.Join(aside, fmt.Sprintf("%d %s", i, filepath.Base(p)))); err != nil {
			return errors.New(filepath.Base(p) + " is in use. Close the game first")
		}
	}
	for i := len(s.Moves) - 1; i >= 0; i-- {
		from, to := s.Moves[i][0], s.Moves[i][1]
		if !isFile(to) || isFile(from) {
			continue
		}
		if err := moveFile(to, from); err != nil {
			return errors.New(filepath.Base(to) + " is in use. Close the game first")
		}
	}
	return nil
}

func (t *modTx) fail(err error) error {
	t.step.back("")
	t.b.save(t.step.Old)
	return err
}

// done writes the new list and keeps the step for Undo.
func (t *modTx) done(now []modRecord) error {
	if err := t.b.save(now); err != nil {
		return t.fail(err)
	}
	l := append([]modStep{t.step}, t.b.steps()...)
	b, _ := json.Marshal(l[:min(len(l), keepSteps)])
	atomicWrite(t.b.stepFile(), b)
	t.b.tidyStore()
	return nil
}

func (b ModBox) stepFile() string { return strings.TrimSuffix(b.Records, ".json") + "-undo.json" }

func (b ModBox) steps() (l []modStep) {
	x, _ := os.ReadFile(b.stepFile())
	json.Unmarshal(x, &l)
	return
}

// undo takes the last step back and returns its name.
func (b ModBox) undo(now time.Time) (string, error) {
	l := b.steps()
	if len(l) == 0 {
		return "", errors.New("there is nothing to undo")
	}
	s := l[0]
	for _, m := range s.Moves { // look first, so that nothing is done by half
		if isFile(m[0]) && isFile(m[1]) && !slices.ContainsFunc(s.Made, func(x [2]string) bool { return x[0] == m[0] }) {
			return "", errors.New(filepath.Base(m[0]) + " was put back by hand since then, so this cannot be undone")
		}
	}
	if err := s.back(filepath.Join(b.mods(), "removed", now.Format("20060102-150405")+" undone")); err != nil {
		return "", err
	}
	if err := b.save(s.Old); err != nil {
		return "", err
	}
	x, _ := json.Marshal(l[1:])
	atomicWrite(b.stepFile(), x)
	b.tidyStore()
	return s.What, nil
}

// ---- runtime files that several mods bring ----

// shared are libraries that mods of all kinds bring along. One copy of the same file is enough for all of them.
var sharedRE = regexp.MustCompile(`(?i)^(ucrtbase|sqlite3|uikit|dxcompiler|dxil|(vcruntime140|msvcp140|python3|libcrypto-|libssl-|libffi-|zlib|zstd|sdl|openal|api-ms-win-).*)\.dll$`)

func isShared(f string) bool { return sharedRE.MatchString(filepath.Base(f)) }

func (b ModBox) store() string { return filepath.Join(filepath.Dir(b.Records), "Mod runtimes") }

func (b ModBox) blob(sha string) string { return filepath.Join(b.store(), sha+".bin") }

// keepBlob remembers the content of a library, for the day the mod that brought it goes.
func (b ModBox) keepBlob(data []byte) error {
	p := b.blob(sumOf(data))
	if isFile(p) {
		return nil
	}
	return atomicWrite(p, data)
}

// tidyStore deletes libraries that no mod and no Undo needs any more.
func (b ModBox) tidyStore() {
	used := map[string]bool{}
	take := func(l []modRecord) {
		for _, r := range l {
			for _, s := range r.Shared {
				used[s] = true
			}
		}
	}
	take(b.load())
	for _, s := range b.steps() {
		take(s.Old)
	}
	es, _ := os.ReadDir(b.store())
	for _, e := range es {
		if n, ok := strings.CutSuffix(e.Name(), ".bin"); ok && len(n) == 64 && !used[n] {
			os.Remove(filepath.Join(b.store(), e.Name()))
		}
	}
}

func (b ModBox) isOn(r modRecord) bool {
	plain := onlyData(r.Files)
	return slices.ContainsFunc(r.Files, func(f string) bool { return (isActive(f) || plain) && isFile(f) && b.patchOff(f) == "" })
}

// handOver gives every library to a mod that needs it, once the mod that brought it is off or gone. l is the list
// after the change, and away tells which mods do not count.
func (t *modTx) handOver(l []modRecord, away func(modRecord) bool) error {
	b := t.b
	have := map[string]bool{}
	for _, r := range l {
		if !away(r) {
			for _, f := range r.Files {
				have[strings.ToLower(f)] = true
			}
		}
	}
	for i := range l {
		if away(l[i]) || len(l[i].Shared) == 0 {
			continue
		}
		for f, sha := range l[i].Shared {
			if have[strings.ToLower(f)] {
				continue
			}
			if !isFile(f) {
				data, err := os.ReadFile(b.blob(sha))
				if err != nil || sumOf(data) != sha {
					return errors.New(filepath.Base(f) + " is missing for " + l[i].Name + ". Install that mod again")
				}
				if err := t.write(f, data); err != nil {
					return err
				}
			}
			have[strings.ToLower(f)] = true
			keep := map[string]string{}
			for k, v := range l[i].Shared {
				if k != f {
					keep[k] = v
				}
			}
			l[i].Shared, l[i].Files, l[i].Hash = keep, append(slices.Clone(l[i].Files), f), withHash(l[i].Hash, f, sha)
		}
	}
	return nil
}

func withHash(h map[string]string, f, sha string) map[string]string {
	n := map[string]string{f: sha}
	for k, v := range h {
		if k != f {
			n[k] = v
		}
	}
	return n
}

// ---- files changed by hand ----

var hashMemo struct {
	sync.Mutex
	m map[string]string
}

func sumOf(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// quickSHA reads a file again only when its size or time changed.
func quickSHA(p string) string {
	k := stampOf(p)
	hashMemo.Lock()
	defer hashMemo.Unlock()
	if s := hashMemo.m[k]; s != "" {
		return s
	}
	s, err := fileSHA(p)
	if err != nil {
		return ""
	}
	if hashMemo.m == nil || len(hashMemo.m) > 4000 {
		hashMemo.m = map[string]string{}
	}
	hashMemo.m[k] = s
	return s
}

// changedFiles lists what somebody else changed since Paradise installed the mod. Settings are the player's own.
func (b ModBox) changedFiles(r modRecord) (out []string) {
	for f, sha := range r.Hash {
		p := f
		if !isFile(p) {
			if p = b.offAt(f); p == "" {
				continue
			}
		}
		if !isSetting(f) && quickSHA(p) != sha {
			out = append(out, f)
		}
	}
	sortStrings(out)
	return
}

// accept takes the changed files as they are now.
func (b ModBox) accept(m Mod, now time.Time) error {
	t := b.begin("Changes accepted: "+m.Name, now)
	l := b.load()
	for i := range l {
		if !slices.ContainsFunc(l[i].Files, func(f string) bool { return strings.EqualFold(f, m.Files[0]) }) {
			continue
		}
		for _, f := range b.changedFiles(l[i]) {
			p := f
			if !isFile(p) {
				p = b.offAt(f)
			}
			l[i].Hash = withHash(l[i].Hash, f, quickSHA(p))
		}
	}
	return t.done(l)
}

// ---- patches for Native: byte ranges laid over what it reads. No game file is changed ----

var patchHead = []byte("LCP1")

// checkPatch reads an LCP1 file with Tequila's own rules.
func checkPatch(b []byte) error {
	const most = 16 << 20
	bad := func(s string) error { return errors.New(s) }
	if len(b) < 8 || string(b[:4]) != string(patchHead) {
		return bad("it is not an LCP1 patch")
	}
	n := binary.LittleEndian.Uint32(b[4:])
	b = b[8:]
	if n == 0 || n > 4096 {
		return bad("it has too many or no parts")
	}
	total := 0
	for ; n > 0; n-- {
		if len(b) < 2 {
			return bad("it ends too soon")
		}
		l := int(binary.LittleEndian.Uint16(b))
		if b = b[2:]; len(b) < l+76 {
			return bad("it ends too soon")
		}
		f := strings.ToLower(strings.ReplaceAll(string(b[:l]), `\`, "/"))
		if !utf8.ValidString(f) || !safePath(f) || path.Ext(f) != ".rpf" {
			return bad("it names a file that is no archive of the game")
		}
		b = b[l+8:]
		k := int(binary.LittleEndian.Uint32(b))
		if total += k; k == 0 || k > most || total > 64<<20 || len(b) < 68+k {
			return bad("a part is empty, too large or not complete")
		}
		if s := sha256.Sum256(b[68 : 68+k]); string(s[:]) != string(b[36:68]) {
			return bad("it is damaged")
		}
		b = b[68+k:]
	}
	if len(b) > 0 {
		return bad("there is more in it than there should be")
	}
	return nil
}

func isPatch(f string) bool { return strings.EqualFold(filepath.Ext(f), ".patch") }

// isActive is a file that makes a mod a mod.
func isActive(f string) bool {
	return isCode(f) || isPatch(f) || strings.EqualFold(filepath.Base(f), "vise.mod.json")
}

// onlyData is true for mods of textures and models alone, which VISE reads. All their files are turned off.
func onlyData(l []string) bool { return !slices.ContainsFunc(l, isActive) }

// patchOff is the note that turns the patches of a package off, or "". Tequila looks for it beside "patches".
func (b ModBox) patchOff(f string) string {
	if !isPatch(f) {
		return ""
	}
	if p := filepath.Join(filepath.Dir(filepath.Dir(f)), "disabled.txt"); isFile(p) {
		return p
	}
	return ""
}

// ---- VISE for Native ----

var nativeDirs = regexp.MustCompile(`(?i)^(scripts|plugins|profiles|packages|mods/(textures|stream|audio|fonts|intimacy|rpf|common))/`)

// mirror adds the copies Native reads from its own folder, when VISE runs there or comes with this mod.
func (b ModBox) mirror(p *ModPlan) {
	_, brings := p.Files["vise_core.dll"]
	if !brings && !isFile(filepath.Join(b.Dir, "native", "vise_core.dll")) {
		return
	}
	for f, data := range p.Files {
		if strings.HasPrefix(f, "native/") {
			continue
		}
		to := "native/" + f
		if _, there := p.Files[to]; there {
			continue
		}
		if nativeDirs.MatchString(f) || brings && !strings.Contains(f, "/") {
			p.Files[to] = data
		}
	}
	p.order()
}
