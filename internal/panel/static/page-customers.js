/* Customers & plans page: sell tunnels with time/traffic plans and auto-enforcement */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;

  var data = { customers: [], plans: [], tunnels: [] };

  function statusBadge(st, label) {
    var cls = 'idle';
    if (st === 'active') cls = 'ok';
    else if (st === 'suspended' || st === 'over_quota') cls = 'warn';
    else if (st === 'blocked' || st === 'expired') cls = 'err';
    return '<span class="badge ' + cls + '">' + S.esc(label || st) + '</span>';
  }

  function planLabel(p) {
    var parts = [S.fa(p.days) + ' روز'];
    parts.push(Number(p.traffic_gb) > 0 ? S.fa(p.traffic_gb, p.traffic_gb % 1 ? 2 : 0) + ' گیگابایت' : 'حجم نامحدود');
    return parts.join(' • ');
  }

  function planCard(p) {
    var price = Number(p.price_toman) > 0 ? S.num(S.fa(p.price_toman) + ' تومان') : '<span class="muted">رایگان / بدون قیمت</span>';
    return '<div class="card" data-plan="' + S.esc(p.id) + '">' +
      '<div class="card-title"><h3>' + S.esc(p.name) + '</h3><span class="tag">' + S.esc(planLabel(p)) + '</span></div>' +
      '<div class="small muted">' + price + '</div>' +
      (p.description ? '<p class="small" style="margin:8px 0 0;line-height:1.9">' + S.esc(p.description) + '</p>' : '') +
      '<div class="row mt-12">' +
      '<button type="button" class="btn btn-ghost btn-sm" data-action="edit-plan" data-id="' + S.esc(p.id) + '">' + S.icon('edit') + ' ویرایش</button>' +
      '<button type="button" class="btn btn-danger btn-sm" data-action="delete-plan" data-id="' + S.esc(p.id) + '">' + S.icon('trash') + ' حذف</button>' +
      '</div></div>';
  }

  function tunnelChips(c, operatorTunnels) {
    var html = '';
    var linked = c.tunnels || [];
    if (linked.length) {
      html += '<div class="cust-tunnels">' + linked.map(function (t) {
        return '<div class="cust-tunnel-row">' +
          '<div class="grow"><strong>' + S.esc(t.name) + '</strong> ' +
          '<span class="small muted">' + S.esc(t.engine) + ' • پورت عمومی ' + S.num(String(t.public_port)) + '</span></div>' +
          S.statusBadge(t.status) +
          '<button type="button" class="btn btn-ghost btn-sm" data-action="unlink-tunnel" data-id="' + S.esc(c.id) + '" data-tunnel="' + S.esc(t.id) + '" title="جدا کردن تونل از این مشتری">جدا کردن</button>' +
          '</div>';
      }).join('') + '</div>';
    } else {
      html += '<div class="small muted">هنوز تونلی به این مشتری متصل نشده است.</div>';
    }
    if (operatorTunnels.length) {
      html += '<div class="row mt-8">' +
        '<select class="grow" data-link-select="' + S.esc(c.id) + '">' +
        operatorTunnels.map(function (t) {
          return '<option value="' + S.esc(t.id) + '">' + S.esc(t.name) + ' • ' + S.esc(t.engine) + ' • پورت ' + S.esc(String(t.public_port)) + '</option>';
        }).join('') +
        '</select>' +
        '<button type="button" class="btn btn-ghost btn-sm" data-action="link-tunnel" data-id="' + S.esc(c.id) + '">' + S.icon('plus') + ' اتصال تونل</button>' +
        '</div>';
    }
    return html;
  }

  function customerCard(c, operatorTunnels) {
    var limit = Number(c.traffic_limit_bytes || 0);
    var used = Number(c.traffic_used_bytes || 0);
    var trafficHtml = limit > 0
      ? S.meter('مصرف حجم', used, limit)
      : '<div class="small muted">مصرف: <b>' + S.num(S.fmtBytes(used)) + '</b> — حجم نامحدود</div>';
    var daysText = c.days_left > 0 ? S.fa(c.days_left) + ' روز مانده' : 'منقضی شده';
    var tags = [];
    if (c.plan_name) tags.push('<span class="tag">' + S.esc(c.plan_name) + '</span>');
    if (c.contact) tags.push('<span class="tag">' + S.esc(c.contact) + '</span>');
    var blocked = !!c.blocked;
    return '<div class="card customer-card" data-customer="' + S.esc(c.id) + '">' +
      '<div class="card-title"><h3>' + S.esc(c.name) + ' ' + statusBadge(c.status, c.status_label || c.status) + '</h3>' +
      '<span class="small muted">پایان پلن: ' + S.esc(S.fmtDate(c.expires_at)) + ' (' + S.esc(daysText) + ')</span></div>' +
      (tags.length ? '<div class="row" style="gap:6px;flex-wrap:wrap">' + tags.join('') + '</div>' : '') +
      (c.suspend_reason ? '<div class="small" style="margin-top:6px;color:var(--warn,#d97706)">دلیل تعلیق: ' + S.esc(c.suspend_reason) + '</div>' : '') +
      (c.notes ? '<p class="small muted" style="margin:8px 0 0;line-height:1.9">' + S.esc(c.notes) + '</p>' : '') +
      '<div class="mt-12">' + trafficHtml + '</div>' +
      '<div class="label mt-12">تونل‌های این مشتری</div>' +
      tunnelChips(c, operatorTunnels) +
      '<div class="row mt-12" style="flex-wrap:wrap;gap:6px">' +
      '<button type="button" class="btn btn-primary btn-sm" data-action="renew" data-id="' + S.esc(c.id) + '">' + S.icon('refresh') + ' تمدید</button>' +
      (blocked
        ? '<button type="button" class="btn btn-ghost btn-sm" data-action="unblock" data-id="' + S.esc(c.id) + '">' + S.icon('play') + ' رفع مسدودی</button>'
        : '<button type="button" class="btn btn-ghost btn-sm" data-action="block" data-id="' + S.esc(c.id) + '">' + S.icon('stop') + ' مسدود کردن</button>') +
      '<button type="button" class="btn btn-ghost btn-sm" data-action="reset-usage" data-id="' + S.esc(c.id) + '">' + S.icon('restart') + ' صفر کردن مصرف</button>' +
      '<button type="button" class="btn btn-ghost btn-sm" data-action="edit-customer" data-id="' + S.esc(c.id) + '">' + S.icon('edit') + ' ویرایش</button>' +
      '<button type="button" class="btn btn-danger btn-sm" data-action="delete-customer" data-id="' + S.esc(c.id) + '">' + S.icon('trash') + ' حذف</button>' +
      '</div></div>';
  }

  function pageHtml() {
    var plans = data.plans || [];
    var customers = data.customers || [];
    var linkedIDs = {};
    customers.forEach(function (c) { (c.tunnels || []).forEach(function (t) { linkedIDs[t.id] = true; }); });
    var operatorTunnels = (data.tunnels || []).filter(function (t) { return !t.customer_id && !linkedIDs[t.id]; });

    var plansHtml = plans.length
      ? '<div class="cards-grid" style="display:grid;grid-template-columns:repeat(auto-fill,minmax(260px,1fr));gap:12px">' + plans.map(planCard).join('') + '</div>'
      : '<div class="card"><div class="small muted">هنوز پلنی نساخته‌اید. با «پلن جدید» قالب‌های پرتکرار (مدت + حجم) را ذخیره کنید تا هنگام ساخت یا تمدید مشتری انتخاب شوند.</div></div>';

    var customersHtml = customers.length
      ? '<div class="cards-grid" style="display:grid;grid-template-columns:repeat(auto-fill,minmax(340px,1fr));gap:12px">' +
        customers.map(function (c) { return customerCard(c, operatorTunnels); }).join('') + '</div>'
      : '<div class="card"><div class="small muted">هنوز مشتری‌ای ثبت نشده است.</div></div>';

    return S.pageHead('مشتری‌ها و پلن‌ها', 'فروش تونل به مشتری‌ها با پلن روز و حجم؛ پایان پلن، اتمام حجم یا مسدودسازی، تونل‌های مشتری را به‌طور خودکار متوقف می‌کند و تمدید یا رفع مسدودی دوباره راه‌اندازی می‌کند.',
      '<button type="button" class="btn btn-primary" data-action="new-customer">' + S.icon('plus') + ' مشتری جدید</button>' +
      '<button type="button" class="btn btn-ghost" data-action="new-plan">' + S.icon('plus') + ' پلن جدید</button>') +
      '<div class="banner"><span class="b-ico">ℹ</span><div>حجم مصرفی از شمارندهٔ ترافیک تونل‌های متصل (RX+TX) محاسبه می‌شود و هر ۲۰ ثانیه به‌روز می‌شود. تونل‌های مشتری با هر بار اعمال، «متوقف» یا «فعال» می‌شوند؛ تونل‌های خودتان (بدون مشتری) دست‌نخورده می‌مانند.</div></div>' +
      '<h3 class="mt-16" style="margin-bottom:8px">مشتری‌ها (' + S.fa(customers.length) + ')</h3>' + customersHtml +
      '<h3 class="mt-24" style="margin-bottom:8px">پلن‌ها (' + S.fa(plans.length) + ')</h3>' + plansHtml;
  }

  function reload(root) {
    return Promise.all([
      S.api('/customers'),
      S.api('/plans'),
      S.api('/tunnels')
    ]).then(function (res) {
      data.customers = res[0].customers || [];
      data.plans = res[1].plans || [];
      data.tunnels = res[2].tunnels || [];
      root.innerHTML = pageHtml();
      S.fetchCore().catch(function () {});
    });
  }

  function planModal(root, plan) {
    var p = plan || {};
    var isEdit = !!plan;
    S.modal({
      title: isEdit ? 'ویرایش پلن' : 'پلن جدید',
      body: '<form id="plan-form" novalidate>' +
        '<div class="form-grid">' +
        '<label class="field full"><span>نام پلن *</span><input type="text" name="name" maxlength="80" value="' + S.esc(p.name || '') + '" placeholder="مثلاً ماهانه ۱۰ گیگ"></label>' +
        '<label class="field"><span>مدت (روز) *</span><input type="number" name="days" min="1" max="3650" value="' + S.esc(String(p.days || 30)) + '"></label>' +
        '<label class="field"><span>حجم (گیگابایت)</span><input type="number" name="traffic_gb" min="0" step="0.1" value="' + S.esc(String(p.traffic_gb !== undefined ? p.traffic_gb : 0)) + '"><small class="hint">۰ = حجم نامحدود</small></label>' +
        '<label class="field"><span>قیمت (تومان)</span><input type="number" name="price_toman" min="0" step="1" value="' + S.esc(String(p.price_toman || 0)) + '"><small class="hint">اختیاری — فقط برای یادآوری</small></label>' +
        '<label class="field full"><span>توضیح</span><input type="text" name="description" maxlength="500" value="' + S.esc(p.description || '') + '"></label>' +
        '</div>' +
        '<div class="form-error" id="plan-form-err" hidden></div>' +
        '<div class="modal-foot"><button type="button" class="btn btn-ghost" data-modal-close>انصراف</button>' +
        '<button type="submit" class="btn btn-primary">' + S.icon('check') + ' ذخیره پلن</button></div></form>',
      onMount: function (body) {
        var form = body.querySelector('#plan-form');
        var err = body.querySelector('#plan-form-err');
        form.addEventListener('submit', function (ev) {
          ev.preventDefault();
          err.hidden = true;
          var fd = new FormData(form);
          var name = String(fd.get('name') || '').trim();
          var days = parseInt(String(fd.get('days') || ''), 10);
          var gb = parseFloat(String(fd.get('traffic_gb') || '0'));
          var price = parseInt(String(fd.get('price_toman') || '0'), 10);
          if (!name) { err.textContent = 'نام پلن را وارد کنید.'; err.hidden = false; return; }
          if (!isFinite(days) || days < 1 || days > 3650) { err.textContent = 'مدت پلن باید بین ۱ تا ۳۶۵۰ روز باشد.'; err.hidden = false; return; }
          if (!isFinite(gb) || gb < 0) { err.textContent = 'حجم پلن نامعتبر است.'; err.hidden = false; return; }
          if (!isFinite(price) || price < 0) price = 0;
          var payload = { name: name, days: days, traffic_gb: gb, price_toman: price, description: String(fd.get('description') || '').trim() };
          var btn = form.querySelector('button[type="submit"]');
          S.busy(btn, true, 'در حال ذخیره…');
          var req = isEdit
            ? S.api('/plans/' + encodeURIComponent(plan.id), { method: 'PUT', body: payload })
            : S.api('/plans', { method: 'POST', body: payload });
          req.then(function () {
            S.closeModal();
            S.toast(isEdit ? 'پلن ویرایش شد.' : 'پلن ساخته شد.', 'ok');
            return reload(root);
          }, function (e) {
            S.busy(btn, false);
            err.textContent = e.message || 'ذخیره پلن ناموفق بود.';
            err.hidden = false;
          });
        });
      }
    });
  }

  function customerModal(root, cust) {
    var c = cust || {};
    var isEdit = !!cust;
    var plans = data.plans || [];
    var planOptions = '<option value="">بدون پلن (سفارشی)</option>' + plans.map(function (p) {
      return '<option value="' + S.esc(p.id) + '"' + (c.plan_id === p.id ? ' selected' : '') + '>' + S.esc(p.name + ' — ' + planLabel(p)) + '</option>';
    }).join('');
    var expiryVal = '';
    if (isEdit && c.expires_at) {
      var d = new Date(c.expires_at);
      if (!isNaN(d.getTime())) expiryVal = d.toISOString().slice(0, 10);
    }
    var limitGB = c.traffic_limit_bytes > 0 ? String(Math.round((Number(c.traffic_limit_bytes) / (1024 * 1024 * 1024)) * 1000) / 1000) : '';
    S.modal({
      title: isEdit ? 'ویرایش مشتری' : 'مشتری جدید',
      wide: true,
      body: '<form id="cust-form" novalidate>' +
        '<div class="form-grid">' +
        '<label class="field"><span>نام مشتری *</span><input type="text" name="name" maxlength="80" value="' + S.esc(c.name || '') + '" placeholder="نام شخص یا شرکت"></label>' +
        '<label class="field"><span>اطلاعات تماس</span><input type="text" name="contact" maxlength="120" value="' + S.esc(c.contact || '') + '" placeholder="تلگرام، شماره تماس، ایمیل"></label>' +
        '<label class="field"><span>پلن</span><select name="plan_id">' + planOptions + '</select></label>' +
        '<label class="field"><span>مدت (روز)</span><input type="number" name="days" min="1" max="3650" value="' + S.esc(String(c.days || '')) + '" placeholder="از پلن یا ۳۰ روز"><small class="hint">' + (isEdit ? 'مدت پیش‌فرض برای تمدیدهای بعدی' : 'خالی = مدت پلن انتخاب‌شده (یا ۳۰ روز)') + '</small></label>' +
        '<label class="field"><span>حجم (گیگابایت)</span><input type="number" name="traffic_gb" min="0" step="0.1" value="' + S.esc(limitGB) + '" placeholder="' + (isEdit ? 'بدون تغییر' : 'از پلن انتخاب‌شده') + '"><small class="hint">۰ = نامحدود؛ ' + (isEdit ? 'خالی = بدون تغییر' : 'خالی = پیش‌فرض پلن') + '</small></label>' +
        '<label class="field"><span>تاریخ پایان پلن (اختیاری)</span><input type="date" name="expires_at" value="' + S.esc(expiryVal) + '"><small class="hint">' + (isEdit ? 'خالی = بدون تغییر؛ برای تمدید از دکمهٔ تمدید استفاده کنید' : 'خالی = محاسبه خودکار از مدت') + '</small></label>' +
        '<label class="field full"><span>یادداشت</span><input type="text" name="notes" maxlength="500" value="' + S.esc(c.notes || '') + '"></label>' +
        '</div>' +
        '<div class="form-error" id="cust-form-err" hidden></div>' +
        '<div class="modal-foot"><button type="button" class="btn btn-ghost" data-modal-close>انصراف</button>' +
        '<button type="submit" class="btn btn-primary">' + S.icon('check') + ' ' + (isEdit ? 'ذخیره تغییرات' : 'ساخت مشتری') + '</button></div></form>',
      onMount: function (body) {
        var form = body.querySelector('#cust-form');
        var err = body.querySelector('#cust-form-err');
        var sel = form.querySelector('[name="plan_id"]');
        sel.addEventListener('change', function () {
          var pid = sel.value;
          var plan = null;
          for (var i = 0; i < plans.length; i++) if (plans[i].id === pid) plan = plans[i];
          if (!plan) return;
          var daysEl = form.querySelector('[name="days"]');
          var gbEl = form.querySelector('[name="traffic_gb"]');
          if (!daysEl.value) daysEl.value = String(plan.days);
          if (!gbEl.value) gbEl.value = String(plan.traffic_gb || 0);
        });
        form.addEventListener('submit', function (ev) {
          ev.preventDefault();
          err.hidden = true;
          var fd = new FormData(form);
          var payload = {
            name: String(fd.get('name') || '').trim(),
            contact: String(fd.get('contact') || '').trim(),
            notes: String(fd.get('notes') || '').trim(),
            plan_id: String(fd.get('plan_id') || '')
          };
          if (!payload.name) { err.textContent = 'نام مشتری را وارد کنید.'; err.hidden = false; return; }
          var daysRaw = String(fd.get('days') || '').trim();
          if (daysRaw) {
            var days = parseInt(daysRaw, 10);
            if (!isFinite(days) || days < 1 || days > 3650) { err.textContent = 'مدت باید بین ۱ تا ۳۶۵۰ روز باشد.'; err.hidden = false; return; }
            payload.days = days;
          }
          var gbRaw = String(fd.get('traffic_gb') || '').trim();
          if (gbRaw !== '') {
            var gb = parseFloat(gbRaw);
            if (!isFinite(gb) || gb < 0) { err.textContent = 'حجم نامعتبر است.'; err.hidden = false; return; }
            payload.traffic_gb = gb;
          }
          var exp = String(fd.get('expires_at') || '').trim();
          if (exp) payload.expires_at = exp;
          var btn = form.querySelector('button[type="submit"]');
          S.busy(btn, true, 'در حال ذخیره…');
          var req = isEdit
            ? S.api('/customers/' + encodeURIComponent(cust.id), { method: 'PUT', body: payload })
            : S.api('/customers', { method: 'POST', body: payload });
          req.then(function (res) {
            S.closeModal();
            S.toast(isEdit ? 'مشتری ویرایش شد.' : 'مشتری ساخته شد.', 'ok');
            warnNotes(res && res.warnings);
            return reload(root);
          }, function (e) {
            S.busy(btn, false);
            err.textContent = e.message || 'ذخیره مشتری ناموفق بود.';
            err.hidden = false;
          });
        });
      }
    });
  }

  function warnNotes(warnings) {
    if (!warnings || !warnings.length) return;
    S.toast('عملیات انجام شد اما هشدار: ' + warnings.join(' | '), 'warn', 8000);
  }

  function renewModal(root, cust) {
    S.modal({
      title: 'تمدید مشتری — ' + cust.name,
      body: '<form id="renew-form" novalidate>' +
        '<div class="small muted" style="margin-bottom:10px;line-height:1.9">پایان فعلی: ' + S.esc(S.fmtDate(cust.expires_at)) + '. تمدید از همین تاریخ (یا از الان اگر منقضی شده باشد) محاسبه می‌شود و در صورت فعال شدن مشتری، تونل‌ها دوباره راه‌اندازی می‌شوند.</div>' +
        '<div class="form-grid">' +
        '<label class="field"><span>مدت تمدید (روز) *</span><input type="number" name="days" min="1" max="3650" value="' + S.esc(String(cust.days || 30)) + '"></label>' +
        '<label class="field"><span>حجم اضافه (گیگابایت)</span><input type="number" name="extra_traffic_gb" min="0" step="0.1" value="0"><small class="hint">اختیاری — به سقف حجم فعلی اضافه می‌شود</small></label>' +
        '</div>' +
        '<div class="form-error" id="renew-form-err" hidden></div>' +
        '<div class="modal-foot"><button type="button" class="btn btn-ghost" data-modal-close>انصراف</button>' +
        '<button type="submit" class="btn btn-primary">' + S.icon('check') + ' تمدید</button></div></form>',
      onMount: function (body) {
        var form = body.querySelector('#renew-form');
        var err = body.querySelector('#renew-form-err');
        form.addEventListener('submit', function (ev) {
          ev.preventDefault();
          err.hidden = true;
          var fd = new FormData(form);
          var days = parseInt(String(fd.get('days') || ''), 10);
          var extra = parseFloat(String(fd.get('extra_traffic_gb') || '0'));
          if (!isFinite(days) || days < 1 || days > 3650) { err.textContent = 'مدت تمدید باید بین ۱ تا ۳۶۵۰ روز باشد.'; err.hidden = false; return; }
          if (!isFinite(extra) || extra < 0) extra = 0;
          var btn = form.querySelector('button[type="submit"]');
          S.busy(btn, true, 'در حال تمدید…');
          S.api('/customers/' + encodeURIComponent(cust.id) + '/renew', { method: 'POST', body: { days: days, extra_traffic_gb: extra } }).then(function (res) {
            S.closeModal();
            S.toast('مشتری تمدید شد.', 'ok');
            warnNotes(res && res.warnings);
            return reload(root);
          }, function (e) {
            S.busy(btn, false);
            err.textContent = e.message || 'تمدید ناموفق بود.';
            err.hidden = false;
          });
        });
      }
    });
  }

  P.customers = {
    render: function (root) {
      var alive = true;
      root.innerHTML = S.loadingHtml('در حال بارگذاری مشتری‌ها…');

      function findCustomer(id) {
        for (var i = 0; i < data.customers.length; i++) if (data.customers[i].id === id) return data.customers[i];
        return null;
      }
      function findPlan(id) {
        for (var i = 0; i < data.plans.length; i++) if (data.plans[i].id === id) return data.plans[i];
        return null;
      }

      function load() {
        return reload(root).catch(function (e) {
          if (!alive) return;
          root.innerHTML = S.pageHead('مشتری‌ها و پلن‌ها', '') + S.errorBanner(e.message || 'بارگذاری مشتری‌ها ناموفق بود.', 'cust-retry');
          var b = document.getElementById('cust-retry');
          if (b) b.addEventListener('click', function () { root.innerHTML = S.loadingHtml(); load(); });
        });
      }

      root.onsubmit = null;
      root.onclick = function (ev) {
        var t = ev.target;
        if (!t || !t.closest) return;
        var btn = t.closest('[data-action]');
        if (!btn) return;
        var action = btn.getAttribute('data-action');
        var id = btn.getAttribute('data-id');
        ev.preventDefault();

        if (action === 'new-plan') { planModal(root, null); return; }
        if (action === 'new-customer') { customerModal(root, null); return; }
        if (action === 'edit-plan') { var pl = findPlan(id); if (pl) planModal(root, pl); return; }
        if (action === 'edit-customer') { var ce = findCustomer(id); if (ce) customerModal(root, ce); return; }

        if (action === 'delete-plan') {
          var pd = findPlan(id);
          if (!pd) return;
          S.confirmDlg({ title: 'حذف پلن', message: 'پلن «' + pd.name + '» حذف شود؟ پلن‌هایی که مشتری دارند قابل حذف نیستند.', ok: 'حذف', danger: true }).then(function (yes) {
            if (!yes) return;
            S.api('/plans/' + encodeURIComponent(id), { method: 'DELETE' }).then(function () {
              S.toast('پلن حذف شد.', 'ok');
              return reload(root);
            }, function (e) { S.toast(e.message || 'حذف پلن ناموفق بود.', 'err'); });
          });
          return;
        }

        if (action === 'delete-customer') {
          var cd = findCustomer(id);
          if (!cd) return;
          S.confirmDlg({
            title: 'حذف مشتری',
            message: 'مشتری «' + cd.name + '» حذف شود؟\nتونل‌های متصل از این مشتری جدا می‌شوند اما متوقف نمی‌شوند و به‌عنوان تونل‌های خودتان باقی می‌مانند.',
            ok: 'حذف مشتری', danger: true
          }).then(function (yes) {
            if (!yes) return;
            S.api('/customers/' + encodeURIComponent(id), { method: 'DELETE' }).then(function () {
              S.toast('مشتری حذف شد.', 'ok');
              return reload(root);
            }, function (e) { S.toast(e.message || 'حذف مشتری ناموفق بود.', 'err'); });
          });
          return;
        }

        if (action === 'renew') { var cr = findCustomer(id); if (cr) renewModal(root, cr); return; }

        if (action === 'block' || action === 'unblock' || action === 'reset-usage') {
          var cb = findCustomer(id);
          if (!cb) return;
          var cfg = {
            'block': { title: 'مسدود کردن مشتری', message: 'مشتری «' + cb.name + '» مسدود شود و تونل‌هایش متوقف شوند؟', ok: 'مسدود کردن', danger: true, path: '/block' },
            'unblock': { title: 'رفع مسدودی', message: 'مسدودی «' + cb.name + '» برداشته شود؟ اگر پلن او منقضی یا حجمش تمام نشده باشد تونل‌هایش دوباره راه‌اندازی می‌شوند.', ok: 'رفع مسدودی', danger: false, path: '/unblock' },
            'reset-usage': { title: 'صفر کردن مصرف', message: 'مصرف حجم «' + cb.name + '» صفر شود؟ اگر تونل‌ها به دلیل اتمام حجم متوقف شده بودند دوباره راه‌اندازی می‌شوند.', ok: 'صفر کردن', danger: false, path: '/reset-usage' }
          }[action];
          S.confirmDlg({ title: cfg.title, message: cfg.message, ok: cfg.ok, danger: cfg.danger }).then(function (yes) {
            if (!yes) return;
            S.api('/customers/' + encodeURIComponent(id) + cfg.path, { method: 'POST', body: {} }).then(function (res) {
              S.toast('انجام شد.', 'ok');
              warnNotes(res && res.warnings);
              return reload(root);
            }, function (e) { S.toast(e.message || 'عملیات ناموفق بود.', 'err'); });
          });
          return;
        }

        if (action === 'link-tunnel') {
          var sel = root.querySelector('[data-link-select="' + (window.CSS && CSS.escape ? CSS.escape(id) : id) + '"]');
          var tid = sel ? sel.value : '';
          if (!tid) { S.toast('تونلی برای اتصال موجود نیست؛ ابتدا از صفحهٔ تونل‌ها یک تونل بسازید.', 'warn'); return; }
          S.api('/customers/' + encodeURIComponent(id) + '/tunnels', { method: 'POST', body: { tunnel_id: tid } }).then(function (res) {
            S.toast('تونل به مشتری متصل شد.', 'ok');
            warnNotes(res && res.warnings);
            return reload(root);
          }, function (e) { S.toast(e.message || 'اتصال تونل ناموفق بود.', 'err'); });
          return;
        }

        if (action === 'unlink-tunnel') {
          var tun = btn.getAttribute('data-tunnel');
          S.confirmDlg({ title: 'جدا کردن تونل', message: 'این تونل از مشتری جدا شود؟ تونل متوقف نمی‌شود و از این پس مصرف آن برای مشتری حساب نمی‌شود.', ok: 'جدا کردن', danger: false }).then(function (yes) {
            if (!yes) return;
            S.api('/customers/' + encodeURIComponent(id) + '/tunnels/' + encodeURIComponent(tun), { method: 'DELETE' }).then(function () {
              S.toast('تونل جدا شد.', 'ok');
              return reload(root);
            }, function (e) { S.toast(e.message || 'جدا کردن تونل ناموفق بود.', 'err'); });
          });
          return;
        }
      };

      S.currentRefresh = function () { return load(); };
      load();
    }
  };
})();
