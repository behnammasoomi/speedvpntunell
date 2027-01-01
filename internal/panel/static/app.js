/* SpeedVPN Tunnel Panel — core shell, helpers, router (vanilla JS, no external deps) */
(function () {
  'use strict';

  function meta(name) {
    var el = document.querySelector('meta[name="' + name + '"]');
    return el ? (el.content || '') : '';
  }

  var BASE = meta('svp-base').replace(/\/+$/, '');
  var PRODUCT = 'SpeedVPN Tunnel Panel';

  var state = {
    csrf: meta('svp-csrf'),
    user: meta('svp-user'),
    version: meta('svp-version'),
    me: null,
    overview: null,
    nodes: [],
    tunnels: [],
    engines: [],
    dryRun: false,
    nodeSeenAt: 0,
    tunnelSeenAt: 0,
    engineSeenAt: 0
  };

  /* ------------------------------------------------------------------ *
   *  small utilities
   * ------------------------------------------------------------------ */

  function esc(v) {
    return String(v === null || v === undefined ? '' : v).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  function fa(n, digits) {
    var num = Number(n || 0);
    if (!isFinite(num)) num = 0;
    try {
      return num.toLocaleString('fa-IR', {
        maximumFractionDigits: digits === undefined ? 0 : digits,
        minimumFractionDigits: digits === undefined ? 0 : digits
      });
    } catch (e) {
      return String(num);
    }
  }

  function fmtBytes(n) {
    n = Number(n || 0);
    if (!isFinite(n) || n <= 0) return '۰ B';
    if (n < 1024) return fa(n, 0) + ' B';
    var units = ['KB', 'MB', 'GB', 'TB', 'PB'];
    var i = -1;
    do { n = n / 1024; i++; } while (n >= 1024 && i < units.length - 1);
    return fa(n, n >= 100 ? 0 : 1) + ' ' + units[i];
  }

  function fmtRate(n) {
    return fmtBytes(n) + '/s';
  }

  // num wraps a formatted number/unit in an LTR isolated span so RTL layout
  // never reorders digits, units or arrows inside mixed Persian text.
  function num(v) {
    return '<span class="num" dir="ltr">' + esc(v) + '</span>';
  }

  function fmtNum(n, d) {
    var num = Number(n);
    if (!isFinite(num)) return '—';
    return fa(num, d === undefined ? 1 : d);
  }

  function pct(used, total) {
    used = Number(used || 0); total = Number(total || 0);
    if (total <= 0) return 0;
    return Math.max(0, Math.min(100, (used / total) * 100));
  }

  function fmtDate(iso) {
    if (!iso) return '—';
    var d = new Date(iso);
    if (isNaN(d.getTime()) || d.getUTCFullYear() < 2000) return '—';
    try {
      return d.toLocaleString('fa-IR', {
        year: 'numeric', month: '2-digit', day: '2-digit',
        hour: '2-digit', minute: '2-digit', second: '2-digit'
      });
    } catch (e) {
      return d.toLocaleString();
    }
  }

  function timeAgo(iso) {
    if (!iso) return '—';
    var d = new Date(iso);
    if (isNaN(d.getTime()) || d.getUTCFullYear() < 2000) return '—';
    var diff = Math.max(0, Math.floor((Date.now() - d.getTime()) / 1000));
    if (diff < 10) return 'لحظاتی پیش';
    if (diff < 60) return fa(diff) + ' ثانیه پیش';
    if (diff < 3600) return fa(Math.floor(diff / 60)) + ' دقیقه پیش';
    if (diff < 86400) return fa(Math.floor(diff / 3600)) + ' ساعت پیش';
    return fa(Math.floor(diff / 86400)) + ' روز پیش';
  }

  function fmtUptime(sec) {
    sec = Number(sec || 0);
    if (!isFinite(sec) || sec <= 0) return '—';
    var d = Math.floor(sec / 86400);
    var h = Math.floor((sec % 86400) / 3600);
    var m = Math.floor((sec % 3600) / 60);
    if (d > 0) return fa(d) + ' روز و ' + fa(h) + ' ساعت';
    if (h > 0) return fa(h) + ' ساعت و ' + fa(m) + ' دقیقه';
    return fa(m) + ' دقیقه';
  }

  function meterClass(p) {
    if (p >= 90) return 'err';
    if (p >= 75) return 'warn';
    return '';
  }

  function meter(label, used, total, suffix) {
    var p = pct(used, total);
    var text = total > 0
      ? fmtBytes(used) + ' از ' + fmtBytes(total) + ' (' + fa(p) + '٪)'
      : 'نامشخص';
    return '<div class="meter-row"><div class="row"><span>' + esc(label) + '</span><span>' + esc(text) + (suffix || '') + '</span></div>' +
      '<div class="meter ' + meterClass(p) + '"><i style="width:' + p.toFixed(1) + '%"></i></div></div>';
  }

  function fmtMs(v) {
    v = Number(v);
    if (!isFinite(v) || v <= 0) return '—';
    return fa(v, v >= 100 ? 0 : 1) + ' ms';
  }

  /* ------------------------------------------------------------------ *
   *  icons
   * ------------------------------------------------------------------ */

  var ICONS = {
    dashboard: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
    tunnels: '<path d="M7 7h13M17 7l-3-3M17 7l-3 3"/><path d="M17 17H4M7 17l3-3M7 17l3 3"/>',
    nodes: '<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01M11 7.5h5M11 16.5h5"/>',
    path: '<path d="M3 12h4l3-7 4 14 3-7h4"/>',
    backup: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v6c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 11v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/>',
    logs: '<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6M8 13h8M8 17h6"/>',
    settings: '<path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/>',
    xui: '<rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01M11 7h6M11 17h6"/>',
    customers: '<circle cx="9" cy="8" r="3.2"/><path d="M2.5 20c0-3.4 2.9-5.4 6.5-5.4s6.5 2 6.5 5.4"/><path d="M16 5.2a3.2 3.2 0 0 1 0 6.1M18.5 14.9c1.9.7 3 2.2 3 4.6"/>',
    account: '<circle cx="12" cy="8" r="4"/><path d="M4 21c0-4 3.6-6 8-6s8 2 8 6"/>',
    diagnostics: '<path d="M9 3h6l1 4h3l-1 5 1 5h-3l-1 4H9l-1-4H5l1-5-1-5h3z"/><path d="M12 9v6M9 12h6"/>',
    help: '<path d="M4 5a2 2 0 0 1 2-2h13v16H6a2 2 0 0 0-2 2z"/><path d="M4 19a2 2 0 0 1 2-2h13"/>',
    logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="M16 17l5-5-5-5M21 12H9"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    refresh: '<path d="M21 12a9 9 0 1 1-2.6-6.4"/><path d="M21 3v6h-6"/>',
    trash: '<path d="M3 6h18M8 6V4h8v2M6 6l1 14h10l1-14M10 11v6M14 11v6"/>',
    edit: '<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4z"/>',
    play: '<path d="M6 4l14 8-14 8z"/>',
    stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
    restart: '<path d="M3 12a9 9 0 1 0 3-6.7"/><path d="M3 4v5h5"/>',
    check: '<path d="M4 12l5 5L20 6"/>',
    copy: '<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
    cpu: '<rect x="7" y="7" width="10" height="10" rx="2"/><path d="M9 2v3M15 2v3M9 19v3M15 19v3M2 9h3M2 15h3M19 9h3M19 15h3"/>',
    globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.5 3 14 0 18M12 3c-3 3.5-3 14 0 18"/>',
    shield: '<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/><path d="M9 12l2 2 4-4"/>',
    upload: '<path d="M12 16V4M7 9l5-5 5 5M4 20h16"/>',
    download: '<path d="M12 4v12M7 11l5 5 5-5M4 20h16"/>',
    wrench: '<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18v3h3l6.3-6.3a4 4 0 0 0 5.4-5.4l-2.5 2.5-2.5-2.5 2.5-2.5z"/>'
  };

  function icon(name, cls) {
    var p = ICONS[name];
    if (!p) return '';
    return '<svg class="' + (cls || '') + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + p + '</svg>';
  }

  /* ------------------------------------------------------------------ *
   *  API
   * ------------------------------------------------------------------ */

  function toLogin() {
    window.location.replace(BASE + '/login');
  }

  function parseBody(res) {
    return res.text().then(function (txt) {
      var data = {};
      if (txt) { try { data = JSON.parse(txt); } catch (e) { data = {}; } }
      if (!res.ok) {
        var err = new Error((data && data.error) || ('خطای سرور (HTTP ' + res.status + ')'));
        err.status = res.status;
        err.data = data;
        throw err;
      }
      return data;
    });
  }

  function api(path, opts) {
    opts = opts || {};
    var method = (opts.method || 'GET').toUpperCase();
    var headers = { 'Accept': 'application/json' };
    var init = { method: method, headers: headers, credentials: 'same-origin', cache: 'no-store' };
    if (opts.body !== undefined) {
      headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(opts.body);
    }
    if (method !== 'GET' && method !== 'HEAD') headers['X-CSRF-Token'] = state.csrf;
    return fetch(BASE + '/api' + path, init).then(function (res) {
      if (res.status === 401) {
        toLogin();
        return Promise.reject(new Error('نشست شما منقضی شده است؛ در حال انتقال به صفحه ورود…'));
      }
      return parseBody(res);
    }, function () {
      throw new Error('ارتباط با سرور برقرار نشد؛ اتصال شبکه را بررسی کنید.');
    });
  }

  function exportBackup(password) {
    return fetch(BASE + '/api/backup/export', {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        'Content-Type': 'application/json',
        'Accept': 'application/json, application/octet-stream',
        'X-CSRF-Token': state.csrf
      },
      body: JSON.stringify({ password: password })
    }).then(function (res) {
      if (res.status === 401) { toLogin(); return Promise.reject(new Error('نشست منقضی شد')); }
      if (!res.ok) return parseBody(res);
      var cd = res.headers.get('Content-Disposition') || '';
      var m = /filename="?([^";]+)"?/i.exec(cd);
      return res.blob().then(function (blob) {
        return { blob: blob, filename: m ? m[1] : 'speedvpntunell-backup.svpnbk' };
      });
    });
  }

  function saveBlob(blob, filename) {
    var url = URL.createObjectURL(blob);
    var a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    setTimeout(function () {
      document.body.removeChild(a);
      URL.revokeObjectURL(url);
    }, 1500);
  }

  function readFileBase64(file) {
    return new Promise(function (resolve, reject) {
      var r = new FileReader();
      r.onload = function () {
        var s = String(r.result || '');
        var i = s.indexOf(',');
        resolve(i >= 0 ? s.slice(i + 1) : s);
      };
      r.onerror = function () { reject(new Error('خواندن فایل ناموفق بود')); };
      r.readAsDataURL(file);
    });
  }

  /* ------------------------------------------------------------------ *
   *  toasts / modal / confirm / copy
   * ------------------------------------------------------------------ */

  function toast(msg, type, ms) {
    var box = document.getElementById('toasts');
    if (!box) return;
    var el = document.createElement('div');
    el.className = 'toast ' + (type || 'ok');
    el.textContent = msg;
    box.appendChild(el);
    var ttl = ms || (type === 'err' ? 8000 : 4500);
    setTimeout(function () {
      el.style.opacity = '0';
      el.style.transition = 'opacity 0.3s';
      setTimeout(function () { if (el.parentNode) el.parentNode.removeChild(el); }, 320);
    }, ttl);
  }

  var modalState = { onClose: null };

  function closeModal(result) {
    var root = document.getElementById('modal-root');
    if (root) root.innerHTML = '';
    document.body.classList.remove('modal-open');
    var cb = modalState.onClose;
    modalState.onClose = null;
    if (cb) cb(result);
  }

  function modal(opts) {
    closeModal();
    var root = document.getElementById('modal-root');
    if (!root) return null;
    var wrap = document.createElement('div');
    wrap.className = 'modal-backdrop';
    wrap.innerHTML = '<div class="modal' + (opts.wide ? ' modal-wide' : '') + '" role="dialog" aria-modal="true">' +
      '<div class="modal-head"><h3>' + esc(opts.title || '') + '</h3>' +
      '<button type="button" class="icon-btn" data-modal-close aria-label="بستن">✕</button></div>' +
      '<div class="modal-body">' + (opts.body || '') + '</div></div>';
    root.appendChild(wrap);
    document.body.classList.add('modal-open');
    modalState.onClose = opts.onClose || null;
    wrap.addEventListener('mousedown', function (ev) {
      if (ev.target === wrap) closeModal(false);
    });
    wrap.querySelectorAll('[data-modal-close]').forEach(function (b) {
      b.addEventListener('click', function () { closeModal(false); });
    });
    var body = wrap.querySelector('.modal-body');
    if (opts.onMount) {
      try { opts.onMount(body, wrap); } catch (e) { console.error(e); }
    }
    var first = body.querySelector('input:not([type=hidden]):not([disabled]), select, textarea, button.btn-primary');
    if (first) { try { first.focus(); } catch (e) { /* ignore */ } }
    return wrap;
  }

  function confirmDlg(opts) {
    return new Promise(function (resolve) {
      var done = false;
      function finish(v) { if (done) return; done = true; resolve(v); }
      modal({
        title: opts.title || 'تأیید',
        body: '<p class="muted" style="margin:0 0 8px;line-height:1.9;white-space:pre-line">' + esc(opts.message || '') + '</p>' +
          (opts.extraHtml || '') +
          '<div class="modal-foot"><button type="button" class="btn btn-ghost" data-cancel>انصراف</button>' +
          '<button type="button" class="btn ' + (opts.danger ? 'btn-danger' : 'btn-primary') + '" data-ok>' + esc(opts.ok || 'تأیید') + '</button></div>',
        onMount: function (body) {
          body.querySelector('[data-cancel]').addEventListener('click', function () { finish(false); closeModal(); });
          body.querySelector('[data-ok]').addEventListener('click', function () { finish(true); closeModal(); });
        },
        onClose: function () { finish(false); }
      });
    });
  }

  function copyText(text) {
    text = String(text === null || text === undefined ? '' : text);
    function fallback() {
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.setAttribute('readonly', '');
      ta.style.position = 'fixed';
      ta.style.top = '-1000px';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      var ok = false;
      try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
      document.body.removeChild(ta);
      return ok;
    }
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(function () {
        toast('کپی شد.', 'ok', 1800);
      }, function () {
        if (fallback()) toast('کپی شد.', 'ok', 1800); else toast('کپی ناموفق بود؛ متن را دستی انتخاب و کپی کنید.', 'err');
      });
    } else if (fallback()) {
      toast('کپی شد.', 'ok', 1800);
    } else {
      toast('کپی ناموفق بود؛ متن را دستی انتخاب و کپی کنید.', 'err');
    }
  }

  function codeBox(text, label) {
    var s = String(text === null || text === undefined ? '' : text);
    return '<div class="code-box">' +
      '<button type="button" class="copy-btn" data-copy="' + esc(s) + '">' + esc(label || 'کپی') + '</button>' +
      '<pre>' + esc(s) + '</pre></div>';
  }

  function busy(btn, on, busyLabel) {
    if (!btn) return;
    if (on) {
      if (!btn.dataset.orig) btn.dataset.orig = btn.innerHTML;
      btn.disabled = true;
      if (busyLabel) btn.textContent = busyLabel;
    } else {
      btn.disabled = false;
      if (btn.dataset.orig) { btn.innerHTML = btn.dataset.orig; delete btn.dataset.orig; }
    }
  }

  /* ------------------------------------------------------------------ *
   *  shared display helpers (tunnels / nodes / engines)
   * ------------------------------------------------------------------ */

  function statusInfo(st) {
    switch (st) {
      case 'running': return { cls: 'ok', label: 'فعال' };
      case 'stopped': return { cls: 'idle', label: 'متوقف' };
      case 'degraded': return { cls: 'warn', label: 'ناقص / هشدار' };
      case 'error': return { cls: 'err', label: 'خطا' };
      default: return { cls: 'idle', label: st ? st : 'نامشخص' };
    }
  }

  function statusBadge(st) {
    var s = statusInfo(st);
    return '<span class="badge ' + s.cls + '">' + esc(s.label) + '</span>';
  }

  function engineLabel(name) {
    for (var i = 0; i < state.engines.length; i++) {
      if (state.engines[i].name === name) return state.engines[i].label || name;
    }
    return name || '';
  }

  function engineOf(name) {
    for (var i = 0; i < state.engines.length; i++) {
      if (state.engines[i].name === name) return state.engines[i];
    }
    return null;
  }

  function nodeOf(id) {
    for (var i = 0; i < state.nodes.length; i++) {
      if (state.nodes[i].id === id) return state.nodes[i];
    }
    return null;
  }

  function engIcon(name) {
    if (name === 'xray') return 'shield';
    if (name === 'backhaul') return 'tunnels';
    if (name === 'gre-link') return 'path';
    return 'globe';
  }

  function updateNavBadges() {
    var tTotal = state.tunnels.length, tRun = 0;
    state.tunnels.forEach(function (t) { if (t.status === 'running') tRun++; });
    var nTotal = state.nodes.length, nOn = 0;
    state.nodes.forEach(function (n) { if (n.online) nOn++; });
    var tb = document.getElementById('nb-tunnels');
    if (tb) tb.textContent = fa(tRun) + '/' + fa(tTotal);
    var nb = document.getElementById('nb-nodes');
    if (nb) nb.textContent = fa(nOn) + '/' + fa(nTotal);
  }

  // applyCore stores an /api/overview payload into shared state.
  function applyCore(ov) {
    state.overview = ov;
    state.nodes = ov.nodes || [];
    state.tunnels = ov.tunnels || [];
    state.engines = ov.engines || [];
    state.dryRun = !!ov.dry_run;
    state.nodeSeenAt = Date.now();
    state.tunnelSeenAt = Date.now();
    state.engineSeenAt = Date.now();
    updateNavBadges();
    return ov;
  }

  // fetchCore loads /api/overview and refreshes the shared snapshot.
  function fetchCore() {
    return api('/overview').then(applyCore);
  }

  // fetchNodes loads the node list (with tokens) into state.
  function fetchNodes() {
    return api('/nodes').then(function (d) {
      state.nodes = d.nodes || [];
      state.nodeSeenAt = Date.now();
      updateNavBadges();
      return state.nodes;
    });
  }

  // fetchTunnels loads the tunnel list into state.
  function fetchTunnels() {
    return api('/tunnels').then(function (d) {
      state.tunnels = d.tunnels || [];
      state.tunnelSeenAt = Date.now();
      updateNavBadges();
      return state.tunnels;
    });
  }

  // fetchEngines loads engine metadata into state.
  function fetchEngines() {
    return api('/engines').then(function (d) {
      state.engines = d.engines || [];
      state.engineSeenAt = Date.now();
      return state.engines;
    });
  }

  /* ------------------------------------------------------------------ *
   *  shell / router
   * ------------------------------------------------------------------ */

  var NAV = [
    { id: 'dashboard', label: 'داشبورد', icon: 'dashboard' },
    { id: 'tunnels', label: 'تونل‌ها', icon: 'tunnels', badge: 'tunnels' },
    { id: 'nodes', label: 'سرورهای خارجی', icon: 'nodes', badge: 'nodes' },
    { id: 'path-test', label: 'تست مسیر', icon: 'path' },
    { id: 'xui', label: 'پنل x-ui / 3x-ui', icon: 'xui' },
    { id: 'customers', label: 'مشتری‌ها و پلن‌ها', icon: 'customers' },
    { id: 'backup', label: 'بکاپ و بازیابی', icon: 'backup' },
    { id: 'logs', label: 'گزارش‌ها و لاگ‌ها', icon: 'logs' },
    { id: 'settings', label: 'تنظیمات', icon: 'settings' },
    { id: 'account', label: 'حساب کاربری', icon: 'account' },
    { id: 'diagnostics', label: 'عیب‌یابی سیستم', icon: 'diagnostics' },
    { id: 'help', label: 'راهنما', icon: 'help' }
  ];

  var ROUTES = {
    'dashboard': { title: 'داشبورد', sub: 'نمای کلی سرور ایران، سرورهای خارجی و تونل‌ها' },
    'tunnels': { title: 'تونل‌ها', sub: 'ورودی کاربران روی سرور ایران و خروجی از سرور خارج' },
    'nodes': { title: 'سرورهای خارجی', sub: 'مدیریت نودهای خروجی و نصب عامل (Agent)' },
    'path-test': { title: 'تست مسیر', sub: 'سنجش تأخیر و دسترس‌پذیری مقصد از سرور ایران و سرور خارج' },
    'xui': { title: 'پنل x-ui / 3x-ui', sub: 'اتصال به x-ui یا 3x-ui، ساخت و مدیریت خودکار اینباند و کاربران' },
    'customers': { title: 'مشتری‌ها و پلن‌ها', sub: 'فروش تونل با پلن روز و حجم، تمدید، مسدودسازی و قطع/وصل خودکار' },
    'backup': { title: 'بکاپ و بازیابی', sub: 'پشتیبان‌گیری رمزنگاری‌شده از کل تنظیمات پنل' },
    'logs': { title: 'گزارش‌ها و لاگ‌ها', sub: 'رویدادهای پنل و فایل‌های لاگ موتورهای تونل' },
    'settings': { title: 'تنظیمات', sub: 'آی‌پی عمومی، مسیر باینری‌ها، اعلان‌ها و اطلاعات پنل' },
    'account': { title: 'حساب کاربری', sub: 'تغییر رمز عبور و تأیید دو مرحله‌ای (TOTP)' },
    'diagnostics': { title: 'عیب‌یابی سیستم', sub: 'بررسی پیش‌نیازهای سیستم‌عامل، ماژول‌ها و باینری‌ها' },
    'help': { title: 'راهنما', sub: 'راهنمای نصب، معماری، موتورها و رفع اشکال' }
  };

  var currentPage = null;

  function shellHTML() {
    var navHtml = NAV.map(function (n) {
      return '<a href="#/' + n.id + '" data-nav="' + n.id + '">' + icon(n.icon) +
        '<span>' + esc(n.label) + '</span>' +
        (n.badge ? '<span class="nav-badge" id="nb-' + n.badge + '">۰/۰</span>' : '') + '</a>';
    }).join('');
    return '<aside class="sidebar">' +
      '<div class="brand"><img src="' + esc(BASE) + '/static/favicon.svg" alt="">' +
      '<div><strong>SpeedVPN</strong><span>Tunnel Panel</span></div></div>' +
      '<nav class="nav" aria-label="منوی اصلی">' + navHtml + '</nav>' +
      '<div class="sidebar-foot">' +
      '<div class="row"><span>نسخه</span><span class="mono">' + esc(state.version) + '</span></div>' +
      '<div class="row"><span>مدیر</span><span>' + esc(state.user || '—') + '</span></div>' +
      '<div class="row" id="side-mode"><span>حالت</span><span>' + (state.dryRun ? '<span class="badge warn">آزمایشی</span>' : '<span class="badge ok">واقعی</span>') + '</span></div>' +
      '</div></aside>' +
      '<div class="main-wrap">' +
      '<header class="topbar">' +
      '<div class="topbar-title"><h1 id="pg-title">' + esc(PRODUCT) + '</h1><p id="pg-sub"></p></div>' +
      '<div class="topbar-right">' +
      '<button type="button" class="btn btn-ghost btn-sm" id="btn-refresh" title="تازه‌سازی داده‌ها" aria-label="تازه‌سازی داده‌ها">' + icon('refresh') + '</button>' +
      '<button type="button" class="btn btn-primary btn-sm" id="btn-update" title="بررسی و نصب بروزرسانی پنل">' + icon('download') + '<span class="tb-label">بروزرسانی پنل</span></button>' +
      '<div class="user-chip"><span class="dot"></span><span class="user-name">' + esc(state.user || 'مدیر') + '</span></div>' +
      '<button type="button" class="btn btn-ghost btn-sm" id="btn-logout" title="خروج">' + icon('logout') + '<span class="tb-label">خروج</span></button>' +
      '</div></header>' +
      '<main class="main" id="view"><div class="boot-screen"><div class="spinner"></div><p>در حال بارگذاری…</p></div></main>' +
      '</div>' +
      '<div id="toasts"></div><div id="modal-root"></div>';
  }

  function routeInfo() {
    var h = (window.location.hash || '').replace(/^#\/?/, '');
    var qi = h.indexOf('?');
    var name = (qi >= 0 ? h.slice(0, qi) : h).replace(/\/+$/, '');
    var params = {};
    if (qi >= 0) {
      try {
        new URLSearchParams(h.slice(qi + 1)).forEach(function (v, k) { params[k] = v; });
      } catch (e) { /* ignore */ }
    }
    if (!name) name = 'dashboard';
    return { name: name, params: params };
  }

  function navigate(name, params) {
    var q = '';
    if (params) {
      var usp = new URLSearchParams();
      Object.keys(params).forEach(function (k) { if (params[k] !== undefined && params[k] !== null && params[k] !== '') usp.set(k, params[k]); });
      var s = usp.toString();
      if (s) q = '?' + s;
    }
    var target = '#/' + name + q;
    if (window.location.hash === target) renderRoute();
    else window.location.hash = target;
  }

  function renderRoute() {
    var ri = routeInfo();
    var name = ri.name;
    if (!ROUTES[name]) name = 'dashboard';
    if (currentPage && typeof currentPage.destroy === 'function') {
      try { currentPage.destroy(); } catch (e) { console.error(e); }
    }
    currentPage = null;
    SVP.currentRefresh = null;
    var view = document.getElementById('view');
    if (!view) return;
    var rt = ROUTES[name];
    var titleEl = document.getElementById('pg-title');
    var subEl = document.getElementById('pg-sub');
    if (titleEl) titleEl.textContent = rt.title;
    if (subEl) subEl.textContent = rt.sub;
    document.querySelectorAll('.nav a[data-nav]').forEach(function (a) {
      a.classList.toggle('active', a.getAttribute('data-nav') === name);
    });
    document.title = rt.title + ' | ' + PRODUCT;
    if (!SVP.pages[name]) {
      // Never silently redirect to the dashboard when a page module failed to
      // load (stale cached script, transient network error, parse error): show
      // an explicit error so the operator knows which page is broken and can
      // reload the panel.
      console.error('SpeedVPN panel page module is not loaded:', name);
      view.innerHTML = '<div class="banner err"><span class="b-ico">⚠</span><div>' +
        '<b>صفحهٔ «' + esc(rt.title) + '» بارگذاری نشد.</b><br>' +
        'فایل‌های جاوااسکریپت پنل کامل بارگذاری نشده‌اند یا نسخهٔ قدیمی آن‌ها در کش مرورگر مانده است. ' +
        'صفحه را یک‌بار به‌طور کامل رفرش کنید (Ctrl+F5) یا دکمهٔ زیر را بزنید.' +
        '<div style="margin-top:10px"><button type="button" class="btn btn-primary btn-sm" id="pg-reload-route">' + icon('refresh') + ' بارگذاری مجدد</button></div>' +
        '</div></div>';
      var rb = document.getElementById('pg-reload-route');
      if (rb) rb.addEventListener('click', function () { window.location.reload(); });
      return;
    }
    currentPage = SVP.pages[name];
    view.innerHTML = '';
    try {
      currentPage.render(view, ri.params || {});
    } catch (e) {
      console.error(e);
      view.innerHTML = '<div class="banner err"><span class="b-ico">⚠</span><div>خطا در نمایش صفحه: ' + esc(e.message || String(e)) + '</div></div>';
    }
  }

  // A tiny helper used by pages to build a consistent page header.
  function pageHead(title, desc, actionsHtml) {
    return '<div class="page-head"><div><h2>' + esc(title) + '</h2>' + (desc ? '<p>' + desc + '</p>' : '') + '</div>' +
      (actionsHtml ? '<div class="page-actions">' + actionsHtml + '</div>' : '') + '</div>';
  }

  function loadingHtml(text) {
    return '<div class="boot-screen" style="min-height:220px"><div class="spinner"></div><p>' + esc(text || 'در حال بارگذاری…') + '</p></div>';
  }

  function errorBanner(msg, retryId) {
    return '<div class="banner err"><span class="b-ico">⚠</span><div class="grow">' + esc(msg) + '</div>' +
      (retryId ? '<button type="button" class="btn btn-ghost btn-sm" id="' + retryId + '">تلاش دوباره</button>' : '') + '</div>';
  }

  function dryBanner() {
    if (!state.dryRun) return '';
    return '<div class="banner"><span class="b-ico">🧪</span><div><b>حالت آزمایشی (Dry-run) فعال است.</b> تنظیمات ذخیره می‌شوند و پیش‌نمایش کانفیگ‌ها ساخته می‌شود، اما دستورات واقعی GRE/FRP/Backhaul/Xray روی سیستم اجرا نمی‌شوند.</div></div>';
  }

  /* ------------------------------------------------------------------ *
   *  expose API for page modules
   * ------------------------------------------------------------------ */

  var SVP = window.SVP = {
    BASE: BASE,
    PRODUCT: PRODUCT,
    state: state,
    pages: {},
    currentRefresh: null,
    icon: icon,
    esc: esc,
    fa: fa,
    fmtBytes: fmtBytes,
    fmtRate: fmtRate,
    num: num,
    fmtNum: fmtNum,
    fmtDate: fmtDate,
    fmtMs: fmtMs,
    fmtUptime: fmtUptime,
    pct: pct,
    timeAgo: timeAgo,
    meter: meter,
    meterClass: meterClass,
    api: api,
    exportBackup: exportBackup,
    saveBlob: saveBlob,
    readFileBase64: readFileBase64,
    toast: toast,
    modal: modal,
    closeModal: closeModal,
    confirmDlg: confirmDlg,
    copyText: copyText,
    codeBox: codeBox,
    busy: busy,
    statusInfo: statusInfo,
    statusBadge: statusBadge,
    engineLabel: engineLabel,
    engineOf: engineOf,
    nodeOf: nodeOf,
    engIcon: engIcon,
    pageHead: pageHead,
    loadingHtml: loadingHtml,
    errorBanner: errorBanner,
    dryBanner: dryBanner,
    applyCore: applyCore,
    fetchCore: fetchCore,
    fetchNodes: fetchNodes,
    fetchTunnels: fetchTunnels,
    fetchEngines: fetchEngines,
    updateNavBadges: updateNavBadges,
    navigate: navigate,
    go: function (name, params) { navigate(name, params); }
  };

  /* ------------------------------------------------------------------ *
   *  boot
   * ------------------------------------------------------------------ */

  function renderShell() {
    var app = document.getElementById('app');
    if (!app) return;
    app.innerHTML = shellHTML();
    updateNavBadges();
    var logoutBtn = document.getElementById('btn-logout');
    if (logoutBtn) {
      logoutBtn.addEventListener('click', function () {
        busy(logoutBtn, true, 'در حال خروج…');
        api('/logout', { method: 'POST', body: {} }).then(function () {
          toLogin();
        }, function () {
          busy(logoutBtn, false);
          toLogin();
        });
      });
    }
    var refreshBtn = document.getElementById('btn-refresh');
    if (refreshBtn) {
      refreshBtn.addEventListener('click', function () {
        if (typeof SVP.currentRefresh !== 'function') {
          toast('این صفحه قابلیت تازه‌سازی داده ندارد؛ صفحه را دوباره باز کنید.', 'warn');
          return;
        }
        busy(refreshBtn, true, '');
        Promise.resolve().then(function () { return SVP.currentRefresh(); }).then(function () {
          busy(refreshBtn, false);
        }, function (e) {
          busy(refreshBtn, false);
          toast(e.message || 'تازه‌سازی داده‌ها ناموفق بود', 'err');
        });
      });
    }
    var updateBtn = document.getElementById('btn-update');
    if (updateBtn) {
      updateBtn.addEventListener('click', function () { checkPanelUpdate(updateBtn); });
    }
  }

  /* ------------------------------------------------------------------ *
   *  panel self-update (server downloads, verifies and installs release)
   * ------------------------------------------------------------------ */

  function waitForPanelRestart(attempts) {
    attempts = attempts || 0;
    fetch(BASE + '/api/me', { method: 'GET', credentials: 'same-origin', cache: 'no-store' }).then(function (res) {
      if (res.status >= 500) throw new Error('panel restarting');
      window.location.reload();
    }, function () {
      if (attempts >= 45) {
        toast('پنل دوباره در دسترس نشد؛ چند لحظه بعد صفحه را دستی تازه کنید یا وضعیت سرویس را بررسی کنید.', 'err', 12000);
        return;
      }
      setTimeout(function () { waitForPanelRestart(attempts + 1); }, 2000);
    });
  }

  function applyPanelUpdate(btn) {
    busy(btn, true, 'در حال بروزرسانی…');
    toast('در حال دانلود و نصب نسخه جدید؛ این کار ممکن است چند دقیقه طول بکشد…', 'ok', 7000);
    api('/update/apply', { method: 'POST', body: {} }).then(function (res) {
      busy(btn, false);
      toast(res.note || 'بروزرسانی با موفقیت نصب شد.', 'ok', 10000);
      if (res.restarting) {
        setTimeout(function () { waitForPanelRestart(0); }, 1200);
        return;
      }
      modal({
        title: 'بروزرسانی نصب شد',
        body: '<p class="muted" style="margin:0 0 10px;line-height:1.9">' + esc(res.note || ('نسخه ' + (res.to || 'جدید') + ' نصب شد.')) + '</p>' +
          '<div class="form-note">این پنل خارج از systemd اجرا می‌شود؛ برای اعمال نسخه جدید سرویس <span class="mono">speedvpntunell</span> را ری‌استارت کنید و سپس صفحه را دوباره باز کنید.</div>' +
          '<div class="modal-foot"><button type="button" class="btn btn-primary" data-modal-close>متوجه شدم</button></div>'
      });
    }, function (e) {
      busy(btn, false);
      toast(e.message || 'بروزرسانی ناموفق بود', 'err', 12000);
    });
  }

  function checkPanelUpdate(btn) {
    busy(btn, true, 'بررسی بروزرسانی…');
    api('/update/check').then(function (res) {
      busy(btn, false);
      if (!res.update_available) {
        toast('پنل روی آخرین نسخه است (' + (res.current || state.version) + ').', 'ok', 6000);
        return;
      }
      if (!res.can_update) {
        modal({
          title: 'بروزرسانی پنل',
          body: '<p class="muted" style="margin:0 0 10px;line-height:1.9">نسخه جدید <b>' + esc(res.latest || '') + '</b> موجود است، اما بروزرسانی خودکار روی این سرور ممکن نیست:</p>' +
            '<div class="banner"><span class="b-ico">⚠</span><div>' + esc(res.reason || 'پلتفرم پشتیبانی نمی‌شود.') + '</div></div>' +
            '<div class="form-note mt-12">برای بروزرسانی دستی از سرور، دستور نصبی <span class="mono">install.sh update</span> را اجرا کنید.</div>' +
            '<div class="modal-foot"><button type="button" class="btn btn-primary" data-modal-close>باشه</button></div>'
        });
        return;
      }
      var notes = String(res.release_notes || '').trim();
      if (notes.length > 700) notes = notes.slice(0, 700) + '…';
      confirmDlg({
        title: 'بروزرسانی پنل',
        message: 'نسخه جدید ' + (res.latest || '') + ' موجود است (نسخه فعلی: ' + (res.current || state.version) + ').\n\nفایل ' + (res.asset || '') + ' از GitHub دانلود، هش SHA-256 بررسی و نصب می‌شود؛ سپس پنل به‌طور خودکار ری‌استارت می‌شود و تونل‌ها چند ثانیه قطع می‌شوند.',
        extraHtml: notes ? '<div class="update-notes">' + esc(notes) + '</div>' : '',
        ok: 'دانلود و نصب بروزرسانی'
      }).then(function (yes) {
        if (yes) applyPanelUpdate(btn);
      });
    }, function (e) {
      busy(btn, false);
      toast(e.message || 'بررسی بروزرسانی ناموفق بود', 'err', 12000);
    });
  }

  document.addEventListener('click', function (ev) {
    var t = ev.target;
    if (!t || !t.closest) return;
    var copyBtn = t.closest('[data-copy]');
    if (copyBtn) {
      ev.preventDefault();
      copyText(copyBtn.getAttribute('data-copy'));
      return;
    }
    var gotoBtn = t.closest('[data-goto]');
    if (gotoBtn) {
      ev.preventDefault();
      navigate(gotoBtn.getAttribute('data-goto'));
      return;
    }
    var bodyBtn = t.closest('[data-body]');
    if (bodyBtn) {
      ev.preventDefault();
      copyText(bodyBtn.getAttribute('data-body'));
      return;
    }
  });

  document.addEventListener('keydown', function (ev) {
    if (ev.key === 'Escape') {
      var root = document.getElementById('modal-root');
      if (root && root.children.length) closeModal(false);
    }
  });

  function init() {
    var start = function () {
      renderShell();
      window.addEventListener('hashchange', renderRoute);
      if (!window.location.hash) {
        window.location.replace('#/dashboard');
        renderRoute();
      } else {
        renderRoute();
      }
    };
    api('/me').then(function (me) {
      state.me = me;
      state.user = me.user;
      state.csrf = me.csrf;
      state.version = me.version || state.version;
      state.dryRun = !!me.dry_run;
      start();
    }, function (e) {
      // 401 already redirects; for other errors fall back to login screen.
      if (!e || e.status !== 401) toLogin();
    });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
