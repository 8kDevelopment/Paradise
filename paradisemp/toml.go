package main

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// A small editor for the server's settings files. It changes single values and leaves every other line,
// comment and setting as the owner wrote it.

var (
	tomlHead = regexp.MustCompile(`^\s*\[+\s*([^\]]+?)\s*\]+\s*(#.*)?$`)
	tomlKey  = regexp.MustCompile(`^\s*([A-Za-z0-9_-]+)\s*=\s*(.*)$`)
	errHand  = errors.New("this value is written in a way ParadiseMP can't change. Edit it in the file")
)

// tomlFind returns the lines of a value (from, up to but not including to) and its text.
func tomlFind(lines []string, section, key string) (from, to int, val string) {
	at := ""
	for i := 0; i < len(lines); i++ {
		if m := tomlHead.FindStringSubmatch(lines[i]); m != nil {
			at = m[1]
			continue
		}
		m := tomlKey.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		end, v := i+1, m[2]
		for strings.HasPrefix(v, "[") && !listClosed(v) && end < len(lines) {
			v += "\n" + lines[end]
			end++
		}
		if at == section && m[1] == key {
			return i, end, strings.TrimSpace(v)
		}
		i = end - 1
	}
	return -1, -1, ""
}

// listClosed is true when a list has its closing bracket, outside of texts and comments.
func listClosed(v string) bool {
	depth, quote, esc := 0, rune(0), false
	for _, r := range v {
		switch {
		case esc:
			esc = false
		case quote == '#':
			if r == '\n' {
				quote = 0
			}
		case quote != 0:
			if r == '\\' && quote == '"' {
				esc = true
			} else if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'' || r == '#':
			quote = r
		case r == '[':
			depth++
		case r == ']':
			if depth--; depth == 0 {
				return true
			}
		}
	}
	return false
}

var tomlText = regexp.MustCompile(`^(?:"((?:[^"\\\n]|\\.)*)"|'([^'\n]*)')`)

func tomlString(v string) (string, bool) {
	if strings.HasPrefix(v, `"""`) || strings.HasPrefix(v, "'''") {
		return "", false
	}
	m := tomlText.FindStringSubmatch(v)
	if m == nil {
		return "", false
	}
	if strings.HasPrefix(v, "'") {
		return m[2], true
	}
	var s string
	err := json.Unmarshal([]byte(`"`+m[1]+`"`), &s)
	return s, err == nil
}

type toml struct{ lines []string }

func parseToml(b string) *toml {
	return &toml{strings.Split(strings.ReplaceAll(strings.TrimPrefix(b, "\ufeff"), "\r\n", "\n"), "\n")}
}
func (t *toml) String() string { return strings.Join(t.lines, "\n") }

func (t *toml) raw(section, key string) string {
	_, _, v := tomlFind(t.lines, section, key)
	return v
}
func (t *toml) str(section, key, def string) string {
	if s, ok := tomlString(t.raw(section, key)); ok {
		return s
	}
	return def
}
func plain(v string) string { v, _, _ = strings.Cut(v, "#"); return strings.TrimSpace(v) }
func (t *toml) flag(section, key string, def bool) bool {
	if b, err := strconv.ParseBool(plain(t.raw(section, key))); err == nil {
		return b
	}
	return def
}
func (t *toml) num(section, key string, def float64) float64 {
	if f, err := strconv.ParseFloat(plain(t.raw(section, key)), 64); err == nil {
		return f
	}
	return def
}
func (t *toml) list(section, key string) []string {
	out := []string{}
	v := t.raw(section, key)
	for i := 0; i < len(v); {
		switch v[i] {
		case '#':
			if n := strings.IndexByte(v[i:], '\n'); n >= 0 {
				i += n
			} else {
				return out
			}
		case '"', '\'':
			m := tomlText.FindString(v[i:])
			if m == "" {
				return out
			}
			if s, ok := tomlString(m); ok {
				out = append(out, s)
			}
			i += len(m)
			continue
		}
		i++
	}
	return out
}

func (t *toml) set(section, key string, value any) error {
	var v string
	switch x := value.(type) {
	case string:
		v = quote(x)
	case []string:
		q := make([]string, len(x))
		for i := range x {
			q[i] = quote(x[i])
		}
		v = "[" + strings.Join(q, ", ") + "]"
	case bool:
		v = strconv.FormatBool(x)
	case int:
		v = strconv.Itoa(x)
	case float64:
		v = strconv.FormatFloat(x, 'f', -1, 64)
		if !strings.Contains(v, ".") {
			v += ".0"
		}
	}
	line := key + " = " + v
	from, to, old := tomlFind(t.lines, section, key)
	if from >= 0 {
		if strings.HasPrefix(old, `"""`) || strings.HasPrefix(old, "'''") || strings.HasPrefix(old, "{") {
			return errHand
		}
		t.lines = append(t.lines[:from:from], append([]string{line}, t.lines[to:]...)...)
		return nil
	}
	at, in := -1, section == ""
	for i, l := range t.lines {
		if m := tomlHead.FindStringSubmatch(l); m != nil {
			if in {
				at = i
				break
			}
			in = m[1] == section && !strings.HasPrefix(strings.TrimSpace(l), "[[")
		}
	}
	if !in && at < 0 {
		if n := len(t.lines); n > 0 && strings.TrimSpace(t.lines[n-1]) == "" {
			t.lines = t.lines[:n-1]
		}
		t.lines = append(t.lines, "", "["+section+"]", line, "")
		return nil
	}
	if at < 0 {
		at = len(t.lines)
	}
	for at > 0 && strings.TrimSpace(t.lines[at-1]) == "" {
		at--
	}
	t.lines = append(t.lines[:at:at], append([]string{line}, t.lines[at:]...)...)
	return nil
}

func (t *toml) unset(section, key string) {
	if from, to, _ := tomlFind(t.lines, section, key); from >= 0 {
		t.lines = append(t.lines[:from:from], t.lines[to:]...)
	}
}

func quote(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}
