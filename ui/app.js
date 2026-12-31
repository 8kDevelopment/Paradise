'use strict'
// The engine of the pages: it asks Paradise for its state, draws the open page from it, and sends the buttons back.
const $ = s => document.querySelector(s)
const E = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]))
let S = null, D = null, W = {}, open = 'home', busy = new Set(), seenNotice = -1, sub = {graphics: 'presets', mods: 'mine', settings: 'general', notes: 'tequila', engine: 'main'}, X = {}
const T = s => W[s] || s

async function api(name, body) {
  const r = await fetch('api/' + name, {method: 'POST', body: JSON.stringify(body || {})})
  const j = await r.json()
  if (!j.ok) throw new Error(j.error || 'Something went wrong.')
  return j.data
}
// act sends a button. While it waits, the button cannot be pressed twice.
async function act(name, body, key) {
  key = key || name
  if (busy.has(key)) return
  busy.add(key)
  try { return await api(name, body) } catch (e) { toast(true, e.message, ''); return undefined } finally { busy.delete(key); await refresh() }
}

// morph changes only what is different, so nothing flickers and a control in use stays in use.
function morph(a, b) {
  if (a.nodeType !== b.nodeType || a.nodeName !== b.nodeName || (a.id || '') !== (b.id || '') || a.dataset?.k !== b.dataset?.k) { a.replaceWith(b); return }
  if (a.nodeType === 3) { if (a.data !== b.data) a.data = b.data; return }
  if (a.nodeType !== 1 || a.dataset.keep !== undefined && a.dataset.keep === b.dataset.keep) return
  for (const {name} of [...a.attributes]) if (!b.hasAttribute(name)) a.removeAttribute(name)
  for (const {name, value} of [...b.attributes]) if (a.getAttribute(name) !== value) a.setAttribute(name, value)
  const kids = [...b.childNodes]
  kids.forEach((n, i) => a.childNodes[i] ? morph(a.childNodes[i], n) : a.append(n))
  while (a.childNodes.length > kids.length) a.lastChild.remove()
  if (a.matches('select,input') && a !== document.activeElement) {
    if (a.matches('select')) { const o = a.querySelector('option[selected]'); if (o) a.value = o.value } else if (b.hasAttribute('value')) a.value = b.getAttribute('value')
  }
}
function draw(el, html) {
  const n = el.cloneNode(false)
  n.innerHTML = html
  const kids = [...n.childNodes]
  kids.forEach((k, i) => el.childNodes[i] ? morph(el.childNodes[i], k) : el.append(k))
  while (el.childNodes.length > kids.length) el.lastChild.remove()
}

let asking = false, again = false
async function refresh() {
  if (asking) { again = true; return }
  asking = true
  try {
    const lang = S?.config.language, was = S?.status.active
    S = await api('state')
    if (S.config.language !== lang || !D) await words()
    look(); paint()
    if (was === undefined || was && !S.status.active) (onOpen[open] || (() => {}))()
    if (S.notice.n && S.notice.n !== seenNotice) { if (seenNotice >= 0 || S.notice.n) toast(S.notice.bad, S.notice.text, S.notice.hint); seenNotice = S.notice.n }
  } catch (e) { if (!S) $('#page').textContent = 'Paradise is starting…' } finally { asking = false; if (again) { again = false; refresh() } }
}
async function words() {
  D = await api('schema')
  W = D.words || {}
  D.set = Object.fromEntries(D.settings.map(s => [s.key, s])); D.opt = Object.fromEntries(D.options.map(o => [o.key, o]))
  document.documentElement.lang = S.config.language || 'en'
  document.documentElement.dir = ['ar', 'fa'].includes(S.config.language) ? 'rtl' : 'ltr'
}
function look() {
  const l = S.config.look, r = document.documentElement
  r.dataset.accent = l.accent; r.dataset.glass = l.glass ? 'on' : 'off'; r.dataset.motion = l.motion ? 'on' : 'off'
  l.dense ? r.dataset.dense = '' : delete r.dataset.dense
}
function paint() {
  draw($('#nav'), rail()); draw($('#work'), work())
  draw($('#page'), `<div class="wrap" data-k="${open}/${sub[open] || ''}">${pages[open]()}</div>`)
  if (X.modal) draw($('#modal'), X.modal()); else $('#modal').replaceChildren()
  const log = $('.log'); if (log && X.stick !== false) log.scrollTop = log.scrollHeight
}
function go(p, s) {
  if (s) sub[p] = s
  if (p !== open || s) { open = p; $('#page').scrollTop = 0 }
  X.stick = true
  paint(); (onOpen[p] || (() => {}))()
}
function toast(bad, text, hint) {
  if (!text || !S?.config.notify && !bad) return
  const t = document.createElement('div')
  t.className = 'toast ' + (bad ? '' : 'good')
  t.innerHTML = `<i class="dot ${bad ? 'bad' : 'ok'}"></i><div><b>${E(T(text))}</b>${hint ? `<p>${E(T(hint))}</p>` : ''}</div><button class="btn quiet sm" aria-label="${E(T('Close'))}">✕</button>`
  t.querySelector('button').onclick = () => t.remove()
  if (!bad) document.querySelectorAll('.toast.good').forEach(x => x.remove())
  $('#toast').prepend(t)
  while ($('#toast').children.length > 3) $('#toast').lastChild.remove()
  setTimeout(() => t.remove(), bad ? 16000 : 6500)
}
// ask shows a question. It answers true only after the button.
function ask(title, text, yes, cls = 'main') {
  return new Promise(ok => {
    X.answer = v => { X.modal = null; X.answer = null; paint(); ok(v) }
    X.modal = () => `<div class="box" role="dialog" aria-modal="true" aria-label="${E(T(title))}"><h2>${E(T(title))}</h2><div class="muted">${text.split('\n').map(p => `<p>${E(T(p))}</p>`).join('')}</div><div class="row" style="justify-content:end"><button class="btn" data-do="no">${E(T('Cancel'))}</button><button class="btn ${cls}" data-do="yes" autofocus>${E(T(yes))}</button></div></div>`
    paint(); $('#modal [autofocus]')?.focus()
  })
}
// choose has a second way beside yes. It answers 'yes', 'other' or false.
async function choose(title, text, yes, other) {
  const v = ask(title, text, yes)
  const box = X.modal
  X.modal = () => box().replace('<button class="btn main" data-do="yes"', `<button class="btn" data-do="other">${E(T(other))}</button><button class="btn main" data-do="yes"`)
  paint(); $('#modal [autofocus]')?.focus()
  const a = await v
  return a === true ? 'yes' : a
}
function closeModal() { if (X.answer) X.answer(false); else { X.modal = null; paint() } }

document.addEventListener('click', e => {
  if (e.target.id === 'modal') return closeModal()
  const b = e.target.closest('[data-do]')
  if (!b || b.disabled) return
  const [n, ...a] = b.dataset.do.split('|')
  if (doing[n]) doing[n](...a, b); else act(n)
})
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' && X.modal) closeModal()
  if (e.ctrlKey && e.key >= '1' && e.key <= '7') { e.preventDefault(); go(Object.keys(pages)[e.key - 1]) }
  if (['F5', 'F3', 'F7'].includes(e.key) || e.ctrlKey && ['r', 'p', 'f', 'g', 's', 'u'].includes(e.key.toLowerCase())) e.preventDefault()
})
document.addEventListener('contextmenu', e => { if (!e.target.closest('input,.mono,.md,.log,dd')) e.preventDefault() })
document.addEventListener('dragover', e => e.preventDefault()); document.addEventListener('drop', e => e.preventDefault())
document.addEventListener('change', e => {
  const t = e.target, k = t.dataset
  if (k.scale) return set('ini', 'upscaler_mode', modeOf(t.value))
  if (k.cap) return set('opt', 'frame_cap', String(+t.value))
  if (k.ini) set('ini', k.ini, k.list ? k.list.split(',')[t.value] : t.value)
  else if (k.opt) set('opt', k.opt, k.list ? k.list.split(',')[t.value] : t.value.trim())
  else if (k.cfg) act('config', {[k.cfg]: t.value})
  else if (k.x) { X[k.x] = t.value; paint() }
})
document.addEventListener('input', e => {
  const t = e.target, k = t.dataset
  if (k.scale) t.parentElement.querySelector('output').textContent = scaleText(modeOf(t.value))
  else if (k.cap) t.parentElement.querySelector('output').textContent = t.value + ' FPS'
  else if (t.type === 'range') t.parentElement.querySelector('output').textContent = nice(k.list.split(',')[t.value])
  if (k.find) { X[k.find] = t.value; clearTimeout(X.wait); X.wait = setTimeout(paint, 120) }
})
document.addEventListener('scroll', e => { if (e.target.classList?.contains('log')) X.stick = e.target.scrollHeight - e.target.scrollTop - e.target.clientHeight < 30 }, true)

function set(kind, key, value) { document.activeElement?.blur?.(); return act('set', {[kind]: {[key]: value}}, kind + key) }

// The page is told when something changed. While nobody sees the window, nothing is asked and nothing is measured.
let ev = null
function listen() {
  if (ev) return
  ev = new EventSource('events')
  ev.onmessage = () => { if (!document.hidden) refresh() }
}
document.addEventListener('visibilitychange', () => { if (!document.hidden) refresh() })
setInterval(async () => {
  if (document.hidden || !S) return
  if (open === 'home') { try { X.load = await api('load'); draw($('#meter') || document.createElement('div'), meters()) } catch {} }
  if ((open === 'engine' || open === 'play') && (S.status.active || !X.log)) { try { X.log = await api('log'); paint() } catch {} }
}, 2000)
listen(); refresh()
