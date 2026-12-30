/* Foreign servers (nodes) page */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;
  var timer = null;

  function field(label, inputHtml, hint) {
    return '<label class="field"><span>' + S.esc(label) + '</span>' + inputHtml + (hint ? '<small class="hint">' + S.esc(hint) + '</small>' : '') + '</label>';
  }

  function nodeStatusBadge(n) {
    if (!n.enabled) return '<span class="badge idle">غیرفعال</span>';
    if (n.online) return '<span class="badge ok">آنلاین</span>';
    return '<span class="badge err">آفلاین</span>';
  }

  function miniMetric(label, pctVal, text) {
    return '<div class="mini-metric"><div class="lbl"><span>' + S.esc(label) + '</span><span>' + S.esc(text) + '</span></div>' +
      '<div class="meter ' + S.meterClass(pctVal) + '"><i style="width:' + pctVal.toFixed(1) + '%"></i></div></div>';
  }

  function nodeCard(n) {
    var m = n.metrics || {};
    var hasMetrics = n.online && (m.mem_total > 0 || m.disk_total > 0 || m.cpu_percent > 0 || m.hostname);
    var memPct = S.pct(m.mem_used, m.mem_total);
    var diskPct = S.pct(m.disk_used, m.disk_total);
    var cpuPct = Math.min(100, Number(m.cpu_percent || 0));
    var tags = [];
    if (n.region) tags.push('<span class="tag">' + S.esc(n.region) + '</span>');
    if (n.provider) tags.push('<span class="tag">' + S.esc(n.provider) + '</span>');

    var metricsHtml = '';
    if (hasMetrics) {
      metricsHtml = '<div class="mini-metrics">' +
        miniMetric('پردازنده', cpuPct, S.fa(Math.round(cpuPct)) + '٪') +
        miniMetric('حافظه', memPct, S.fmtBytes(m.mem_used) + ' / ' + S.fmtBytes(m.mem_total)) +
        miniMetric('دیسک', diskPct, S.fmtBytes(m.disk_used) + ' / ' + S.fmtBytes(m.disk_total)) +
        '</div>' +
        '<div class="small muted">' +
        (m.hostname ? 'میزبان: <span class="mono">' + S.esc(m.hostname) + '</span> • ' : '') +
        (m.os ? S.esc(m.os + '/' + (m.arch || '')) + ' • ' : '') +
        (m.num_cpu ? S.fa(m.num_cpu) + ' هسته • ' : '') +
        'بار: ' + S.fmtNum(m.load1, 2) + ' • آپ‌تایم: ' + S.esc(S.fmtUptime(m.uptime_sec)) +
        '</div>' +
        '<div class="traffic-strip">' +
        '<span>دریافت زنده: <b>' + S.num('↓ ' + S.fmtRate(m.rx_rate)) + '</b></span>' +
        '<span>ارسال زنده: <b>' + S.num('↑ ' + S.fmtRate(m.tx_rate)) + '</b></span>' +
        '<span>کل دریافت (RX): <b>' + S.num(S.fmtBytes(m.rx_bytes)) + '</b></span>' +
        '<span>کل ارسال (TX): <b>' + S.num(S.fmtBytes(m.tx_bytes)) + '</b></span>' +
        '<span class="faint">کارت شبکهٔ سرور خارج؛ شامل ترافیک تونل و اینترنت • از زمان روشن شدن سرور</span>' +
        '</div>';
    }

    return '<div class="card node-card" data-node="' + S.esc(n.id) + '">' +
      '<div class="node-head">' +
      '<div><div class="node-title"><strong>' + S.esc(n.name) + '</strong>' + nodeStatusBadge(n) + tags.join('') + '</div>' +
      '<div class="node-meta mt-8">' +
      '<span>آی‌پی عمومی: <b class="mono">' + S.esc(n.public_ip) + '</b></span>' +
      '<span>آدرس عامل: <b class="mono">' + S.esc(n.agent_url || '—') + '</b></span>' +
      '<span>تأخیر: <b>' + S.fmtMs(n.latency_ms) + '</b></span>' +
      '<span>آخرین ارتباط: <b>' + (n.online ? S.timeAgo(n.last_seen) : '—') + '</b></span>' +
      '</div></div>' +
      '<div class="node-actions">' +
      '<button type="button" class="btn btn-ghost btn-sm" data-action="check" data-id="' + S.esc(n.id) + '">' + S.icon('refresh') + ' بررسی اتصال</button>' +
      '<button type="button" class="btn btn-ghost btn-sm" data-action="bundle" data-id="' + S.esc(n.id) + '">' + S.icon('copy') + ' دستور نصب عامل</button>' +
      '<button type="button" class="btn btn-ghost btn-sm" data-action="edit" data-id="' + S.esc(n.id) + '">' + S.icon('edit') + ' ویرایش</button>' +
      '<button type="button" class="btn btn-danger btn-sm" data-action="delete" data-id="' + S.esc(n.id) + '">' + S.icon('trash') + ' حذف</button>' +
      '</div></div>' +
      (n.last_error ? '<div class="err-line">آخرین خطا: ' + S.esc(n.last_error) + '</div>' : '') +
      metricsHtml +
      '</div>';
  }

  function bundleModal(node, bundle, note) {
    var steps = (bundle.steps || []).map(function (s) { return '<li>' + S.esc(s) + '</li>'; }).join('');
    var cfgJson = JSON.stringify(bundle.config || {}, null, 2);
    var body =
      (note ? '<div class="form-note">' + S.esc(note) + '</div>' : '') +
      '<div class="form-note">این دستور را روی <b>سرور خارجی</b> (' + S.esc(node.name) + ' — <span class="mono">' + S.esc(node.public_ip) + '</span>) با کاربر root اجرا کنید. نصب‌کننده باینری‌های لازم (frpc / backhaul / xray) و سرویس systemd عامل را نصب و راه‌اندازی می‌کند.</div>' +
      '<div class="label mt-16">دستور نصب یک‌خطی روی سرور خارجی</div>' + S.codeBox(bundle.command || '', 'کپی دستور') +
      '<div class="label mt-16">یا اگر باینری speedvpntunell از قبل روی سرور خارجی نصب است</div>' + S.codeBox(bundle.local_command || '', 'کپی') +
      '<div class="label mt-16">مراحل</div><ol class="steps">' + steps + '</ol>' +
      '<details class="acc mt-16"><summary>مشخصات اتصال عامل (JSON)</summary><div class="acc-body">' +
      '<div class="kv"><dt>شناسه نود</dt><dd class="mono">' + S.esc(bundle.node_id || node.id) + '</dd>' +
      '<dt>آدرس عامل</dt><dd class="mono">' + S.esc(bundle.agent_url || node.agent_url) + '</dd>' +
      '<dt>شنونده عامل</dt><dd class="mono">' + S.esc(bundle.agent_listen || '') + '</dd>' +
      '<dt>آدرس پنل مرکزی (hub)</dt><dd class="mono">' + S.esc(bundle.hub_url || '') + '</dd></div>' +
      '<div class="mt-12">' + S.codeBox(cfgJson, 'کپی JSON') + '</div>' +
      '</div></details>' +
      '<div class="modal-foot"><button type="button" class="btn btn-primary" data-modal-close>متوجه شدم</button></div>';
    S.modal({ title: 'نصب عامل روی سرور خارجی — ' + node.name, body: body, wide: true });
  }

  function formHtml(n) {
    n = n || {};
    return '<form id="node-form" novalidate>' +
      '<div class="form-grid">' +
      '<label class="field"><span>نام سرور خارجی *</span><input type="text" name="name" required maxlength="48" value="' + S.esc(n.name || '') + '" placeholder="مثلاً آلمان-۱"></label>' +
      '<label class="field"><span>آی‌پی عمومی سرور خارجی *</span><input type="text" name="public_ip" required class="ltr" value="' + S.esc(n.public_ip || '') + '" placeholder="203.0.113.25"></label>' +
      '<label class="field"><span>منطقه (اختیاری)</span><input type="text" name="region" maxlength="64" value="' + S.esc(n.region || '') + '" placeholder="Germany / Frankfurt"></label>' +
      '<label class="field"><span>ارائه‌دهنده (اختیاری)</span><input type="text" name="provider" maxlength="64" value="' + S.esc(n.provider || '') + '" placeholder="Hetzner / Oracle ..."></label>' +
      '<label class="field full"><span>آدرس عامل (Agent URL)</span><input type="text" name="agent_url" class="ltr" value="' + S.esc(n.agent_url || '') + '" placeholder="خالی بگذارید تا خودکار https://IP:8443 ساخته شود"><small class="hint">پنل از طریق این آدرس HTTPS با عامل روی سرور خارجی ارتباط می‌گیرد. گواهی TLS توسط خود عامل به‌صورت self-signed ساخته می‌شود.</small></label>' +
      (n.id ? '<label class="field full"><span>توکن عامل (اختیاری)</span><input type="text" name="agent_token" class="ltr" autocomplete="off" placeholder="برای حفظ توکن فعلی خالی بگذارید"><small class="hint">در صورت تغییر، دستور نصب عامل را دوباره روی سرور خارجی اجرا کنید.</small></label>' : '') +
      '</div>' +
      '<label class="check"><input type="checkbox" name="enabled" ' + (n.enabled === false ? '' : 'checked') + '> این سرور فعال است و در پایش سلامت و راه‌اندازی تونل‌ها استفاده می‌شود</label>' +
      '<div class="form-error mt-12" id="node-form-error" hidden></div>' +
      '<div class="modal-foot">' +
      '<button type="button" class="btn btn-ghost" data-modal-close>انصراف</button>' +
      '<button type="submit" class="btn btn-primary" id="node-submit">' + (n.id ? 'ذخیره تغییرات' : 'ایجاد سرور و نمایش دستور نصب') + '</button>' +
      '</div></form>';
  }

  function openNodeForm(existing, onDone) {
    var isEdit = !!(existing && existing.id);
    S.modal({
      title: isEdit ? 'ویرایش سرور خارجی — ' + existing.name : 'افزودن سرور خارجی (سرور خروجی)',
      wide: true,
      body: formHtml(existing),
      onMount: function (body) {
        var form = body.querySelector('#node-form');
        var errBox = body.querySelector('#node-form-error');
        var submit = body.querySelector('#node-submit');
        form.addEventListener('submit', function (ev) {
          ev.preventDefault();
          errBox.hidden = true;
          var fd = new FormData(form);
          var payload = {
            name: String(fd.get('name') || '').trim(),
            public_ip: String(fd.get('public_ip') || '').trim(),
            region: String(fd.get('region') || '').trim(),
            provider: String(fd.get('provider') || '').trim(),
            agent_url: String(fd.get('agent_url') || '').trim(),
            enabled: !!form.querySelector('input[name="enabled"]').checked
          };
          var tok = fd.get('agent_token');
          if (tok && String(tok).trim()) payload.agent_token = String(tok).trim();
          if (!payload.name) { errBox.textContent = 'نام سرور را وارد کنید.'; errBox.hidden = false; return; }
          if (!/^\d{1,3}(\.\d{1,3}){3}$/.test(payload.public_ip)) { errBox.textContent = 'آی‌پی عمومی باید یک IPv4 معتبر باشد (مثلاً 203.0.113.25).'; errBox.hidden = false; return; }
          S.busy(submit, true, 'در حال ذخیره…');
          var p = isEdit
            ? S.api('/nodes/' + encodeURIComponent(existing.id), { method: 'PUT', body: payload })
            : S.api('/nodes', { method: 'POST', body: payload });
          p.then(function (res) {
            S.closeModal();
            if (onDone) onDone(res);
          }, function (e) {
            S.busy(submit, false);
            errBox.textContent = e.message || 'ذخیره ناموفق بود';
            errBox.hidden = false;
          });
        });
      }
    });
  }

  function draw(root, nodes) {
    var head = S.pageHead('سرورهای خارجی', 'این سرورها خروجی اینترنت برای کاربران هستند؛ آپلود کاربر به آن‌ها می‌رود و دانلود کاربر از آن‌ها برمی‌گردد. روی هر سرور خارجی عامل (Agent) نصب می‌شود تا پنل ایران بتواند تونل را روی آن راه‌اندازی کند.',
      '<button type="button" class="btn btn-primary" data-action="add">' + S.icon('plus') + ' افزودن سرور خارجی</button>');
    if (!nodes.length) {
      root.innerHTML = head + S.dryBanner() +
        '<div class="empty"><strong>هنوز سرور خارجی ثبت نشده است</strong>' +
        '<p>یک سرور لینوکس خارج از ایران (مثلاً آلمان یا هلند) با دسترسی root و آی‌پی عمومی آماده کنید. سپس اینجا اضافه‌اش کنید و دستور نصب عامل را روی آن اجرا کنید.</p>' +
        '<button type="button" class="btn btn-primary" data-action="add">' + S.icon('plus') + ' افزودن اولین سرور خارجی</button></div>';
      return;
    }
    root.innerHTML = head + S.dryBanner() +
      '<div class="stack">' + nodes.map(nodeCard).join('') + '</div>';
  }

  P.nodes = {
    render: function (root) {
      var alive = true;
      var nodes = [];

      function load(showLoading) {
        if (showLoading) root.innerHTML = S.loadingHtml();
        return S.fetchNodes().then(function (list) {
          if (!alive) return;
          nodes = list;
          draw(root, nodes);
        }, function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('سرورهای خارجی', '') + S.errorBanner(e.message || 'بارگذاری ناموفق بود', 'nodes-retry');
          var b = document.getElementById('nodes-retry');
          if (b) b.addEventListener('click', function () { load(true); });
        });
      }

      root.onclick = function (ev) {
        var t = ev.target;
        if (!t || !t.closest) return;
        var btn = t.closest('[data-action]');
        if (!btn) return;
        var action = btn.getAttribute('data-action');
        var id = btn.getAttribute('data-id');
        if (action === 'add') {
          openNodeForm(null, function (res) {
            S.toast('سرور خارجی ساخته شد؛ دستور نصب عامل را روی آن اجرا کنید.', 'ok');
            load(false);
            if (res && res.bundle && res.node) setTimeout(function () { bundleModal(res.node, res.bundle); }, 150);
          });
          return;
        }
        var node = null;
        for (var i = 0; i < nodes.length; i++) { if (nodes[i].id === id) { node = nodes[i]; break; } }
        if (!node) return;
        if (action === 'check') {
          S.busy(btn, true, 'در حال بررسی…');
          S.api('/nodes/' + encodeURIComponent(id) + '/check', { method: 'POST', body: {} }).then(function (res) {
            if (res.online) S.toast('سرور «' + node.name + '» آنلاین است.', 'ok');
            else S.toast('سرور «' + node.name + '» پاسخ نداد: ' + ((res.node && res.node.last_error) || 'آفلاین'), 'err');
            load(false);
          }, function (e) {
            S.busy(btn, false);
            S.toast(e.message || 'بررسی اتصال ناموفق بود', 'err');
          });
        } else if (action === 'bundle') {
          S.busy(btn, true, 'در حال دریافت…');
          S.api('/nodes/' + encodeURIComponent(id) + '/bundle').then(function (res) {
            S.busy(btn, false);
            bundleModal(node, res.bundle || {});
          }, function (e) {
            S.busy(btn, false);
            S.toast(e.message || 'دریافت دستور نصب ناموفق بود', 'err');
          });
        } else if (action === 'edit') {
          openNodeForm(node, function (res) {
            S.toast((res && res.note) || 'سرور خارجی به‌روزرسانی شد.', 'ok');
            load(false);
            if (res && res.bundle && res.node) setTimeout(function () { bundleModal(res.node, res.bundle, res.note); }, 150);
          });
        } else if (action === 'delete') {
          S.confirmDlg({
            title: 'حذف سرور خارجی',
            message: 'سرور «' + node.name + '» (' + node.public_ip + ') حذف شود؟ این کار فقط اطلاعات سرور را از پنل پاک می‌کند و تأثیری روی خود سرور ندارد. اگر تونلی به این سرور وصل باشد، ابتدا باید آن تونل حذف شود.',
            ok: 'حذف سرور',
            danger: true
          }).then(function (yes) {
            if (!yes) return;
            S.api('/nodes/' + encodeURIComponent(id), { method: 'DELETE' }).then(function () {
              S.toast('سرور خارجی حذف شد.', 'ok');
              load(false);
            }, function (e) {
              S.toast(e.message || 'حذف ناموفق بود', 'err');
            });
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
      }, 12000);

      this.destroy = function () {
        alive = false;
        if (timer) clearInterval(timer);
        timer = null;
        root.onclick = null;
      };
    }
  };
})();
