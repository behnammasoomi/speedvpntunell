/* Settings and account pages */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;

  /* ================================================================
   *  Settings
   * ================================================================ */

  function settingsHtml(d) {
    var st = d.settings || {};
    var info = d.info || {};
    var kv = [
      ['نسخه پنل', info.version || S.state.version],
      ['مخزن گیت‌هاب', info.repo || '—'],
      ['پوشه داده', info.data_dir || '—'],
      ['پلتفرم', info.platform || '—'],
      ['مسیر پنل (Base)', info.base || '—'],
      ['پورت پنل', st.panel_port ? S.fa(st.panel_port) : '—'],
      ['آدرس شنود پنل', st.listen_addr || '—'],
      ['پورت پیش‌فرض عامل نود', st.agent_port ? S.fa(st.agent_port) : '—'],
      ['نقش این سرور', st.role || '—'],
      ['تاریخ راه‌اندازی اولیه', S.fmtDate(st.initialized_at)],
      ['آخرین به‌روزرسانی تنظیمات', S.fmtDate(st.updated_at)]
    ].map(function (row) {
      return '<dt>' + S.esc(row[0]) + '</dt><dd class="mono">' + S.esc(String(row[1] === undefined || row[1] === null ? '—' : row[1])) + '</dd>';
    }).join('');

    return S.pageHead('تنظیمات', 'آی‌پی عمومی سرور ایران، مسیر باینری‌های موتورها و کانال‌های اعلان را اینجا تنظیم کنید.') +
      S.dryBanner() +
      '<form id="settings-form" novalidate>' +
      '<div class="form-error" id="st-err" hidden></div>' +
      '<div class="grid grid-2">' +

      '<div class="card">' +
      '<div class="card-title"><h3>سرور ایران و باینری‌ها</h3><span class="hint">روی سرور ایران اعمال می‌شود</span></div>' +
      '<label class="field"><span>آی‌پی عمومی سرور ایران (Hub) *</span>' +
      '<input type="text" name="public_ip" class="ltr" value="' + S.esc(st.public_ip || '') + '" placeholder="مثلاً 203.0.113.10">' +
      '<small class="hint">کاربران و لینک‌های VLESS به این آی‌پی اشاره می‌کنند و تونل GRE با این آی‌پی ساخته می‌شود. بدون آن راه‌اندازی تونل ممکن نیست.</small></label>' +
      '<label class="field"><span>مسیر باینری frps (سرور FRP روی ایران)</span><input type="text" name="frps_binary" class="ltr" value="' + S.esc(st.frps_binary || '') + '" placeholder="خالی = frps از PATH"></label>' +
      '<label class="field"><span>مسیر باینری frpc (کلاینت FRP روی سرور خارج)</span><input type="text" name="frpc_binary" class="ltr" value="' + S.esc(st.frpc_binary || '') + '" placeholder="خالی = frpc از PATH"></label>' +
      '<label class="field"><span>مسیر باینری Backhaul</span><input type="text" name="backhaul_binary" class="ltr" value="' + S.esc(st.backhaul_binary || '') + '" placeholder="خالی = backhaul از PATH"></label>' +
      '<label class="field"><span>مسیر باینری Xray (روی سرور خارج)</span><input type="text" name="xray_binary" class="ltr" value="' + S.esc(st.xray_binary || '') + '" placeholder="خالی = xray از PATH"></label>' +
      '<div class="form-note">مسیرهای باینری از راه‌اندازی بعدی تونل‌ها اعمال می‌شوند. نصب‌کننده پیش‌فرض، باینری‌ها را در <span class="mono">/usr/local/bin</span> قرار می‌دهد.</div>' +
      '<button type="submit" class="btn btn-primary">' + S.icon('check') + ' ذخیره تنظیمات سرور</button>' +
      '</div>' +

      '<div class="card">' +
      '<div class="card-title"><h3>اعلان‌ها (تلگرام و وب‌هوک)</h3><span class="hint">اختیاری</span></div>' +
      '<label class="field"><span>توکن ربات تلگرام</span><input type="text" name="telegram_token" class="ltr" autocomplete="off" value="' + S.esc(st.telegram_token || '') + '" placeholder="مثلاً 123456:ABC-DEF..."></label>' +
      '<label class="field"><span>شناسه چت تلگرام (Chat ID)</span><input type="text" name="telegram_chat" class="ltr" value="' + S.esc(st.telegram_chat || '') + '" placeholder="مثلاً 123456789 یا -1001234567890"></label>' +
      '<label class="field"><span>آدرس وب‌هوک (JSON POST)</span><input type="text" name="webhook_url" class="ltr" value="' + S.esc(st.webhook_url || '') + '" placeholder="https://example.com/webhook"><small class="hint">رویدادها به‌صورت JSON با فیلد <span class="mono">text</span> ارسال می‌شوند.</small></label>' +
      '<div class="form-note">رویدادهای آنلاین/آفلاین شدن سرور خارجی، فعال/غیرفعال شدن تونل و بازیابی خودکار تونل‌ها ارسال می‌شوند. برای فعال‌سازی تلگرام باید هم توکن و هم شناسه چت پر شود؛ در غیر این صورت هر دو را خالی بگذارید.</div>' +
      '<div class="row"><button type="submit" class="btn btn-primary">' + S.icon('check') + ' ذخیره تنظیمات اعلان</button>' +
      '<button type="button" class="btn btn-ghost" id="notify-test">ارسال پیام آزمایشی</button></div>' +
      '<small class="hint mt-8">پیام آزمایشی با تنظیمات ذخیره‌شده ارسال می‌شود؛ ابتدا ذخیره کنید.</small>' +
      '</div>' +
      '</div>' +
      '</form>' +

      '<div class="card mt-20">' +
      '<div class="card-title"><h3>اطلاعات پنل</h3><span class="hint">فقط خواندنی</span></div>' +
      '<dl class="kv">' + kv + '</dl>' +
      '<div class="form-note mt-12">تغییر پورت پنل، مسیر پنل (Panel Path)، آدرس شنود و پورت عامل فقط از طریق پرچم‌های خط فرمان (<span class="mono">speedvpntunell serve --listen ...</span>) یا راه‌اندازی اولیه (<span class="mono">speedvpntunell init</span>) و با ری‌استارت سرویس امکان‌پذیر است.</div>' +
      '<div class="label mt-12">آدرس نصب‌کننده یک‌خطی</div>' + S.codeBox(info.install_url || '', 'کپی') +
      '</div>';
  }

  P.settings = {
    render: function (root) {
      var alive = true;
      root.innerHTML = S.loadingHtml();

      function load() {
        return S.api('/settings').then(function (d) {
          if (!alive) return;
          root.innerHTML = settingsHtml(d);
        }, function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('تنظیمات', '') + S.errorBanner(e.message || 'بارگذاری تنظیمات ناموفق بود', 'st-retry');
          var b = document.getElementById('st-retry');
          if (b) b.addEventListener('click', function () { root.innerHTML = S.loadingHtml(); load(); });
        });
      }

      root.onsubmit = function (ev) {
        var form = ev.target;
        if (!form || form.id !== 'settings-form') return;
        ev.preventDefault();
        var err = document.getElementById('st-err');
        var fd = new FormData(form);
        var payload = {
          public_ip: String(fd.get('public_ip') || '').trim(),
          frps_binary: String(fd.get('frps_binary') || '').trim(),
          frpc_binary: String(fd.get('frpc_binary') || '').trim(),
          backhaul_binary: String(fd.get('backhaul_binary') || '').trim(),
          xray_binary: String(fd.get('xray_binary') || '').trim(),
          telegram_token: String(fd.get('telegram_token') || '').trim(),
          telegram_chat: String(fd.get('telegram_chat') || '').trim(),
          webhook_url: String(fd.get('webhook_url') || '').trim()
        };
        err.hidden = true;
        if (payload.public_ip && !/^\d{1,3}(\.\d{1,3}){3}$/.test(payload.public_ip)) {
          err.textContent = 'آی‌پی عمومی سرور ایران باید IPv4 معتبر باشد (مثلاً 203.0.113.10).';
          err.hidden = false;
          try { err.scrollIntoView({ block: 'center' }); } catch (e) { /* ignore */ }
          return;
        }
        var submitBtns = form.querySelectorAll('button[type="submit"]');
        submitBtns.forEach(function (b) { S.busy(b, true, 'در حال ذخیره…'); });
        S.api('/settings', { method: 'PUT', body: payload }).then(function (res) {
          if (!alive) return;
          S.toast(res.note || 'تنظیمات ذخیره شد.', 'ok', 6000);
          load();
        }, function (e) {
          if (!alive) return;
          submitBtns.forEach(function (b) { S.busy(b, false); });
          err.textContent = e.message || 'ذخیره تنظیمات ناموفق بود';
          err.hidden = false;
        });
      };

      root.onclick = function (ev) {
        var t = ev.target;
        if (!t || !t.closest) return;
        var btn = t.closest('#notify-test');
        if (!btn) return;
        S.busy(btn, true, 'در حال ارسال…');
        S.api('/notify/test', { method: 'POST', body: {} }).then(function () {
          if (!alive) return;
          S.busy(btn, false);
          S.toast('پیام آزمایشی با موفقیت ارسال شد.', 'ok');
        }, function (e) {
          if (!alive) return;
          S.busy(btn, false);
          S.toast(e.message || 'ارسال پیام آزمایشی ناموفق بود', 'err', 9000);
        });
      };

      load(true);
      S.currentRefresh = load;
      this.destroy = function () { alive = false; root.onsubmit = null; root.onclick = null; };
    }
  };

  /* ================================================================
   *  Account
   * ================================================================ */

  function totpEnabledHtml() {
    return '<div class="form-note">تأیید دو مرحله‌ای فعال است. هنگام ورود، علاوه بر رمز عبور، کد ۶ رقمی اپلیکیشن احراز هویت هم خواسته می‌شود.</div>' +
      '<form id="totp-disable-form" novalidate>' +
      '<div class="form-grid">' +
      '<label class="field"><span>رمز عبور فعلی</span><input type="password" name="password" autocomplete="current-password" required></label>' +
      '<label class="field"><span>کد ۶ رقمی فعلی اپلیکیشن</span><input type="text" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" required placeholder="123456"></label>' +
      '</div>' +
      '<div class="form-error" id="totp-err" hidden></div>' +
      '<button type="submit" class="btn btn-danger" id="totp-disable-btn">غیرفعال‌سازی تأیید دو مرحله‌ای</button>' +
      '</form>';
  }

  function totpIdleHtml() {
    return '<div class="form-note">تأیید دو مرحله‌ای (TOTP) هنوز فعال نیست. با فعال‌سازی، هنگام ورود به پنل علاوه بر رمز عبور یک کد ۶ رقمی زمان‌دار (سازگار با Google Authenticator، Aegis، 2FAS، Microsoft Authenticator و ...) هم لازم می‌شود.</div>' +
      '<button type="button" class="btn btn-primary" id="totp-start">' + S.icon('shield') + ' شروع فعال‌سازی</button>';
  }

  function totpSetupHtml(info) {
    return '<div class="form-note">۱) در اپلیکیشن احراز هویت خود یک حساب جدید بسازید و کلید زیر را به‌صورت دستی وارد کنید (نوع: Time-based).<br>۲) یا اگر اپلیکیشن شما از URI پشتیبانی می‌کند، لینک <span class="mono">otpauth://</span> را وارد کنید.<br>۳) سپس کد ۶ رقمی تولیدشده را برای تأیید وارد کنید.</div>' +
      '<div class="label">کلید مخفی (Secret)</div>' +
      '<div class="code-box"><button type="button" class="copy-btn" data-copy="' + S.esc(info.secret || '') + '">کپی</button><pre>' + S.esc(info.secret || '') + '</pre></div>' +
      '<div class="label mt-12">URI برای اپلیکیشن‌ها</div>' + S.codeBox(info.uri || '', 'کپی') +
      '<div class="small muted mt-8">حساب: <span class="mono">' + S.esc(info.account || '') + '</span> • سرویس: ' + S.esc(info.issuer || '') + '</div>' +
      '<form id="totp-enable-form" class="mt-12" novalidate>' +
      '<label class="field"><span>کد ۶ رقمی تولیدشده توسط اپلیکیشن</span><input type="text" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="6" placeholder="123456" required></label>' +
      '<div class="form-error" id="totp-err" hidden></div>' +
      '<div class="row"><button type="submit" class="btn btn-primary" id="totp-enable-btn">' + S.icon('check') + ' تأیید و فعال‌سازی</button>' +
      '<button type="button" class="btn btn-ghost" id="totp-cancel">انصراف</button></div>' +
      '</form>';
  }

  P.account = {
    render: function (root) {
      var alive = true;
      var totpInfo = null;

      function totpEnabled() {
        return !!(S.state.me && S.state.me.totp_enabled);
      }

      function drawTotp() {
        var box = document.getElementById('totp-box');
        if (!box) return;
        if (totpEnabled()) box.innerHTML = totpEnabledHtml();
        else if (totpInfo) box.innerHTML = totpSetupHtml(totpInfo);
        else box.innerHTML = totpIdleHtml();
      }

      function draw() {
        var me = S.state.me || {};
        var roleLabel = me.role === 'hub' ? 'پنل مرکزی (Hub — سرور ایران)' : (me.role || '—');
        root.innerHTML = S.pageHead('حساب کاربری', 'مدیریت رمز عبور و تأیید دو مرحله‌ای حساب مدیر پنل.') +
          '<div class="grid grid-2">' +
          '<div class="card">' +
          '<div class="card-title"><h3>اطلاعات حساب</h3></div>' +
          '<dl class="kv">' +
          '<dt>نام کاربری</dt><dd class="mono">' + S.esc(me.user || S.state.user || '—') + '</dd>' +
          '<dt>نقش</dt><dd>' + S.esc(roleLabel) + '</dd>' +
          '<dt>تأیید دو مرحله‌ای</dt><dd>' + (totpEnabled() ? '<span class="badge ok">فعال</span>' : '<span class="badge idle">غیرفعال</span>') + '</dd>' +
          '<dt>نسخه پنل</dt><dd class="mono">' + S.esc(S.state.version) + '</dd>' +
          '</dl>' +
          '<div class="form-note mt-12">در صورت فراموشی رمز عبور، روی سرور ایران دستور <span class="mono">sudo speedvpntunell reset-password</span> را اجرا کنید.</div>' +
          '<div class="row mt-12"><button type="button" class="btn btn-ghost" id="acc-logout">' + S.icon('logout') + ' خروج از حساب</button></div>' +
          '</div>' +
          '<div class="card">' +
          '<div class="card-title"><h3>تغییر رمز عبور</h3></div>' +
          '<form id="pw-form" novalidate>' +
          '<label class="field"><span>رمز عبور فعلی</span><input type="password" name="current" autocomplete="current-password" required></label>' +
          '<label class="field"><span>رمز عبور جدید (حداقل ۱۰ کاراکتر)</span><input type="password" name="new" autocomplete="new-password" minlength="10" required></label>' +
          '<label class="field"><span>تکرار رمز عبور جدید</span><input type="password" name="new2" autocomplete="new-password" minlength="10" required></label>' +
          '<div class="form-error" id="pw-err" hidden></div>' +
          '<div class="form-ok" id="pw-ok" hidden></div>' +
          '<button type="submit" class="btn btn-primary" id="pw-btn">' + S.icon('check') + ' تغییر رمز عبور</button>' +
          '</form>' +
          '</div>' +
          '</div>' +
          '<div class="card mt-20">' +
          '<div class="card-title"><h3>تأیید دو مرحله‌ای (TOTP)</h3></div>' +
          '<div id="totp-box"></div>' +
          '</div>';
        drawTotp();
      }

      root.onsubmit = function (ev) {
        var form = ev.target;
        if (!form) return;
        if (form.id === 'pw-form') {
          ev.preventDefault();
          var err = document.getElementById('pw-err');
          var ok = document.getElementById('pw-ok');
          var btn = document.getElementById('pw-btn');
          err.hidden = true; ok.hidden = true;
          var fd = new FormData(form);
          var cur = String(fd.get('current') || ''), np = String(fd.get('new') || ''), np2 = String(fd.get('new2') || '');
          if (!cur) { err.textContent = 'رمز عبور فعلی را وارد کنید.'; err.hidden = false; return; }
          if (np.length < 10) { err.textContent = 'رمز عبور جدید باید حداقل ۱۰ کاراکتر باشد.'; err.hidden = false; return; }
          if (np !== np2) { err.textContent = 'تکرار رمز عبور جدید یکسان نیست.'; err.hidden = false; return; }
          if (np === cur) { err.textContent = 'رمز عبور جدید نباید با رمز فعلی یکی باشد.'; err.hidden = false; return; }
          S.busy(btn, true, 'در حال تغییر…');
          S.api('/account/password', { method: 'POST', body: { current: cur, new: np } }).then(function (res) {
            if (!alive) return;
            S.busy(btn, false);
            if (res.csrf) { S.state.csrf = res.csrf; var m = document.querySelector('meta[name="svp-csrf"]'); if (m) m.content = res.csrf; }
            form.reset();
            ok.textContent = res.note || 'رمز عبور با موفقیت تغییر کرد و نشست شما تمدید شد.';
            ok.hidden = false;
            S.toast('رمز عبور تغییر کرد.', 'ok');
          }, function (e) {
            if (!alive) return;
            S.busy(btn, false);
            err.textContent = e.message || 'تغییر رمز عبور ناموفق بود';
            err.hidden = false;
          });
          return;
        }
        if (form.id === 'totp-enable-form') {
          ev.preventDefault();
          var terr = document.getElementById('totp-err');
          var ebtn = document.getElementById('totp-enable-btn');
          terr.hidden = true;
          var code = String(new FormData(form).get('code') || '').trim();
          if (!/^\d{6}$/.test(code)) { terr.textContent = 'کد ۶ رقمی را وارد کنید (فقط ارقام).'; terr.hidden = false; return; }
          S.busy(ebtn, true, 'در حال فعال‌سازی…');
          S.api('/account/totp/enable', { method: 'POST', body: { secret: totpInfo ? totpInfo.secret : '', code: code } }).then(function () {
            if (!alive) return;
            if (S.state.me) S.state.me.totp_enabled = true;
            totpInfo = null;
            S.toast('تأیید دو مرحله‌ای فعال شد.', 'ok');
            draw();
          }, function (e) {
            if (!alive) return;
            S.busy(ebtn, false);
            terr.textContent = e.message || 'فعال‌سازی ناموفق بود';
            terr.hidden = false;
          });
          return;
        }
        if (form.id === 'totp-disable-form') {
          ev.preventDefault();
          var derr = document.getElementById('totp-err');
          var dbtn = document.getElementById('totp-disable-btn');
          derr.hidden = true;
          var dfd = new FormData(form);
          var pass = String(dfd.get('password') || ''), dcode = String(dfd.get('code') || '').trim();
          if (!pass) { derr.textContent = 'رمز عبور فعلی را وارد کنید.'; derr.hidden = false; return; }
          if (!/^\d{6}$/.test(dcode)) { derr.textContent = 'کد ۶ رقمی فعلی را وارد کنید.'; derr.hidden = false; return; }
          S.busy(dbtn, true, 'در حال غیرفعال‌سازی…');
          S.api('/account/totp/disable', { method: 'POST', body: { password: pass, code: dcode } }).then(function () {
            if (!alive) return;
            if (S.state.me) S.state.me.totp_enabled = false;
            totpInfo = null;
            S.toast('تأیید دو مرحله‌ای غیرفعال شد.', 'ok');
            draw();
          }, function (e) {
            if (!alive) return;
            S.busy(dbtn, false);
            derr.textContent = e.message || 'غیرفعال‌سازی ناموفق بود';
            derr.hidden = false;
          });
        }
      };

      root.onclick = function (ev) {
        var t = ev.target;
        if (!t || !t.closest) return;
        if (t.closest('#totp-start')) {
          var btn = t.closest('#totp-start');
          S.busy(btn, true, 'در حال آماده‌سازی…');
          S.api('/account/totp').then(function (info) {
            if (!alive) return;
            if (info.enabled) {
              if (S.state.me) S.state.me.totp_enabled = true;
              drawTotp();
            } else {
              totpInfo = info;
              drawTotp();
            }
          }, function (e) {
            if (!alive) return;
            S.busy(btn, false);
            S.toast(e.message || 'دریافت کلید TOTP ناموفق بود', 'err');
          });
          return;
        }
        if (t.closest('#totp-cancel')) {
          totpInfo = null;
          drawTotp();
          return;
        }
        if (t.closest('#acc-logout')) {
          var lb = t.closest('#acc-logout');
          S.busy(lb, true, 'در حال خروج…');
          S.api('/logout', { method: 'POST', body: {} }).then(function () {
            window.location.replace(S.BASE + '/login');
          }, function () {
            window.location.replace(S.BASE + '/login');
          });
        }
      };

      draw();
      this.destroy = function () { alive = false; root.onsubmit = null; root.onclick = null; };
    }
  };
})();
