'use strict';
// NetWatch single-page UI. No framework, no build step.

const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];
const esc = v => String(v ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

const state = { route: '', param: '', timer: null, search: '', devices: [], printers: [], filter: { type: 'all', status: 'all' }, sort: { key: 'name', dir: 1 }, ifPhysical: true, hours: 24, alertsTab: 'open', settingsTab: 'general', topo: null, modalSubmit: null };

// ---------- api ----------
async function api(method, path, body) {
  const opt = { method, headers: {} };
  if (method !== 'GET') { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body ?? {}); }
  const res = await fetch(path, opt);
  const data = (res.headers.get('content-type') || '').includes('json') ? await res.json() : null;
  if (!res.ok) throw new Error((data && data.error) || res.statusText);
  return data;
}

// ---------- formatting ----------
// ---------- icons: one outline set (24px grid, 1.75 stroke, round joins) ----------
const ICONS = {
  overview: '<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>',
  devices: '<rect x="2" y="3" width="20" height="7" rx="2"/><rect x="2" y="14" width="20" height="7" rx="2"/><path d="M6 6.5h.01M6 17.5h.01M10 6.5h4M10 17.5h4"/>',
  printer: '<path d="M6 9V3h12v6"/><path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2"/><rect x="6" y="14" width="12" height="7" rx="1"/>',
  topology: '<rect x="9" y="2" width="6" height="6" rx="1.5"/><rect x="2" y="16" width="6" height="6" rx="1.5"/><rect x="16" y="16" width="6" height="6" rx="1.5"/><path d="M12 8v4M5 16v-2a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v2"/>',
  alert: '<path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z"/><path d="M12 9v4M12 17h.01"/>',
  discovery: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="4.5"/><path d="m12 12 5.5-5.5"/><circle cx="12" cy="12" r=".6" fill="currentColor"/>',
  activity: '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
  settings: '<path d="M20 7h-9M14 17H4"/><circle cx="17" cy="17" r="3"/><circle cx="7" cy="7" r="3"/>',
  search: '<circle cx="11" cy="11" r="7.5"/><path d="m21 21-4.6-4.6"/>',
  refresh: '<path d="M3 12a9 9 0 0 1 15.7-6L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-15.7 6L3 16"/><path d="M8 16H3v5"/>',
  download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5M12 15V3"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  edit: '<path d="M17 3a2.8 2.8 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z"/>',
  trash: '<path d="M3 6h18M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>',
  play: '<path d="m7 4 13 8-13 8Z"/>',
  check: '<circle cx="12" cy="12" r="9.5"/><path d="m8 12 3 3 5-6"/>',
  cross: '<circle cx="12" cy="12" r="9.5"/><path d="m15 9-6 6M9 9l6 6"/>',
  muted: '<path d="M8.7 3A6 6 0 0 1 18 8a21 21 0 0 0 .6 5M17 17H3s3-2 3-9a4.7 4.7 0 0 1 .3-1.7M10.3 21a1.9 1.9 0 0 0 3.4 0M2 2l20 20"/>',
  pin: '<path d="M20 10c0 6-8 12-8 12s-8-6-8-12a8 8 0 0 1 16 0Z"/><circle cx="12" cy="10" r="3"/>',
  screen: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M7 20h10"/>',
  moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M6.3 17.7l-1.4 1.4M19.1 4.9l-1.4 1.4"/>',
  menu: '<path d="M4 6h16M4 12h16M4 18h16"/>',
  close: '<path d="M18 6 6 18M6 6l12 12"/>',
  arrowUp: '<path d="m6 15 6-6 6 6"/>',
  arrowDown: '<path d="m6 9 6 6 6-6"/>',
  // device types
  switch: '<rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10v4M10 10v4M14 10v4M18 10v4"/>',
  router: '<rect x="2" y="13" width="20" height="8" rx="2"/><path d="M6 17h.01M10 17h.01M15 13V9"/><path d="M18 6.2a4.5 4.5 0 0 0-6 0M20.8 3.4a8.5 8.5 0 0 0-11.6 0"/>',
  firewall: '<path d="M20 13c0 5-3.5 7.5-7.7 9a1 1 0 0 1-.6 0C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.2-2.7a1.2 1.2 0 0 1 1.6 0C14.5 3.8 17 5 19 5a1 1 0 0 1 1 1Z"/>',
  'access-point': '<path d="M12 20h.01M2 8.8a15 15 0 0 1 20 0M5 12.9a10 10 0 0 1 14 0M8.5 16.4a5 5 0 0 1 7 0"/>',
  phone: '<rect x="6" y="2" width="12" height="20" rx="2"/><path d="M10 6h4M12 18h.01"/>',
  ups: '<rect x="2" y="7" width="17" height="10" rx="2"/><path d="M22 11v2M11.5 9.5 9 12h4l-2.5 2.5"/>',
  server: '<rect x="3" y="2" width="18" height="8" rx="2"/><rect x="3" y="14" width="18" height="8" rx="2"/><path d="M7 6h.01M7 18h.01"/>',
  storage: '<path d="M22 12H2M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1ZM6 16h.01M10 16h.01"/>',
  camera: '<path d="m16 10 6-3.5v11L16 14"/><rect x="2" y="6" width="14" height="12" rx="2"/>',
  network: '<circle cx="12" cy="5" r="2.5"/><circle cx="5" cy="19" r="2.5"/><circle cx="19" cy="19" r="2.5"/><path d="M12 7.5v4M12 11.5l-5.5 5.5M12 11.5l5.5 5.5"/>',
  host: '<rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/>',
  unmanaged: '<circle cx="12" cy="12" r="9.5"/><path d="M9.1 9a3 3 0 0 1 5.8 1c0 2-3 3-3 3M12 17h.01"/>',
};
const icon = (name, cls = '') => `<svg class="ic ${cls}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ICONS.unmanaged}</svg>`;
const cap = s => s.charAt(0).toUpperCase() + s.slice(1);
const typeIcon = t => icon(ICONS[t] ? t : 'host');
// Hydrate static placeholders (<i data-icon="name">) in index.html.
document.querySelectorAll('i[data-icon]').forEach(el => { el.outerHTML = icon(el.dataset.icon); });
const typeBadge = t => `<span class="badge type">${typeIcon(t)}${esc(t || 'unknown')}</span>`;
const sevBadge = s => `<span class="badge ${esc(s)}">${esc(s)}</span>`;
const statusDot = s => `<span class="dot ${esc(s)}" title="${esc(s)}"></span>`;
function ago(ts) {
  if (!ts) return '—';
  const s = Math.max(0, Date.now() / 1000 - ts);
  if (s < 60) return 'just now';
  if (s < 3600) return Math.floor(s / 60) + 'm ago';
  if (s < 86400) return Math.floor(s / 3600) + 'h ago';
  return Math.floor(s / 86400) + 'd ago';
}
function dur(sec) {
  if (!sec || sec < 0) return '—';
  const d = Math.floor(sec / 86400), h = Math.floor(sec % 86400 / 3600), m = Math.floor(sec % 3600 / 60);
  return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : `${m}m`;
}
const dt = ts => ts ? new Date(ts * 1000).toLocaleString() : '—';
const num = n => (n ?? 0).toLocaleString();
function bps(b) {
  if (!b) return '0';
  const u = ['bps', 'Kbps', 'Mbps', 'Gbps', 'Tbps']; let i = 0;
  while (b >= 1000 && i < u.length - 1) { b /= 1000; i++; }
  return b.toFixed(b < 10 ? 1 : 0) + ' ' + u[i];
}
const speed = m => !m ? '—' : m >= 1000 ? (m / 1000) + ' Gbps' : m + ' Mbps';
const ms = v => v == null || v < 0 ? '—' : v < 1 ? '<1 ms' : v.toFixed(v < 10 ? 1 : 0) + ' ms';
const pct = v => v == null || v < 0 ? '—' : v.toFixed(v < 10 && v > 0 ? 1 : 0) + '%';

const SUPPLY_COLORS = { black: '#1f2937', cyan: '#06b6d4', magenta: '#d946ef', yellow: '#eab308', red: '#ef4444', blue: '#3b82f6', green: '#22c55e' };
function supplyColor(s) {
  const key = (s.color || s.name || '').toLowerCase();
  for (const [k, v] of Object.entries(SUPPLY_COLORS)) if (key.includes(k)) return k === 'black' && document.documentElement.dataset.theme === 'dark' ? '#C9D1DC' : v;
  return 'var(--muted)';
}
function supplyRow(s, warn = 15) {
  const p = s.pct;
  const color = p >= 0 && p <= warn ? 'var(--warn)' : supplyColor(s);
  const right = p >= 0 ? pct(p) : `<span class="muted">${esc(s.state)}</span>`;
  const days = s.daysLeft >= 0 ? `<span class="muted small" title="Forecast from usage history"> · ~${Math.round(s.daysLeft)}d left</span>` : '';
  return `<div class="supply"><div class="lbl"><i class="swatch" style="background:${supplyColor(s)}"></i><span title="${esc(s.name)}">${esc(s.name)}</span></div>
    <div class="bar"><i style="width:${Math.max(0, p)}%;background:${color}"></i></div><div class="small">${right}${days}</div></div>`;
}

// ---------- charts ----------
function lineChart(series, opt = {}) {
  const pts = series.flatMap(s => s.points.filter(p => p[1] != null));
  if (!pts.length) return '<div class="empty small">No data yet. Charts fill in as polls run.</div>';
  const W = 640, H = opt.height || 180, pl = 40, pr = 10, pt = 10, pb = 22;
  const from = opt.from ?? Math.min(...pts.map(p => p[0])), to = opt.to ?? Math.max(...pts.map(p => p[0]));
  const maxV = opt.yMax ?? Math.max(1, ...pts.map(p => p[1])) * 1.15;
  const x = t => pl + (to === from ? 0 : (t - from) / (to - from)) * (W - pl - pr);
  const y = v => pt + (1 - v / maxV) * (H - pt - pb);
  let g = '<g class="grid">';
  for (let i = 0; i <= 4; i++) {
    const v = maxV * i / 4;
    g += `<line x1="${pl}" x2="${W - pr}" y1="${y(v)}" y2="${y(v)}"/><text x="${pl - 6}" y="${y(v) + 3}" text-anchor="end">${v >= 100 ? Math.round(v) : +v.toFixed(1)}${opt.unit || ''}</text>`;
  }
  const span = to - from;
  for (let i = 0; i <= 4; i++) {
    const t = from + span * i / 4, d = new Date(t * 1000);
    const lbl = span > 172800 ? `${d.getDate()}/${d.getMonth() + 1}` : d.toTimeString().slice(0, 5);
    g += `<text x="${x(t)}" y="${H - 6}" text-anchor="${i === 0 ? 'start' : i === 4 ? 'end' : 'middle'}">${lbl}</text>`;
  }
  g += '</g>';
  const paths = series.map(s => {
    let d = '', pen = false;
    for (const [t, v] of s.points) {
      if (v == null) { pen = false; continue; }
      d += `${pen ? 'L' : 'M'}${x(t).toFixed(1)},${y(v).toFixed(1)}`; pen = true;
    }
    return `<path d="${d}" fill="none" style="stroke:${s.color}" stroke-width="1.8" stroke-linejoin="round"/>`;
  }).join('');
  const legend = series.length > 1 || opt.legend ? `<div class="legend">${series.map(s => `<span><i style="background:${s.color}"></i>${esc(s.label)}</span>`).join('')}</div>` : '';
  return `<svg class="chart" viewBox="0 0 ${W} ${H}" role="img">${g}${paths}</svg>${legend}`;
}

function availStrip(samples, from, to, n = 60) {
  const buckets = Array.from({ length: n }, () => ({ up: 0, down: 0 }));
  for (const s of samples) {
    const i = Math.min(n - 1, Math.floor((s.ts - from) / (to - from) * n));
    if (i >= 0) buckets[i][s.up ? 'up' : 'down']++;
  }
  return `<div class="avail-strip">${buckets.map(b => `<i class="${b.down ? 'd' : b.up ? '' : 'n'}" title="${b.down ? 'down' : b.up ? 'up' : 'no data'}"></i>`).join('')}</div>`;
}

// ---------- ui helpers ----------
function toast(msg, err) {
  const t = $('#toast');
  t.textContent = msg; t.className = 'toast' + (err ? ' err' : ''); t.hidden = false;
  clearTimeout(toast.timer); toast.timer = setTimeout(() => t.hidden = true, err ? 6000 : 3000);
}
function formData(el) {
  const o = {};
  for (const f of $$('[name]', el)) {
    if (f.type === 'checkbox') o[f.name] = f.checked;
    else if (f.type === 'number') o[f.name] = f.value === '' ? 0 : Number(f.value);
    else o[f.name] = f.value;
  }
  return o;
}
function modal(title, html, onSubmit, okText = 'Save') {
  $('#modal-title').textContent = title;
  $('#modal-body').innerHTML = html;
  $('#modal-error').textContent = '';
  $('#modal-ok').textContent = okText;
  $('#modal').hidden = false;
  state.modalSubmit = onSubmit;
  setTimeout(() => $('#modal-body input:not([type=checkbox]), #modal-body select')?.focus(), 30);
}
function closeModal() { $('#modal').hidden = true; state.modalSubmit = null; }
async function busy(btn, fn) {
  if (btn) btn.disabled = true;
  try { return await fn(); } catch (e) { toast(e.message, true); } finally { if (btn) btn.disabled = false; }
}
const field = (label, name, value = '', type = 'text', extra = '') =>
  `<label>${esc(label)}<input name="${name}" type="${type}" value="${esc(value)}" ${extra}></label>`;
const check = (label, name, on) => `<label class="check"><input type="checkbox" name="${name}" ${on ? 'checked' : ''}> ${esc(label)}</label>`;
const select = (label, name, value, opts) =>
  `<label>${esc(label)}<select name="${name}">${opts.map(o => { const [v, t] = Array.isArray(o) ? o : [o, o]; return `<option value="${esc(v)}" ${String(v) === String(value) ? 'selected' : ''}>${esc(t)}</option>`; }).join('')}</select></label>`;
const view = () => $('#view');
const brand = { name: 'NetWatch' };
const setTitle = t => { $('#title').textContent = t; document.title = t + ' – ' + brand.name; };
// White-label: a brand folder can rename the app (see README).
fetch('/api/brand').then(r => r.json()).then(b => {
  if (b.name === 'NetWatch') return;
  Object.assign(brand, b);
  $('[data-brand-name]').forEach(el => { el.textContent = b.name; });
  $('[data-brand-tagline]').forEach(el => { el.textContent = b.tagline; });
  document.title = b.name;
}).catch(() => { });
const matchSearch = (d, q) => !q || [d.name, d.ip, d.mac, d.model, d.vendor, d.sysName, d.location, d.serial].some(v => (v || '').toLowerCase().includes(q));

// ---------- start ----------
const boot = () => startApp();
function startApp() {
  render();
  statusTick();
  clearInterval(state.statusTimer);
  state.statusTimer = setInterval(statusTick, 15000);
}
async function statusTick() {
  try {
    const [st, alerts] = await Promise.all([api('GET', '/api/discovery'), api('GET', '/api/alerts?open=1')]);
    const n = alerts.filter(a => a.severity !== 'info' && !a.acked).length;
    const pill = $('#nav-alerts'); pill.hidden = !n; pill.textContent = n;
    $('#engine-status').innerHTML = st.scan.running ? `Scanning… ${st.scan.done}/${st.scan.total}` : st.polling ? 'Polling devices…' : `Last poll ${ago(st.lastPoll)}`;
  } catch { /* shown elsewhere */ }
}

// ---------- router ----------
const routes = {};
const refreshable = new Set(['dashboard', 'devices', 'device', 'printers', 'alerts', 'events']);
async function render(refresh) {
  const [r, p] = location.hash.replace(/^#\/?/, '').split('/');
  const route = routes[r] ? r : 'dashboard';
  if (!refresh) {
    state.route = route; state.param = p;
    clearInterval(state.timer);
    if (state.topo) { state.topo.destroy(); state.topo = null; }
    $$('#nav a').forEach(a => a.classList.toggle('active', a.dataset.route === (route === 'device' ? 'devices' : route)));
    $('#sidebar').classList.remove('open');
    if (!refresh) view().innerHTML = '<div class="empty">Loading…</div>';
    if (refreshable.has(route)) state.timer = setInterval(() => {
      if ($('#modal').hidden && !view().contains(document.activeElement)) render(true);
    }, 20000);
  }
  try { await routes[route](p, refresh); } catch (e) { if (!refresh) view().innerHTML = `<div class="empty"><h2>Could not load</h2><p>${esc(e.message)}</p></div>`; }
}
window.addEventListener('hashchange', () => render());

// ---------- dashboard ----------
routes.dashboard = async () => {
  setTitle('Overview');
  const [s, devs, st] = await Promise.all([api('GET', '/api/summary'), api('GET', '/api/devices'), api('GET', '/api/discovery')]);
  if (!s.total) return drawQuickstart(st.scan);

  const total = s.total, down = s.byStatus.down || 0;
  const crit = s.bySeverity.critical || 0, warn = s.bySeverity.warning || 0, problems = crit + warn;
  const line = down === total
    ? `<span class="n-bad">None of the ${num(total)} devices are responding.</span> Check this computer's network connection.`
    : down
    ? `<span class="n-bad">${plural(down, 'device is', 'devices are')} not responding</span> out of ${num(total)}.`
    : problems
      ? `All ${num(total)} devices are reachable. <span class="n-warn">${plural(problems, 'problem needs', 'problems need')} attention.</span>`
      : `All ${num(total)} devices are reachable and healthy.`;

  // Fleet strip: one square per device, grouped by type, biggest group first.
  const groups = {};
  for (const d of devs) (groups[d.type || 'host'] ??= []).push(d);
  const cell = d => {
    const cls = d.status === 'down' ? 'down' : d.openAlerts ? 'problem' : d.status === 'up' ? '' : 'unknown';
    const why = d.status === 'down' ? 'not responding' : d.openAlerts ? plural(d.openAlerts, 'open alert', 'open alerts') : d.status;
    return `<a href="#/device/${d.id}" class="${cls}" title="${esc(d.name)} (${esc(d.ip)}): ${esc(why)}" aria-label="${esc(d.name)}"></a>`;
  };
  const fleet = Object.entries(groups).sort((a, b) => b[1].length - a[1].length).map(([t, list]) =>
    `<div class="fleet-group"><span>${esc(t)} (${list.length})</span><div class="fleet-cells">${list.sort((a, b) => (a.name || '').localeCompare(b.name || '')).map(cell).join('')}</div></div>`).join('');

  const printers = s.byType.printer || 0;
  let html = `<section class="hero">
    <p class="line">${line}</p>
    <div class="figures">
      <a class="figure" href="#/devices"><b>${pct(s.availability)}</b><span>Availability, last 24 hours</span></a>
      <a class="figure ${crit ? 'bad' : warn ? 'warn' : ''}" href="#/alerts"><b>${num(problems)}</b><span>Open problems</span></a>
      ${printers ? `<a class="figure ${s.supplies.length ? 'warn' : ''}" href="#/printers"><b>${num(s.supplies.length)}</b><span>Supplies to order soon</span></a>
      <a class="figure" href="#/printers"><b>${num(printers)}</b><span>Printers</span></a>` : ''}
      <span class="figure txt"><b>${st.scan.running ? 'Scanning' : ago(st.lastPoll)}</b><span>${st.scan.running ? `${num(st.scan.done)} of ${num(st.scan.total)} addresses checked` : 'Last checked'}</span></span>
    </div>
    <div class="fleet">${fleet}
      <div class="fleet-key"><span><i style="background:var(--led-up)"></i>Healthy</span><span><i style="background:var(--led-warn)"></i>Needs attention</span><span><i style="background:var(--led-down)"></i>Not responding</span><span><i style="background:var(--led-off)"></i>Unknown</span></div></div>
  </section><div class="grid cols-2">`;

  const open = s.alerts.filter(a => a.severity !== 'info').slice(0, 10);
  html += `<div class="card"><div class="card-head"><h2>Problems</h2><span class="spacer"></span><a href="#/alerts" class="small">All alerts</a></div>
    ${open.length ? `<div class="table-wrap"><table><tbody>${open.map(a => `<tr class="click" data-href="#/device/${a.deviceId}">
      <td>${sevBadge(a.severity)}</td><td><b>${esc(a.deviceName)}</b><div class="muted small">${esc(a.message)}</div></td><td class="muted small num">${ago(a.openedAt)}</td></tr>`).join('')}</tbody></table></div>`
    : '<div class="empty">No open problems.</div>'}</div>`;

  if (printers) html += `<div class="card"><div class="card-head"><h2>Supplies to order</h2><span class="spacer"></span><a href="#/printers" class="small">All printers</a></div>
    ${s.supplies.length ? s.supplies.slice(0, 10).map(x => `<div style="margin-bottom:6px"><a href="#/device/${x.deviceId}" class="small"><b>${esc(x.device)}</b></a>${supplyRow(x.supply, s.supplyWarnPct)}</div>`).join('')
    : '<div class="empty">Every supply is above the warning level and not expected to run out within 30 days.</div>'}</div>`;

  html += `<div class="card"><div class="card-head"><h2>Recent activity</h2><span class="spacer"></span><a href="#/events" class="small">All activity</a></div>
    ${s.events.length ? `<table><tbody>${s.events.map(e => `<tr><td class="muted small" style="white-space:nowrap">${ago(e.ts)}</td><td>${esc(e.message)}</td></tr>`).join('')}</tbody></table>` : '<div class="empty">Nothing yet.</div>'}</div>`;
  view().innerHTML = html + '</div>';
};
const plural = (n, one, many) => `${num(n)} ${n === 1 ? one : many}`;

// First run: offer this computer's networks and scan them with one click.
async function drawQuickstart(scan) {
  if (scan.running) return drawQuickLive(scan);
  const q = await api('GET', '/api/quickstart');
  const nets = q.subnets.map((n, i) => `<label class="subnet"><input type="checkbox" name="r" value="${esc(n.cidr)}" ${i === 0 ? 'checked' : ''}>
      <span><b>${esc(n.cidr)}</b> <span class="muted">on ${esc(n.interface)}, this computer is ${esc(n.ip)}</span></span><small>${num(n.hosts)} addresses</small></label>`).join('');
  view().innerHTML = `<section class="quickstart"><h2>Find the devices on your network</h2>
    <p>${q.subnets.length ? 'These are the networks this computer is connected to. Pick the ones to scan; printers, switches and other devices appear as they answer.' : 'No network adapter was detected. Enter the networks to scan below.'}</p>
    <form id="qs-form"><div class="subnets">${nets}</div>
      <label>Other networks (optional)<input name="extra" placeholder="10.0.5.0/24, 10.0.9.10-10.0.9.80"></label>
      <div style="margin:16px 0 20px">${q.credentials
        ? `<p class="muted small" style="margin:0">Your ${plural(q.credentials, 'SNMP credential', 'SNMP credentials')} will be tried on every device. <a href="#/settings" data-action="settings-tab" data-tab="credentials">Manage credentials</a></p>`
        : `${check('Try the SNMP community "public". Most printers answer to it.', 'tryPublic', true)}
           <p class="muted small" style="margin:6px 0 0 26px">Switches usually need an SNMPv3 user. <a href="#/settings" data-action="settings-tab" data-tab="credentials">Add one</a></p>`}</div>
      <p class="error" id="qs-error" role="alert"></p>
      <button class="btn primary big">Scan my network</button></form></section>`;
  $('#qs-form').onsubmit = e => {
    e.preventDefault();
    const f = e.target;
    const ranges = [...$$('input[name=r]:checked', f).map(i => i.value), ...f.extra.value.split(/[\s,]+/).filter(Boolean)];
    busy(e.submitter, async () => {
      try {
        await api('POST', '/api/quickstart', { ranges, tryPublic: !!f.tryPublic?.checked });
        drawQuickLive((await api('GET', '/api/discovery')).scan);
      } catch (err) { $('#qs-error').textContent = err.message; }
    });
  };
}
function drawQuickLive(s) {
  if (state.route !== 'dashboard') return;
  if (!s.running) { render(); statusTick(); return; }
  const p = s.total ? Math.round(s.done / s.total * 100) : 0;
  view().innerHTML = `<section class="quickstart"><h2>Scanning your network</h2>
    <p>Checking ${num(s.total)} addresses. This usually takes under a minute.</p>
    <div class="progress"><i style="width:${p}%"></i></div>
    <div class="meta" style="margin-top:10px"><span><b>${num(s.done)}</b> of ${num(s.total)} checked</span><span><b>${num(s.found)}</b> devices found</span></div></section>`;
  setTimeout(async () => drawQuickLive((await api('GET', '/api/discovery')).scan), 1500);
}

// ---------- devices ----------
routes.devices = async (_, refresh) => {
  setTitle('Devices');
  state.devices = await api('GET', '/api/devices');
  if (!refresh || !$('#dev-table')) {
    view().innerHTML = `<div class="row" style="margin-bottom:14px">
      <div class="chips" id="type-chips"></div><span class="spacer"></span>
      <button class="btn" data-action="poll-all">${icon('refresh')}Poll all</button>
      <a class="btn" href="/api/export/devices.csv" download>${icon('download')}Export CSV</a>
      <button class="btn primary" data-action="add-device">${icon('plus')}Add device</button></div>
      <div class="chips" id="status-chips" style="margin-bottom:14px"></div>
      <div class="card flush"><div class="table-wrap" id="dev-table"></div></div>`;
  }
  drawDevices();
};
function drawDevices() {
  const types = [...new Set(state.devices.map(d => d.type))].sort();
  const f = state.filter;
  const count = t => state.devices.filter(d => t === 'all' || d.type === t).length;
  $('#type-chips').innerHTML = ['all', ...types].map(t => `<button class="chip ${f.type === t ? 'on' : ''}" data-action="filter-type" data-type="${esc(t)}">${t === 'all' ? 'All types' : typeIcon(t) + esc(cap(t))} <span class="muted">${count(t)}</span></button>`).join('');
  $('#status-chips').innerHTML = ['all', 'up', 'down', 'unknown'].map(s => `<button class="chip ${f.status === s ? 'on' : ''}" data-action="filter-status" data-status="${s}">${s === 'all' ? 'Any status' : cap(s)}</button>`).join('');
  const q = state.search.toLowerCase();
  let list = state.devices.filter(d => (f.type === 'all' || d.type === f.type) && (f.status === 'all' || d.status === f.status) && matchSearch(d, q));
  const { key, dir } = state.sort;
  const val = d => key === 'ip' ? d.ip.split('.').map(n => n.padStart(3, '0')).join('.') : d[key] ?? '';
  list.sort((a, b) => { const x = val(a), y = val(b); return (typeof x === 'number' ? x - y : String(x).localeCompare(String(y))) * dir; });
  const th = (k, label, cls = '') => `<th data-sort="${k}" class="${cls}">${label}${key === k ? icon(dir > 0 ? 'arrowUp' : 'arrowDown', 'sort') : ''}</th>`;
  $('#dev-table').innerHTML = list.length ? `<table><thead><tr>${th('name', 'Device')}${th('ip', 'IP address')}${th('type', 'Type')}${th('vendor', 'Vendor / model')}${th('latencyMs', 'Latency', 'num')}${th('availability', 'Avail. 24h', 'num')}<th>Ports</th>${th('openAlerts', 'Alerts', 'num')}${th('lastSeen', 'Last seen')}</tr></thead><tbody>
    ${list.map(d => `<tr class="click" data-href="#/device/${d.id}">
      <td><div class="name-cell">${statusDot(d.status)}<div>${esc(d.name)}${d.muted ? ' <span title="Notifications muted">' + icon('muted') + '</span>' : ''}<small>${esc(d.location || (d.sysName !== d.name ? d.sysName : ''))}</small></div></div></td>
      <td class="mono">${esc(d.ip)}<div class="muted small">${esc(d.mac)}</div></td>
      <td>${typeBadge(d.type)}${d.snmpOk ? '' : ' <span class="muted small" title="No SNMP response: ping only">ping</span>'}</td>
      <td>${esc(d.vendor)}<div class="muted small">${esc(d.model)}</div></td>
      <td class="num">${d.status === 'down' ? '—' : ms(d.latencyMs)}</td>
      <td class="num">${pct(d.availability)}</td>
      <td class="small">${esc(d.ports || '—')}</td>
      <td class="num">${d.openAlerts ? `<span class="badge warning">${d.openAlerts}</span>` : ''}</td>
      <td class="muted small">${ago(d.lastSeen)}</td></tr>`).join('')}</tbody></table>`
    : `<div class="empty"><h2>No devices match</h2><p>${state.devices.length ? 'Try clearing the filters or search.' : 'Run discovery or add a device to start monitoring.'}</p></div>`;
}

// ---------- device detail ----------
routes.device = async (id, refresh) => {
  const [r, h] = await Promise.all([api('GET', `/api/devices/${id}`), api('GET', `/api/devices/${id}/history?hours=${state.hours}`)]);
  const d = r.device, det = d.details || {}, p = det.printer;
  setTitle(d.name);
  const to = Date.now() / 1000, from = to - state.hours * 3600;
  const samples = h.samples;
  const up = samples.filter(s => s.up).length;
  const hasPerf = samples.some(s => s.cpu >= 0 || s.mem >= 0);

  let html = `<div class="card" style="margin-bottom:16px"><div class="row">
    <div class="type-tile">${typeIcon(d.type)}</div>
    <div><h2 style="margin:0">${esc(d.name)} ${d.muted ? '<span title="Notifications muted">' + icon('muted') + '</span>' : ''}</h2>
    <div class="row small muted"><span class="badge ${esc(d.status)}">${esc(d.status)}</span>${typeBadge(d.type)}<span class="mono">${esc(d.ip)}</span>${d.snmpOk ? `<span>SNMP: ${esc(r.credential || 'yes')}</span>` : '<span>No SNMP response (ping only)</span>'}<span>polled ${ago(d.lastPolled)}</span></div></div>
    <span class="spacer"></span>
    <button class="btn" data-action="poll-device" data-id="${d.id}">${icon('refresh')}Poll now</button>
    <button class="btn" data-action="edit-device" data-id="${d.id}">${icon('edit')}Edit</button>
    <button class="btn danger" data-action="delete-device" data-id="${d.id}" data-name="${esc(d.name)}">${icon('trash')}Delete</button></div></div>`;

  html += `<div class="grid cols-2">
    <div class="card"><h2>Details</h2><dl class="kv">
      <dt>IP address</dt><dd class="mono">${esc(d.ip)}</dd>
      <dt>MAC address</dt><dd class="mono">${esc(d.mac || '—')}</dd>
      <dt>Vendor</dt><dd>${esc(d.vendor || '—')}</dd>
      <dt>Model</dt><dd>${esc(d.model || '—')}</dd>
      ${d.serial ? `<dt>Serial</dt><dd class="mono">${esc(d.serial)}</dd>` : ''}
      <dt>System name</dt><dd>${esc(d.sysName || '—')}</dd>
      <dt>Location</dt><dd>${esc(d.location || '—')}</dd>
      ${d.contact ? `<dt>Contact</dt><dd>${esc(d.contact)}</dd>` : ''}
      <dt>Uptime</dt><dd>${esc(r.uptime || '—')}</dd>
      <dt>First seen</dt><dd>${dt(d.firstSeen)}</dd>
      <dt>Last seen</dt><dd>${dt(d.lastSeen)}</dd>
      ${d.sysDescr ? `<dt>Description</dt><dd class="small muted">${esc(d.sysDescr)}</dd>` : ''}
      ${d.notes ? `<dt>Notes</dt><dd>${esc(d.notes)}</dd>` : ''}
    </dl></div>
    <div class="card"><div class="card-head"><h2>Health</h2><span class="spacer"></span>
      <div class="chips">${[[24, '24h'], [168, '7d'], [720, '30d']].map(([v, l]) => `<button class="chip ${state.hours === v ? 'on' : ''}" data-action="hours" data-hours="${v}">${l}</button>`).join('')}</div></div>
      <div class="row small" style="margin-bottom:6px"><span>Availability <b>${samples.length ? pct(up / samples.length * 100) : '—'}</b></span><span class="muted">${samples.length} polls</span>${d.cpu >= 0 ? `<span>CPU <b>${pct(d.cpu)}</b></span>` : ''}${d.mem >= 0 ? `<span>Memory <b>${pct(d.mem)}</b></span>` : ''}<span>Latency <b>${ms(d.latencyMs)}</b></span></div>
      ${availStrip(samples, from, to)}
      <h3 style="margin-top:14px">Latency</h3>${lineChart([{ label: 'Latency', color: 'var(--accent)', points: samples.map(s => [s.ts, s.latency >= 0 ? s.latency : null]) }], { from, to, unit: 'ms' })}
      ${hasPerf ? `<h3 style="margin-top:10px">CPU &amp; memory</h3>${lineChart([
        { label: 'CPU %', color: '#6366f1', points: samples.map(s => [s.ts, s.cpu >= 0 ? s.cpu : null]) },
        { label: 'Memory %', color: '#f59e0b', points: samples.map(s => [s.ts, s.mem >= 0 ? s.mem : null]) }], { from, to, yMax: 100, unit: '%' })}` : ''}
    </div>`;

  if (p) {
    const names = [...new Set(h.supplies.map(s => s.name))];
    const byName = n => p.supplies.find(s => s.name === n) || { name: n };
    const pages = samples.filter(s => s.pages > 0);
    const printed = pages.length > 1 ? pages[pages.length - 1].pages - pages[0].pages : 0;
    html += `<div class="card"><div class="card-head"><h2>Printer</h2><span class="spacer"></span><span class="badge ${p.errors?.length ? 'warning' : 'ok'}">${esc(p.status || 'unknown')}</span></div>
      <div class="meta" style="margin-bottom:10px"><span>Total pages <b>${num(p.pages)}</b></span><span>Printed in period <b>${num(printed)}</b></span>${p.serial ? `<span>Serial <b>${esc(p.serial)}</b></span>` : ''}</div>
      ${p.display ? `<div class="display-text" style="margin-bottom:10px">${icon('screen')}${esc(p.display)}</div>` : ''}
      ${p.errors?.length ? `<div class="row" style="margin-bottom:10px">${p.errors.map(e => `<span class="badge warning">${esc(e)}</span>`).join('')}</div>` : ''}
      <h3>Supplies</h3>${p.supplies.length ? p.supplies.map(s => supplyRow(s)).join('') : '<p class="muted">No supply data reported</p>'}
      <h3 style="margin-top:14px">Paper trays</h3>${p.trays.length ? p.trays.map(t => `<div class="supply"><div class="lbl"><span>${esc(t.name)}</span></div><div class="bar"><i style="width:${Math.max(0, t.pct)}%"></i></div><div class="small">${t.pct >= 0 ? `${num(t.level)} / ${num(t.max)}` : esc(t.state)}</div></div>`).join('') : '<p class="muted">No tray data reported</p>'}
      ${p.alerts?.length ? `<h3 style="margin-top:14px">Printer messages</h3><ul class="small">${p.alerts.map(a => `<li>${esc(a)}</li>`).join('')}</ul>` : ''}
    </div>
    <div class="card"><h2>Supply history <span class="muted small">last ${Math.max(30, Math.round(state.hours / 24))} days</span></h2>${lineChart(names.map(n => ({ label: n, color: supplyColor(byName(n)), points: h.supplies.filter(s => s.name === n).map(s => [s.ts, s.pct]) })), { from: to - Math.max(state.hours, 720) * 3600, to, yMax: 100, unit: '%', legend: true })}</div>`;
  }
  html += '</div>';

  const ifs = det.interfaces || [];
  if (ifs.length && !p) {
    const shown = ifs.filter(f => !state.ifPhysical || f.physical);
    html += `<div class="card flush" style="margin-top:16px"><div class="card-head" style="padding:16px 18px 0"><h2>Interfaces</h2><span class="muted small">${ifs.filter(f => f.physical && f.oper === 'up').length} of ${ifs.filter(f => f.physical).length} physical ports up</span><span class="spacer"></span>
      <label class="check small"><input type="checkbox" data-action="if-physical" ${state.ifPhysical ? 'checked' : ''}> Physical ports only</label></div>
      <div class="table-wrap"><table><thead><tr><th>Port</th><th>Description</th><th>Status</th><th class="num">Speed</th><th class="num">In</th><th class="num">Out</th><th class="num">Utilisation</th><th class="num">Errors</th><th>MAC</th></tr></thead><tbody>
      ${shown.map(f => {
        const util = f.speedMbps ? Math.max(f.inBps, f.outBps) / (f.speedMbps * 1e6) * 100 : -1;
        return `<tr><td><b>${esc(f.name)}</b></td><td class="muted small">${esc(f.alias)}</td>
        <td><span class="badge ${f.oper === 'up' ? 'up' : f.admin === 'down' ? '' : 'down'}">${f.admin === 'down' ? 'disabled' : esc(f.oper || '?')}</span></td>
        <td class="num">${speed(f.speedMbps)}</td><td class="num">${bps(f.inBps)}</td><td class="num">${bps(f.outBps)}</td>
        <td class="num">${util >= 0 ? `<div class="bar" style="width:70px;display:inline-block;vertical-align:middle"><i style="width:${Math.min(100, util)}%;${util > 80 ? 'background:var(--warn)' : ''}"></i></div> ${pct(util)}` : '—'}</td>
        <td class="num">${f.inErrors + f.outErrors ? `<span style="color:var(--warn)">${num(f.inErrors + f.outErrors)}</span>` : '0'}</td>
        <td class="mono small">${esc(f.mac)}</td></tr>`;
      }).join('')}</tbody></table></div></div>`;
  }

  const nb = det.neighbors || [];
  if (nb.length) {
    html += `<div class="card flush" style="margin-top:16px"><div class="card-head" style="padding:16px 18px 0"><h2>Neighbours</h2><span class="muted small">via LLDP / CDP</span></div><div class="table-wrap"><table><thead><tr><th>Local port</th><th>Neighbour</th><th>Remote port</th><th>IP</th><th>Platform</th><th>Protocol</th></tr></thead><tbody>
      ${nb.map(n => `<tr><td><b>${esc(n.localPort)}</b></td><td>${esc(n.remoteName)}</td><td>${esc(n.remotePort)}</td><td class="mono">${esc(n.remoteIp || '—')}</td><td class="muted small">${esc(n.platform)}</td><td><span class="badge">${esc(n.proto)}</span></td></tr>`).join('')}</tbody></table></div></div>`;
  }
  const sensors = det.sensors || [];
  if (sensors.length) {
    html += `<div class="card" style="margin-top:16px"><h2>Environment</h2><div class="table-wrap"><table><thead><tr><th>Sensor</th><th>Kind</th><th>Value</th><th>State</th></tr></thead><tbody>
      ${sensors.map(s => `<tr><td>${esc(s.name)}</td><td>${esc(s.kind)}</td><td>${esc(s.value || '—')}</td><td><span class="badge ${s.state === 'normal' ? 'ok' : s.state === 'warning' ? 'warning' : s.state === 'notPresent' ? '' : 'critical'}">${esc(s.state)}</span></td></tr>`).join('')}</tbody></table></div></div>`;
  }
  html += `<div class="grid cols-2" style="margin-top:16px">
    <div class="card"><h2>Alerts</h2>${r.alerts.length ? `<table><tbody>${r.alerts.map(a => `<tr><td>${sevBadge(a.severity)}</td><td>${esc(a.message)}<div class="muted small">${dt(a.openedAt)}${a.closedAt ? ', resolved ' + ago(a.closedAt) : ' · open'}</div></td></tr>`).join('')}</tbody></table>` : '<div class="empty">No alerts</div>'}</div>
    <div class="card"><h2>Activity</h2>${r.events.length ? `<table><tbody>${r.events.map(e => `<tr><td class="muted small" style="white-space:nowrap">${dt(e.ts)}</td><td>${esc(e.message)}</td></tr>`).join('')}</tbody></table>` : '<div class="empty">No activity</div>'}</div></div>`;
  view().innerHTML = html;
  state.currentDevice = d;
};

// ---------- printers ----------
routes.printers = async () => {
  setTitle('Printers');
  state.printers = await api('GET', '/api/printers');
  drawPrinters();
};
function drawPrinters() {
  const q = state.search.toLowerCase();
  const list = state.printers.filter(d => matchSearch(d, q));
  const minPct = d => Math.min(101, ...((d.details.printer?.supplies || []).filter(s => s.pct >= 0).map(s => s.pct)));
  list.sort((a, b) => minPct(a) - minPct(b));
  const totalPages = state.printers.reduce((n, d) => n + (d.details.printer?.pages || 0), 0);
  const low = state.printers.filter(d => (d.details.printer?.supplies || []).some(s => s.state === 'low' || s.state === 'empty')).length;
  let html = `<div class="row" style="margin-bottom:14px"><div class="meta"><span>Printers <b>${state.printers.length}</b></span><span>Need supplies <b>${low}</b></span><span>Total pages <b>${num(totalPages)}</b></span></div>
    <span class="spacer"></span><a class="btn" href="/api/export/meters.csv" download>${icon('download')}Export meter reads (CSV)</a></div>`;
  if (!list.length) {
    view().innerHTML = html + `<div class="empty card"><h2>No printers found</h2><p>Printers that answer SNMP with the standard Printer MIB show up here automatically after discovery.</p></div>`;
    return;
  }
  html += '<div class="grid cols-3">' + list.map(d => {
    const p = d.details.printer;
    return `<div class="card printer-card"><div class="head">${statusDot(d.status)}<div style="min-width:0"><h2><a href="#/device/${d.id}">${esc(d.name)}</a></h2><div class="muted small">${esc(d.model || d.vendor)} · <span class="mono">${esc(d.ip)}</span></div></div><span class="spacer"></span>
      ${p ? `<span class="badge ${d.status === 'down' ? 'down' : p.errors?.length ? 'warning' : 'ok'}">${esc(d.status === 'down' ? 'offline' : p.status || 'unknown')}</span>` : ''}</div>
      ${p ? `${p.errors?.length ? `<div class="row">${p.errors.map(e => `<span class="badge warning">${esc(e)}</span>`).join('')}</div>` : ''}
      <div>${p.supplies.filter(s => s.kind !== 'other' || p.supplies.length < 6).slice(0, 8).map(s => supplyRow(s)).join('') || '<span class="muted small">No supply data</span>'}</div>
      <div class="meta"><span>Pages <b>${num(p.pages)}</b></span>${p.trays.length ? `<span>Trays <b>${p.trays.map(t => t.pct >= 0 ? Math.round(t.pct) + '%' : t.state).map(esc).join(' · ')}</b></span>` : ''}${d.location ? `<span>${icon('pin')}${esc(d.location)}</span>` : ''}</div>`
      : '<p class="muted small">Detected as a printer but no Printer MIB data. Check the SNMP credential.</p>'}</div>`;
  }).join('') + '</div>';
  view().innerHTML = html;
}

// ---------- topology ----------
routes.topology = async () => {
  setTitle('Topology');
  const t = await api('GET', '/api/topology');
  const linked = new Set(t.edges.flatMap(e => [e.from, e.to]));
  view().innerHTML = `<div class="row" style="margin-bottom:12px">
    <label class="check"><input type="checkbox" id="topo-all" ${t.edges.length ? '' : 'checked'}> Show devices without links</label>
    <label class="check"><input type="checkbox" id="topo-ext" checked> Show unmanaged neighbours</label>
    <span class="spacer"></span><div class="legend-dots"><span>${statusDot('up')} up</span><span>${statusDot('down')} down</span><span>${statusDot('unknown')} unknown / unmanaged</span></div>
    <button class="btn small" id="topo-fit">Fit</button></div>
    ${t.edges.length ? '' : '<div class="card" style="margin-bottom:12px"><b>No links found yet.</b> <span class="muted">Links come from LLDP or CDP on switches and routers. Enable LLDP/CDP and SNMP on them, then poll again.</span></div>'}
    <div id="topo"></div>`;
  if (!window.vis) await new Promise(r => { addEventListener('vis-ready', r, { once: true }); setTimeout(r, 5000); });
  if (!window.vis) { $('#topo').innerHTML = '<div class="empty">Graph library failed to load.</div>'; return; }
  const css = getComputedStyle(document.documentElement);
  const color = s => s === 'up' ? '#22c55e' : s === 'down' ? '#ef4444' : '#64748b';
  const shape = { router: 'diamond', switch: 'square', firewall: 'triangle', server: 'database', 'access-point': 'triangleDown', unmanaged: 'dot', printer: 'dot' };
  const draw = () => {
    const all = $('#topo-all').checked, ext = $('#topo-ext').checked;
    const nodes = t.nodes.filter(n => (all || linked.has(n.id)) && (ext || n.type !== 'unmanaged')).map(n => ({
      id: n.id, label: `${n.label}${n.ip ? '\n' + n.ip : ''}`, title: `${n.type} · ${n.status}`, shape: shape[n.type] || 'dot',
      size: n.type === 'router' || n.type === 'firewall' ? 18 : n.type === 'switch' ? 15 : 11,
      color: { background: color(n.status), border: n.type === 'unmanaged' ? '#94a3b8' : color(n.status) },
      shapeProperties: { borderDashes: n.type === 'unmanaged' ? [4, 3] : false }, opacity: n.type === 'unmanaged' ? .7 : 1, device: n.device,
    }));
    const ids = new Set(nodes.map(n => n.id));
    const edges = t.edges.filter(e => ids.has(e.from) && ids.has(e.to)).map((e, i) => ({ id: i, from: e.from, to: e.to, title: `${e.label} (${e.proto})`, label: e.label, font: { size: 9, color: css.getPropertyValue('--muted'), strokeWidth: 0, align: 'middle' }, color: { color: css.getPropertyValue('--line') }, smooth: false }));
    if (state.topo) state.topo.destroy();
    state.topo = new vis.Network($('#topo'), { nodes, edges }, {
      nodes: { font: { color: css.getPropertyValue('--text'), size: 12, face: 'system-ui' }, borderWidth: 2 },
      physics: { solver: 'forceAtlas2Based', stabilization: { iterations: 250 }, forceAtlas2Based: { gravitationalConstant: -60, springLength: 120 } },
      interaction: { hover: true, tooltipDelay: 120 },
    });
    state.topo.once('stabilizationIterationsDone', () => state.topo.setOptions({ physics: false }));
    state.topo.on('doubleClick', e => { const n = nodes.find(x => x.id === e.nodes[0]); if (n?.device) location.hash = '#/device/' + n.device; });
  };
  $('#topo-all').onchange = $('#topo-ext').onchange = draw;
  $('#topo-fit').onclick = () => state.topo?.fit({ animation: true });
  draw();
};

// ---------- alerts ----------
routes.alerts = async () => {
  setTitle('Alerts');
  const list = await api('GET', state.alertsTab === 'open' ? '/api/alerts?open=1' : '/api/alerts');
  const now = Date.now() / 1000;
  view().innerHTML = `<div class="tabs"><button class="${state.alertsTab === 'open' ? 'on' : ''}" data-action="alerts-tab" data-tab="open">Open</button><button class="${state.alertsTab === 'all' ? 'on' : ''}" data-action="alerts-tab" data-tab="all">History</button></div>
    <div class="card flush"><div class="table-wrap">${list.length ? `<table><thead><tr><th>Severity</th><th>Device</th><th>Problem</th><th>Opened</th><th>Duration</th><th>State</th><th></th></tr></thead><tbody>
    ${list.map(a => `<tr><td>${sevBadge(a.severity)}</td><td><a href="#/device/${a.deviceId}"><b>${esc(a.deviceName || '#' + a.deviceId)}</b></a><div class="muted small mono">${esc(a.deviceIp)}</div></td>
      <td>${esc(a.message)}</td><td class="small">${dt(a.openedAt)}</td><td class="small">${dur((a.closedAt || now) - a.openedAt)}</td>
      <td>${a.closedAt ? '<span class="badge ok">resolved</span>' : a.acked ? '<span class="badge">acknowledged</span>' : '<span class="badge warning">open</span>'}</td>
      <td>${!a.closedAt && !a.acked ? `<button class="btn small" data-action="ack" data-id="${a.id}">Acknowledge</button>` : ''}</td></tr>`).join('')}</tbody></table>`
    : `<div class="empty"><h2>${state.alertsTab === 'open' ? 'All clear' : 'No alerts yet'}</h2><p>Alerts open when a device stops responding, a supply runs low, a printer reports an error, CPU is high or a sensor leaves normal range.</p></div>`}</div></div>`;
};

// ---------- events ----------
routes.events = async () => {
  setTitle('Activity');
  const list = await api('GET', '/api/events');
  view().innerHTML = `<div class="card flush"><div class="table-wrap">${list.length ? `<table><thead><tr><th>Time</th><th>Kind</th><th>Event</th></tr></thead><tbody>
    ${list.map(e => `<tr${e.deviceId ? ` class="click" data-href="#/device/${e.deviceId}"` : ''}><td class="small" style="white-space:nowrap">${dt(e.ts)}</td><td><span class="badge">${esc(e.kind)}</span></td><td>${esc(e.message)}</td></tr>`).join('')}</tbody></table>`
    : '<div class="empty">No activity yet</div>'}</div></div>`;
};

// ---------- discovery ----------
routes.discovery = async () => {
  setTitle('Discovery');
  const [{ config: c }, creds, st] = await Promise.all([api('GET', '/api/config'), api('GET', '/api/credentials'), api('GET', '/api/discovery')]);
  view().innerHTML = `<div class="grid cols-2">
    <form class="card" id="disc-form"><h2>Networks to scan</h2>
      <label>IP ranges, one per line<textarea name="ranges" placeholder="192.168.1.0/24&#10;10.0.5.10-10.0.5.80&#10;10.0.9.15">${esc((c.ranges || []).join('\n'))}</textarea></label>
      <p class="muted small">CIDR (<code>10.0.0.0/24</code>), ranges (<code>10.0.0.10-50</code>) or single IPs. Up to 65,536 hosts per scan.</p>
      <div class="form-grid">${select('Re-scan automatically', 'scanIntervalMin', c.scanIntervalMin, [[0, 'Manual only'], [60, 'Every hour'], [360, 'Every 6 hours'], [720, 'Every 12 hours'], [1440, 'Daily'], [10080, 'Weekly']])}
        ${field('Probe timeout (ms)', 'probeTimeoutMs', c.probeTimeoutMs, 'number', 'min="200" max="10000"')}
        ${field('Parallel probes', 'workers', c.workers, 'number', 'min="1" max="512"')}</div>
      <div style="margin:12px 0">${check('Also add hosts that answer ping but not SNMP', 'includePingOnly', c.includePingOnly)}</div>
      <div class="row end"><button class="btn" type="submit">Save</button><button class="btn primary" type="button" data-action="scan">${icon('play')}Save &amp; run discovery</button></div></form>
    <div class="grid" style="align-content:start">
      <form class="card" id="diag-form"><h2>Test a device</h2>
        <p class="muted small">Check one IP step by step (ping, each SNMP credential, what is detected) before or after a scan.</p>
        <div class="row"><input name="ip" placeholder="e.g. a printer IP, 192.168.1.50" required style="flex:1"><button class="btn primary">Test</button></div>
        <div id="diag-out" style="margin-top:12px"></div></form>
      <div class="card"><h2>Scan status</h2><div id="scan-state"></div></div>
      <div class="card"><div class="card-head"><h2>SNMP credentials</h2><span class="spacer"></span><a href="#/settings" data-action="settings-tab" data-tab="credentials" class="small">Manage</a></div>
        ${creds.length ? `<p class="muted small">Tried in this order on every host:</p><ol>${creds.map(x => `<li>${esc(x.name)} <span class="badge">v${esc(x.version)}</span></li>`).join('')}</ol>`
          : '<p>No credentials yet. Without one, discovery can only find hosts by ping. <a href="#/settings" data-action="settings-tab" data-tab="credentials">Add an SNMP credential</a></p>'}</div></div></div>`;
  drawScan(st.scan);
  $('#disc-form').onsubmit = e => { e.preventDefault(); busy(e.submitter, () => saveDiscovery().then(() => toast('Saved'))); };
  $('#diag-form').onsubmit = e => {
    e.preventDefault();
    const out = $('#diag-out');
    out.innerHTML = '<p class="muted">Testing… (up to a few seconds per credential)</p>';
    busy(e.submitter, async () => {
      try {
        const steps = await api('POST', '/api/diagnose', formData(e.target));
        out.innerHTML = `<table><tbody>${steps.map(s => `<tr><td style="width:26px">${s.ok ? icon('check', 'ok') : icon('cross', 'bad')}</td><td><b>${esc(s.step)}</b><div>${esc(s.result)}</div>${s.hint ? `<div class="muted small">${esc(s.hint)}</div>` : ''}</td></tr>`).join('')}</tbody></table>`;
      } catch (err) { out.innerHTML = `<p class="error">${esc(err.message)}</p>`; }
    });
  };
};
async function saveDiscovery() {
  const f = formData($('#disc-form'));
  const { config } = await api('GET', '/api/config');
  Object.assign(config, f, { ranges: f.ranges.split(/[\n,]+/).map(s => s.trim()).filter(Boolean), scanIntervalMin: Number(f.scanIntervalMin) });
  await api('PUT', '/api/config', config);
}
function drawScan(s) {
  const el = $('#scan-state'); if (!el) return;
  if (!s.startedAt) { el.innerHTML = '<p class="muted">No scan has run yet.</p>'; return; }
  const p = s.total ? s.done / s.total * 100 : 0;
  el.innerHTML = `<div class="progress"><i style="width:${s.running ? p : 100}%"></i></div>
    <div class="meta" style="margin-top:10px"><span>${s.running ? 'Running' : 'Finished ' + ago(s.finishedAt)}</span><span>Scanned <b>${num(s.done)}/${num(s.total)}</b></span><span>Responding <b>${num(s.found)}</b></span><span>New <b>${num(s.new)}</b></span></div>`;
  if (s.running) setTimeout(async () => { if (state.route === 'discovery') drawScan((await api('GET', '/api/discovery')).scan); }, 2000);
}

// ---------- settings ----------
routes.settings = async () => {
  setTitle('Settings');
  const tabs = [['general', 'Monitoring'], ['credentials', 'SNMP credentials'], ['notifications', 'Notifications'], ['api', 'API & Prometheus']];
  view().innerHTML = `<div class="tabs">${tabs.map(([k, l]) => `<button class="${state.settingsTab === k ? 'on' : ''}" data-action="settings-tab" data-tab="${k}">${l}</button>`).join('')}</div><div id="settings-body"></div>`;
  await settingsTabs[state.settingsTab]();
};
const settingsTabs = {
  async general() {
    const { config: c } = await api('GET', '/api/config');
    $('#settings-body').innerHTML = `<form class="card" id="cfg-form"><h2>Polling &amp; thresholds</h2><div class="form-grid">
      ${select('Poll every', 'pollIntervalSec', c.pollIntervalSec, [[60, '1 minute'], [120, '2 minutes'], [300, '5 minutes'], [600, '10 minutes'], [900, '15 minutes'], [1800, '30 minutes'], [3600, '1 hour']])}
      ${field('Mark down after N failed polls', 'downAfter', c.downAfter, 'number', 'min="1" max="20"')}
      ${field('CPU warning above (%)', 'cpuWarnPct', c.cpuWarnPct, 'number', 'min="1" max="100"')}
      ${field('Supply low at or below (%)', 'supplyWarnPct', c.supplyWarnPct, 'number', 'min="1" max="99"')}
      ${field('Warn when supply runs out within (days)', 'forecastWarnDays', c.forecastWarnDays, 'number', 'min="1" max="90"')}
      ${field('Keep history for (days)', 'retentionDays', c.retentionDays, 'number', 'min="1" max="3650"')}
      </div><div class="row end" style="margin-top:14px"><button class="btn primary">Save</button></div></form>`;
    $('#cfg-form').onsubmit = e => { e.preventDefault(); busy(e.submitter, async () => { await saveConfig(formData(e.target)); toast('Saved'); }); };
  },
  async credentials() {
    const list = await api('GET', '/api/credentials');
    $('#settings-body').innerHTML = `<div class="card flush"><div class="card-head" style="padding:16px 18px 0"><h2>SNMP credentials</h2><span class="spacer"></span><button class="btn primary small" data-action="add-cred">${icon('plus')}Add credential</button></div>
      <p class="muted small" style="padding:0 18px">Discovery tries each credential in order and remembers the one that works per device. Secrets are stored on this server only and never sent back to the browser.</p>
      ${list.length ? `<table><thead><tr><th>Name</th><th>Version</th><th>Community / user</th><th>Auth</th><th>Privacy</th><th></th></tr></thead><tbody>${list.map(c => `<tr><td><b>${esc(c.name)}</b></td><td><span class="badge">v${esc(c.version)}</span></td>
        <td class="mono">${c.version === '3' ? esc(c.user) : esc(c.community)}</td><td>${esc(c.authProto || '—')}</td><td>${esc(c.privProto || '—')}</td>
        <td class="row end"><button class="btn small" data-action="edit-cred" data-id="${c.id}">Edit</button><button class="btn small danger" data-action="delete-cred" data-id="${c.id}" data-name="${esc(c.name)}">Delete</button></td></tr>`).join('')}</tbody></table>`
        : '<div class="empty">No credentials yet. Most printers answer SNMP v2c with community <code>public</code>; managed switches usually need SNMPv3.</div>'}</div>`;
    state.creds = list;
  },
  async notifications() {
    const { config: c } = await api('GET', '/api/config');
    $('#settings-body').innerHTML = `<form class="card" id="notify-form"><h2>Where to send alerts</h2>
      <div class="form-grid">${select('Notify for', 'notifySeverity', c.notifySeverity, [['warning', 'Warnings and critical'], ['critical', 'Critical only']])}</div>
      <h3 style="margin-top:18px">Webhook</h3>
      ${field('Webhook URL (Slack, Microsoft Teams, Mattermost, Google Chat, or your own endpoint)', 'webhook', c.webhook, 'url', 'placeholder="https://hooks.slack.com/services/…"')}
      <h3 style="margin-top:18px">Email</h3><div class="form-grid">
        ${field('SMTP server', 'smtpHost', c.smtpHost, 'text', 'placeholder="smtp.office365.com"')}
        ${field('Port (587 STARTTLS, 465 TLS, 25)', 'smtpPort', c.smtpPort, 'number')}
        ${field('Username', 'smtpUser', c.smtpUser, 'text', 'autocomplete="off"')}
        ${field('Password', 'smtpPass', c.smtpPass, 'password', 'autocomplete="new-password"')}
        ${field('From address', 'smtpFrom', c.smtpFrom, 'email')}
        ${field('Send to (comma separated)', 'smtpTo', c.smtpTo, 'text', 'placeholder="it@example.com, oncall@example.com"')}</div>
      <div class="row end" style="margin-top:14px"><button class="btn" type="button" data-action="test-notify">Send test</button><button class="btn primary">Save</button></div></form>`;
    $('#notify-form').onsubmit = e => { e.preventDefault(); busy(e.submitter, async () => { await saveConfig(formData(e.target)); toast('Saved'); }); };
  },
  async api() {
    const origin = esc(location.origin);
    $('#settings-body').innerHTML = `<div class="card"><h2>API &amp; Prometheus</h2>
      <p class="muted small">NetWatch has no login, so scripts and Prometheus call it directly. Keep it on a trusted network.</p>
      <h3 style="margin-top:16px">Prometheus scrape config</h3>
      <pre>- job_name: netwatch\n  scheme: ${esc(location.protocol.replace(':', ''))}\n  static_configs: [{ targets: ['${esc(location.host)}'] }]</pre>
      <h3>REST examples</h3><pre>curl ${origin}/api/devices\ncurl ${origin}/api/alerts?open=1\ncurl -o meters.csv ${origin}/api/export/meters.csv</pre></div>`;
  },
};
async function saveConfig(patch) {
  const { config } = await api('GET', '/api/config');
  Object.assign(config, patch);
  for (const k of ['pollIntervalSec', 'scanIntervalMin']) if (k in patch) config[k] = Number(patch[k]);
  await api('PUT', '/api/config', config);
}

function credForm(c = { version: '2c' }) {
  return `${field('Name', 'name', c.name, 'text', 'placeholder="e.g. Printers v2c"')}
    ${select('SNMP version', 'version', c.version, [['2c', 'v2c (community)'], ['1', 'v1 (community)'], ['3', 'v3 (user, secure)']])}
    <div data-v="12">${field('Community', 'community', c.community, 'password', 'autocomplete="off"')}</div>
    <div data-v="3" class="form-grid">${field('Username', 'user', c.user, 'text', 'autocomplete="off"')}
      ${select('Auth protocol', 'authProto', c.authProto || '', [['', 'None'], 'MD5', 'SHA', 'SHA224', 'SHA256', 'SHA384', 'SHA512'])}
      ${field('Auth password', 'authPass', c.authPass, 'password', 'autocomplete="new-password"')}
      ${select('Privacy protocol', 'privProto', c.privProto || '', [['', 'None'], 'DES', 'AES', 'AES192', 'AES256', 'AES192C', 'AES256C'])}
      ${field('Privacy password', 'privPass', c.privPass, 'password', 'autocomplete="new-password"')}</div>`;
}
function bindCredForm() {
  const sel = $('#modal-body [name=version]');
  const sync = () => $$('#modal-body [data-v]').forEach(el => el.hidden = !(sel.value === '3' ? el.dataset.v === '3' : el.dataset.v === '12'));
  sel.onchange = sync; sync();
}

// ---------- actions ----------
const actions = {
  theme: () => { const t = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark'; document.documentElement.dataset.theme = t; localStorage.setItem('nw-theme', t); render(true); },
  menu: () => $('#sidebar').classList.toggle('open'),
  'close-modal': closeModal,
  scan: el => busy(el, async () => {
    if ($('#disc-form')) await saveDiscovery();
    await api('POST', '/api/discovery/run');
    toast('Discovery started');
    if (state.route !== 'discovery') location.hash = '#/discovery'; else render();
  }),
  'poll-all': el => busy(el, async () => { await api('POST', '/api/poll'); toast('Polling all devices in the background'); }),
  'filter-type': el => { state.filter.type = el.dataset.type; if (state.route === 'devices') drawDevices(); },
  'filter-status': el => { state.filter.status = el.dataset.status; drawDevices(); },
  'add-device': () => modal('Add device', `${field('IP address', 'ip', '', 'text', 'required placeholder="192.168.1.50"')}${field('Name (optional)', 'name')}
      <p class="muted small">The device is polled right away using your SNMP credentials.</p>`,
    async f => { const d = await api('POST', '/api/devices', f); location.hash = '#/device/' + d.id; }, 'Add'),
  'poll-device': el => busy(el, async () => { await api('POST', `/api/devices/${el.dataset.id}/poll`); toast('Polled'); render(true); }),
  'edit-device': async el => {
    const d = state.currentDevice;
    const [{ types }, creds] = await Promise.all([api('GET', '/api/config'), api('GET', '/api/credentials')]);
    modal('Edit device', `${field('Name', 'name', d.name)}
      <div class="form-grid">${select('Type', 'type', d.type, types)}${select('SNMP credential', 'credId', d.credId, [[0, 'Auto (try all)'], ...creds.map(c => [c.id, c.name])])}</div>
      ${check('Keep this type (don\'t re-classify automatically)', 'typeLocked', d.typeLocked)}
      ${field('Location', 'location', d.location)}
      <label>Notes<textarea name="notes" style="min-height:70px;font-family:inherit">${esc(d.notes)}</textarea></label>
      ${check('Mute notifications for this device', 'muted', d.muted)}`,
      async f => { f.credId = Number(f.credId); await api('PUT', `/api/devices/${d.id}`, f); toast('Saved'); render(true); });
    $('#modal-body [name=type]').onchange = () => { $('#modal-body [name=typeLocked]').checked = true; };
  },
  'delete-device': el => modal('Delete device', `<p>Delete <b>${esc(el.dataset.name)}</b> and all its history? It will be added again by the next discovery if it is still in a scanned range.</p>`,
    async () => { await api('DELETE', `/api/devices/${el.dataset.id}`); location.hash = '#/devices'; }, 'Delete'),
  hours: el => { state.hours = Number(el.dataset.hours); render(true); },
  'if-physical': el => { state.ifPhysical = el.checked; render(true); },
  ack: el => busy(el, async () => { await api('POST', `/api/alerts/${el.dataset.id}/ack`); render(true); statusTick(); }),
  'alerts-tab': el => { state.alertsTab = el.dataset.tab; render(); },
  'settings-tab': el => { state.settingsTab = el.dataset.tab; if (state.route === 'settings') render(); else location.hash = '#/settings'; },
  'add-cred': () => { modal('Add SNMP credential', credForm(), async f => { await api('POST', '/api/credentials', f); toast('Credential added'); render(); }); bindCredForm(); },
  'edit-cred': el => {
    const c = state.creds.find(x => x.id === Number(el.dataset.id));
    modal('Edit SNMP credential', credForm(c), async f => { await api('PUT', `/api/credentials/${c.id}`, f); toast('Saved'); render(); });
    bindCredForm();
  },
  'delete-cred': el => modal('Delete credential', `<p>Delete <b>${esc(el.dataset.name)}</b>? Devices using it will try the remaining credentials.</p>`,
    async () => { await api('DELETE', `/api/credentials/${el.dataset.id}`); render(); }, 'Delete'),
  'test-notify': el => busy(el, async () => { await saveConfig(formData($('#notify-form'))); await api('POST', '/api/notify/test'); toast('Test notification sent'); }),
};

document.addEventListener('click', e => {
  const a = e.target.closest('[data-action]');
  if (a && actions[a.dataset.action] && !(a.type === 'checkbox')) {
    if (a.tagName === 'A' && a.dataset.action === 'filter-type') { state.filter.type = a.dataset.type; return; }
    e.preventDefault(); actions[a.dataset.action](a, e); return;
  }
  const sort = e.target.closest('th[data-sort]');
  if (sort) { const k = sort.dataset.sort; state.sort = { key: k, dir: state.sort.key === k ? -state.sort.dir : 1 }; drawDevices(); return; }
  const row = e.target.closest('tr[data-href]');
  if (row && !e.target.closest('a,button')) location.hash = row.dataset.href;
});
document.addEventListener('change', e => { const a = e.target.closest('input[type=checkbox][data-action]'); if (a) actions[a.dataset.action](a, e); });
document.addEventListener('keydown', e => { if (e.key === 'Escape' && !$('#modal').hidden) closeModal(); });
$('#modal-form').addEventListener('submit', async e => {
  e.preventDefault();
  if (!state.modalSubmit) return;
  const btn = $('#modal-ok'); btn.disabled = true; $('#modal-error').textContent = '';
  try { await state.modalSubmit(formData($('#modal-body'))); closeModal(); } catch (err) { $('#modal-error').textContent = err.message; } finally { btn.disabled = false; }
});
$('#search').addEventListener('input', e => {
  state.search = e.target.value.trim();
  if (state.route === 'devices') drawDevices();
  else if (state.route === 'printers') drawPrinters();
  else if (state.search) location.hash = '#/devices';
});

boot();
