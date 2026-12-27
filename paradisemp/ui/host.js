'use strict';
// The Host page: FasterMP servers on this PC.
const H = {list: [], cur: null, d: null, tab: 'console', after: 0, on: false, form: null};
const WHO = {home: ['Home', 'You and people on your own network'], friends: ['Friends', 'Anyone who has your invite code. Not on the public list'], everyone: ['Everyone', 'On the public server list, for all players']};
const TABS = {console: 'Console', resources: 'Resources', database: 'Database', listing: 'Listing', settings: 'Settings', backups: 'Backups', files: 'Files'};

const hostDo = (what, arg, on) => api('POST', '/api/host/do', {id: H.cur, do: what, arg, on});
function btn(text, cls, fn) {
  const b = el('button', cls || 'quiet', text);
  b.type = 'button';
  b.onclick = async () => {
    b.disabled = true;
    try { await fn(b); } catch (e) { toast(e.message, 9000); }
    b.disabled = false;
  };
  return b;
}
function box(cls, ...kids) { const d = el('div', cls); d.append(...kids.filter(Boolean)); return d; }
function ask(text, yes) {
  const d = $('#ask');
  $('#ask p').textContent = text;
  const [ok, no] = d.querySelectorAll('button');
  ok.textContent = yes;
  return new Promise(done => {
    ok.onclick = () => d.close('yes'); no.onclick = () => d.close('no');
    d.onclose = () => done(d.returnValue === 'yes');
    d.returnValue = 'no'; d.showModal(); no.focus();
  });
}
function pickFile(accept) {
  const p = $('#pick');
  p.accept = accept; p.value = '';
  return new Promise(done => { p.onchange = () => done(p.files[0]); p.oncancel = () => done(null); p.click(); });
}
async function upload(path, file) {
  let res;
  try { res = await fetch(path, {method: 'POST', headers: {'X-Paradise': token, 'Content-Type': 'application/octet-stream'}, body: file}); }
  catch { throw Error('The file could not be read. Try again.'); }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw Error(data.error || 'Something went wrong.');
  return data;
}
async function copy(text, what) {
  try { await navigator.clipboard.writeText(text); toast(what + ' copied'); } catch { toast(text, 15000); }
}

async function hostList() {
  const r = await api('GET', '/api/host');
  H.list = r.servers; H.program = r.program;
  $('#progtext').textContent = r.program ? 'Server program: ' + (r.version || 'ready') : 'The server program is not here yet.';
  $('#progpick').textContent = r.program ? 'Use a newer one' : 'Choose file';
  $('#newserver').disabled = !r.program;
  if (!H.list.some(s => s.id === H.cur)) { H.cur = H.list[0]?.id || null; H.d = null; H.after = 0; }
  $('#mine').replaceChildren(...H.list.map(s => {
    const b = el('button', 'srv');
    if (s.id === H.cur) b.setAttribute('aria-current', 'true');
    b.append(el('span', 'dot ' + s.state), el('span', '', s.name));
    b.onclick = () => { H.cur = s.id; H.d = null; H.after = 0; H.form = null; hostOpen().catch(e => toast(e.message)); };
    return b;
  }));
}
async function hostOpen() {
  await hostList();
  if (!H.cur) return H.program ? drawNew() : drawWelcome();
  const id = H.cur;
  const d = await api('GET', '/api/host/server?id=' + encodeURIComponent(id));
  if (id !== H.cur) return;
  H.d = d;
  drawServer();
}
function drawWelcome() {
  const ol = el('ol');
  for (const t of ['Download the FasterMP server for Windows from its makers. It is free and needs no game or graphics card.', 'Come back and choose the zip you downloaded. You don\u2019t have to extract it.', 'Give your server a name and press Start.']) ol.append(el('li', '', t));
  $('#panel').replaceChildren(box('card', el('h2', '', 'Run your own server'), el('p', '', 'Host a server on this PC and play on it with friends. ParadiseMP starts it, shows its console and changes its settings.'), ol,
    box('row wrap', btn('Open the download page', 'go', () => api('POST', '/api/open?which=server')), btn('Choose the zip', 'quiet', chooseProgram)),
    el('p', 'hint', 'These are FasterMP servers, the ones ParadiseMP players can join. A ZexM server is something else: it stays in the ZexM launcher.')));
}
async function chooseProgram() {
  const f = await pickFile('.zip,.exe');
  if (!f) return;
  toast('Reading ' + f.name + '\u2026', 60000);
  const r = await upload('/api/host/program', f);
  toast('The server program is ready. ' + (r.version || ''));
  await hostOpen();
}
function radios(name, value) {
  const g = el('fieldset', 'who');
  g.append(el('legend', '', 'Who can join'));
  for (const [k, [t, s]] of Object.entries(WHO)) {
    const l = el('label'), i = el('input'), x = el('span');
    i.type = 'radio'; i.name = name; i.value = k; i.checked = k === value;
    x.append(el('b', '', t), el('small', '', s));
    l.append(i, x); g.append(l);
  }
  return g;
}
function drawNew() {
  const f = el('form', 'card form');
  f.append(el('h2', '', 'New server'), field('Name', 'name', 'text', '', {maxlength: 48, required: true, placeholder: 'Paradise Freeroam'}), radios('who', 'friends'),
    field('Most players at once', 'max_players', 'number', 16, {min: 1, max: 1024}));
  const go = el('button', 'go', 'Create');
  f.append(box('row', go, H.list.length ? btn('Cancel', 'quiet', hostOpen) : null));
  f.onsubmit = async e => {
    e.preventDefault(); go.disabled = true;
    try {
      const v = new FormData(f), r = await api('POST', '/api/host/create', {name: v.get('name'), who: v.get('who'), max_players: +v.get('max_players')});
      H.cur = r.id; H.tab = 'console'; H.after = 0; await hostOpen(); toast('Your server is ready. Press Start.');
    } catch (err) { toast(err.message, 9000); }
    go.disabled = false;
  };
  $('#panel').replaceChildren(f);
  f.elements.name.focus();
}
function field(label, name, type, value, more = {}, hint) {
  const l = el('label', 'field'), i = el(type === 'area' ? 'textarea' : 'input');
  if (type !== 'area') i.type = type;
  i.name = name; i.value = value ?? '';
  for (const [k, v] of Object.entries(more)) i[{maxlength: 'maxLength'}[k] || k] = v;
  l.append(el('span', '', label), i);
  if (hint) l.append(el('small', '', hint));
  return l;
}
function choice(label, name, value, options, hint) {
  const l = el('label', 'field'), s = el('select');
  s.name = name;
  if (!options.some(o => o[0] === value)) options = [...options, [value, value]];
  for (const [v, t] of options) { const o = el('option', '', t); o.value = v; s.append(o); }
  s.value = value;
  l.append(el('span', '', label), s);
  if (hint) l.append(el('small', '', hint));
  return l;
}
function check(label, name, on, hint) {
  const l = el('label', 'switch'), i = el('input'), t = el('span');
  i.type = 'checkbox'; i.name = name; i.checked = on; i.setAttribute('role', 'switch');
  t.append(label); if (hint) t.append(el('small', '', hint));
  l.append(i, t);
  return l;
}

function drawServer() {
  const d = H.d, s = d.settings, run = d.state === 'running';
  const head = box('head');
  if (d.icon) { const i = el('img'); i.src = `/host/icon?id=${d.id}&v=${d.icon}`; i.alt = ''; head.append(i); }
  else head.append(el('span', 'letter', (s.name[0] || 'P').toUpperCase()));
  head.append(box('title', el('h2', '', s.name), box('state', el('span', 'dot ' + d.state), el('span', '', {running: 'Running', stopping: 'Stopping\u2026', stopped: 'Stopped'}[d.state]))));
  const act = box('acts');
  if (d.state === 'stopped') act.append(btn('Start', 'go', async () => { await hostDo('start'); H.tab = 'console'; await hostOpen(); }));
  else {
    if (run) act.append(btn('Play here', 'go', async () => {
      const at = d.invite || '127.0.0.1:' + s.port;
      await play(at, el('button'));
    }), btn('Restart', 'quiet', async () => { toast('Restarting\u2026', 20000); await hostDo('restart'); toast('Started again'); await hostOpen(); }));
    act.append(btn('Stop', 'quiet', async () => { toast('Stopping. This can take a few seconds.', 20000); await hostDo('stop'); toast('Stopped'); await hostOpen(); }));
  }
  head.append(act);
  const facts = box('facts',
    box('', el('b', '', WHO[s.who][0]), el('small', '', WHO[s.who][1])),
    box('', el('b', '', 'Port ' + s.port), el('small', '', 'Up to ' + s.max_players + ' players')),
    box('', el('b', 'code', d.invite || 'Invite code'), d.invite ? btn('Copy invite code', 'link', () => copy(d.invite, 'Invite code')) : el('small', '', s.who === 'home' ? 'Only for Friends and Everyone' : run ? 'Comes in a few seconds' : 'Shows when the server runs')));
  const tabs = el('div', 'tabs');
  tabs.setAttribute('role', 'tablist');
  for (const [k, t] of Object.entries(TABS)) {
    const b = el('button', '', t);
    b.setAttribute('role', 'tab'); b.setAttribute('aria-selected', k === H.tab);
    b.onclick = () => { H.tab = k; H.after = 0; hostOpen().catch(e => toast(e.message)); };
    tabs.append(b);
  }
  const body = box('body');
  $('#panel').replaceChildren(head, facts, d.differs ? el('p', 'note', d.differs) : '', d.newer ? box('note row', el('span', '', 'A newer server program is ready for this server.'), btn('Update', 'quiet', async () => { await hostDo('update'); toast('Updated'); await hostOpen(); })) : '', tabs, body);
  ({console: tabConsole, resources: tabResources, database: tabDatabase, listing: tabListing, settings: tabSettings, backups: tabBackups, files: tabFiles})[H.tab](body, d);
}

const size = n => n > 1e6 ? (n / 1e6).toFixed(1) + ' MB' : Math.ceil(n / 1e3) + ' KB';
function logBox() {
  const out = el('div', 'out');
  out.id = 'out'; out.tabIndex = 0; out.setAttribute('role', 'log'); out.setAttribute('aria-label', 'Server console');
  return out;
}
function tabConsole(body, d) {
  H.after = 0;
  const out = logBox(), f = el('form', 'row'), i = el('input'), go = el('button', 'go', 'Send');
  i.placeholder = 'Type a command, for example: players'; i.setAttribute('aria-label', 'Command'); i.autocomplete = 'off'; i.spellcheck = false;
  const off = d.state !== 'running';
  i.disabled = go.disabled = off;
  f.append(i, go);
  f.onsubmit = async e => {
    e.preventDefault();
    const v = i.value.trim();
    if (!v) return;
    (H.past ||= []).push(v); H.at = H.past.length; i.value = '';
    try { await hostDo('command', v); await poll(); } catch (err) { toast(err.message); }
  };
  i.onkeydown = e => {
    if (!H.past || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return;
    e.preventDefault();
    H.at = Math.max(0, Math.min(H.past.length, H.at + (e.key === 'ArrowUp' ? -1 : 1)));
    i.value = H.past[H.at] || '';
  };
  const quick = box('row wrap');
  for (const [t, c] of [['Players', 'players'], ['Resources', 'resources'], ['Who can join', 'who'], ['All commands', 'help']]) { const b = btn(t, 'quiet', async () => { await hostDo('command', c); await poll(); }); b.disabled = off; quick.append(b); }
  quick.append(btn('Copy all', 'quiet', () => copy([...$('#out').children].map(x => x.textContent).join('\n'), 'Console')));
  body.append(quick, out, f);
  if (off) out.append(el('p', 'empty', 'Press Start. What the server says shows up here.'));
  poll().catch(() => {});
}
async function poll() {
  const out = $('#out'), id = H.cur;
  if (!H.on || !id || !H.d) return;
  const r = await api('GET', `/api/host/console?id=${encodeURIComponent(id)}&after=${out ? H.after : 1e9}`);
  if (id !== H.cur || !H.d) return;
  if (out && out === $('#out')) {
    const low = out.scrollHeight - out.scrollTop - out.clientHeight < 40;
    out.querySelector('.part')?.remove();
    const add = r.lines.filter(l => l.n > H.after);
    if (add.length) {
      out.querySelector('.empty')?.remove();
      out.append(...add.map(l => el('div', l.kind || (/\b(error|fail(ed)?|panic)\b/i.test(l.text) ? 'err' : /\bwarn(ing)?\b/i.test(l.text) ? 'warn' : ''), l.text)));
      H.after = add.at(-1).n;
      while (out.children.length > 3000) out.firstChild.remove();
    }
    if (r.part) out.append(el('div', 'part', r.part));
    if (low) out.scrollTop = out.scrollHeight;
  }
  if (r.state !== H.d.state || r.invite !== H.d.invite || r.build !== H.d.build) {
    if (H.tab === 'listing' || H.tab === 'database' || H.tab === 'settings') { H.d.state = r.state; H.d.invite = r.invite; H.d.build = r.build; return hostList(); } // keep what is being typed
    const typed = $('.body form input')?.value, had = document.activeElement?.closest?.('.body form');
    await hostOpen();
    if (typed && $('.body form input')) $('.body form input').value = typed;
    if (had) $('.body form input')?.focus();
  }
}

function tabResources(body, d) {
  body.append(box('row wrap', btn('Import a zip', 'go', async () => {
    const f = await pickFile('.zip');
    if (!f) return;
    toast('Importing\u2026', 60000);
    const r = await upload(`/api/host/import?id=${encodeURIComponent(d.id)}&name=${encodeURIComponent(f.name)}`, f);
    toast('Added: ' + r.names.join(', ')); await hostOpen();
  }), btn('Open folder', 'quiet', () => hostDo('open', 'resources')), btn('Refresh', 'quiet', hostOpen)));
  if (!d.resources.length) body.append(el('p', 'empty', 'Nothing here yet. The server adds its own resources, such as chat and voice, when it starts for the first time.'));
  const ul = el('ul', 'cards');
  for (const r of d.resources) {
    const li = el('li'), sw = check(r.name, '', r.on, r.text || r.kind), i = sw.querySelector('input');
    i.onchange = async () => {
      i.disabled = true;
      try { await hostDo('resource', r.name, i.checked); toast(r.name + (i.checked ? ' is on' : ' is off')); } catch (e) { toast(e.message, 9000); }
      await hostOpen().catch(() => {});
    };
    li.append(sw);
    if (d.state === 'running' && r.on) li.append(btn('Restart', 'link', async () => { await hostDo('command', 'restart ' + r.name); toast(r.name + ' restarted'); }));
    ul.append(li);
  }
  body.append(ul, el('p', 'hint', 'Works with FasterMP resources, and with many simple FiveM scripts. Scripts for ZexM or ZEX, ESX and QBCore need their own framework and won\u2019t run by themselves. Only use scripts you trust.'));
}

async function tabDatabase(body, d) {
  let q;
  try { q = await api('GET', '/api/host/database?id=' + encodeURIComponent(d.id)); } catch (e) { return toast(e.message); }
  if (H.cur !== d.id || H.tab !== 'database' || !body.isConnected) return;
  const on = d.state === 'running', s = q.server;
  const cmd = (text, cls, c) => { const b = btn(text, cls, async () => { await hostDo('command', c); await poll(); }); b.disabled = !on; return b; };
  const now = !s ? ['Built in', 'Nothing to install or connect. The server keeps its scripts\u2019 data in its own files (SQLite), and also answers scripts written for MySQL and oxmysql.'] :
    s.other ? ['Another database', 'It is set in server.toml.'] : [s.kind === 'mysql' ? 'MySQL' : 'MariaDB', `${s.user} at ${s.host}:${s.port}, name ${s.prefix}`];
  body.append(el('h3', 'first', 'Database: ' + now[0]), el('p', 'hint', now[1]));
  if (s && !s.other && !q.able.mysql) body.append(el('p', 'note', 'This server program can\u2019t use MySQL or MariaDB, so the server may not start. Go back to the built-in database below.'));

  if (!s) {
    if (q.files.length) {
      const ul = el('ul', 'rows');
      for (const f of q.files.slice(0, 50)) { const li = el('li'); li.append(box('', el('b', '', f.name), el('small', '', size(f.size) + ', changed ' + new Date(f.time * 1000).toLocaleString()))); ul.append(li); }
      body.append(ul);
    } else body.append(el('p', 'empty', 'No database files yet. The server makes one when a script saves something.'));
    const line = el('form', 'row'), i = el('input'), go = el('button', 'go', 'Send'), tip = el('small', 'tip');
    i.id = 'dbcmd'; i.spellcheck = false; i.autocomplete = 'off'; i.setAttribute('aria-label', 'Database command'); i.placeholder = 'db list';
    i.disabled = go.disabled = !on;
    line.append(i, go);
    line.onsubmit = async e => {
      e.preventDefault();
      const v = i.value.trim();
      if (!/^db\b/.test(v)) return toast('Database commands start with db');
      if (/[<>]/.test(v)) return toast('Replace the parts between < and > first');
      if (/^db restore\b/.test(v) && !await ask('Go back to an older copy of a database? What was saved after it is lost.', 'Restore')) return;
      try { await hostDo('command', v); await poll(); } catch (err) { toast(err.message, 9000); }
    };
    const fill = (text, hint) => { i.value = text; tip.textContent = hint; i.focus(); };
    const how = k => q.able.usage[k] ? 'The server wants: ' + q.able.usage[k] : 'Send it as it is, and the server\u2019s answer below says what it needs.';
    const back = btn('Restore\u2026', 'quiet', async () => { await hostDo('command', 'db list'); await poll(); fill(q.able.usage.restore || 'db restore', 'The databases are listed below. ' + how('restore')); });
    back.disabled = !on;
    const imp = btn('Import a .sql file\u2026', 'quiet', async () => {
      const f = await pickFile('.sql');
      if (!f) return;
      toast('Copying ' + f.name + '\u2026', 60000);
      const r = await upload(`/api/host/sql?id=${encodeURIComponent(d.id)}&name=${encodeURIComponent(f.name)}`, f);
      toast('Copied');
      const u = q.able.usage.import;
      fill(u ? u.replace(/<[^<>]*(file|dump|sql|path)[^<>]*>/i, r.file) : 'db import ' + r.file, 'The file is in the server folder as ' + r.file + '. ' + how('import'));
    });
    imp.disabled = !on;
    body.append(box('row wrap', cmd('Back up databases', 'go', 'db backup'), cmd('Show databases', 'quiet', 'db list'), back, imp), logBox(), line, tip);
    if (!on) $('#out').append(el('p', 'empty', 'Start the server to use these buttons.'));
    body.append(el('p', 'hint', 'The server also makes a copy each day by itself and keeps the last seven. A .sql file from phpMyAdmin, HeidiSQL or mysqldump works for Import.'));
    H.after = 0; poll().catch(() => {});
  }

  body.append(el('h3', '', 'Your own MySQL or MariaDB'));
  if (s) body.append(btn('Go back to the built-in database', 'quiet', async () => {
    if (!await ask('Use the built-in database again? Nothing is moved: what your scripts saved in the other database stays there.', 'Go back')) return;
    const r = await api('POST', '/api/host/database?id=' + encodeURIComponent(d.id), {do: 'builtin'});
    toast(r.restart ? 'Saved. Restart the server to use it.' : 'Saved'); await hostOpen();
  }));
  if (!q.able.mysql) { body.append(el('p', 'hint', 'The server program you have can\u2019t connect to one. This turns on by itself when you add a server program that can.')); return; }
  const f = el('form', 'form'), save = el('button', 'go', 'Save'), send = what => {
    const v = new FormData(f);
    return api('POST', '/api/host/database?id=' + encodeURIComponent(d.id), {do: what, server: {kind: v.get('kind'), host: v.get('host'), port: +v.get('port'), user: v.get('user'), password: v.get('password'), prefix: v.get('prefix')}});
  }, x = s && !s.other ? s : {kind: 'mariadb', host: '127.0.0.1', port: 3306, user: '', prefix: 'paradise'};
  f.append(el('p', 'hint', 'MySQL 8 or MariaDB 10.6 and newer. Nothing is moved from the built-in database, so back up first.'),
    box('two', choice('Kind', 'kind', x.kind, [['mariadb', 'MariaDB'], ['mysql', 'MySQL']]), field('Database name', 'prefix', 'text', x.prefix, {maxlength: 32, required: true})),
    box('two', field('Address', 'host', 'text', x.host, {required: true}), field('Port', 'port', 'number', x.port, {min: 1, max: 65535})),
    box('two', field('User', 'user', 'text', x.user, {required: true, autocomplete: 'off'}), field('Password', 'password', 'password', '', {autocomplete: 'new-password', placeholder: x.has_password ? 'Saved. Leave empty to keep it' : ''})),
    el('p', 'hint', 'The user needs the right to create users and databases. The password is kept in server.toml on this PC and in your backups, so don\u2019t share those.'),
    box('row wrap', save, btn('Test connection', 'quiet', async () => { const r = await send('test'); toast('Found ' + r.text + '. The name and password are checked when the server starts.', 9000); })));
  f.onsubmit = async e => {
    e.preventDefault(); save.disabled = true;
    try { const r = await send('save'); toast(r.restart ? 'Saved. Restart the server to use it.' : 'Saved. Start the server and look in the Console.', 9000); await hostOpen(); } catch (err) { toast(err.message, 9000); }
    save.disabled = false;
  };
  body.append(f);
}

function formOf(body, d, build) {
  const f = el('form', 'form');
  f.append(...build(d.settings));
  const save = el('button', 'go', 'Save');
  f.append(box('row', save));
  f.onsubmit = async e => {
    e.preventDefault(); save.disabled = true;
    const s = {...H.d.settings};
    for (const x of f.elements) {
      if (!x.name || (x.type === 'radio' && !x.checked)) continue;
      s[x.name] = x.type === 'checkbox' ? x.checked : x.type === 'number' ? +x.value : x.dataset.percent ? x.value / 100 : x.name === 'tags' ? x.value.split(',') : x.value;
    }
    try {
      const r = await api('POST', '/api/host/settings?id=' + encodeURIComponent(d.id), s);
      toast(r.restart ? 'Saved. Restart the server to use it.' : 'Saved'); await hostOpen();
    } catch (err) { toast(err.message, 9000); }
    save.disabled = false;
  };
  body.append(f);
  return f;
}
function tabListing(body, d) {
  formOf(body, d, s => [
    el('p', 'hint', 'What players see in the server list. Only servers for Everyone are listed.'),
    field('Name', 'name', 'text', s.name, {maxlength: 48, required: true}), field('Description', 'description', 'area', s.description, {maxlength: 300, rows: 3}),
    field('Tags', 'tags', 'text', s.tags.join(', '), {placeholder: 'freeroam, racing, drift, car meets, english'}, 'Up to 8, with a comma between them'),
    check('Story mode too', 'story', s.story, 'Lists the server a second time for story mode players'),
    field('Public address', 'public', 'text', s.public, {placeholder: 'play.yourserver.com:30120'}, 'Only if you use a tunnel or your own domain. Otherwise leave it empty'),
  ]);
  body.append(box('row wrap', btn(d.icon ? 'Change logo' : 'Add a logo', 'quiet', () => logo(d)), btn('Copy for my server list', 'quiet', () => {
    if (!d.invite && !d.settings.public) throw Error('Start the server first, so it has an invite code.');
    const s = d.settings;
    return copy(JSON.stringify({name: s.name, address: s.public || d.invite, description: s.description, tags: s.tags, max_players: s.max_players, status_url: '', fingerprint: s.public ? d.fingerprint : '', mode: 'any'}, null, 2), 'Entry for feed.json');
  })), el('p', 'hint', '\u201cCopy for my server list\u201d gives you the lines for your feed.json, so your server shows up in your players\u2019 ParadiseMP.'));
}
async function logo(d) {
  const f = await pickFile('image/png,image/jpeg,image/webp');
  if (!f) return;
  let pic;
  try { pic = await createImageBitmap(f); } catch { throw Error('This picture can\u2019t be read. Use a PNG or JPG.'); }
  const side = Math.min(pic.width, pic.height);
  for (const n of [128, 96, 64, 48, 32]) { // the list takes 16 KB at most
    const c = document.createElement('canvas');
    c.width = c.height = n;
    const x = c.getContext('2d');
    x.imageSmoothingQuality = 'high';
    x.drawImage(pic, (pic.width - side) / 2, (pic.height - side) / 2, side, side, 0, 0, n, n);
    const b = await new Promise(r => c.toBlob(r, 'image/png'));
    if (b.size > 16384) continue;
    await upload('/api/host/icon?id=' + encodeURIComponent(d.id), b);
    toast('Logo saved'); return hostOpen();
  }
  throw Error('This picture has too much detail for a logo.');
}
function range(label, name, value) {
  const l = field(label, name, 'range', Math.round(value * 100), {min: 0, max: 100, step: 5}), i = l.querySelector('input'), o = el('output', '', i.value + ' %');
  i.min = 0; i.max = 100; i.step = 5; i.value = Math.round(value * 100);
  i.dataset.percent = 1; i.oninput = () => { o.textContent = i.value + ' %'; }; i.oninput();
  l.querySelector('span').append(' ', o);
  return l;
}
function tabSettings(body, d) {
  formOf(body, d, s => [
    radios('who', s.who),
    box('two', field('Most players at once', 'max_players', 'number', s.max_players, {min: 1, max: 1024}), field('Port (UDP)', 'port', 'number', s.port, {min: 1024, max: 65535})),
    check('Open the port on my router', 'open_port', s.open_port, 'Asks the router by itself (UPnP). If it can\u2019t, forward the UDP port by hand'),
    check('Only players with the same FasterMP build', 'same_build', s.same_build, 'Safest. Other games change to the server\u2019s build when they join'),
    field('Welcome message', 'welcome', 'text', s.welcome, {maxlength: 300, placeholder: 'Welcome to Paradise, {name}!'}, '{name} becomes the player\u2019s name'),
    el('h3', '', 'World'),
    box('two', field('Time at the start', 'time', 'text', s.time, {pattern: '([01][0-9]|2[0-3]):[0-5][0-9]', placeholder: '12:00'}), choice('Weather', 'weather', s.weather, [['cycle', 'Changes by itself'], ['none', 'As the game has it']])),
    check('Traffic and people', 'ambient', s.ambient), box('two', range('Traffic', 'traffic', s.traffic), range('People', 'people', s.people)),
    check('Police', 'cops', s.cops), check('Wanted level', 'wanted', s.wanted), check('Names above players', 'nameplates', s.nameplates),
    choice('Anticheat', 'anticheat', s.anticheat, [['off', 'Off'], ['log', 'Only write it in the console'], ['kick', 'Kick the player']]),
  ]);
  body.append(el('p', 'hint', 'Friends and Everyone let people from the internet connect to this PC. They can find out your internet address, as with every game server at home.'));
}
function tabBackups(body, d) {
  body.append(el('p', 'hint', 'A backup has the settings, resources, databases and the identity of the server. Keep it private: whoever has it can pretend to be your server.'),
    box('row wrap', btn('Back up now', 'go', async () => {
      const on = d.state === 'running';
      if (on && !await ask('The server stops for the backup and starts again right after. Players are disconnected for a moment.', 'Back up')) return;
      toast('Backing up\u2026', 120000); await hostDo('backup'); toast(on ? 'Backup made. The server is starting again.' : 'Backup made'); await hostOpen();
    }), btn('Open folder', 'quiet', () => hostDo('open', 'backups'))));
  if (!d.backups.length) body.append(el('p', 'empty', 'No backups yet.'));
  const ul = el('ul', 'rows');
  for (const b of d.backups) {
    const li = el('li');
    li.append(box('', el('b', '', new Date(b.time * 1000).toLocaleString()), el('small', '', size(b.size) + (b.name.includes('before-restore') ? ', made before a restore' : ''))), btn('Restore', 'quiet', async () => {
      if (d.state !== 'stopped') throw Error('Stop the server first.');
      if (!await ask('Go back to this backup? What the server has now is backed up first.', 'Restore')) return;
      await hostDo('restore', b.name); toast('Restored'); await hostOpen();
    }));
    ul.append(li);
  }
  body.append(ul);
}
function tabFiles(body, d) {
  const ul = el('ul', 'rows');
  const row = (t, s, ...b) => { const li = el('li'); li.append(box('', el('b', '', t), el('small', '', s)), ...b); ul.append(li); };
  row('Server folder', d.folder, btn('Open', 'quiet', () => hostDo('open', 'folder')));
  row('Resources', 'Your scripts. Add, change or remove them', btn('Open', 'quiet', () => hostDo('open', 'resources')));
  row('server.toml', 'All settings. ParadiseMP keeps lines it doesn\u2019t know', btn('Check', 'quiet', async () => { const r = await hostDo('check'); toast('No problem found. ' + (r.text || '').slice(0, 300), 9000); }), btn('Open', 'quiet', () => hostDo('open', 'settings')));
  row('admins.txt', 'Who may use admin commands. To add someone who is playing, type: admin add and the name', btn('Open', 'quiet', () => hostDo('open', 'admins')));
  row('Server program', d.version || 'Version unknown');
  row('Delete this server', 'Its folder is moved to \u201cdeleted\u201d, so you can still get it back', btn('Delete', 'danger', async () => {
    if (d.state !== 'stopped') throw Error('Stop the server first.');
    if (!await ask(`Delete ${d.settings.name}?`, 'Delete')) return;
    await hostDo('delete'); H.cur = null; toast('Deleted'); await hostOpen();
  }));
  body.append(ul);
}

$('#newserver').onclick = drawNew;
$('#progpick').onclick = () => chooseProgram().catch(e => toast(e.message, 9000));
document.addEventListener('view', e => {
  H.on = e.detail === 'host';
  if (H.on) hostOpen().catch(err => toast(err.message));
});
(async function loop() {
  for (;;) { await new Promise(r => setTimeout(r, 1000)); if (H.on && !document.hidden) await poll().catch(() => {}); }
})();
