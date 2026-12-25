'use strict';

const state = {
  csrf: '',
  username: '',
  route: 'overview',
  overview: null,
  system: null,
  ports: [],
  processes: [],
  panelPid: 0,
  lastFocus: null,
  checkup: null,
  firewall: null,
  toolsTab: 'disk',
  services: [],
  updateData: null,
  monitor: {
    es: null,
    paused: false,
    active: false,
    last: null,
    maxPoints: 90,
    history: { cpu: [], mem: [], disk: [], rx: [], tx: [] },
  },
  files: {
    path: '/',
    parent: '',
    entries: [],
    hidden: false,
    truncated: false,
    filter: '',
    editingPath: '',
    previewPath: '',
    promptResolve: null,
  },
  docker: { data: null, logsId: '', logsName: '' },
  tasks: { list: [], cron: null, runningId: '', logsId: '', logsName: '' },
  ssh: {
    ws: null,
    term: null,
    fit: null,
    connected: false,
    connecting: false,
    manualClose: false,
    info: null,
    opened: false,
    resizeTimer: null,
  },
};

const ROUTES = {
  overview: { title: '概览', sub: '服务器运行状态一览' },
  monitor: { title: '实时监控', sub: 'CPU、内存、网络与磁盘曲线每秒刷新' },
  system: { title: '系统信息', sub: '硬件、磁盘与网络接口详情' },
  files: { title: '文件管理', sub: '浏览目录、Monaco 在线编辑、上传下载与修改权限' },
  docker: { title: 'Docker 容器', sub: '管理容器启停、日志、镜像拉取与清理' },
  tasks: { title: '计划任务', sub: '按 cron 表达式定时执行 Shell 命令并保留日志' },
  checkup: { title: '系统巡检', sub: '自动评分并列出需要关注的问题' },
  firewall: { title: '防火墙放行', sub: '自动放行本机端口，并定位面板与云厂商放行位置' },
  network: { title: '网络诊断', sub: 'DNS、端口连通性、HTTP / SSL 与测速' },
  ports: { title: '监听端口', sub: '当前服务器监听中的 TCP 端口' },
  processes: { title: '进程管理', sub: '查看进程、结束进程并后台启动新进程' },
  ssh: { title: 'SSH 终端', sub: '浏览器内直接操作服务器 Shell' },
  tools: { title: '运维工具', sub: '磁盘、服务、日志、SSH 审计、建站环境、初始化与备份' },
  update: { title: '系统更新', sub: '检查 GitHub Release 并管理自动更新' },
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
  let timer = null;
  if (options.timeout) {
    const ctrl = new AbortController();
    init.signal = ctrl.signal;
    timer = setTimeout(() => ctrl.abort(), options.timeout);
  }
  try {
    let res;
    try {
      res = await fetch(path, init);
    } catch (err) {
      if (err && err.name === 'AbortError') throw new Error('请求超时，请稍后重试');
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
  } finally {
    if (timer) clearTimeout(timer);
  }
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
  disconnectSSH(true);
  stopMonitor();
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
  disconnectSSH(true);
  stopMonitor();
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
  const prevRoute = state.route;
  state.route = route;
  if (prevRoute === 'ssh' && route !== 'ssh') disconnectSSH(true);
  if (prevRoute === 'monitor' && route !== 'monitor') stopMonitor();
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
    case 'monitor': startMonitor(); break;
    case 'system': loadSystem(); break;
    case 'files': loadFiles(state.files.path || '/'); break;
    case 'docker': loadDocker(); break;
    case 'tasks': loadTasks(); break;
    case 'checkup': loadCheckup(); break;
    case 'firewall': loadFirewall(); break;
    case 'ports': loadPorts(); break;
    case 'processes': loadProcesses(); break;
    case 'ssh': loadSSHInfo(); break;
    case 'tools': switchToolTab(state.toolsTab || 'disk'); break;
    case 'update': loadUpdate(); break;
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
    body.innerHTML = '<tr><td colspan="7" class="empty-row">正在采样进程列表（约 250ms）…</td></tr>';
  }
  setSectionBusy('#processes-body', true);
  try {
    const data = await api('/api/processes');
    state.processes = Array.isArray(data.processes) ? data.processes : [];
    state.processTotal = data.total || state.processes.length;
    state.panelPid = Number(data.panel_pid) || 0;
    renderProcesses();
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (state.route === 'processes') {
      $('#processes-body').innerHTML = `<tr><td colspan="7" class="empty-row">${esc(ex.message)}</td></tr>`;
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
      case 'monitor': startMonitor(); break;
      case 'system': await loadSystem(); break;
      case 'files': await loadFiles(state.files.path || '/'); break;
      case 'docker': await loadDocker(); break;
      case 'tasks': await loadTasks(); break;
      case 'checkup': await loadCheckup(); break;
      case 'firewall': await loadFirewall(); break;
      case 'ports': await loadPorts(); break;
      case 'processes': await loadProcesses(); break;
      case 'ssh': await loadSSHInfo(); break;
      case 'tools': switchToolTab(state.toolsTab || 'disk'); break;
      case 'update': await loadUpdate(); break;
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
  const total = state.processTotal || all.length;
  const hiddenCount = Math.max(0, total - all.length);
  $('#processes-summary').textContent = q
    ? `共 ${total} 个进程，筛选匹配 ${rows.length} 个`
    : `共 ${total} 个进程${hiddenCount ? ` · 显示 CPU 占用前 ${all.length} 个` : ''}（采样 250ms）`;
  $('#processes-body').innerHTML = rows.length
    ? rows.map((p) => {
        let stateClass = '';
        if (p.state === '运行') stateClass = 'badge-ok';
        else if (p.state === '僵尸') stateClass = 'badge-danger';
        const cpuVal = Number(p.cpu_percent) || 0;
        const pid = esc(p.pid);
        const name = esc(p.name);
        const user = esc(p.user);
        const state = esc(p.state);
        const isInit = Number(p.pid) === 1;
        const isPanel = state.panelPid && Number(p.pid) === state.panelPid;
        const protectedReason = isInit ? '系统 init 进程，禁止结束' : isPanel ? '面板服务进程，不能在此结束' : '';
        const action = protectedReason
          ? `<button type="button" class="btn btn-outline btn-sm proc-kill-btn" disabled title="${protectedReason}" aria-label="${protectedReason}">结束</button>`
          : `<button type="button" class="btn btn-outline btn-sm proc-kill-btn" data-pid="${pid}" data-name="${name}" data-user="${user}" data-state="${state}" aria-label="结束进程 ${name}，PID ${pid}">结束</button>`;
        return `<tr>
          <td class="num mono">${pid}</td>
          <td><strong>${name}</strong></td>
          <td>${user}</td>
          <td><span class="badge ${stateClass}">${state}</span></td>
          <td class="num"><span class="badge ${cpuVal >= 50 ? 'badge-warn' : ''}">${cpuVal.toFixed(1)}%</span></td>
          <td class="num">${fmtBytes(p.rss)}</td>
          <td class="proc-actions-cell">${action}</td>
        </tr>`;
      }).join('')
    : `<tr><td colspan="7" class="empty-row">${all.length ? '没有匹配的进程' : '未读取到进程信息'}</td></tr>`;
}

function setProcessResult(kind, html) {
  const el = $('#processes-result');
  if (!el) return;
  if (!html) {
    el.hidden = true;
    el.innerHTML = '';
    return;
  }
  el.hidden = false;
  el.innerHTML = `<div class="result-banner ${kind}">${html}</div>`;
}

function closeDialog(id) {
  const dialog = $(id);
  if (dialog && dialog.open) dialog.close();
}

function showFormError(id, message) {
  const el = $(id);
  if (!el) return;
  el.textContent = message;
  el.hidden = !message;
}

function onProcessesBodyClick(event) {
  const btn = event.target.closest('.proc-kill-btn');
  if (!btn) return;
  const dialog = $('#process-kill-dialog');
  const form = $('#process-kill-form');
  const desc = `将结束进程 ${btn.dataset.name || '未知'}（PID ${btn.dataset.pid}，用户 ${btn.dataset.user || '—'}，状态 ${btn.dataset.state || '—'}）。`;
  form.dataset.pid = btn.dataset.pid || '';
  $('#process-kill-desc').textContent = desc;
  const radio = form.querySelector('input[name="proc-signal"][value="TERM"]');
  if (radio) radio.checked = true;
  showFormError('#process-kill-error', '');
  const submit = $('#process-kill-submit');
  submit.disabled = false;
  submit.textContent = '确认结束';
  if (dialog && typeof dialog.showModal === 'function') {
    dialog.showModal();
  } else if (window.confirm(desc)) {
    api('/api/processes/kill', { method: 'POST', body: { pid: Number(btn.dataset.pid), signal: 'TERM' } })
      .then((res) => {
        setProcessResult('ok', `<strong>已结束</strong> ${esc(res.message)}`);
        showToast(res.message, 'ok');
        loadProcesses();
      })
      .catch((ex) => showToast(ex.message, 'fail'));
  }
}

async function onProcessKillSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const pid = Number(form.dataset.pid);
  const picked = form.querySelector('input[name="proc-signal"]:checked');
  const signal = picked ? picked.value : 'TERM';
  if (!Number.isInteger(pid) || pid <= 0) {
    showFormError('#process-kill-error', '进程 PID 无效，请刷新列表后重试');
    return;
  }
  showFormError('#process-kill-error', '');
  const submit = $('#process-kill-submit');
  submit.disabled = true;
  submit.textContent = '正在结束…';
  try {
    const res = await api('/api/processes/kill', { method: 'POST', body: { pid, signal } });
    closeDialog('#process-kill-dialog');
    const filter = $('#processes-filter');
    if (filter) filter.value = '';
    setProcessResult('ok', `<strong>操作成功</strong> ${esc(res.message)}`);
    showToast(res.message, 'ok');
    await loadProcesses();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showFormError('#process-kill-error', ex.message);
    showToast(ex.message, 'fail');
  } finally {
    submit.disabled = false;
    submit.textContent = '确认结束';
  }
}

function openProcessStartDialog() {
  const dialog = $('#process-start-dialog');
  const form = $('#process-start-form');
  form.reset();
  showFormError('#process-start-error', '');
  const submit = $('#process-start-submit');
  submit.disabled = false;
  submit.innerHTML = '<svg class="icon" aria-hidden="true"><use href="#i-plus"/></svg>启动';
  if (dialog && typeof dialog.showModal === 'function') {
    dialog.showModal();
    setTimeout(() => $('#process-start-command')?.focus(), 30);
  } else {
    showToast('当前浏览器不支持弹窗，请更换现代浏览器', 'fail');
  }
}

async function onProcessStartSubmit(event) {
  event.preventDefault();
  const command = $('#process-start-command').value.trim();
  const workdir = $('#process-start-workdir').value.trim();
  if (!command) {
    showFormError('#process-start-error', '请输入要启动的命令');
    $('#process-start-command')?.focus();
    return;
  }
  showFormError('#process-start-error', '');
  const submit = $('#process-start-submit');
  submit.disabled = true;
  submit.textContent = '正在启动…';
  try {
    const res = await api('/api/processes/start', { method: 'POST', body: { command, workdir } });
    closeDialog('#process-start-dialog');
    const kind = res.alive ? 'ok' : 'warn';
    if (res.alive) {
      setProcessResult(kind, `<strong>已启动进程</strong> PID ${esc(res.pid)} · 工作目录 <code>${esc(res.workdir || '—')}</code> · 日志 <code>${esc(res.log_path || '—')}</code>`);
    } else {
      setProcessResult(kind, `<strong>进程已提交但快速退出</strong> ${esc(res.message)}`);
    }
    showToast(res.message, res.alive ? 'ok' : 'warn', 5200);
    const filter = $('#processes-filter');
    if (filter) filter.value = res.alive ? String(res.pid) : '';
    await loadProcesses();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showFormError('#process-start-error', ex.message);
    showToast(ex.message, 'fail');
  } finally {
    submit.disabled = false;
    submit.innerHTML = '<svg class="icon" aria-hidden="true"><use href="#i-plus"/></svg>启动';
  }
}

async function loadProcessLogs() {
  const body = $('#process-log-body');
  if (!body) return;
  body.innerHTML = loadingHtml('正在读取启动日志…');
  try {
    const data = await api('/api/processes/log?lines=120');
    const meta = `<p class="result-meta"><span>文件 <code>${esc(data.source || '')}</code></span>${data.truncated ? '<span class="badge badge-warn">内容已截断</span>' : ''}</p>`;
    body.innerHTML = `${meta}<pre class="log-pre small-pre">${esc(data.content || '（空）')}</pre>`;
  } catch (ex) {
    if (handleAuthError(ex)) return;
    body.innerHTML = errorHtml('读取启动日志失败', ex.message);
  }
}

function openProcessLogDialog() {
  const dialog = $('#process-log-dialog');
  if (!dialog || typeof dialog.showModal !== 'function') {
    showToast('当前浏览器不支持弹窗，请更换现代浏览器', 'fail');
    return;
  }
  dialog.showModal();
  loadProcessLogs();
}

/* ---------- SSH terminal ---------- */

const SSH_THEME = {
  background: '#0b1220',
  foreground: '#dbe7ff',
  cursor: '#60a5fa',
  cursorAccent: '#0b1220',
  selectionBackground: 'rgba(96, 165, 250, 0.35)',
  black: '#0b1220',
  red: '#f87171',
  green: '#4ade80',
  yellow: '#fbbf24',
  blue: '#60a5fa',
  magenta: '#c084fc',
  cyan: '#22d3ee',
  white: '#e2e8f0',
  brightBlack: '#64748b',
  brightRed: '#fca5a5',
  brightGreen: '#86efac',
  brightYellow: '#fde68a',
  brightBlue: '#93c5fd',
  brightMagenta: '#d8b4fe',
  brightCyan: '#67e8f9',
  brightWhite: '#f8fafc',
};

function sshSetStatus(kind, text) {
  const el = $('#ssh-status');
  if (!el) return;
  const cls = kind === 'ok' ? 'badge-ok' : kind === 'warn' ? 'badge-warn' : kind === 'danger' ? 'badge-danger' : '';
  el.className = `badge ${cls}`.trim();
  el.textContent = text;
}

function updateSSHButtons() {
  const { connected, connecting, term, opened } = state.ssh;
  const connect = $('#ssh-connect-btn');
  const disconnect = $('#ssh-disconnect-btn');
  const clear = $('#ssh-clear-btn');
  if (connect) {
    connect.disabled = connecting || connected;
    connect.innerHTML = `<svg class="icon" aria-hidden="true"><use href="#i-terminal"/></svg>${opened ? '重新连接' : '连接终端'}`;
  }
  if (disconnect) disconnect.hidden = !(connected || connecting);
  if (clear) clear.disabled = !term;
}

async function loadSSHInfo() {
  const meta = $('#ssh-meta');
  const notice = $('#ssh-notice');
  try {
    const info = await api('/api/ssh/info');
    state.ssh.info = info;
    if (meta) {
      meta.textContent = `${info.user}@${info.hostname} · Shell ${info.shell || '—'}`;
    }
    if (notice) {
      notice.innerHTML = info.tls
        ? '<div class="result-banner ok"><svg class="icon" aria-hidden="true"><use href="#i-shield"/></svg>当前通过 HTTPS 加密连接，终端通信受到保护。</div>'
        : '<div class="result-banner warn"><svg class="icon" aria-hidden="true"><use href="#i-shield"/></svg>当前面板使用 HTTP 访问，SSH 终端输入将以明文传输。建议启用 HTTPS 或仅在可信网络中使用。</div>';
    }
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (meta) meta.textContent = '读取终端环境失败';
    showToast(ex.message, 'fail');
  }
  if (typeof window.Terminal === 'undefined') {
    const btn = $('#ssh-connect-btn');
    if (btn) btn.disabled = true;
    if (notice) {
      notice.insertAdjacentHTML('beforeend', '<div class="result-banner fail"><svg class="icon" aria-hidden="true"><use href="#i-x"/></svg>终端组件加载失败，请刷新页面重试。</div>');
    }
  }
  updateSSHButtons();
  requestAnimationFrame(fitAndResizeSSH);
}

function ensureSSHTerminal() {
  if (state.ssh.term) return true;
  if (typeof window.Terminal === 'undefined') {
    showToast('终端组件未加载，请刷新页面重试', 'fail');
    return false;
  }
  const wrap = $('#ssh-terminal-wrap');
  const host = $('#ssh-terminal');
  if (!wrap || !host) return false;
  const term = new window.Terminal({
    cursorBlink: true,
    scrollback: 3000,
    fontSize: 14,
    fontFamily: '"JetBrains Mono", "SFMono-Regular", Consolas, "Liberation Mono", Menlo, monospace',
    theme: SSH_THEME,
  });
  let fit = null;
  if (window.FitAddon && window.FitAddon.FitAddon) {
    fit = new window.FitAddon.FitAddon();
    term.loadAddon(fit);
  }
  wrap.hidden = false;
  const placeholder = $('#ssh-placeholder');
  if (placeholder) placeholder.hidden = true;
  term.open(host);
  state.ssh.term = term;
  state.ssh.fit = fit;
  state.ssh.opened = true;
  term.onData((data) => {
    const ws = state.ssh.ws;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: 'input', data }));
    }
  });
  term.onResize(() => {
    const ws = state.ssh.ws;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }));
    }
  });
  updateSSHButtons();
  return true;
}

function fitAndResizeSSH() {
  const { term, fit } = state.ssh;
  const wrap = $('#ssh-terminal-wrap');
  if (!term || !wrap || wrap.hidden || !wrap.offsetWidth) return;
  try {
    if (fit) fit.fit();
  } catch (_) { /* ignore */ }
}

function scheduleSSHResize() {
  if (state.route !== 'ssh') return;
  const app = $('#app-view');
  if (app && app.hidden) return;
  if (state.ssh.resizeTimer) clearTimeout(state.ssh.resizeTimer);
  state.ssh.resizeTimer = setTimeout(() => {
    state.ssh.resizeTimer = null;
    fitAndResizeSSH();
  }, 80);
}

function connectSSH() {
  if (state.ssh.connecting || state.ssh.connected) return;
  if (!ensureSSHTerminal()) return;
  const term = state.ssh.term;
  state.ssh.connecting = true;
  state.ssh.manualClose = false;
  sshSetStatus('warn', '连接中…');
  updateSSHButtons();
  fitAndResizeSSH();
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const params = new URLSearchParams({
    csrf: state.csrf,
    cols: String(term.cols || 100),
    rows: String(term.rows || 30),
  });
  let ws;
  try {
    ws = new WebSocket(`${proto}//${location.host}/api/ssh/ws?${params.toString()}`);
  } catch (_) {
    state.ssh.connecting = false;
    sshSetStatus('danger', '连接失败');
    updateSSHButtons();
    showToast('无法创建终端连接', 'fail');
    return;
  }
  ws.binaryType = 'arraybuffer';
  state.ssh.ws = ws;
  ws.onopen = () => {
    if (state.ssh.ws !== ws) return;
    state.ssh.connecting = false;
    state.ssh.connected = true;
    sshSetStatus('ok', '已连接');
    updateSSHButtons();
    fitAndResizeSSH();
    requestAnimationFrame(() => {
      fitAndResizeSSH();
      if (term) term.focus();
    });
  };
  ws.onmessage = (event) => {
    if (state.ssh.ws !== ws || !term) return;
    if (typeof event.data === 'string') term.write(event.data);
    else term.write(new Uint8Array(event.data));
  };
  ws.onerror = () => {
    if (state.ssh.ws !== ws) return;
    showToast('SSH 终端连接失败，请确认已登录且服务正常', 'fail');
  };
  ws.onclose = (event) => {
    if (state.ssh.ws !== ws) return;
    const wasManual = state.ssh.manualClose;
    state.ssh.ws = null;
    state.ssh.connecting = false;
    state.ssh.connected = false;
    state.ssh.manualClose = false;
    const reason = event.reason || '';
    if (wasManual) {
      sshSetStatus('', '未连接');
      term.write('\r\n\x1b[90m[已断开终端连接]\x1b[0m\r\n');
    } else {
      sshSetStatus('', '已断开');
      term.write(`\r\n\x1b[33m[终端连接已断开${reason ? `：${reason}` : ''}]\x1b[0m\r\n`);
      if (event.code !== 1000) showToast(reason || 'SSH 终端连接已断开', 'fail');
    }
    updateSSHButtons();
  };
}

function disconnectSSH(silent = false) {
  const ssh = state.ssh;
  if (!ssh) return;
  const ws = ssh.ws;
  const hadSession = Boolean(ws || ssh.connected || ssh.connecting);
  if (ws) {
    ssh.manualClose = true;
    try {
      if (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING) ws.close(1000, '用户断开');
    } catch (_) { /* ignore */ }
  }
  ssh.ws = null;
  ssh.connecting = false;
  ssh.connected = false;
  if (!silent && hadSession && ssh.term) {
    ssh.term.write('\r\n\x1b[90m[已断开终端连接]\x1b[0m\r\n');
  }
  ssh.manualClose = false;
  sshSetStatus('', ssh.opened ? '已断开' : '未连接');
  updateSSHButtons();
}

function clearSSH() {
  const term = state.ssh.term;
  if (!term) return;
  term.clear();
  if (state.ssh.connected) term.focus();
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

/* ---------- Checkup / Firewall / Ops / Update ---------- */

function confirmDialog({ title, message, confirmLabel = '确认' }) {
  const dialog = $('#confirm-dialog');
  if (!dialog || typeof dialog.showModal !== 'function') {
    return Promise.resolve(window.confirm(`${title}\n\n${message}`));
  }
  $('#confirm-title').textContent = title;
  $('#confirm-desc').textContent = message;
  $('#confirm-ok').textContent = confirmLabel;
  return new Promise((resolve) => {
    dialog.addEventListener('close', () => {
      const ok = dialog.returnValue === 'confirm';
      dialog.returnValue = '';
      resolve(ok);
    }, { once: true });
    dialog.showModal();
  });
}

function issuesHtml(issues) {
  if (!Array.isArray(issues) || !issues.length) return '<p class="muted">没有检查结果</p>';
  const map = { ok: ['badge-ok', '正常'], info: ['', '提示'], warn: ['badge-warn', '警告'], error: ['badge-danger', '严重'] };
  return `<ul class="issue-list">${issues.map((it) => {
    const [cls, label] = map[it.level] || ['', it.level || '提示'];
    return `<li class="issue-item"><span class="badge ${cls}">${esc(label)}</span><div><strong>${esc(it.title)}</strong><p class="muted">${esc(it.detail)}</p></div></li>`;
  }).join('')}</ul>`;
}

async function loadCheckup() {
  const root = $('#checkup-root');
  if (!root) return;
  if (!state.checkup) root.innerHTML = '<div class="card"><div class="result-loading"><span class="spinner" aria-hidden="true"></span>正在巡检系统…</div></div>';
  try {
    const d = await api('/api/checkup');
    state.checkup = d;
    renderCheckup(d);
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    root.innerHTML = `<div class="card">${errorHtml('巡检失败', ex.message)}</div>`;
    showToast(ex.message, 'fail');
  }
}

function renderCheckup(d) {
  const root = $('#checkup-root');
  if (!root) return;
  const s = d.stats || {};
  const scoreLevel = d.score >= 90 ? 'ok' : d.score >= 75 ? 'warn' : 'danger';
  const mini = [
    ['CPU 使用率', `${Number(s.cpu_percent || 0).toFixed(1)}%`, `${s.cores || 0} 核 · 负载 ${Number(s.load1 || 0).toFixed(2)}`],
    ['内存使用率', `${Number(s.mem_percent || 0).toFixed(1)}%`, `Swap ${Number(s.swap_percent || 0).toFixed(1)}%`],
    ['磁盘最高占用', `${Number(s.max_disk_percent || 0).toFixed(1)}%`, s.max_disk_mount || '—'],
    ['监听端口', `${s.listening_ports || 0} 个`, 'TCP 监听'],
    ['失败服务', `${s.failed_services || 0} 个`, 'systemd failed'],
    ['运行时间', fmtDuration(s.uptime_seconds), d.hostname || ''],
  ];
  root.innerHTML = `
    <article class="card checkup-hero">
      <div class="checkup-score" data-level="${scoreLevel}"><strong>${esc(d.score)}</strong><span>分 · ${esc(d.grade)}</span></div>
      <div>
        <h3>${esc(d.summary)}</h3>
        <p class="muted">${esc(d.os)} · 内核 ${esc(d.kernel)} · 巡检时间 ${esc(d.time)}</p>
      </div>
    </article>
    <div class="mini-grid">${mini.map(([label, value, sub]) => `
      <div class="mini-stat"><span class="muted">${esc(label)}</span><strong>${esc(value)}</strong><small class="muted">${esc(sub)}</small></div>`).join('')}
    </div>
    <article class="card">
      <header class="card-head"><h3>检查结果</h3><span class="card-tag">${(d.issues || []).length} 项</span></header>
      ${issuesHtml(d.issues)}
    </article>`;
}

async function loadFirewall(port) {
  const host = $('#firewall-result');
  if (!host) return;
  host.innerHTML = loadingHtml('正在检测防火墙与服务器环境…');
  try {
    const url = port ? `/api/firewall?port=${encodeURIComponent(port)}` : '/api/firewall';
    const d = await api(url);
    state.firewall = d;
    const input = $('#firewall-port');
    if (input && (port || !input.value)) input.value = d.port;
    renderFirewall(d);
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.innerHTML = errorHtml('检测失败', ex.message);
    showToast(ex.message, 'fail');
  }
}

function renderFirewall(d) {
  const host = $('#firewall-result');
  if (!host) return;
  host.innerHTML = `
    <div class="fw-grid">
      <div class="fw-item"><span class="muted">本机防火墙</span><strong>${esc(d.backend)}</strong><span class="badge ${d.backend_active ? 'badge-ok' : ''}">${d.backend_active ? '已启用' : '未启用'}</span></div>
      <div class="fw-item"><span class="muted">TCP ${esc(d.port)} 端口状态</span><strong>${d.allows_port ? '已放行 / 无拦截' : '本机未放行'}</strong><span class="badge ${d.allows_port ? 'badge-ok' : 'badge-warn'}">${d.allows_port ? '正常' : '需要放行'}</span></div>
      <div class="fw-item"><span class="muted">服务器面板</span><strong>${esc(d.panel || '未检测到')}</strong><span class="badge">${d.panel_port ? `端口 ${esc(d.panel_port)}` : '—'}</span></div>
      <div class="fw-item"><span class="muted">云厂商</span><strong>${esc(d.provider)}</strong><span class="badge">按下方指引操作</span></div>
    </div>
    <div class="result-banner ${d.allows_port ? 'ok' : 'warn'}"><svg class="icon" aria-hidden="true"><use href="#${d.allows_port ? 'i-check' : 'i-shield'}"/></svg>${esc(d.auto_message || '')}</div>
    ${d.allows_port ? '' : '<div class="action-row"><button type="button" class="btn btn-primary" id="firewall-open-btn">自动尝试放行本机防火墙</button></div>'}
    <h4>放行位置指引</h4>
    <ol class="step-list">${(d.steps || []).map((s) => `<li>${esc(s)}</li>`).join('')}</ol>`;
  const btn = $('#firewall-open-btn');
  if (btn) btn.addEventListener('click', () => openFirewall(d.port, btn));
}

async function openFirewall(port, btn) {
  if (btn) btn.disabled = true;
  try {
    const d = await api('/api/firewall/open', { method: 'POST', body: { port } });
    state.firewall = d;
    renderFirewall(d);
    showToast(d.auto_allowed ? '已自动放行本机防火墙端口' : (d.allows_port ? '端口已处于放行状态' : '自动放行未成功，请按指引手动放行'), d.auto_allowed || d.allows_port ? 'ok' : 'warn', 5200);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (btn) btn.disabled = false;
    showToast(ex.message, 'fail');
  }
}

const TOOL_LOADERS = {
  services: loadServices,
  logs: loadLogs,
  sshaudit: loadSSHAudit,
  siteenv: loadSiteEnv,
  init: loadInit,
  packages: loadPackages,
  backups: loadBackups,
};

function switchToolTab(tab) {
  const valid = $$('.tab-btn').some((b) => b.dataset.tab === tab);
  if (!valid) tab = 'disk';
  state.toolsTab = tab;
  $$('.tab-btn').forEach((btn) => {
    const selected = btn.dataset.tab === tab;
    btn.setAttribute('aria-selected', selected ? 'true' : 'false');
    btn.tabIndex = selected ? 0 : -1;
  });
  $$('.tab-panel').forEach((panel) => { panel.hidden = panel.dataset.panel !== tab; });
  const loader = TOOL_LOADERS[tab];
  if (loader) loader();
}

async function onDiskSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  if (!form.checkValidity()) { form.reportValidity(); return; }
  const path = $('#disk-path').value.trim() || '/';
  const top = Math.min(100, Math.max(1, Number($('#disk-top').value) || 20));
  const host = $('#disk-result');
  host.innerHTML = loadingHtml('正在分析目录占用…');
  try {
    const d = await api(`/api/disk?path=${encodeURIComponent(path)}&top=${top}`);
    const total = Number(d.total_bytes) || 0;
    const rows = (d.entries || []).map((e) => {
      const share = total > 0 ? Math.min(100, (Number(e.bytes) / total) * 100) : 0;
      return `<tr><td><code>${esc(e.path)}</code></td><td>${esc(fmtBytes(e.bytes))}</td><td class="share-cell">${meter(share, true)}<span class="muted small">${share.toFixed(1)}%</span></td></tr>`;
    }).join('');
    host.innerHTML = `<p class="result-meta">目录 <strong>${esc(d.path)}</strong> 合计 <strong>${esc(fmtBytes(total))}</strong></p>
      <div class="table-wrap" role="region" aria-label="目录占用结果" tabindex="0"><table><thead><tr><th scope="col">路径</th><th scope="col">大小</th><th scope="col">占比</th></tr></thead><tbody>${rows || '<tr><td colspan="3" class="empty-row">没有子目录</td></tr>'}</tbody></table></div>`;
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.innerHTML = errorHtml('分析失败', ex.message);
  }
}

async function onLargeSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  if (!form.checkValidity()) { form.reportValidity(); return; }
  const path = $('#large-path').value.trim() || '/';
  const min = Math.max(0, Number($('#large-min').value) || 0);
  const host = $('#large-result');
  host.innerHTML = loadingHtml('正在扫描大文件，目录较大时需要一些时间…');
  try {
    const d = await api(`/api/largefiles?path=${encodeURIComponent(path)}&min_mb=${encodeURIComponent(min)}&limit=20`);
    const rows = (d.entries || []).map((e) => `<tr><td><code>${esc(e.path)}</code></td><td>${esc(fmtBytes(e.bytes))}</td></tr>`).join('');
    host.innerHTML = `<p class="result-meta">目录 <strong>${esc(d.path)}</strong>，≥ ${esc(min)} MB 的文件</p>
      <div class="table-wrap" role="region" aria-label="大文件结果" tabindex="0"><table><thead><tr><th scope="col">文件</th><th scope="col">大小</th></tr></thead><tbody>${rows || '<tr><td colspan="2" class="empty-row">没有找到符合条件的文件</td></tr>'}</tbody></table></div>${d.truncated ? '<p class="muted small">结果较多，仅显示最大的 20 个文件；可以把最小 MB 调大缩小范围。</p>' : ''}`;
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.innerHTML = errorHtml('扫描失败', ex.message);
  }
}

async function loadServices() {
  const body = $('#services-body');
  const summary = $('#services-summary');
  if (!body) return;
  body.innerHTML = '<tr><td colspan="4" class="empty-row">正在读取服务列表…</td></tr>';
  try {
    const d = await api('/api/services');
    if (!d.available) {
      state.services = [];
      body.innerHTML = `<tr><td colspan="4" class="empty-row">${esc(d.message || '未检测到 systemd')}</td></tr>`;
      if (summary) summary.textContent = 'systemd 不可用';
      return;
    }
    state.services = d.services || [];
    if (summary) summary.textContent = `共 ${d.total || state.services.length} 个服务（失败 / 运行中优先）`;
    renderServices();
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    body.innerHTML = `<tr><td colspan="4" class="empty-row">${esc(ex.message)}</td></tr>`;
    if (summary) summary.textContent = '读取失败';
  }
}

function renderServices() {
  const body = $('#services-body');
  if (!body) return;
  if (!state.services.length) {
    body.innerHTML = '<tr><td colspan="4" class="empty-row">没有服务数据</td></tr>';
    return;
  }
  body.innerHTML = state.services.map((s) => {
    const cls = s.active === 'active' ? 'badge-ok' : s.active === 'failed' ? 'badge-danger' : '';
    return `<tr><td><code>${esc(s.name)}</code></td><td><span class="badge ${cls}">${esc(s.active)}</span></td><td>${esc(s.sub)}</td><td>${esc(s.description)}</td></tr>`;
  }).join('');
}

async function onServiceSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  if (!form.checkValidity()) { form.reportValidity(); return; }
  const name = $('#service-name').value.trim();
  const action = $('#service-action').value;
  const labels = { start: '启动', stop: '停止', restart: '重启', reload: '重载', enable: '设为开机自启', disable: '取消开机自启' };
  if (['stop', 'restart', 'disable'].includes(action)) {
    const ok = await confirmDialog({ title: '确认服务操作', message: `确定要对 ${name} 执行「${labels[action]}」吗？`, confirmLabel: labels[action] });
    if (!ok) return;
  }
  const host = $('#services-result');
  host.innerHTML = loadingHtml(`正在执行 ${labels[action]} ${name}…`);
  try {
    const d = await api('/api/services/action', { method: 'POST', body: { name, action } });
    host.innerHTML = `<div class="result-banner ok">已执行：${esc(labels[action])} ${esc(name)}</div>${d.output ? `<pre class="log-pre small-pre">${esc(d.output)}</pre>` : ''}`;
    showToast(`已执行 ${labels[action]} ${name}`, 'ok');
    loadServices();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.innerHTML = errorHtml('执行失败', ex.message);
  }
}

async function loadLogs() {
  const host = $('#logs-content');
  const source = $('#logs-source');
  const select = $('#logs-lines');
  if (!host) return;
  const lines = select ? select.value : 80;
  host.textContent = '正在读取日志…';
  try {
    const d = await api(`/api/logs?lines=${encodeURIComponent(lines)}`);
    if (source) source.textContent = `日志来源：${d.source}${d.truncated ? '（内容过长，已截断）' : ''}`;
    host.textContent = d.content || '（没有日志内容）';
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.textContent = ex.message;
  }
}

async function onSpeedSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const btn = $('button[type="submit"]', form);
  const host = $('#speed-result');
  if (btn) btn.disabled = true;
  host.innerHTML = loadingHtml('正在测速（每个测速节点最多 20 秒），请稍候…');
  try {
    const d = await api('/api/tools/speed', { method: 'POST', body: { size_mb: Number($('#speed-size').value) || 10 } });
    if (!d.ok) {
      host.innerHTML = errorHtml('测速失败', d.error || '未知错误');
    } else {
      host.innerHTML = `<div class="speed-result"><div class="speed-value">${Number(d.mbps).toFixed(1)} <small>Mbps</small></div>
        <p class="muted">下载 ${esc(fmtBytes(d.bytes))}，耗时 ${(Number(d.duration_ms) / 1000).toFixed(2)} 秒，约 ${(Number(d.mbps) / 8).toFixed(1)} MB/s</p>
        <p class="muted small">测速节点：${esc(d.url)}</p></div>`;
    }
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.innerHTML = errorHtml('测速失败', ex.message);
  } finally {
    if (btn) btn.disabled = false;
  }
}

async function loadSSHAudit() {
  const root = $('#sshaudit-root');
  if (!root) return;
  root.innerHTML = '<div class="card"><div class="result-loading"><span class="spinner" aria-hidden="true"></span>正在读取 SSH 配置…</div></div>';
  try {
    const d = await api('/api/sshaudit');
    root.innerHTML = `<div class="grid-2">
      <article class="card"><header class="card-head"><h3>SSH 配置</h3><span class="card-tag">${esc(d.config_path)}</span></header>
        <dl class="info-list">
          <dt>配置端口</dt><dd>${esc((d.ports || []).join(', '))}</dd>
          <dt>监听端口</dt><dd>${esc((d.listen_ports || []).join(', ') || '未检测到 sshd 监听')}</dd>
          <dt>PermitRootLogin</dt><dd>${esc(d.permit_root_login)}</dd>
          <dt>PasswordAuthentication</dt><dd>${esc(d.password_authentication)}</dd>
          <dt>PubkeyAuthentication</dt><dd>${esc(d.pubkey_authentication)}</dd>
          <dt>MaxAuthTries</dt><dd>${esc(d.max_auth_tries)}</dd>
        </dl></article>
      <article class="card"><header class="card-head"><h3>检查结果</h3><span class="card-tag">${(d.issues || []).length} 项</span></header>${issuesHtml(d.issues)}</article>
    </div>`;
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    root.innerHTML = `<div class="card">${errorHtml('读取失败', ex.message)}</div>`;
  }
}

async function loadSiteEnv() {
  const root = $('#siteenv-root');
  if (!root) return;
  root.innerHTML = '<div class="card"><div class="result-loading"><span class="spinner" aria-hidden="true"></span>正在检测建站环境…</div></div>';
  try {
    const d = await api('/api/siteenv');
    const svc = (d.services || []).map((s) => `<tr><td><strong>${esc(s.name)}</strong></td><td><span class="badge ${s.running ? 'badge-ok' : 'badge-warn'}">${s.running ? '运行中' : '未运行'}</span></td><td>${esc((s.ports || []).join(', ') || '—')}</td><td>${esc(s.note || (s.processes || []).join(', ') || '—')}</td></tr>`).join('');
    const dirs = (d.site_dirs || []).map((p) => `<li><code>${esc(p)}</code></li>`).join('');
    root.innerHTML = `<div class="grid-2">
      <article class="card"><header class="card-head"><h3>服务器环境</h3><span class="card-tag">${esc(d.panel || '未检测到面板')}</span></header>
        <dl class="info-list">
          <dt>服务器面板</dt><dd>${esc(d.panel || '未检测到')}</dd>
          ${d.panel_port ? `<dt>面板端口</dt><dd>${esc(d.panel_port)}</dd>` : ''}
          <dt>检测结论</dt><dd>${esc(d.summary)}</dd>
        </dl>
        <h4 class="sub-head">站点目录</h4>
        ${dirs ? `<ul class="path-list">${dirs}</ul>` : '<p class="muted">未发现 /www/wwwroot 或 /var/www 下的站点目录</p>'}
      </article>
      <article class="card"><header class="card-head"><h3>建站服务</h3><span class="card-tag">${(d.services || []).length} 项</span></header>
        <div class="table-wrap" role="region" aria-label="建站服务" tabindex="0"><table><thead><tr><th scope="col">服务</th><th scope="col">状态</th><th scope="col">端口</th><th scope="col">说明</th></tr></thead><tbody>${svc || '<tr><td colspan="4" class="empty-row">未检测到 Nginx / Apache / MySQL / PHP / Redis 等建站服务</td></tr>'}</tbody></table></div>
      </article>
    </div>`;
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    root.innerHTML = `<div class="card">${errorHtml('检测失败', ex.message)}</div>`;
  }
}

async function loadInit() {
  const root = $('#init-root');
  if (!root) return;
  root.innerHTML = '<div class="card"><div class="result-loading"><span class="spinner" aria-hidden="true"></span>正在读取系统初始化状态…</div></div>';
  try {
    const d = await api('/api/init/status');
    renderInit(d);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    root.innerHTML = `<div class="card">${errorHtml('读取失败', ex.message)}</div>`;
  }
}

function renderInit(d) {
  const root = $('#init-root');
  if (!root) return;
  root.innerHTML = `<div class="grid-2">
    <article class="card">
      <header class="card-head"><h3>基础初始化</h3><span class="card-tag">时区 / NTP</span></header>
      <dl class="info-list">
        <dt>当前时区</dt><dd>${esc(d.timezone || '未知')}</dd>
        <dt>NTP 时间同步</dt><dd>${esc(d.ntp || '未知')}</dd>
        <dt>拥塞控制</dt><dd>${esc(d.congestion || '未知')}</dd>
        <dt>默认队列</dt><dd>${esc(d.qdisc || '未知')}</dd>
        <dt>vm.swappiness</dt><dd>${esc(d.swappiness || '未知')}</dd>
      </dl>
      <form id="init-tz-form" class="tool-form">
        <div class="field field-grow"><label for="init-tz">设置时区</label><input id="init-tz" type="text" value="Asia/Shanghai" autocomplete="off" spellcheck="false" autocapitalize="none"></div>
        <button type="submit" class="btn btn-primary">保存时区</button>
      </form>
      <div class="action-row"><button type="button" class="btn btn-outline" id="init-ntp-btn">开启 NTP 时间同步</button></div>
    </article>
    <article class="card">
      <header class="card-head"><h3>网络与内存优化</h3><span class="card-tag">BBR / Swap</span></header>
      <p class="muted card-desc">BBR：${d.bbr_enabled ? '已开启' : '未开启'}${d.bbr_config ? '（已写入 sysctl 配置）' : ''}</p>
      <div class="action-row"><button type="button" class="btn ${d.bbr_enabled ? 'btn-outline' : 'btn-primary'}" id="init-bbr-btn" ${d.bbr_enabled ? 'disabled' : ''}>${d.bbr_enabled ? 'BBR 已开启' : '开启 BBR（FQ + BBR）'}</button></div>
      <form id="init-swap-form" class="tool-form">
        <div class="field field-narrow"><label for="init-swap">swappiness（0-100）</label><input id="init-swap" type="number" min="0" max="100" value="${esc(d.swappiness || '10')}"></div>
        <button type="submit" class="btn btn-primary">保存 swappiness</button>
      </form>
    </article>
  </div>`;
  $('#init-tz-form').addEventListener('submit', (e) => {
    e.preventDefault();
    const v = $('#init-tz').value.trim();
    if (!v) return;
    runInitAction('timezone', v, $('button[type="submit"]', e.currentTarget));
  });
  $('#init-ntp-btn').addEventListener('click', (e) => runInitAction('ntp', '', e.currentTarget));
  $('#init-bbr-btn').addEventListener('click', async (e) => {
    const ok = await confirmDialog({ title: '开启 BBR', message: '将写入 /etc/sysctl.d/99-toolbox-bbr.conf 并执行 sysctl --system，是否继续？', confirmLabel: '开启 BBR' });
    if (ok) runInitAction('bbr', '', e.currentTarget);
  });
  $('#init-swap-form').addEventListener('submit', (e) => {
    e.preventDefault();
    runInitAction('swappiness', $('#init-swap').value, $('button[type="submit"]', e.currentTarget));
  });
}

async function runInitAction(action, value, btn) {
  if (btn) btn.disabled = true;
  try {
    const d = await api('/api/init/action', { method: 'POST', body: { action, value: value ?? '' } });
    showToast(d.message || '操作成功', 'ok');
    if (d.status) renderInit(d.status);
    else loadInit();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail');
    if (btn) btn.disabled = false;
  }
}

async function loadPackages() {
  const root = $('#packages-root');
  if (!root) return;
  root.innerHTML = '<div class="card"><div class="result-loading"><span class="spinner" aria-hidden="true"></span>正在检查可更新的软件包…</div></div>';
  try {
    const d = await api('/api/packages');
    if (!d.available) {
      root.innerHTML = `<div class="card">${errorHtml('软件包检测不可用', d.message || '未检测到 apt / dnf / yum')}</div>`;
      return;
    }
    const list = (d.updates || []).map((p) => `<li><code>${esc(p)}</code></li>`).join('');
    root.innerHTML = `<article class="card">
      <header class="card-head"><h3>可更新的软件包</h3><span class="card-tag">${esc(d.manager)}</span></header>
      <dl class="info-list"><dt>包管理器</dt><dd>${esc(d.manager)}</dd><dt>可更新数量</dt><dd>${d.update_count ?? (d.updates || []).length} 个</dd></dl>
      ${d.message ? `<div class="result-banner warn">${esc(d.message)}</div>` : ''}
      ${list ? `<ul class="path-list two-col">${list}</ul>` : '<p class="muted">没有检测到可更新的软件包。</p>'}
      <p class="muted small">为避免网页误操作，Web 端只读展示；更新软件包请在 SSH 中运行 sudo toolbox →「4) 软件安装与管理」。</p>
    </article>`;
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    root.innerHTML = `<div class="card">${errorHtml('检查失败', ex.message)}</div>`;
  }
}

async function loadBackups() {
  const body = $('#backups-body');
  const dir = $('#backups-dir');
  if (!body) return;
  body.innerHTML = '<tr><td colspan="4" class="empty-row">正在读取备份列表…</td></tr>';
  try {
    const d = await api('/api/backups');
    const list = d.backups || [];
    if (dir) dir.textContent = `备份目录：${d.dir}（共 ${list.length} 个备份）`;
    body.innerHTML = list.length ? list.map((b) => `<tr><td><code>${esc(b.name)}</code></td><td>${esc(fmtBytes(b.size))}</td><td>${esc(b.mod_time)}</td><td><button type="button" class="btn btn-outline btn-sm" data-restore="${esc(b.name)}">恢复</button></td></tr>`).join('') : '<tr><td colspan="4" class="empty-row">还没有备份，点击右上角「创建备份」生成第一个备份</td></tr>';
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    body.innerHTML = `<tr><td colspan="4" class="empty-row">${esc(ex.message)}</td></tr>`;
  }
}

async function onBackupCreate(event) {
  const btn = event.currentTarget;
  const host = $('#backups-result');
  if (btn) btn.disabled = true;
  host.innerHTML = loadingHtml('正在创建配置备份…');
  try {
    const f = await api('/api/backups', { method: 'POST', body: {} });
    host.innerHTML = `<div class="result-banner ok">备份已创建：${esc(f.name)}（${esc(fmtBytes(f.size))}）</div>`;
    showToast('备份已创建', 'ok');
    loadBackups();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.innerHTML = errorHtml('创建备份失败', ex.message);
  } finally {
    if (btn) btn.disabled = false;
  }
}

async function onBackupRestoreClick(event) {
  const btn = event.target.closest('button[data-restore]');
  if (!btn) return;
  const name = btn.dataset.restore;
  const ok = await confirmDialog({ title: '恢复备份', message: `恢复备份 ${name} 会覆盖当前面板配置与 systemd 服务文件，是否继续？`, confirmLabel: '恢复并覆盖' });
  if (!ok) return;
  btn.disabled = true;
  try {
    const d = await api('/api/backups/restore', { method: 'POST', body: { name } });
    $('#backups-result').innerHTML = `<div class="result-banner ok">${esc(d.message || '已恢复')}</div>`;
    showToast('备份已恢复', 'ok');
  } catch (ex) {
    if (handleAuthError(ex)) return;
    $('#backups-result').innerHTML = errorHtml('恢复失败', ex.message);
    btn.disabled = false;
  }
}

async function loadUpdate() {
  const result = $('#update-result');
  if (!result) return;
  result.innerHTML = loadingHtml('正在检查更新（GitHub Release）…');
  try {
    const d = await api('/api/update');
    state.updateData = d;
    $('#update-current').textContent = `当前版本 ${d.current}`;
    renderUpdateCheck(d);
    renderAutoUpdate(d.auto || {});
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    result.innerHTML = errorHtml('检查更新失败', ex.message);
  }
}

function formatReleaseTime(value) {
  if (!value) return '';
  const dt = new Date(value);
  if (Number.isNaN(dt.getTime())) return String(value);
  const pad = n => String(n).padStart(2, '0');
  return `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())} ${pad(dt.getHours())}:${pad(dt.getMinutes())}`;
}

function updateVersionPill(kind, caption, version) {
  return `<div class="version-pill ${kind}"><span class="version-pill-caption">${caption}</span><strong class="version-pill-value">${esc(version || '—')}</strong></div>`;
}

function updateBanner(tone, icon, title, desc) {
  return `<div class="update-banner tone-${tone}">
    <span class="update-banner-icon"><svg class="icon" aria-hidden="true"><use href="#${icon}"/></svg></span>
    <div class="update-banner-text"><strong>${title}</strong>${desc ? `<span>${desc}</span>` : ''}</div>
  </div>`;
}

function updateVersionCompare(currentKind, latestKind, current, latest, latestCaption) {
  return `<div class="version-compare">
    ${updateVersionPill(currentKind, '当前版本', current)}
    <span class="version-arrow" aria-hidden="true">→</span>
    ${updateVersionPill(latestKind, latestCaption || '最新版本', latest)}
  </div>`;
}

function renderUpdateCheck(d) {
  const host = $('#update-result');
  const applyBtn = $('#update-apply-btn');
  if (!host) return;
  if (!d.check_ok) {
    host.innerHTML = errorHtml('检查更新失败', d.check_error || '网络错误');
    if (applyBtn) applyBtn.hidden = true;
    return;
  }
  const notes = d.notes ? `<div class="update-notes"><h4><svg class="icon" aria-hidden="true"><use href="#i-log"/></svg>更新说明</h4><pre class="log-pre small-pre">${esc(String(d.notes).trim())}</pre></div>` : '';
  const link = d.release_url ? `<p class="update-link"><a href="${esc(d.release_url)}" target="_blank" rel="noopener noreferrer">在 GitHub 查看 Release 页面 ↗</a></p>` : '';
  if (d.current === 'dev' || /dev/i.test(d.current)) {
    host.innerHTML = `${updateBanner('dev', 'i-terminal', `当前是开发版本（${esc(d.current)}）`, '开发版本不支持在线更新，请安装正式 Release 版本')}${updateVersionCompare('is-dev', 'is-latest', d.current, d.latest || '—', '最新发布')}${link}`;
    if (applyBtn) applyBtn.hidden = true;
    return;
  }
  if (d.has_update) {
    const dateText = d.published_at ? ` · 发布于 ${esc(formatReleaseTime(d.published_at))}` : '';
    host.innerHTML = `${updateBanner('new', 'i-update', `发现新版本 ${esc(d.latest)}`, `当前 ${esc(d.current)}${dateText}，建议立即更新`)}
      ${updateVersionCompare('is-current', 'is-available', d.current, d.latest, '可更新到')}
      ${notes}${link}`;
    if (applyBtn) {
      applyBtn.hidden = false;
      applyBtn.textContent = `立即更新到 ${d.latest}`;
      applyBtn.disabled = false;
    }
  } else {
    const desc = d.published_at ? `最新版本发布于 ${esc(formatReleaseTime(d.published_at))}，已与 GitHub Release 同步` : '已与 GitHub Release 保持同步';
    host.innerHTML = `${updateBanner('ok', 'i-check', '当前已是最新版本', desc)}${updateVersionCompare('is-current', 'is-latest', d.current, d.latest || d.current, '最新版本')}${link}`;
    if (applyBtn) applyBtn.hidden = true;
  }
}

function renderAutoUpdate(auto) {
  const tag = $('#autoupdate-tag');
  const host = $('#autoupdate-result');
  const btn = $('#autoupdate-btn');
  if (tag) {
    tag.classList.remove('tag-ok', 'tag-warn', 'tag-off', 'tag-fail');
    if (auto.enabled) {
      tag.textContent = auto.timer_active ? '已开启 · 运行中' : '已开启 · 未激活';
      tag.classList.add(auto.timer_active ? 'tag-ok' : 'tag-warn');
    } else if (auto.supported === false) {
      tag.textContent = '当前系统不支持';
      tag.classList.add('tag-fail');
    } else {
      tag.textContent = '未开启';
      tag.classList.add('tag-off');
    }
  }
  if (host) {
    let tone = 'off';
    let icon = 'i-clock';
    let title = '自动更新未开启';
    let desc = auto.message || '开启后每天自动检查 GitHub Release，发现新版本自动下载、替换并重启服务';
    if (auto.enabled) {
      if (auto.timer_active) {
        tone = 'ok';
        icon = 'i-check';
        title = '自动更新运行中';
      } else {
        tone = 'warn';
        icon = 'i-update';
        title = '自动更新已开启，但定时器未激活';
      }
    } else if (auto.supported === false) {
      tone = 'fail';
      icon = 'i-x';
      title = '当前系统不支持自动更新';
    }
    const timerState = auto.supported === false ? '系统不支持' : auto.timer_active ? '运行中' : auto.enabled ? '未激活' : '未启用';
    const timerStateClass = auto.supported === false ? 'state-fail' : auto.timer_active ? 'state-ok' : auto.enabled ? 'state-warn' : 'state-off';
    const enableClass = auto.enabled ? 'state-ok' : 'state-off';
    const nextRun = auto.next_run ? `<div class="auto-fact"><span>下次检查</span><strong class="state-info">${esc(auto.next_run)}</strong></div>` : '';
    const timerPath = auto.timer_path ? `<div class="auto-fact auto-fact-wide"><span>定时器文件</span><code>${esc(auto.timer_path)}</code></div>` : '';
    host.innerHTML = `${updateBanner(tone, icon, title, esc(desc))}
      <div class="auto-facts">
        <div class="auto-fact"><span>每日自动检查</span><strong class="${enableClass}">${auto.enabled ? '已开启' : '未开启'}</strong></div>
        <div class="auto-fact"><span>systemd timer</span><strong class="${timerStateClass}">${timerState}</strong></div>
        ${nextRun}${timerPath}
      </div>`;
  }
  if (btn) {
    btn.textContent = auto.enabled ? '关闭自动更新' : '开启自动更新';
    btn.disabled = !auto.supported && !auto.enabled;
    btn.className = auto.enabled ? 'btn btn-outline' : 'btn btn-primary';
  }
}

async function onUpdateCheck() {
  const btn = $('#update-check-btn');
  if (btn) btn.disabled = true;
  try {
    await loadUpdate();
    showToast('已重新检查更新', 'ok', 2000);
  } finally {
    if (btn) btn.disabled = false;
  }
}

async function onUpdateApply() {
  const d = state.updateData;
  if (!d || !d.has_update) return;
  const ok = await confirmDialog({ title: '立即更新', message: `确认更新到 ${d.latest}？将下载安装包、校验 sha256 并替换当前程序，随后尝试重启面板服务。`, confirmLabel: '立即更新' });
  if (!ok) return;
  const btn = $('#update-apply-btn');
  const host = $('#update-result');
  if (btn) btn.disabled = true;
  host.innerHTML = loadingHtml('正在下载、校验并替换程序文件…');
  try {
    const res = await api('/api/update/apply', { method: 'POST', body: { force: false } });
    host.innerHTML = `${updateBanner('ok', 'i-check', esc(res.message || '更新完成'), '程序已替换，旧版本已自动备份')}
      ${updateVersionCompare('is-old', 'is-new', res.result.from, res.result.to, '已更新到')}
      <p class="result-meta">旧版本备份：<strong>${esc(res.result.backup)}</strong>。如果面板服务重启，页面可能短暂无法访问，稍后刷新即可。</p>`;
    showToast('更新完成，服务即将重启', 'ok', 6000);
    if (btn) btn.hidden = true;
  } catch (ex) {
    if (handleAuthError(ex)) return;
    host.innerHTML = errorHtml('更新失败', ex.message);
    if (btn) btn.disabled = false;
  }
}

async function onAutoUpdateToggle() {
  const auto = state.updateData && state.updateData.auto;
  const enable = !(auto && auto.enabled);
  const ok = await confirmDialog({
    title: enable ? '开启自动更新' : '关闭自动更新',
    message: enable ? '将创建 systemd timer，每天自动检查 GitHub Release，有新版本时自动下载、校验、替换并重启服务。' : '将停止并删除自动更新定时器，之后需要手动检查更新。',
    confirmLabel: enable ? '开启' : '关闭',
  });
  if (!ok) return;
  const btn = $('#autoupdate-btn');
  if (btn) btn.disabled = true;
  try {
    const d = await api('/api/autoupdate', { method: 'POST', body: { enable } });
    if (state.updateData) state.updateData.auto = d.auto;
    renderAutoUpdate(d.auto || {});
    showToast(enable ? '自动更新已开启' : '自动更新已关闭', 'ok');
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail');
    if (btn) btn.disabled = false;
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

  $('#processes-body').addEventListener('click', onProcessesBodyClick);
  $('#process-start-btn').addEventListener('click', openProcessStartDialog);
  $('#process-kill-form').addEventListener('submit', onProcessKillSubmit);
  $('#process-kill-cancel').addEventListener('click', () => closeDialog('#process-kill-dialog'));
  $('#process-start-form').addEventListener('submit', onProcessStartSubmit);
  $('#process-start-cancel').addEventListener('click', () => closeDialog('#process-start-dialog'));
  $('#process-start-command').addEventListener('keydown', (event) => {
    if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
      event.preventDefault();
      $('#process-start-form').requestSubmit();
    }
  });
  $('#process-log-btn').addEventListener('click', openProcessLogDialog);
  $('#process-log-close').addEventListener('click', () => closeDialog('#process-log-dialog'));
  $('#process-log-done').addEventListener('click', () => closeDialog('#process-log-dialog'));
  $('#process-log-refresh').addEventListener('click', loadProcessLogs);

  $('#ssh-connect-btn').addEventListener('click', connectSSH);
  $('#ssh-disconnect-btn').addEventListener('click', () => disconnectSSH(false));
  $('#ssh-clear-btn').addEventListener('click', clearSSH);
  window.addEventListener('resize', scheduleSSHResize);

  $('#firewall-form').addEventListener('submit', (event) => {
    event.preventDefault();
    const input = $('#firewall-port');
    if (!input.checkValidity()) { input.reportValidity(); return; }
    loadFirewall(Number(input.value));
  });
  $('#disk-form').addEventListener('submit', onDiskSubmit);
  $('#large-form').addEventListener('submit', onLargeSubmit);
  $('#service-form').addEventListener('submit', onServiceSubmit);
  $('#logs-form').addEventListener('submit', (event) => { event.preventDefault(); loadLogs(); });
  $('#speed-form').addEventListener('submit', onSpeedSubmit);
  $('#backup-create-btn').addEventListener('click', onBackupCreate);
  $('#backups-body').addEventListener('click', onBackupRestoreClick);
  $('#update-check-btn').addEventListener('click', onUpdateCheck);
  $('#update-apply-btn').addEventListener('click', onUpdateApply);
  $('#autoupdate-btn').addEventListener('click', onAutoUpdateToggle);

  const tabs = $$('.tab-btn');
  tabs.forEach((btn, index) => {
    btn.addEventListener('click', () => switchToolTab(btn.dataset.tab));
    btn.addEventListener('keydown', (event) => {
      let next = index;
      if (event.key === 'ArrowRight') next = (index + 1) % tabs.length;
      else if (event.key === 'ArrowLeft') next = (index - 1 + tabs.length) % tabs.length;
      else if (event.key === 'Home') next = 0;
      else if (event.key === 'End') next = tabs.length - 1;
      else return;
      event.preventDefault();
      tabs[next].focus();
      switchToolTab(tabs[next].dataset.tab);
    });
  });

  bindAdvancedEvents();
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
/* ---------- v1.3.0: 实时监控 / 文件管理 / Docker / 计划任务 ---------- */

function bindAdvancedEvents() {
  // 实时监控
  $('#monitor-toggle-btn').addEventListener('click', toggleMonitor);
  let monitorResizeTimer = null;
  window.addEventListener('resize', () => {
    if (monitorResizeTimer) clearTimeout(monitorResizeTimer);
    monitorResizeTimer = setTimeout(() => {
      if (state.route === 'monitor') renderMonitor();
    }, 120);
  });

  // 文件管理
  $('#files-refresh-btn').addEventListener('click', () => loadFiles(state.files.path || '/'));
  $('#files-up-btn').addEventListener('click', () => { if (state.files.parent) loadFiles(state.files.parent); });
  $('#files-path-form').addEventListener('submit', (event) => {
    event.preventDefault();
    const value = $('#files-path-input').value.trim();
    loadFiles(value || '/');
  });
  $('#files-hidden-toggle').addEventListener('change', (event) => {
    state.files.hidden = event.target.checked;
    loadFiles(state.files.path || '/');
  });
  $('#files-filter').addEventListener('input', (event) => {
    state.files.filter = event.target.value;
    renderFiles();
  });
  $('#files-mkdir-btn').addEventListener('click', () => onFileMkdir());
  $('#files-newfile-btn').addEventListener('click', () => onFileNewFile());
  $('#files-upload-btn').addEventListener('click', () => $('#files-upload-input').click());
  $('#files-upload-input').addEventListener('change', (event) => {
    const files = Array.from(event.target.files || []);
    if (files.length) uploadSelectedFiles(files);
    event.target.value = '';
  });
  $('#files-body').addEventListener('click', onFilesTableClick);
  $('#files-breadcrumb').addEventListener('click', (event) => {
    const btn = event.target.closest('[data-crumb]');
    if (btn) loadFiles(btn.dataset.crumb || '/');
  });
  $('#file-prompt-cancel').addEventListener('click', () => { const dlg = $('#file-prompt-dialog'); if (dlg.open) dlg.close('cancel'); });
  $('#file-prompt-form').addEventListener('submit', (event) => {
    event.preventDefault();
    const form = event.currentTarget;
    if (!form.checkValidity()) { form.reportValidity(); return; }
    const dlg = $('#file-prompt-dialog');
    dlg.close('submit');
  });
  $('#file-prompt-dialog').addEventListener('close', () => {
    const resolve = state.files.promptResolve;
    state.files.promptResolve = null;
    if (!resolve) return;
    const dlg = $('#file-prompt-dialog');
    resolve(dlg.returnValue === 'submit' ? $('#file-prompt-input').value.trim() : null);
  });
  $('#file-editor-form').addEventListener('submit', onFileEditorSubmit);
  $('#file-editor-close').addEventListener('click', () => closeDialog('#file-editor-dialog'));
  $('#file-editor-cancel').addEventListener('click', () => closeDialog('#file-editor-dialog'));
  $('#file-editor-download').addEventListener('click', () => { if (state.files.editingPath) downloadFilePath(state.files.editingPath); });
  $('#file-editor-format').addEventListener('click', formatMonacoDocument);
  $('#file-editor-content').addEventListener('keydown', (event) => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
      event.preventDefault();
      $('#file-editor-form').requestSubmit();
    }
  });
  $('#file-editor-dialog').addEventListener('close', () => {
    disposeMonacoEditor();
    const shell = $('#file-editor-shell');
    const loading = $('#file-editor-loading');
    const ta = $('#file-editor-content');
    if (shell) shell.hidden = true;
    if (loading) loading.hidden = true;
    if (ta) { ta.hidden = false; ta.value = ''; }
    state.files.editingPath = '';
    showFormError('#file-editor-error', '');
  });
  $('#file-preview-close').addEventListener('click', () => closeDialog('#file-preview-dialog'));
  $('#file-preview-done').addEventListener('click', () => closeDialog('#file-preview-dialog'));
  $('#file-preview-download').addEventListener('click', () => { if (state.files.previewPath) downloadFilePath(state.files.previewPath); });
  $('#file-preview-dialog').addEventListener('close', () => {
    state.files.previewPath = '';
    const img = $('#file-preview-img');
    if (img) img.removeAttribute('src');
  });

  // Docker
  $('#docker-retry-btn').addEventListener('click', loadDocker);
  $('#docker-refresh-btn').addEventListener('click', loadDocker);
  $('#docker-pull-btn').addEventListener('click', onDockerPull);
  $('#docker-prune-containers-btn').addEventListener('click', () => onDockerPrune('containers'));
  $('#docker-prune-images-btn').addEventListener('click', () => onDockerPrune('images'));
  $('#docker-containers-body').addEventListener('click', onDockerTableClick);
  $('#docker-log-close').addEventListener('click', () => closeDialog('#docker-log-dialog'));
  $('#docker-log-done').addEventListener('click', () => closeDialog('#docker-log-dialog'));
  $('#docker-log-refresh').addEventListener('click', loadDockerLogs);

  // 计划任务
  $('#tasks-refresh-btn').addEventListener('click', loadTasks);
  $('#task-create-btn').addEventListener('click', () => openTaskDialog(null));
  $('#tasks-body').addEventListener('click', onTasksTableClick);
  $('#task-edit-close').addEventListener('click', () => closeDialog('#task-edit-dialog'));
  $('#task-edit-cancel').addEventListener('click', () => closeDialog('#task-edit-dialog'));
  $('#task-edit-form').addEventListener('submit', onTaskSaveSubmit);
  $('#task-edit-preset').addEventListener('change', (event) => {
    const val = event.target.value;
    if (val !== 'custom') $('#task-edit-schedule').value = val;
  });
  $('#task-edit-schedule').addEventListener('input', (event) => {
    const val = event.target.value.trim();
    const preset = $('#task-edit-preset');
    const exists = Array.from(preset.options).some((o) => o.value !== 'custom' && o.value === val);
    preset.value = exists ? val : 'custom';
  });
  $('#task-log-close').addEventListener('click', () => closeDialog('#task-log-dialog'));
  $('#task-log-done').addEventListener('click', () => closeDialog('#task-log-dialog'));
  $('#task-log-refresh').addEventListener('click', loadTaskLogContent);
}

/* ---------- 实时监控 ---------- */

function setMonitorStatus(text, cls) {
  const el = $('#monitor-status');
  if (!el) return;
  el.textContent = text;
  el.className = `badge${cls ? ' ' + cls : ''}`;
}

function stopMonitor() {
  const m = state.monitor;
  if (!m) return;
  m.active = false;
  if (m.es) { try { m.es.close(); } catch (_) { /* ignore */ } m.es = null; }
  if (m.retryTimer) { clearTimeout(m.retryTimer); m.retryTimer = null; }
  if (m.pollTimer) { clearInterval(m.pollTimer); m.pollTimer = null; }
  const btn = $('#monitor-toggle-btn');
  if (btn) btn.innerHTML = '<svg class="icon"><use href="#i-pause"/></svg>暂停';
  if (state.route !== 'monitor') setMonitorStatus('未连接', '');
}

function startMonitor() {
  const m = state.monitor;
  if (m.es) { try { m.es.close(); } catch (_) { /* ignore */ } m.es = null; }
  if (m.retryTimer) { clearTimeout(m.retryTimer); m.retryTimer = null; }
  if (m.pollTimer) { clearInterval(m.pollTimer); m.pollTimer = null; }
  m.paused = false;
  m.active = true;
  m.last = null;
  m.history = { cpu: [], mem: [], disk: [], rx: [], tx: [] };
  const btn = $('#monitor-toggle-btn');
  if (btn) {
    btn.disabled = false;
    btn.innerHTML = '<svg class="icon"><use href="#i-pause"/></svg>暂停';
  }
  const upd = $('#monitor-updated');
  if (upd) upd.textContent = '等待数据…';
  const host = $('#monitor-host');
  if (host) host.textContent = '';
  setMonitorStatus('连接中…', '');
  renderMonitor();
  connectMonitorStream();
}

function connectMonitorStream() {
  const m = state.monitor;
  if (m.es) { try { m.es.close(); } catch (_) { /* ignore */ } m.es = null; }
  if (!m.active) return;
  if (typeof window.EventSource !== 'function') {
    const poll = async () => {
      if (!m.active || state.route !== 'monitor') return;
      try {
        const d = await api('/api/monitor');
        pushMonitor(d);
        setMonitorStatus('实时连接', 'badge-ok');
      } catch (ex) {
        if (handleAuthError(ex)) { stopMonitor(); return; }
        setMonitorStatus('连接中断', 'badge-warn');
      }
    };
    poll();
    m.pollTimer = setInterval(poll, 1000);
    return;
  }
  const es = new EventSource('/api/monitor/stream');
  m.es = es;
  es.onopen = () => {
    if (m.es !== es || !m.active) return;
    setMonitorStatus('实时连接', 'badge-ok');
  };
  es.onerror = () => {
    if (m.es !== es || !m.active) return;
    setMonitorStatus('重连中…', 'badge-warn');
  };
  es.addEventListener('metrics', (event) => {
    if (m.es !== es || !m.active || state.route !== 'monitor') return;
    let data = null;
    try { data = JSON.parse(event.data); } catch (_) { return; }
    setMonitorStatus('实时连接', 'badge-ok');
    pushMonitor(data);
  });
}

function toggleMonitor() {
  const m = state.monitor;
  if (!m.active) {
    startMonitor();
    return;
  }
  m.paused = true;
  m.active = false;
  if (m.es) { try { m.es.close(); } catch (_) { /* ignore */ } m.es = null; }
  if (m.retryTimer) { clearTimeout(m.retryTimer); m.retryTimer = null; }
  if (m.pollTimer) { clearInterval(m.pollTimer); m.pollTimer = null; }
  setMonitorStatus('已暂停', 'badge-warn');
  const btn = $('#monitor-toggle-btn');
  if (btn) btn.innerHTML = '<svg class="icon"><use href="#i-play"/></svg>继续';
}

function pushMonitor(data) {
  if (!data) return;
  const m = state.monitor;
  m.last = data;
  const h = m.history;
  const push = (arr, val) => {
    arr.push(Number(val) || 0);
    while (arr.length > m.maxPoints) arr.shift();
  };
  push(h.cpu, data.cpu_percent);
  push(h.mem, data.memory ? data.memory.percent : 0);
  push(h.disk, data.disk ? data.disk.percent : 0);
  push(h.rx, data.net ? data.net.rx_rate : 0);
  push(h.tx, data.net ? data.net.tx_rate : 0);
  renderMonitor();
}

function renderMonitor() {
  const m = state.monitor;
  const h = m.history;
  const d = m.last;
  if (!d) {
    drawMonitorChart('monitor-cpu-chart', [{ values: h.cpu, color: '#2563eb', fill: 'rgba(37,99,235,0.18)' }], 100);
    drawMonitorChart('monitor-mem-chart', [{ values: h.mem, color: '#7c3aed', fill: 'rgba(124,58,237,0.16)' }], 100);
    drawMonitorChart('monitor-net-chart', [
      { values: h.rx, color: '#0284c7', fill: 'rgba(2,132,199,0.12)' },
      { values: h.tx, color: '#059669', fill: 'rgba(5,150,105,0.10)' },
    ], 0);
    drawMonitorChart('monitor-disk-chart', [{ values: h.disk, color: '#d97706', fill: 'rgba(217,119,6,0.16)' }], 100);
    return;
  }
  const setText = (id, text) => { const el = $(id); if (el) el.textContent = text; };
  setText('#monitor-cpu-value', `${(Number(d.cpu_percent) || 0).toFixed(1)}%`);
  setText('#monitor-cpu-sub', `${d.cores} 核 · 1/5/15 分钟负载 ${Number(d.load1).toFixed(2)} / ${Number(d.load5).toFixed(2)} / ${Number(d.load15).toFixed(2)}`);
  setText('#monitor-load', `最近 1 分钟负载 ${Number(d.load1).toFixed(2)}`);

  const mem = d.memory || {};
  const swap = d.swap || {};
  setText('#monitor-mem-value', `${(Number(mem.percent) || 0).toFixed(1)}%`);
  setText('#monitor-mem-sub', `已用 ${fmtBytes(mem.used)} / 总计 ${fmtBytes(mem.total)} · 可用 ${fmtBytes(mem.available)}`);
  const swapText = Number(swap.total) > 0
    ? `交换分区 ${fmtBytes(swap.used)} / ${fmtBytes(swap.total)}（${(Number(swap.percent) || 0).toFixed(1)}%）`
    : '交换分区未启用';
  setText('#monitor-swap', swapText);

  const net = d.net || {};
  setText('#monitor-rx-value', `↓ ${fmtBytes(net.rx_rate)}/s`);
  setText('#monitor-tx-value', `↑ ${fmtBytes(net.tx_rate)}/s`);
  setText('#monitor-net-sub', '全机网卡合计 · 1 秒实时速率');
  setText('#monitor-net-total', `累计接收 ${fmtBytes(net.rx_bytes)} · 累计发送 ${fmtBytes(net.tx_bytes)}`);

  const disk = d.disk || {};
  setText('#monitor-disk-value', `${(Number(disk.percent) || 0).toFixed(1)}%`);
  setText('#monitor-disk-sub', `挂载点 / · 总量 ${fmtBytes(disk.total)}`);
  setText('#monitor-disk-total', `已用 ${fmtBytes(disk.used)} · 可用 ${fmtBytes(disk.free)}`);
  setText('#monitor-updated', `数据时间 ${d.time || '—'}`);
  setText('#monitor-host', d.hostname ? `主机 ${d.hostname}` : '');

  const stats = [
    ['主机名', d.hostname || '—'],
    ['运行时间', fmtDuration(d.uptime_seconds)],
    ['CPU 核心', `${d.cores} 核`],
    ['1 分钟负载', Number(d.load1).toFixed(2)],
    ['可用内存', fmtBytes(mem.available)],
    ['根分区可用', fmtBytes(disk.free)],
  ];
  const host = $('#monitor-stats');
  if (host) {
    host.innerHTML = stats.map(([label, value]) => `<div class="mini-stat"><small>${esc(label)}</small><strong>${esc(value)}</strong></div>`).join('');
  }

  drawMonitorChart('monitor-cpu-chart', [{ values: h.cpu, color: '#2563eb', fill: 'rgba(37,99,235,0.18)' }], 100);
  drawMonitorChart('monitor-mem-chart', [{ values: h.mem, color: '#7c3aed', fill: 'rgba(124,58,237,0.16)' }], 100);
  drawMonitorChart('monitor-net-chart', [
    { values: h.rx, color: '#0284c7', fill: 'rgba(2,132,199,0.12)' },
    { values: h.tx, color: '#059669', fill: 'rgba(5,150,105,0.10)' },
  ], 0);
  drawMonitorChart('monitor-disk-chart', [{ values: h.disk, color: '#d97706', fill: 'rgba(217,119,6,0.16)' }], 100);
}

function niceChartMax(v) {
  if (!(v > 0)) return 1024;
  if (v <= 1024) return 1024;
  const pow = Math.pow(1024, Math.floor(Math.log(v) / Math.log(1024)));
  const n = v / pow;
  let nice = 10;
  if (n <= 1) nice = 1;
  else if (n <= 2) nice = 2;
  else if (n <= 5) nice = 5;
  return nice * pow;
}

function drawMonitorChart(canvasId, series, fixedMax) {
  const canvas = document.getElementById(canvasId);
  if (!canvas) return;
  const rect = canvas.getBoundingClientRect();
  if (rect.width < 10) return;
  const w = rect.width;
  const h = rect.height || 150;
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const bw = Math.round(w * dpr);
  const bh = Math.round(h * dpr);
  if (canvas.width !== bw || canvas.height !== bh) {
    canvas.width = bw;
    canvas.height = bh;
  }
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, w, h);

  const padL = 48, padR = 10, padT = 8, padB = 20;
  const pw = Math.max(10, w - padL - padR);
  const ph = Math.max(10, h - padT - padB);
  const allValues = series.flatMap((s) => s.values).filter((v) => Number.isFinite(v));
  let max = fixedMax || niceChartMax(Math.max(0, ...allValues));

  ctx.font = '10px Inter, "PingFang SC", system-ui, sans-serif';
  ctx.lineWidth = 1;
  for (let i = 0; i <= 4; i++) {
    const y = padT + (ph * i) / 4;
    ctx.strokeStyle = '#e8eef7';
    ctx.beginPath();
    ctx.moveTo(padL, y);
    ctx.lineTo(w - padR, y);
    ctx.stroke();
    const val = max * (1 - i / 4);
    ctx.fillStyle = '#8a99ae';
    ctx.textAlign = 'right';
    ctx.textBaseline = 'middle';
    ctx.fillText(fixedMax ? `${Math.round(val)}%` : fmtBytes(val), padL - 6, y);
  }
  for (let i = 0; i <= 6; i++) {
    const x = padL + (pw * i) / 6;
    ctx.strokeStyle = '#f1f5fb';
    ctx.beginPath();
    ctx.moveTo(x, padT);
    ctx.lineTo(x, padT + ph);
    ctx.stroke();
  }
  ctx.fillStyle = '#9aa8bd';
  ctx.textBaseline = 'bottom';
  ctx.textAlign = 'left';
  ctx.fillText(`-${state.monitor.maxPoints} 秒`, padL, h - 4);
  ctx.textAlign = 'right';
  ctx.fillText('现在', w - padR, h - 4);

  const clamp01 = (v) => Math.min(1, Math.max(0, v / max));
  series.forEach((s) => {
    const vals = (s.values || []).map((v) => Number(v) || 0);
    if (!vals.length) return;
    const points = vals.map((v, i) => {
      const x = padL + (pw * (vals.length === 1 ? 1 : i / (vals.length - 1)));
      const y = padT + ph * (1 - clamp01(v));
      return [x, y];
    });
    if (s.fill) {
      const grad = ctx.createLinearGradient(0, padT, 0, padT + ph);
      grad.addColorStop(0, s.fill);
      grad.addColorStop(1, 'rgba(255,255,255,0)');
      ctx.beginPath();
      points.forEach(([x, y], i) => { if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y); });
      ctx.lineTo(points[points.length - 1][0], padT + ph);
      ctx.lineTo(points[0][0], padT + ph);
      ctx.closePath();
      ctx.fillStyle = grad;
      ctx.fill();
    }
    ctx.beginPath();
    points.forEach(([x, y], i) => { if (i === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y); });
    ctx.strokeStyle = s.color;
    ctx.lineWidth = 2;
    ctx.lineJoin = 'round';
    ctx.lineCap = 'round';
    ctx.stroke();
    const [lx, ly] = points[points.length - 1];
    ctx.beginPath();
    ctx.arc(lx, ly, 3.2, 0, Math.PI * 2);
    ctx.fillStyle = s.color;
    ctx.fill();
    ctx.lineWidth = 1.6;
    ctx.strokeStyle = '#ffffff';
    ctx.stroke();
  });
}

/* ---------- 文件管理 ---------- */

function joinFilePath(dir, name) {
  if (dir === '/') return `/${name}`;
  return `${String(dir).replace(/\/+$/, '')}/${name}`;
}

function isImageFile(name) {
  return /\.(png|jpe?g|gif|webp|bmp|svg|ico)$/i.test(String(name || ''));
}

const MONACO_LANGUAGE_RULES = [
  [/^(dockerfile|containerfile)$/i, 'dockerfile'],
  [/\.(js|mjs|cjs)$/i, 'javascript'],
  [/\.(jsx)$/i, 'javascript'],
  [/\.(ts|mts|cts)$/i, 'typescript'],
  [/\.(tsx)$/i, 'typescript'],
  [/\.(json|jsonc|json5|webmanifest)$/i, 'json'],
  [/\.(html|htm|vue|svelte)$/i, 'html'],
  [/\.(css)$/i, 'css'],
  [/\.(scss)$/i, 'scss'],
  [/\.(less)$/i, 'less'],
  [/\.(md|markdown|mdx)$/i, 'markdown'],
  [/\.(py|pyw)$/i, 'python'],
  [/\.(php|phtml)$/i, 'php'],
  [/\.(xml|svg|plist)$/i, 'xml'],
  [/\.(sql)$/i, 'sql'],
  [/\.(sh|bash|zsh|ksh)$/i, 'shell'],
  [/\.(ya?ml)$/i, 'yaml'],
  [/\.(ini|cfg|conf|properties|env|toml)$/i, 'ini'],
  [/\.(go)$/i, 'go'],
  [/\.(rs)$/i, 'rust'],
  [/\.(java)$/i, 'java'],
  [/\.(c|h)$/i, 'c'],
  [/\.(cpp|cc|cxx|hpp|hh|hxx)$/i, 'cpp'],
  [/\.(cs)$/i, 'csharp'],
  [/\.(rb|rake|gemspec)$/i, 'ruby'],
  [/\.(bat|cmd)$/i, 'bat'],
  [/\.(ps1|psm1|psd1)$/i, 'powershell'],
  [/\.(lua)$/i, 'lua'],
  [/\.(proto)$/i, 'proto'],
  [/\.(graphql|gql)$/i, 'graphql'],
  [/\.(vue)$/i, 'html'],
];

const monacoState = {
  loadPromise: null,
  editor: null,
  model: null,
  languageId: 'plaintext',
};

function monacoLanguageForFile(name) {
  const base = String(name || '').split('/').pop() || '';
  for (const [re, id] of MONACO_LANGUAGE_RULES) {
    if (re.test(base)) return id;
  }
  return 'plaintext';
}

function monacoLanguageLabel(monaco, id) {
  const item = monaco && monaco.languages && monaco.languages.getLanguages
    ? monaco.languages.getLanguages().find((l) => l.id === id)
    : null;
  return (item && item.aliases && item.aliases[0]) || (id === 'plaintext' ? 'Plain Text' : id);
}

function loadMonaco() {
  if (monacoState.loadPromise) return monacoState.loadPromise;
  monacoState.loadPromise = new Promise((resolve, reject) => {
    if (typeof window.require !== 'function') {
      reject(new Error('Monaco 加载器未加载'));
      return;
    }
    try {
      window.require.config({ paths: { vs: '/monaco/vs' } });
    } catch (_) { /* ignore */ }
    let settled = false;
    const timer = setTimeout(() => {
      if (settled) return;
      settled = true;
      reject(new Error('Monaco 编辑器加载超时'));
    }, 20000);
    window.require(['vs/editor/editor.main'], () => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      if (!window.monaco) { reject(new Error('Monaco 编辑器不可用')); return; }
      resolve(window.monaco);
    }, (err) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      reject(err instanceof Error ? err : new Error('Monaco 编辑器加载失败'));
    });
  }).catch((err) => {
    monacoState.loadPromise = null;
    throw err;
  });
  return monacoState.loadPromise;
}

function disposeMonacoEditor() {
  if (monacoState.editor) {
    try { monacoState.editor.dispose(); } catch (_) { /* ignore */ }
    monacoState.editor = null;
  }
  if (monacoState.model) {
    try { monacoState.model.dispose(); } catch (_) { /* ignore */ }
    monacoState.model = null;
  }
  monacoState.languageId = 'plaintext';
  const host = $('#file-editor-monaco');
  if (host) host.innerHTML = '';
}

function updateMonacoStatus() {
  const editor = monacoState.editor;
  if (!editor) return;
  const pos = editor.getPosition();
  const sel = editor.getSelection();
  const model = editor.getModel();
  const posEl = $('#file-editor-status-pos');
  if (posEl) {
    let text = pos ? `Ln ${pos.lineNumber}, Col ${pos.column}` : 'Ln 1, Col 1';
    if (sel && model && !sel.isEmpty()) text += ` (已选 ${model.getValueInRange(sel).length})`;
    posEl.textContent = text;
  }
  const langEl = $('#file-editor-status-lang');
  if (langEl && window.monaco) langEl.textContent = monacoLanguageLabel(window.monaco, monacoState.languageId);
}

function createMonacoEditor(monaco, data, entry) {
  disposeMonacoEditor();
  let langId = monacoLanguageForFile(entry.name || data.path);
  if (!monaco.languages.getLanguages().some((l) => l.id === langId)) langId = 'plaintext';
  monacoState.languageId = langId;
  if (monaco.languages.json && monaco.languages.json.jsonDefaults) {
    try {
      monaco.languages.json.jsonDefaults.setDiagnosticsOptions({
        validate: true,
        allowComments: true,
        trailingCommas: true,
        enableSchemaRequest: false,
      });
    } catch (_) { /* ignore */ }
  }
  const model = monaco.editor.createModel(data.content, langId, monaco.Uri.file(data.path));
  const fontSize = Math.min(24, Math.max(11, Number(localStorage.getItem('tb_editor_font_size')) || 14));
  const editor = monaco.editor.create($('#file-editor-monaco'), {
    model,
    theme: 'vs-dark',
    automaticLayout: true,
    fontSize,
    fontFamily: "'Cascadia Code', 'JetBrains Mono', 'Fira Code', Consolas, 'Courier New', monospace",
    fontLigatures: true,
    tabSize: 2,
    insertSpaces: true,
    detectIndentation: true,
    minimap: { enabled: window.innerWidth >= 720, renderCharacters: false, maxColumn: 80 },
    scrollBeyondLastLine: false,
    smoothScrolling: true,
    cursorBlinking: 'smooth',
    cursorSmoothCaretAnimation: 'on',
    lineNumbersMinChars: 4,
    renderLineHighlight: 'all',
    renderWhitespace: 'selection',
    bracketPairColorization: { enabled: true, independentColorPoolPerBracketType: true },
    guides: { bracketPairs: 'active', bracketPairsHorizontal: true, indentation: true },
    folding: true,
    foldingHighlight: true,
    showFoldingControls: 'mouseover',
    stickyScroll: { enabled: true, maxLineCount: 3 },
    padding: { top: 10, bottom: 10 },
    mouseWheelZoom: true,
    formatOnPaste: true,
    formatOnType: true,
    wordWrap: window.innerWidth < 640 ? 'on' : 'off',
    quickSuggestions: { other: 'on', comments: 'off', strings: 'on' },
    suggestOnTriggerCharacters: true,
    acceptSuggestionOnEnter: 'on',
    tabCompletion: 'on',
    parameterHints: { enabled: true },
    links: true,
    colorDecorators: true,
    contextmenu: true,
    fixedOverflowWidgets: true,
    scrollbar: { verticalScrollbarSize: 10, horizontalScrollbarSize: 10, useShadows: false },
    overviewRulerBorder: false,
    ariaLabel: `代码编辑器：${entry.name || data.path}`,
  });
  monacoState.model = model;
  monacoState.editor = editor;
  editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => {
    const form = $('#file-editor-form');
    if (form) form.requestSubmit();
  });
  editor.onDidChangeCursorSelection(() => updateMonacoStatus());
  updateMonacoStatus();
  return editor;
}

function formatMonacoDocument() {
  const editor = monacoState.editor;
  if (!editor) return;
  const action = editor.getAction('editor.action.formatDocument');
  if (!action || (typeof action.isSupported === 'function' && !action.isSupported())) {
    showToast('当前文件类型不支持自动格式化', 'warn', 3600);
    return;
  }
  Promise.resolve(action.run()).then(() => {
    editor.focus();
    showToast('已格式化文档', 'ok', 2400);
  }).catch((err) => {
    showToast(`格式化失败：${err && err.message ? err.message : '未知错误'}`, 'fail', 4800);
  });
}

function downloadFilePath(path) {
  const a = document.createElement('a');
  a.href = `/api/files/download?path=${encodeURIComponent(path)}`;
  a.download = '';
  document.body.append(a);
  a.click();
  a.remove();
}

function openFilePrompt(opts) {
  return new Promise((resolve) => {
    const dlg = $('#file-prompt-dialog');
    $('#file-prompt-title').textContent = opts.title || '输入';
    const desc = $('#file-prompt-desc');
    if (opts.desc) {
      desc.textContent = opts.desc;
      desc.hidden = false;
    } else {
      desc.hidden = true;
      desc.textContent = '';
    }
    $('#file-prompt-label').textContent = opts.label || '内容';
    const input = $('#file-prompt-input');
    input.value = opts.value || '';
    input.placeholder = opts.placeholder || '';
    if (opts.pattern) input.setAttribute('pattern', opts.pattern);
    else input.removeAttribute('pattern');
    $('#file-prompt-submit').textContent = opts.confirmLabel || '确认';
    $('#file-prompt-error').hidden = true;
    dlg.returnValue = '';
    state.files.promptResolve = resolve;
    dlg.showModal();
    setTimeout(() => { input.focus(); input.select(); }, 20);
  });
}

async function promptFileName(opts, validator) {
  for (;;) {
    const value = await openFilePrompt(opts);
    if (value === null) return null;
    const err = validator ? validator(value) : '';
    if (!err) return value;
    showToast(err, 'warn', 3600);
  }
}

function validateBaseName(name) {
  if (!name) return '名称不能为空';
  if (name === '.' || name === '..') return '名称不能是 . 或 ..';
  if (/[\/\\]/.test(name)) return '名称不能包含斜杠 / 或反斜杠 \\';
  if (name.includes('\0')) return '名称包含非法字符';
  if (name.length > 255) return '名称过长（最多 255 个字符）';
  return '';
}

function showFilesResult(kind, text) {
  const el = $('#files-result');
  if (!el) return;
  if (!text) { el.hidden = true; return; }
  el.className = `result-banner ${kind || ''}`;
  el.textContent = text;
  el.hidden = false;
}

async function loadFiles(path) {
  const target = String(path || '/').trim() || '/';
  state.files.path = target;
  const body = $('#files-body');
  if (body) body.innerHTML = '<tr><td colspan="5" class="empty-row">正在读取目录…</td></tr>';
  setSectionBusy('#files-body', true);
  try {
    const data = await api(`/api/files?path=${encodeURIComponent(target)}${state.files.hidden ? '&hidden=1' : ''}`);
    state.files.path = data.path || target;
    state.files.parent = data.parent || '';
    state.files.entries = Array.isArray(data.entries) ? data.entries : [];
    state.files.truncated = !!data.truncated;
    state.files.filter = '';
    const filterInput = $('#files-filter');
    if (filterInput) filterInput.value = '';
    const pathInput = $('#files-path-input');
    if (pathInput) pathInput.value = state.files.path;
    showFilesResult('', '');
    renderFiles();
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (state.route === 'files') {
      state.files.entries = [];
      state.files.parent = '';
      const summary = $('#files-summary');
      if (summary) summary.textContent = '读取失败';
      if (body) body.innerHTML = `<tr><td colspan="5" class="empty-row">${esc(ex.message)}</td></tr>`;
      const up = $('#files-up-btn');
      if (up) up.disabled = true;
      showFilesResult('fail', ex.message);
    }
    showToast(ex.message, 'fail');
  } finally {
    setSectionBusy('#files-body', false);
  }
}

function renderFiles() {
  const path = state.files.path || '/';
  const all = state.files.entries || [];
  const filter = (state.files.filter || '').trim().toLowerCase();
  const shown = filter ? all.filter((e) => e.name.toLowerCase().includes(filter)) : all;

  const summary = $('#files-summary');
  if (summary) {
    const trunc = state.files.truncated ? ' · 仅显示前 500 项' : '';
    summary.textContent = `${path} · 共 ${all.length} 项${trunc}${filter ? ` · 筛选出 ${shown.length} 项` : ''}`;
  }
  const up = $('#files-up-btn');
  if (up) up.disabled = !state.files.parent;

  const crumbs = $('#files-breadcrumb');
  if (crumbs) {
    let html = '<button type="button" class="crumb-btn" data-crumb="/">/</button>';
    if (path !== '/') {
      const parts = path.split('/').filter(Boolean);
      let acc = '';
      parts.forEach((part, i) => {
        acc += `/${part}`;
        if (i === parts.length - 1) {
          html += `<span class="crumb-sep">/</span><span class="crumb-current">${esc(part)}</span>`;
        } else {
          html += `<span class="crumb-sep">/</span><button type="button" class="crumb-btn" data-crumb="${esc(acc)}">${esc(part)}</button>`;
        }
      });
    }
    crumbs.innerHTML = html;
  }

  const body = $('#files-body');
  if (!body) return;
  if (!shown.length) {
    body.innerHTML = `<tr><td colspan="5" class="empty-row">${all.length ? '没有匹配的文件' : '当前目录为空'}</td></tr>`;
    return;
  }
  body.innerHTML = shown.map((e) => {
    const icon = e.is_dir ? 'i-folder' : 'i-file';
    const linkTag = e.is_symlink ? '<span class="file-symlink-tag">链接</span>' : '';
    const size = e.is_dir ? '—' : fmtBytes(e.size);
    const primaryLabel = isImageFile(e.name) ? '预览' : '编辑';
    const fileActions = e.is_dir
      ? `<button type="button" class="btn btn-outline" data-file-action="rename" data-path="${esc(e.path)}">重命名</button>
         <button type="button" class="btn btn-outline" data-file-action="chmod" data-path="${esc(e.path)}">权限</button>
         <button type="button" class="btn btn-ghost-danger" data-file-action="delete" data-path="${esc(e.path)}">删除</button>`
      : `<button type="button" class="btn btn-outline" data-file-action="edit" data-path="${esc(e.path)}">${primaryLabel}</button>
         <button type="button" class="btn btn-outline" data-file-action="download" data-path="${esc(e.path)}">下载</button>
         <button type="button" class="btn btn-outline" data-file-action="rename" data-path="${esc(e.path)}">重命名</button>
         <button type="button" class="btn btn-outline" data-file-action="chmod" data-path="${esc(e.path)}">权限</button>
         <button type="button" class="btn btn-ghost-danger" data-file-action="delete" data-path="${esc(e.path)}">删除</button>`;
    return `<tr>
      <td><button type="button" class="file-name-btn" data-file-open data-path="${esc(e.path)}" title="${esc(e.path)}">
        <svg class="icon file-type-icon${e.is_dir ? ' dir' : ''}" aria-hidden="true"><use href="#${icon}"/></svg>
        <span>${esc(e.name)}</span>${linkTag}
      </button></td>
      <td>${esc(size)}</td>
      <td><code class="file-mode">${esc(e.mode || '')}</code></td>
      <td>${esc(e.mod_time || '—')}</td>
      <td><div class="file-actions">${fileActions}</div></td>
    </tr>`;
  }).join('');
}

function onFilesTableClick(event) {
  const actionBtn = event.target.closest('[data-file-action]');
  const nameBtn = event.target.closest('[data-file-open]');
  const path = actionBtn ? actionBtn.dataset.path : (nameBtn ? nameBtn.dataset.path : '');
  const entry = (state.files.entries || []).find((e) => e.path === path);
  if (!entry) return;
  if (nameBtn && !actionBtn) {
    if (entry.is_dir) loadFiles(entry.path);
    else openFileEntry(entry);
    return;
  }
  const action = actionBtn.dataset.fileAction;
  if (action === 'edit') openFileEntry(entry);
  else if (action === 'download') downloadFilePath(entry.path);
  else if (action === 'rename') onFileRename(entry);
  else if (action === 'chmod') onFileChmod(entry);
  else if (action === 'delete') onFileDelete(entry);
}

async function onFileMkdir() {
  const name = await promptFileName({
    title: '新建文件夹',
    label: '文件夹名称',
    placeholder: '例如 backup',
    confirmLabel: '创建',
  }, validateBaseName);
  if (name === null) return;
  try {
    await api('/api/files/mkdir', { method: 'POST', body: { path: joinFilePath(state.files.path, name) } });
    showToast(`已创建文件夹 ${name}`, 'ok');
    await loadFiles(state.files.path);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail');
  }
}

async function onFileNewFile() {
  const name = await promptFileName({
    title: '新建文件',
    label: '文件名',
    placeholder: '例如 notes.txt',
    confirmLabel: '创建',
  }, validateBaseName);
  if (name === null) return;
  try {
    const res = await api('/api/files/create', { method: 'POST', body: { path: joinFilePath(state.files.path, name) } });
    showToast(`已创建文件 ${name}`, 'ok');
    await loadFiles(state.files.path);
    if (res && res.entry) openFileEntry(res.entry);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail');
  }
}

async function onFileRename(entry) {
  const name = await promptFileName({
    title: entry.is_dir ? '重命名文件夹' : '重命名文件',
    desc: entry.path,
    label: '新名称',
    value: entry.name,
    confirmLabel: '重命名',
  }, validateBaseName);
  if (name === null || name === entry.name) return;
  try {
    await api('/api/files/rename', { method: 'POST', body: { path: entry.path, new_path: joinFilePath(state.files.path, name) } });
    showToast(`已重命名为 ${name}`, 'ok');
    await loadFiles(state.files.path);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail');
  }
}

async function onFileChmod(entry) {
  const mode = await promptFileName({
    title: '修改权限',
    desc: `${entry.path}（当前 ${entry.perm || entry.mode || '未知'}）`,
    label: '八进制权限（例如 644、755、600）',
    value: entry.perm || '0644',
    placeholder: '0644',
    confirmLabel: '修改权限',
  }, (v) => (/^[0-7]{3,4}$/.test(v) ? '' : '权限必须是 3 或 4 位八进制数字，例如 644 或 0755'));
  if (mode === null) return;
  try {
    const res = await api('/api/files/chmod', { method: 'POST', body: { path: entry.path, mode } });
    showToast(res.message || `权限已修改为 ${mode}`, 'ok');
    await loadFiles(state.files.path);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail');
  }
}

async function onFileDelete(entry) {
  const isDir = entry.is_dir;
  const ok = await confirmDialog({
    title: isDir ? '删除文件夹' : '删除文件',
    message: isDir
      ? `确认删除文件夹「${entry.name}」？目录及内部所有文件都会被递归删除，且不可恢复。`
      : `确认删除文件「${entry.name}」？删除后不可恢复。`,
    confirmLabel: '确认删除',
  });
  if (!ok) return;
  try {
    await api('/api/files/delete', { method: 'POST', body: { path: entry.path, recursive: isDir } });
    showToast(`已删除 ${entry.name}`, 'ok');
    await loadFiles(state.files.path);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail');
  }
}

function openImagePreview(path, name) {
  state.files.previewPath = path;
  $('#file-preview-title').textContent = `图片预览 · ${name}`;
  $('#file-preview-meta').textContent = path;
  const img = $('#file-preview-img');
  img.src = `/api/files/download?path=${encodeURIComponent(path)}`;
  img.alt = name;
  $('#file-preview-dialog').showModal();
}

async function openFileEntry(entry) {
  if (entry.is_dir) { loadFiles(entry.path); return; }
  if (isImageFile(entry.name)) { openImagePreview(entry.path, entry.name); return; }
  try {
    const data = await api(`/api/files/read?path=${encodeURIComponent(entry.path)}`);
    state.files.editingPath = data.path;
    $('#file-editor-title').textContent = `编辑文件 · ${entry.name}`;
    $('#file-editor-meta').textContent = `${data.path} · ${fmtBytes(data.size)} · ${data.mode} · 修改于 ${data.mod_time}`;
    const ta = $('#file-editor-content');
    const shell = $('#file-editor-shell');
    const loading = $('#file-editor-loading');
    const dialog = $('#file-editor-dialog');
    disposeMonacoEditor();
    ta.value = data.content;
    ta.scrollTop = 0;
    ta.hidden = true;
    shell.hidden = true;
    loading.hidden = false;
    showFormError('#file-editor-error', '');
    if (!dialog.open) dialog.showModal();
    try {
      const monaco = await loadMonaco();
      if (state.files.editingPath !== data.path || !dialog.open) return;
      createMonacoEditor(monaco, data, entry);
      loading.hidden = true;
      shell.hidden = false;
      requestAnimationFrame(() => {
        if (monacoState.editor) {
          monacoState.editor.layout();
          monacoState.editor.focus();
        }
      });
    } catch (err) {
      loading.hidden = true;
      shell.hidden = true;
      ta.hidden = false;
      ta.value = data.content;
      setTimeout(() => ta.focus(), 30);
      showToast(`Monaco 加载失败，已切换为纯文本编辑：${err && err.message ? err.message : '未知错误'}`, 'warn', 6000);
    }
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'warn', 6000);
  }
}

async function onFileEditorSubmit(event) {
  event.preventDefault();
  const path = state.files.editingPath;
  if (!path) return;
  const btn = $('#file-editor-save');
  const err = $('#file-editor-error');
  btn.disabled = true;
  btn.textContent = '保存中…';
  err.hidden = true;
  try {
    const content = monacoState.editor && monacoState.editor.getModel()
      ? monacoState.editor.getValue()
      : $('#file-editor-content').value;
    const res = await api('/api/files/write', {
      method: 'POST',
      body: { path, content },
    });
    const savedPath = state.files.path;
    closeDialog('#file-editor-dialog');
    showToast(res.message || '文件已保存', 'ok');
    if (state.route === 'files') await loadFiles(savedPath);
  } catch (ex) {
    if (handleAuthError(ex)) return;
    err.textContent = ex.message;
    err.hidden = false;
  } finally {
    btn.disabled = false;
    btn.textContent = '保存文件';
  }
}

async function uploadSelectedFiles(files) {
  const dir = state.files.path || '/';
  const total = files.length;
  for (let i = 0; i < total; i++) {
    const file = files[i];
    showFilesResult('', `正在上传 ${i + 1}/${total}：${file.name}（${fmtBytes(file.size)}）…`);
    const fd = new FormData();
    fd.append('file', file, file.name);
    try {
      let res;
      try {
        res = await fetch(`/api/files/upload?dir=${encodeURIComponent(dir)}`, {
          method: 'POST',
          body: fd,
          credentials: 'same-origin',
          headers: { Accept: 'application/json', 'X-CSRF-Token': state.csrf },
        });
      } catch (_) {
        throw new Error('上传失败：无法连接到服务器');
      }
      let data = null;
      try { data = await res.json(); } catch (_) { /* ignore */ }
      if (res.status === 401) { handleAuthError({ status: 401 }); return; }
      if (!res.ok) throw new Error((data && data.error) || `上传失败（HTTP ${res.status}）`);
    } catch (ex) {
      showFilesResult('fail', ex.message);
      showToast(ex.message, 'fail', 6000);
      await loadFiles(dir);
      return;
    }
  }
  showFilesResult('ok', `已上传 ${total} 个文件`);
  showToast(`已上传 ${total} 个文件`, 'ok');
  await loadFiles(dir);
  setTimeout(() => { if (state.route === 'files') showFilesResult('', ''); }, 4000);
}

/* ---------- Docker ---------- */

function showDockerResult(kind, text) {
  const el = $('#docker-result');
  if (!el) return;
  if (!text) { el.hidden = true; return; }
  el.className = `result-banner ${kind || ''}`;
  el.textContent = text;
  el.hidden = false;
}

async function loadDocker() {
  setSectionBusy('#docker-content', true);
  try {
    const data = await api('/api/docker');
    state.docker.data = data;
    renderDocker();
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showDockerResult('fail', ex.message);
    const empty = $('#docker-empty');
    const content = $('#docker-content');
    if (empty) empty.hidden = false;
    if (content) content.hidden = true;
    const msg = $('#docker-empty-msg');
    if (msg) msg.textContent = ex.message;
    showToast(ex.message, 'fail');
  } finally {
    setSectionBusy('#docker-content', false);
  }
}

function renderDocker() {
  const d = state.docker.data;
  if (!d) return;
  const empty = $('#docker-empty');
  const content = $('#docker-content');
  if (!d.available) {
    empty.hidden = false;
    content.hidden = true;
    $('#docker-empty-msg').textContent = d.message || 'Docker 服务不可用';
    return;
  }
  empty.hidden = true;
  content.hidden = false;

  const counts = d.counts || {};
  const stats = [
    ['容器总数', counts.containers || 0],
    ['运行中', counts.running || 0],
    ['已停止/其他', counts.stopped || 0],
    ['已暂停', counts.paused || 0],
    ['本地镜像', counts.images || 0],
    ['Docker 版本', d.version || '—'],
  ];
  $('#docker-stats').innerHTML = stats.map(([label, value]) => `<div class="mini-stat"><small>${esc(label)}</small><strong>${esc(value)}</strong></div>`).join('');
  $('#docker-containers-summary').textContent = `共 ${counts.containers || 0} 个容器 · 运行 ${counts.running || 0} 个 · 已停止/其他 ${counts.stopped || 0} 个`;

  const body = $('#docker-containers-body');
  const containers = d.containers || [];
  if (!containers.length) {
    body.innerHTML = '<tr><td colspan="6" class="empty-row">还没有容器，点击右上角「拉取镜像」后可通过 SSH 终端运行 docker run 创建容器。</td></tr>';
  } else {
    body.innerHTML = containers.map((c) => {
      const cls = c.lifecycle === 'running' ? 'badge-ok'
        : (c.lifecycle === 'paused' || c.lifecycle === 'restarting') ? 'badge-warn'
          : c.lifecycle === 'dead' ? 'badge-danger' : 'badge-off';
      const stateLabel = { running: '运行中', paused: '已暂停', restarting: '重启中', dead: '异常', created: '已创建', exited: '已停止' }[c.lifecycle] || c.state || '未知';
      const actions = [];
      const add = (act, label, extra = '') => actions.push(`<button type="button" class="btn btn-outline${extra}" data-docker-action="${act}" data-id="${esc(c.id)}" data-name="${esc(c.name)}">${label}</button>`);
      if (c.lifecycle === 'running') {
        add('stop', '停止');
        add('restart', '重启');
        add('pause', '暂停');
      } else if (c.lifecycle === 'paused') {
        add('unpause', '恢复');
        add('stop', '停止');
      } else if (c.lifecycle === 'restarting') {
        add('stop', '停止');
        add('restart', '重启');
      } else {
        add('start', '启动');
      }
      add('logs', '日志');
      add('remove', '删除', ' btn-ghost-danger');
      return `<tr>
        <td><div class="docker-name"><strong>${esc(c.name || '未命名')}</strong><small>${esc(c.short_id || c.id.slice(0, 12))}</small></div></td>
        <td><div class="docker-image">${esc(c.image || '—')}</div></td>
        <td class="docker-status-cell"><span class="badge ${cls}">${esc(stateLabel)}</span><small>${esc(c.status || '')}</small></td>
        <td><div class="docker-ports">${esc(c.ports || '—')}</div></td>
        <td>${esc(c.created_at || c.running_for || '—')}</td>
        <td><div class="docker-actions">${actions.join('')}</div></td>
      </tr>`;
    }).join('');
  }

  const images = d.images || [];
  $('#docker-images-summary').textContent = `共 ${counts.images || 0} 个本地镜像${d.images_truncated ? '（仅显示前 120 个）' : ''}`;
  const imgBody = $('#docker-images-body');
  if (!images.length) {
    imgBody.innerHTML = '<tr><td colspan="5" class="empty-row">还没有本地镜像</td></tr>';
  } else {
    imgBody.innerHTML = images.map((img) => `<tr>
      <td>${esc(img.repository || '<none>')}</td>
      <td><code>${esc(img.tag || '<none>')}</code></td>
      <td><code>${esc(img.short_id || '')}</code></td>
      <td>${esc(img.size || '—')}</td>
      <td>${esc(img.created_since || '—')}</td>
    </tr>`).join('');
  }
}

async function onDockerTableClick(event) {
  const btn = event.target.closest('[data-docker-action]');
  if (!btn) return;
  const id = btn.dataset.id;
  const name = btn.dataset.name || id.slice(0, 12);
  const action = btn.dataset.dockerAction;
  if (action === 'logs') { openDockerLogs(id, name); return; }
  if (action === 'stop') {
    const ok = await confirmDialog({ title: '停止容器', message: `确认停止容器「${name}」？`, confirmLabel: '确认停止' });
    if (!ok) return;
  }
  if (action === 'remove') {
    const ok = await confirmDialog({ title: '删除容器', message: `确认删除容器「${name}」？将强制执行 docker rm -f，容器内未持久化的数据会丢失。`, confirmLabel: '确认删除' });
    if (!ok) return;
  }
  const original = btn.textContent;
  btn.disabled = true;
  btn.textContent = '处理中…';
  try {
    const res = await api('/api/docker/action', { method: 'POST', body: { id, action } });
    showToast(`容器 ${name}：${res.message || '操作成功'}`, 'ok');
    showDockerResult('ok', `容器 ${name}：${res.message || '操作成功'}`);
    await loadDocker();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showToast(ex.message, 'fail', 6000);
    showDockerResult('fail', ex.message);
    btn.disabled = false;
    btn.textContent = original;
  }
}

function openDockerLogs(id, name) {
  state.docker.logsId = id;
  state.docker.logsName = name;
  $('#docker-log-title').textContent = `容器日志 · ${name}`;
  $('#docker-log-meta').textContent = `ID ${String(id).slice(0, 12)} · 最近 200 行`;
  $('#docker-log-content').textContent = '正在读取日志…';
  $('#docker-log-dialog').showModal();
  loadDockerLogs();
}

async function loadDockerLogs() {
  const id = state.docker.logsId;
  if (!id) return;
  const pre = $('#docker-log-content');
  pre.textContent = '正在读取日志…';
  try {
    const res = await api(`/api/docker/logs?id=${encodeURIComponent(id)}&lines=200`);
    pre.textContent = res.content || '（容器暂无日志输出）';
    $('#docker-log-meta').textContent = `${res.source || `ID ${String(id).slice(0, 12)}`}${res.truncated ? ' · 输出较长已截断' : ''}`;
  } catch (ex) {
    if (handleAuthError(ex)) return;
    pre.textContent = `读取日志失败：${ex.message}`;
  }
}

async function onDockerPull() {
  const image = await promptFileName({
    title: '拉取镜像',
    desc: '使用 docker pull 从镜像仓库拉取镜像，最多等待 2 分钟。',
    label: '镜像名称（含标签）',
    placeholder: 'nginx:latest',
    confirmLabel: '开始拉取',
  }, (v) => (/^[a-zA-Z0-9][a-zA-Z0-9._/:@-]{0,254}$/.test(v) ? '' : '镜像名称格式不正确，例如 nginx:latest'));
  if (image === null) return;
  showDockerResult('', `正在拉取镜像 ${image}，请稍候…`);
  try {
    const res = await api('/api/docker/pull', { method: 'POST', body: { image }, timeout: 170000 });
    showDockerResult('ok', `镜像 ${image} 拉取完成`);
    showToast(`镜像 ${image} 拉取完成`, 'ok');
    await loadDocker();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showDockerResult('fail', ex.message);
    showToast(ex.message, 'fail', 6000);
  }
}

async function onDockerPrune(kind) {
  const label = kind === 'containers' ? '所有已停止的容器' : '所有悬空（未被使用）的镜像';
  const ok = await confirmDialog({
    title: kind === 'containers' ? '清理停止容器' : '清理悬空镜像',
    message: `确认清理${label}？此操作不可恢复。`,
    confirmLabel: '确认清理',
  });
  if (!ok) return;
  showDockerResult('', '正在清理…');
  try {
    const res = await api('/api/docker/prune', { method: 'POST', body: { kind } });
    const out = res.output || res.message || '清理完成';
    showDockerResult('ok', out);
    showToast('清理完成', 'ok');
    await loadDocker();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showDockerResult('fail', ex.message);
    showToast(ex.message, 'fail', 6000);
  }
}

/* ---------- 计划任务 ---------- */

function describeCron(expr) {
  const fields = String(expr || '').trim().split(/\s+/);
  if (fields.length !== 5) return '自定义计划';
  const [mi, ho, dom, mon, dow] = fields;
  if (mi === '*' && ho === '*' && dom === '*' && mon === '*' && dow === '*') return '每分钟';
  const step = mi.match(/^\*\/(\d+)$/);
  if (step && ho === '*' && dom === '*' && mon === '*' && dow === '*') return `每 ${step[1]} 分钟`;
  if (mi === '0' && ho === '*' && dom === '*' && mon === '*' && dow === '*') return '每小时整点';
  if (/^\d+$/.test(mi) && /^\d+$/.test(ho) && dom === '*' && mon === '*' && dow === '*') {
    return `每天 ${String(ho).padStart(2, '0')}:${String(mi).padStart(2, '0')}`;
  }
  if (/^\d+$/.test(mi) && /^\d+$/.test(ho) && dom === '*' && mon === '*' && /^\d$/.test(dow)) {
    const wd = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
    const idx = Number(dow) === 7 ? 0 : Number(dow);
    return `每${wd[idx]} ${String(ho).padStart(2, '0')}:${String(mi).padStart(2, '0')}`;
  }
  if (/^\d+$/.test(mi) && /^\d+$/.test(ho) && /^\d+$/.test(dom) && mon === '*' && dow === '*') {
    return `每月 ${dom} 日 ${String(ho).padStart(2, '0')}:${String(mi).padStart(2, '0')}`;
  }
  return '自定义 cron 计划';
}

function showTasksResult(kind, text) {
  const el = $('#tasks-result');
  if (!el) return;
  if (!text) { el.hidden = true; return; }
  el.className = `result-banner ${kind || ''}`;
  el.textContent = text;
  el.hidden = false;
}

async function loadTasks() {
  const body = $('#tasks-body');
  if (body && !(state.tasks.list || []).length) {
    body.innerHTML = '<tr><td colspan="6" class="empty-row">正在读取计划任务…</td></tr>';
  }
  setSectionBusy('#tasks-body', true);
  try {
    const data = await api('/api/tasks');
    state.tasks.list = Array.isArray(data.tasks) ? data.tasks : [];
    state.tasks.cron = data.cron || { active: false, message: '未知状态' };
    renderTasks();
    setUpdated();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    if (state.route === 'tasks') {
      showTasksResult('fail', ex.message);
      if (body) body.innerHTML = `<tr><td colspan="6" class="empty-row">${esc(ex.message)}</td></tr>`;
    }
    showToast(ex.message, 'fail');
  } finally {
    setSectionBusy('#tasks-body', false);
  }
}

function renderTasks() {
  const list = state.tasks.list || [];
  const cron = state.tasks.cron || {};
  const banner = $('#tasks-cron-banner');
  if (banner) {
    banner.className = `result-banner ${cron.active ? 'ok' : 'warn'}`;
    banner.textContent = `Cron 状态：${cron.message || '未知'}`;
  }
  const enabledCount = list.filter((t) => t.enabled).length;
  const summary = $('#tasks-summary');
  if (summary) summary.textContent = `共 ${list.length} 个任务，已启用 ${enabledCount} 个 · 配置文件 /etc/cron.d/toolbox-tasks`;

  const body = $('#tasks-body');
  if (!body) return;
  if (!list.length) {
    body.innerHTML = '<tr><td colspan="6" class="empty-row">还没有计划任务，点击右上角「新建任务」创建第一个定时任务。</td></tr>';
    return;
  }
  body.innerHTML = list.map((t) => {
    const statusCls = t.enabled ? 'badge-ok' : 'badge-off';
    let lastHtml = '<span class="muted">从未运行</span>';
    if (t.last_run) {
      const dur = Number(t.last_duration_ms) > 0 ? ` · ${(Number(t.last_duration_ms) / 1000).toFixed(2)}s` : '';
      let st = '<span class="task-last-status ok">成功</span>';
      if (t.last_status === 'failed') st = `<span class="task-last-status fail">失败 · 退出码 ${esc(t.last_exit)}</span>`;
      else if (t.last_status === 'timeout') st = '<span class="task-last-status timeout">执行超时</span>';
      lastHtml = `<span class="task-last-time">${esc(t.last_run)}</span>${st}${dur ? `<span class="muted">${esc(dur)}</span>` : ''}`;
    }
    return `<tr>
      <td><div class="task-name"><strong>${esc(t.name)}</strong><small>${esc(t.id)}</small></div></td>
      <td><code>${esc(t.schedule)}</code><span class="task-schedule-desc">${esc(describeCron(t.schedule))}</span></td>
      <td><code class="task-cmd" title="${esc(t.command)}">${esc(t.command)}</code></td>
      <td><span class="badge ${statusCls}">${t.enabled ? '已启用' : '已禁用'}</span></td>
      <td>${lastHtml}</td>
      <td><div class="task-actions">
        <button type="button" class="btn btn-primary" data-task-action="run" data-id="${esc(t.id)}">立即运行</button>
        <button type="button" class="btn btn-outline" data-task-action="logs" data-id="${esc(t.id)}">日志</button>
        <button type="button" class="btn btn-outline" data-task-action="toggle" data-id="${esc(t.id)}">${t.enabled ? '禁用' : '启用'}</button>
        <button type="button" class="btn btn-outline" data-task-action="edit" data-id="${esc(t.id)}">编辑</button>
        <button type="button" class="btn btn-ghost-danger" data-task-action="delete" data-id="${esc(t.id)}">删除</button>
      </div></td>
    </tr>`;
  }).join('');
}

function openTaskDialog(task) {
  $('#task-edit-title').textContent = task ? '编辑计划任务' : '新建计划任务';
  $('#task-edit-id').value = task ? task.id : '';
  $('#task-edit-name').value = task ? task.name : '';
  const schedule = task ? task.schedule : '0 3 * * *';
  $('#task-edit-schedule').value = schedule;
  const preset = $('#task-edit-preset');
  const exists = Array.from(preset.options).some((o) => o.value !== 'custom' && o.value === schedule);
  preset.value = exists ? schedule : 'custom';
  $('#task-edit-command').value = task ? task.command : '';
  $('#task-edit-workdir').value = task ? (task.workdir || '') : '';
  $('#task-edit-enabled').checked = task ? !!task.enabled : true;
  showFormError('#task-edit-error', '');
  $('#task-edit-dialog').showModal();
  setTimeout(() => $('#task-edit-name').focus(), 30);
}

async function onTaskSaveSubmit(event) {
  event.preventDefault();
  const err = $('#task-edit-error');
  const name = $('#task-edit-name').value.trim();
  const schedule = $('#task-edit-schedule').value.trim().split(/\s+/).filter(Boolean).join(' ');
  const command = $('#task-edit-command').value.trim();
  const workdir = $('#task-edit-workdir').value.trim();
  const enabled = $('#task-edit-enabled').checked;
  const id = $('#task-edit-id').value;
  if (!name) { showFormError('#task-edit-error', '请输入任务名称'); return; }
  if (schedule.split(' ').length !== 5) { showFormError('#task-edit-error', 'cron 表达式必须包含 5 段：分 时 日 月 周'); return; }
  if (!command) { showFormError('#task-edit-error', '请输入要执行的命令'); return; }
  const btn = $('#task-edit-save');
  btn.disabled = true;
  btn.textContent = '保存中…';
  err.hidden = true;
  try {
    const res = await api('/api/tasks/save', {
      method: 'POST',
      body: { id, name, schedule, command, workdir, enabled },
    });
    closeDialog('#task-edit-dialog');
    showToast(res.message || '计划任务已保存', 'ok');
    await loadTasks();
  } catch (ex) {
    if (handleAuthError(ex)) return;
    showFormError('#task-edit-error', ex.message);
  } finally {
    btn.disabled = false;
    btn.textContent = '保存任务';
  }
}

async function onTasksTableClick(event) {
  const btn = event.target.closest('[data-task-action]');
  if (!btn) return;
  const id = btn.dataset.id;
  const task = (state.tasks.list || []).find((t) => t.id === id);
  if (!task) return;
  const action = btn.dataset.taskAction;
  if (action === 'edit') { openTaskDialog(task); return; }
  if (action === 'logs') { openTaskLogDialog(task); return; }
  if (action === 'run') {
    if (state.tasks.runningId) { showToast('已有任务正在运行，请稍候', 'warn'); return; }
    state.tasks.runningId = id;
    const original = btn.textContent;
    btn.disabled = true;
    btn.textContent = '运行中…';
    showTasksResult('', `正在运行任务「${task.name}」，最长等待 60 秒…`);
    try {
      const res = await api('/api/tasks/run', { method: 'POST', body: { id }, timeout: 75000 });
      const message = res.ok
        ? `任务「${task.name}」执行成功（耗时 ${(Number(res.duration_ms) / 1000).toFixed(2)} 秒）`
        : `任务「${task.name}」执行失败（退出码 ${res.exit_code}${res.timed_out ? '，执行超时' : ''}）`;
      showTasksResult(res.ok ? 'ok' : 'fail', message);
      showToast(message, res.ok ? 'ok' : 'fail', 5000);
      await loadTasks();
      openTaskLogDialog(task, res.output || '（无输出）', `运行结果 · ${task.name}`);
    } catch (ex) {
      if (handleAuthError(ex)) return;
      showTasksResult('fail', ex.message);
      showToast(ex.message, 'fail', 6000);
      btn.disabled = false;
      btn.textContent = original;
    } finally {
      state.tasks.runningId = '';
    }
    return;
  }
  if (action === 'toggle') {
    try {
      const res = await api('/api/tasks/toggle', { method: 'POST', body: { id, enabled: !task.enabled } });
      showToast(res.message || (task.enabled ? '已禁用任务' : '已启用任务'), 'ok');
      await loadTasks();
    } catch (ex) {
      if (handleAuthError(ex)) return;
      showToast(ex.message, 'fail');
    }
    return;
  }
  if (action === 'delete') {
    const ok = await confirmDialog({
      title: '删除计划任务',
      message: `确认删除任务「${task.name}」？对应 cron 条目和运行日志会一并删除。`,
      confirmLabel: '确认删除',
    });
    if (!ok) return;
    try {
      await api('/api/tasks/delete', { method: 'POST', body: { id } });
      showToast(`已删除任务「${task.name}」`, 'ok');
      await loadTasks();
    } catch (ex) {
      if (handleAuthError(ex)) return;
      showToast(ex.message, 'fail');
    }
  }
}

function openTaskLogDialog(task, content, title) {
  state.tasks.logsId = task.id;
  state.tasks.logsName = task.name;
  $('#task-log-title').textContent = title || `任务日志 · ${task.name}`;
  $('#task-log-meta').textContent = `ID ${task.id} · 计划 ${task.schedule}`;
  $('#task-log-content').textContent = content || '正在读取日志…';
  $('#task-log-dialog').showModal();
  if (content === undefined) loadTaskLogContent();
}

async function loadTaskLogContent() {
  const id = state.tasks.logsId;
  if (!id) return;
  const pre = $('#task-log-content');
  pre.textContent = '正在读取日志…';
  try {
    const res = await api(`/api/tasks/log?id=${encodeURIComponent(id)}&lines=300`);
    pre.textContent = res.content || '暂无运行日志。';
    const task = (state.tasks.list || []).find((t) => t.id === id);
    $('#task-log-meta').textContent = `${res.source || `ID ${id}`}${task ? ` · 计划 ${task.schedule}` : ''}${res.truncated ? ' · 已截断' : ''}`;
  } catch (ex) {
    if (handleAuthError(ex)) return;
    pre.textContent = `读取日志失败：${ex.message}`;
  }
}
