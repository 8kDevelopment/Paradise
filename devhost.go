package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// The page tester serves the web pages of SixM scripts on this PC only. It replaces the parts
// of the game a page talks to, so interfaces can be built and tried in the launcher.

const devAddr = "127.0.0.1:30121"

type Script struct{ Name, Dir, UI string }

var (
	uiPageRe = regexp.MustCompile(`(?m)^\s*ui_page\s*\(?\s*['"]([^'"]+)['"]`)
	oneRe    = regexp.MustCompile(`(?m)^\s*(?:client|server|shared)_script\s*\(?\s*['"]([^'"]+)['"]`)
	manyRe   = regexp.MustCompile(`(?ms)^\s*(?:client_scripts|server_scripts|shared_scripts|files)\s*\(?\s*\{(.*?)\}`)
	quoteRe  = regexp.MustCompile(`['"]([^'"]+)['"]`)
	luaNote  = regexp.MustCompile(`(?m)--.*$`)
	nameRe   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// findScripts lists the scripts in a resources folder. Folders in [brackets] only group others.
func findScripts(root string) (out []Script) {
	var walk func(string, int)
	walk = func(d string, depth int) {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			p := filepath.Join(d, e.Name())
			if !e.IsDir() {
				continue
			}
			if b, err := os.ReadFile(filepath.Join(p, "fxmanifest.lua")); err == nil && nameRe.MatchString(e.Name()) {
				s := Script{Name: e.Name(), Dir: p}
				if m := uiPageRe.FindStringSubmatch(luaNote.ReplaceAllString(string(b), "")); m != nil {
					s.UI = m[1]
				}
				out = append(out, s)
			} else if strings.HasPrefix(e.Name(), "[") && depth < 6 {
				walk(p, depth+1)
			}
		}
	}
	walk(root, 0)
	return
}

// checkScripts looks for files a manifest names that do not exist, and scripts server.cfg never starts.
func checkScripts(root, cfg string) (n int, bad []string) {
	c, _ := os.ReadFile(cfg)
	seen := map[string]bool{}
	for _, s := range findScripts(root) {
		n++
		if seen[s.Name] {
			bad = append(bad, s.Name+": two scripts have this name")
		}
		seen[s.Name] = true
		b, _ := os.ReadFile(filepath.Join(s.Dir, "fxmanifest.lua"))
		t := luaNote.ReplaceAllString(string(b), "")
		var want []string
		for _, m := range oneRe.FindAllStringSubmatch(t, -1) {
			want = append(want, m[1])
		}
		for _, m := range manyRe.FindAllStringSubmatch(t, -1) {
			for _, q := range quoteRe.FindAllStringSubmatch(m[1], -1) {
				want = append(want, q[1])
			}
		}
		if s.UI != "" && !strings.Contains(s.UI, "://") {
			want = append(want, s.UI)
		}
		for _, w := range want {
			if strings.HasPrefix(w, "@") {
				continue // a file of another script
			}
			if !filepath.IsLocal(filepath.FromSlash(w)) {
				bad = append(bad, s.Name+": "+w+" is outside the script")
			} else if strings.ContainsAny(w, "*?") {
				base, _, _ := strings.Cut(w, "*")
				if !isDir(filepath.Join(s.Dir, filepath.FromSlash(path.Dir(base+"x")))) {
					bad = append(bad, s.Name+": nothing matches "+w)
				}
			} else if !isFile(filepath.Join(s.Dir, filepath.FromSlash(w))) {
				bad = append(bad, s.Name+": "+w+" is missing")
			}
		}
		if !regexp.MustCompile(`(?m)^\s*(ensure|start)\s+"?` + s.Name + `"?\s*$`).Match(c) {
			bad = append(bad, s.Name+": server.cfg has no \"ensure "+s.Name+"\" line")
		}
	}
	return
}

const serverCfg = `# SixM test server, made by Paradise.
# 127.0.0.1 means only this PC can join. Join from SixM with 127.0.0.1:30120
endpoint_add_tcp "127.0.0.1:30120"
sv_hostname "Paradise test server"
sv_maxclients 8

`

// makeProject creates the folder layout SixM's documentation describes. Existing files stay.
func makeProject(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "resources", "[local]"), 0o755); err != nil {
		return err
	}
	for n, s := range map[string]string{"server.cfg": serverCfg, "config.cfg": "# Passers-by and traffic: aucun (none) or normal\nset 6m_pnj aucun\n"} {
		if p := filepath.Join(dir, n); !isFile(p) {
			if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func newScript(dir string) (string, error) {
	if err := makeProject(dir); err != nil {
		return "", err
	}
	taken := map[string]bool{}
	for _, s := range findScripts(filepath.Join(dir, "resources")) {
		taken[strings.ToLower(s.Name)] = true
	}
	name := "myscript"
	for i := 2; taken[name] || isDir(filepath.Join(dir, "resources", "[local]", name)); i++ {
		name = fmt.Sprintf("myscript%d", i)
	}
	d := filepath.Join(dir, "resources", "[local]", name)
	r := strings.NewReplacer("NAME", name)
	for f, s := range map[string]string{
		"fxmanifest.lua": "fx_version 'cerulean'\nlua54 'yes'\n\nclient_script 'client.lua'\nserver_script 'server.lua'\n\nui_page 'html/index.html'\nfiles { 'html/**' }\n",
		"client.lua": `-- Type /NAME in the game to open the page.
RegisterCommand('NAME', function()
    SendNUIMessage({ action = 'open', text = 'Hello from client.lua' })
    SetNuiFocus(true, true)
end, false)

RegisterNUICallback('close', function(data, cb)
    SetNuiFocus(false, false)
    SendNUIMessage({ action = 'close' })
    TriggerServerEvent('NAME:closed')
    cb({ ok = true })
end)
`,
		"server.lua": "RegisterNetEvent('NAME:closed')\nAddEventHandler('NAME:closed', function()\n    print('NAME: player ' .. source .. ' closed the page')\nend)\n",
		"mock.json":  "{\n  \"close\": { \"ok\": true }\n}\n",
		"html/index.html": `<!doctype html>
<meta charset="utf-8">
<title>NAME</title>
<style>
  body { margin: 0; font: 16px system-ui, sans-serif; color: #f4f5fb }
  #box { display: none; position: fixed; inset: 0; margin: auto; width: 320px; height: 150px; padding: 24px; background: #141724; border-radius: 12px }
  button { font: inherit; padding: 8px 18px; border: 0; border-radius: 8px; background: #ffa638; cursor: pointer }
</style>
<div id="box"><p id="text"></p><button id="close">Close</button></div>
<script>
  const box = document.getElementById('box')
  addEventListener('message', e => {
    if (e.data.action === 'open') {
      document.getElementById('text').textContent = e.data.text || ''
      box.style.display = 'block'
    }
    if (e.data.action === 'close') box.style.display = 'none'
  })
  document.getElementById('close').onclick = async () => {
    await fetch('https://' + GetParentResourceName() + '/close', { method: 'POST', body: '{}' })
    box.style.display = 'none'
  }
</script>
`} {
		p := filepath.Join(d, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(p, []byte(r.Replace(s)), 0o644); err != nil {
			return "", err
		}
	}
	f, err := os.OpenFile(filepath.Join(dir, "server.cfg"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = f.WriteString("\nensure " + name + "\n")
	return name, err
}

type devServer struct {
	l    net.Listener
	root string
	mu   sync.Mutex
	log  []string
}

func startDev(root, addr string) (*devServer, error) {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, errors.New("port " + addr[strings.LastIndex(addr, ":")+1:] + " is already used by another program")
	}
	s := &devServer{l: l, root: root}
	slots := make(chan struct{}, 32)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			slots <- struct{}{}
			go func() {
				defer func() { c.Close(); <-slots }()
				s.serve(c)
			}()
		}
	}()
	return s, nil
}

func (s *devServer) stop() { s.l.Close() }

var mimes = map[string]string{".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".json": "application/json", ".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf", ".mp3": "audio/mpeg", ".ogg": "audio/ogg", ".wav": "audio/wav", ".webm": "video/webm", ".mp4": "video/mp4", ".wasm": "application/wasm"}

func (s *devServer) serve(c net.Conn) {
	c.SetDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReaderSize(c, 8192)
	line := func() (string, bool) {
		b, more, err := br.ReadLine()
		return string(b), err == nil && !more
	}
	first, ok := line()
	f := strings.Fields(first)
	if !ok || len(f) != 3 {
		return
	}
	host, origin, size := "", "", 0
	for i := 0; ; i++ {
		h, ok := line()
		if !ok || i > 100 {
			return
		}
		if h == "" {
			break
		}
		k, v, _ := strings.Cut(h, ":")
		v = strings.TrimSpace(v)
		switch strings.ToLower(k) {
		case "host":
			host = v
		case "origin":
			origin = v
		case "content-length":
			fmt.Sscan(v, &size)
		}
	}
	reply := func(code, kind string, b []byte) {
		fmt.Fprintf(c, "HTTP/1.1 %s\r\nContent-Type: %s\r\nContent-Length: %d\r\nCache-Control: no-store\r\nX-Content-Type-Options: nosniff\r\nConnection: close\r\n\r\n", code, kind, len(b))
		if f[0] != "HEAD" {
			c.Write(b)
		}
	}
	// Only pages opened from this address may use it, not other websites.
	own := s.l.Addr().String()
	if host != own || origin != "" && origin != "http://"+own {
		reply("403 Forbidden", "text/plain", []byte("Open http://"+own+" instead."))
		return
	}
	raw, _, _ := strings.Cut(f[1], "?")
	p, ok := unescape(raw)
	if !ok {
		reply("400 Bad Request", "text/plain", nil)
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 3)
	var sc *Script
	all := findScripts(s.root)
	if len(parts) >= 2 {
		for i := range all {
			if all[i].Name == parts[1] {
				sc = &all[i]
			}
		}
	}
	switch {
	case f[0] == "POST" && parts[0] == "cb" && len(parts) == 3 && sc != nil && size >= 0 && size <= 1<<20:
		b := make([]byte, size)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		mock := map[string]json.RawMessage{}
		if d, err := os.ReadFile(filepath.Join(sc.Dir, "mock.json")); err == nil {
			json.Unmarshal(d, &mock)
		}
		out := []byte("{}")
		if a, ok := mock[parts[2]]; ok {
			out = a
		}
		s.mu.Lock()
		s.log = append(s.log, time.Now().Format("15:04:05")+"  "+sc.Name+" / "+parts[2]+"  "+clean(string(b), 300))
		if len(s.log) > 50 {
			s.log = s.log[len(s.log)-50:]
		}
		s.mu.Unlock()
		reply("200 OK", "application/json", out)
	case f[0] != "GET" && f[0] != "HEAD":
		reply("405 Method Not Allowed", "text/plain", nil)
	case p == "/":
		reply("200 OK", mimes[".html"], s.index(all))
	case p == "/log":
		s.mu.Lock()
		b := []byte(strings.Join(s.log, "\n"))
		s.mu.Unlock()
		reply("200 OK", "text/plain; charset=utf-8", b)
	case parts[0] == "v" && sc != nil:
		reply("200 OK", "text/plain", []byte(stamp(sc.Dir)))
	case parts[0] == "s" && len(parts) == 3 && sc != nil && filepath.IsLocal(filepath.FromSlash(parts[2])) && !strings.ContainsAny(parts[2], `\:`):
		full := filepath.Join(sc.Dir, filepath.FromSlash(parts[2]))
		// A link inside the folder must not lead out of it.
		real, e1 := filepath.EvalSymlinks(full)
		base, e2 := filepath.EvalSymlinks(sc.Dir)
		rel, e3 := filepath.Rel(base, real)
		st, e4 := os.Stat(real)
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || !filepath.IsLocal(rel) || st.IsDir() || st.Size() > 256<<20 {
			reply("404 Not Found", "text/plain", []byte("Not found: "+parts[2]))
			return
		}
		b, err := os.ReadFile(real)
		if err != nil {
			reply("404 Not Found", "text/plain", nil)
			return
		}
		kind := mimes[strings.ToLower(path.Ext(parts[2]))]
		if kind == "" {
			kind = "application/octet-stream"
		}
		if strings.HasPrefix(kind, "text/html") {
			b = append([]byte(strings.ReplaceAll(shim, "NAME", sc.Name)), b...)
		}
		reply("200 OK", kind, b)
	default:
		reply("404 Not Found", "text/plain", []byte("Not found"))
	}
}

func unescape(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		var v int
		if i+2 >= len(s) {
			return "", false
		}
		if n, err := fmt.Sscanf(s[i+1:i+3], "%02x", &v); n != 1 || err != nil || v == 0 {
			return "", false
		}
		b.WriteByte(byte(v))
		i += 2
	}
	return b.String(), true
}

// stamp changes when any file of the script changes.
func stamp(dir string) string {
	var n, newest int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, e := d.Info(); e == nil {
				n += i.Size() + 1
				newest = max(newest, i.ModTime().UnixNano())
			}
		}
		return nil
	})
	return fmt.Sprint(n, "-", newest)
}

func (s *devServer) index(all []Script) []byte {
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><title>Paradise page tester</title><style>
body{margin:0;padding:28px 36px;background:#07080d;color:#f4f5fb;font:15px system-ui,sans-serif}h1{font-size:22px;margin:0 0 4px}p{color:#aab0c6;margin:0 0 20px}
a,div.r{display:block;max-width:640px;padding:14px 18px;margin:0 0 8px;background:#141724;border-radius:10px;color:#f4f5fb;text-decoration:none}a:hover{background:#1f2337}div.r{color:#aab0c6}
h2{font-size:16px;margin:26px 0 8px}pre{white-space:pre-wrap;color:#aab0c6;font:13px ui-monospace,Consolas,monospace}</style><h1>Page tester</h1><p>Pages reload by themselves when you save a file.</p>`)
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	for _, r := range all {
		if r.UI == "" || strings.Contains(r.UI, "://") {
			fmt.Fprintf(&b, `<div class="r">%s has no page of its own</div>`, r.Name)
		} else {
			fmt.Fprintf(&b, `<a href="/s/%s/%s">%s</a>`, r.Name, html.EscapeString(r.UI), r.Name)
		}
	}
	if len(all) == 0 {
		b.WriteString(`<div class="r">No scripts yet. Press New script in Paradise, then reload.</div>`)
	}
	b.WriteString(`<h2>Calls from your pages</h2><pre id="l">None yet</pre><script>const f=async()=>{if(!document.hidden){const t=await(await fetch('/log')).text();if(t)l.textContent=t}};f();setInterval(f,2000)</script>`)
	return []byte(b.String())
}

// shim stands in for the game: the script's name, its callbacks, and messages from client.lua.
const shim = `<!doctype html><script>(()=>{const R='NAME',fix=u=>{const m=/^https?:\/\/(?:cfx-nui-)?([\w-]+)\/(.*)$/.exec(String(u));return m&&m[1]===R?'/cb/'+R+'/'+m[2]:u}
window.GetParentResourceName=()=>R
const F=window.fetch;window.fetch=(u,o)=>F(typeof u==='string'||u instanceof URL?fix(u):u,o)
const O=XMLHttpRequest.prototype.open;XMLHttpRequest.prototype.open=function(m,u,...a){return O.call(this,m,fix(u),...a)}
let v;setInterval(async()=>{if(document.hidden)return;try{const n=await(await F('/v/'+R)).text();if(v&&n!==v)location.reload();v=n}catch{}},1000)
addEventListener('DOMContentLoaded',()=>{const h=document.createElement('div');h.style.cssText='position:fixed;left:12px;bottom:12px;z-index:2147483647';const s=h.attachShadow({mode:'open'})
s.innerHTML='<style>form{display:flex;gap:6px;padding:8px;background:#141724;border-radius:10px;font:13px system-ui;box-shadow:0 2px 12px #0006}input{width:300px;font:12px Consolas,monospace;background:#07080d;color:#f4f5fb;border:1px solid #4a615d;border-radius:6px;padding:6px 8px}button,a{font:inherit;border:0;border-radius:6px;padding:6px 10px;background:#23403b;color:#f4f5fb;cursor:pointer;text-decoration:none}.bad{border-color:#ff8a6b}</style><form><a href="/">All pages</a><input aria-label="Message from client.lua, as JSON" spellcheck="false"><button>Send message</button></form>'
const i=s.querySelector('input'),k='m:'+R;i.value=sessionStorage.getItem(k)||'{"action":"open","text":"Hello"}'
s.querySelector('form').onsubmit=e=>{e.preventDefault();try{const d=JSON.parse(i.value);i.className='';sessionStorage.setItem(k,i.value);window.dispatchEvent(new MessageEvent('message',{data:d}))}catch{i.className='bad'}}
document.body.append(h)})})()</script>`
