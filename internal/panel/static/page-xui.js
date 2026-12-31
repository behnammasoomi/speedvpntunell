/* x-ui / 3x-ui integration page: connection settings, auto-inbound status and inbound/client management */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;

  function safeParse(raw, fallback) {
    if (!raw) return fallback;
    if (typeof raw === 'object') return raw;
    try { return JSON.parse(raw); } catch (e) { return fallback; }
  }

  function inboundNetwork(inb) {
    var stream = safeParse(inb.streamSettings, {});
    return String(stream.network || 'tcp');
  }

  function inboundSecurity(inb) {
    var stream = safeParse(inb.streamSettings, {});
    return String(stream.security || 'none');
  }

  function inboundClients(inb) {
    var settings = safeParse(inb.settings, {});
    return Array.isArray(settings.clients) ? settings.clients : [];
  }

  function flagOn(v) {
    return v === true;
  }

  function randomHex(len) {
    var chars = '0123456789abcdef';
    var out = '';
    try {
      var buf = new Uint8Array(Math.ceil(len / 2));
      if (window.crypto && window.crypto.getRandomValues) window.crypto.getRandomValues(buf);
      else for (var i = 0; i < buf.length; i++) buf[i] = Math.floor(Math.random() * 256);
      for (var j = 0; j < buf.length; j++) out += (buf[j] < 16 ? '0' : '') + buf[j].toString(16);
    } catch (e) { out = ''; }
    while (out.length < len) out += chars.charAt(Math.floor(Math.random() * 16));
    return out.slice(0, len);
  }

  function settingsCard(st) {
    var x = st || {};
    var hasPass = x.has_password === true;
    return '<div class="card">' +
      '<div class="card-title"><h3>اتصال به پنل x-ui / 3x-ui</h3><span class="hint">' + (x.enabled ? '<span class="badge ok">فعال</span>' : '<span class="badge idle">غیرفعال</span>') + '</span></div>' +
      '<form id="xui-settings-form" novalidate>' +
      '<div class="form-grid">' +
      '<label class="field full"><span>آدرس پنل x-ui / 3x-ui *</span>' +
      '<input type="text" name="url" class="ltr" dir="ltr" value="' + S.esc(x.url || '') + '" placeholder="http://SERVER_IP:2053 یا https://panel.example.com">' +
      '<small class="hint">اگر آدرس را همراه با مسیر مخفی پنل وارد کنید (مثلاً <span class="mono">http://IP:2053/secret</span>)، مسیر به‌صورت خودکار جدا می‌شود.</small></label>' +
      '<label class="field"><span>نام کاربری *</span><input type="text" name="username" class="ltr" dir="ltr" autocomplete="off" value="' + S.esc(x.username || '') + '" placeholder="admin"></label>' +
      '<label class="field"><span>رمز عبور ' + (hasPass ? '' : '*') + '</span>' +
      '<input type="password" name="password" class="ltr" dir="ltr" autocomplete="new-password" value="" placeholder="' + (hasPass ? 'ذخیره شده — برای تغییر وارد کنید' : 'رمز عبور پنل x-ui / 3x-ui') + '">' +
      '<small class="hint">' + (hasPass ? 'رمز فعلی ذخیره شده است و نمایش داده نمی‌شود؛ خالی بگذارید تا تغییر نکند.' : 'رمز فقط روی سرور ایران ذخیره می‌شود و در پاسخ‌های API برگردانده نمی‌شود.') + '</small></label>' +
      '<label class="field"><span>مسیر پایه پنل (Web Base Path)</span><input type="text" name="web_base_path" class="ltr" dir="ltr" value="' + S.esc(x.web_base_path || '') + '" placeholder="خالی = بدون مسیر (یا مسیر داخل URL)"><small class="hint">مسیر مخفی پنل x-ui / 3x-ui؛ فقط حروف انگلیسی، عدد، - _ / (مثلاً secret یا xui).</small></label>' +
      '<label class="field"><span>دامنه/هاست XHTTP (اختیاری)</span><input type="text" name="domain" class="ltr" dir="ltr" value="' + S.esc(x.domain || '') + '" placeholder="خالی = تشخیص خودکار"><small class="hint">در اینباند XHTTP به‌عنوان host استفاده می‌شود؛ خالی بماند تا به‌صورت خودکار از اینباند موجود، دامنه پنل یا SNI تونل تشخیص داده شود.</small></label>' +
      '<label class="field"><span>شناسه اینباند پیش‌فرض (اختیاری)</span><input type="number" name="inbound_id" min="0" value="' + S.esc(String(x.inbound_id || 0)) + '"><small class="hint">۰ = خودکار. اگر مقدار بدهید، اولین تونل Xray از این اینباند استفاده/به‌روزرسانی می‌کند؛ تونل‌های بعدی اینباند مستقل خودشان را می‌سازند.</small></label>' +
      '<div class="field full"><span>پروتکل اینباند خودکار</span><span class="mono">VLESS + REALITY (TCP یا XHTTP)</span>' +
      '<small class="hint">ساخت خودکار فقط VLESS + REALITY را پشتیبانی می‌کند؛ کلیدها، UUID، پورت و Short ID از خود تونل Xray گرفته می‌شوند تا لینک‌های کلاینت بدون تغییر کار کنند.</small></div>' +
      '<div class="field full row">' +
      '<label class="check"><input type="checkbox" name="enabled"' + (flagOn(x.enabled) ? ' checked' : '') + '> اتصال به x-ui / 3x-ui فعال باشد</label>' +
      '<label class="check"><input type="checkbox" name="auto_create"' + (flagOn(x.auto_create) ? ' checked' : '') + '> ساخت/یافتن خودکار اینباند هنگام راه‌اندازی تونل Xray</label>' +
      '</div></div>' +
      '<div class="form-error" id="xui-settings-err" hidden></div>' +
      '<div class="row mt-12">' +
      '<button type="submit" class="btn btn-primary">' + S.icon('check') + ' ذخیره تنظیمات</button>' +
      '<button type="button" class="btn btn-ghost" id="xui-test-btn">تست اتصال</button>' +
      '</div>' +
      '<div class="form-note mt-12">وقتی «ساخت خودکار» فعال باشد، هنگام راه‌اندازی هر تونل Xray ابتدا اینباند متناظر (بر اساس شناسه ذخیره‌شده، Tag یا Remark) در پنل x-ui یا 3x-ui پیدا یا ساخته می‌شود؛ نام اینباندهای جدید به‌ترتیب <span class="mono">SpeedvpnNew</span>، <span class="mono">SpeedvpnNew2</span>، … است و کاربر تونل با همان UUID داخل آن ثبت می‌شود. سپس Xray داخلی سرور خارج اجرا نمی‌شود چون پنل خودش پورت را روی <span class="mono">0.0.0.0</span> گوش می‌دهد. اگر پنل در دسترس نباشد، تونل تازه با هشدار به Xray داخلی برمی‌گردد و تونلی که قبلاً مدیریت پنل بوده مدیریت‌شده می‌ماند.</div>' +
      '</form>' +
      '</div>';
  }

  function tunnelsCard(tunnels) {
    var xray = (tunnels || []).filter(function (t) { return t.engine === 'xray'; });
    var body;
    if (!xray.length) {
      body = '<div class="form-note">هنوز تونل Xray ساخته نشده است. از صفحه <a href="#/tunnels">تونل‌ها</a> یک تونل Xray بسازید؛ هنگام راه‌اندازی، اینباند آن به‌صورت خودکار در x-ui / 3x-ui ساخته یا پیدا می‌شود.</div>';
    } else {
      var rows = xray.map(function (t) {
        var managed = t.xui_managed === true;
        var status = managed
          ? '<span class="badge ok">مدیریت x-ui / 3x-ui</span>'
          : (t.xui_last_error ? '<span class="badge err">Xray داخلی (fallback)</span>' : '<span class="badge plain">Xray داخلی</span>');
        var err = t.xui_last_error
          ? '<div class="small" style="color:#fca5a5;margin-top:6px">آخرین خطای x-ui / 3x-ui: ' + S.esc(t.xui_last_error) + '</div>'
          : '';
        return '<div class="card" style="margin-bottom:10px">' +
          '<div class="row" style="justify-content:space-between;flex-wrap:wrap;gap:8px">' +
          '<div><strong>' + S.esc(t.name || t.id) + '</strong> ' + status +
          (managed && t.xui_inbound_id ? ' <span class="tag">اینباند #' + S.esc(String(t.xui_inbound_id)) + '</span>' : '') +
          ' <span class="tag">' + S.esc(t.protocol || 'tcp') + ':' + S.esc(String(t.target_port || '')) + '</span>' +
          (t.direct_download ? ' <span class="tag">XHTTP / دانلود مستقیم</span>' : '') +
          '</div>' +
          '<button type="button" class="btn btn-ghost btn-sm" data-xui-ensure="' + S.esc(t.id) + '">' + S.icon('refresh') + ' ساخت/یافتن اینباند</button>' +
          '</div>' +
          '<div class="small muted mt-8">شناسه تونل: <span class="mono">' + S.esc(t.id) + '</span>' + (t.status_message ? ' • وضعیت: ' + S.esc(t.status_message) : '') + '</div>' +
          err +
          '</div>';
      }).join('');
      body = rows + '<div class="form-note">دکمه «ساخت/یافتن اینباند» همین حالا اینباند تونل را در x-ui / 3x-ui می‌سازد یا به‌روزرسانی می‌کند و وضعیت مدیریت x-ui / 3x-ui را ذخیره می‌کند.</div>';
    }
    return '<div class="card mt-20">' +
      '<div class="card-title"><h3>وضعیت تونل‌های Xray و اینباند خودکار</h3><span class="hint">' + S.fa(xray.length) + ' تونل Xray</span></div>' +
      body +
      '</div>';
  }

  function clientsHtml(inb) {
    var clients = inboundClients(inb);
    if (!clients.length) {
      return '<div class="small muted">هنوز کاربری در این اینباند نیست.</div>';
    }
    var rows = clients.map(function (c) {
      var enabled = c.enable !== false;
      var id = String(c.id || '');
      return '<tr>' +
        '<td class="mono" dir="ltr">' + S.esc(c.email || '—') + '</td>' +
        '<td class="mono" dir="ltr">' + S.esc(c.flow || '—') + '</td>' +
        '<td>' + (enabled ? '<span class="badge ok">فعال</span>' : '<span class="badge idle">غیرفعال</span>') + '</td>' +
        '<td class="mono" dir="ltr">' + S.num(S.fmtBytes(c.totalGB ? Number(c.totalGB) * 1024 * 1024 * 1024 : 0)) + '</td>' +
        '<td>' + (id ? '<button type="button" class="btn btn-danger btn-sm" data-xui-delete-client="' + S.esc(id) + '" data-xui-inbound="' + S.esc(String(inb.id)) + '" data-xui-email="' + S.esc(String(c.email || '')) + '">' + S.icon('trash') + ' حذف</button>' : '—') + '</td>' +
        '</tr>';
    }).join('');
    return '<div class="table-wrap"><table><thead><tr><th>ایمیل / شناسه کاربر</th><th>Flow</th><th>وضعیت</th><th>سهمیه</th><th></th></tr></thead><tbody>' + rows + '</tbody></table></div>';
  }

  function inboundCard(inb) {
    var id = String(inb.id);
    var clients = inboundClients(inb);
    var enabled = inb.enable !== false;
    return '<div class="card" style="margin-bottom:12px">' +
      '<div class="card-title" style="align-items:flex-start;flex-wrap:wrap">' +
      '<div><h3>#' + S.esc(id) + ' — ' + S.esc(inb.remark || inb.tag || 'بدون نام') + '</h3>' +
      '<div class="small muted" style="margin-top:6px">' +
      '<span class="tag">' + S.esc(String(inb.protocol || 'vless').toUpperCase()) + '</span> ' +
      '<span class="tag">پورت ' + S.esc(String(inb.port || '')) + '</span> ' +
      '<span class="tag">' + S.esc(inboundNetwork(inb)) + ' / ' + S.esc(inboundSecurity(inb)) + '</span> ' +
      '<span class="tag">Tag: ' + S.esc(inb.tag || '—') + '</span> ' +
      (enabled ? '<span class="badge ok">فعال</span>' : '<span class="badge idle">غیرفعال</span>') +
      '</div></div>' +
      '<button type="button" class="btn btn-danger btn-sm" data-xui-delete-inbound="' + S.esc(id) + '" data-xui-remark="' + S.esc(inb.remark || inb.tag || '') + '">' + S.icon('trash') + ' حذف اینباند</button>' +
      '</div>' +
      '<div class="label">کاربران این اینباند (' + S.fa(clients.length) + ')</div>' +
      clientsHtml(inb) +
      '<form class="xui-client-form mt-12" data-xui-client-form="' + S.esc(id) + '" novalidate>' +
      '<div class="row" style="gap:8px;align-items:flex-end;flex-wrap:wrap">' +
      '<label class="field" style="margin:0;flex:1 1 180px"><span>افزودن کاربر (ایمیل)</span><input type="text" name="email" class="ltr" dir="ltr" placeholder="user@example.com" required></label>' +
      '<label class="field" style="margin:0;flex:0 1 180px"><span>Flow</span><select name="flow"><option value="">بدون flow (XHTTP)</option><option value="xtls-rprx-vision">xtls-rprx-vision (TCP Reality)</option></select></label>' +
      '<button type="submit" class="btn btn-primary btn-sm" style="margin-bottom:1px">' + S.icon('plus') + ' افزودن</button>' +
      '</div></form>' +
      '</div>';
  }

  function inboundsCard(data) {
    var hasConn = data.settings && data.settings.url && data.settings.username && data.settings.has_password;
    var head = '<div class="card-title"><h3>اینباندها و کاربران x-ui / 3x-ui</h3>' +
      '<span class="row" style="gap:8px"><button type="button" class="btn btn-ghost btn-sm" data-xui-refresh>' + S.icon('refresh') + ' تازه‌سازی</button></span></div>';
    if (!hasConn) {
      return '<div class="card mt-20">' + head +
        '<div class="form-note">ابتدا آدرس، نام کاربری و رمز عبور x-ui / 3x-ui را در فرم بالا وارد و ذخیره کنید. بعد از آن می‌توانید اینباندها و کاربران را ببینید یا اینباند جدید بسازید.</div></div>';
    }
    var body = '';
    if (data.inboundsError) {
      body += S.errorBanner('دریافت اینباندها از x-ui / 3x-ui ناموفق بود: ' + data.inboundsError);
    }
    var inbounds = data.inbounds || [];
    if (data.inboundsError) {
      // keep builder hidden when the panel is unreachable
    } else if (!inbounds.length) {
      body += '<div class="form-note">هیچ اینباندی در x-ui / 3x-ui یافت نشد. یا «ساخت/یافتن خودکار» را فعال کنید و یک تونل Xray را راه‌اندازی کنید، یا از فرم زیر یک اینباند دستی بسازید.</div>';
    } else {
      body += inbounds.map(inboundCard).join('');
    }
    body += '<details class="acc mt-12"><summary>ساخت اینباند جدید VLESS + REALITY در x-ui / 3x-ui</summary><div class="acc-body">' +
      '<form id="xui-build-form" novalidate>' +
      '<div class="form-grid">' +
      '<label class="field"><span>پورت *</span><input type="number" name="port" min="1" max="65535" required placeholder="مثلاً 10443"></label>' +
      '<label class="field"><span>نام / Remark *</span><input type="text" name="remark" maxlength="120" required placeholder="مثلاً Tunnel Germany"></label>' +
      '<label class="field"><span>دامنه SNI *</span><input type="text" name="sni" class="ltr" dir="ltr" required value="www.cloudflare.com" placeholder="www.cloudflare.com"></label>' +
      '<label class="field"><span>Dest (اختیاری)</span><input type="text" name="dest" class="ltr" dir="ltr" placeholder="خالی = SNI:443"></label>' +
      '<label class="field full"><span>کلید خصوصی Reality (private_key) *</span><input type="password" name="private_key" class="ltr" dir="ltr" autocomplete="off" required placeholder="خروجی xray x25519"><small class="hint">کلیدهای Reality را با دستور <span class="mono">xray x25519</span> روی سرور بسازید؛ کلید خصوصی فقط به x-ui / 3x-ui ارسال می‌شود و در پاسخ‌های این صفحه نمایش داده نمی‌شود.</small></label>' +
      '<label class="field"><span>Short ID *</span><input type="text" name="short_id" class="ltr" dir="ltr" required value="' + randomHex(8) + '"><small class="hint">هگز با طول زوج (حداقل ۲ رقم، معمولاً ۸ رقم).</small></label>' +
      '<label class="field"><span>ایمیل کاربر اول (اختیاری)</span><input type="text" name="email" class="ltr" dir="ltr" placeholder="خالی = svp-xxxxxx"></label>' +
      '<div class="field full row"><label class="check"><input type="checkbox" name="xhttp"> استفاده از XHTTP (دانلود مستقیم)</label></div>' +
      '<label class="field"><span>مسیر XHTTP</span><input type="text" name="path" class="ltr" dir="ltr" value="/xhttp" placeholder="/xhttp"><small class="hint">فقط وقتی XHTTP فعال است استفاده می‌شود.</small></label>' +
      '<label class="field"><span>حالت XHTTP</span><select name="mode"><option value="stream-up">stream-up</option><option value="auto">auto</option><option value="packet-up">packet-up</option></select></label>' +
      '<label class="field"><span>Tag (اختیاری)</span><input type="text" name="tag" class="ltr" dir="ltr" placeholder="خالی = speedvpn-remark"></label>' +
      '<div class="field full"><button type="submit" class="btn btn-primary">' + S.icon('plus') + ' ساخت اینباند در x-ui / 3x-ui</button></div>' +
      '</div>' +
      '<div class="form-error" id="xui-build-err" hidden></div>' +
      '</form>' +
      '<div class="form-note">این فرم برای ساخت دستی اینباند عمومی است. برای تونل‌های Xray همین پنل نیازی به وارد کردن کلید ندارید؛ کلیدها از خود تونل خوانده می‌شوند.</div>' +
      '</div></details>';
    return '<div class="card mt-20">' + head + body + '</div>';
  }

  function xrayCard(data) {
    var hasConn = data.settings && data.settings.url && data.settings.username && data.settings.has_password;
    if (!hasConn) return '';
    var info = data.xray || {};
    var xr = info.xray || {};
    var cur = xr.current || '';
    var latest = xr.latest || '';
    var outdated = xr.outdated === true;
    var head = '<div class="card-title"><h3>نسخه Xray پنل ' + S.esc(info.panel || 'x-ui / 3x-ui') + '</h3>' +
      (outdated ? '<span class="badge err">به‌روزرسانی موجود است</span>' : (latest ? '<span class="badge ok">آخرین نسخه</span>' : '')) + '</div>';
    var html = '<div class="card mt-20">' + head;
    if (data.xrayError) {
      html += '<div class="form-note">دریافت نسخه Xray ناموفق بود: ' + S.esc(data.xrayError) + '</div>';
    } else {
      html += '<div class="small" style="line-height:2">' +
        '<div>نسخه نصب‌شده: <span class="mono">' + S.esc(cur || 'نامشخص') + '</span></div>' +
        '<div>آخرین نسخه موجود: <span class="mono">' + S.esc(latest || 'نامشخص') + '</span></div>' +
        '</div>';
      if (info.warning) html += '<div class="form-note mt-8">هشدار: ' + S.esc(info.warning) + '</div>';
      html += '<div class="row mt-12"><button type="button" class="btn btn-primary btn-sm" id="xui-xray-install"' + (latest ? '' : ' disabled') + '>' + S.icon('refresh') + ' نصب/به‌روزرسانی آخرین Xray' + (latest ? ' (' + S.esc(latest) + ')' : '') + '</button></div>' +
        '<div class="form-note mt-8">نصب Xray از طریق API خود پنل انجام می‌شود و پنل پس از آن سرویس Xray را راه‌اندازی مجدد می‌کند.</div>';
    }
    return html + '</div>';
  }

  function pageHtml(data) {
    return S.pageHead('پنل x-ui / 3x-ui', 'اتصال امن به پنل x-ui / 3x-ui، ساخت خودکار اینباند برای تونل‌های Xray و مدیریت اینباندها و کاربران.') +
      S.dryBanner() +
      '<div class="grid grid-2" style="align-items:start">' +
      settingsCard(data.settings) +
      '<div>' + xrayCard(data) + tunnelsCard(data.tunnels) +
      '<div class="card mt-20"><div class="card-title"><h3>ساخت خودکار اینباند چگونه کار می‌کند؟</h3></div>' +
      '<ol class="small" style="line-height:2;margin:0;padding-right:18px;color:#cbd5e1">' +
      '<li>آدرس، نام کاربری و رمز پنل x-ui / 3x-ui را وارد کنید و «تست اتصال» و سپس «ذخیره تنظیمات» را بزنید.</li>' +
      '<li>گزینه‌های «اتصال فعال» و «ساخت/یافتن خودکار» را روشن کنید.</li>' +
      '<li>یک تونل با موتور Xray بسازید و آن را راه‌اندازی کنید.</li>' +
      '<li>پنل ابتدا اینباند را با شناسه ذخیره‌شده، Tag یا Remark پیدا می‌کند؛ اگر نبود با پورت، UUID، کلیدهای Reality و تنظیمات XHTTP همان تونل و نام خودکار SpeedvpnNew (و در صورت تکراری بودن SpeedvpnNew2، SpeedvpnNew3، …) می‌سازد و کاربر را داخلش ثبت می‌کند. دامنه XHTTP هم در صورت خالی بودن به‌صورت خودکار تشخیص داده می‌شود.</li>' +
      '<li>Xray داخلی سرور خارج دیگر اجرا نمی‌شود (x-ui / 3x-ui خودش پورت را گوش می‌دهد) و تونل با برچسب «مدیریت x-ui / 3x-ui» نمایش داده می‌شود.</li>' +
      '<li>اگر اتصال به x-ui / 3x-ui برقرار نشود، هشدار نمایش داده می‌شود، خطا در فیلد <span class="mono">xui_last_error</span> می‌ماند و برای تونلی که هنوز مدیریت پنل نبوده Xray داخلی سرور خارج جایگزین می‌شود.</li>' +
      '</ol>' +
      '<div class="form-note mt-12">نکته: تنظیمات فایروال پورت اینباند باید در سرور خارج باز باشد؛ همچنین x-ui / 3x-ui باید روی همان سرور خارجی نصب باشد که نود پنل به آن اشاره می‌کند. این صفحه نوع پنل (x-ui ساخت alireza0 یا 3x-ui ساخت MHSanaei) را خودکار تشخیص می‌دهد و از API عمومی نسخه‌های 2.x و 3.x تا حد امکان استفاده می‌کند.</div>' +
      '</div></div>' +
      '</div>' +
      inboundsCard(data);
  }

  function formValues(form) {
    var fd = new FormData(form);
    var out = {};
    fd.forEach(function (v, k) { out[k] = typeof v === 'string' ? v : ''; });
    return out;
  }

  function settingsPayload(v) {
    return {
      url: String(v.url || '').trim(),
      username: String(v.username || '').trim(),
      password: String(v.password || ''),
      web_base_path: String(v.web_base_path || '').trim(),
      domain: String(v.domain || '').trim(),
      inbound_id: Number(v.inbound_id || 0) || 0,
      enabled: v.enabled === 'on' || v.enabled === true,
      auto_create: v.auto_create === 'on' || v.auto_create === true
    };
  }

  P.xui = {
    render: function (root) {
      var alive = true;
      var state = { settings: null, tunnels: [], inbounds: [], inboundsError: '', xray: null, xrayError: '' };

      function loadXray() {
        if (!state.settings || !state.settings.url || !state.settings.username || !state.settings.has_password) return Promise.resolve();
        return S.api('/xui/xray/versions').then(function (r) {
          state.xray = r || null;
          state.xrayError = '';
        }, function (e) {
          state.xray = null;
          state.xrayError = e.message || 'خطای ناشناخته';
        });
      }

      function load() {
        return Promise.all([
          S.api('/settings'),
          S.api('/tunnels')
        ]).then(function (res) {
          if (!alive) return;
          var st = (res[0] && res[0].settings) || {};
          state.settings = st.xui || {};
          state.tunnels = (res[1] && res[1].tunnels) || [];
          state.inbounds = [];
          state.inboundsError = '';
          state.xray = null;
          state.xrayError = '';
          if (state.settings.url && state.settings.username && state.settings.has_password) {
            return Promise.all([
              S.api('/xui/inbounds').then(function (r) {
                state.inbounds = (r && r.inbounds) || [];
              }, function (e) {
                state.inboundsError = e.message || 'خطای ناشناخته';
              }),
              loadXray()
            ]);
          }
        }).then(function () {
          if (!alive) return;
          root.innerHTML = pageHtml(state);
        });
      }

      function reloadInbounds() {
        if (!state.settings || !state.settings.url) return Promise.resolve();
        return S.api('/xui/inbounds').then(function (r) {
          state.inbounds = (r && r.inbounds) || [];
          state.inboundsError = '';
        }, function (e) {
          state.inbounds = [];
          state.inboundsError = e.message || 'خطای ناشناخته';
        });
      }

      root.onsubmit = function (ev) {
        var form = ev.target;
        if (!form) return;
        if (form.id === 'xui-settings-form') {
          ev.preventDefault();
          var err = document.getElementById('xui-settings-err');
          var btn = form.querySelector('button[type="submit"]');
          if (err) err.hidden = true;
          var payload = settingsPayload(formValues(form));
          if (!payload.url) { if (err) { err.textContent = 'آدرس پنل x-ui / 3x-ui را وارد کنید.'; err.hidden = false; } return; }
          S.busy(btn, true, 'در حال ذخیره…');
          S.api('/xui/settings', { method: 'PUT', body: payload }).then(function () {
            if (!alive) return;
            S.toast('تنظیمات x-ui / 3x-ui ذخیره شد.', 'ok');
            load();
          }, function (e) {
            if (!alive) return;
            S.busy(btn, false);
            if (err) { err.textContent = e.message || 'ذخیره تنظیمات x-ui / 3x-ui ناموفق بود'; err.hidden = false; }
          });
          return;
        }
        if (form.id === 'xui-build-form') {
          ev.preventDefault();
          var berr = document.getElementById('xui-build-err');
          var bbtn = form.querySelector('button[type="submit"]');
          if (berr) berr.hidden = true;
          var v = formValues(form);
          var build = {
            port: Number(v.port || 0),
            protocol: 'vless',
            remark: String(v.remark || '').trim(),
            tag: String(v.tag || '').trim(),
            email: String(v.email || '').trim(),
            sni: String(v.sni || '').trim(),
            dest: String(v.dest || '').trim(),
            private_key: String(v.private_key || '').trim(),
            short_id: String(v.short_id || '').trim(),
            xhttp: v.xhttp === 'on',
            path: String(v.path || '').trim(),
            mode: String(v.mode || 'stream-up')
          };
          if (!build.port || build.port < 1 || build.port > 65535) {
            if (berr) { berr.textContent = 'پورت اینباند باید بین ۱ تا ۶۵۵۳۵ باشد.'; berr.hidden = false; }
            return;
          }
          if (!build.remark || !build.sni || !build.private_key || !build.short_id) {
            if (berr) { berr.textContent = 'نام، دامنه SNI، کلید خصوصی Reality و Short ID الزامی هستند.'; berr.hidden = false; }
            return;
          }
          S.busy(bbtn, true, 'در حال ساخت…');
          S.api('/xui/inbounds', { method: 'POST', body: { build: build } }).then(function (r) {
            if (!alive) return;
            S.toast('اینباند #' + ((r && r.id) || '') + ' در x-ui / 3x-ui ساخته شد.', 'ok');
            reloadInbounds().then(function () {
              if (!alive) return;
              root.innerHTML = pageHtml(state);
            });
          }, function (e) {
            if (!alive) return;
            S.busy(bbtn, false);
            if (berr) { berr.textContent = e.message || 'ساخت اینباند ناموفق بود'; berr.hidden = false; }
          });
          return;
        }
        var clientForm = form.getAttribute && form.getAttribute('data-xui-client-form');
        if (clientForm) {
          ev.preventDefault();
          var cbtn = form.querySelector('button[type="submit"]');
          var cv = formValues(form);
          var email = String(cv.email || '').trim();
          if (!email) return;
          S.busy(cbtn, true, 'در حال افزودن…');
          S.api('/xui/inbounds/' + encodeURIComponent(clientForm) + '/clients', {
            method: 'POST',
            body: { email: email, flow: String(cv.flow || '') }
          }).then(function () {
            if (!alive) return;
            S.toast('کاربر به اینباند اضافه شد.', 'ok');
            reloadInbounds().then(function () {
              if (!alive) return;
              root.innerHTML = pageHtml(state);
            });
          }, function (e) {
            if (!alive) return;
            S.busy(cbtn, false);
            S.toast(e.message || 'افزودن کاربر ناموفق بود', 'err', 8000);
          });
          return;
        }
      };

      root.onclick = function (ev) {
        var t = ev.target;
        if (!t || !t.closest) return;
        var btn = t.closest('button');
        if (!btn) return;

        if (btn.id === 'xui-test-btn') {
          var form = document.getElementById('xui-settings-form');
          if (!form) return;
          var payload = settingsPayload(formValues(form));
          if (!payload.url) { S.toast('ابتدا آدرس پنل x-ui / 3x-ui را وارد کنید.', 'warn'); return; }
          var testErr = document.getElementById('xui-settings-err');
          if (testErr) testErr.hidden = true;
          S.busy(btn, true, 'در حال تست…');
          S.api('/xui/test', { method: 'POST', body: payload }).then(function (r) {
            if (!alive) return;
            S.busy(btn, false);
            S.toast((r && r.message) || 'اتصال به x-ui / 3x-ui برقرار است.', 'ok', 6500);
          }, function (e) {
            if (!alive) return;
            S.busy(btn, false);
            if (testErr) { testErr.textContent = e.message || 'تست اتصال به x-ui / 3x-ui ناموفق بود'; testErr.hidden = false; }
          });
          return;
        }
        if (btn.hasAttribute('data-xui-refresh')) {
          S.busy(btn, true, '');
          Promise.all([reloadInbounds(), loadXray()]).then(function () {
            if (!alive) return;
            root.innerHTML = pageHtml(state);
            S.toast('لیست اینباندها تازه‌سازی شد.', 'ok', 2200);
          }, function (e) {
            if (!alive) return;
            S.busy(btn, false);
            S.toast(e.message || 'تازه‌سازی ناموفق بود', 'err');
          });
          return;
        }
        if (btn.id === 'xui-xray-install') {
          var xrInfo = (state.xray && state.xray.xray) || {};
          var ver = xrInfo.latest || '';
          if (!ver) { S.toast('نسخه‌ای برای نصب مشخص نشد.', 'warn'); return; }
          S.confirmDlg({
            title: 'نصب/به‌روزرسانی Xray در پنل',
            message: 'نسخه ' + ver + ' از Xray-core روی پنل نصب شود؟ سرویس Xray پنل پس از نصب راه‌اندازی مجدد می‌شود و اتصال‌های فعال برای لحظه‌ای قطع می‌شوند.',
            ok: 'نصب Xray'
          }).then(function (ok) {
            if (!ok || !alive) return;
            S.busy(btn, true, 'در حال نصب Xray…');
            S.api('/xui/xray/install', { method: 'POST', body: { version: ver } }).then(function (r) {
              if (!alive) return;
              S.toast((r && r.message) || ('Xray ' + ver + ' نصب شد.'), 'ok', 6500);
              load();
            }, function (e) {
              if (!alive) return;
              S.busy(btn, false);
              S.toast(e.message || 'نصب Xray ناموفق بود', 'err', 9000);
            });
          });
          return;
        }
        if (btn.hasAttribute('data-xui-delete-inbound')) {
          var id = btn.getAttribute('data-xui-delete-inbound');
          var remark = btn.getAttribute('data-xui-remark') || id;
          S.confirmDlg({
            title: 'حذف اینباند از x-ui / 3x-ui',
            message: 'اینباند «' + remark + '» (# ' + id + ') از پنل x-ui / 3x-ui حذف شود؟ کاربران متصل به آن قطع می‌شوند و این عمل قابل بازگشت نیست.',
            ok: 'حذف اینباند', danger: true
          }).then(function (ok) {
            if (!ok || !alive) return;
            S.busy(btn, true, 'در حال حذف…');
            S.api('/xui/inbounds/' + encodeURIComponent(id), { method: 'DELETE' }).then(function () {
              if (!alive) return;
              S.toast('اینباند #' + id + ' حذف شد.', 'ok');
              reloadInbounds().then(function () {
                if (!alive) return;
                root.innerHTML = pageHtml(state);
              });
            }, function (e) {
              if (!alive) return;
              S.busy(btn, false);
              S.toast(e.message || 'حذف اینباند ناموفق بود', 'err', 8000);
            });
          });
          return;
        }
        if (btn.hasAttribute('data-xui-delete-client')) {
          var clientId = btn.getAttribute('data-xui-delete-client');
          var inbId = btn.getAttribute('data-xui-inbound');
          var email = btn.getAttribute('data-xui-email') || '';
          S.confirmDlg({
            title: 'حذف کاربر از اینباند',
            message: 'کاربر «' + (email || 'بدون نام') + '» از اینباند #' + inbId + ' حذف شود؟ اتصال فعلی این کاربر قطع می‌شود.',
            ok: 'حذف کاربر', danger: true
          }).then(function (ok) {
            if (!ok || !alive) return;
            S.busy(btn, true, 'در حال حذف…');
            S.api('/xui/inbounds/' + encodeURIComponent(inbId) + '/clients/' + encodeURIComponent(clientId), { method: 'DELETE' }).then(function () {
              if (!alive) return;
              S.toast('کاربر حذف شد.', 'ok');
              reloadInbounds().then(function () {
                if (!alive) return;
                root.innerHTML = pageHtml(state);
              });
            }, function (e) {
              if (!alive) return;
              S.busy(btn, false);
              S.toast(e.message || 'حذف کاربر ناموفق بود', 'err', 8000);
            });
          });
          return;
        }
        if (btn.hasAttribute('data-xui-ensure')) {
          var tid = btn.getAttribute('data-xui-ensure');
          S.busy(btn, true, 'در حال ساخت/یافتن…');
          S.api('/xui/ensure', { method: 'POST', body: { tunnel_id: tid } }).then(function (r) {
            if (!alive) return;
            var xr = (r && r.xui) || {};
            S.toast(xr.message || 'اینباند تونل در x-ui / 3x-ui آماده شد.', 'ok', 6500);
            load();
          }, function (e) {
            if (!alive) return;
            S.busy(btn, false);
            S.toast(e.message || 'ساخت/یافتن اینباند ناموفق بود', 'err', 9000);
          });
          return;
        }
      };

      root.innerHTML = S.loadingHtml();
      load().catch(function (e) {
        if (!alive) return;
        root.innerHTML = S.pageHead('پنل x-ui / 3x-ui', '') +
          S.errorBanner((e && e.message) || 'بارگذاری اطلاعات x-ui / 3x-ui ناموفق بود', 'xui-retry');
        var b = document.getElementById('xui-retry');
        if (b) b.addEventListener('click', function () { root.innerHTML = S.loadingHtml(); load(); });
      });
      S.currentRefresh = function () { return load(); };
      this.destroy = function () { alive = false; root.onsubmit = null; root.onclick = null; };
    }
  };
})();
