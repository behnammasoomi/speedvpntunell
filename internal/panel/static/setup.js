(function () {
  'use strict';
  var base = (document.querySelector('meta[name="svp-base"]') || {}).content || '';
  var form = document.getElementById('setup-form');
  var errBox = document.getElementById('setup-error');
  var btn = document.getElementById('setup-submit');

  function showError(msg) {
    errBox.textContent = msg || 'خطای ناشناخته';
    errBox.hidden = false;
  }

  form.addEventListener('submit', function (ev) {
    ev.preventDefault();
    errBox.hidden = true;
    var code = document.getElementById('setup-code').value.trim();
    var username = document.getElementById('setup-username').value.trim();
    var p1 = document.getElementById('setup-password').value;
    var p2 = document.getElementById('setup-password2').value;
    if (!code || !username) {
      showError('کد راه‌اندازی و نام کاربری را وارد کنید.');
      return;
    }
    if (p1.length < 10) {
      showError('رمز عبور باید حداقل ۱۰ کاراکتر باشد.');
      return;
    }
    if (p1 !== p2) {
      showError('تکرار رمز عبور با رمز عبور یکسان نیست.');
      return;
    }
    btn.disabled = true;
    btn.textContent = 'در حال ساخت حساب…';
    fetch(base + '/api/setup', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify({ setup_code: code, username: username, password: p1 })
    }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (data) {
        return { ok: res.ok, status: res.status, data: data };
      });
    }).then(function (r) {
      if (r.ok) {
        window.location.replace(base + '/');
        return;
      }
      showError(r.data && r.data.error ? r.data.error : 'راه‌اندازی ناموفق بود (HTTP ' + r.status + ')');
      btn.disabled = false;
      btn.textContent = 'ساخت حساب و ورود';
    }).catch(function (err) {
      showError('ارتباط با سرور برقرار نشد: ' + err.message);
      btn.disabled = false;
      btn.textContent = 'ساخت حساب و ورود';
    });
  });
})();
