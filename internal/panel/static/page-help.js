/* Help / guide page */
(function () {
  'use strict';
  var S = window.SVP;
  var P = S.pages;

  function step(n, title, body) {
    return '<div class="help-step"><div class="help-step-no">' + S.fa(n) + '</div><div class="grow"><b>' + title + '</b><div class="help-step-body">' + body + '</div></div></div>';
  }

  function engineRows() {
    var list = [
      ['gre-frp', 'GRE + FRP', 'پرتکرارترین و پایدارترین حالت. frps روی سرور ایران و frpc روی سرور خارج اجرا می‌شود؛ پورت عمومی سرور ایران به سرویس مقصد روی سرور خارج (مثلاً 127.0.0.1:443) وصل می‌شود. TCP و UDP.', 'frps · frpc'],
      ['backhaul', 'Backhaul', 'تونل معکوس روی GRE با ترنسپورت‌های tcp، tcpmux، udp، ws، wss، wsmux و wssmux. برای ترنسپورت udp باید پروتکل تونل را هم udp بگذارید.', 'backhaul'],
      ['xray', 'Xray VLESS + Reality', 'Xray روی سرور خارج با VLESS Reality گوش می‌دهد و روی سرور ایران یک رله TCP به آن وصل می‌شود. با گزینهٔ «دانلود مستقیم» ترنسپورت XHTTP + REALITY می‌شود و دانلود کاربر مستقیم از IP عمومی سرور خارج می‌آید (لینک اصلی + لینک یدک از ایران). لینک vless:// خودکار ساخته می‌شود. فقط TCP.', 'xray (روی خارج)'],
      ['gre-link', 'GRE Link (ساده)', 'GRE خالص + رله TCP داخلی پنل. به هیچ باینری اضافه‌ای نیاز ندارد؛ برای سرویس‌هایی که خودتان روی سرور خارج (یا آی‌پی GRE آن) اجرا کرده‌اید مناسب است.', 'بدون باینری اضافه']
    ];
    return list.map(function (r) {
      var e = S.engineOf(r[0]);
      var ready = e ? (e.ready ? '<span class="badge ok">آماده</span>' : '<span class="badge warn">باینری نصب نیست</span>') : '';
      var protos = e && e.protocols ? e.protocols.map(function (p) { return '<span class="tag">' + S.esc(String(p).toUpperCase()) + '</span>'; }).join(' ') : '';
      return '<tr><td><b>' + S.esc(r[1]) + '</b><div class="mono small faint">' + S.esc(r[0]) + '</div></td>' +
        '<td>' + S.esc(r[2]) + '</td><td>' + protos + '</td><td class="mono small">' + S.esc(r[3]) + '</td><td>' + ready + '</td></tr>';
    }).join('');
  }

  function cliRows() {
    var rows = [
      ['راه‌اندازی اولیه', 'sudo speedvpntunell init --public-ip <IP-ایران> --panel-port 8080 --random-password'],
      ['اجرای پنل', 'sudo speedvpntunell serve'],
      ['نمایش آدرس پنل', 'sudo speedvpntunell show-panel-url'],
      ['وضعیت', 'sudo speedvpntunell status'],
      ['بازنشانی رمز مدیر', 'sudo speedvpntunell reset-password --random-password'],
      ['بکاپ', 'sudo speedvpntunell backup export --out /root/panel-backup.svpnbk'],
      ['بازگردانی بکاپ', 'sudo speedvpntunell backup import --in /root/panel-backup.svpnbk'],
      ['اجرای عامل (خارج)', 'sudo speedvpntunell agent --token <TOKEN> --node-id <ID> --node-name <NAME> --public-ip <IP-خارج> --listen :8443'],
      ['نسخه', 'speedvpntunell version']
    ];
    return rows.map(function (r) {
      return '<tr><td class="nowrap"><b>' + S.esc(r[0]) + '</b></td><td>' + S.codeBox(r[1], 'کپی') + '</td></tr>';
    }).join('');
  }

  function portRows() {
    var rows = [
      ['پورت پنل (پیش‌فرض 8080/TCP)', 'روی سرور ایران', 'دسترسی مدیر به پنل وب؛ بهتر است فقط از IP مدیر یا از طریق تونل باز شود.'],
      ['پورت عمومی تونل (مثلاً 443 یا 2096)', 'روی سرور ایران', 'ورودی کاربران/کلاینت‌ها؛ روی این پورت عمومی باز شود.'],
      ['پورت کنترل GRE (پیش‌فرض از 7100)', 'فقط بین دو سرور روی GRE', 'نیازی به باز کردن روی اینترنت عمومی نیست.'],
      ['پورت عامل (پیش‌فرض 8443/TCP)', 'روی سرور خارج', 'ارتباط HTTPS پنل ایران با عامل؛ فقط برای IP سرور ایران باز شود.'],
      ['پروتکل GRE (IP Protocol 47)', 'بین ایران و خارج', 'باید در فایروال/پنل ابری هر دو سرور مجاز باشد.'],
      ['پورت VLESS Xray (پیش‌فرض 10443)', 'روی سرور خارج (حالت عادی: فقط روی GRE)', 'در حالت عادی لازم نیست روی اینترنت عمومی خارج باز شود؛ رله از ایران وصل می‌شود.'],
      ['پورت Xray در حالت دانلود مستقیم (پیش‌فرض 10443/TCP)', 'روی سرور خارج (0.0.0.0) و قابل دسترس از اینترنت', 'XHTTP + REALITY هم برای رله ایران و هم برای دانلود مستقیم کاربران استفاده می‌شود؛ این پورت باید در فایروال محلی و ابری سرور خارج باز باشد. عامل در صورت وجود ufw/firewalld آن را خودکار باز می‌کند. اگر این پورت اشغال باشد، عامل خودکار پورت آزاد دیگری (اول از 10443 تا 10463) انتخاب می‌کند، پنل آن را ذخیره و رله و لینک‌ها را با پورت جدید به‌روزرسانی می‌کند؛ پورت جدید هم باید در فایروال ابری باز باشد.']
    ];
    return rows.map(function (r) {
      return '<tr><td><b>' + S.esc(r[0]) + '</b></td><td>' + S.esc(r[1]) + '</td><td>' + S.esc(r[2]) + '</td></tr>';
    }).join('');
  }

  function faq() {
    var items = [
      ['تونل ساخته شد ولی وضعیت «ناقص / هشدار» یا «خطا» است', 'از بخش «گزارش‌ها → فایل‌های لاگ موتورها» لاگ frps/frpc/backhaul/xray را ببینید. معمولاً یکی از این موارد است: باینری روی سرور مربوطه نصب نیست (بخش «عیب‌یابی سیستم» را ببینید)، پورت عمومی یا کنترل تکراری است، GRE به دلیل بسته بودن پروتکل ۴۷ برقرار نمی‌شود، یا عامل سرور خارج آفلاین است. سپس «اعمال مجدد» یا «ری‌استارت» را بزنید.'],
      ['سرور خارجی آفلاین است', 'روی سرور خارجی وضعیت سرویس را با systemctl status speedvpntunell-agent بررسی کنید، پورت 8443 و توکن را با دستور نصب عامل مقایسه کنید و مطمئن شوید فایروال سرور خارج پورت عامل را برای IP سرور ایران باز کرده است. سپس «بررسی اتصال» را بزنید.'],
      ['کاربران به پورت تونل وصل نمی‌شوند', '۱) پورت عمومی را روی فایروال سرور ایران باز کنید. ۲) مطمئن شوید سرویس مقصد روی سرور خارج واقعاً روی target_host:target_port گوش می‌دهد (با «تست مسیر» از سرور خارج امتحان کنید؛ یا 127.0.0.1:پورت مقصد را تست کنید). ۳) اگر سرویس فقط روی 127.0.0.1 گوش می‌دهد، در gre-frp مقدار target_host را 127.0.0.1 بگذارید؛ در backhaul و gre-link باید سرویس روی 0.0.0.0 یا آی‌پی GRE گوش دهد یا target_host را 127.0.0.1 بگذارید.'],
      ['صفحهٔ «تونل‌ها» باز می‌شود ولی به داشبورد برمی‌گردد', 'معمولاً فایل قدیمی یا ناقص جاوااسکریپت در کش مرورگر مانده است. از نسخهٔ v0.2.8 آدرس فایل‌های استاتیک نسخه‌دار شده و پاسخ‌ها no-cache هستند؛ اگر فایل صفحه بارگذاری نشود، پیام خطای روشن با دکمهٔ «بارگذاری مجدد» نمایش داده می‌شود. یک‌بار صفحه را با Ctrl+F5 کامل رفرش کنید و مطمئن شوید پنل به آخرین نسخه به‌روزرسانی شده است.'],
      ['لینک VLESS کار نمی‌کند', 'مطمئن شوید پورت VLESS (پیش‌فرض 10443) با هیچ پورت دیگری تداخل ندارد و Xray روی سرور خارج اجرا شده است. SNI باید دامنه‌ای باشد که واقعاً TLS 1.3 و HTTP/2 دارد (مثل www.cloudflare.com). پورت عمومی تونل باید روی فایروال ایران باز باشد. اگر لینک با IP سرور خارج کار می‌کند ولی از ایران خطای REALITY («received real certificate») می‌دهد، پورت عمومی روی سرور ایران احتمالاً توسط سرویس قدیمی Xray/x-ui اشغال است؛ با `ss -ltnp | grep :<port>` بررسی کنید، سرویس اشغال‌کننده را متوقف کنید یا پورت عمومی را عوض کنید و دوباره اعمال کنید. کلاینت باید Reality را با public key و short id لینک پشتیبانی کند. در حالت «دانلود مستقیم»، علاوه بر این موارد پورت Xray روی سرور خارج باید در فایروال محلی و ابری باز باشد و کلاینت باید از لینک XHTTP و پارامتر `extra` (شامل `downloadSettings`) پشتیبانی کند؛ در صورت مشکل «لینک یدک» را امتحان کنید.'],
      ['تونل GRE + FRP فعال است ولی سرویس جواب نمی‌دهد', 'از نسخهٔ v0.2.8 وضعیت FRP فقط اجرا بودن frps/frpc را بررسی نمی‌کند: باز شدن پورت عمومی روی سرور ایران و در دسترس بودن سرویس مقصد (target_host:target_port) روی سرور خارج هم بررسی می‌شود. مطمئن شوید سرویس مقصد واقعاً روی همان آدرس و پورت گوش می‌دهد (اگر روی 127.0.0.1 است target_host را 127.0.0.1 بگذارید)، پورت عمومی روی فایروال ایران باز است و لاگ‌های frps/frpc را در بخش گزارش‌ها بررسی کنید.'],
      ['هشدار زرد نبودن Xray روی سرور ایران', 'باینری xray فقط روی سرور خارج (یا سرور پنل x-ui/3x-ui) لازم است؛ روی سرور ایران موتور Xray فقط یک رلهٔ TCP سبک اجرا می‌کند. از نسخهٔ v0.2.8 هشدار نبودن xray و frpc روی سرور ایران نمایش داده نمی‌شود.'],
      ['دانلود مستقیم چیست و چه تفاوتی دارد؟', 'در Xray با فعال بودن «دانلود مستقیم»، ترنسپورت از TCP + Vision به XHTTP + REALITY تغییر می‌کند. آپلود کاربر از ایران و روی تونل GRE به سرور خارج می‌رود، اما دانلود کاربر مستقیماً از IP عمومی سرور خارج روی همان پورت Xray (پیش‌فرض 10443) می‌آید و از تونل ایران عبور نمی‌کند. مزیت آن کم شدن بار دانلود روی ایران است؛ در عوض IP و پورت سرور خارج برای کاربر قابل مشاهده است و آن پورت باید از اینترنت باز باشد. پنل برای هر تونل دو لینک می‌سازد: «لینک اصلی — دانلود مستقیم» و «لینک یدک — عبور کامل از ایران». در این حالت Flow غیرفعال است و مقدارش در کانفیگ/لینک نوشته نمی‌شود.'],
      ['چرا گزینهٔ «دانلود مستقیم» در تونل GRE + FRP، Backhaul یا GRE Link دیده نمی‌شود یا غیرفعال است؟', 'دانلود مستقیم فقط برای موتور Xray (VLESS + REALITY) و بر پایهٔ XHTTP + REALITY با downloadSettings است؛ تونل‌های GRE + FRP، Backhaul و GRE Link پورت را کامل از ایران عبور می‌دهند و کانفیگ کلاینتی نمی‌سازند. موتور تونل پس از ساخت قابل تغییر نیست؛ اگر تونل فعلی Xray نیست، یک تونل جدید با موتور Xray بسازید و در فرم آن گزینهٔ «دانلود مستقیم» را فعال کنید. در فرم تونل‌های غیر Xray این گزینه غیرفعال و همراه با دکمهٔ ساخت تونل Xray نمایش داده می‌شود.'],
      ['بعد از ری‌استارت سرور تونل‌ها بالا نمی‌آیند', 'گزینه «راه‌اندازی خودکار» تونل باید فعال باشد و سرویس systemd پنل (speedvpntunell) هم فعال باشد. لاگ سرویس را با journalctl -u speedvpntunell -n 100 ببینید.'],
      ['رمز عبور را فراموش کردم', 'روی سرور ایران دستور sudo speedvpntunell reset-password --random-password را اجرا کنید. اگر تأیید دو مرحله‌ای فعال بوده و دسترسی به اپلیکیشن ندارید، فایل تنظیمات را از پشتیبان برگردانید یا از بکاپ استفاده کنید.'],
      ['می‌خواهم تنظیمات را به سرور دیگری منتقل کنم', 'از بخش «بکاپ و بازیابی» فایل .svpnbk بگیرید، پنل را روی سرور جدید نصب کنید و همان فایل را با رمز آن بازگردانی کنید. توجه کنید که آی‌پی عمومی سرور ایران در تنظیمات باید به‌روز شود.']
    ];
    return items.map(function (it) {
      return '<details class="acc"><summary>' + S.esc(it[0]) + '</summary><div class="acc-body">' + S.esc(it[1]) + '</div></details>';
    }).join('');
  }

  P.help = {
    render: function (root) {
      var install = (S.state.overview && S.state.overview.panel && '') || '';
      var repo = 'https://github.com/behnammasoomi/speedvpntunell';
      var installUrl = repo + '/raw/main/scripts/install.sh';
      var installCmd = 'curl -fsSL ' + installUrl + ' | sudo bash';
      var hubCmd = 'curl -fsSL ' + installUrl + ' | sudo bash -s -- hub --public-ip <IP-سرور-ایران> --panel-port 8080';
      var agentHint = 'curl -fsSL ' + installUrl + ' | sudo bash -s -- agent --token <TOKEN> --node-id <ID> --node-name <NAME> --public-ip <IP-خارج>';

      root.innerHTML = S.pageHead('راهنما', 'راهنمای کامل نصب، معماری، موتورها، پورت‌ها و رفع اشکال',
        '<a class="btn btn-ghost btn-sm" href="' + S.esc(repo) + '" target="_blank" rel="noopener noreferrer">مخزن گیت‌هاب</a>') +

        '<div class="card">' +
        '<div class="card-title"><h3>معماری در یک نگاه</h3><span class="hint">جریان ترافیک کاربر</span></div>' +
        '<div class="flow">' +
        '<div class="flow-node accent"><span class="t">کاربر / کلاینت</span><span class="v">اتصال به پورت عمومی</span><span class="s">آی‌پی سرور ایران</span></div>' +
        '<div class="flow-arrow">⇄</div>' +
        '<div class="flow-node"><span class="t">سرور ایران (Hub)</span><span class="v">پنل + موتور تونل</span><span class="s">frps / Backhaul server / رله TCP</span></div>' +
        '<div class="flow-arrow">⇄</div>' +
        '<div class="flow-node"><span class="t">لینک GRE</span><span class="v">10.210.x.y/30</span><span class="s">تونل خصوصی بین دو سرور</span></div>' +
        '<div class="flow-arrow">⇄</div>' +
        '<div class="flow-node"><span class="t">سرور خارج (Node)</span><span class="v">عامل + موتور تونل</span><span class="s">frpc / Backhaul client / Xray VLESS</span></div>' +
        '<div class="flow-arrow">⇄</div>' +
        '<div class="flow-node"><span class="t">مقصد / اینترنت</span><span class="v">سرویس خروجی</span><span class="s">مقصد آپلود • منبع دانلود</span></div>' +
        '</div>' +
        '<div class="form-note mt-12">در معماری GRE+FRP کاربر فقط به سرور ایران وصل می‌شود: آپلود کاربر از ایران از روی لینک GRE به سرور خارج و اینترنت می‌رود و دانلود کاربر از اینترنت/سرویس مقصد از همان مسیر به ایران و سپس به کاربر برمی‌گردد. پنل فقط روی سرور ایران اجرا می‌شود و از طریق یک عامل (Agent) HTTPS روی هر سرور خارج، تونل‌ها را کنترل می‌کند.</div>' +
        '<div class="form-note mt-8">در Xray با گزینهٔ «دانلود مستقیم» (XHTTP + REALITY) آپلود کاربر از ایران و روی تونل GRE می‌رود اما دانلود کاربر مستقیم از IP عمومی سرور خارج می‌آید و از ایران عبور نمی‌کند؛ برای همین پورت Xray روی سرور خارج باید از اینترنت باز باشد و یک «لینک یدک» که هر دو مسیر را از ایران می‌برد هم ساخته می‌شود.</div>' +
        '</div>' +

        '<div class="card mt-20">' +
        '<div class="card-title"><h3>نصب سریع (روی سرور ایران)</h3><span class="hint">لینوکس Ubuntu/Debian یا Rocky/Alma با دسترسی root</span></div>' +
        '<div class="label">دستور نصب یک‌خطی</div>' + S.codeBox(installCmd, 'کپی دستور نصب') +
        '<div class="label mt-16">یا نصب و راه‌اندازی مستقیم پنل مرکزی با آی‌پی عمومی</div>' + S.codeBox(hubCmd, 'کپی') +
        '<div class="help-steps mt-16">' +
        step(1, 'اجرای نصب‌کننده روی سرور ایران', 'نصب‌کننده باینری <span class="mono">/usr/local/bin/speedvpntunell</span>، ابزارهای موردنیاز (frps/frpc/backhaul/xray)، سرویس systemd و قواعد فایروال/فورواردینگ را آماده می‌کند. سپس با <span class="mono">sudo speedvpntunell init</span> حساب مدیر ساخته می‌شود و نام کاربری و رمز عبور در فایل <span class="mono">/etc/speedvpntunell/initial-credentials.txt</span> ذخیره می‌گردد.') +
        step(2, 'ورود به پنل', 'آدرس پنل را از خروجی نصب (یا با <span class="mono">sudo speedvpntunell show-panel-url</span>) بردارید و وارد شوید. از بخش «تنظیمات» آی‌پی عمومی سرور ایران را بررسی کنید و رمز عبور را از «حساب کاربری» عوض کنید.') +
        step(3, 'افزودن سرور خارجی', 'در بخش «سرورهای خارجی» روی «افزودن سرور خارجی» بزنید و نام، آی‌پی عمومی و (در صورت تمایل) منطقه را وارد کنید. پنل یک توکن و دستور نصب یک‌خطی عامل می‌سازد.') +
        step(4, 'نصب عامل روی سرور خارجی', 'دستور ساخته‌شده (شبیه دستور زیر) را روی سرور خارجی با کاربر root اجرا کنید:' + S.codeBox(agentHint, 'کپی نمونه') + 'عامل روی پورت <span class="mono">8443/TCP</span> با TLS گوش می‌دهد. مطمئن شوید پورت عامل و پروتکل GRE (شماره ۴۷) در فایروال هر دو سرور باز است.') +
        step(5, 'ساخت تونل', 'در بخش «تونل‌ها» یک تونل جدید بسازید: سرور خارجی را انتخاب کنید، موتور (مثلاً GRE + FRP) و پورت عمومی روی سرور ایران (مثلاً 443 یا 2096) و پورت سرویس مقصد روی سرور خارج (مثلاً 443) را وارد کنید. تونل بلافاصله روی هر دو سرور اعمال می‌شود.') +
        step(6, 'اتصال کاربران', 'کاربران کافی است به <span class="mono">IP-ایران:پورت-عمومی</span> وصل شوند (یا در حالت Xray از لینک VLESS استفاده کنند). برای اطمینان از عملکرد، از صفحه «تست مسیر» و «گزارش‌ها» کمک بگیرید.') +
        '</div>' +
        '</div>' +

        '<div class="card mt-20">' +
        '<div class="card-title"><h3>موتورهای تونل</h3><span class="hint">وضعیت آمادگی روی همین سرور</span></div>' +
        '<div class="table-wrap"><table><thead><tr><th>موتور</th><th>توضیح</th><th>پروتکل</th><th>نیازمند</th><th>وضعیت</th></tr></thead><tbody>' + engineRows() + '</tbody></table></div>' +
        '</div>' +

        '<div class="card mt-20">' +
        '<div class="card-title"><h3>پورت‌ها و فایروال</h3></div>' +
        '<div class="table-wrap"><table><thead><tr><th>پورت / پروتکل</th><th>محل</th><th>توضیح</th></tr></thead><tbody>' + portRows() + '</tbody></table></div>' +
        '<div class="form-note mt-12">فعال‌سازی فورواردینگ و بارگذاری ماژول GRE توسط نصب‌کننده انجام می‌شود؛ در صورت مدیریت سرور با پنل ابری (مثل Hetzner، Oracle، AWS) قواعد فایروال ابری را هم جداگانه تنظیم کنید (IP Protocol 47 برای GRE، UDP 500/4500 و ESP در صورت نیاز، و پورت‌های عمومی تونل).</div>' +
        '</div>' +

        '<div class="card mt-20">' +
        '<div class="card-title"><h3>خط فرمان (CLI)</h3><span class="hint">روی سرور ایران</span></div>' +
        '<div class="table-wrap"><table><thead><tr><th>کار</th><th>دستور</th></tr></thead><tbody>' + cliRows() + '</tbody></table></div>' +
        '<div class="form-note mt-12">برای دیدن همه گزینه‌های هر دستور از <span class="mono">speedvpntunell &lt;دستور&gt; --help</span> استفاده کنید. پوشه داده پیش‌فرض <span class="mono">/etc/speedvpntunell</span> است و با <span class="mono">--data-dir</span> قابل تغییر است.</div>' +
        '</div>' +

        '<div class="card mt-20">' +
        '<div class="card-title"><h3>پرسش‌های متداول و رفع اشکال</h3></div>' +
        faq() +
        '</div>' +

        '<div class="card mt-20">' +
        '<div class="card-title"><h3>نکات امنیتی</h3></div>' +
        '<ul class="help-list">' +
        '<li>رمز عبور قوی (حداقل ۱۰ کاراکتر) برای مدیر انتخاب کنید و در صورت امکان تأیید دو مرحله‌ای (TOTP) را از بخش «حساب کاربری» فعال کنید.</li>' +
        '<li>دسترسی به پورت پنل را در فایروال محدود کنید (مثلاً فقط از IP خودتان یا از طریق تونل/VPN).</li>' +
        '<li>ارتباط پنل با عامل‌ها با TLS و توکن اختصاصی هر نود محافظت می‌شود؛ توکن‌ها را در جای امن نگه دارید و پس از نشت احتمالی، سرور خارجی را ویرایش و دستور نصب عامل را دوباره اجرا کنید.</li>' +
        '<li>بکاپ‌ها با AES-256-GCM و کلید مشتق‌شده از رمز عبور رمزنگاری می‌شوند؛ رمز بکاپ را جدا از فایل آن نگه دارید.</li>' +
        '<li>این پروژه متن‌باز است؛ کد را می‌توانید بررسی، ممیزی و شخصی‌سازی کنید.</li>' +
        '</ul>' +
        '</div>';
    }
  };
})();
