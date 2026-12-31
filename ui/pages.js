'use strict'
// What the seven pages show. Every value comes from Paradise's state, and every button is a real action.
const icon = (d, f) => `<svg viewBox="0 0 24 24" fill="${f ? 'currentColor' : 'none'}" stroke="${f ? 'none' : 'currentColor'}" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`
const I = {
  home: icon('<path d="M3 11.5 12 4l9 7.5"/><path d="M5.5 10v9.5h13V10"/><path d="M10 19.5v-5h4v5"/>'), play: icon('<path d="M7 4.6v14.8c0 .9 1 1.4 1.7.9l11-7.4a1.1 1.1 0 0 0 0-1.8l-11-7.4c-.7-.5-1.7 0-1.7.9z"/>', 1),
  graphics: icon('<rect x="3" y="4.5" width="18" height="12.5" rx="2.4"/><path d="M8.5 20.5h7M12 17v3.5"/><path d="m7 13 3-3.5 2.4 2.6L15 9l2.6 4"/>'), engine: icon('<circle cx="12" cy="12" r="3.2"/><path d="M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.2 2.2M16.2 16.2l2.2 2.2M18.4 5.6l-2.2 2.2M7.8 16.2l-2.2 2.2"/>'),
  mods: icon('<path d="M12 3 3.5 7.5v9L12 21l8.5-4.5v-9z"/><path d="M3.5 7.5 12 12l8.5-4.5M12 12v9"/>'), settings: icon('<path d="M4 7h10M18 7h2M4 17h2M10 17h10M4 12h4M12 12h8"/><circle cx="16" cy="7" r="2"/><circle cx="8" cy="17" r="2"/><circle cx="10" cy="12" r="2"/>'),
  notes: icon('<path d="M6 3.5h8.5L19 8v12.5H6z"/><path d="M14 3.5V8h5M9 12.5h7M9 16h5"/>'), stop: icon('<rect x="6" y="6" width="12" height="12" rx="2.5"/>', 1), back: icon('<path d="M4.5 9h9a5.5 5.5 0 0 1 0 11H9"/><path d="M8.5 5 4.5 9l4 4"/>'),
}
const V = v => ({off: T('Off'), on: T('On'), auto: T('Auto'), default: T('Default')}[v])
function nice(v) {
  v = String(v)
  return V(v) || W[v] || ({'series-s': 'Series S', 'series-x': 'Series X', dlss: 'DLSS', fsr: 'FSR', xess: 'XeSS', dci_p3: 'DCI-P3', bt2020: 'BT.2020', renodx: 'RenoDX', psychov: 'PsychoV', photopic_drt: 'Photopic DRT', vanilla_plus: 'Vanilla+', sdr: 'SDR', rcas: 'RCAS', cas: 'CAS', vram: 'VRAM', nr: 'NR', cutscenes: T('Only in cutscenes'), square_dpad_down: 'Square/X + D-pad down', triangle_dpad_down: 'Triangle/Y + D-pad down', stick_clicks: 'L3 + R3', steam_grip: 'Steam Grip'}[v]) ||
    (/^[a-z]/.test(v) && !/^\d/.test(v) ? v[0].toUpperCase() + v.slice(1).replace(/_/g, ' ') : v)
}
const btn = (d, label, cls = '', extra = '') => `<button class="btn ${cls}" data-do="${E(d)}" ${extra}>${label}</button>`
const card = (w, title, body, side = '') => `<section class="card ${w}">${title ? `<h2><span>${E(T(title))}</span>${side}</h2>` : ''}${body}</section>`
const head = (t, p, side = '') => `<header class="head"><div><h1>${E(T(t))}</h1><p>${E(T(p))}</p></div>${side}</header>`
const tabs = (p, l) => `<div class="tabs" role="tablist">${l.map(([k, n]) => `<button role="tab" aria-selected="${sub[p] === k}" class="${sub[p] === k ? 'on' : ''}" data-do="sub|${p}|${k}">${E(T(n))}</button>`).join('')}</div>`
const sw = (d, on, off, label) => `<button class="sw" role="switch" aria-checked="${!!on}" aria-label="${E(label)}" data-do="${E(d)}" ${off ? 'disabled' : ''}></button>`
const size = n => !n ? '0' : n >= 1073741824 ? (n / 1073741824).toFixed(1) + ' GB' : n >= 1048576 ? Math.round(n / 1048576) + ' MB' : Math.max(1, Math.round(n / 1024)) + ' KB'
const running = () => S.status.active && S.status.kind === 'play'
const optv = k => { const o = D.opt[k], v = S.config.options?.[k]; return v ?? o.def }

function rail() {
  const l = [['home', 'Home'], ['play', 'Play'], ['graphics', 'Graphics'], ['engine', 'Engine'], ['mods', 'Mod Manager'], ['settings', 'Settings'], ['notes', 'Patch Notes']]
  const mark = {engine: S.update, settings: S.appUpdate, notes: S.config.seen !== S.version}
  return `<div class="brand"><img src="icon.svg" alt=""><div><b>Paradise</b><small>${E(S.version)}</small></div></div>` +
    l.map(([k, n]) => `<button class="tab ${open === k ? 'on' : ''}" data-do="go|${k}" ${open === k ? 'aria-current="page"' : ''} title="${E(T(n))}">${I[k]}<span>${E(T(n))}</span>${mark[k] ? '<i></i>' : ''}</button>`).join('') +
    `<div class="rail-end"><div class="conn">${S.engine.ok ? `<button class="verb" data-do="versions" title="${E(T('Versions'))}"><i class="dot ok"></i>Tequila ${E(S.engine.version)}</button>` : `<span><i class="dot bad"></i>Tequila ${E(T('not connected'))}</span>`}<span><i class="dot ${running() ? 'live' : S.game.ok ? 'ok' : 'bad'}"></i>${E(T(running() ? 'Game is running' : S.game.ok ? 'Game connected' : 'Game not connected'))}</span></div></div>`
}

function work() {
  const s = S.status
  if (!s.active) return ''
  const m = s.making
  if (m) return `<div class="job"><div class="row between"><div class="grow"><b>${E(T('Native is building its shaders'))}</b><p class="muted small">${E([m.stepLine, m.countLine, m.doingLine].filter(Boolean).join(' · ') || m.title)}</p></div>${m.canPlayNow && s.kind === 'play' ? btn('making', E(m.playLabel || T('Play now')), 'main sm') : ''}${btn('stop', T('Stop'), 'sm quiet')}</div>
    <div class="track long ${m.indeterminate ? 'un' : ''}"><i style="width:${m.percent}%"></i></div><p class="dim small">${E(T('This happens once and can take several minutes. It is not an error. Leave it running.'))}</p></div>`
  const pc = s.total > 0 ? Math.floor(100 * s.done / s.total) : 0
  const mb = s.total > 1048576 && /ownload|xtract|pdating/.test(s.message)
  return `<div class="job"><div class="row between"><div class="grow clip"><b>${E(T(s.message))}</b> <span class="dim small">${s.total > 0 ? (mb ? size(s.done) + ' / ' + size(s.total) : s.done + ' / ' + s.total) : ''}</span></div>${['play', 'shaders'].includes(s.kind) ? btn('stop', I.stop + T('Stop'), 'sm red') : ''}</div>${s.phase === 'running' ? '' : `<div class="track long ${s.total > 0 ? '' : 'un'}"><i style="width:${pc}%"></i></div>`}</div>`
}

// playButton says what is still to do before the game can start.
function playButton(cls = 'big') {
  if (running()) return btn('stop', I.stop + E(T('Stop game')), cls + ' red')
  if (!S.engine.ok) return btn('connect', E(T('Connect Tequila')), cls + ' main')
  if (!S.game.ok) return btn('browse|game', E(T('Connect the game')), cls + ' main')
  if (S.checks.some(c => c.ok === 0 && c.fix === 'runtimes')) return btn('runtimes', E(T('Install runtime files')), cls + ' main', S.status.active ? 'disabled' : '')
  return btn('play', I.play + E(T('Play')), cls + ' main', S.status.active ? 'disabled' : '')
}
function meters() {
  const l = X.load || {}
  return [['Processor', l.cpu], ['Graphics card', l.gpu], ['Memory', l.ram], ['Video memory', l.vram]].map(([n, v]) => `<div><span>${E(T(n))}<b>${v >= 0 ? Math.round(v) + '%' : '–'}</b></span><div class="track"><i style="width:${v >= 0 ? v : 0}%"></i></div></div>`).join('')
}
const activePreset = () => S.presets.find(p => p.id === S.active)
function brief(t, n = 5) {
  const l = String(t || '').split('\n').map(x => x.trim()).filter(x => /^[-*] /.test(x)).slice(0, n)
  return l.length ? md(l.join('\n')) : `<p>${E(String(t || '').slice(0, 300))}</p>`
}

// md shows release notes. Everything is escaped first, so a note can hold no code and no pictures.
function md(t) {
  let out = '', list = false
  const line = s => E(s).replace(/`([^`]+)`/g, '<code>$1</code>').replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>').replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
  for (const raw of String(t).split(/\r?\n/)) {
    const s = raw.trim(), li = /^[-*•] +(.*)/.exec(s), h = /^#{1,6} +(.*)/.exec(s)
    if (li) { out += (list ? '' : '<ul>') + `<li>${line(li[1])}</li>`; list = true; continue }
    if (list) { out += '</ul>'; list = false }
    if (h) out += `<h3>${line(h[1])}</h3>`; else if (s && !/^[-=*_|:\s]+$/.test(s) && !/^<.*>$/.test(s)) out += `<p>${line(s.replace(/^\||\|$/g, '').replace(/\|/g, ' · '))}</p>`
  }
  return out + (list ? '</ul>' : '')
}

// ---- one row for a setting of the game or an option of the start ----
function lockOf(key, v) {
  const l = S.locks[key] || {}
  return l['!'] || (v === undefined ? l['*'] : v === 'off' || v === 'default' ? '' : l[v] || l['*']) || ''
}
function control(kind, key, choices, now, def) {
  const lk = (kind === 'opt' ? '+' : '') + key, attr = `data-${kind}="${key}"`, all = lockOf(lk), hard = (S.locks[lk] || {})['!']
  const list = kind === 'ini' && !choices.includes('default') ? ['default', ...choices] : choices
  const plain = list.filter(c => c !== 'default')
  if (plain.length === 2 && plain.includes('on') && plain.includes('off') && (def === 'on' || def === 'off')) {
    const on = (now === 'default' ? def : now) === 'on'
    return sw(`set|${kind}|${key}|${on ? 'off' : 'on'}`, on, hard || all && !on, key)
  }
  if (list.length <= 4 && list.join('').length < 24) return `<div class="seg">${list.map(c => `<button class="${c === now ? 'on' : ''}" data-do="set|${kind}|${key}|${E(c)}" ${hard || lockOf(lk, c) ? `disabled title="${E(T(lockOf(lk, c)))}"` : ''}>${E(nice(c))}</button>`).join('')}</div>`
  if (list.length > 13 && plain.every(c => /^[+-]?[\d.]+( EV|x|%)?$/.test(c)) && !['resolution', 'hdr_peak_nits'].includes(key)) {
    const i = Math.max(0, plain.indexOf(now === 'default' ? near(plain, def) : now))
    return `<div class="range"><input type="range" min="0" max="${plain.length - 1}" value="${i}" ${attr} data-list="${E(plain.join(','))}" aria-label="${E(key)}" ${hard || all ? 'disabled' : ''}><output>${now === 'default' ? E(T('Default')) : E(nice(now))}</output></div>`
  }
  return `<select ${attr} aria-label="${E(key)}" ${hard ? 'disabled' : ''}>${list.map(c => `<option value="${E(c)}" ${c === now ? 'selected' : ''} ${lockOf(lk, c) ? 'disabled' : ''}>${E(nice(c))}${c === 'default' && def && kind === 'ini' && def.length < 9 ? ': ' + E(nice(def)) : ''}</option>`).join('')}</select>`
}
// What an upscaler mode draws, as a part of the width. The named steps are Tequila's.
const steps = [['ultra performance', 33, 1 / 3], ['performance', 50, .5], ['balanced', 58, .58], ['quality', 67, 2 / 3], ['ultra quality', 77, .77], ['native', 100, 1]]
const partOf = m => (steps.find(s => s[0] === m) || [])[2] ?? (/^[\d.]+$/.test(m || '') ? +m : 2 / 3)
const percentOf = m => (steps.find(s => s[0] === m) || [])[1] ?? Math.round(partOf(m) * 100)
const modeOf = p => (steps.find(s => s[1] === +p) || [])[0] || (p / 100).toFixed(2)
function drawn(m) {
  const [w, h] = (S.out || '').split('x').map(Number), k = partOf(m), u = k === 1 ? 1 : 16
  const n = x => Math.max(1, Math.min(Math.floor(x / u), Math.round(x * k / u))) * u
  return w ? `${n(w)}x${n(h)}` : ''
}
const scaleText = m => `${percentOf(m)}%${drawn(m) ? ' · ' + drawn(m) : ''}`
// scaleRow is the upscaler mode with its slider from 33 to 100%.
function scaleRow(list, now, off) {
  const own = now !== 'default' && !list.includes(now)
  return `<div class="col">${`<select data-ini="upscaler_mode" aria-label="upscaler_mode" ${off ? 'disabled' : ''}>${['default', ...list].map(c => `<option value="${E(c)}" ${c === now ? 'selected' : ''} ${lockOf('upscaler_mode', c) ? 'disabled' : ''}>${E(nice(c))}</option>`).join('')}${own ? `<option value="${E(now)}" selected>${E(T('Own'))} ${percentOf(now)}%</option>` : ''}</select>`}<div class="range"><input type="range" min="33" max="100" step="1" value="${percentOf(now)}" data-scale="1" list="scale-steps" aria-label="${E(T('Render scale'))}" ${off || lockOf('upscaler_mode', '0.75') ? 'disabled' : ''}><output>${scaleText(now)}</output></div><datalist id="scale-steps">${steps.map(s => `<option value="${s[1]}">`).join('')}</datalist></div>`
}
const capRow = (list, now, off) => { const n = /^\d+$/.test(now); return `<div class="col"><select data-opt="frame_cap" aria-label="frame_cap" ${off ? 'disabled' : ''}>${[...new Set([...list, ...(n ? [now] : [])])].map(c => `<option value="${E(c)}" ${c === now ? 'selected' : ''}>${E(nice(c))}</option>`).join('')}</select><div class="range"><input type="range" min="10" max="1000" step="1" value="${n ? now : 60}" data-cap="1" aria-label="FPS" ${off ? 'disabled' : ''}><output>${n ? now + ' FPS' : E(nice(now))}</output></div></div>` }
function near(l, d) {
  const x = parseFloat(d)
  if (isNaN(x)) return l[Math.floor(l.length / 2)]
  return l.reduce((a, b) => Math.abs(parseFloat(b) - x) < Math.abs(parseFloat(a) - x) ? b : a)
}
const whenText = {start: 'next start', reset: 'reloads the picture', native: ''}
function row(kind, key) {
  const s = kind === 'ini' ? D.set[key] : D.opt[key]
  if (!s) return ''
  const now = kind === 'ini' ? S.ini[key] || 'default' : optv(key), def = kind === 'ini' ? s.usual : s.def
  let ctl
  if (kind === 'opt' && key === 'resolution') {
    const l = ['default', ...D.set.resolution.choices], own = !l.includes(now)
    ctl = X.res || own ? `<input type="text" placeholder="3440x1440" value="${own ? E(now) : ''}" data-opt="resolution" aria-label="resolution" style="min-width:110px;width:120px">${btn('res', T('List'), 'sm')}` : `${control('opt', key, l, now, def).replace(E(T('Default')), `${E(T('Auto'))}${S.out ? ': ' + E(S.out) : ''}`)}${btn('res', T('Own'), 'sm')}`
  } else if (kind === 'opt' && !s.choices) {
    ctl = now === 'auto' ? `${btn(`num|${key}`, T('Auto'), 'sm')}` : `<input type="text" inputmode="numeric" value="${E(now)}" data-opt="${key}" aria-label="${E(s.label)}" style="min-width:80px;width:90px"><span class="dim">${E(s.unit)}</span>`
  } else if (kind === 'opt' && key === 'display') {
    const l = S.hardware.screens || []
    ctl = `<select data-opt="display" aria-label="display">${[['default', T('Default')], ...l.map(x => [String(x.n), `${x.n}: ${x.w}x${x.h}`]), ...(now !== 'default' && !l.some(x => String(x.n) === now) ? [[now, now]] : [])].map(([v, n]) => `<option value="${v}" ${v === now ? 'selected' : ''}>${E(n)}</option>`).join('')}</select>`
  } else if (kind === 'ini' && key === 'upscaler_mode') ctl = scaleRow(s.choices, now, lockOf('upscaler_mode') || (S.locks.upscaler_mode || {})['!'])
  else if (kind === 'opt' && key === 'frame_cap') ctl = capRow(s.choices, now)
  else if (s.free) return ''
  else ctl = control(kind, key, s.choices || [], now, def)
  const why = lockOf((kind === 'opt' ? '+' : '') + key), changed = now !== (kind === 'ini' ? 'default' : s.def)
  const tags = (kind === 'ini' && s.native || s.engine === 'native' ? `<span class="tag">Native</span>` : s.engine === 'classic' ? `<span class="tag">Classic</span>` : '') + (kind === 'opt' || whenText[s.when] ? `<span class="tag">${E(T(kind === 'opt' ? 'next start' : whenText[s.when]))}</span>` : '')
  return `<div class="set ${why ? 'off' : ''}" data-k="${kind}-${key}"><div><b>${E(T(s.label || key))}</b>${tags}<div class="about">${E(T(s.about))}</div></div><div class="ctl"><button class="undo ${changed ? 'on' : ''}" data-do="set|${kind}|${key}|${kind === 'ini' ? 'default' : E(s.def)}" title="${E(T('Back to default'))}" aria-label="${E(T('Back to default'))}">${I.back}</button>${ctl}</div>${why ? `<div class="why">${E(T(why))}</div>` : ''}</div>`
}
const rows = l => l.split(/\s+/).filter(Boolean).map(k => k[0] === '+' ? row('opt', k.slice(1)) : row('ini', k)).join('')

// ---- the groups of the Graphics page. A setting that is in none of them shows under Advanced. ----
const groups = [
  ['presets', 'Presets', ''],
  ['display', 'Display', '+resolution display_mode +display +frame_cap +vsync +tearing +ultrawide aspect_ratio hud_placement hud_scale supersampling stretch cutscene_bars pause_bars frame_rate desired_fps pace sync_interval gamma exposure adapter keep_awake dark_title'],
  ['upscaling', 'Upscaling', 'upscaler upscaler_mode upscaler_sharpening upscaler_sharpener +dlss_preset dlss_preset +dlss_int8 fsr4_int8 sharper_textures sharpen_intensity scaling_mode taa neural_rendering neural_rendering_scale nr_style nr_preset nr_intensity nr_structure nr_tone nr_skin nr_passes nr_color_tone'],
  ['framegen', 'Frame generation', 'frame_generation frame_generator reflex +fg_camera +mfg_unlocker +optiscaler +fg_fill_gaps +fsr_motion frame_warp frame_warp_reach'],
  ['rt', 'Ray tracing', 'ray_tracing path_tracing ray_reconstruction +rr_preset rr_preset +rr_water beer_rr rt_directional_shadows rt_local_shadows rt_lod_light_shadows rt_dynamic_shadows distant_rt_shadows standalone_rtao full_reflections +rt_far_objects +steady_light bvh_quality light_estimate neutral_probe reflection_estimate hw_rt_host hw_rt_positions hw_rt_compact'],
  ['hdr', 'HDR', 'hdr hdr_peak_nits hdr_peak_brightness hdr_paper_white hdr_brightness hdr_brightness_multiplier hdr_black_level reno4_peak_nits hdr_game_nits hdr_ui_nits hdr_tonemap hdr_gamut_target hdr_exposure hdr_highlights hdr_shadows hdr_contrast hdr_saturation hdr_blowout hdr_black_floor hdr_grade_strength hdr_scotopic_shift hdr_local_exposure_shadow hdr_local_exposure_highlight hdr_local_exposure_detail hdr_bloom hdr_lens_flares hdr_dynamic_gradient hdr_vignette dolby_vision color_temperature'],
  ['textures', 'Textures', 'texture_quality texture_detail texture_streaming_quality vehicle_max_texture_quality ped_max_texture_quality ped_prop_max_texture_quality weapon_max_texture_quality decal_quality pom_quality +mip_bias mip_bias manual_mip_bias max_tex_upgrades_per_frame decoration_resolution_shift tex_lod_scale_global tex_lod_scale_mat_high tex_lod_scale_mat_med tex_lod_scale_mat_low tex_lod_scale_buildings tex_lod_scale_objects tex_lod_scale_hd tex_lod_scale_orphan_hd tex_lod_scale_lod tex_lod_scale_slod1 tex_lod_scale_slod2 tex_lod_scale_slod3 tex_lod_scale_slod4'],
  ['lod', 'Distance and detail', '+console_detail +fine_hair draw_scale lod_scale crowd_density traffic_density vehicle_hd_count vehicle_lod_bias small_cull_threshold tessellation damage_models_enabled hair_simulation_quality hair_gpu_memory_budget fur_display_quality'],
  ['shadows', 'Shadows', 'directional_shadow_quality local_shadow_quality shadow_soft_shadows +sharp_shadows +rdna2_shadows shadow_long_shadows shadow_grass_shadows shadow_particle_shadows shadow_alpha_shadow_quality shadow_alpha_tinted_shadows world_height_shadow_quality directional_screen_space_shadow_quality shadow_lift'],
  ['light', 'Light and effects', 'lighting_quality global_illumination_quality reflection_quality mirror_quality mirror_light volumetrics_quality volumetrics_lighting_quality volumetrics_raymarch_resolution_unclamped +fog_filter fog_cap particle_quality subsurface_scatter_quality deepsurface_quality alpha_transmission ssro_sample_count depth_of_field motion_blur motion_blur_limit motion_blur_scale vignette aim_vignette dark_edges darkening_strength screen_overlay lens_flare lens_flares_screen_res_div_exponent heat_haze yellow_filter +weather_fix rain_fix weather +rain_barriers'],
  ['foliage', 'Foliage and water', 'tree_quality grass_lod imposter_quality tree_tessellation_enabled +amd_foliage water_quality water_lighting_quality water_simulation_quality water_surface_wave_sim_quality water_tessellation_quality water_reflection_ssr water_reflection_res_x water_reflection_res_y water_light +water_sparkles'],
  ['advanced', 'Advanced', ''],
]
const inSettings = 'first_person first_person_fov third_person_fov panel_scale panel_opacity perf_alerts overlay_mode overlay_key f10_style panel_side skip_start screenshot_folder pause_idle camera_notice first_person_prompt first_person_key pad_first_person'
const audio = 'audio_volume audio_mute_background audio_speakers audio_latency audio_cores audio_realtime dsp_gain'
// these are set by an option of the same name already
const twice = ['steady_indirect_light', 'skip_intro', 'resolution', 'audio_device', 'audio_device_name']
function advancedKeys() {
  const used = new Set((groups.map(g => g[2]).join(' ') + ' ' + inSettings + ' ' + audio).split(/\s+/).concat(twice))
  return D.settings.filter(s => !used.has(s.key) && !s.launch && !s.free).map(s => s.key).join(' ')
}

const connectRow = (what, title, path, good, problem, sideInfo) => `<div class="item"><i class="dot ${good ? 'ok' : 'bad'}"></i><div class="t"><b>${E(T(title))}</b><p class="mono clip" title="${E(path)}">${path ? E(path) : E(T('Nothing chosen yet'))}</p>${good ? `<p>${E(sideInfo)}</p>` : `<p style="color:var(--bad)">${E(T(problem))}</p>`}</div>${btn('browse|' + what, T(path && !good ? 'Reconnect' : 'Browse'), good ? '' : 'main', running() ? 'disabled' : '')}</div>`
function connection() {
  const e = S.engine, g = S.game
  return `<div class="list">${connectRow('engine', 'Tequila folder', S.config.tequila, e.ok, e.problem, `${T('Version')} ${e.version} · ${T('build')} ${e.build}`)}${connectRow('game', 'game_scarlett_master.exe', S.config.game, g.ok, g.problem, `${size(g.size)}${S.fit === 'yes' ? ' · 1.0.2.1' : ''}`)}</div>
  <div class="row" style="margin-top:14px">${btn('test', T('Test connection'), '', S.status.active || !e.ok || !g.ok ? 'disabled' : '')}${!e.ok ? btn('connect', T('Set up'), '', S.status.active ? 'disabled' : '') : ''}<span class="dim small grow">${E(T('Paradise uses only these two places. It searches nothing on your PC.'))}</span></div>`
}
const modeCards = () => `<div class="mode">${[['native', 'Native', 'Makes a Windows program from your own game and runs that.'], ['classic', 'Classic', 'Runs the console version and translates it while you play. Works with most game versions.']].map(([k, n, t]) => `<button class="${optv('engine') === k ? 'on' : ''}" data-do="mode|${k}" ${running() ? 'disabled' : ''} aria-pressed="${optv('engine') === k}"><b>${n}</b><p>${E(T(t))}</p><p class="${k === 'native' && (S.fit === 'no' || S.hardware.bar === 0 || !S.engine.native) ? '' : 'dim'}">${E(T(modeState(k)))}</p></button>`).join('')}</div>`
function modeState(k) {
  if (!S.engine.ok) return 'Connect Tequila first.'
  if (k === 'classic') return S.engine.classic ? `${T('Shader cache')}: ${size(S.cache)}` : 'Files are missing.'
  if (!S.engine.native) return 'Files are missing.'
  if (S.hardware.bar === 0) return 'Your PC cannot run it now: Resizable BAR is off or missing.'
  if (S.fit === 'no') return 'Your game version does not fit. Tequila will start Classic.'
  if (S.native.made) return `${T('render.pack is ready')}, ${S.native.when}`
  if (S.native.stale) return 'Tequila is new, so render.pack is built again once at the next start. This can take several minutes. It is not an error.'
  return S.native.room || 'render.pack is built once at the first start.'
}

const pages = {
  home() {
    const p = activePreset(), n = X.notes, note = n && (n.tequila.find(x => x.now) || n.tequila[0]), own = n && n.paradise[0], last = S.config.last
    return `<section class="card hero w12"><h1>Paradise</h1><p class="sub">${E(running() ? T(S.status.phase === 'making' ? 'Native is building its shaders' : S.status.phase === 'running' ? 'The game is running.' : 'Starting the game') + (S.status.left > 500 ? ` ${T('Shaders left to build')}: ${S.status.left.toLocaleString()}` : '') : S.engine.ok && S.game.ok ? `Tequila ${S.engine.version} · ${nice(optv('engine'))} · ${p ? T(p.name) : T('Custom')}` : T('Connect Tequila and your game to begin.'))}</p><div class="row">${playButton()}${btn('go|play', T('Launch options'))}</div></section>
    ${bundleNote()}${S.update ? `<div class="note row between"><span>${E(T('Tequila'))} ${E(S.update.version)} ${E(T('is available.'))}</span>${btn('go|engine', T('Show'), 'sm')}</div>` : ''}${S.appUpdate ? `<div class="note row between"><span>Paradise ${E(S.appUpdate.version)} ${E(T('is available.'))}</span>${btn('app-update', T('Update'), 'sm main', S.status.active ? 'disabled' : '')}</div>` : ''}
    <div class="grid"><div class="w7 stack">${card('', 'Connection', connection())}${card('', 'Quick settings', rows('upscaler_mode frame_generation reflex') + rows('+frame_cap +overlay'))}</div>
    <div class="w5 stack">${card('', 'Engine', `<dl class="facts"><dt>Tequila</dt><dd>${S.engine.ok ? E(S.engine.version) : E(T('not connected'))}</dd><dt>${E(T('Mode'))}</dt><dd>${nice(optv('engine'))}</dd><dt>${E(T('Preset'))}</dt><dd>${E(p ? T(p.name) : T('Custom'))}</dd><dt>${E(T('Graphics card'))}</dt><dd>${E(S.hardware.gpu || '–')}${S.hardware.vram ? `, ${Math.round(S.hardware.vram)} GB` : ''}</dd>${last ? `<dt>${E(T('Last played'))}</dt><dd>${E(last.when)}, ${last.minutes} min</dd>` : ''}</dl><div class="meter" id="meter" data-keep="meter" style="margin-top:16px">${meters()}</div>`)}
    ${card('', 'Latest patch notes', note || own ? `<div class="stack" style="gap:10px">${own ? `<div class="md"><b>Paradise ${E(own.version)}</b>${brief(own.text, 4)}</div>` : ''}${note ? `<div class="md"><b>Tequila ${E(note.version)}</b>${brief(note.text, 3)}</div>` : ''}</div>` : `<p class="muted">${E(T('Loading…'))}</p>`, btn('go|notes', T('All'), 'sm quiet'))}</div></div>`
  },
  play() {
    const p = activePreset(), q = (k, d) => nice(S.ini[k] || d)
    return head('Play', 'Everything for the next start of the game.', playButton()) + `<div class="grid"><div class="w7 stack">
    ${card('', 'Connection', connection())}${card('', 'Engine mode', modeCards())}
    ${card('', 'Launch options', D.options.filter(o => o.page === 'play').map(o => row('opt', o.key)).join('') + cfgRow('boost', 'Game goes first', 'Windows gives the game more processor time than other programs. While shaders are made, the PC can then feel stuck.') + cfgRow('minimise', 'Minimise while playing', 'Paradise then uses almost no processor or graphics card.'))}</div>
    <div class="w5 stack">${card('', 'Launch check', `<div class="list">${S.checks.map(c => `<div class="item"><i class="dot ${['bad', 'ok', 'warn'][c.ok]}"></i><div class="t"><b>${E(T(c.name))}</b><p>${E(T(c.text))}</p></div>${c.fix ? btn('fix|' + c.fix, T({runtimes: 'Install', repair: 'Repair', engine: 'Browse', game: 'Browse', mods: 'Show', prepare: 'Prepare', nvidia: 'Set'}[c.fix]), 'sm', S.status.active ? 'disabled' : '') : ''}</div>`).join('')}</div>`)}
    ${card('', 'Graphics now', `<dl class="facts"><dt>${E(T('Preset'))}</dt><dd>${E(p ? T(p.name) : T('Custom'))}</dd><dt>${E(T('Resolution'))}</dt><dd>${E(nice(optv('resolution')))}</dd><dt>${E(T('Upscaler'))}</dt><dd>${E(q('upscaler', 'auto'))}, ${E(q('upscaler_mode', 'default'))}</dd><dt>${E(T('Frame generation'))}</dt><dd>${E(q('frame_generation', 'off'))}</dd><dt>${E(T('Ray Reconstruction'))}</dt><dd>${E(q('ray_reconstruction', 'off'))}</dd><dt>${E(T('Path Tracing'))}</dt><dd>${E(q('path_tracing', 'off'))}</dd><dt>HDR</dt><dd>${E(q('hdr', 'off'))}</dd></dl>`, btn('go|graphics', T('Change'), 'sm quiet'))}
    ${S.status.kind === 'play' && S.status.failed ? `<div class="note bad"><b>${E(T(S.status.message))}</b><p>${E(T(S.status.hint))}</p></div>` : ''}
    ${card('', 'Game log', logBox())}</div></div>`
  },
  graphics() {
    const g = groups.find(x => x[0] === sub.graphics), find = (X.find || '').trim().toLowerCase()
    let body
    if (find) {
      const hit = s => (T(s.label || '') + ' ' + s.label + ' ' + s.about + ' ' + s.key).toLowerCase().includes(find)
      const l = D.options.filter(o => o.page === 'graphics' && hit(o)).map(o => '+' + o.key).concat(D.settings.filter(s => !twice.includes(s.key) && !s.launch && !s.free && hit(s)).map(s => s.key))
      body = card('w12', '', l.length ? rows(l.slice(0, 60).join(' ')) : `<p class="empty">${E(T('No setting fits this search.'))}</p>`)
    } else if (g[0] === 'presets') body = presetPage()
    else body = (g[0] === 'advanced' ? `<div class="note warn">${E(T('These settings come from the game itself. Tequila marks them as untested, so change one at a time.'))}</div>` : g[0] === 'hdr' && S.hardware.hdr !== 1 ? `<div class="note warn">${E(T('HDR is off in Windows, or your screen has none. Turn it on in Windows under Settings, Display.'))}</div>` : g[0] === 'framegen' ? `<div class="note">${E(T('Generated frames look smoother, but they do not make the game react faster.'))}</div>` : '') + card('w12', '', rows(g[0] === 'advanced' ? advancedKeys() : g[2]))
    return head('Graphics', 'Changes are saved at once. Most of them also work while you play.', `<input type="search" placeholder="${E(T('Search all settings'))}" data-find="find" value="${E(X.find || '')}" aria-label="${E(T('Search all settings'))}">`) + tabs('graphics', groups) + body
  },
  engine() {
    if (sub.engine === 'bench') return head('Engine', 'Tequila by recompdev makes the game run on your PC. Paradise installs, checks and starts it.') + engineTabs() + benchPage()
    const e = S.engine, a = S.status.active ? 'disabled' : '', nv = S.hardware.vendor === 'nvidia'
    const ver = {yes: ['ok', 'All files are the official ones'], changed: ['bad', `${S.changed?.length || 0} ${T('files are not the official ones')}`], unknown: ['warn', 'Paradise has no file list for this version']}[S.verified] || ['', 'Not checked yet']
    const st = {ok: ['ok', 'Installed'], missing: ['warn', 'Missing'], other: ['warn', 'Another version']}
    return head('Engine', 'Tequila by recompdev makes the game run on your PC. Paradise installs, checks and starts it.') + engineTabs() + `<div class="grid"><div class="w7 stack">
    ${card('', 'Tequila', `<dl class="facts"><dt>${E(T('Version'))}</dt><dd>${E(e.version || '–')}</dd><dt>${E(T('Release date'))}</dt><dd>${E(e.date || '–')}</dd><dt>${E(T('Build ID'))}</dt><dd class="mono">${E(e.build || '–')}</dd><dt>SHA-256</dt><dd><span class="tag ${ver[0]}">${E(T(ver[1]))}</span></dd><dt>${E(T('Folder'))}</dt><dd class="mono">${E(S.config.tequila || '–')}</dd></dl>
      ${S.changed?.length ? `<p class="mono dim" style="margin-top:10px">${E(S.changed.slice(0, 6).join('\n'))}</p>` : ''}
      <div class="row" style="margin-top:14px">${btn('test', T('Verify files'), '', a || !e.ok || !S.game.ok ? 'disabled' : '')}${btn('engine-repair', T('Repair'), '', a || !e.ok ? 'disabled' : '')}${btn('open|engine', T('Open folder'), '', e.ok ? '' : 'disabled')}</div>`)}
    ${card('', 'Updates', `${S.bundle ? bundleNote() : S.update ? `<div class="note row between"><span>Tequila ${E(S.update.version)} · ${E(S.update.date)} · ${size(S.update.size)}</span>${btn('engine-install', T('Install'), 'main sm', a)}</div><p class="mono dim small" style="margin:8px 0">SHA-256 ${E(S.update.sha)}</p>` : `<p class="muted">${E(S.netError ? S.netError : S.checked ? T('You have the newest finished version.') : T('Not checked yet'))}</p>`}
      <div class="row" style="margin-top:12px">${btn('versions', T('Versions'), '')}${btn('check', T('Check now'), '', a)}${btn('engine-zip', T('Install from tequila-win64.zip'), '', a)}${btn('engine-install|new', T('Install into a new folder'), '', a)}</div>
      ${S.rollbacks?.length ? `<div class="list" style="margin-top:14px">${S.rollbacks.map(r => `<div class="item"><div class="t"><b>Tequila ${E(r.version || r.build)}</b><p>${E(T('Replaced'))} ${E(r.when)}</p></div>${btn('rollback|' + r.build, T('Go back'), 'sm', a)}</div>`).join('')}</div>` : ''}
      <p class="dim small" style="margin-top:12px">${E(T('A download is checked against its SHA-256 before it is opened. The old version is kept, and your mods, saves and shaders stay.'))}</p>`)}
    ${card('', 'Runtime files', `<div class="list">${S.runtimes.map(r => { const want = S.wanted.includes(r.id), [c, t] = st[r.state]; return `<div class="item"><i class="dot ${r.state === 'missing' && !want ? '' : c}"></i><div class="t"><b>${E(r.title)}</b><p>${E(T(r.for))}${want ? '' : ' · ' + E(T('not needed for your card'))}</p></div><span class="tag ${r.state === 'missing' && !want ? '' : c}">${E(T(t))}</span>${r.state !== 'ok' ? btn('runtimes|' + r.id, T('Install'), 'sm', a || !e.ok ? 'disabled' : '') : ''}</div>` }).join('')}</div><div class="row" style="margin-top:14px">${btn('runtimes', T('Install missing files'), 'main', a || !e.ok ? 'disabled' : '')}<span class="dim small grow">${E(T('From NVIDIA, AMD, Intel, Microsoft and SDL. Every file is checked.'))}</span></div>`)}
    ${card('', 'Memory and scheduling', D.options.filter(o => o.page === 'engine' && ['Memory', 'Scheduling'].includes(o.group)).map(o => row('opt', o.key)).join('') + rows('async_compute_enabled transfer_queues_enabled record_side'))}</div>
    <div class="w5 stack">${card('', 'Mode', modeCards() + (optv('engine') === 'native' && !S.native.made ? `<div class="note" style="margin-top:12px">${E(T('The first Native start builds render.pack from your game, once. This can take several minutes, up to half an hour on some PCs. Paradise shows how far it is.'))}</div>` : ''))}
    ${card('', 'Shaders', `<dl class="facts"><dt>render.pack</dt><dd>${E(S.native.made ? S.native.when : T('not built yet'))}</dd><dt>${E(T('Files of Native'))}</dt><dd>${size(S.native.size || 0)}</dd><dt>${E(T('Classic cache'))}</dt><dd>${size(S.cache || 0)}</dd></dl><div class="row" style="margin:14px 0 4px">${btn('prepare', T('Prepare shaders now'), '', a || !e.ok || !S.game.ok ? 'disabled' : '')}${nv ? btn('nvidia', T('Set NVIDIA profile'), '', a || !e.ok ? 'disabled' : '') : ''}</div>${rows('+prepare_mode +quad_prewarm preload_workers')}
      <div class="row" style="margin-top:12px">${btn('clean|native', T('Delete Native files'), 'sm quiet', a || !S.native.size ? 'disabled' : '')}${btn('clean|classic', T('Delete Classic cache'), 'sm quiet', a || !S.cache ? 'disabled' : '')}</div>`)}
    ${card('', 'What your PC can do', `<div class="list">${S.features.map(f => `<div class="item" style="padding:7px 0"><i class="dot ${{1: 'ok', 0: 'bad', 2: 'warn'}[f.ok] || ''}"></i><div class="t"><b>${E(T(f.name))}</b></div><span class="dim small right">${E(T(f.why))}</span></div>`).join('')}</div>`)}
    ${card('', 'Diagnostics', `<dl class="facts"><dt>Windows</dt><dd>${E(S.hardware.windows)}</dd><dt>${E(T('Processor'))}</dt><dd>${E(S.hardware.cpu)}</dd><dt>${E(T('Memory'))}</dt><dd>${S.hardware.ram} GB</dd><dt>${E(T('Graphics card'))}</dt><dd>${E(S.hardware.gpu)}, ${S.hardware.vram} GB</dd><dt>${E(T('Driver'))}</dt><dd>${E(S.hardware.driver)}</dd></dl><div style="margin-top:12px">${logBox()}</div><div class="row" style="margin-top:12px">${btn('report', T('Save crash report'))}${btn('open|logs', T('Open logs'), 'quiet')}${btn('open|reports', T('Open reports'), 'quiet')}</div>`)}</div></div>`
  },
  mods() {
    const m = X.mods, a = S.status.active || m?.blocked ? 'disabled' : ''
    if (!m) return head('Mod Manager', 'Mods in the folders of Tequila.') + `<p class="muted">${E(T('Loading…'))}</p>`
    let body
    if (sub.mods === 'mine') {
      body = (m.news.length ? `<div class="note warn"><b>${E(T('The last game log names trouble with mods'))}</b><div class="mono">${m.news.map(E).join('<br>')}</div></div>` : '') +
        card('w12', '', m.mods.length ? `<div class="list">${m.mods.map(x => `<div class="item"><div class="t"><b>${E(x.name)}</b>${x.tag ? `<span class="tag">${E(x.tag)}</span>` : ''}<span class="tag">${E(x.where)}</span>${x.changed?.length ? `<span class="tag warn" title="${E(x.changed.join('\n'))}">${E(T('Changed on disk'))}</span>` : ''}${x.shares ? `<span class="tag">${E(T('Shared with another mod'))}</span>` : ''}<p>${size(x.size)} · ${E(x.date)}${x.known ? '' : ' · ' + E(T('added by hand'))}</p>${(x.problems || []).map(p => `<p style="color:var(--warn)">${E(T(p))}</p>`).join('')}</div>${x.changed?.length ? btn('mod-accept|' + x.id, T('Accept changes'), 'sm', a) : ''}${btn('mod-remove|' + x.id, T('Remove'), 'sm quiet', a)}${sw(`mod|${x.id}|${x.on ? '' : '1'}`, x.on, a, x.name)}</div>`).join('')}</div>` : `<p class="empty">${E(T('No mods yet. Add a file, or look under Browse.'))}</p>`) +
        `<p class="dim small">${E(T('A mod is a program with full access to your PC. Use only mods you trust.'))}</p>`
    } else if (sub.mods === 'browse') {
      const q = (X.modfind || '').toLowerCase(), l = (X.web || []).filter(x => (x.name + x.kind + x.summary + x.repo).toLowerCase().includes(q))
      body = `<div class="row"><input type="search" class="grow" style="max-width:none" data-find="modfind" placeholder="${E(T('Search mods'))}" value="${E(X.modfind || '')}" aria-label="${E(T('Search mods'))}">${btn('open|mods-site', 'gta6-mods.fr', 'quiet')}${btn('open|sixm-site', 'SixM', 'quiet')}</div>` + (X.webError ? `<div class="note bad">${E(X.webError)}</div>` : '') +
        card('w12', '', X.web ? (l.length ? `<div class="list">${l.slice(0, 60).map(x => `<div class="item"><div class="t"><b>${E(x.name)}</b><span class="tag">${E(x.kind)}</span>${x.total ? `<span class="tag ok">${x.yes}/${x.total} ${E(T('say it works with Tequila'))}</span>` : ''}<p>${E(x.summary)}</p></div>${btn('mod-page|' + x.id, T('Page'), 'sm quiet')}${btn('mod-get|' + x.id, T('Install'), 'sm', a || (x.host !== 'github.com' ? 'disabled title="' + E(T('Only from its page')) + '"' : ''))}</div>`).join('')}</div>` : `<p class="empty">${E(T('No mod fits this search.'))}</p>`) : `<p class="empty">${E(T(X.webError ? 'The list could not be loaded.' : 'Loading…'))}</p>`)
    } else body = card('w12', 'Mod backups', (m.backups.length ? `<div class="list">${m.backups.map(b => `<div class="item"><div class="t"><b>${E(b.when)}</b><p>${size(b.size)}</p></div>${btn('mod-restore|' + b.name, T('Restore'), 'sm', a)}</div>`).join('')}</div>` : `<p class="empty">${E(T('No backups yet.'))}</p>`) + `<div class="row" style="margin-top:14px">${btn('mod-backup', T('Back up now'), 'main', a || (m.mods.length ? '' : 'disabled'))}${btn('open|removed', T('Open removed mods'), 'quiet')}</div>`)
    return head('Mod Manager', 'Mods in the folders of Tequila. Changes count from the next start.', `<div class="row">${m.undo ? btn('mod-undo', T('Undo'), '', a + ` title="${E(m.undo)}"`) : ''}${btn('mod-updates', T('Update mods'), '', a)}${btn('open|mods', T('Open folder'))}${btn('mod-file', T('Add file'), 'main', a)}</div>`) + (m.blocked ? `<div class="note warn">${E(T(m.blocked))}</div>` : '') +
      `<div class="row between">${tabs('mods', [['mine', 'Installed'], ['browse', 'Browse'], ['backup', 'Backup']])}<label class="row small muted">${E(T('Load mods'))} ${sw(`set|opt|mods|${optv('mods') === 'on' ? 'off' : 'on'}`, optv('mods') === 'on', '', 'mods')}</label></div>` + body
  },
  settings() {
    const c = S.config, k = sub.settings, a = S.status.active ? 'disabled' : ''
    const pg = {
      general: () => card('w12', '', cfgRow('boost', 'Game goes first', 'Windows gives the game more processor time than other programs. While shaders are made, the PC can then feel stuck.') + cfgRow('minimise', 'Minimise while playing', 'Paradise then uses almost no processor or graphics card.') + cfgRow('backup', 'Back up saves', 'Copies your saves before every start. The newest ten are kept.')) + saveCard(),
      appearance: () => card('w12', '', `<div class="set"><div><b>${E(T('Color'))}</b><div class="about">${E(T('The color of buttons and highlights.'))}</div></div><div class="seg">${['purple', 'blue', 'cyan'].map(x => `<button class="${c.look.accent === x ? 'on' : ''}" data-do="cfg|accent|${x}">${E(T({purple: 'Purple', blue: 'Electric blue', cyan: 'Cyan'}[x]))}</button>`).join('')}</div></div>` + cfgRow('glass', 'Glass', 'Blurred, see-through panels. Off is lighter for a weak graphics card.', c.look.glass) + cfgRow('motion', 'Animations', 'Small movements when pages open and bars fill.', c.look.motion) + cfgRow('dense', 'Compact', 'Smaller text and less space.', c.look.dense)),
      folders: () => card('w12', 'Game directory and Tequila directory', connection()) + card('w12', 'Folders', `<div class="list">${[['engine', 'Tequila', c.tequila], ['game', 'Game', c.game], ['saves', 'Saves', S.folders.saves], ['cache', 'Shader cache', S.folders.cache], ['paradise', 'Paradise', S.folders.paradise]].map(([w, n, p]) => `<div class="item"><div class="t"><b>${E(T(n))}</b><p class="mono clip">${E(p || '–')}</p></div>${btn('open|' + w, T('Open'), 'sm', p ? '' : 'disabled')}</div>`).join('')}</div>`) + `<div class="row">${btn('forget|engine', T('Disconnect Tequila'), 'quiet', a || !c.tequila ? 'disabled' : '')}${btn('forget|game', T('Disconnect the game'), 'quiet', a || !c.game ? 'disabled' : '')}</div>`,
      input: () => card('w12', '', D.options.filter(o => o.group === 'Input').map(o => row('opt', o.key)).join('') + `<div class="set"><div><b>${E(T('Keys'))}</b><div class="about">${E(T('Opens the file with your keys. In the game, press F10 and choose Controls.'))}</div></div>${btn('open|keys', T('Open'))}</div>`) + card('w12', 'Tequila Hotkeys', `<p class="muted">${E(T('Remove a key to turn its hotkey off. A game control on the same key has it first.'))}</p>` + (X.keys || []).map(h => `<div class="set"><div><b>${E(T(h.label))}</b><div class="about">${E(T(h.about))}</div>${h.taken ? `<div class="why">${E(h.key)} = ${E(h.taken)}</div>` : ''}</div><div class="ctl">${h.key !== h.usual ? `<button class="undo on" data-do="hotkey|${h.id}|${h.usual}" title="${E(T('Back to default'))}" aria-label="${E(T('Back to default'))}">${I.back}</button>` : ''}<kbd>${E(h.key || T('Off'))}</kbd>${btn('hotkey-pick|' + h.id, T('Change'), 'sm')}${h.key ? btn(`hotkey|${h.id}|`, T('Off'), 'sm quiet') : ''}</div></div>`).join('')) + card('w12', 'Steam Input', `<p class="muted">${E(T('For a DualSense with adaptive triggers, turn Steam Input off for this game in Steam. For any other controller through Steam, leave it on.'))}</p>`),
      ingame: () => card('w12', '', D.options.filter(o => o.group === 'In the game').map(o => row('opt', o.key)).join('') + rows(inSettings)) + card('w12', 'Sound', rows(audio)),
      updates: () => card('w12', 'Paradise', `<dl class="facts"><dt>${E(T('Version'))}</dt><dd>${E(S.version)}</dd><dt>${E(T('Last check'))}</dt><dd>${E(S.checked || T('Not checked yet'))}</dd></dl>${S.netError ? `<div class="note warn" style="margin-top:10px">${E(T(S.netError))}</div>` : ''}<div class="row" style="margin-top:14px">${btn('app-update', T(S.appUpdate ? 'Update' : 'Check now') + (S.appUpdate ? ' ' + E(S.appUpdate.version) : ''), 'main', a)}${btn('app-file', T('Choose file'), '', a)}</div>`) +
        card('w12', '', cfgRow('updates', 'Look for updates', 'Asks GitHub at the start whether there is a new Paradise or Tequila. Nothing is installed without you.') + cfgRow('tests', 'Show test versions of Tequila', 'Test versions can have faults.') + cfgRow('dev', 'Development updates', 'Also offers the test builds from Ememas07/tequila, where the makers of Tequila try new things. They can break the game. Finished versions still come from recompdev.')) +
        card('w12', 'Previous versions', (X.apps || []).length ? `<div class="list">${X.apps.slice(0, 12).map(r => `<div class="item"><div class="t"><b>Paradise ${E(r.version)}</b><p>${E(r.date || '')} ${r.here ? E(T('on this PC')) : ''}</p></div>${btn('app-old|' + r.version, T('Go back'), 'sm', a)}</div>`).join('')}</div>` : `<p class="empty">${E(T('None yet.'))}</p>`),
      notifications: () => card('w12', '', cfgRow('notify', 'Messages', 'Short messages when something is done. Errors are always shown.')),
      language: () => card('w12', '', `<div class="set"><div><b>${E(T('Language'))}</b><div class="about">${E(T('Also used for Tequila\'s menu in the game. Texts without a translation stay English.'))}</div></div><select data-cfg="language" aria-label="${E(T('Language'))}">${D.languages.map(([i, n]) => `<option value="${i}" ${c.language === i || !c.language && i === 'en' ? 'selected' : ''}>${E(n)}</option>`).join('')}</select></div>`),
      backup: () => card('w12', 'Export settings', `<p class="muted">${E(T('Graphics, start options, presets and keys in one file. What belongs to this PC, such as its screen, stays out. Your settings of now are backed up before an import.'))}</p><div class="row" style="margin-top:12px">${btn('settings-export', T('Export'), 'main')}${btn('settings-import', T('Import'), '', a)}</div>`) +
        card('w12', 'Backups', `<p class="muted">${E(T('Paradise makes a backup before every update of Tequila and every import.'))}</p><div class="list" style="margin-top:10px">${(X.packs || []).map(b => `<div class="item"><div class="t"><b>${E(b.when)}</b>${b.tequila ? `<span class="tag">Tequila ${E(b.tequila)}</span>` : ''}<p>${E(T(b.why))}</p></div>${btn('settings-restore|' + b.name, T('Restore'), 'sm', a)}</div>`).join('') || `<p class="empty">${E(T('None yet.'))}</p>`}</div><div class="row" style="margin-top:12px">${btn('settings-backup', T('Back up now'), '', a)}</div>`),
      advanced: () => card('w12', 'Earlier settings', `<p class="muted">${E(T('Paradise copies your graphics settings before every change.'))}</p><div class="list" style="margin-top:10px">${(X.inis || []).slice(0, 8).map(b => `<div class="item"><div class="t"><b>${E(b.when)}</b></div>${btn('undo|' + b.name, T('Restore'), 'sm', a)}</div>`).join('') || `<p class="empty">${E(T('None yet.'))}</p>`}</div>`) +
        card('w12', 'SixM script tester', `<p class="muted">${E(T('Shows the web pages of your SixM scripts on this PC only.'))} ${S.dev ? E(T('It is running.')) : ''}</p><div class="row" style="margin-top:12px">${btn('dev|' + (S.dev ? 'stop' : 'start'), T(S.dev ? 'Stop' : 'Start'))}${S.dev ? btn('open|dev', T('Open')) : ''}${btn('dev|new', T('New script'), 'quiet')}${btn('dev|check', T('Test scripts'), 'quiet')}${btn('open|scripts', T('Open folder'), 'quiet')}</div>`) +
        card('w12', 'About', `<p class="muted">${E(T('Paradise is free software under the GPL. Tequila is a project of its own by recompdev, also under the GPL. Neither belongs to Rockstar Games, and no game files are included.'))}</p><div class="row" style="margin-top:10px">${btn('open|paradise-page', 'Paradise', 'quiet')}${btn('open|tequila-page', 'Tequila by recompdev', 'quiet')}</div>`),
    }
    return head('Settings', 'How Paradise looks and works.') + tabs('settings', [['general', 'General'], ['appearance', 'Appearance'], ['folders', 'Folders'], ['input', 'Controls'], ['ingame', 'In the game'], ['updates', 'Updates'], ['notifications', 'Notifications'], ['language', 'Language'], ['backup', 'Backups'], ['advanced', 'Advanced']]) + pg[k]()
  },
  notes() {
    const n = X.notes
    if (!n) return head('Patch Notes', 'What changed in Paradise and Tequila.') + `<p class="muted">${E(T('Loading…'))}</p>`
    if (sub.notes === 'history') return head('Patch Notes', 'What changed in Paradise and Tequila.') + noteTabs() + card('w12', '', n.history?.length ? `<div class="list">${n.history.map(h => `<div class="item"><div class="t"><b>${E(h.what)}</b><p>${E(h.when)}</p></div></div>`).join('')}</div>` : `<p class="empty">${E(T('None yet.'))}</p>`)
    const l = n[sub.notes] || [], v = l.find(x => x.version === X['v' + sub.notes]) || l.find(x => x.now) || l[0], name = sub.notes === 'tequila' ? 'Tequila' : 'Paradise'
    return head('Patch Notes', 'What changed in Paradise and Tequila.') + noteTabs() + (l.length ? `<div class="grid"><div class="card w4" style="padding:10px;max-height:62vh;overflow:auto">${l.map(x => `<button class="ver ${x === v ? 'on' : ''}" data-do="ver|${sub.notes}|${E(x.version)}">${E(x.version)}${x.now ? `<span class="tag new">${E(T('installed'))}</span>` : ''}${x.test ? `<span class="tag">${E(T('test'))}</span>` : ''}<span class="dim small" style="float:right">${E(x.date)}</span></button>`).join('')}</div><article class="card w8 md" data-k="${E(v.version)}"><b style="font-size:17px">${name} ${E(v.version)}</b>${md(v.text)}</article></div>` : card('w12', '', `<p class="empty">${E(T(S.netError || 'No patch notes yet.'))}</p>`))
  },
}
const noteTabs = () => tabs('notes', [['tequila', 'Tequila'], ['paradise', 'Paradise'], ['history', 'History']])
const logBox = () => `<div class="log mono">${E(X.log?.text || T('The log of the game is shown here while it runs.'))}</div>`
const cfgRow = (k, n, t, v = S.config[k]) => `<div class="set"><div><b>${E(T(n))}</b><div class="about">${E(T(t))}</div></div><div class="ctl">${sw(`cfg|${k}|${v ? '' : '1'}`, v, '', n)}</div></div>`
function saveCard() {
  const s = X.saves, a = S.status.active ? 'disabled' : ''
  if (!s) return ''
  return `<div class="grid">${card('w6', 'Saves', `<p class="muted">${E(s.now || T('No saves found yet.'))}</p><div class="list" style="margin-top:10px">${s.backups.slice(0, 6).map(b => `<div class="item"><div class="t"><b>${E(b.when)}</b><p>${size(b.size)}</p></div>${btn('save-restore|' + b.name, T('Restore'), 'sm', a)}</div>`).join('')}</div><div class="row" style="margin-top:14px">${btn('save-backup', T('Back up now'), '', a)}${btn('open|savebackups', T('Open folder'), 'quiet')}</div>`)}
  ${card('w6', 'Bring in saves', `<p class="muted">${E(T('Your own saves are always backed up first.'))}</p><div class="row" style="margin:12px 0">${btn('save-find', T('Find saves of other launchers'), '', a)}${btn('save-import', T('Choose folder'), '', a)}</div>${X.found ? (X.found.length ? `<div class="list">${X.found.map((f, i) => `<div class="item"><div class="t"><b>${E(f.name)}</b><p>${E(f.text)}</p></div>${btn('save-take|' + i, T('Use'), 'sm', a)}</div>`).join('')}</div>` : `<p class="dim">${E(T('No other saves were found.'))}</p>`) : ''}
  <div class="set"><div><b>${E(T('Story saves'))}</b><div class="about">${E(T('Start the story at another point.'))}</div></div><div class="ctl"><select data-x="story" aria-label="${E(T('Story saves'))}">${s.stories.map(t => `<option ${X.story === t ? 'selected' : ''}>${E(t)}</option>`).join('')}</select>${btn('story', T('Use'), 'sm', a)}</div></div>`)}</div>`
}
function presetPage() {
  const lv = {verylow: 8, low: 20, medium: 34, high: 50, veryhigh: 62, ultra: 76, extreme: 88, cinematic: 92, raytracing: 80, pathtracing: 100}, a = running() ? 'disabled' : ''
  const box = p => `<button class="preset ${S.active === p.id ? 'on' : ''}" data-do="preset|${p.id}" aria-pressed="${S.active === p.id}"><b>${E(T(p.name))}${S.active === p.id ? `<span class="tag new">${E(T('active'))}</span>` : ''}</b>${p.own ? '' : `<span class="bar"><i style="width:${lv[p.id]}%"></i></span>`}<p>${E(T(p.about))}</p></button>`
  const own = S.presets.filter(p => p.own), sel = X.pa || 'now', selb = X.pb || S.active || 'high', opts = v => `<option value="now" ${v === 'now' ? 'selected' : ''}>${E(T('Your settings now'))}</option>` + S.presets.map(p => `<option value="${p.id}" ${v === p.id ? 'selected' : ''}>${E(T(p.name))}</option>`).join('')
  return card('w12', '', `<div class="presets">${S.presets.filter(p => !p.own).map(box).join('')}<button class="preset ${!S.active ? 'on' : ''}" data-do="preset-save"><b>${E(T('Custom'))}${!S.active ? `<span class="tag new">${E(T('active'))}</span>` : ''}</b><p>${E(T('Your own mix. Press here to save it under a name.'))}</p></button></div><p class="dim small" style="margin-top:12px">${E(T('The bar shows how much work a preset is, not how many FPS you get. Your screen, frame generation and camera choices stay.'))}</p>`) +
    (own.length ? card('w12', 'Your presets', `<div class="list">${own.map(p => `<div class="item"><div class="t"><b>${E(p.name)}</b>${S.active === p.id ? `<span class="tag new">${E(T('active'))}</span>` : ''}<p>${E(p.about)}</p></div>${btn('preset-delete|' + p.id, T('Delete'), 'sm quiet')}${btn('preset-export|' + p.id, T('Export'), 'sm')}${btn('preset|' + p.id, T('Apply'), 'sm main')}</div>`).join('')}</div>`) : '') +
    `<div class="row">${btn('preset-save', T('Save as preset'))}${btn('preset-import', T('Import'))}${btn('preset-export|now', T('Export'))}${btn('undo|', T('Restore previous'), '', a || !S.undo ? 'disabled' : '')}${btn('preset-reset', T('Reset all'), 'red', a)}</div>` +
    card('w12', 'Compare', `<div class="row"><select data-x="pa" aria-label="A">${opts(sel)}</select><span class="dim">↔</span><select data-x="pb" aria-label="B">${opts(selb)}</select>${btn('compare', T('Compare'))}</div>${X.diff ? (X.diff.rows.length ? `<table class="tabl" style="margin-top:12px"><tr><th>${E(T('Setting'))}</th><th>${E(T(X.diff.a))}</th><th>${E(T(X.diff.b))}</th></tr>${X.diff.rows.map(r => `<tr><td>${E(T(r.Label))}</td><td>${E(nice(r.A))}</td><td>${E(nice(r.B))}</td></tr>`).join('')}</table>` : `<p class="empty">${E(T('They are the same.'))}</p>`) : ''}`)
}

// ---- what is read when a page opens ----
const quiet = async (n, k, b) => { try { X[k] = await api(n, b) } catch {} paint() }
const loadNotes = () => quiet('notes', 'notes'), loadMods = async () => { await quiet('mods', 'mods'); if (X.mods?.plan && !X.modal) { X.modal = () => planBox(X.mods.plan); paint() } }
const onOpen = {
  home: loadNotes, mods() { loadMods(); if (sub.mods === 'browse' && !X.web) loadWeb() },
  notes() { loadNotes(); if (S.config.seen !== S.version) act('config', {seen: S.version}) },
  settings() { quiet('saves', 'saves'); quiet('app-list', 'apps'); quiet('ini-backups', 'inis'); quiet('settings-packs', 'packs'); quiet('hotkeys', 'keys') }, engine() { quiet('log', 'log'); quiet('bench', 'bench') }, play() { quiet('log', 'log') },
}
async function loadWeb() { X.webError = ''; try { X.web = await api('mod-list') } catch (e) { X.webError = e.message } paint() }
const NB = 'Native needs Resizable BAR, and it does not work on this PC. Turn on Above 4G Decoding and Resizable BAR in the BIOS and turn CSM off. Some older mainboards and processors cannot do it.\nUntil then Tequila starts Classic by itself.'
const RP = 'Native builds render.pack from your own game at its first start. This happens once and can take several minutes, up to half an hour on some PCs.\nParadise shows how far it is. Please let it finish. Your Classic shaders stay as they are, so you can change back at any time.'

// ---- the buttons that need more than one step ----
const doing = {
  other: () => X.answer?.('other'),
  go: p => go(p), sub: (p, s) => go(p, s), no: () => X.answer?.(false), yes: () => X.answer?.(true), close: () => closeModal(),
  set: (kind, key, v) => set(kind, key, v), cfg: (k, v) => act('config', {[k]: ['accent'].includes(k) ? v : !!v}),
  browse: w => act('browse', {what: w}), connect: () => connectBox(),
  async mode(k) {
    if (k === optv('engine')) return
    if (k === 'native' && S.hardware.bar === 0) { if (!await ask('Native does not work on this PC yet', NB, 'Choose it anyway')) return } else if (k === 'native' && !S.native.made && !await ask('Switch to Native?', (S.native.room ? S.native.room + '\n' : '') + (S.fit === 'no' ? 'Your game version does not fit. Tequila will start Classic.\n' : '') + RP, 'Use Native')) return
    set('opt', 'engine', k)
  },
  async stop() {
    const m = S.status.making
    if (m || S.status.phase === 'making') { if (await ask('Stop building the shaders?', 'Native is not broken. It is still building, and it needs this once.\nWhat is done already is kept where Tequila can use it, but the rest has to be built at the next start.', 'Stop anyway', 'red')) act('stop', {sure: true}); return }
    if (S.status.kind !== 'play' || await ask('Stop the game?', 'What you did since the last save is lost.', 'Stop game', 'red')) act('stop', {sure: true})
  },
  making: () => act('making', {do: 'play'}),
  async play() {
    if (optv('engine') === 'native' && !S.native.made && S.fit !== 'no' && S.hardware.bar !== 0 && !await ask('The first Native start takes longer', RP, 'Start')) return
    if (optv('engine') === 'classic' && S.checks.some(c => c.fix === 'prepare')) {
      const v = await choose('Prepare the shaders first?', 'Tequila translates the shaders of the game once for your PC. It can take a long time on a slow processor, but you can stop it and go on later. What is there already is kept.\nWithout it, the game does the same work while you play, and stutters.', 'Prepare now', 'Play anyway')
      if (v === 'yes') return act('prepare')
      if (!v) return
    } else if (optv('engine') === 'classic' && S.left && optv('lazy_pipelines') !== 'on') {
      const v = await choose('Shaders are not finished', 'The game waits until the rest is built. On a slow processor that can take an hour or more. What is built is kept. Play sooner starts earlier, but can stop for some seconds in new places.', 'Build and play', 'Play sooner')
      if (!v) return
      if (v !== 'yes') return act('play', {quick: true})
    }
    act('play')
  },
  fix: w => ({runtimes: () => act('runtimes'), repair: () => act('engine-repair'), engine: () => act('browse', {what: 'engine'}), game: () => act('browse', {what: 'game'}), mods: () => go('mods'), prepare: () => act('prepare'), nvidia: () => act('nvidia')})[w]?.(),
  runtimes: id => act('runtimes', {id: typeof id === 'string' ? id : ''}),
  'engine-bundle': () => act('engine-bundle'),
  check: async () => { await act('engine-check'); loadNotes() },
  'engine-install': n => act('engine-install', {new: n === 'new'}),
  async rollback(b) { if (await ask('Go back to this version?', 'The version you have now is kept, so you can return to it.', 'Go back')) act('engine-rollback', {build: b}) },
  async clean(w) { if (await ask(w === 'native' ? 'Delete the files of Native?' : 'Delete the Classic shader cache?', w === 'native' ? 'The next Native start builds render.pack again. That can take several minutes.' : 'Only do this when shaders look wrong. The next start has to translate them all again.', 'Delete', 'red')) act('clean', {what: w}) },
  async preset(id) {
    if (id === 'pathtracing' && optv('engine') !== 'native' && !await ask('Path tracing needs Native', 'This preset also switches the engine to Native.\n' + (S.native.made ? '' : RP), 'Apply')) return
    await act('preset-apply', {id})
  },
  'preset-save'() {
    X.modal = () => `<div class="box" role="dialog" aria-modal="true"><h2>${E(T('Save as preset'))}</h2><input type="text" id="pname" maxlength="40" style="max-width:none" placeholder="${E(T('Name'))}"><div class="row" style="justify-content:end">${btn('close', T('Cancel'))}${btn('preset-name', T('Save'), 'main')}</div></div>`
    paint(); $('#pname').focus(); $('#pname').onkeydown = e => { if (e.key === 'Enter') doing['preset-name']() }
  },
  async 'preset-name'() { const n = $('#pname').value.trim(); if (!n) return $('#pname').focus(); if (S.presets.some(p => p.own && p.name.toLowerCase() === n.toLowerCase())) { if (!await ask('Replace this preset?', n, 'Replace')) return } X.modal = null; act('preset-save', {name: n}) },
  async 'preset-delete'(id) { const p = S.presets.find(x => x.id === id); if (await ask('Delete this preset?', p.name, 'Delete', 'red')) act('preset-delete', {id}) },
  'preset-export': id => act('preset-export', {id}), 'preset-import': () => act('preset-import'),
  async 'preset-reset'() { if (await ask('Reset all graphics settings?', 'Everything goes back to Tequila\'s defaults. Restore previous brings your settings back.', 'Reset', 'red')) act('preset-reset') },
  async undo(n) { await act('preset-undo', {name: n || ''}); quiet('ini-backups', 'inis') },
  async compare() { X.diff = await act('preset-compare', {a: X.pa || 'now', b: X.pb || S.active || 'high'}); paint() },
  num(k) { const o = D.opt[k]; set('opt', k, String(k === 'ds_gain' ? 0 : Math.min(o.max, Math.max(o.min, {stream_budget: 3000, card_budget: Math.max(2048, Math.round((S.hardware.vram || 8) * 1024 * .85)), kept_mips: 1024, dstorage_cache: 64}[k] || o.min)))) },
  res() { const own = !['default', ...D.set.resolution.choices].includes(optv('resolution')); X.res = !(X.res || own); if (own) set('opt', 'resolution', 'default'); paint() },
  async mod(id, on) { await act('mod-set', {id, on: !!on}, 'mod' + id); loadMods() },
  async 'mod-remove'(id) { const m = X.mods.mods.find(x => x.id === id); if (await ask('Remove this mod?', `${m.name}\nIts files are moved to mods\\removed, not deleted.`, 'Remove', 'red')) { await act('mod-remove', {id}); loadMods() } },
  async 'mod-undo'() { if (await ask('Undo the last change of your mods?', X.mods.undo, 'Undo')) { await act('mod-undo'); loadMods() } },
  async 'mod-accept'(id) { await act('mod-accept', {id}); loadMods() },
  versions: () => versionBox(), async version(v) { closeModal(); act('engine-install', {version: v}) },
  async 'version-back'(b) { closeModal(); doing.rollback(b) },
  async hotkey(id, key) { await act('hotkey', {id, key}); quiet('hotkeys', 'keys') },
  'hotkey-pick'(id) {
    const h = X.keys.find(x => x.id === id)
    X.modal = () => `<div class="box" role="dialog" aria-modal="true"><h2>${E(T(h.label))}</h2><p class="muted">${E(T('Press the new key now. Esc cancels.'))}</p><div class="row" style="justify-content:end">${btn('close', T('Cancel'))}</div></div>`
    paint()
    const take = e => {
      e.preventDefault(); e.stopPropagation()
      const c = e.code, k = /^Key[A-Z]$/.test(c) ? c[3] : /^Digit\d$/.test(c) ? c[5] : /^Numpad\d$/.test(c) ? 'Num' + c[6] : /^F([1-9]|1[0-2])$/.test(c) ? c : {Backspace: 'Backspace', Tab: 'Tab', Enter: 'Enter', ShiftLeft: 'LShift', ShiftRight: 'RShift', ControlLeft: 'LCtrl', ControlRight: 'RCtrl', CapsLock: 'CapsLock', Space: 'Space', PageUp: 'PageUp', PageDown: 'PageDown', End: 'End', Home: 'Home', Insert: 'Insert', Delete: 'Delete', ArrowLeft: 'Left', ArrowUp: 'Up', ArrowRight: 'Right', ArrowDown: 'Down'}[c]
      stop(); closeModal(); if (k && c !== 'Escape') doing.hotkey(id, k); else if (c !== 'Escape') toast(true, 'This key cannot be used.')
    }
    const stop = () => { removeEventListener('keydown', take, true); clearInterval(gone) }, gone = setInterval(() => { if (!X.modal) stop() }, 200)
    addEventListener('keydown', take, true)
  },
  'settings-export': () => act('settings-export'), async 'settings-import'() { await act('settings-import'); onOpen.settings() },
  async 'settings-backup'() { await act('settings-backup'); quiet('settings-packs', 'packs') },
  async 'settings-restore'(n) { if (await ask('Restore these settings?', 'Paradise makes a backup before every update of Tequila and every import.', 'Restore')) { await act('settings-restore', {name: n}); onOpen.settings() } },
  scene(id) { const l = X.pick || benchPick(), n = l.includes(id) ? l.filter(x => x !== id) : [...l, id]; X.pick = n; paint() },
  'bench-preset'(id) { X.pick = [...X.bench.presets.find(p => p.id === id).scenes]; paint() },
  'bench-length'(v) { X.length = v; paint() },
  async 'bench-start'() { if (await ask('Start the benchmark', 'The game flies through the scenes by itself, on a copy of your saves. Leave the window in front.', 'Start the benchmark')) act('bench-start', {scenes: benchPick(), length: X.length || '1'}) },
  async 'bench-delete'(id) { await act('bench-delete', {id}); quiet('bench', 'bench') },
  async 'mod-file'() { await act('mod-file'); await loadMods() },
  'mod-get': id => act('mod-get', {id}), 'mod-page': id => act('open', {what: 'mod-page', id}),
  async 'mod-restore'(n) { if (await ask('Restore these mods?', 'The mods you have now are moved to mods\\removed.', 'Restore')) act('mod-restore', {name: n}) },
  async 'plan-yes'() { X.mods.plan = null; X.modal = null; await act('mod-yes'); loadMods() },
  async 'plan-no'() { X.mods.plan = null; X.modal = null; await act('mod-no'); loadMods() },
  async 'save-restore'(n) { if (await ask('Restore this backup?', 'Your saves of now are kept too.', 'Restore')) { await act('save-restore', {name: n}); quiet('saves', 'saves') } },
  async 'save-backup'() { await act('save-backup'); quiet('saves', 'saves') },
  async 'save-find'() { X.found = await act('save-find'); paint() },
  async 'save-take'(i) { const f = X.found[i]; if (await ask('Use these saves?', `${f.name}\n${f.text}\nYour own saves are backed up first.`, 'Use')) { await act('save-import', {dir: f.dir}); quiet('saves', 'saves') } },
  async 'save-import'() { await act('save-import'); quiet('saves', 'saves') },
  async story() { const t = X.story || X.saves.stories[0]; if (await ask('Use this story save?', `${t}\nYour own saves are backed up first.`, 'Use')) act('save-story', {title: t}) },
  async 'app-old'(v) { if (await ask('Go back to this version?', `Paradise ${v}\nVersions before 2.0.0 do not work with Tequila.`, 'Go back')) act('app-update', {version: v}) },
  open: w => act('open', {what: w}), forget: w => act('disconnect', {what: w}), dev: w => act('dev', {do: w}), ver(p, v) { X['v' + p] = v; paint() },
}
function connectBox() {
  X.modal = () => `<div class="box"><h2>${E(T('Connect Tequila'))}</h2><p class="muted">${E(T('Paradise downloads the official Tequila with all files your card needs, checks everything, and puts it beside Paradise. Or choose the folder you have already.'))}</p><div class="row" style="justify-content:end">${btn('close', T('Cancel'), 'quiet')}${btn('connect-browse', T('I have it'))}${btn('connect-get', T('Set up for me'), 'main')}</div></div>`
  paint()
}
doing['connect-browse'] = () => { closeModal(); act('browse', {what: 'engine'}) }
doing['connect-get'] = () => { closeModal(); act('engine-install', {new: true, setup: true}) }
// planBox shows what a mod brings before anything is written.
function planBox(p) {
  return `<div class="box" role="dialog" aria-modal="true"><h2>${E(T('Install'))} ${E(p.name)}${p.tag ? ' ' + E(p.tag) : ''}?</h2><div class="mono" style="max-height:180px;overflow:auto">${p.list.slice(0, 80).map(E).join('<br>')}${p.list.length > 80 ? `<br>+ ${p.list.length - 80}` : ''}</div>
  ${p.loader?.length ? `<div class="note warn">${E(T('Windows loads these beside tequila.exe on their own:'))} ${E(p.loader.join(', '))}</div>` : ''}${p.replaces?.length ? `<div class="note">${E(T('Replaced files are kept in mods\\removed:'))} ${E(p.replaces.join(', '))}</div>` : ''}${(p.notes || []).map(n => `<div class="note">${E(T(n))}</div>`).join('')}${p.left?.length ? `<p class="dim small">${E(T('Not installed:'))} ${E(p.left.slice(0, 12).join(', '))}</p>` : ''}
  <p class="muted small">${E(T('A mod is a program with full access to your PC. Use only mods you trust.'))}</p><div class="row" style="justify-content:end">${btn('plan-no', T('Cancel'))}${btn('plan-yes', T('Install'), 'main')}</div></div>`
}

const bundleNote = () => S.bundle ? `<div class="note row between"><span>Tequila ${E(S.bundle)} ${E(T('is available.'))}</span>${btn('engine-bundle', T('Update'), 'sm main', S.status.active ? 'disabled' : '')}</div>` : ''

// ---- the version menu ----
async function versionBox() {
  X.vers = await api('engine-list').catch(() => []); const a = S.status.active ? 'disabled' : ''
  X.modal = () => `<div class="box" role="dialog" aria-modal="true" style="max-width:640px"><h2>${E(T('Versions'))}</h2><div class="list" style="max-height:52vh;overflow:auto">${X.vers.map(v => `<div class="item"><div class="t"><b>Tequila ${E(v.version)}</b>${v.here ? `<span class="tag new">${E(T('installed'))}</span>` : ''}${v.dev || v.test ? `<span class="tag warn">${E(T('Experimental'))}</span>` : ''}<p>${E([v.date, v.size ? size(v.size) : '', v.build].filter(Boolean).join(' · '))}</p></div>${v.here ? '' : v.local ? btn('version-back|' + v.local, T('Go back'), 'sm', a) : v.sha ? btn('version|' + v.version, T('Install'), 'sm', a) : ''}</div>`).join('') || `<p class="empty">${E(T('None yet.'))}</p>`}</div><p class="dim small">${E(T('A download is checked against its SHA-256 before it is opened. The old version is kept, and your mods, saves and shaders stay.'))}</p><div class="row" style="justify-content:end">${btn('close', T('Close'))}</div></div>`
  paint()
}

// ---- the benchmark ----
const engineTabs = () => tabs('engine', [['main', 'Tequila'], ['bench', 'Benchmark']])
const benchPick = () => X.pick || ['day-baseline']
function benchPage() {
  const b = X.bench
  if (!b) return `<p class="muted">${E(T('Loading…'))}</p>`
  const pick = benchPick(), len = X.length || '1', secs = b.scenes.filter(s => pick.includes(s.id)).reduce((n, s) => n + s.seconds + s.measured * (len - 1), 0), a = S.status.active || b.why || !pick.length ? 'disabled' : ''
  const st = {completed: ['ok', 'Passed'], failed: ['bad', 'Failed'], incomplete: ['warn', 'Incomplete'], missing: ['warn', 'Incomplete']}
  const num = (n, u = '') => n > 0 ? n.toFixed(1) + u : '–'
  return (b.why ? `<div class="note warn">${E(T(b.why))}</div>` : '') + `<div class="grid"><div class="w7 stack">` + card('', 'Benchmark V2', `<p class="muted"><span class="tag warn" style="margin:0 7px 0 0">${E(T('Experimental'))}</span>${E(T('The game flies through the scenes by itself, on a copy of your saves. Leave the window in front.'))}</p>
    <div class="row" style="margin:12px 0">${b.presets.map(p => btn('bench-preset|' + p.id, E(T(p.name)), 'sm' + (p.scenes.length === pick.length && p.scenes.every(x => pick.includes(x)) ? ' main' : ''))).join('')}</div>
    <div class="list">${b.scenes.map(s => `<div class="item"><div class="t"><b>${E(T(s.name))}</b><span class="tag">${E(T(s.kind))}</span><p>${E(T(s.about))}</p></div>${sw('scene|' + s.id, pick.includes(s.id), '', s.name)}</div>`).join('')}</div>
    <div class="set" style="margin-top:8px"><div><b>${E(T('Length'))}</b></div><div class="seg">${b.lengths.map(l => `<button class="${l === len ? 'on' : ''}" data-do="bench-length|${l}">${l}x</button>`).join('')}</div></div>
    <div class="row" style="margin-top:12px">${btn('bench-start', E(T('Start the benchmark')), 'main', a)}<span class="dim small grow">≈ ${Math.max(1, Math.round(secs / 60))} min</span></div>`) + `</div><div class="w5 stack">` +
    card('', 'Results', b.runs.length ? b.runs.map(r => `<details class="run"><summary><b>${E(r.when)}</b> <span class="tag ${st[r.state]?.[0] || 'warn'}">${E(T((st[r.state] || st.missing)[1]))}</span><span class="big-fps">${r.fps > 0 ? r.fps.toFixed(1) + ' FPS' : ''}</span></summary>
      <dl class="facts"><dt>${E(T('Average'))}</dt><dd>${num(r.fps, ' FPS')} · ${num(r.avg, ' ms')}</dd><dt>${E(T('Lowest'))}</dt><dd>${num(r.low, ' FPS')} · ${num(r.worst, ' ms')}</dd><dt>${E(T('Highest'))}</dt><dd>${num(r.high, ' FPS')}</dd></dl>
      ${r.rows.length ? `<table class="tabl"><tr><th>${E(T('Scene'))}</th><th>FPS</th><th>1%</th><th>${E(T('Lowest'))}</th><th>ms</th></tr>${r.rows.map(m => `<tr><td>${E(m.name)}${m.away ? ` <span class="tag warn">${E(T('Unfocused'))}</span>` : ''}</td><td>${num(m.fps)}</td><td>${num(m.one)}</td><td>${num(m.low)}</td><td>${num(m.avg)}</td></tr>`).join('')}</table>` : ''}
      ${r.error ? `<p style="color:var(--warn)">${E(r.error)}</p>` : ''}${r.failed.map(f => `<p style="color:var(--warn)">${E(f)}</p>`).join('')}<div class="row">${btn('bench-delete|' + r.id, T('Delete'), 'sm quiet', S.status.active ? 'disabled' : '')}</div></details>`).join('') : `<p class="empty">${E(T('No results yet.'))}</p>`, btn('open|bench', T('Open folder'), 'sm quiet')) + `</div></div>`
}
