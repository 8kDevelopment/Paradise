'use strict';
const $ = s => document.querySelector(s);
const token = $('meta[name=paradise]').content;
let S = {servers: [], news: [], settings: {favorites: []}};
let onlyFavs = false, toastTimer;
const status = new Map();

async function api(method, path, body) {
  let res;
  try {
    res = await fetch(path, {method, headers: {'X-Paradise': token}, body: body && JSON.stringify(body)});
  } catch { throw Error('The launcher has closed. Open ParadiseMP again.'); }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw Error(data.error || 'Something went wrong.');
  return data;
}
function toast(msg, ms = 5000) {
  const t = $('#toast');
  t.textContent = msg; t.classList.add('show');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove('show'), ms);
}
function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) e.textContent = text;
  return e;
}
function show(view) {
  for (const b of document.querySelectorAll('nav button')) {
    const on = b.dataset.view === view;
    on ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current');
    $('#' + b.dataset.view).hidden = !on;
  }
  document.dispatchEvent(new CustomEvent('view', {detail: view}));
}
async function play(address, button) {
  button.disabled = true;
  let copied = false;
  if (address && !S.settings.custom) {
    try { await navigator.clipboard.writeText(address); copied = true; } catch {}
  }
  try {
    const r = await api('POST', '/api/play', {address});
    const how = copied ? 'enter ' + address + ' (it is copied).' : 'enter ' + address + '.';
    if (!address) toast('Starting the game.');
    else if (r.auto) toast('Starting the game. It joins the server when it has loaded. If not, press F8, open Direct connect and ' + how, 20000);
    else if (r.custom) toast('Starting your program for ' + address);
    else toast('Starting the game. When you are in, press F8, open Direct connect and ' + how, 20000);
  } catch (e) { toast(e.message, 9000); }
  button.disabled = false;
  refreshSetup();
}
function drawSetup() {
  const s = S.setup || {};
  $('#setup').hidden = !!S.settings.custom;
  $('#checks').replaceChildren(...[
    ['Paradise', s.paradise, 'Put Paradise.exe beside ParadiseMP.exe'],
    ['Tequila', s.engine, 'Open Paradise and press Connect Tequila'],
    ['Game', s.game, 'Open Paradise and press Connect the game'],
    ['Multiplayer mod' + (s.mod_build ? ' (build ' + s.mod_build + ')' : ''), s.mod && s.mods_on && !s.mod_old, !s.mod ? 'Put sixm.dll and sixm_host.dll in the mods folder' : !s.mods_on ? 'Mods are switched off in Paradise' : 'Too old to update itself. See below'],
  ].map(([name, ok, fix]) => {
    const li = el('li', ok ? 'ok' : 'bad', (ok ? '\u2713 ' : '\u2717 ') + name);
    if (!ok) li.append(el('small', '', fix));
    return li;
  }));
  $('#modold').hidden = !!S.settings.custom || !s.mod_old;
  $('#modold').textContent = s.mod_old || '';
  $('#paradise').disabled = !s.paradise;
  $('#where').textContent = [s.paradise && 'Paradise: ' + s.paradise, s.engine && 'Engine: ' + s.engine].filter(Boolean).join('\n');
}
async function refreshSetup() {
  try { S.setup = await api('GET', '/api/setup'); drawSetup(); } catch {}
}
async function toggleFav(address) {
  const f = new Set(S.settings.favorites);
  f.has(address) ? f.delete(address) : f.add(address);
  try { S.settings = await api('POST', '/api/settings', {...S.settings, favorites: [...f]}); }
  catch (e) { toast(e.message); }
  draw();
  document.querySelector(`[data-star="${CSS.escape(address)}"]`)?.focus();
}
function paintStatus(node, s) {
  const st = status.get(s.address);
  node.className = 'stat';
  if (!st) node.textContent = 'Checking';
  else if (!st.known) node.textContent = s.max_players ? 'Up to ' + s.max_players + ' players' : '';
  else if (!st.online) { node.textContent = 'Offline'; node.classList.add('off'); }
  else { node.textContent = `${st.players} / ${st.max_players || s.max_players} playing`; node.classList.add('on'); }
}
function draw() {
  const q = $('#search').value.trim().toLowerCase();
  const favs = new Set(S.settings.favorites);
  const known = new Set(S.servers.map(s => s.address));
  const all = S.servers.concat([...favs].filter(a => !known.has(a)).map(a => ({name: a, address: a, description: 'Saved address', tags: [], unlisted: true})));
  const rows = all.filter(s => (!onlyFavs || favs.has(s.address)) &&
    [s.name, s.address, s.description, ...(s.tags || [])].join(' ').toLowerCase().includes(q));
  rows.sort((a, b) => favs.has(b.address) - favs.has(a.address));
  const list = $('#list');
  list.replaceChildren(...rows.map(s => {
    const li = el('li'), fav = favs.has(s.address);
    const star = el('button', 'star', fav ? '★' : '☆');
    star.dataset.star = s.address;
    star.setAttribute('aria-pressed', fav);
    star.setAttribute('aria-label', 'Favorite ' + s.name);
    star.onclick = () => toggleFav(s.address);
    const info = el('div');
    info.append(el('h3', '', s.name), el('p', '', s.description));
    if (!s.unlisted) info.append(el('p', '', s.address));
    const stat = el('span', 'stat');
    stat.dataset.stat = s.address;
    if (!s.unlisted) paintStatus(stat, s);
    const go = el('button', 'go', 'Play');
    go.setAttribute('aria-label', 'Play on ' + s.name);
    go.onclick = () => play(s.address, go);
    li.append(star, info, stat, go);
    return li;
  }));
  if (!rows.length) list.append(el('p', 'empty', onlyFavs && !favs.size ? 'No favorites yet. Select the star beside a server to save it.' : 'No servers match.'));
}
async function load() {
  $('#refresh').disabled = true;
  try {
    S = await api('GET', '/api/state');
    S.news ||= [];
    $('#example').hidden = !S.example;
    $('#website').hidden = !S.website;
    $('#update').hidden = !S.update_ready;
    $('#update span').textContent = `Version ${S.update.version} is ready. ${S.update.notes || ''}`;
    $('#ver').textContent = 'ParadiseMP ' + S.version;
    $('#custom').checked = S.settings.custom;
    $('#own').hidden = !S.settings.custom;
    drawSetup();
    $('#pname').value = S.settings.player_name;
    $('#gpath').value = S.settings.game_path;
    $('#gargs').value = S.settings.args;
    $('#stories').replaceChildren(...S.news.map(n => {
      const a = el('article');
      a.append(el('h3', '', n.title), el('time', '', n.date), el('p', '', n.body));
      return a;
    }));
    if (!S.news.length) $('#stories').append(el('p', 'empty', 'No news yet.'));
    if (S.feed_error) toast(S.feed_error);
    status.clear(); draw();
    for (const s of S.servers) {
      api('GET', '/api/status?address=' + encodeURIComponent(s.address)).then(r => {
        status.set(s.address, r);
        const n = document.querySelector(`[data-stat="${CSS.escape(s.address)}"]`);
        if (n) paintStatus(n, s);
      }).catch(() => {});
    }
  } catch (e) { toast(e.message); }
  $('#refresh').disabled = false;
}
document.querySelectorAll('nav button').forEach(b => b.onclick = () => show(b.dataset.view));
$('#search').oninput = draw;
$('#refresh').onclick = load;
$('#favs').onclick = e => { onlyFavs = !onlyFavs; e.currentTarget.setAttribute('aria-pressed', onlyFavs); draw(); };
$('#direct').onsubmit = e => { e.preventDefault(); play($('#addr').value.trim(), e.submitter); };
$('#prefs').onsubmit = async e => {
  e.preventDefault();
  try {
    S.settings = await api('POST', '/api/settings', {...S.settings, custom: $('#custom').checked, player_name: $('#pname').value, game_path: $('#gpath').value, args: $('#gargs').value});
    $('#gpath').value = S.settings.game_path;
    drawSetup();
    toast('Settings saved');
  } catch (err) { toast(err.message); }
};
$('#custom').onchange = e => { $('#own').hidden = !e.target.checked; };
$('#solo').onclick = e => play('', e.currentTarget);
$('#paradise').onclick = () => api('POST', '/api/paradise').catch(e => toast(e.message));
window.addEventListener('focus', refreshSetup);
$('#website').onclick = () => api('POST', '/api/open?which=website').catch(e => toast(e.message));
$('#update button').onclick = () => api('POST', '/api/open?which=update').catch(e => toast(e.message));
new EventSource('/alive');
load();
