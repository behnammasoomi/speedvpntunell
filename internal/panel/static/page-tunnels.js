/* Tunnels page: list + create/edit form + lifecycle actions */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;
  var timer = null;
  var repairTimer = null;
  var repairStop = null;

  var ENGINE_HINTS = {
    'gre-frp': 'GRE بین دو سرور + FRP (frps روی ایران، frpc روی خارج). پورت عمومی ایران به سرویس مقصد روی سرور خارج متصل می‌شود. مناسب اکثر سرویس‌های TCP/UDP.',
    'backhaul': 'GRE + Backhaul (سرور روی ایران، کلاینت روی خارج). ترنسپورت‌های tcp، tcpmux، udp، ws، wss، wsmux و wssmux پشتیبانی می‌شوند.',
    'xray': 'Xray VLESS + Reality روی سرور خارج و رله TCP داخلی روی سرور ایران. با گزینهٔ دانلود مستقیم، ترنسپورت XHTTP + Reality می‌شود و دانلود کاربر مستقیم از IP عمومی سرور خارج می‌آید.',
    'gre-link': 'GRE خالص + رله TCP داخلی پنل روی ایران؛ بدون نیاز به باینری اضافه. سرویس مقصد باید روی سرور خارج (یا آدرس GRE آن) در دسترس باشد.',
    'sarab': 'سراب: رله چندمسیرهٔ TCP درون خود پنل بدون GRE و بدون باینری جانبی. هر اتصال جدید کاربر به‌صورت گردشی از یکی از مسیرهای سالم به سرور خارج می‌رود و در صورت خرابی یک مسیر، اتصال‌های جدید خودکار به مسیر سالم بعدی منتقل می‌شوند. حداکثر ۱۶ مسیر host:port؛ خالی = IP عمومی سرور خارج و پورت ورودی سراب.'
  };
  var TRANSPORTS = ['tcp', 'tcpmux', 'udp', 'ws', 'wss', 'wsmux', 'wssmux'];

  function engineHint(engine) {
    var e = S.engineOf(engine);
    var h = ENGINE_HINTS[engine] || '';
    if (e && e.description) h = e.description + (h ? ' — ' + h : '');
    return h;
  }

  function hubIP(t) {
    return (S.state.overview && S.state.overview.panel && S.state.overview.panel.public_ip) || (t && t.hub_public_ip) || 'IP سرور ایران';
  }

  function routePart(k, v) {
    return '<div class="route-part"><span class="k">' + S.esc(k) + '</span><span class="v">' + S.esc(v) + '</span></div>';
  }

  function isDirect(t) {
    return !!(t && t.engine === 'xray' && (t.direct_download === true || (t.engine_config && t.engine_config.direct_download === true)));
  }

  function linkRow(label, link) {
    var raw = String(link || '');
    var sep = raw.indexOf('://');
    var scheme = sep > 0 ? raw.slice(0, sep + 3) : '';
    var hidden = scheme ? scheme + '••••••••••••••••' : '••••••••••••••••';
    return '<div class="tunnel-link">' +
      '<span class="tunnel-link-label">' + S.esc(label) + '</span>' +
      '<code class="tunnel-link-mask" dir="ltr" aria-label="لینک مخفی شده">' + S.esc(hidden) + '</code>' +
      '<span class="tunnel-link-len">' + S.num(String(raw.length)) + ' کاراکتر</span>' +
      '<button type="button" class="copy-btn" data-copy="' + S.esc(raw) + '">کپی لینک</button>' +
      '</div>';
  }

  function tunnelCard(t) {
    var engine = t.engine;
    var ec = t.engine_config || {};
    var node = S.nodeOf(t.node_id);
    var nodeName = t.node_name || (node ? node.name : '—');
    var nodeIp = node ? node.public_ip : (t.node_public_ip || '');
    var xray = engine === 'xray';
    var sarab = engine === 'sarab';
    var direct = isDirect(t);
    var directPort = t.target_port || 10443;
    var managed = t.xui_managed === true;
    var sarabHost = ec.service_host || t.target_host || '127.0.0.1';
    var sarabSvc = String(ec.service_port || '');
    var targetLabel = xray ? (direct ? 'پورت XHTTP روی خارج' : 'پورت VLESS روی خارج') : (sarab ? 'سرویس مقصد روی خارج' : 'مقصد');
    var targetVal = xray ? String(directPort) : (sarab ? (sarabHost + ':' + sarabSvc) : ((t.target_host || (engine === 'gre-frp' ? '127.0.0.1' : 'IP GRE خارجی')) + ':' + (t.target_port || '')));
    var engineText = S.engineLabel(engine);
    if (engine === 'backhaul' && t.engine_config && t.engine_config.transport) engineText += ' · ' + t.engine_config.transport;
    if (direct) engineText += ' · XHTTP + REALITY';

    var route = '<div class="tunnel-route">' +
      routePart('ورودی کاربران (ایران)', hubIP(t) + ':' + t.public_port) +
      '<span class="route-sep">' + S.num('⇄') + '</span>' +
      routePart('موتور', engineText) +
      '<span class="route-sep">' + S.num('⇄') + '</span>' +
      routePart('سرور خارج', nodeName + (nodeIp ? ' (' + nodeIp + ')' : '')) +
      '<span class="route-sep">' + S.num('⇄') + '</span>' +
      routePart(targetLabel, targetVal) +
      '</div>';
    var directNote = direct
      ? '<div class="form-note mt-8">دانلود مستقیم فعال است: آپلود از ایران (' + S.esc(hubIP(t) + ':' + t.public_port) + ') و دانلود مستقیم از سرور خارج (' + S.esc((nodeIp || 'IP خارج') + ':' + directPort) + ') با XHTTP + REALITY انجام می‌شود. پورت ' + S.esc(String(directPort)) + '/TCP باید در فایروال محلی و ابری سرور خارج باز باشد؛ کاربر آدرس سرور خارج را می‌بیند و برای شبکه‌هایی که آن را می‌بندند از لینک یدک استفاده کنید.</div>'
      : '';

    var greTxt = (t.gre_local_ip || t.gre_remote_ip) ? S.num(t.gre_local_ip + ' ⇄ ' + t.gre_remote_ip) : '—';
    var meta = '<div class="tunnel-meta">' +
      '<span>GRE: <b>' + greTxt + '</b></span>' +
      (t.hub_iface ? '<span>اینترفیس: <b>' + S.esc(t.hub_iface) + '</b></span>' : '<span>اینترفیس: <b>خودکار</b></span>') +
      (t.gre_key ? '<span>کلید GRE: <b>' + S.esc(t.gre_key) + '</b></span>' : '') +
      (t.control_port ? '<span>پورت کنترل: <b>' + S.esc(t.control_port) + '</b></span>' : '') +
      '<span>پروتکل: <b>' + S.esc(String(t.protocol || 'tcp').toUpperCase()) + '</b></span>' +
      (sarab ? '<span>پورت ورودی سراب: <b>' + S.esc(String(t.target_port || '')) + '</b></span>' : '') +
      (managed ? '<span>اینباند x-ui / 3x-ui: <b>#' + S.esc(String(t.xui_inbound_id || '')) + '</b></span>' : '') +
      '<span>آخرین بررسی: <b>' + (t.last_check ? S.timeAgo(t.last_check) : '—') + '</b></span>' +
      (t.latency_ms ? '<span>تأخیر: <b>' + S.fmtMs(t.latency_ms) + '</b></span>' : '') +
      '</div>' +
      (sarab && ec.sarab_paths ? '<div class="form-note mt-8">مسیرهای سراب: <span class="mono" dir="ltr">' + S.esc(String(ec.sarab_paths)) + '</span></div>' : '') +
      (t.xui_last_error ? '<div class="form-note mt-8" style="color:#fca5a5">آخرین خطای x-ui / 3x-ui: ' + S.esc(t.xui_last_error) + '</div>' : '');

    var tunnelTraffic = (t.rx_bytes || t.tx_bytes)
      ? (direct
        ? '<div class="traffic-strip">' +
          '<span>ترافیک عبوری از تونل GRE سمت ایران (در دانلود مستقیم فقط آپلود و کنترل از تونل می‌گذرد):</span>' +
          '<span>آپلود کاربران — ارسال از ایران به سرور خارج (TX): <b>' + S.num(S.fmtBytes(t.tx_bytes)) + '</b></span>' +
          '<span>بازگشت کنترل/داده از سرور خارج به ایران (RX): <b>' + S.num(S.fmtBytes(t.rx_bytes)) + '</b></span>' +
          '<span class="faint">دانلود کاربران از این تونل عبور نمی‌کند و مستقیم از سرور خارج می‌آید.</span>' +
          '</div>'
        : '<div class="traffic-strip">' +
          '<span>ترافیک عبوری تونل (GRE سمت ایران، بدون سربار تونل):</span>' +
          '<span>دانلود کاربران — بازگشت از سرور خارج به ایران (RX): <b>' + S.num(S.fmtBytes(t.rx_bytes)) + '</b></span>' +
          '<span>آپلود کاربران — ارسال از ایران به سرور خارج (TX): <b>' + S.num(S.fmtBytes(t.tx_bytes)) + '</b></span>' +
          '</div>')
      : '';

    var nodeMetrics = (node && node.metrics) || {};
    var nodeTraffic = '';
    if (node) {
      var nodeHasMetrics = !!(nodeMetrics.hostname || nodeMetrics.timestamp);
      nodeTraffic = '<div class="traffic-strip">' +
        '<span>ترافیک کارت شبکه سرور خارج (' + S.esc(node.name) + '):</span>' +
        (nodeHasMetrics
          ? '<span>دریافت (RX): <b>' + S.num(S.fmtBytes(nodeMetrics.rx_bytes)) + '</b> <small class="faint">' + S.num('↓ ' + S.fmtRate(nodeMetrics.rx_rate)) + '</small></span>' +
            '<span>ارسال (TX): <b>' + S.num(S.fmtBytes(nodeMetrics.tx_bytes)) + '</b> <small class="faint">' + S.num('↑ ' + S.fmtRate(nodeMetrics.tx_rate)) + '</small></span>' +
            '<span class="faint">' + (direct ? 'شامل آپلود تونل، دانلود مستقیم کاربران و اینترنت • ' : 'شامل ترافیک تونل و اینترنت • ') + (node.online ? 'از زمان روشن شدن سرور' : 'آخرین مقدار — سرور آفلاین') + '</span>'
          : '<span class="faint">' + (node.online ? 'در انتظار گزارش ترافیک از عامل' : 'سرور خارج آفلاین است') + '</span>') +
        '</div>';
    }

    var flags = '';
    if (!t.enabled) flags += '<span class="badge idle">غیرفعال</span>';
    flags += '<span class="tag">' + S.esc(String(t.protocol || 'tcp').toUpperCase()) + '</span>';
    if (direct) flags += '<span class="tag">دانلود مستقیم</span>';
    if (managed) flags += '<span class="badge ok">مدیریت x-ui / 3x-ui</span>';
    else if (xray && t.xui_last_error) flags += '<span class="badge err">Xray داخلی (fallback)</span>';
    if (t.auto_restart) flags += '<span class="tag">بازیابی خودکار</span>';

    var clientLink = '';
    if (t.direct_link || t.spare_link) {
      if (t.direct_link) clientLink += linkRow('لینک اصلی — دانلود مستقیم (VLESS XHTTP):', t.direct_link);
      if (t.spare_link) clientLink += linkRow('لینک یدک — عبور کامل از ایران (VLESS XHTTP):', t.spare_link);
      if (direct && !t.direct_link) {
        clientLink += '<div class="form-note mt-8">آی‌پی عمومی سرور خارج ثبت نشده است؛ فقط لینک یدک (عبور از ایران) ساخته شده است. در بخش «سرورهای خارجی» آی‌پی عمومی را وارد کنید.</div>';
      }
    } else if (t.client_link) {
      clientLink = linkRow('لینک اتصال کلاینت (VLESS):', t.client_link);
    }

    var actions = '';
    if (t.enabled) {
      actions += '<button type="button" class="btn btn-success btn-sm" data-action="apply" data-id="' + S.esc(t.id) + '">' + S.icon('play') + (t.status === 'running' ? ' اعمال مجدد' : ' راه‌اندازی') + '</button>';
      actions += '<button type="button" class="btn btn-ghost btn-sm" data-action="restart" data-id="' + S.esc(t.id) + '">' + S.icon('restart') + ' ری‌استارت</button>';
      if (t.status !== 'stopped') {
        actions += '<button type="button" class="btn btn-ghost btn-sm" data-action="stop" data-id="' + S.esc(t.id) + '">' + S.icon('stop') + ' توقف</button>';
      }
    }
    actions += '<button type="button" class="btn btn-ghost btn-sm" data-action="status" data-id="' + S.esc(t.id) + '">' + S.icon('refresh') + ' بررسی وضعیت</button>';
    actions += '<button type="button" class="btn btn-ghost btn-sm" data-action="edit" data-id="' + S.esc(t.id) + '">' + S.icon('edit') + ' ویرایش</button>';
    actions += '<button type="button" class="btn btn-danger btn-sm" data-action="delete" data-id="' + S.esc(t.id) + '">' + S.icon('trash') + ' حذف</button>';

    return '<div class="card tunnel-card" data-tunnel="' + S.esc(t.id) + '">' +
      '<div class="tunnel-head">' +
      '<div class="tunnel-title"><strong>' + S.esc(t.name) + '</strong>' +
      (t.enabled ? S.statusBadge(t.status) : '<span class="badge idle">غیرفعال</span>') +
      '<span class="badge info">' + S.esc(S.engineLabel(engine)) + '</span>' + flags + '</div>' +
      '<div class="node-actions">' + actions + '</div>' +
      '</div>' +
      route +
      directNote +
      meta +
      tunnelTraffic +
      nodeTraffic +
      (t.status_message ? '<div class="tunnel-msg">پیام وضعیت: ' + S.esc(t.status_message) + '</div>' : '') +
      clientLink +
      '</div>';
  }

  function parseInboundMeta(inb) {
    var stream = {};
    try { stream = JSON.parse(inb.stream_settings || inb.streamSettings || '{}') || {}; } catch (e) { stream = {}; }
    var reality = stream.realitySettings || {};
    var rsets = reality.settings || {};
    var network = String(stream.network || 'tcp').toLowerCase();
    var security = String(stream.security || '').toLowerCase();
    var xhttp = stream.xhttpSettings || {};
    var sni = '';
    var names = Array.isArray(reality.serverNames) ? reality.serverNames : (Array.isArray(rsets.serverNames) ? rsets.serverNames : []);
    for (var i = 0; i < names.length; i++) { if (names[i]) { sni = String(names[i]); break; } }
    var flow = '';
    try {
      var settings = JSON.parse(inb.settings || '{}') || {};
      var clients = Array.isArray(settings.clients) ? settings.clients : [];
      for (var j = 0; j < clients.length; j++) {
        if (clients[j] && clients[j].flow) { flow = String(clients[j].flow); break; }
      }
    } catch (e2) { flow = ''; }
    var proto = String(inb.protocol || '').toLowerCase();
    var supported = proto === 'vless' && security === 'reality' && (network === 'tcp' || network === 'xhttp') && !!(reality.privateKey || (rsets && rsets.privateKey));
    return {
      id: String(inb.id), port: inb.port, remark: String(inb.remark || inb.tag || ''),
      protocol: proto, network: network, security: security, xhttp: network === 'xhttp',
      sni: sni, host: String(xhttp.host || ''), path: String(xhttp.path || '/'),
      mode: String(xhttp.mode || 'auto'), flow: flow, supported: supported
    };
  }

  function selectOptions(list, selected) {
    return list.map(function (item) {
      var v = item[0], label = item[1];
      return '<option value="' + S.esc(v) + '"' + (String(v) === String(selected) ? ' selected' : '') + '>' + S.esc(label) + '</option>';
    }).join('');
  }

  function tunnelFormHtml(t, nodes, presetEngine) {
    var isEdit = !!(t && t.id);
    t = t || {};
    var engine = t.engine || presetEngine || (S.state.engines[0] ? S.state.engines[0].name : 'gre-frp');
    var ec = t.engine_config || {};
    var createNewDefault = true;
    if (ec.create_new_inbound === false || ec.create_new_inbound === 'false' || ec.create_new_inbound === 0) {
      createNewDefault = false;
    }
    var enabled = isEdit ? !!t.enabled : true;
    var autoStart = isEdit ? !!t.auto_start : true;
    var autoRestart = isEdit ? !!t.auto_restart : true;
    var engineChoices = (S.state.engines.length ? S.state.engines : [{ name: 'gre-frp', label: 'GRE + FRP' }]).map(function (e) {
      return [e.name, (e.label || e.name) + (e.name === 'xray' ? ' — دارای دانلود مستقیم' : '')];
    });
    var nodeChoices = nodes.map(function (n) {
      return [n.id, n.name + ' — ' + n.public_ip + (n.online ? '' : ' (آفلاین)')];
    });
    var nodeSel = t.node_id || (nodes[0] ? nodes[0].id : '');
    var transports = TRANSPORTS.map(function (x) { return [x, x]; });
    var flows = [['xtls-rprx-vision', 'xtls-rprx-vision (پیشنهادی)'], ['none', 'بدون flow']];

    var body = '<form id="tunnel-form" novalidate>' +
      (nodes.length ? '' :
        '<div class="form-note">هیچ سرور خارجی ثبت نشده است. ابتدا از بخش <a href="#/nodes" data-modal-close>سرورهای خارجی</a> یک نود اضافه کنید.</div>') +
      '<div class="form-grid">' +
      '<label class="field"><span>نام تونل *</span><input type="text" name="name" required maxlength="48" value="' + S.esc(t.name || '') + '" placeholder="مثلاً تونل اصلی آلمان"></label>' +
      '<label class="field"><span>موتور تونل *</span><select name="engine"' + (isEdit ? ' disabled' : '') + '>' + selectOptions(engineChoices, engine) + '</select>' +
      '<small class="hint" id="tf-engine-hint">' + S.esc(engineHint(engine)) + '</small>' + (isEdit ? '<small class="hint">موتور پس از ساخت قابل تغییر نیست؛ برای موتور دیگر تونل جدید بسازید.</small>' : '') + '</label>' +
      '<label class="field"><span>سرور خارجی (خروجی) *</span><select name="node_id" required>' + (nodeChoices.length ? selectOptions(nodeChoices, nodeSel) : '<option value="">— سروری ثبت نشده —</option>') + '</select></label>' +
      '<label class="field full" id="tf-row-inbound" style="display:none"><span>اینباند x-ui / 3x-ui (اختیاری)</span>' +
      '<select name="inbound_id"><option value="">حالت خودکار — ساخت/مدیریت اینباند مستقل توسط پنل</option></select>' +
      '<small class="hint" id="tf-hint-inbound">می‌توانید ابتدا در صفحهٔ «پنل x-ui / 3x-ui» یک اینباند VLESS + REALITY (TCP یا XHTTP) بسازید و اینجا همان اینباند را انتخاب کنید؛ در این حالت پنل هیچ اینباند جدیدی نمی‌سازد، تنظیمات و کلیدهای همان اینباند را برمی‌دارد و فقط کاربر این تونل را به آن اضافه می‌کند. خالی = استفاده از گزینهٔ «ساخت اینباند جدید» در بخش دانلود مستقیم.</small></label>' +
      '<label class="field"><span>پروتکل تونل</span><select name="protocol"></select><small class="hint">Xray و GRE Link فقط TCP را پشتیبانی می‌کنند.</small></label>' +
      '<label class="field"><span>پورت عمومی روی سرور ایران</span><input type="number" name="public_port" min="1" max="65535" value="' + S.esc(t.public_port || '') + '" placeholder="خالی = انتخاب خودکار پورت آزاد"><small class="hint">کاربران به این پورت روی آی‌پی سرور ایران وصل می‌شوند. خالی بگذارید تا اولین پورت آزاد روی سرور ایران خودکار انتخاب شود (بدون تداخل با پنل، عامل نود یا تونل‌های دیگر).</small></label>' +
      '<label class="field" id="tf-row-control"><span>پورت کنترل تونل (GRE)</span><input type="number" name="control_port" min="1" max="65535" value="' + S.esc(t.control_port || '') + '" placeholder="خالی = تخصیص خودکار از ۷۱۰۰"><small class="hint">فقط روی لینک GRE استفاده می‌شود و از اینترنت عمومی در دسترس نیست.</small></label>' +
      '<label class="field" id="tf-row-targethost"><span>آدرس سرویس مقصد (روی سرور خارج)</span><input type="text" name="target_host" class="ltr" value="' + S.esc(t.target_host || '') + '" placeholder="127.0.0.1"><small class="hint" id="tf-hint-targethost"></small></label>' +
      '<label class="field" id="tf-row-targetport"><span id="tf-lbl-targetport">پورت سرویس مقصد *</span><input type="number" name="target_port" min="1" max="65535" value="' + S.esc(t.target_port || '') + '" placeholder="مثلاً 443"><small class="hint" id="tf-hint-targetport"></small></label>' +
      '<label class="field" id="tf-row-serviceport"><span>پورت سرویس مقصد روی سرور خارج (سراب) *</span><input type="number" name="service_port" min="1" max="65535" value="' + S.esc(ec.service_port || '') + '" placeholder="مثلاً 443 یا 10443"><small class="hint">سرویسی که باید از طریق سراب در دسترس باشد (مثلاً پورت Xray یا پنل). با پورت ورودی سراب یکی نباشد.</small></label>' +
      '<label class="field" id="tf-row-servicehost"><span>آدرس سرویس مقصد (سراب، اختیاری)</span><input type="text" name="service_host" class="ltr" value="' + S.esc(ec.service_host || '') + '" placeholder="خالی = 127.0.0.1"><small class="hint">آدرس سرویس مقصد از دید سرور خارج؛ معمولاً 127.0.0.1.</small></label>' +
      '<label class="field full" id="tf-row-sarabpaths"><span>مسیرهای سراب (اختیاری)</span><textarea name="sarab_paths" dir="ltr" rows="2" placeholder="خالی = IP عمومی سرور خارج : پورت ورودی سراب — مثلاً 203.0.113.20:2023, 203.0.113.21:2023">' + S.esc(ec.sarab_paths || '') + '</textarea><small class="hint">حداکثر ۱۶ مسیر host:port با کاما یا خط جدید. هر اتصال جدید به‌صورت گردشی از یک مسیر سالم می‌رود و مسیر خراب موقتاً کنار گذاشته می‌شود. مسیرها باید به پورت ورودی سراب روی سرورهای خارج (همین نود یا نودهای دیگر با همان Secret) برسند.</small></label>' +
      '<label class="field" id="tf-row-transport"><span>ترنسپورت Backhaul</span><select name="transport">' + selectOptions(transports, ec.transport || 'tcp') + '</select><small class="hint">برای ترنسپورت udp باید پروتکل تونل هم udp باشد.</small></label>' +
      '<label class="field" id="tf-row-sni"><span>دامنه SNI (برای Reality)</span><input type="text" name="server_name" class="ltr" value="' + S.esc(ec.server_name || 'www.cloudflare.com') + '" placeholder="www.cloudflare.com"><small class="hint">دامنه‌ای که Reality خود را شبیه آن نشان می‌دهد؛ باید TLS 1.3 و HTTP/2 داشته باشد.</small></label>' +
      '<label class="field" id="tf-row-flow"><span>Flow (برای Reality)</span><select name="flow">' + selectOptions(flows, (ec.flow === '' ? 'none' : (ec.flow || 'xtls-rprx-vision'))) + '</select></label>' +
      '<div class="field full" id="tf-row-direct"><span>دانلود مستقیم (Direct Download)</span>' +
      '<label class="check"><input type="checkbox" name="direct_download"' + (isDirect(t) ? ' checked' : '') + '><span id="tf-direct-label">فعال‌سازی دانلود مستقیم با XHTTP + REALITY</span></label>' +
      '<small class="hint" id="tf-hint-direct">آپلود از ایران می‌رود و دانلود مستقیم از IP عمومی سرور خارج روی پورت Xray می‌آید. پورت Xray روی سرور خارج باید در فایروال باز باشد؛ کاربر آدرس سرور خارج را می‌بیند و یک لینک یدک از ایران هم ساخته می‌شود.</small>' +
      '<label class="check mt-8" id="tf-create-new-wrap" style="display:none"><input type="checkbox" name="create_new_inbound"' + (createNewDefault ? ' checked' : '') + '><span>ساخت اینباند جدید در x-ui / 3x-ui</span></label>' +
      '<small class="hint" id="tf-hint-create-new" style="display:none">تیک‌خورده: برای این تونل یک اینباند جدید (SpeedvpnNew…) ساخته می‌شود. تیک‌نخورده: روی همان پورت/اینباند موجود در پنل x-ui اعمال می‌شود؛ اگر روی آن پورت اینباندی نباشد، روی همان پورت ساخته می‌شود و پورت عوض نمی‌شود.</small>' +
      '<button type="button" class="btn btn-ghost btn-sm mt-8" id="tf-direct-new" style="display:none"></button></div>' +
      '</div>' +
      '<details class="acc mt-12" id="tf-advanced"' + (isEdit ? '' : '') + '><summary>تنظیمات پیشرفته GRE و کلید تونل</summary><div class="acc-body">' +
      '<div class="form-grid">' +
      '<label class="field"><span>نام اینترفیس GRE (اختیاری)</span><input type="text" name="hub_iface" class="ltr" maxlength="15" value="' + S.esc(t.hub_iface || '') + '" placeholder="خالی = خودکار (svp + شناسه)"><small class="hint">حروف کوچک انگلیسی، عدد و _ ؛ حداکثر ۱۵ کاراکتر.</small></label>' +
      '<label class="field"><span>کلید GRE (اختیاری)</span><input type="number" name="gre_key" min="0" max="4294967295" value="' + S.esc(t.gre_key || '') + '" placeholder="خالی = خودکار"><small class="hint">برای چند تونل روی یک سرور خارج باید متفاوت باشد؛ خالی بگذارید تا در صورت نیاز خودکار انتخاب شود.</small></label>' +
      '<label class="field"><span>آی‌پی GRE سرور ایران (اختیاری)</span><input type="text" name="gre_local_ip" class="ltr" value="' + S.esc(t.gre_local_ip || '') + '" placeholder="خالی = تخصیص خودکار /30"></label>' +
      '<label class="field"><span>آی‌پی GRE سرور خارج (اختیاری)</span><input type="text" name="gre_remote_ip" class="ltr" value="' + S.esc(t.gre_remote_ip || '') + '" placeholder="خالی = تخصیص خودکار /30"></label>' +
      '<label class="field full"><span>کلید مشترک تونل (Secret) (اختیاری)</span><input type="text" name="secret" class="ltr" autocomplete="off" value="" placeholder="' + (isEdit ? 'خالی = حفظ کلید فعلی' : 'خالی = تولید خودکار امن') + '"><small class="hint">در FRP و Backhaul به‌عنوان توکن احراز هویت دو طرف استفاده می‌شود (حداقل ۸ کاراکتر).</small></label>' +
      '</div>' +
      '<div class="row"><label class="check"><input type="checkbox" name="enabled"' + (enabled ? ' checked' : '') + '> تونل فعال است</label>' +
      '<label class="check"><input type="checkbox" name="auto_start"' + (autoStart ? ' checked' : '') + '> راه‌اندازی خودکار هنگام شروع پنل / ساخت</label>' +
      '<label class="check"><input type="checkbox" name="auto_restart"' + (autoRestart ? ' checked' : '') + '> بازیابی خودکار در صورت قطع شدن</label></div>' +
      '</div></details>' +
      '<div class="form-note mt-12">دو آی‌پی GRE اگر خالی بمانند به‌صورت خودکار از محدودهٔ <span class="mono">10.210.0.0/16</span> به شکل <span class="mono">/30</span> یکتا تخصیص داده می‌شوند. پورت کنترل نیز در صورت خالی بودن از ۷۱۰۰ به بعد انتخاب می‌شود.</div>' +
      '<div class="form-error mt-12" id="tf-error" hidden></div>' +
      '<div class="modal-foot">' +
      '<button type="button" class="btn btn-ghost" data-modal-close>انصراف</button>' +
      '<button type="submit" class="btn btn-primary" id="tf-submit">' + (isEdit ? 'ذخیره و اعمال تغییرات' : 'ساخت و راه‌اندازی تونل') + '</button>' +
      '</div></form>';
    return body;
  }

  function openTunnelForm(existing, nodes, onDone, presetEngine) {
    if (!nodes.length) {
      S.toast('ابتدا یک سرور خارجی اضافه کنید.', 'warn');
      S.navigate('nodes');
      return;
    }
    var isEdit = !!(existing && existing.id);
    S.modal({
      title: isEdit ? 'ویرایش تونل — ' + existing.name : 'ساخت تونل جدید',
      wide: true,
      body: tunnelFormHtml(existing, nodes, presetEngine),
      onMount: function (body) {
        var form = body.querySelector('#tunnel-form');
        var errBox = body.querySelector('#tf-error');
        var submit = body.querySelector('#tf-submit');
        var engineSel = form.querySelector('select[name="engine"]');
        var protoSel = form.querySelector('select[name="protocol"]');
        var transportSel = form.querySelector('select[name="transport"]');
        var targetHost = form.querySelector('input[name="target_host"]');
        var targetPort = form.querySelector('input[name="target_port"]');
        var directChk = form.querySelector('input[name="direct_download"]');
        var flowSel = form.querySelector('select[name="flow"]');
        var servicePort = form.querySelector('input[name="service_port"]');
        var serviceHost = form.querySelector('input[name="service_host"]');
        var sarabPaths = form.querySelector('textarea[name="sarab_paths"]');
        var inboundSel = form.querySelector('select[name="inbound_id"]');
        var inboundRow = form.querySelector('#tf-row-inbound');
        var inboundHint = form.querySelector('#tf-hint-inbound');
        var createNewChk = form.querySelector('input[name="create_new_inbound"]');
        var createNewWrap = form.querySelector('#tf-create-new-wrap');
        var createNewHint = form.querySelector('#tf-hint-create-new');
        var sniInput = form.querySelector('input[name="server_name"]');
        var lastEngine = engineSel.value;
        var xuiInbounds = [];
        var xuiInboundsLoaded = false;
        var xuiInboundsError = '';
        var selectedInboundID = '';
        if (isEdit && existing.engine === 'xray' && existing.engine_config &&
            existing.engine_config.xui_inbound_selected && existing.engine_config.xui_inbound_id) {
          selectedInboundID = String(existing.engine_config.xui_inbound_id);
        }

        function inboundByID(id) {
          if (!id) return null;
          for (var i = 0; i < xuiInbounds.length; i++) {
            if (String(xuiInbounds[i].meta.id) === String(id)) return xuiInbounds[i];
          }
          return null;
        }

        function fillInboundOptions() {
          if (!inboundSel) return;
          var opts = '<option value="">حالت خودکار — ساخت/مدیریت اینباند مستقل توسط پنل</option>';
          var found = false;
          xuiInbounds.forEach(function (item) {
            var m = item.meta;
            var label = '#' + m.id + ' — ' + (m.remark || ('اینباند ' + m.id)) + ' — پورت ' + m.port + ' — ' + m.network.toUpperCase() + (m.supported ? '' : ' (فقط VLESS + REALITY پشتیبانی می‌شود)');
            if (String(m.id) === String(selectedInboundID)) found = true;
            opts += '<option value="' + S.esc(m.id) + '"' + (String(m.id) === String(selectedInboundID) ? ' selected' : '') + (m.supported ? '' : ' disabled') + '>' + S.esc(label) + '</option>';
          });
          if (selectedInboundID && !found) {
            var fallbackLabel = '#' + selectedInboundID + ' — اینباند انتخاب‌شده (در پنل یافت نشد)';
            opts += '<option value="' + S.esc(selectedInboundID) + '" selected>' + S.esc(fallbackLabel) + '</option>';
          }
          inboundSel.innerHTML = opts;
          inboundSel.value = selectedInboundID;
        }

        function setInboundHint() {
          if (!inboundHint) return;
          if (xuiInboundsError) {
            inboundHint.textContent = 'دریافت فهرست اینباندهای x-ui / 3x-ui ناموفق بود (' + xuiInboundsError + '). اتصال پنل x-ui را در تنظیمات بررسی کنید یا حالت خودکار را انتخاب کنید.';
            return;
          }
          if (!xuiInboundsLoaded) {
            inboundHint.textContent = 'در حال دریافت فهرست اینباندهای x-ui / 3x-ui…';
            return;
          }
          if (!xuiInbounds.length) {
            inboundHint.textContent = 'هیچ اینباند VLESS + REALITY در پنل x-ui / 3x-ui یافت نشد. ابتدا در صفحهٔ «پنل x-ui / 3x-ui» یک اینباند بسازید یا حالت خودکار را انتخاب کنید.';
            return;
          }
          inboundHint.textContent = 'اینباند ساخته‌شده در پنل x-ui / 3x-ui را انتخاب کنید تا تونل بدون ساخت اینباند جدید به همان وصل شود (پورت، کلیدها، SNI و نوع TCP/XHTTP از همان اینباند خوانده می‌شود). خالی = استفاده از گزینهٔ «ساخت اینباند جدید» در بخش دانلود مستقیم.';
        }

        function applySelectedInbound() {
          var item = inboundByID(inboundSel ? inboundSel.value : '');
          if (!item) { syncDirect(); return; }
          var m = item.meta;
          if (m.port) targetPort.value = String(m.port);
          if (sniInput && m.sni) sniInput.value = m.sni;
          if (flowSel) flowSel.value = m.xhttp ? 'none' : (m.flow || 'xtls-rprx-vision');
          if (directChk && !m.xhttp) directChk.checked = false;
          syncDirect();
        }

        function loadInbounds() {
          if (xuiInboundsLoaded || loadInbounds.pending) return;
          loadInbounds.pending = true;
          if (inboundHint) inboundHint.textContent = 'در حال دریافت فهرست اینباندهای x-ui / 3x-ui…';
          S.api('/xui/inbounds').then(function (r) {
            loadInbounds.pending = false;
            xuiInbounds = ((r && r.inbounds) || []).map(function (inb) {
              return { raw: inb, meta: parseInboundMeta(inb) };
            });
            xuiInboundsLoaded = true;
            xuiInboundsError = '';
            fillInboundOptions();
            setInboundHint();
            applySelectedInbound();
          }, function (e) {
            loadInbounds.pending = false;
            xuiInboundsLoaded = true;
            xuiInboundsError = (e && e.message) ? e.message : 'خطای اتصال';
            fillInboundOptions();
            setInboundHint();
          });
        }

        function allowedProtocols(engine) {
          return (engine === 'xray' || engine === 'gre-link' || engine === 'sarab') ? ['tcp'] : ['tcp', 'udp'];
        }

        function defaultsFor(engine) {
          if (engine === 'gre-frp') return { host: '127.0.0.1', port: '' };
          if (engine === 'xray') return { host: '', port: '10443' };
          if (engine === 'sarab') return { host: '', port: '' };
          return { host: '', port: '' };
        }

        function currentValues() {
          return {
            protocol: protoSel.value || 'tcp',
            target_host: targetHost.value,
            target_port: targetPort.value,
            transport: transportSel.value
          };
        }

        function syncDirect() {
          var engine = engineSel.value;
          var xrayEngine = engine === 'xray';
          var selectedItem = inboundSel ? inboundByID(inboundSel.value) : null;
          var selectedTCP = !!(selectedItem && selectedItem.meta && !selectedItem.meta.xhttp);
          var selectedXHTTP = !!(selectedItem && selectedItem.meta && selectedItem.meta.xhttp);
          var direct = !!(xrayEngine && !selectedTCP && directChk && directChk.checked);
          var flowRow = form.querySelector('#tf-row-flow');
          if (flowRow) flowRow.style.display = (xrayEngine && !direct && !selectedXHTTP) ? '' : 'none';
          if (flowSel) flowSel.disabled = (xrayEngine && (direct || selectedXHTTP));
          if (directChk) {
            directChk.disabled = !xrayEngine || selectedTCP;
            if (!xrayEngine || selectedTCP) directChk.checked = false;
          }
          if (inboundRow) inboundRow.style.display = xrayEngine ? '' : 'none';
          var explicitSelected = !!(inboundSel && inboundSel.value);
          var showCreateNew = xrayEngine && !explicitSelected;
          if (createNewWrap) createNewWrap.style.display = showCreateNew ? '' : 'none';
          if (createNewHint) createNewHint.style.display = showCreateNew ? '' : 'none';
          if (createNewChk) createNewChk.disabled = !showCreateNew;
          var directLabel = form.querySelector('#tf-direct-label');
          var directHint = form.querySelector('#tf-hint-direct');
          var directNew = form.querySelector('#tf-direct-new');
          if (directLabel) directLabel.textContent = (!xrayEngine)
            ? 'فقط برای تونل Xray (VLESS + REALITY) قابل فعال‌سازی است'
            : (selectedTCP ? 'اینباند انتخاب‌شده TCP است؛ دانلود مستقیم غیرفعال شد' : 'فعال‌سازی دانلود مستقیم با XHTTP + REALITY');
          if (directHint) directHint.textContent = !xrayEngine
            ? (isEdit
              ? 'این تونل با موتور ' + S.engineLabel(engine) + ' ساخته شده و همهٔ ترافیک آن از ایران عبور می‌کند؛ دانلود مستقیم فقط در تونل Xray با XHTTP + REALITY پشتیبانی می‌شود. موتور پس از ساخت قابل تغییر نیست، بنابراین برای دانلود مستقیم یک تونل جدید با موتور Xray بسازید.'
              : 'این موتور همهٔ ترافیک را از ایران عبور می‌دهد و دانلود مستقیم ندارد. برای فعال‌کردن دانلود مستقیم، موتور تونل را Xray (VLESS + REALITY) انتخاب کنید.')
            : (selectedTCP
              ? 'اینباند انتخاب‌شده از نوع TCP + REALITY است و دانلود مستقیم فقط با ترنسپورت XHTTP ممکن است؛ بنابراین برای این تونل غیرفعال شد و همهٔ ترافیک از ایران عبور می‌کند.'
              : (selectedXHTTP
                ? 'اینباند انتخاب‌شده از نوع XHTTP + REALITY است. با فعال کردن دانلود مستقیم، تنظیمات downloadSettings و externalProxy ایران روی همان اینباند اعمال می‌شود تا آپلود از ایران و دانلود مستقیم از IP عمومی سرور خارج انجام شود.'
                : 'آپلود از ایران می‌رود و دانلود مستقیم از IP عمومی سرور خارج روی پورت Xray می‌آید. پورت Xray روی سرور خارج باید در فایروال باز باشد؛ کاربر آدرس سرور خارج را می‌بیند و یک لینک یدک از ایران هم ساخته می‌شود.'));
          if (directNew) {
            if (xrayEngine) {
              directNew.style.display = 'none';
            } else {
              directNew.style.display = '';
              directNew.innerHTML = S.icon('plus') + (isEdit ? ' ساخت تونل جدید Xray برای دانلود مستقیم' : ' انتخاب موتور Xray برای دانلود مستقیم');
            }
          }
          if (!xrayEngine) return;
          var lbl = form.querySelector('#tf-lbl-targetport');
          var hintPort = form.querySelector('#tf-hint-targetport');
          if (selectedItem && selectedItem.meta) {
            lbl.textContent = 'پورت اینباند انتخاب‌شده روی سرور خارج';
            hintPort.textContent = 'پورت #' + selectedItem.meta.port + ' از اینباند «' + (selectedItem.meta.remark || ('#' + selectedItem.meta.id)) + '» در پنل x-ui / 3x-ui خوانده می‌شود و هنگام اعمال تونل همان مقدار استفاده می‌شود.';
          } else if (direct) {
            lbl.textContent = 'پورت XHTTP روی سرور خارج (دانلود مستقیم) *';
            hintPort.textContent = 'Xray روی 0.0.0.0 این پورت گوش می‌دهد؛ هم برای رله ایران و هم برای دانلود مستقیم استفاده می‌شود و باید در فایروال محلی و ابری سرور خارج باز باشد (پیش‌فرض 10443).';
          } else {
            lbl.textContent = 'پورت ورودی VLESS روی سرور خارج *';
            hintPort.textContent = 'Xray روی این پورت و فقط روی آی‌پی GRE سرور خارج گوش می‌دهد (پیش‌فرض 10443).';
          }
        }

        function syncEngine(resetDefaults) {
          var engine = engineSel.value;
          var cur = currentValues();
          var eps = allowedProtocols(engine);
          var curProto = eps.indexOf(cur.protocol) >= 0 ? cur.protocol : 'tcp';
          protoSel.innerHTML = eps.map(function (p) {
            return '<option value="' + p + '"' + (p === curProto ? ' selected' : '') + '>' + p.toUpperCase() + '</option>';
          }).join('');

          var show = function (id, on) { var el = form.querySelector('#' + id); if (el) el.style.display = on ? '' : 'none'; };
          show('tf-row-transport', engine === 'backhaul');
          show('tf-row-sni', engine === 'xray');
          show('tf-row-inbound', engine === 'xray');
          show('tf-row-flow', engine === 'xray');
          if (engine === 'xray') {
            fillInboundOptions();
            setInboundHint();
            loadInbounds();
          }
          show('tf-row-control', engine === 'gre-frp' || engine === 'backhaul');
          show('tf-row-targethost', engine !== 'xray' && engine !== 'sarab');
          show('tf-row-serviceport', engine === 'sarab');
          show('tf-row-servicehost', engine === 'sarab');
          show('tf-row-sarabpaths', engine === 'sarab');
          form.querySelector('#tf-engine-hint').textContent = engineHint(engine);

          var lbl = form.querySelector('#tf-lbl-targetport');
          var hintPort = form.querySelector('#tf-hint-targetport');
          var hintHost = form.querySelector('#tf-hint-targethost');
          if (engine === 'xray') {
            lbl.textContent = 'پورت ورودی VLESS روی سرور خارج *';
            hintPort.textContent = 'Xray روی این پورت و فقط روی آی‌پی GRE سرور خارج گوش می‌دهد (پیش‌فرض 10443).';
          } else if (engine === 'sarab') {
            lbl.textContent = 'پورت ورودی سراب روی سرور خارج *';
            hintPort.textContent = 'سراب روی 0.0.0.0 این پورت در سرور خارج گوش می‌دهد و فقط اتصال‌های دارای Secret معتبر را می‌پذیرد (پیش‌فرض پیشنهادی 2023). این پورت باید در فایروال سرور خارج باز باشد.';
          } else {
            lbl.textContent = 'پورت سرویس مقصد روی سرور خارج *';
            hintPort.textContent = 'سرویسی که روی سرور خارج اجرا است (مثلاً xray/sing-box یا پنل) روی این پورت گوش می‌دهد.';
          }
          if (hintHost) {
            if (engine === 'gre-frp') hintHost.textContent = 'frpc روی خود سرور خارج اجرا می‌شود؛ معمولاً 127.0.0.1 کافی است.';
            else if (engine === 'backhaul') hintHost.textContent = 'خالی = آی‌پی GRE سرور خارج؛ سرویس مقصد باید روی 0.0.0.0 یا آی‌پی GRE گوش دهد.';
            else hintHost.textContent = 'خالی = آی‌پی GRE سرور خارج؛ می‌توانید هر آدرس قابل دسترس از طریق GRE را وارد کنید.';
          }
          if (transportSel) transportSel.disabled = (engine !== 'backhaul');
          var tr = transportSel ? transportSel.value : 'tcp';
          if (engine === 'backhaul' && tr === 'udp' && protoSel.value !== 'udp') protoSel.value = 'udp';
          syncDirect();

          if (resetDefaults) {
            var prev = defaultsFor(lastEngine);
            var next = defaultsFor(engine);
            var keepHost = cur.target_host && cur.target_host !== prev.host && engine !== 'xray';
            var keepPort = cur.target_port && cur.target_port !== prev.port;
            targetHost.value = keepHost ? cur.target_host : next.host;
            targetPort.value = keepPort ? cur.target_port : next.port;
          }
          lastEngine = engine;
        }

        if (isEdit) {
          // keep the saved values; protocol list must still match the engine
          var eps0 = allowedProtocols(engineSel.value);
          var savedProto = existing.protocol || 'tcp';
          protoSel.innerHTML = eps0.map(function (p) {
            return '<option value="' + p + '"' + (p === savedProto ? ' selected' : '') + '>' + p.toUpperCase() + '</option>';
          }).join('');
          syncEngine(false);
        } else {
          syncEngine(true);
        }
        engineSel.addEventListener('change', function () { syncEngine(true); });
        if (protoSel) protoSel.addEventListener('change', function () {
          if (engineSel.value === 'backhaul' && transportSel && transportSel.value === 'udp' && protoSel.value !== 'udp') {
            protoSel.value = 'udp';
          }
        });
        if (transportSel) transportSel.addEventListener('change', function () {
          if (transportSel.value === 'udp' && protoSel.value !== 'udp') protoSel.value = 'udp';
        });
        if (directChk) directChk.addEventListener('change', syncDirect);
        if (inboundSel) inboundSel.addEventListener('change', function () {
          selectedInboundID = inboundSel.value || '';
          applySelectedInbound();
        });
        // If an existing inbound was already selected (edit mode), reflect its
        // port/SNI even before the full panel list finishes loading.
        if (isEdit && selectedInboundID && existing.engine_config) {
          var existingInb = {
            meta: {
              id: String(existing.engine_config.xui_inbound_id), port: existing.target_port,
              remark: existing.engine_config.xui_inbound_remark || '',
              network: existing.engine_config.xhttp ? 'xhttp' : 'tcp',
              xhttp: !!existing.engine_config.xhttp, supported: true,
              sni: existing.engine_config.server_name || '', flow: existing.engine_config.flow || ''
            }
          };
          // Only used until the real panel list arrives.
          if (!inboundByID(existingInb.meta.id)) xuiInbounds.push(existingInb);
        }
        var directNewBtn = form.querySelector('#tf-direct-new');
        if (directNewBtn) directNewBtn.addEventListener('click', function () {
          if (isEdit) {
            S.closeModal();
            openTunnelForm(null, nodes, onDone, 'xray');
            return;
          }
          engineSel.value = 'xray';
          syncEngine(true);
          if (directChk) {
            try { directChk.focus(); } catch (e) { /* ignore */ }
          }
        });

        form.addEventListener('submit', function (ev) {
          ev.preventDefault();
          errBox.hidden = true;
          var fd = new FormData(form);
          var engine = isEdit ? existing.engine : engineSel.value;
          var num = function (name) { var v = String(fd.get(name) || '').trim(); if (!v) return 0; var n = parseInt(v, 10); return isFinite(n) ? n : 0; };
          var payload = {
            name: String(fd.get('name') || '').trim(),
            node_id: String(fd.get('node_id') || ''),
            engine: engine,
            protocol: String(fd.get('protocol') || 'tcp'),
            enabled: !!form.querySelector('input[name="enabled"]').checked,
            auto_start: !!form.querySelector('input[name="auto_start"]').checked,
            auto_restart: !!form.querySelector('input[name="auto_restart"]').checked,
            public_port: num('public_port'),
            target_host: String(fd.get('target_host') || '').trim(),
            target_port: num('target_port'),
            control_port: num('control_port'),
            hub_iface: String(fd.get('hub_iface') || '').trim().toLowerCase(),
            gre_local_ip: String(fd.get('gre_local_ip') || '').trim(),
            gre_remote_ip: String(fd.get('gre_remote_ip') || '').trim(),
            gre_key: num('gre_key'),
            secret: String(fd.get('secret') || '').trim()
          };
          if (engine === 'backhaul') {
            payload.engine_config = { transport: transportSel ? transportSel.value : 'tcp' };
          } else if (engine === 'xray') {
            var chosenInbound = inboundByID(inboundSel ? inboundSel.value : '');
            var chosenInboundID = inboundSel && inboundSel.value ? parseInt(inboundSel.value, 10) || 0 : 0;
            if (chosenInboundID > 0 && !chosenInbound) {
              errBox.textContent = 'اینباند انتخاب‌شده در پنل x-ui / 3x-ui پیدا نشد؛ حالت خودکار را انتخاب کنید یا اتصال پنل را بررسی کنید.';
              errBox.hidden = false; return;
            }
            if (chosenInbound && !chosenInbound.meta.supported) {
              errBox.textContent = 'فقط اینباندهای VLESS + REALITY با ترنسپورت TCP یا XHTTP برای تونل Xray پشتیبانی می‌شوند.';
              errBox.hidden = false; return;
            }
            payload.engine_config = {
              server_name: String(fd.get('server_name') || '').trim(),
              flow: String(fd.get('flow') || ''),
              direct_download: !!(directChk && directChk.checked),
              create_new_inbound: chosenInboundID ? false : !!(createNewChk && createNewChk.checked),
              inbound_id: chosenInboundID
            };
          } else if (engine === 'sarab') {
            payload.engine_config = {
              service_port: num('service_port'),
              service_host: String(fd.get('service_host') || '').trim(),
              sarab_paths: String(fd.get('sarab_paths') || '').trim()
            };
          }
          if (!payload.name) { errBox.textContent = 'نام تونل را وارد کنید.'; errBox.hidden = false; return; }
          if (!payload.node_id) { errBox.textContent = 'سرور خارجی را انتخاب کنید.'; errBox.hidden = false; return; }
          if (payload.public_port !== 0 && !(payload.public_port >= 1 && payload.public_port <= 65535)) { errBox.textContent = 'پورت عمومی باید بین ۱ تا ۶۵۵۳۵ باشد یا خالی بماند تا خودکار انتخاب شود.'; errBox.hidden = false; return; }
          if (engine !== 'xray' && !(payload.target_port >= 1 && payload.target_port <= 65535)) { errBox.textContent = engine === 'sarab' ? 'پورت ورودی سراب روی سرور خارج را وارد کنید.' : 'پورت سرویس مقصد را وارد کنید.'; errBox.hidden = false; return; }
          if (engine === 'sarab') {
            if (!(payload.engine_config.service_port >= 1 && payload.engine_config.service_port <= 65535)) { errBox.textContent = 'پورت سرویس مقصد روی سرور خارج (service_port) را وارد کنید.'; errBox.hidden = false; return; }
            if (payload.engine_config.service_port === payload.target_port) { errBox.textContent = 'پورت سرویس مقصد نباید با پورت ورودی سراب یکی باشد.'; errBox.hidden = false; return; }
          }
          if (engine === 'backhaul' && payload.engine_config.transport === 'udp' && payload.protocol !== 'udp') { errBox.textContent = 'برای ترنسپورت udp باید پروتکل تونل udp باشد.'; errBox.hidden = false; return; }

          S.busy(submit, true, isEdit ? 'در حال ذخیره و اعمال…' : 'در حال ساخت و راه‌اندازی…');
          var req = isEdit
            ? S.api('/tunnels/' + encodeURIComponent(existing.id), { method: 'PUT', body: payload })
            : S.api('/tunnels', { method: 'POST', body: payload });
          req.then(function (res) {
            S.closeModal();
            if (onDone) onDone(res);
          }, function (e) {
            S.busy(submit, false);
            errBox.textContent = e.message || 'ذخیره ناموفق بود';
            errBox.hidden = false;
            try { errBox.scrollIntoView({ block: 'nearest' }); } catch (err) { /* ignore */ }
          });
        });
      }
    });
  }

  function repairIssueHtml(is) {
    is = is || {};
    var fixed = is.fixed === true;
    return '<div class="card compact" style="margin-bottom:8px">' +
      '<div style="display:flex;justify-content:space-between;gap:8px;align-items:center;flex-wrap:wrap">' +
      '<strong>' + S.esc(is.tunnel_name || 'عمومی') + '</strong>' +
      '<span class="badge ' + (fixed ? 'ok' : 'err') + '">' + (fixed ? 'برطرف شد' : 'نیاز به اقدام') + '</span>' +
      '</div>' +
      '<div class="small" style="margin-top:6px;line-height:1.8">' + S.esc(is.message || '') + '</div>' +
      (is.action ? '<div class="form-note">' + S.esc(is.action) + '</div>' : '') +
      '</div>';
  }

  function repairOutcomeHtml(o) {
    o = o || {};
    var ok = o.ok === true;
    return '<div class="card compact" style="margin-bottom:8px">' +
      '<div style="display:flex;justify-content:space-between;gap:8px;align-items:center;flex-wrap:wrap">' +
      '<strong>' + S.esc(o.tunnel_name || '') + '</strong>' +
      '<span class="badge ' + (ok ? 'ok' : 'err') + '">' + (ok ? 'فعال' : 'ناموفق') + '</span>' +
      '</div>' +
      (o.message ? '<div class="small" style="margin-top:6px;line-height:1.8">' + S.esc(o.message) + '</div>' : '') +
      (o.warnings && o.warnings.length ? '<div class="form-note">' + o.warnings.map(S.esc).join('<br>') + '</div>' : '') +
      '</div>';
  }

  function repairBodyHtml(job) {
    job = job || {};
    var issues = job.issues || [];
    var outcomes = job.outcomes || [];
    if (job.running) {
      var seen = issues.length ? '<p class="muted small">' + S.num(String(issues.length)) + ' مورد تا این لحظه شناسایی شد…</p>' : '';
      return '<div class="boot-screen" style="min-height:150px"><div class="spinner"></div>' +
        '<p>' + S.esc(job.step || 'در حال بررسی…') + '</p>' + seen + '</div>';
    }
    var remaining = job.remaining_count || 0;
    var html = '<div class="banner ' + (remaining ? '' : 'info') + '"><span class="b-ico">' + (remaining ? '⚠' : '✓') + '</span>' +
      '<div>' + S.esc(job.message || (remaining ? 'بعضی مشکلات نیاز به اقدام دستی دارند.' : 'بررسی کامل شد.')) + '</div></div>';
    if (issues.length) {
      html += '<h4 style="margin:12px 0 8px">مشکلات شناسایی‌شده</h4>' +
        '<div class="small muted" style="margin-bottom:8px">' +
        S.num(String(job.fixed_count || 0)) + ' مورد به‌صورت خودکار برطرف شد' +
        (remaining ? ' و ' + S.num(String(remaining)) + ' مورد نیاز به اقدام شما دارد.' : '.') + '</div>' +
        issues.map(repairIssueHtml).join('');
    }
    if (outcomes.length) {
      html += '<h4 style="margin:14px 0 8px">نتیجهٔ اعمال تونل‌ها</h4>' + outcomes.map(repairOutcomeHtml).join('');
    }
    if (!issues.length && !outcomes.length) {
      html += '<p class="muted">مشکلی پیدا نشد.</p>';
    }
    html += '<div class="modal-foot"><button type="button" class="btn btn-primary" data-repair-close>بستن</button></div>';
    return html;
  }

  function reportApply(res, warnings) {
    if (warnings && warnings.length) {
      warnings.forEach(function (w) { S.toast('هشدار: ' + w, 'warn', 8000); });
    }
    if (!res) return;
    if (res.ok) {
      S.toast(res.message || 'عملیات با موفقیت انجام شد.', 'ok');
    } else {
      S.toast(res.message || res.error || 'عملیات ناموفق بود.', 'err', 10000);
    }
  }

  P.tunnels = {
    render: function (root) {
      var alive = true;
      var tunnels = [];
      var nodes = [];

      function draw() {
        var head = S.pageHead('تونل‌ها', 'هر تونل پورت عمومی سرور ایران را از طریق GRE به سرویس مقصد روی سرور خارج متصل می‌کند؛ در حالت عادی آپلود و دانلود از همین تونل عبور می‌کنند و در Xray با «دانلود مستقیم» فقط آپلود از ایران می‌رود و دانلود مستقیم از سرور خارج می‌آید.',
          '<button type="button" class="btn btn-success" data-action="repair">' + S.icon('wrench') + ' رفع خودکار مشکلات</button>' +
          '<button type="button" class="btn btn-primary" data-action="new">' + S.icon('plus') + ' تونل جدید</button>');
        var body;
        if (!tunnels.length) {
          body = '<div class="empty"><strong>هنوز تونلی ساخته نشده است</strong>' +
            '<p>ابتدا مطمئن شوید یک سرور خارجی آنلاین دارید و آی‌پی عمومی سرور ایران در تنظیمات ثبت شده است. سپس اولین تونل را بسازید.</p>' +
            '<button type="button" class="btn btn-primary" data-action="new">' + S.icon('plus') + ' ساخت اولین تونل</button></div>';
        } else {
          body = '<div class="stack">' + tunnels.map(tunnelCard).join('') + '</div>';
        }
        root.innerHTML = head + S.dryBanner() + body;
      }

      function load(showLoading) {
        if (showLoading) root.innerHTML = S.loadingHtml();
        return Promise.all([S.fetchTunnels(), S.fetchNodes(), S.fetchEngines().catch(function () { return S.state.engines; })]).then(function (res) {
          if (!alive) return;
          tunnels = res[0];
          nodes = res[1];
          draw();
        }, function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('تونل‌ها', '') + S.errorBanner(e.message || 'بارگذاری تونل‌ها ناموفق بود', 'tun-retry');
          var b = document.getElementById('tun-retry');
          if (b) b.addEventListener('click', function () { load(true); });
        });
      }

      function runRepair(btn) {
        var stopped = false;
        if (btn) S.busy(btn, true, 'در حال رفع مشکلات…');
        repairStop = function () {
          stopped = true;
          if (repairTimer) clearTimeout(repairTimer);
          repairTimer = null;
        };
        var wrap = S.modal({
          title: 'رفع خودکار مشکلات تونل‌ها',
          wide: true,
          body: repairBodyHtml({ running: true, step: 'در حال شروع بررسی…', issues: [] }),
          onClose: function () {
            if (repairStop) repairStop();
            if (btn) S.busy(btn, false);
          }
        });
        if (wrap) {
          wrap.addEventListener('click', function (ev) {
            var c = ev.target && ev.target.closest ? ev.target.closest('[data-repair-close]') : null;
            if (c) S.closeModal(false);
          });
        }
        function paint(job) {
          if (stopped || !wrap) return;
          var body = wrap.querySelector('.modal-body');
          if (body) body.innerHTML = repairBodyHtml(job || { running: true, step: 'در حال بررسی…', issues: [] });
        }
        function poll() {
          if (stopped || !alive) return;
          S.api('/tunnels/repair', {}).then(function (res) {
            if (stopped || !alive) return;
            var job = res && res.repair;
            paint(job);
            if (job && job.running) {
              repairTimer = setTimeout(poll, 800);
            } else {
              if (btn) S.busy(btn, false);
              if (job) S.toast(job.message || 'بررسی کامل شد.', job.remaining_count ? 'warn' : 'ok', 9000);
              load(false);
            }
          }, function (e) {
            if (stopped || !alive) return;
            paint({ running: false, issues: [], outcomes: [], fixed_count: 0, remaining_count: 1,
              message: 'دریافت نتیجهٔ رفع مشکلات ناموفق بود: ' + (e.message || 'خطای نامشخص') });
            if (btn) S.busy(btn, false);
          });
        }
        S.api('/tunnels/repair', { method: 'POST', body: {} }).then(function (res) {
          if (stopped || !alive) return;
          var job = res && res.repair;
          paint(job);
          repairTimer = setTimeout(poll, 500);
        }, function (e) {
          if (stopped || !alive) return;
          paint({ running: false, issues: [], outcomes: [], fixed_count: 0, remaining_count: 1,
            message: 'شروع رفع خودکار مشکلات ناموفق بود: ' + (e.message || 'خطای نامشخص') });
          if (btn) S.busy(btn, false);
          S.toast(e.message || 'شروع رفع خودکار مشکلات ناموفق بود', 'err', 9000);
        });
      }

      root.onclick = function (ev) {
        var t = ev.target;
        if (!t || !t.closest) return;
        var btn = t.closest('[data-action]');
        if (!btn) return;
        var action = btn.getAttribute('data-action');
        var id = btn.getAttribute('data-id');
        if (action === 'repair') {
          runRepair(btn);
          return;
        }
        if (action === 'new') {
          openTunnelForm(null, nodes, function (res) {
            reportApply(res && res.apply, null);
            load(false);
          });
          return;
        }
        var tunnel = null;
        for (var i = 0; i < tunnels.length; i++) { if (tunnels[i].id === id) { tunnel = tunnels[i]; break; } }
        if (!tunnel) return;
        if (action === 'edit') {
          openTunnelForm(tunnel, nodes, function (res) {
            reportApply(res && res.apply, res && res.warnings);
            load(false);
          });
        } else if (action === 'delete') {
          S.confirmDlg({
            title: 'حذف تونل',
            message: 'تونل «' + tunnel.name + '» حذف شود؟ در صورت فعال بودن، ابتدا روی هر دو سرور متوقف می‌شود. تنظیمات GRE و پورت آزاد خواهند شد.',
            ok: 'حذف تونل',
            danger: true
          }).then(function (yes) {
            if (!yes) return;
            S.api('/tunnels/' + encodeURIComponent(id), { method: 'DELETE' }).then(function (res) {
              if (res.warnings && res.warnings.length) res.warnings.forEach(function (w) { S.toast('هشدار: ' + w, 'warn', 7000); });
              S.toast('تونل حذف شد.', 'ok');
              load(false);
            }, function (e) { S.toast(e.message || 'حذف ناموفق بود', 'err'); });
          });
        } else if (action === 'apply' || action === 'restart' || action === 'stop' || action === 'status') {
          var labels = { apply: 'در حال راه‌اندازی…', restart: 'در حال ری‌استارت…', stop: 'در حال توقف…', status: 'در حال بررسی…' };
          S.busy(btn, true, labels[action]);
          S.api('/tunnels/' + encodeURIComponent(id) + '/' + action, { method: 'POST', body: {} }).then(function (res) {
            if (action === 'stop') {
              if (res.warnings && res.warnings.length) res.warnings.forEach(function (w) { S.toast('هشدار: ' + w, 'warn', 8000); });
              S.toast((res.warnings && res.warnings.length) ? 'توقف با هشدار انجام شد.' : 'تونل متوقف شد.', (res.warnings && res.warnings.length) ? 'warn' : 'ok');
            } else if (action === 'status') {
              var ap = res.apply || {};
              S.toast(ap.message || (ap.ok ? 'تونل فعال است.' : 'وضعیت نامشخص'), ap.ok ? 'ok' : 'warn', 7000);
            } else {
              reportApply(res.apply, res.warnings);
            }
            load(false);
          }, function (e) {
            S.busy(btn, false);
            S.toast(e.message || 'عملیات ناموفق بود', 'err', 9000);
            load(false);
          });
        }
      };

      load(true);
      S.currentRefresh = function () { return load(false); };
      timer = setInterval(function () {
        if (document.hidden) return;
        var modalRoot = document.getElementById('modal-root');
        if (modalRoot && modalRoot.children.length) return;
        load(false);
      }, 15000);

      this.destroy = function () {
        alive = false;
        if (repairStop) repairStop();
        if (timer) clearInterval(timer);
        timer = null;
        root.onclick = null;
      };
    }
  };
})();
