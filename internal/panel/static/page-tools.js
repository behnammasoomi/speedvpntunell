/* Path test, backup/restore and diagnostics pages */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;

  /* ================================================================
   *  Path test
   * ================================================================ */

  function pathResultCard(title, sub, res) {
    if (!res) {
      return '<div class="card result-card"><div class="card-title"><h3>' + S.esc(title) + '</h3></div>' +
        '<div class="empty">نتیجه‌ای برای این مسیر ثبت نشد.</div></div>';
    }
    var samples = (res.samples || []).map(function (v) { return '<span class="sample">' + S.fmtMs(v) + '</span>'; }).join('');
    return '<div class="card result-card">' +
      '<div class="row between"><div><b>' + S.esc(title) + '</b><div class="small muted">' + S.esc(sub || '') + '</div></div>' +
      (res.reachable ? '<span class="badge ok">دسترس‌پذیر</span>' : '<span class="badge err">دسترس‌ناپذیر</span>') + '</div>' +
      '<div class="result-stats">' +
      '<div class="result-stat"><div class="n">' + S.fmtMs(res.avg_ms) + '</div><div class="l">میانگین</div></div>' +
      '<div class="result-stat"><div class="n">' + S.fmtMs(res.min_ms) + '</div><div class="l">کمینه</div></div>' +
      '<div class="result-stat"><div class="n">' + S.fmtMs(res.max_ms) + '</div><div class="l">بیشینه</div></div>' +
      '<div class="result-stat"><div class="n">' + S.fmtMs(res.jitter_ms) + '</div><div class="l">لرزش (Jitter)</div></div>' +
      '</div>' +
      '<div class="row small muted"><span>اتلاف: <b>' + S.fa(Number(res.loss_pct || 0), 0) + '٪</b></span>' +
      '<span>زمان تست: <b>' + S.fmtDate(res.tested_at) + '</b></span></div>' +
      (samples ? '<div class="samples">' + samples + '</div>' : '') +
      (res.message ? '<div class="small muted">' + S.esc(res.message) + '</div>' : '') +
      '</div>';
  }

  function pathResultHtml(resp) {
    var nodeName = resp.node_name || 'سرور خارج';
    var hubCard = pathResultCard('از سرور ایران (ورودی)', 'اتصال TCP از هاب ایران به ' + resp.target + ':' + resp.port, resp.hub);
    var nodeCard;
    if (resp.node_error) {
      nodeCard = '<div class="card result-card"><div class="card-title"><h3>از ' + S.esc(nodeName) + ' (خروجی)</h3></div>' +
        '<div class="err-line">' + S.esc(resp.node_error) + '</div></div>';
    } else {
      nodeCard = pathResultCard('از ' + nodeName + ' (خروجی)', 'اتصال TCP از سرور خارج به ' + resp.target + ':' + resp.port, resp.node);
    }
    return '<div class="result-grid">' + hubCard + nodeCard + '</div>' +
      '<div class="form-note mt-12">تست از سرور ایران نشان می‌دهد مقصد مستقیماً از ایران چقدر در دسترس است؛ تست از سرور خارج نشان می‌دهد سرویس خروجی چقدر به مقصد نزدیک است. در حالت ایده‌آل، سرور خارج به مقصد دسترسی سریع دارد و کاربران از طریق تونل به آن می‌رسند.</div>';
  }

  P['path-test'] = {
    render: function (root) {
      var alive = true;

      function draw(nodes) {
        var opts = nodes.map(function (n) {
          return '<option value="' + S.esc(n.id) + '">' + S.esc(n.name + ' — ' + n.public_ip + (n.online ? ' (آنلاین)' : ' (آفلاین)')) + '</option>';
        }).join('');
        root.innerHTML = S.pageHead('تست مسیر', 'دسترس‌پذیری و تأخیر اتصال به یک مقصد را از سرور ایران و سرور خارج مقایسه کنید.') +
          '<div class="card">' +
          '<form id="pt-form" novalidate>' +
          '<div class="form-grid">' +
          '<label class="field"><span>سرور خارجی برای تست</span><select name="node_id">' +
          (opts || '<option value="">— سرور خارجی ثبت نشده —</option>') + '</select><small class="hint">تست از سمت سرور خارج از طریق عامل (Agent) انجام می‌شود.</small></label>' +
          '<label class="field"><span>آدرس مقصد *</span><input type="text" name="target" class="ltr" value="1.1.1.1" required placeholder="مثلاً 1.1.1.1 یا example.com"></label>' +
          '<label class="field"><span>پورت مقصد *</span><input type="number" name="port" min="1" max="65535" value="443" required></label>' +
          '<label class="field"><span>تعداد نمونه</span><select name="count"><option value="2">۲</option><option value="4" selected>۴</option><option value="6">۶</option><option value="8">۸</option><option value="10">۱۰</option></select></label>' +
          '</div>' +
          '<div class="form-note">این تست اتصال TCP برقرار می‌کند (مثل باز کردن یک اتصال به پورت مقصد) و زمان برقراری اتصال را اندازه می‌گیرد. برای سنجش یک تونل، می‌توانید آدرس و پورت عمومی سرور ایران را با پورت تونل به‌عنوان مقصد وارد کنید.</div>' +
          '<div class="form-error" id="pt-error" hidden></div>' +
          '<div class="row mt-12"><button type="submit" class="btn btn-primary" id="pt-submit">' + S.icon('play') + ' شروع تست مسیر</button></div>' +
          '</form></div>' +
          '<div id="pt-result" class="mt-20"></div>';
      }

      function loadNodes() {
        return S.fetchNodes().then(function (nodes) { if (alive) draw(nodes); }, function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('تست مسیر', '') + S.errorBanner(e.message || 'بارگذاری سرورها ناموفق بود', 'pt-retry');
          var b = document.getElementById('pt-retry');
          if (b) b.addEventListener('click', function () { loadNodes(); });
        });
      }

      root.onsubmit = function (ev) {
        var form = ev.target;
        if (!form || form.id !== 'pt-form') return;
        ev.preventDefault();
        var err = document.getElementById('pt-error');
        var btn = document.getElementById('pt-submit');
        var out = document.getElementById('pt-result');
        err.hidden = true;
        var fd = new FormData(form);
        var payload = {
          node_id: String(fd.get('node_id') || ''),
          target: String(fd.get('target') || '').trim(),
          port: parseInt(String(fd.get('port') || '0'), 10) || 0,
          count: parseInt(String(fd.get('count') || '4'), 10) || 4
        };
        if (!payload.node_id) { err.textContent = 'ابتدا یک سرور خارجی ثبت کنید.'; err.hidden = false; return; }
        if (!payload.target) { err.textContent = 'آدرس مقصد را وارد کنید.'; err.hidden = false; return; }
        if (!(payload.port >= 1 && payload.port <= 65535)) { err.textContent = 'پورت مقصد باید بین ۱ تا ۶۵۵۳۵ باشد.'; err.hidden = false; return; }
        S.busy(btn, true, 'در حال تست… (ممکن است تا ۲۵ ثانیه طول بکشد)');
        out.innerHTML = S.loadingHtml('در حال اندازه‌گیری مسیر…');
        S.api('/path-test', { method: 'POST', body: payload }).then(function (res) {
          if (!alive) return;
          S.busy(btn, false);
          out.innerHTML = pathResultHtml(res);
        }, function (e) {
          if (!alive) return;
          S.busy(btn, false);
          out.innerHTML = '';
          err.textContent = e.message || 'تست مسیر ناموفق بود';
          err.hidden = false;
        });
      };

      root.innerHTML = S.loadingHtml();
      loadNodes();
      this.destroy = function () { alive = false; root.onsubmit = null; };
    }
  };

  /* ================================================================
   *  Backup / restore
   * ================================================================ */

  P.backup = {
    render: function (root) {
      var alive = true;
      root.innerHTML = S.pageHead('بکاپ و بازیابی', 'از کل تنظیمات پنل (مدیر، نودها، تونل‌ها، کلیدها و رمزها) نسخهٔ پشتیبان رمزنگاری‌شده بگیرید یا نسخهٔ قبلی را بازگردانید.') +
        '<div class="grid grid-2">' +
        '<div class="card">' +
        '<div class="card-title"><h3>خروجی بکاپ رمزنگاری‌شده</h3><span class="badge info">AES-256-GCM</span></div>' +
        '<p class="card-sub">فایل خروجی با کلید مشتق‌شده از رمز عبور (PBKDF2-HMAC-SHA256) رمزنگاری می‌شود. بدون رمز عبور، حتی سازندهٔ بکاپ هم نمی‌تواند محتوای آن را بخواند. رمز عبور را جداگانه و امن نگه دارید.</p>' +
        '<form id="bk-export-form" novalidate>' +
        '<label class="field"><span>رمز عبور بکاپ (حداقل ۱۰ کاراکتر)</span><input type="password" name="password" autocomplete="new-password" minlength="10" required></label>' +
        '<label class="field"><span>تکرار رمز عبور</span><input type="password" name="password2" autocomplete="new-password" minlength="10" required></label>' +
        '<div class="form-error" id="bk-export-err" hidden></div>' +
        '<button type="submit" class="btn btn-primary" id="bk-export-btn">' + S.icon('download') + ' ساخت و دانلود فایل بکاپ</button>' +
        '</form>' +
        '<div class="form-note mt-12">بکاپ شامل اطلاعات حساس (هش رمز مدیر، توکن عامل‌ها، کلیدهای تونل) است؛ فایل را در جای امن نگه دارید. پسوند فایل <span class="mono">.svpnbk</span> است.</div>' +
        '</div>' +
        '<div class="card">' +
        '<div class="card-title"><h3>بازگردانی بکاپ</h3><span class="badge warn">جایگزینی کامل</span></div>' +
        '<p class="card-sub">با بازگردانی، تمام تنظیمات فعلی پنل (نودها، تونل‌ها، رمز مدیر، توکن‌ها و اعلان‌ها) با محتوای بکاپ جایگزین می‌شود. پیش از جایگزینی، یک بکاپ ایمنی از وضعیت فعلی به‌صورت خودکار ذخیره می‌شود.</p>' +
        '<form id="bk-import-form" novalidate>' +
        '<label class="field"><span>فایل بکاپ (*.svpnbk)</span><input type="file" name="file" accept=".svpnbk,application/octet-stream" required></label>' +
        '<label class="field"><span>رمز عبور فایل بکاپ</span><input type="password" name="password" autocomplete="off" required></label>' +
        '<div class="form-error" id="bk-import-err" hidden></div>' +
        '<div id="bk-import-ok"></div>' +
        '<button type="submit" class="btn btn-danger" id="bk-import-btn">' + S.icon('upload') + ' بازگردانی بکاپ</button>' +
        '</form>' +
        '<details class="acc mt-16"><summary>بکاپ از خط فرمان (CLI)</summary><div class="acc-body">' +
        '<div class="label">خروجی بکاپ</div>' + S.codeBox('sudo speedvpntunell backup export --out /root/panel-backup.svpnbk', 'کپی') +
        '<div class="label mt-12">بازگردانی بکاپ</div>' + S.codeBox('sudo speedvpntunell backup import --in /root/panel-backup.svpnbk', 'کپی') +
        '<div class="small muted mt-8">در حالت CLI رمز عبور به‌صورت تعاملی پرسیده می‌شود (یا از متغیر محیطی <span class="mono">SPEEDVPNTUNELL_BACKUP_PASSWORD</span> استفاده کنید). پس از بازگردانی، سرویس پنل را ری‌استارت کنید.</div>' +
        '</div></details>' +
        '</div>' +
        '</div>';

      root.onsubmit = function (ev) {
        var form = ev.target;
        if (!form) return;
        if (form.id === 'bk-export-form') {
          ev.preventDefault();
          var err = document.getElementById('bk-export-err');
          var btn = document.getElementById('bk-export-btn');
          err.hidden = true;
          var fd = new FormData(form);
          var p1 = String(fd.get('password') || ''), p2 = String(fd.get('password2') || '');
          if (p1.length < 10) { err.textContent = 'رمز عبور بکاپ باید حداقل ۱۰ کاراکتر باشد.'; err.hidden = false; return; }
          if (p1 !== p2) { err.textContent = 'تکرار رمز عبور یکسان نیست.'; err.hidden = false; return; }
          S.busy(btn, true, 'در حال ساخت بکاپ…');
          S.exportBackup(p1).then(function (res) {
            if (!alive) return;
            S.busy(btn, false);
            S.saveBlob(res.blob, res.filename);
            S.toast('فایل بکاپ ساخته و دانلود شد: ' + res.filename, 'ok', 6000);
            form.reset();
          }, function (e) {
            if (!alive) return;
            S.busy(btn, false);
            err.textContent = e.message || 'ساخت بکاپ ناموفق بود';
            err.hidden = false;
          });
        } else if (form.id === 'bk-import-form') {
          ev.preventDefault();
          var ierr = document.getElementById('bk-import-err');
          var iok = document.getElementById('bk-import-ok');
          var ibtn = document.getElementById('bk-import-btn');
          ierr.hidden = true;
          iok.innerHTML = '';
          var fileInput = form.querySelector('input[type="file"]');
          var pass = String(new FormData(form).get('password') || '');
          if (!fileInput.files || !fileInput.files.length) { ierr.textContent = 'فایل بکاپ را انتخاب کنید.'; ierr.hidden = false; return; }
          if (!pass) { ierr.textContent = 'رمز عبور بکاپ را وارد کنید.'; ierr.hidden = false; return; }
          S.confirmDlg({
            title: 'تأیید بازگردانی بکاپ',
            message: 'تمام تنظیمات فعلی پنل با محتوای این بکاپ جایگزین می‌شود. ادامه می‌دهید؟',
            ok: 'بله، بازگردانی کن',
            danger: true
          }).then(function (yes) {
            if (!yes) return;
            S.busy(ibtn, true, 'در حال بازگردانی…');
            S.readFileBase64(fileInput.files[0]).then(function (b64) {
              return S.api('/backup/import', { method: 'POST', body: { password: pass, data: b64 } });
            }).then(function (res) {
              if (!alive) return;
              S.busy(ibtn, false);
              S.toast('بکاپ با موفقیت بازگردانی شد.', 'ok');
              iok.innerHTML = '<div class="form-ok">' + S.esc(res.note || 'بازگردانی انجام شد.') + '</div>' +
                '<div class="form-note">نودها: ' + S.fa(res.nodes || 0) + ' • تونل‌ها: ' + S.fa(res.tunnels || 0) +
                (res.pre_restore_backup ? '<br>بکاپ ایمنی وضعیت قبلی: <span class="mono">' + S.esc(res.pre_restore_backup) + '</span>' : '') + '</div>';
            }, function (e) {
              if (!alive) return;
              S.busy(ibtn, false);
              ierr.textContent = e.message || 'بازگردانی ناموفق بود';
              ierr.hidden = false;
            });
          });
        }
      };
      this.destroy = function () { alive = false; root.onsubmit = null; };
    }
  };

  /* ================================================================
   *  Diagnostics
   * ================================================================ */

  function diagHtml(res) {
    var checks = res.checks || [];
    var bad = 0, warn = 0;
    checks.forEach(function (c) { if (c.level === 'error') bad++; else if (c.level === 'warn') warn++; });
    var items = checks.map(function (c) {
      var lvl = c.level === 'error' ? 'error' : (c.level === 'warn' ? 'warn' : '');
      return '<div class="diag-item"><span class="diag-dot ' + lvl + '"></span><div class="grow"><div class="diag-name">' + S.esc(c.name) + '</div>' +
        '<div class="diag-detail">' + S.esc(c.detail || '') + '</div></div></div>';
    }).join('');
    return '<div class="row" style="margin-bottom:12px">' +
      '<span class="badge ok">سالم: ' + S.fa(checks.length - bad - warn) + '</span>' +
      '<span class="badge warn">هشدار: ' + S.fa(warn) + '</span>' +
      '<span class="badge err">خطا: ' + S.fa(bad) + '</span>' +
      '<span class="small muted">زمان بررسی: ' + S.fmtDate(res.time) + '</span></div>' +
      '<div class="card">' + (items || '<div class="empty">موردی برای نمایش نیست.</div>') + '</div>';
  }

  P.diagnostics = {
    render: function (root) {
      var alive = true;
      function load() {
        return S.api('/diagnostics').then(function (res) {
          if (!alive) return;
          root.innerHTML = S.pageHead('عیب‌یابی سیستم', 'پیش‌نیازهای اجرای تونل‌ها روی سرور ایران بررسی می‌شوند: ابزارها، فورواردینگ، پشتیبانی GRE، باینری‌ها و دسترسی نوشتن.',
            '<button type="button" class="btn btn-primary" id="diag-run">' + S.icon('refresh') + ' اجرای بررسی مجدد</button>') +
            S.dryBanner() + diagHtml(res);
        }, function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('عیب‌یابی سیستم', '') + S.errorBanner(e.message || 'بررسی سیستم ناموفق بود', 'diag-retry');
          var b = document.getElementById('diag-retry');
          if (b) b.addEventListener('click', function () { root.innerHTML = S.loadingHtml('در حال بررسی…'); load(); });
        });
      }
      root.onclick = function (ev) {
        var t = ev.target;
        if (t && t.closest && t.closest('#diag-run')) {
          var b = t.closest('#diag-run');
          S.busy(b, true, 'در حال بررسی…');
          load().then(function () { /* re-rendered */ });
        }
      };
      root.innerHTML = S.loadingHtml('در حال بررسی سیستم…');
      load();
      S.currentRefresh = load;
      this.destroy = function () { alive = false; root.onclick = null; };
    }
  };
})();
