'use strict';

const state = {
  csrf: '',
  username: '',
  route: 'overview',
  overview: null,
  system: null,
  ports: [],
  processes: [],
  lastFocus: null,
};

const ROUTES = {
  overview: { title: '概览', sub: '服务器运行状态一览' },
  system: { title: '系统信息', sub: '硬件、磁盘与网络接口详情' },
  network: { title: '网络诊断', sub: 'DNS、端口连通性与 HTTP / SSL 检测' },
  ports: { title: '监听端口', sub: '当前服务器监听中的 TCP 端口' },
  processes: { title: '进程管理', sub: '按 CPU 占用查看服务器进程' },
};

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

function esc(v) {
  return String(v ?? '').replace(/[&<>"']/g, (c) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[c]));
}

function fmtBytes(n) {
  n = Number(n) || 0;
  if (n < 1024) return `${n} B`;
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  let i = Math.floor(Math.log(n) / Math.log(1024));
  i = Math.min(i, units.length - 1);
  const val = n / Math.pow(1024, i);
  const digits = val >= 100 ? 0 : 1;
  return `${val.toFixed(digits)} ${units[i]}`;
}

function fmtDuration(sec) {
  let s = Math.max(0, Math.floor(Number(sec) || 0));
  const days = Math.floor(s / 86400);
  const hours = Math.floor((s % 86400) / 3600);
  const mins = Math.floor((s % 3600) / 60);
  const secs = s % 60;
  if (days > 0) return `${days} 天 ${hours} 小时`;
  if (hours > 0) return `${hours} 小时 ${mins} 分钟`;
  if (mins > 0) return `${mins} 分 ${secs} 秒`;
  return `${secs} 秒`;
}

function fmtTime(iso) {
  const d = iso instanceof Date ? iso : new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return d.toLocaleString('zh-CN', { hour12: false });
}

function fmtClock() {
  return new Date().toLocaleTimeString('zh-CN', { hour12: false });
}

function level(pct) {
  if (pct >= 90) return 'danger';
  if (pct >= 75) return 'warn';
  return 'ok';
}

function meter(pct, slim = false) {
  const v = Math.min(100, Math.max(0, Number(pct) || 0));
  return `<div class="meter${slim ? ' slim' : ''}" data-level="${level(v)}" role="presentation"><span style="width:${v.toFixed(1)}%"></span></div>`;
}

function setUpdated() {
  const el = $('#updated-at');
  if (el) el.textContent = `更新于 ${fmtClock()}`;
}

async function api(path, options = {}) {
  const method = options.method || 'GET';
  const headers = { Accept: 'application/json' };
  const init = { method, headers, credentials: 'same-origin' };
  if (options.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(options.body);
  }
  if (method !== 'GET' && state.csrf) headers['X-CSRF-Token'] = state.csrf;
  let res;
  try {
    res = await fetch(path, init);
  } catch (_) {
    throw new Error('无法连接到服务器，请检查网络或面板服务状态');
  }
  let data = null;
  try { data = await res.json(); } catch (_) { /* ignore */ }
  if (!res.ok) {
    const err = new Error((data && data.error) || `请求失败（HTTP ${res.status}）`);
    err.status = res.status;
    throw err;
  }
  return data;
}

function handleAuthError(ex) {
  if (ex && ex.status === 401) {
    showLogin('登录已过期，请重新登录');
    return true;
  }
  return false;
}

/* ---------- Toasts ---------- */

function showToast(message, kind = 'ok', duration = 4200) {
  const region = $('#toast-region');
  if (!region) return;
  const toast = document.createElement('div');
  toast.className = `toast ${kind}`;
  toast.setAttribute('role', kind === 'fail' ? 'alert' : 'status');

  const text = document.createElement('span');
  text.textContent = message;
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'toast-close';
  btn.setAttribute('aria-label', '关闭通知');
  btn.innerHTML = '<svg class="icon" aria-hidden="true"><use href="#i-x"/></svg>';
  toast.append(text, btn);

  let timer = null;
  const remove = () => {
    if (timer) clearTimeout(timer);
    const hadFocus = toast.contains(document.activeElement);
    const next = toast.nextElementSibling || toast.previousElementSibling;
    toast.remove();
    if (!region.children.length) {
      if (region.matches(':popover-open')) region.hidePopover();
      region.classList.remove('is-visible');
      if (hadFocus) {
        const target = state.lastFocus && document.contains(state.lastFocus) ? state.lastFocus : $('#main');
        if (target && target.focus) target.focus();
      }
    } else if (hadFocus && next) {
      const nb = $('.toast-close', next);
      if (nb) nb.focus();
    }
  };
  const schedule = () => {
    if (duration <= 0) return;
    if (timer) clearTimeout(timer);
    timer = setTimeout(() => {
      if (toast.matches(':focus-within')) { schedule(); return; }
      remove();
    }, duration);
  };
  btn.addEventListener('click', remove);
  toast.addEventListener('mouseenter', () => { if (timer) clearTimeout(timer); });
  toast.addEventListener('mouseleave', schedule);
  toast.addEventListener('focusin', () => { if (timer) clearTimeout(timer); });
  toast.addEventListener('focusout', schedule);

  if (!region.children.length) state.lastFocus = document.activeElement;
  region.append(toast);
  if (typeof region.showPopover === 'function') {
    try { region.showPopover(); } catch (_) { region.classList.add('is-visible'); }
  } else {
    region.classList.add('is-visible');
  }
  schedule();

  const live = $('#live');
  if (live) {
    live.textContent = '';
    setTimeout(() => { live.textContent = message; }, 30);
  }
  if (typeof window.ariaNotify === 'function') {
    try { window.ariaNotify(message); } catch (_) { /* ignore */ }
  }
}

/* ---------- Clipboard ---------- */

async function copyText(text) {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch (_) { /* fall through */ }
  const ta = document.createElement('textarea');
  ta.value = text;
  ta.setAttribute('readonly', '');
  ta.style.position = 'fixed';
  ta.style.top = '-1000px';
  ta.style.opacity = '0';
  document.body.append(ta);
  ta.select();
  let ok = false;
  try { ok = document.execCommand('copy'); } catch (_) { ok = false; }
  ta.remove();
  return ok;
}

/* ---------- Auth views ---------- */

function showLogin(message) {
  state.csrf = '';
  state.username = '';
  state.overview = null;
  state.system = null;
  state.ports = [];
  state.processes = [];
  $('#app-view').hidden = true;
  $('#login-view').hidden = false;
  document.title = '登录 · Miyuku Toolbox';
  const err = $('#login-error');
  if (message) {
    err.textContent = message;
    err.hidden = false;
  } else {
    err.hidden = true;
    err.textContent = '';
  }
  const pwd = $('#password');
  if (pwd) {
    pwd.value = '';
    pwd.type = 'password';
    updatePasswordToggle(false);
  }
  const app = $('#toast-region');
  if (app) {
    app.innerHTML = '';
    if (app.matches(':popover-open')) app.hidePopover();
    app.classList.remove('is-visible');
  }
  setTimeout(() => {
    const el = (message && $('#password')) || $('#password');
    if (el) el.focus();
  }, 30);
}

function showApp() {
  $('#login-view').hidden = true;
  $('#app-view').hidden = false;
  if (!location.hash || !location.hash.startsWith('#/')) {
    history.replaceState(null, '', '#/overview');
  }
  routeFromHash();
}

function updatePasswordToggle(shown) {
  const btn = $('#toggle-password');
  if (!btn) return;
  btn.setAttribute('aria-pressed', String(shown));
  btn.setAttribute('aria-label', shown ? '隐藏密码' : '显示密码');
  btn.title = shown ? '隐藏密码' : '显示密码';
  const use = $('#eye-use');
  if (use) use.setAttribute('href', shown ? '#i-eye-off' : '#i-eye');
}

async function onLoginSubmit(event) {
  event.preventDefault();
  const form = $('#login-form');
  const err = $('#login-error');
  if (!form.checkValidity()) {
    form.reportValidity();
    return;
  }
  const btn = $('#login-submit');
  btn.disabled = true;
  btn.textContent = '正在登录…';
  try {
    const data = await api('/api/login', {
      method: 'POST',
      body: { password: $('#password').value },
    });
    state.csrf = data.csrf;
    state.username = data.username;
    err.hidden = true;
    $('#password').value = '';
    showApp();
    showToast('登录成功', 'ok', 2400);
  } catch (ex) {
    err.textContent = ex.message;
    err.hidden = false;
    $('#password').select();
  } finally {
    btn.disabled = false;
    btn.textContent = '登录面板';
  }
}

async function onLogout() {
  try {
    await api('/api/logout', { method: 'POST', body: {} });
  } catch (ex) {
    if (!ex.status || ex.status !== 401) {
      showToast(ex.message, 'fail');
      return;
    }
  }
  showLogin();
}

/* ---------- Routing ---------- */

function routeFromHash() {
  if ($('#app-view').hidden) return;
  const raw = location.hash.replace(/^#\/?/, '').split('?')[0];
  const route = ROUTES[raw] ? raw : 'overview';
  state.route = route;
  $$('.view').forEach((v) => { v.hidden = v.dataset.view !== route; });
  $$('.nav-item').forEach((a) => {
    if (a.dataset.route === route) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  });
  const meta = ROUTES[route];
  $('#page-title').textContent = meta.title;
  $('#page-sub').textContent = meta.sub;
  document.title = `${meta.title} · Miyuku Toolbox`;
  loadRoute(route);
}

function loadRoute(route) {
  switch (route) {
    case 'overview': loadOverview(); break;
    case 'system': loadSystem(); break;
    case 'ports': loadPorts(); break;
    case 'processes': loadProcesses(); break;
    case 'network': break;
    default: break;
  }
}

function setSectionBusy(sel, busy) {
  const el = $(sel);
  if (!el) return;
  if (busy) el.setAttribute('aria-busy', 'true');
  else el.removeAttribute('aria-busy');
}

async function loadOverview() {
  const host = $('#overview-stats');
  if (!state.overview && host) {
    host.innerHTML = '<div class="card"><div class="result-loading"><span class="spinner" aria-hidden="true"></span>正在读取系统状态…</div></div>';
  }
  setSectionBusy('#overview-stats', true);
  try {
    const data = await api('/api/overview');
    state.overview = data;
    renderOverview(data);
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (state.route === 'overview') {
      $('#overview-stats').innerHTML = `<div class="card"><div class="result-banner fail">${esc(ex.message)}</div></div>`;
      $('#overview-info').innerHTML = '';
      $('#overview-disks').innerHTML = '';
    }
    showToast(ex.message, 'fail');
  } finally {
    setSectionBusy('#overview-stats', false);
  }
}

async function loadSystem() {
  setSectionBusy('#system-cards', true);
  if (!state.system) {
    $('#system-cards').innerHTML = '<div class="card"><div class="result-loading"><span class="spinner" aria-hidden="true"></span>正在读取系统信息…</div></div>';
  }
  try {
    const data = await api('/api/system');
    state.system = data;
    renderSystem(data);
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (state.route === 'system') {
      $('#system-cards').innerHTML = `<div class="card"><div class="result-banner fail">${esc(ex.message)}</div></div>`;
      $('#system-disks').innerHTML = '';
      $('#system-ifaces').innerHTML = '';
    }
    showToast(ex.message, 'fail');
  } finally {
    setSectionBusy('#system-cards', false);
  }
}

async function loadPorts() {
  const body = $('#ports-body');
  if (!state.ports.length && body) {
    body.innerHTML = '<tr><td colspan="5" class="empty-row">正在读取监听端口…</td></tr>';
  }
  setSectionBusy('#ports-body', true);
  try {
    const data = await api('/api/ports');
    state.ports = Array.isArray(data.ports) ? data.ports : [];
    renderPorts();
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (state.route === 'ports') {
      $('#ports-body').innerHTML = `<tr><td colspan="5" class="empty-row">${esc(ex.message)}</td></tr>`;
      $('#ports-summary').textContent = '读取失败';
    }
    showToast(ex.message, 'fail');
  } finally {
    setSectionBusy('#ports-body', false);
  }
}

async function loadProcesses() {
  const body = $('#processes-body');
  if (!state.processes.length && body) {
    body.innerHTML = '<tr><td colspan="6" class="empty-row">正在采样进程列表（约 250ms）…</td></tr>';
  }
  setSectionBusy('#processes-body', true);
  try {
    const data = await api('/api/processes');
    state.processes = Array.isArray(data.processes) ? data.processes : [];
    state.processTotal = data.total || state.processes.length;
    renderProcesses();
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (state.route === 'processes') {
      $('#processes-body').innerHTML = `<tr><td colspan="6" class="empty-row">${esc(ex.message)}</td></tr>`;
      $('#processes-summary').textContent = '读取失败';
    }
    showToast(ex.message, 'fail');
  } finally {
    setSectionBusy('#processes-body', false);
  }
}

async function refreshCurrent() {
  const btn = $('#refresh-btn');
  btn.disabled = true;
  try {
    switch (state.route) {
      case 'overview': await loadOverview(); break;
      case 'system': await loadSystem(); break;
      case 'ports': await loadPorts(); break;
      case 'processes': await loadProcesses(); break;
      case 'network': showToast('网络诊断请输入目标后手动执行', 'ok', 2400); break;
      default: break;
    }
  } finally {
    btn.disabled = false;
  }
}

/* ---------- Overview ---------- */

function statCard({ icon, label, value, unit = '', sub = '', pct = null, textMode = false }) {
  const meterHtml = pct === null || pct === undefined ? '' : meter(pct);
  return `<article class="stat-card">
    <div class="stat-head">
      <span class="stat-label">${esc(label)}</span>
      <span class="stat-icon" aria-hidden="true"><svg class="icon"><use href="#${icon}"/></svg></span>
    </div>
    <p class="stat-value${textMode ? ' is-text' : ''}">${esc(value)}${unit ? `<small>${esc(unit)}</small>` : ''}</p>
    <p class="stat-sub">${esc(sub)}</p>
    ${meterHtml}
  </article>`;
}

function renderOverview(d) {
  $('#side-host').textContent = d.hostname || '服务器';
  const mem = d.memory || {};
  const disks = Array.isArray(d.disks) ? d.disks : [];
  const rootDisk = disks[0];
  const cpu = d.cpu || {};
  const ips = Array.isArray(d.ips) && d.ips.length ? d.ips.join(', ') : '未检测到';

  $('#overview-stats').innerHTML = [
    statCard({
      icon: 'i-cpu', label: 'CPU 使用率',
      value: (Number(cpu.usage_percent) || 0).toFixed(1), unit: '%',
      sub: `${cpu.cores || 0} 核 · 负载 ${(Number(cpu.load1) || 0).toFixed(2)} / ${(Number(cpu.load5) || 0).toFixed(2)} / ${(Number(cpu.load15) || 0).toFixed(2)}`,
      pct: Number(cpu.usage_percent) || 0,
    }),
    statCard({
      icon: 'i-mem', label: '内存使用',
      value: fmtBytes(mem.used), unit: '',
      sub: `共 ${fmtBytes(mem.total)} · 可用 ${fmtBytes(mem.available)}`,
      pct: Number(mem.percent) || 0,
    }),
    rootDisk ? statCard({
      icon: 'i-disk', label: `根目录 ${rootDisk.mount}`,
      value: (Number(rootDisk.percent) || 0).toFixed(1), unit: '%',
      sub: `${fmtBytes(rootDisk.used)} / ${fmtBytes(rootDisk.total)}`,
      pct: Number(rootDisk.percent) || 0,
    }) : statCard({ icon: 'i-disk', label: '磁盘', value: '—', sub: '未检测到磁盘信息' }),
    statCard({
      icon: 'i-clock', label: '运行时间',
      value: fmtDuration(d.uptime_seconds),
      sub: `启动于 ${fmtTime(new Date((d.boot_time || 0) * 1000))}`,
      textMode: true,
    }),
  ].join('');

  const infoRows = [
    ['主机名', d.hostname || '—'],
    ['操作系统', d.os || '—'],
    ['内核版本', d.kernel || '—'],
    ['架构', d.arch || '—'],
    ['IP 地址', ips],
    ['面板端口', d.panel ? String(d.panel.port) : '—'],
    ['面板版本', d.panel ? `v${d.panel.version}` : '—'],
  ];
  $('#overview-info').innerHTML = infoRows.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join('');

  $('#overview-disk-count').textContent = `${disks.length} 个挂载点`;
  $('#overview-disks').innerHTML = disks.length
    ? disks.map((disk) => `<tr>
        <td class="mono">${esc(disk.mount)}</td>
        <td class="mono">${esc(disk.device)}</td>
        <td>${esc(disk.fstype)}</td>
        <td class="num">${fmtBytes(disk.used)} / ${fmtBytes(disk.total)}</td>
        <td><div class="progress-cell">${meter(disk.percent, true)}<span>${(Number(disk.percent) || 0).toFixed(1)}%</span></div></td>
      </tr>`).join('')
    : '<tr><td colspan="5" class="empty-row">未检测到挂载的磁盘</td></tr>';
}

/* ---------- System ---------- */

function infoCard(title, tag, rows) {
  const body = rows.map(([k, v]) => `<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join('');
  return `<article class="card">
    <header class="card-head"><h3>${esc(title)}</h3><span class="card-tag">${esc(tag)}</span></header>
    <dl class="info-list">${body}</dl>
  </article>`;
}

function renderSystem(d) {
  const cpu = d.cpu || {};
  const mem = d.memory || {};
  const nss = Array.isArray(d.nameservers) && d.nameservers.length ? d.nameservers.join(', ') : '—';
  $('#system-cards').innerHTML = [
    infoCard('系统', 'OS', [
      ['主机名', d.hostname || '—'],
      ['操作系统', d.os || '—'],
      ['内核', d.kernel || '—'],
      ['架构', d.arch || '—'],
      ['运行时间', fmtDuration(d.uptime_seconds)],
      ['启动时间', fmtTime(new Date((d.boot_time || 0) * 1000))],
    ]),
    infoCard('处理器', `${cpu.cores || 0} 核`, [
      ['型号', cpu.model || '—'],
      ['当前使用率', `${(Number(cpu.usage_percent) || 0).toFixed(1)}%`],
      ['1 分钟负载', (Number(cpu.load1) || 0).toFixed(2)],
      ['5 分钟负载', (Number(cpu.load5) || 0).toFixed(2)],
      ['15 分钟负载', (Number(cpu.load15) || 0).toFixed(2)],
    ]),
    infoCard('内存', `${(Number(mem.percent) || 0).toFixed(1)}%`, [
      ['物理内存', fmtBytes(mem.total)],
      ['已使用', fmtBytes(mem.used)],
      ['可用', fmtBytes(mem.available)],
      ['Swap 总量', fmtBytes(mem.swap_total)],
      ['Swap 已用', fmtBytes(mem.swap_used)],
      ['DNS 服务器', nss],
    ]),
  ].join('');

  const disks = Array.isArray(d.disks) ? d.disks : [];
  $('#system-disks').innerHTML = disks.length
    ? disks.map((disk) => `<tr>
        <td class="mono">${esc(disk.mount)}</td>
        <td class="mono">${esc(disk.device)}</td>
        <td>${esc(disk.fstype)}</td>
        <td class="num">${fmtBytes(disk.used)}</td>
        <td class="num">${fmtBytes(disk.free)}</td>
        <td class="num">${fmtBytes(disk.total)}</td>
        <td><div class="progress-cell">${meter(disk.percent, true)}<span>${(Number(disk.percent) || 0).toFixed(1)}%</span></div></td>
      </tr>`).join('')
    : '<tr><td colspan="7" class="empty-row">未检测到挂载的磁盘</td></tr>';

  const ifaces = Array.isArray(d.interfaces) ? d.interfaces : [];
  $('#system-ifaces').innerHTML = ifaces.length
    ? ifaces.map((iface) => {
        const addrs = Array.isArray(iface.addrs) && iface.addrs.length
          ? iface.addrs.map((a) => `<div class="mono">${esc(a)}</div>`).join('')
          : '<span class="muted">无地址</span>';
        return `<tr>
          <td><strong>${esc(iface.name)}</strong></td>
          <td>${iface.up ? '<span class="badge badge-ok">在线</span>' : '<span class="badge">离线</span>'}</td>
          <td class="mono">${esc(iface.mac || '—')}</td>
          <td class="num">${esc(iface.mtu)}</td>
          <td>${addrs}</td>
        </tr>`;
      }).join('')
    : '<tr><td colspan="5" class="empty-row">未检测到网络接口</td></tr>';
}

/* ---------- Ports ---------- */

function renderPorts() {
  const q = ($('#ports-filter')?.value || '').trim().toLowerCase();
  const all = state.ports || [];
  const rows = q ? all.filter((p) => `${p.proto} ${p.address} ${p.port} ${p.pid} ${p.process}`.toLowerCase().includes(q)) : all;
  $('#ports-summary').textContent = q
    ? `共 ${all.length} 个监听端口，匹配 ${rows.length} 个`
    : `共 ${all.length} 个监听端口`;
  $('#ports-body').innerHTML = rows.length
    ? rows.map((p) => `<tr>
        <td><span class="badge">${esc(p.proto)}</span></td>
        <td class="mono">${esc(p.address)}</td>
        <td class="num mono">${esc(p.port)}</td>
        <td class="num">${p.pid ? esc(p.pid) : '—'}</td>
        <td>${esc(p.process || '未知')}</td>
      </tr>`).join('')
    : `<tr><td colspan="5" class="empty-row">${all.length ? '没有匹配的监听端口' : '没有发现监听中的 TCP 端口'}</td></tr>`;
}

/* ---------- Processes ---------- */

function renderProcesses() {
  const q = ($('#processes-filter')?.value || '').trim().toLowerCase();
  const all = state.processes || [];
  const rows = q ? all.filter((p) => `${p.pid} ${p.name} ${p.user} ${p.state}`.toLowerCase().includes(q)) : all;
  $('#processes-summary').textContent = q
    ? `共 ${state.processTotal || all.length} 个进程，匹配 ${rows.length} 个`
    : `共 ${state.processTotal || all.length} 个进程 · 显示 CPU 占用前 ${all.length} 个（采样 250ms）`;
  $('#processes-body').innerHTML = rows.length
    ? rows.map((p) => {
        let stateClass = '';
        if (p.state === '运行') stateClass = 'badge-ok';
        else if (p.state === '僵尸') stateClass = 'badge-danger';
        const cpuVal = Number(p.cpu_percent) || 0;
        return `<tr>
          <td class="num mono">${esc(p.pid)}</td>
          <td><strong>${esc(p.name)}</strong></td>
          <td>${esc(p.user)}</td>
          <td><span class="badge ${stateClass}">${esc(p.state)}</span></td>
          <td class="num"><span class="badge ${cpuVal >= 50 ? 'badge-warn' : ''}">${cpuVal.toFixed(1)}%</span></td>
          <td class="num">${fmtBytes(p.rss)}</td>
        </tr>`;
      }).join('')
    : `<tr><td colspan="6" class="empty-row">${all.length ? '没有匹配的进程' : '未读取到进程信息'}</td></tr>`;
}

/* ---------- Network tools ---------- */

function setResult(sel, html) {
  const el = $(sel);
  if (el) el.innerHTML = html;
}

function loadingHtml(text) {
  return `<div class="result-loading"><span class="spinner" aria-hidden="true"></span>${esc(text)}</div>`;
}

function errorHtml(title, message, meta = '') {
  return `<div class="result-banner fail"><svg class="icon" aria-hidden="true"><use href="#i-x"/></svg>${esc(title)}</div>
    <p class="result-meta">${esc(message)}</p>${meta}`;
}

function metaItem(label, value) {
  return `<span>${esc(label)} <strong>${esc(value)}</strong></span>`;
}

async function onDNSSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  if (!form.checkValidity()) { form.reportValidity(); return; }
  const btn = $('button[type="submit"]', form);
  const host = $('#dns-host').value.trim();
  const type = $('#dns-type').value;
  btn.disabled = true;
  setResult('#dns-result', loadingHtml('正在查询 DNS 记录…'));
  try {
    const data = await api('/api/tools/dns', { method: 'POST', body: { host, type } });
    if (!data.ok) {
      setResult('#dns-result', errorHtml('查询失败', data.error || '未查询到记录', `<p class="result-meta">${metaItem('域名', host)}${metaItem('类型', type)}${metaItem('耗时', `${Number(data.duration_ms || 0).toFixed(1)} ms`)}</p>`));
      return;
    }
    const records = Array.isArray(data.records) ? data.records : [];
    const list = records.length
      ? `<ul class="record-list">${records.map((r) => `<li>${esc(r)}</li>`).join('')}</ul>`
      : '<p class="result-meta">没有查询到对应记录。</p>';
    setResult('#dns-result', `
      <div class="result-banner ok"><svg class="icon" aria-hidden="true"><use href="#i-check"/></svg>查询成功 · ${records.length} 条记录</div>
      <p class="result-meta">${metaItem('域名', data.host)}${metaItem('类型', data.type)}${metaItem('耗时', `${Number(data.duration_ms || 0).toFixed(1)} ms`)}</p>
      ${list}`);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    setResult('#dns-result', errorHtml('查询失败', ex.message));
    showToast(ex.message, 'fail');
  } finally {
    btn.disabled = false;
  }
}

async function onTCPSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  if (!form.checkValidity()) { form.reportValidity(); return; }
  const btn = $('button[type="submit"]', form);
  const host = $('#tcp-host').value.trim();
  const port = parseInt($('#tcp-port').value, 10);
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    showToast('端口必须在 1-65535 之间', 'fail');
    $('#tcp-port').focus();
    return;
  }
  btn.disabled = true;
  setResult('#tcp-result', loadingHtml('正在检测端口连通性…'));
  try {
    const data = await api('/api/tools/tcp', { method: 'POST', body: { host, port, timeout_ms: 3000 } });
    const ms = `${Number(data.duration_ms || 0).toFixed(1)} ms`;
    if (data.ok) {
      setResult('#tcp-result', `
        <div class="result-banner ok"><svg class="icon" aria-hidden="true"><use href="#i-check"/></svg>端口连通</div>
        <div class="result-grid">
          <dl class="mini-stat"><dt>目标</dt><dd class="mono">${esc(data.address)}</dd></dl>
          <dl class="mini-stat"><dt>耗时</dt><dd>${esc(ms)}</dd></dl>
          <dl class="mini-stat"><dt>远端地址</dt><dd class="mono">${esc(data.remote || '—')}</dd></dl>
        </div>`);
    } else {
      setResult('#tcp-result', `
        <div class="result-banner fail"><svg class="icon" aria-hidden="true"><use href="#i-x"/></svg>无法连接</div>
        <p class="result-meta">${metaItem('目标', data.address || `${host}:${port}`)}${metaItem('耗时', ms)}</p>
        <p class="result-meta">${esc(data.error || '连接失败')}</p>`);
    }
  } catch (ex) {
    if (handleAuthError(ex)) return;
    setResult('#tcp-result', errorHtml('检测失败', ex.message));
    showToast(ex.message, 'fail');
  } finally {
    btn.disabled = false;
  }
}

function statusClass(code) {
  if (code >= 500) return 'fail';
  if (code >= 400) return 'warn';
  return 'ok';
}

async function onHTTPSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  if (!form.checkValidity()) { form.reportValidity(); return; }
  const btn = $('button[type="submit"]', form);
  const url = $('#http-url').value.trim();
  btn.disabled = true;
  setResult('#http-result', loadingHtml('正在检测站点与 SSL 证书…'));
  try {
    const data = await api('/api/tools/http', { method: 'POST', body: { url } });
    const ms = `${Number(data.duration_ms || 0).toFixed(1)} ms`;
    if (!data.ok) {
      setResult('#http-result', `
        <div class="result-banner fail"><svg class="icon" aria-hidden="true"><use href="#i-x"/></svg>检测失败</div>
        <p class="result-meta">${metaItem('URL', data.url || url)}${metaItem('耗时', ms)}</p>
        <p class="result-meta">${esc(data.error || '请求失败')}</p>`);
      return;
    }
    const cls = statusClass(Number(data.status_code) || 0);
    const icon = cls === 'fail' ? 'i-x' : 'i-check';
    let html = `
      <div class="result-banner ${cls}"><svg class="icon" aria-hidden="true"><use href="#${icon}"/></svg>${esc(data.status || `HTTP ${data.status_code}`)}</div>
      <div class="result-grid">
        <dl class="mini-stat"><dt>状态码</dt><dd>${esc(data.status_code)}</dd></dl>
        <dl class="mini-stat"><dt>总耗时</dt><dd>${esc(ms)}</dd></dl>
        <dl class="mini-stat"><dt>远程 IP</dt><dd class="mono">${esc(data.remote_ip || '—')}</dd></dl>
        <dl class="mini-stat"><dt>HTTP 版本</dt><dd>${esc(data.http_version || '—')}</dd></dl>
        <dl class="mini-stat"><dt>最终地址</dt><dd class="mono">${esc(data.final_url || data.url || '—')}</dd></dl>
      </div>`;

    if (data.tls) {
      const t = data.tls;
      const days = Number(t.days_left) || 0;
      const daysClass = days <= 0 ? 'badge-danger' : days <= 30 ? 'badge-warn' : 'badge-ok';
      const names = Array.isArray(t.dns_names) && t.dns_names.length ? t.dns_names.join(', ') : '—';
      html += `<h4>SSL 证书</h4>
        <div class="result-grid">
          <dl class="mini-stat"><dt>剩余有效期</dt><dd><span class="badge ${daysClass}">${days} 天</span></dd></dl>
          <dl class="mini-stat"><dt>TLS 版本</dt><dd>${esc(t.version)}</dd></dl>
          <dl class="mini-stat"><dt>加密套件</dt><dd class="mono">${esc(t.cipher)}</dd></dl>
          <dl class="mini-stat"><dt>证书主体</dt><dd>${esc(t.subject)}</dd></dl>
          <dl class="mini-stat"><dt>颁发者</dt><dd>${esc(t.issuer)}</dd></dl>
          <dl class="mini-stat"><dt>到期时间</dt><dd>${esc(fmtTime(t.not_after))}</dd></dl>
          <dl class="mini-stat"><dt>生效时间</dt><dd>${esc(fmtTime(t.not_before))}</dd></dl>
          <dl class="mini-stat"><dt>覆盖域名</dt><dd class="mono">${esc(names)}</dd></dl>
          <dl class="mini-stat"><dt>序列号</dt><dd class="mono">${esc(t.serial || '—')}</dd></dl>
        </div>`;
    }

    const headers = data.headers || {};
    const keys = Object.keys(headers).sort();
    if (keys.length) {
      html += `<h4>响应头（${keys.length}）</h4>
        <div class="table-wrap" role="region" aria-label="HTTP 响应头" tabindex="0">
          <table>
            <thead><tr><th scope="col">名称</th><th scope="col">值</th></tr></thead>
            <tbody>${keys.map((k) => `<tr><td class="mono">${esc(k)}</td><td class="mono">${esc(headers[k])}</td></tr>`).join('')}</tbody>
          </table>
        </div>`;
    }
    setResult('#http-result', html);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    setResult('#http-result', errorHtml('检测失败', ex.message));
    showToast(ex.message, 'fail');
  } finally {
    btn.disabled = false;
  }
}

/* ---------- Events ---------- */

function bindEvents() {
  $('#login-form').addEventListener('submit', onLoginSubmit);

  $('#toggle-password').addEventListener('click', () => {
    const input = $('#password');
    const show = input.type === 'password';
    input.type = show ? 'text' : 'password';
    updatePasswordToggle(show);
    input.focus();
  });

  $('#logout-btn').addEventListener('click', onLogout);
  $('#refresh-btn').addEventListener('click', refreshCurrent);
  window.addEventListener('hashchange', () => {
    if (!$('#app-view').hidden) routeFromHash();
  });

  $('#skip-link').addEventListener('click', () => {
    const main = $('#main');
    if (main) main.focus();
  });

  $$('.quick-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      const route = btn.dataset.goto;
      const focusId = btn.dataset.focus;
      location.hash = `#/${route}`;
      if (state.route === route) routeFromHash();
      if (focusId) {
        setTimeout(() => {
          const el = document.getElementById(focusId);
          if (el) {
            el.scrollIntoView({ block: 'center', behavior: 'smooth' });
            el.focus({ preventScroll: true });
          }
        }, 80);
      }
    });
  });

  $('#copy-install').addEventListener('click', async () => {
    const cmd = $('#install-cmd').textContent.trim();
    const ok = await copyText(cmd);
    if (ok) showToast('安装命令已复制', 'ok', 2400);
    else showToast('复制失败，请手动选择文本复制', 'fail');
  });

  $('#dns-form').addEventListener('submit', onDNSSubmit);
  $('#tcp-form').addEventListener('submit', onTCPSubmit);
  $('#http-form').addEventListener('submit', onHTTPSubmit);

  $('#ports-filter').addEventListener('input', renderPorts);
  $('#processes-filter').addEventListener('input', renderProcesses);
}

async function init() {
  bindEvents();
  try {
    const data = await api('/api/session');
    if (data.authenticated) {
      state.csrf = data.csrf;
      state.username = data.username;
      showApp();
    } else {
      showLogin();
    }
  } catch (_) {
    showLogin();
  }
}

document.addEventListener('DOMContentLoaded', init);