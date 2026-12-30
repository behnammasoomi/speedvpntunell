/* Dashboard page */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;
  var timer = null;

  function statCard(label, value, foot, iconName, iconCls, valueClass) {
    return '<div class="card stat-card">' +
      '<div class="stat-top"><span>' + S.esc(label) + '</span><span class="stat-icon ' + (iconCls || '') + '">' + S.icon(iconName) + '</span></div>' +
      '<div class="stat-value' + (valueClass ? ' ' + valueClass : '') + '">' + value + '</div>' +
      '<div class="stat-foot">' + (foot || '') + '</div></div>';
  }

  function flowNode(title, value, sub, accent) {
    return '<div class="flow-node' + (accent ? ' accent' : '') + '"><span class="t">' + S.esc(title) + '</span>' +
      '<span class="v">' + S.esc(value) + '</span>' + (sub ? '<span class="s">' + S.esc(sub) + '</span>' : '') + '</div>';
  }

  function flowHtml(ov) {
    var tunnel = null;
    var list = (ov.tunnels || []);
    for (var i = 0; i < list.length; i++) {
      if (list[i].status === 'running' && list[i].enabled) { tunnel = list[i]; break; }
    }
    if (!tunnel) {
      for (var j = 0; j < list.length; j++) { if (list[j].enabled) { tunnel = list[j]; break; } }
    }
    var hubIp = (ov.panel && ov.panel.public_ip) || (tunnel && tunnel.hub_public_ip) || 'IP سرور ایران';
    if (!tunnel) {
      return '<div class="flow">' +
        flowNode('کاربران', 'ورودی از ایران', hubIp, true) +
        '<div class="flow-arrow">⇄</div>' +
        flowNode('سرور ایران', 'پنل فعال است', 'آی‌پی عمومی: ' + hubIp) +
        '<div class="flow-arrow">⇄</div>' +
        flowNode('تونل', 'هنوز تونلی ساخته نشده', 'ابتدا یک سرور خارجی اضافه و سپس تونل بسازید') +
        '</div>' +
        '<div class="form-note mt-12">برای شروع: از بخش «سرورهای خارجی» یک سرور اضافه کنید، دستور نصب عامل را روی آن اجرا کنید و سپس در بخش «تونل‌ها» اولین تونل GRE + FRP را بسازید.</div>';
    }
    var node = S.nodeOf(tunnel.node_id);
    var nodeName = tunnel.node_name || (node ? node.name : 'سرور خارج');
    var nodeIp = node ? node.public_ip : '؟';
    var direct = !!(tunnel.engine === 'xray' && (tunnel.direct_download === true || (tunnel.engine_config && tunnel.engine_config.direct_download === true)));
    var dest;
    if (tunnel.engine === 'xray') {
      dest = direct
        ? 'Xray VLESS XHTTP + REALITY روی پورت ' + tunnel.target_port + ' نود خارجی'
        : 'Xray VLESS Reality روی پورت ' + tunnel.target_port + ' نود خارجی';
    } else {
      dest = (tunnel.target_host || '127.0.0.1') + ':' + tunnel.target_port;
    }
    var gre = (tunnel.gre_local_ip && tunnel.gre_remote_ip) ? tunnel.gre_local_ip + ' ⇄ ' + tunnel.gre_remote_ip : 'GRE خودکار';
    var userNode = direct
      ? flowNode('کاربران', 'آپلود از ایران • دانلود مستقیم از خارج', 'لینک اصلی: ' + nodeIp + ':' + tunnel.target_port, true)
      : flowNode('کاربران', 'اتصال به سرور ایران', 'ورود آپلود • خروج دانلود', true);
    var directNote = direct
      ? '<div class="form-note mt-12">دانلود مستقیم فعال است: آپلود از ایران روی تونل GRE می‌رود و دانلود کاربر مستقیماً از IP عمومی سرور خارج (' + S.esc(nodeIp + ':' + tunnel.target_port) + ') می‌آید. پورت ' + S.esc(String(tunnel.target_port)) + '/TCP باید در فایروال محلی و ابری سرور خارج باز باشد؛ «لینک یدک» هر دو مسیر را از ایران می‌برد.</div>'
      : '';
    return '<div class="flow">' +
      userNode +
      '<div class="flow-arrow">⇄</div>' +
      flowNode('سرور ایران (ورودی)', hubIp + ':' + tunnel.public_port, 'پورت عمومی ' + tunnel.engine.toUpperCase()) +
      '<div class="flow-arrow">⇄</div>' +
      flowNode('تونل', S.engineLabel(tunnel.engine), gre) +
      '<div class="flow-arrow">⇄</div>' +
      flowNode('سرور خارج (خروجی)', nodeName + ' — ' + nodeIp, 'مقصد آپلود • منبع دانلود') +
      '<div class="flow-arrow">⇄</div>' +
      flowNode('مقصد نهایی', dest, 'سرویس خروجی روی سرور خارج') +
      '</div>' +
      directNote +
      '<div class="row mt-12"><span class="tag">تونل نمایش‌داده‌شده: ' + S.esc(tunnel.name) + '</span>' + (direct ? '<span class="tag">دانلود مستقیم</span>' : '') + S.statusBadge(tunnel.status) + '</div>';
  }

  function tunnelsTable(ov) {
    var list = ov.tunnels || [];
    if (!list.length) {
      return '<div class="empty"><strong>هنوز تونلی ساخته نشده است</strong><p>پس از افزودن سرور خارجی، اولین تونل را بسازید تا ترافیک کاربران از طریق ایران به سرور خارج و اینترنت منتقل شود.</p><button type="button" class="btn btn-primary" data-goto="tunnels">ساخت تونل</button></div>';
    }
    var rows = list.slice(0, 6).map(function (t) {
      var direct = !!(t.engine === 'xray' && (t.direct_download === true || (t.engine_config && t.engine_config.direct_download === true)));
      return '<tr><td><b>' + S.esc(t.name) + '</b><div class="tag mt-8">' + S.esc(S.engineLabel(t.engine)) + (direct ? ' · دانلود مستقیم' : '') + '</div></td>' +
        '<td>' + S.statusBadge(t.enabled ? t.status : 'stopped') + '</td>' +
        '<td class="mono">' + S.num(t.public_port + ' ⇄ ' + t.target_port) + '</td>' +
        '<td>' + S.esc(t.node_name || '—') + '</td>' +
        '<td class="small muted">' + S.timeAgo(t.last_check) + '</td></tr>';
    }).join('');
    return '<div class="table-wrap"><table><thead><tr><th>تونل</th><th>وضعیت</th><th class="mono">پورت‌ها</th><th>سرور خارجی</th><th>آخرین بررسی</th></tr></thead><tbody>' + rows + '</tbody></table></div>';
  }

  function nodesTable(ov) {
    var list = ov.nodes || [];
    if (!list.length) {
      return '<div class="empty"><strong>سرور خارجی ثبت نشده است</strong><p>سرور خروجی (خارج از ایران) را اضافه کنید تا ترافیک از آن خارج شود.</p><button type="button" class="btn btn-primary" data-goto="nodes">افزودن سرور خارجی</button></div>';
    }
    var rows = list.slice(0, 6).map(function (n) {
      var m = n.metrics || {};
      var mem = S.pct(m.mem_used, m.mem_total);
      var hasMetrics = !!(m.hostname || m.timestamp);
      var traffic = hasMetrics
        ? '<div class="small muted">دریافت (RX): <b>' + S.num(S.fmtBytes(m.rx_bytes)) + '</b> • ارسال (TX): <b>' + S.num(S.fmtBytes(m.tx_bytes)) + '</b></div>' +
          '<div class="small faint">زنده: ' + S.num('↓ ' + S.fmtRate(m.rx_rate)) + ' / ' + S.num('↑ ' + S.fmtRate(m.tx_rate)) + (n.online ? '' : ' • آخرین مقدار') + '</div>'
        : '<div class="small faint">ترافیک: —</div>';
      return '<tr><td><b>' + S.esc(n.name) + '</b><div class="small muted mono">' + S.esc(n.public_ip) + '</div>' + traffic + '</td>' +
        '<td>' + (n.enabled ? (n.online ? '<span class="badge ok">آنلاین</span>' : '<span class="badge err">آفلاین</span>') : '<span class="badge idle">غیرفعال</span>') + '</td>' +
        '<td>' + S.fmtMs(n.latency_ms) + '</td>' +
        '<td><div class="meter ' + S.meterClass(mem) + '" title="حافظه"><i style="width:' + mem.toFixed(1) + '%"></i></div></td>' +
        '<td class="small muted">' + S.timeAgo(n.last_seen) + '</td></tr>';
    }).join('');
    return '<div class="table-wrap"><table><thead><tr><th>سرور</th><th>وضعیت</th><th>تأخیر</th><th>حافظه</th><th>آخرین ارتباط</th></tr></thead><tbody>' + rows + '</tbody></table></div>';
  }

  function enginesGrid(ov) {
    var list = ov.engines || [];
    if (!list.length) return '';
    return '<div class="grid grid-4">' + list.map(function (e) {
      return '<div class="card engine-card">' +
        '<div class="head"><span class="name">' + S.esc(e.label || e.name) + '</span>' +
        (e.ready ? '<span class="badge ok">آماده</span>' : '<span class="badge warn">نیازمند باینری</span>') + '</div>' +
        '<div class="desc">' + S.esc(e.description || '') + '</div>' +
        '<div class="foot">' + (e.protocols || []).map(function (p) { return '<span class="tag">' + S.esc(String(p).toUpperCase()) + '</span>'; }).join('') +
        '<span class="tag mono">' + S.esc(e.binary || '') + '</span></div>' +
        (e.ready_note ? '<div class="small faint">' + S.esc(e.ready_note) + '</div>' : '') +
        '</div>';
    }).join('') + '</div>';
  }

  function logsTable(logs) {
    if (!logs || !logs.length) return '<div class="empty">هنوز رویدادی ثبت نشده است.</div>';
    var rows = logs.slice(0, 8).map(function (l) {
      return '<tr><td class="small muted nowrap">' + S.fmtDate(l.time) + '</td>' +
        '<td><span class="tag mono">' + S.esc(l.action) + '</span></td>' +
        '<td class="small">' + S.esc(l.user || '—') + '</td>' +
        '<td class="small">' + S.esc(l.detail || l.target || '') + '</td></tr>';
    }).join('');
    return '<div class="table-wrap"><table><thead><tr><th>زمان</th><th>رویداد</th><th>کاربر</th><th>توضیح</th></tr></thead><tbody>' + rows + '</tbody></table></div>';
  }

  function html(ov, logs) {
    var counts = ov.counts || {};
    var m = ov.metrics || {};
    var memPct = S.pct(m.mem_used, m.mem_total);
    var diskPct = S.pct(m.disk_used, m.disk_total);
    var running = counts.running_tunnels || 0, totalT = counts.tunnels || 0;
    var online = counts.online_nodes || 0, totalN = counts.nodes || 0;
    var transitRx = 0, transitTx = 0, transitCount = 0;
    (ov.tunnels || []).forEach(function (t) {
      if (!t.enabled) return;
      if (t.status === 'running' || t.status === 'degraded') {
        transitRx += Number(t.rx_bytes || 0);
        transitTx += Number(t.tx_bytes || 0);
        transitCount++;
      }
    });

    var cards =
      statCard('تونل‌های فعال', S.fa(running) + ' <small>از ' + S.fa(totalT) + '</small>',
        totalT ? (running === totalT ? '<span class="badge ok">همه فعال</span>' : '<span class="badge warn">' + S.fa(totalT - running) + ' غیرفعال یا دارای خطا</span>') : '<span class="muted">هنوز تونلی نیست</span>',
        'tunnels', '') +
      statCard('سرورهای خارجی آنلاین', S.fa(online) + ' <small>از ' + S.fa(totalN) + '</small>',
        totalN ? (online === totalN ? '<span class="badge ok">همه در دسترس</span>' : '<span class="badge warn">' + S.fa(totalN - online) + ' آفلاین</span>') : '<span class="muted">سروری ثبت نشده</span>',
        'nodes', 'violet') +
      statCard('ترافیک کارت شبکه سرور ایران',
        '<div class="traffic-kpis">' +
        '<div class="traffic-kpi"><span class="k">دریافت کارت شبکه (RX)</span><b>' + S.num(S.fmtBytes(m.rx_bytes)) + '</b></div>' +
        '<div class="traffic-kpi"><span class="k">ارسال کارت شبکه (TX)</span><b>' + S.num(S.fmtBytes(m.tx_bytes)) + '</b></div>' +
        '</div>',
        '<div class="traffic-kpis" style="gap:6px">' +
        '<div class="row" style="gap:10px"><span>زنده:</span><span>دریافت <b>' + S.num(S.fmtRate(m.rx_rate)) + '</b></span><span>ارسال <b>' + S.num(S.fmtRate(m.tx_rate)) + '</b></span></div>' +
        '<span class="traffic-note">شمارندهٔ کارت شبکهٔ فیزیکی؛ بسته‌های GRE و ترافیک کاربران را با هم می‌شمارد. برای تفکیک آپلود و دانلود کاربران، کارت «ترافیک عبوری کاربران از تونل» را ببینید.</span>' +
        '</div>',
        'path', 'green', 'traffic-card') +
      statCard('منابع سرور ایران', 'CPU ' + S.fa(Math.round(Number(m.cpu_percent || 0))) + '٪',
        '<div style="width:100%">' +
        '<div class="meter ' + S.meterClass(Number(m.cpu_percent || 0)) + '" title="پردازنده"><i style="width:' + Math.min(100, Number(m.cpu_percent || 0)).toFixed(1) + '%"></i></div>' +
        '<div class="small muted mt-8">حافظه: ' + S.fa(Math.round(memPct)) + '٪ (' + S.esc(S.fmtBytes(m.mem_used)) + ' از ' + S.esc(S.fmtBytes(m.mem_total)) + ')</div>' +
        '<div class="small muted">دیسک: ' + S.fa(Math.round(diskPct)) + '٪ (' + S.esc(S.fmtBytes(m.disk_used)) + ' از ' + S.esc(S.fmtBytes(m.disk_total)) + ')</div>' +
        '<div class="small muted">بار سیستم: ' + S.fmtNum(m.load1, 2) + ' • آپ‌تایم: ' + S.esc(S.fmtUptime(m.uptime_sec)) + '</div>' +
        '</div>',
        'cpu', 'amber');

    return S.pageHead('داشبورد', 'خلاصه وضعیت سرور ایران (ورودی) و سرورهای خارجی (خروجی)',
      '<button type="button" class="btn btn-primary" data-goto="tunnels">' + S.icon('tunnels') + ' مدیریت تونل‌ها</button>' +
      '<button type="button" class="btn btn-ghost" data-goto="nodes">' + S.icon('plus') + ' افزودن سرور خارجی</button>') +
      S.dryBanner() +
      '<div class="grid grid-4">' + cards + '</div>' +

      '<div class="card mt-20">' +
      '<div class="card-title"><h3>ترافیک عبوری کاربران از تونل</h3><span class="hint">شمارندهٔ GRE سمت ایران — ' + S.fa(transitCount) + ' تونل فعال — جدا محاسبه می‌شود</span></div>' +
      '<div class="traffic-summary">' +
      '<div class="traffic-kpi big"><span class="k">دانلود کاربران — بازگشت از سرور خارج به ایران (RX تونل)</span><b>' + S.num(S.fmtBytes(transitRx)) + '</b></div>' +
      '<div class="traffic-kpi big"><span class="k">آپلود کاربران — ارسال از ایران به سرور خارج (TX تونل)</span><b>' + S.num(S.fmtBytes(transitTx)) + '</b></div>' +
      '</div>' +
      '<div class="traffic-note mt-12">آپلود کاربر از ایران به سرویس مقصد در سرور خارج می‌رود و دانلود کاربر از سرور خارج به ایران برمی‌گردد؛ به همین دلیل در حالت عادی هر دو جهت از تونل و سرور ایران عبور می‌کنند. این اعداد فقط از تونل‌های فعال یا معیوب جمع می‌شوند و جدا از شمارندهٔ کارت شبکه هستند. در Xray با «دانلود مستقیم»، دانلود کاربران از تونل و ایران عبور نمی‌کند و مستقیم از سرور خارج می‌آید؛ بنابراین در RX تونل دیده نمی‌شود و در ترافیک کارت شبکهٔ سرور خارج لحاظ می‌شود.</div>' +
      '</div>' +

      '<div class="card mt-20">' +
      '<div class="card-title"><h3>مسیر ترافیک</h3><span class="hint">آپلود: کاربر به ایران و سپس به سرور خارج • دانلود: از سرور خارج به ایران و سپس به کاربر (در دانلود مستقیم Xray: دانلود مستقیم از سرور خارج به کاربر)</span></div>' +
      flowHtml(ov) +
      '</div>' +

      '<div class="grid grid-2" style="margin-top:16px">' +
      '<div class="card"><div class="card-title"><h3>تونل‌ها</h3><button type="button" class="btn btn-ghost btn-sm" data-goto="tunnels">مشاهده همه</button></div>' + tunnelsTable(ov) + '</div>' +
      '<div class="card"><div class="card-title"><h3>سرورهای خارجی</h3><button type="button" class="btn btn-ghost btn-sm" data-goto="nodes">مدیریت سرورها</button></div>' + nodesTable(ov) + '</div>' +
      '</div>' +

      '<div class="card mt-20">' +
      '<div class="card-title"><h3>موتورهای تونل</h3><span class="hint">وضعیت آمادگی باینری‌ها روی سرور ایران</span></div>' +
      enginesGrid(ov) +
      '</div>' +

      '<div class="card mt-20">' +
      '<div class="card-title"><h3>آخرین رویدادها</h3><button type="button" class="btn btn-ghost btn-sm" data-goto="logs">گزارش کامل</button></div>' +
      logsTable(logs) +
      '</div>';
  }

  P.dashboard = {
    render: function (root) {
      var alive = true;

      function load() {
        return Promise.all([
          S.fetchCore(),
          S.api('/logs?limit=8').then(function (d) { return d.logs || []; }, function () { return []; })
        ]).then(function (res) {
          if (!alive) return;
          root.innerHTML = html(res[0], res[1]);
        }, function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('داشبورد', '') + S.errorBanner(e.message || 'بارگذاری اطلاعات ناموفق بود', 'dash-retry');
          var b = document.getElementById('dash-retry');
          if (b) b.addEventListener('click', function () { root.innerHTML = S.loadingHtml(); load(); });
        });
      }

      root.innerHTML = S.loadingHtml();
      load();
      S.currentRefresh = load;
      timer = setInterval(function () {
        if (document.hidden) return;
        var modalRoot = document.getElementById('modal-root');
        if (modalRoot && modalRoot.children.length) return;
        load();
      }, 10000);

      this.destroy = function () {
        alive = false;
        if (timer) clearInterval(timer);
        timer = null;
      };
    }
  };
})();
