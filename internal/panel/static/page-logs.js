/* Audit log and tunnel log files page */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;

  var ACTION_LABELS = {
    'login.success': 'ورود موفق',
    'login.failed': 'ورود ناموفق',
    'logout': 'خروج از حساب',
    'setup.completed': 'تکمیل راه‌اندازی اولیه',
    'account.password': 'تغییر رمز عبور',
    'account.password.reset': 'بازنشانی رمز عبور',
    'account.totp.enable': 'فعال‌سازی تأیید دو مرحله‌ای',
    'account.totp.disable': 'غیرفعال‌سازی تأیید دو مرحله‌ای',
    'node.create': 'افزودن سرور خارجی',
    'node.update': 'ویرایش سرور خارجی',
    'node.delete': 'حذف سرور خارجی',
    'node.online': 'آنلاین شدن سرور خارجی',
    'node.offline': 'آفلاین شدن سرور خارجی',
    'tunnel.create': 'ساخت تونل',
    'tunnel.update': 'ویرایش تونل',
    'tunnel.delete': 'حذف تونل',
    'tunnel.apply': 'راه‌اندازی / اعمال تونل',
    'tunnel.stop': 'توقف تونل',
    'tunnel.restart': 'ری‌استارت تونل',
    'tunnel.status': 'تغییر وضعیت تونل',
    'tunnel.autostart': 'راه‌اندازی خودکار تونل',
    'tunnel.autostart.failed': 'خطا در راه‌اندازی خودکار تونل',
    'tunnel.autorestart': 'بازیابی خودکار تونل',
    'tunnel.autorestart.failed': 'خطا در بازیابی خودکار تونل',
    'backup.export': 'خروجی بکاپ',
    'backup.import': 'بازگردانی بکاپ',
    'settings.update': 'به‌روزرسانی تنظیمات',
    'panel.update': 'بروزرسانی پنل',
    'notify.test': 'ارسال پیام آزمایشی'
  };

  function auditHtml(logs) {
    if (!logs.length) return '<div class="empty"><strong>گزارشی ثبت نشده است</strong><p>فعالیت‌های مدیریتی و رویدادهای خودکار پنل اینجا نمایش داده می‌شوند.</p></div>';
    var rows = logs.map(function (l) {
      var label = ACTION_LABELS[l.action] || l.action;
      return '<tr>' +
        '<td class="small muted nowrap">' + S.fmtDate(l.time) + '</td>' +
        '<td class="small nowrap">' + S.esc(l.user || '—') + '</td>' +
        '<td><div>' + S.esc(label) + '</div><div class="mono small faint">' + S.esc(l.action) + '</div></td>' +
        '<td class="small">' + S.esc(l.detail || '') + (l.target ? '<div class="mono small faint">' + S.esc(l.target) + '</div>' : '') + '</td>' +
        '<td class="small muted mono">' + S.esc(l.ip || '—') + '</td>' +
        '</tr>';
    }).join('');
    return '<div class="table-wrap"><table><thead><tr><th>زمان</th><th>کاربر</th><th>رویداد</th><th>توضیح / هدف</th><th>IP</th></tr></thead><tbody>' + rows + '</tbody></table></div>';
  }

  P.logs = {
    render: function (root) {
      var alive = true;
      var tab = 'audit';
      var logs = [];
      var files = [];
      var activeName = '';
      var fileContent = null;

      function tabsHtml() {
        return '<div class="row" style="margin-bottom:14px">' +
          '<button type="button" class="btn btn-sm ' + (tab === 'audit' ? 'btn-primary' : 'btn-ghost') + '" data-tab="audit">گزارش رویدادها (Audit)</button>' +
          '<button type="button" class="btn btn-sm ' + (tab === 'files' ? 'btn-primary' : 'btn-ghost') + '" data-tab="files">فایل‌های لاگ موتورها</button>' +
          '</div>';
      }

      function draw() {
        var body = '';
        if (tab === 'audit') {
          body = auditHtml(logs);
        } else {
          var view = '';
          if (activeName && fileContent) {
            view = '<div class="small muted" style="margin-bottom:8px">فایل: <span class="mono">' + S.esc(fileContent.name) + '</span> • حجم: ' + S.fmtBytes(fileContent.size) +
              (fileContent.truncated ? ' • <span class="badge warn">فقط بخش انتهایی نمایش داده می‌شود</span>' : '') + '</div>' +
              '<pre class="log-pre">' + S.esc(fileContent.content || '(خالی)') + '</pre>';
          } else if (activeName) {
            view = S.loadingHtml('در حال خواندن فایل…');
          } else {
            view = '<div class="empty">برای مشاهده، روی یکی از فایل‌های سمت چپ کلیک کنید.</div>';
          }
          body = '<div class="grid grid-2">' +
            '<div class="card"><div class="card-title"><h3>فایل‌های لاگ</h3><span class="hint">پوشه logs</span></div>' +
            (files.length ? '<div class="file-list">' + files.map(function (f) {
              return '<button type="button" class="file-item' + (f.name === activeName ? ' active' : '') + '" data-file="' + S.esc(f.name) + '">' +
                '<span class="mono">' + S.esc(f.name) + '</span>' +
                '<span class="meta">' + S.fmtBytes(f.size) + ' • ' + S.timeAgo(f.mod_time) + '</span></button>';
            }).join('') + '</div>'
              : '<div class="empty"><strong>فایل لاگی وجود ندارد</strong><p>با راه‌اندازی تونل‌ها، لاگ موتورها (frps، frpc، backhaul، xray) اینجا ساخته می‌شود.</p></div>') +
            '</div>' +
            '<div class="card"><div class="card-title"><h3>محتوای فایل</h3><span class="hint">' + (fileContent && fileContent.truncated ? 'آخرین ۶۴ کیلوبایت' : 'انتهای فایل') + '</span></div>' +
            '<div id="log-file-view">' + view + '</div></div></div>';
        }
        root.innerHTML = S.pageHead('گزارش‌ها و لاگ‌ها', 'رویدادهای مدیریتی، تغییرات خودکار وضعیت و لاگ فرآیندهای تونل روی سرور ایران.',
          '<button type="button" class="btn btn-ghost btn-sm" id="logs-refresh">' + S.icon('refresh') + ' تازه‌سازی</button>') +
          tabsHtml() + body;
      }

      function loadActiveFile() {
        if (!activeName) { fileContent = null; draw(); return Promise.resolve(); }
        var name = activeName;
        return S.api('/logs/file?name=' + encodeURIComponent(name)).then(function (res) {
          if (!alive || activeName !== name) return;
          fileContent = res;
          draw();
        }, function (e) {
          if (!alive) return;
          fileContent = { name: name, content: 'خطا در خواندن فایل: ' + (e.message || ''), size: 0, truncated: false };
          draw();
        });
      }

      function load(showLoading) {
        if (showLoading) root.innerHTML = S.pageHead('گزارش‌ها و لاگ‌ها', '') + S.loadingHtml();
        if (tab === 'audit') {
          return S.api('/logs?limit=200').then(function (d) {
            if (!alive) return;
            logs = d.logs || [];
            draw();
          }, function (e) {
            if (!alive) return;
            root.innerHTML = S.pageHead('گزارش‌ها و لاگ‌ها', '') + tabsHtml() + S.errorBanner(e.message || 'بارگذاری گزارش‌ها ناموفق بود', 'logs-retry');
            var b = document.getElementById('logs-retry');
            if (b) b.addEventListener('click', function () { load(true); });
          });
        }
        return S.api('/logs/files').then(function (d) {
          if (!alive) return;
          files = d.files || [];
          if (activeName && !files.some(function (f) { return f.name === activeName; })) { activeName = ''; fileContent = null; }
          if (!activeName && files.length) {
            activeName = files[0].name;
            fileContent = null;
            draw();
            loadActiveFile();
            return;
          }
          draw();
          if (activeName) loadActiveFile();
        }, function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('گزارش‌ها و لاگ‌ها', '') + tabsHtml() + S.errorBanner(e.message || 'بارگذاری فایل‌های لاگ ناموفق بود', 'logs-retry');
          var b = document.getElementById('logs-retry');
          if (b) b.addEventListener('click', function () { load(true); });
        });
      }

      root.onclick = function (ev) {
        var t = ev.target;
        if (!t || !t.closest) return;
        var tabBtn = t.closest('[data-tab]');
        if (tabBtn) {
          tab = tabBtn.getAttribute('data-tab');
          if (tab === 'files') fileContent = activeName ? null : null;
          load(false);
          return;
        }
        var fileBtn = t.closest('[data-file]');
        if (fileBtn) {
          var name = fileBtn.getAttribute('data-file');
          activeName = name;
          fileContent = null;
          draw();
          loadActiveFile();
          return;
        }
        if (t.closest('#logs-refresh')) {
          var b = t.closest('#logs-refresh');
          S.busy(b, true, 'در حال به‌روزرسانی…');
          Promise.resolve(load(false)).then(function () { /* re-rendered */ });
        }
      };

      load(true);
      S.currentRefresh = function () { return load(false); };
      this.destroy = function () { alive = false; root.onclick = null; };
    }
  };
})();
