package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The Database tab. A FasterMP server keeps its scripts' data in SQLite files of its own and has commands for them.
// A MySQL or MariaDB server can only be used by a server program that knows how, so that is looked up in the program.

type Abilities struct {
	MySQL bool              `json:"mysql"`
	Usage map[string]string `json:"usage"` // how the program writes its own commands
}

var usageRE = regexp.MustCompile(`\bdb (restore|import) [<\[][ -~]{1,120}`)

func readAbilities(b []byte) Abilities {
	a := Abilities{Usage: map[string]string{}}
	for _, s := range []string{"caching_sha2_password", "mysql_native_password", "mysql_common", "sqlx-mysql"} { // the sign-in of MySQL, or a known driver
		a.MySQL = a.MySQL || bytes.Contains(b, []byte(s))
	}
	for _, m := range usageRE.FindAllSubmatch(b, 50) {
		s := string(m[0])
		end, depth := 0, 0
		for i, r := range s { // only the command and its <parts>, not the text after it
			switch r {
			case '<', '[':
				depth++
			case '>', ']':
				if depth--; depth == 0 {
					end = i + 1
				}
			default:
				if depth == 0 && end > 0 && r != ' ' {
					goto done
				}
			}
			if depth < 0 {
				break
			}
		}
	done:
		if k := string(m[1]); end > 0 && a.Usage[k] == "" {
			a.Usage[k] = s[:end]
		}
	}
	return a
}

func (h *Host) abilities(exe string) Abilities {
	st, err := os.Stat(exe)
	if err != nil {
		return Abilities{Usage: map[string]string{}}
	}
	key := fmt.Sprint(exe, st.Size(), st.ModTime().UnixNano())
	h.mu.Lock()
	a, ok := h.able[key]
	h.mu.Unlock()
	if !ok {
		b, err := os.ReadFile(exe)
		if err != nil {
			return Abilities{Usage: map[string]string{}}
		}
		a = readAbilities(b)
		h.mu.Lock()
		h.able[key] = a
		h.mu.Unlock()
	}
	return a
}

type dbFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Time int64  `json:"time"`
}

// databases finds the server's SQLite files by what is in them, wherever the program keeps them.
func (h *Host) databases(id string) []dbFile {
	out, seen := []dbFile{}, 0
	root := h.folder(id)
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if seen++; seen > 40000 || len(out) >= 200 {
			return filepath.SkipAll
		}
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".db", ".db3", ".sqlite", ".sqlite3":
		default:
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		head := make([]byte, 16)
		if _, err := io.ReadFull(f, head); err != nil || string(head) != "SQLite format 3\x00" {
			return nil
		}
		if i, err := d.Info(); err == nil {
			rel, _ := filepath.Rel(root, p)
			out = append(out, dbFile{filepath.ToSlash(rel), i.Size(), i.ModTime().Unix()})
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// DBServer is a MySQL or MariaDB server. The password goes in, but never back to the page.
type DBServer struct {
	Kind     string `json:"kind"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
	HasPass  bool   `json:"has_password"`
	Prefix   string `json:"prefix"`
	Other    bool   `json:"other"` // an address of another kind, such as PostgreSQL
}

func readDB(t *toml) *DBServer {
	s := t.str("database", "url", "")
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "mysql" && u.Scheme != "mariadb" {
		return &DBServer{Other: true}
	}
	d := &DBServer{Kind: u.Scheme, Host: u.Hostname(), Port: 3306, User: u.User.Username(), Prefix: strings.Trim(u.Path, "/")}
	d.Password, d.HasPass = u.User.Password()
	if n, err := strconv.Atoi(u.Port()); err == nil {
		d.Port = n
	}
	return d
}

var (
	dbHostRE   = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?|[0-9A-Fa-f:]{2,45})$`)
	dbPrefixRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)
)

func (d *DBServer) check() error {
	d.Host, d.User, d.Prefix = strings.Trim(strings.TrimSpace(d.Host), "[]"), strings.TrimSpace(d.User), strings.TrimSpace(d.Prefix)
	switch {
	case d.Kind != "mysql" && d.Kind != "mariadb":
		return errors.New("Choose MySQL or MariaDB.")
	case !dbHostRE.MatchString(d.Host):
		return errors.New("Write the address of the database server, for example 127.0.0.1. The port has its own box.")
	case d.Port < 1 || d.Port > 65535:
		return errors.New("The usual port is 3306.")
	case d.User == "" || len(d.User) > 80:
		return errors.New("Write the user name for the database.")
	case !dbPrefixRE.MatchString(d.Prefix):
		return errors.New("The database name starts with a letter and has only letters, digits and _, up to 32.")
	}
	return nil
}

func (d *DBServer) url() string {
	u := url.URL{Scheme: d.Kind, User: url.UserPassword(d.User, d.Password), Host: net.JoinHostPort(d.Host, strconv.Itoa(d.Port)), Path: "/" + d.Prefix}
	return u.String()
}

// greet asks a MySQL or MariaDB server for its version. It says that before any sign-in, so no password is sent.
func greet(host string, port int) (string, error) {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 5*time.Second)
	if err != nil {
		return "", errors.New("Nothing answers at " + net.JoinHostPort(host, strconv.Itoa(port)) + ". Is the database running, and is the port right?")
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	odd := errors.New("Something answers there, but it is not MySQL or MariaDB.")
	head := make([]byte, 4)
	if _, err := io.ReadFull(c, head); err != nil {
		return "", odd
	}
	n := int(binary.LittleEndian.Uint32([]byte{head[0], head[1], head[2], 0}))
	if n < 3 || n > 4096 || head[3] != 0 {
		return "", odd
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c, b); err != nil {
		return "", odd
	}
	if b[0] == 0xff { // for example a PC that may not connect
		return "", errors.New("The database refused this PC: " + tidy(string(b[3:])))
	}
	end := bytes.IndexByte(b, 0)
	if b[0] != 10 || end < 2 || end > 200 {
		return "", odd
	}
	v := tidy(string(b[1:end]))
	if strings.Contains(strings.ToLower(v), "mariadb") {
		v = strings.TrimPrefix(v, "5.5.5-") // an old habit of MariaDB
		if olderThan(v, 10, 6) {
			return "", errors.New("This is MariaDB " + v + ". MariaDB 10.6 or newer is needed.")
		}
		return "MariaDB " + v, nil
	}
	if olderThan(v, 8, 0) {
		return "", errors.New("This is MySQL " + v + ". MySQL 8 or newer is needed.")
	}
	return "MySQL " + v, nil
}

func olderThan(v string, major, minor int) bool {
	m := regexp.MustCompile(`^(\d+)\.(\d+)`).FindStringSubmatch(v)
	if m == nil {
		return false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	return a < major || a == major && b < minor
}

func (h *Host) dbPage(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !h.id(w, id) {
		return
	}
	t, err := h.config(id)
	if err != nil {
		fail(w, say(err))
		return
	}
	d := readDB(t)
	if d != nil {
		d.Password = ""
	}
	a := h.abilities(filepath.Join(h.folder(id), serverExe))
	reply(w, map[string]any{"files": h.databases(id), "able": a, "server": d})
}

// dbSet tests, saves or removes a MySQL or MariaDB server.
func (h *Host) dbSet(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var q struct {
		Do     string   `json:"do"`
		Server DBServer `json:"server"`
	}
	if !h.id(w, id) {
		return
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		fail(w, "Those settings couldn't be read.")
		return
	}
	t, err := h.config(id)
	msg := ""
	if err == nil {
		switch q.Do {
		case "test":
			if err = q.Server.check(); err == nil {
				msg, err = greet(q.Server.Host, q.Server.Port)
			}
		case "save":
			if !h.abilities(filepath.Join(h.folder(id), serverExe)).MySQL {
				err = errors.New("This server program can't use MySQL or MariaDB. Its built-in database keeps working.")
			} else if err = q.Server.check(); err == nil {
				if old := readDB(t); q.Server.Password == "" && old != nil && old.HasPass {
					if old.Host != q.Server.Host || old.Port != q.Server.Port || old.User != q.Server.User {
						err = errors.New("Write the password again, because the address or user changed.")
					}
					q.Server.Password = old.Password
				}
				if err == nil {
					if err = t.set("database", "url", q.Server.url()); err == nil {
						err = h.saveConfig(id, t)
					}
				}
			}
		case "builtin":
			t.unset("database", "url")
			if err = h.saveConfig(id, t); err == nil {
				os.Remove(filepath.Join(h.folder(id), "server.toml.bak")) // it still has the password
			}
		default:
			err = errors.New("Unknown action.")
		}
	}
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]any{"text": msg, "restart": h.state(id) == "running"})
}

// uploadSQL puts a dump into the server's folder, where its db import command can read it.
func (h *Host) uploadSQL(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !h.id(w, id) {
		return
	}
	name := regexp.MustCompile(`[^A-Za-z0-9_-]+`).ReplaceAllString(strings.TrimSuffix(r.URL.Query().Get("name"), ".sql"), "_")
	name = strings.Trim(name[:min(len(name), 60)], "_")
	if name == "" {
		name = "import"
	}
	up, err := h.receive(r.Body)
	if err == nil {
		defer os.Remove(up)
		var f *os.File
		if f, err = os.Open(up); err == nil {
			b := make([]byte, 4096)
			n, _ := io.ReadFull(f, b)
			f.Close()
			if n == 0 || bytes.IndexByte(b[:n], 0) >= 0 {
				err = errors.New("This is not a .sql text file. Export your database as SQL first, not compressed.")
			}
		}
		if err == nil {
			err = copyFile(up, filepath.Join(h.folder(id), name+".sql"))
		}
	}
	if err != nil {
		fail(w, say(err))
		return
	}
	reply(w, map[string]string{"file": name + ".sql"})
}
