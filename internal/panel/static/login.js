(function () {
  'use strict';
  var base = (document.querySelector('meta[name="svp-base"]') || {}).content || '';
  var form = document.getElementById('login-form');
  var errBox = document.getElementById('login-error');
  var btn = document.getElementById('login-submit');

  function showError(msg) {
    errBox.textContent = msg || 'خطای ناشناخته';
    errBox.hidden = false;
  }

  form.addEventListener('submit', function (ev) {
    ev.preventDefault();
    errBox.hidden = true;
    var username = document.getElementById('login-username').value.trim();
    var password = document.getElementById('login-password').value;
    var totp = document.getElementById('login-totp').value.trim();
    if (!username || !password) {
      showError('نام کاربری و رمز عبور را وارد کنید.');
      return;
    }
    btn.disabled = true;
    btn.textContent = 'در حال ورود…';
    fetch(base + '/api/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify({ username: username, password: password, totp: totp })
    }).then(function (res) {
      return res.json().catch(function () { return {}; }).then(function (data) {
        return { ok: res.ok, status: res.status, data: data };
      });
    }).then(function (r) {
      if (r.ok) {
        window.location.replace(base + '/');
        return;
      }
      showError(r.data && r.data.error ? r.data.error : 'ورود ناموفق بود (HTTP ' + r.status + ')');
      btn.disabled = false;
      btn.textContent = 'ورود';
    }).catch(function (err) {
      showError('ارتباط با سرور برقرار نشد: ' + err.message);
      btn.disabled = false;
      btn.textContent = 'ورود';
    });
  });
})();
