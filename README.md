<div dir="rtl" align="right">

# SpeedVPN Tunnel Panel

**پنل مدیریت تونل و تانل سرور ایران به سرور خارجی** — یک برنامهٔ مستقل، متن‌باز و تک‌فایلی (Go) برای اینکه کاربران از طریق سرور ایران (ورودی) به سرورهای خارجی (خروجی) متصل شوند.

- پنل وب فارسی و راست‌به‌چپ (RTL) بدون هیچ CDN یا وابستگی خارجی
- یک باینری واحد با CLI کامل، عامل (Agent) سبک برای سرورهای خارجی و نصب‌کنندهٔ systemd
- موتورهای تونل: **GRE + FRP**، **GRE + Backhaul**، **Xray VLESS Reality** و **GRE Link (رله TCP داخلی)**
- فقط با کتابخانهٔ استاندارد Go ساخته شده؛ لایسنس MIT

> ⚠️ استفاده از این پروژه برای دور زدن قوانین محلی بر عهدهٔ خود شماست. این ابزار فقط یک لایهٔ انتقال/تونل عمومی است و هیچ سروری را به‌صورت پیش‌فرض در اختیار شما قرار نمی‌دهد.

---

## فهرست

- [نگاه کلی و جریان ترافیک](#نگاه-کلی-و-جریان-ترافیک)
- [قابلیت‌ها](#قابلیتها)
- [موتورهای تونل](#موتورهای-تونل)
- [پیش‌نیازها](#پیشنیازها)
- [نصب سریع (یک‌خطی)](#نصب-سریع-یکخطی)
- [فعال‌سازی و اولین تونل](#فعالسازی-و-اولین-تونل)
- [پورت‌ها و فایروال](#پورتها-و-فایروال)
- [خط فرمان (CLI)](#خط-فرمان-cli)
- [بکاپ و بازیابی](#بکاپ-و-بازیابی)
- [امنیت](#امنیت)
- [عیب‌یابی](#عیبیابی)
- [ساخت از سورس](#ساخت-از-سورس)
- [ساختار پروژه](#ساختار-پروژه)
- [مستندات بیشتر](#مستندات-بیشتر)
- [مشارکت و لایسنس](#مشارکت-و-لایسنس)

---

## نگاه کلی و جریان ترافیک

سرمایه‌گذاری روی **یک سرور ایران** (Hub) و **یک یا چند سرور خارجی** (Node) انجام می‌شود. کاربران فقط به سرور ایران وصل می‌شوند و سرور ایران ترافیک را از روی تونل GRE به سرور خارجی می‌فرستد تا از آنجا به اینترنت/سرویس مقصد برسد:

```
کاربر ──► IP عمومی سرور ایران : پورت عمومی تونل
               │
               │  (تونل GRE روی IP پروتکل 47 بین دو سرور)
               ▼
        سرور خارجی (Node) ──► سرویس مقصد (مثلاً 127.0.0.1:22 یا هر مقصد دیگر)
```

- **سرور ایران (Hub):** پنل وب، پایگاه‌دادهٔ JSON، تخصیص GRE/پورت، اجرای `frps`/سرور Backhaul یا رلهٔ TCP برای Xray و GRE Link.
- **سرور خارجی (Node):** سرویس `speedvpntunell agent` روی TLS (گواهی self-signed) با توکن Bearer؛ اجرای `frpc`/کلاینت Backhaul یا `xray` و اعمال تنظیمات تونل.

مستندات کامل معماری: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)

---

## قابلیت‌ها

- **پنل وب فارسی RTL** با صفحات داشبورد، تونل‌ها، سرورهای خارجی، تست مسیر، بکاپ و بازیابی، گزارش‌ها و لاگ‌ها، تنظیمات، حساب کاربری، عیب‌یابی سیستم و راهنما.
- **چند سرور خارجی** با مدیریت کامل (افزودن، ویرایش، حذف همراه با بررسی وابستگی تونل‌ها، بررسی اتصال و تولید دستور نصب عامل).
- **تخصیص خودکار** زیرشبکهٔ GRE (`/30` از `10.210.x.y`)، پورت کنترل (از `7100`) و بررسی تداخل پورت‌ها با پورت پنل/عامل و سایر تونل‌ها.
- **پایش سلامت** تونل‌ها، وضعیت نودها، متریک‌های سیستم (CPU/حافظه/دیسک/شبکه) و **ری‌استارت خودکار** تونل‌های خراب یا آفلاین. ترافیک کارت شبکهٔ سرور ایران و سرورهای خارجی (دریافت = RX و ارسال = TX) به‌صورت زنده و کل از زمان روشن شدن سرور نمایش داده می‌شود و ترافیک عبوری کاربران از تونل‌ها (دانلود = بازگشت از سرور خارج به ایران، آپلود = ارسال از ایران به سرور خارج) جداگانه از شمارندهٔ GRE سمت ایران در داشبورد و کارت هر تونل می‌آید؛ این آمار فقط از شمارنده‌های محلی `/proc/net/dev` خوانده می‌شود و هیچ پورت، پروب یا اتصال شبکه‌ای جدیدی ایجاد نمی‌کند.
- **تست مسیر** (latency/jitter/packet loss) از سرور ایران و از سرور خارجی به یک مقصد و پورت مشخص.
- **بکاپ رمزنگاری‌شده** (AES-256-GCM با PBKDF2) از کل تنظیمات و بازیابی با ساخت خودکار بکاپ ایمنی.
- **احراز هویت قوی:** PBKDF2 برای رمز عبور، نشست امضاشده (HMAC) با قابلیت ابطال، محافظت CSRF، بررسی Same-Origin، محدودیت نرخ ورود و **تأیید دو مرحله‌ای TOTP**.
- **اعلان‌ها** از طریق تلگرام (Bot) و وب‌هوک (JSON).
- **نصب‌کنندهٔ systemd** با حالت‌های `hub`، `agent`، `update` و `uninstall`؛ آماده‌سازی `sysctl` و ماژول GRE و باز کردن پورت‌ها روی ufw/firewalld.
- **حالت آزمایشی (`--dry-run`)** برای اجرای پنل روی هر سیستم‌عامل بدون اعمال واقعی دستورات شبکه/موتورها (مناسب توسعه و تست UI).

---

## موتورهای تونل

| موتور | مناسب برای | پروتکل | توضیح کوتاه |
|---|---|---|---|
| `gre-frp` | SSH، پنل، بازی، سرویس‌های TCP/UDP | TCP / UDP | GRE + FRP: `frps` روی ایران و `frpc` روی خارج؛ پورت عمومی روی ایران به سرویس محلی سرور خارج متصل می‌شود. موتور پیشنهادی و پرکاربرد. |
| `backhaul` | تونل‌های سریع با ترنسپورت متنوع | TCP / UDP | GRE + Backhaul؛ ترنسپورت‌های `tcp`، `tcpmux`، `udp`، `ws`، `wss`، `wsmux`، `wssmux`. برای `udp` باید پروتکل تونل هم `udp` باشد. |
| `xray` | کلاینت‌های VLESS Reality | TCP | رلهٔ TCP روی ایران → VLESS Reality روی نود خارج (پیش‌فرض پورت داخلی `10443`). لینک `vless://` در پنل ساخته می‌شود. |
| `gre-link` | تونل خالص GRE + رلهٔ TCP داخلی | TCP | بدون نیاز به باینری اضافه؛ رلهٔ TCP داخل خود پنل روی سرور ایران. |

جزئیات کانفیگ‌ها و نکات هر موتور: [docs/ENGINES.md](docs/ENGINES.md)

---

## پیش‌نیازها

- **دو سرور لینوکسی** (Ubuntu 22.04/24.04، Debian 12، Rocky/Alma 9 و مشابه) با دسترسی `root`/`sudo` و **systemd**:
  - یکی با IP عمومی به‌عنوان سرور ایران (Hub)
  - یکی (یا چند تا) با IP عمومی به‌عنوان سرور خارجی (Node)
- معماری `amd64` یا `arm64`.
- **پروتکل GRE (IP Protocol 47)** باید بین IP دو سرور در فایروال/پنل ابری هر دو طرف مجاز باشد (معمولاً در پنل‌های ابری از بخش Security Group / Firewall باید اضافه شود).
- دسترسی خروجی به GitHub روی سرورها (برای دانلود باینری و موتورها) یا آینهٔ داخلی با متغیرهای `SVP_BINARY_URL` / `SVP_REPO_SLUG`.
- `curl`، `tar`، `unzip` (نصب‌کننده در صورت نیاز تلاش به نصبشان می‌کند) و یکی از `apt`/`dnf`/`yum`/`apk`.

---

## نصب سریع (یک‌خطی)

### ۱) نصب پنل روی سرور ایران (Hub)

روی سرور ایران این دستور را اجرا کنید (نیازی به ویرایش دستور یا نوشتن IP نیست):

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh | sudo bash -s -- hub --panel-port 8080 --random-password
```

نصب‌کننده IP عمومی سرور را خودکار تشخیص می‌دهد و در ترمینال از شما می‌پرسد: با زدن **Enter** همان IP شناسایی‌شده ثبت می‌شود و اگر IP دیگری مدنظر دارید (مثلاً سرور پشت NAT است) آن را تایپ می‌کنید. در اجرای بدون ترمینال (غیرتعاملی) همان IP شناسایی‌شده بدون پرسش استفاده می‌شود. اگر از قبل می‌دانید کدام IP را می‌خواهید، می‌توانید `--public-ip 203.0.113.10` را هم اضافه کنید تا پرسشی پرسیده نشود (این مقدار بعداً از بخش «تنظیمات» پنل هم قابل تغییر است).

> همهٔ پیام‌ها و پرسش‌های ترمینال نصب‌کننده و دستورهای CLI **انگلیسی** است تا خروجی در هر ترمینالی یکدست بماند؛ فقط رابط وب پنل فارسی و RTL است. در صورت شکست شروع سرویس، نصب‌کننده خودش `systemctl status` و ۴۰ خط آخر لاگ (`journalctl`) را چاپ می‌کند.

> ⚠️ در دستورهای این راهنما هرگز علامت‌های `<>` را تایپ نکنید؛ در Bash علامت `<` به معنی تغییر مسیر ورودی است و خطای `No such file or directory` می‌دهد. اگر IP را دستی می‌نویسید، فقط خود IP را بنویسید؛ مثلاً `--public-ip 203.0.113.10`.

این دستور به‌صورت خودکار:

1. آخرین نسخهٔ باینری `speedvpntunell` را از GitHub Release دانلود و در `/usr/local/bin/speedvpntunell` نصب می‌کند.
2. موتورهای لازم را نصب می‌کند: `frps` و `frpc` (FRP) و `backhaul` (روی سرور خارجی `xray` هم نصب می‌شود).
3. فایل‌های `/etc/sysctl.d/99-speedvpntunell.conf` (فعال‌سازی `ip_forward`) و `/etc/modules-load.d/speedvpntunell.conf` (ماژول‌های `ip_gre` و `gre`) را می‌سازد.
4. پنل را با دستور `speedvpntunell init` راه‌اندازی اولیه می‌کند (ساخت حساب مدیر؛ چون `--random-password` داده شده رمز قوی تصادفی ساخته و در `/etc/speedvpntunell/initial-credentials.txt` ذخیره می‌شود).
5. سرویس systemd با نام `speedvpntunell.service` را می‌سازد، فعال و اجرا می‌کند.
6. پورت پنل (`8080/tcp`) را روی ufw/firewalld باز می‌کند (و در صورت وجود firewalld پروتکل GRE را مجاز می‌کند).

سپس آدرس پنل و اطلاعات ورود را ببینید:

```bash
sudo speedvpntunell show-panel-url
sudo cat /etc/speedvpntunell/initial-credentials.txt
```

آدرس پنل به‌صورت پیش‌فرض: `http://IRAN_SERVER_IP:8080/panel/`

گزینه‌های پرکاربرد حالت `hub`:

| گزینه | پیش‌فرض | توضیح |
|---|---|---|
| `--public-ip IP` | تشخیص خودکار + پرسش تأیید | آی‌پی عمومی سرور ایران؛ اگر ندهید خودکار تشخیص داده می‌شود و در ترمینال تأیید می‌گیرید |
| `--panel-port PORT` | `8080` | پورت وب پنل |
| `--panel-path PATH` | `panel` | مسیر URL پنل (حداقل ۴ کاراکتر `a-z0-9_-`) |
| `--listen ADDR` | `0.0.0.0` | آدرس شنود پنل |
| `--agent-port PORT` | `8443` | پورت پیش‌فرض پیشنهادی برای عامل روی سرورهای خارجی |
| `--admin-user USER` | `admin` | نام کاربری مدیر |
| `--password PASS` | ساخت تصادفی | رمز عبور مدیر (حداقل ۱۰ کاراکتر) |
| `--random-password` | پیش‌فرض | ساخت رمز تصادفی قوی |
| `--data-dir DIR` | `/etc/speedvpntunell` | پوشهٔ داده (پیکربندی‌ها، لاگ‌ها، بکاپ‌ها) |
| `--no-init` | — | فقط نصب سرویس؛ بدون اجرای `init` (سپس از صفحهٔ `/setup` یا `init` دستی استفاده کنید) |
| `--no-engines` | — | نصب نکردن باینری‌های موتورها |
| `--force-engines` | — | دانلود مجدد موتورها حتی اگر موجود باشند |
| `--dry-run` | — | حالت آزمایشی |

> اگر `init` را با `--password` اجرا نکرده باشید، رمز تصادفی در `initial-credentials.txt` نوشته می‌شود؛ پس از اولین ورود آن را از بخش «حساب کاربری» تغییر دهید و فایل را حذف کنید. برای تغییر رمز از CLI: `sudo speedvpntunell reset-password --random-password` یا `sudo speedvpntunell reset-password --password 'NewStrongPass'`.

### ۲) نصب عامل روی سرور خارجی (Node)

**روش اول (تعاملی، بدون ویرایش دستور):** روی سرور خارجی این دستور را اجرا کنید و نصب‌کننده موارد لازم را از شما می‌پرسد (توکن عامل، شناسه و نام نود، آدرس پنل مرکزی) و IP عمومی را خودکار تشخیص داده و برای تأیید نشان می‌دهد:

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh | sudo bash -s -- agent
```

**روش دوم (توصیه‌شده):** در پنل به بخش **«سرورهای خارجی»** بروید، روی «افزودن سرور خارجی» بزنید، نام و IP عمومی سرور خارجی را وارد کنید و سپس دکمهٔ **«دستور نصب عامل»** را کپی کرده و روی سرور خارجی با `sudo` اجرا کنید. پنل همهٔ مقادیر (توکن، شناسه نود، نام، IP عمومی و آدرس هاب) را داخل دستور قرار می‌دهد، بنابراین نصب‌کننده هیچ سؤالی نمی‌پرسد. شکل این دستور:

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh | sudo bash -s -- agent --token 'AGENT_TOKEN' --node-id 'NODE_ID' --node-name 'NODE_NAME' --public-ip FOREIGN_SERVER_IP --listen :8443 --hub-url 'http://IRAN_SERVER_IP:8080/panel/'
```

> مقادیر `AGENT_TOKEN`، `NODE_ID`، `NODE_NAME`، `FOREIGN_SERVER_IP` و `IRAN_SERVER_IP` جای‌نگهدار هستند (بدون `<>`)؛ دکمهٔ «دستور نصب عامل» در پنل همان دستور را با مقادیر واقعی می‌سازد. در روش تعاملی، توکن را از همان بخش پنل کپی کنید و IP عمومی سرور خارجی هم خودکار تشخیص داده می‌شود.

نصب‌کننده در حالت `agent`:

1. باینری `speedvpntunell` را نصب می‌کند.
2. موتورهای لازم برای سمت خارج را نصب می‌کند: `frpc` (FRP)، `backhaul` و `xray`.
3. `sysctl` و ماژول GRE را تنظیم می‌کند.
4. تنظیمات عامل را با `speedvpntunell agent --save-only ...` در پوشهٔ داده ذخیره می‌کند.
5. سرویس `speedvpntunell-agent.service` را می‌سازد و اجرا می‌کند (عامل روی `:8443` با TLS self-signed گوش می‌دهد).
6. پورت عامل را روی فایروال محلی باز می‌کند.

> **پیشنهاد امنیتی:** پورت عامل (مثلاً `8443/tcp`) را در فایروال ابری فقط برای IP سرور ایران باز بگذارید. ارتباط عامل روی TLS با گواهی self-signed است و با توکن Bearer احراز هویت می‌شود.

### به‌روزرسانی و حذف

```bash
# به‌روزرسانی باینری و موتورها + ری‌استارت سرویس‌ها (روی هر دو سرور)
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh | sudo bash -s -- update

# حذف سرویس‌ها و باینری (داده‌ها حفظ می‌شوند)
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh | sudo bash -s -- uninstall

# حذف کامل به‌همراه پوشه داده، فایل‌های sysctl و موتورها
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh | sudo bash -s -- uninstall --purge
```

نسخهٔ خاص یا آینهٔ دلخواه:

```bash
SVP_VERSION=v0.1.0 SVP_REPO_SLUG=youruser/yourfork curl -fsSL https://raw.githubusercontent.com/youruser/yourfork/main/scripts/install.sh | sudo bash -s -- hub --public-ip 203.0.113.10
```

راهنمای گام‌به‌گام نصب: [docs/INSTALL.md](docs/INSTALL.md)

---

## فعال‌سازی و اولین تونل

1. **ورود به پنل:** آدرس `http://IRAN_SERVER_IP:8080/panel/` را باز کنید و با نام کاربری و رمز عبور مدیر وارد شوید (رمز از `initial-credentials.txt` یا خروجی نصب).
2. **بررسی عیب‌یابی:** صفحهٔ «عیب‌یابی سیستم» وضعیت هسته، ماژول GRE، فعال بودن `ip_forward`، باینری‌های موتورها و دسترسی به عامل‌ها را نشان می‌دهد.
3. **افزودن سرور خارجی:** در «سرورهای خارجی» → «افزودن سرور خارجی»؛ نام، IP عمومی و در صورت نیاز آدرس عامل (`https://NODE_IP:8443`) و توکن را مشخص کنید. (پورت پیش‌فرض عامل `8443` است و توکن به‌صورت خودکار تولید می‌شود.)
4. **اجرای دستور نصب عامل روی سرور خارجی:** «دستور نصب عامل» را کپی و روی سرور خارجی اجرا کنید.
5. **بررسی اتصال:** در پنل روی «بررسی اتصال» همان سرور بزنید تا وضعیت آنلاین و متریک‌ها نمایش داده شود.
6. **ساخت تونل:** در «تونل‌ها» → «تونل جدید»؛ موتور (مثلاً `gre-frp`)، پروتکل (`tcp`/`udp`)، پورت عمومی روی سرور ایران (مثلاً `2022`)، پورت مقصد روی سرور خارجی (مثلاً `22`) و در صورت نیاز میزبان مقصد را وارد کنید. GRE، پورت کنترل و رمز تونل به‌صورت خودکار پر می‌شوند.
7. **راه‌اندازی:** تونل را ذخیره و «راه‌اندازی» (Apply) کنید. اگر «راه‌اندازی خودکار» فعال باشد، پس از ذخیره به‌صورت خودکار اعمال می‌شود. وضعیت تونل باید `running` شود.
8. **اتصال کاربر:** کاربران به `IRAN_SERVER_IP:PUBLIC_PORT` وصل می‌شوند. مثلاً برای SSH: `ssh -p 2022 user@IRAN_SERVER_IP`.
9. **تونل Xray:** اگر موتور `xray` را انتخاب کنید، پورت عمومی روی ایران به VLESS Reality روی سرور خارج رله می‌شود و لینک `vless://...` با `sni`، `public_key`، `short_id` و `flow` در پنل نمایش داده می‌شود؛ همان لینک را در کلاینت (v2rayN، sing-box، Streisand، Hiddify و...) وارد کنید.

راهنمای کامل CLI و API در صورت نیاز به اتوماسیون: [docs/CLI.md](docs/CLI.md)

---

## پورت‌ها و فایروال

| پورت | محل | پروتکل | توضیح |
|---|---|---|---|
| `8080/tcp` (قابل تغییر) | سرور ایران | TCP | پنل وب |
| `8443/tcp` (قابل تغییر) | سرور خارجی | TCP | عامل (TLS self-signed + Bearer) — بهتر است فقط به IP ایران باز باشد |
| IP Protocol 47 (GRE) | هر دو سرور | GRE | لازم بین IP سرور ایران و هر سرور خارجی |
| پورت عمومی هر تونل | سرور ایران | TCP یا UDP | ورودی کاربران (`public_port` تونل) |
| پورت کنترل تونل (از `7100`) | روی آدرس GRE سرور ایران | TCP/UDP | فقط بین دو سرور روی تونل GRE استفاده می‌شود؛ نباید با پورت پنل/عامل یا پورت عمومی تداخل داشته باشد |
| `10443/tcp` (پیش‌فرض Xray) | روی آدرس GRE سرور خارجی | TCP | شنود VLESS Reality روی نود خارج (داخلی) |

- نصب‌کننده پورت پنل/عامل را روی `ufw` یا `firewalld` باز می‌کند، اما **پورت‌های عمومی تونل‌ها را باید خودتان باز کنید** (یا یک قاعدهٔ کلی برای بازهٔ پورت‌های تونل تعریف کنید).
- در پنل‌های ابری (AWS Security Group، Hetzner Firewall، Arvan، Liara و...) باید GRE و پورت‌های لازم را در فایروال ابری هم مجاز کنید.

---

## خط فرمان (CLI)

باینری `speedvpntunell` علاوه بر سرویس پنل، این دستورها را دارد:

```text
speedvpntunell serve            اجرای پنل مرکزی روی سرور ایران (Hub)
speedvpntunell init             راه‌اندازی اولیه پنل و ساخت حساب مدیر
speedvpntunell agent            اجرای عامل تونل روی سرور خارجی (Node)
speedvpntunell backup export    ساخت بکاپ رمزنگاری‌شده از تنظیمات
speedvpntunell backup import    بازگردانی بکاپ روی پنل
speedvpntunell status           نمایش خلاصه وضعیت
speedvpntunell reset-password   تغییر یا بازنشانی رمز عبور مدیر
speedvpntunell show-panel-url   نمایش آدرس ورود به پنل
speedvpntunell version          نمایش نسخه
```

نمونه‌ها:

```bash
# راه‌اندازی اولیه دستی روی سرور ایران
sudo speedvpntunell init --data-dir /etc/speedvpntunell --public-ip 203.0.113.10 --panel-port 8080 --random-password

# اجرای آزمایشی پنل روی هر سیستم‌عامل (بدون اعمال واقعی دستورات)
speedvpntunell serve --data-dir ./data --dry-run

# وضعیت (متنی یا JSON)
sudo speedvpntunell status --data-dir /etc/speedvpntunell
sudo speedvpntunell status --json

# بکاپ و بازیابی از خط فرمان
sudo speedvpntunell backup export --out /root/panel-backup.svpnbk --password 'BackupPass123!'
sudo speedvpntunell backup import --in /root/panel-backup.svpnbk --password 'BackupPass123!'

# بازنشانی رمز مدیر (سرویس پنل را بعدش ری‌استارت کنید)
sudo speedvpntunell reset-password --random-password

# نمایش آدرس پنل (و کد راه‌اندازی اولیه در صورت راه‌اندازی‌نشدن)
sudo speedvpntunell show-panel-url --data-dir /etc/speedvpntunell
```

برای دیدن گزینه‌های هر دستور: `speedvpntunell <command> --help`.
جزئیات کامل دستورها، متغیرهای محیطی و API HTTP: [docs/CLI.md](docs/CLI.md)

---

## بکاپ و بازیابی

- از صفحهٔ «بکاپ و بازیابی» (یا `backup export`) یک فایل `.svpnbk` رمزنگاری‌شده بگیرید. رمز بکاپ را جدا از فایل نگه دارید؛ رمز قابل بازیابی نیست.
- فرمت: `SVPNBK1` + iterations (PBKDF2-SHA256) + salt + nonce + AES-256-GCM؛ شامل تنظیمات، حساب مدیر، نودها، تونل‌ها و توکن‌ها/رمزها.
- در بازیابی، اگر رمز اشتباه باشد یا فایل دستکاری شده باشد، عملیات رد می‌شود.
- پیش از هر بازیابی، وضعیت فعلی به‌صورت خودکار در `<dataDir>/backups/pre-restore-<timestamp>.svpnbk` (با همان رمز) ذخیره می‌شود.
- `SessionSecret` فعلی پنل پس از بازیابی حفظ می‌شود تا نشست‌های فعال مرورگر بی‌دلیل از کار نیفتند.
- بکاپ ساخته‌شده روی نقش `node` (عامل) را نمی‌توان روی پنل `hub` بازیابی کرد.
- تاریخچهٔ گزارش‌های (Audit) محلی پنل پس از بازیابی حفظ می‌شود تا بازگردانی بکاپ نتواند سابقهٔ رویدادها را پاک کند.

---

## امنیت

- رمز عبور با **PBKDF2-HMAC-SHA256** (۲۱۰٬۰۰۰ تکرار، salt تصادفی) هش می‌شود؛ رمزها هرگز ذخیره یا لاگ نمی‌شوند.
- نشست‌ها با HMAC-SHA256 امضا می‌شوند و در حافظه قابل ابطال هستند؛ خروج یا تغییر رمز، نشست فعلی را باطل می‌کند (تغییر رمز یک نشست تازه با CSRF جدید صادر می‌کند). کوکی `HttpOnly` با `SameSite=Lax` و در HTTPS با پرچم `Secure` است. برای ابطال فوری همهٔ نشست‌ها، `session_secret` را در `state.json` تغییر داده و سرویس را ری‌استارت کنید.
- همهٔ درخواست‌های تغییردهنده نیازمند هدر `X-CSRF-Token` و برای مرورگرها بررسی Origin هم‌مبدأ هستند.
- محدودیت نرخ ورود: پس از ۶ تلاش ناموفق در ۵ دقیقه از یک IP، پاسخ `429` برمی‌گردد.
- **TOTP** (سازگار با Google Authenticator) برای ورود دو مرحله‌ای.
- هدرهای امنیتی: CSP سخت‌گیرانه (بدون اسکریپت inline و بدون CDN)، `X-Frame-Options: DENY`، `X-Content-Type-Options: nosniff`، `Referrer-Policy: no-referrer`.
- عامل نود روی TLS با گواهی self-signed و توکن Bearer تصادفی ۳۲ بایتی کار می‌کند؛ کلید/توکن‌ها فقط در `state.json` با دسترسی `0600` در پوشهٔ دادهٔ `0700` ذخیره می‌شوند.
- توصیه‌ها: پنل را پشت HTTPS (پروکسی معکوس + `--tls-cert/--tls-key` یا Let's Encrypt) قرار دهید، رمز پیش‌فرض را عوض کنید، TOTP را فعال کنید، دسترسی پورت عامل را محدود به IP ایران کنید و از بکاپ‌ها به‌صورت امن نگهداری کنید.

جزئیات بیشتر: [docs/SECURITY.md](docs/SECURITY.md)

---

## عیب‌یابی

| مشکل | بررسی/راه‌حل |
|---|---|
| پنل باز نمی‌شود | `systemctl status speedvpntunell` و `journalctl -u speedvpntunell -n 100 --no-pager`؛ باز بودن پورت `8080/tcp` در فایروال محلی و ابری؛ `curl -I http://127.0.0.1:8080/panel/` روی خود سرور. |
| نود آفلاین است | سرویس عامل: `systemctl status speedvpntunell-agent --no-pager -l` و `journalctl -u speedvpntunell-agent -n 80 --no-pager`؛ بررسی اشغال نبودن پورت با `ss -ltnp \| grep ':8443'` (در صورت اشغال بودن از `--listen :9443` استفاده و `agent_url` پنل را به‌روز کنید)؛ باز بودن پورت `8443/tcp` فقط برای IP ایران؛ `curl -k https://NODE_IP:8443/agent/v1/health`؛ درست بودن `agent_url` و توکن در پنل. |
| تونل `degraded` می‌شود | یعنی یک سمت (معمولاً نود خارجی) خطا داده یا در دسترس نیست؛ پیام وضعیت (`status_message`) را در پنل و لاگ‌ها را ببینید. |
| GRE برقرار نمی‌شود | ماژول‌های `ip_gre`/`gre` و `net.ipv4.ip_forward=1` را بررسی کنید؛ پروتکل 47 (GRE) بین دو IP باید در فایروال ابری/سرور هر دو طرف باز باشد؛ `ip -s tunnel show` و `ping <IP GRE طرف مقابل>` از روی تونل. |
| `frps`/`backhaul`/`xray` پیدا نمی‌شود | در «تنظیمات» مسیر باینری‌ها را بررسی کنید یا با `--force-engines` دوباره نصب کنید. |
| Xray وصل نمی‌شود | SNI/کلید عمومی/Short ID/Flow لینک را با کلاینت تطبیق دهید؛ پورت داخلی `10443/tcp` روی GRE و رلهٔ ایران فعال باشد؛ در برخی نت‌ها UDP/443 مسدود است. |
| «نشست منقضی شده» | نشست با خروج، تغییر رمز، تغییر `session_secret` در `state.json` یا گذشت ۲۴ ساعت باطل می‌شود؛ دوباره وارد شوید. |
| خطای `429` در ورود | محدودیت نرخ فعال شده؛ ۵ دقیقه صبر کنید یا از IP دیگر وارد شوید. |
| فراموشی رمز مدیر | `sudo speedvpntunell reset-password --random-password` سپس `sudo systemctl restart speedvpntunell`. |

اگر عامل را روی همان سرور ایران آزمایشی اجرا می‌کنید، پوشهٔ دادهٔ جداگانه (`--data-dir`) بدهید.

سوالات متداول بیشتر: [docs/FAQ.md](docs/FAQ.md)

---

## ساخت از سورس

نیازمندی‌ها: Go 1.22 یا بالاتر (فقط کتابخانهٔ استاندارد؛ بدون وابستگی خارجی).

```bash
git clone https://github.com/behnammasoomi/speedvpntunell.git
cd speedvpntunell

# بیلد بومی
make build            # خروجی: ./speedvpntunell

# تست‌ها و بررسی‌ها
make test             # go test ./...
make vet              # go vet ./...

# اجرای آزمایشی پنل روی سیستم خودتان (dry-run)
make run              # http://127.0.0.1:8080/panel/

# ساخت باینری‌های لینوکس amd64 و arm64 + SHA256SUMS در dist/
make release
```

بدون `make` هم می‌توانید مستقیم از `go` استفاده کنید:

```bash
go build -trimpath -ldflags "-s -w -X speedvpntunell/internal/version.Version=v0.1.0" -o speedvpntunell ./cmd/speedvpntunell
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/speedvpntunell-linux-amd64 ./cmd/speedvpntunell
```

---

## ساختار پروژه

```text
cmd/speedvpntunell/        نقطهٔ ورود CLI (serve, init, agent, backup, status, ...)
internal/
  agent/                   سرور عامل نود خارجی (TLS + Bearer)
  auth/                    هش رمز، نشست، CSRF، محدودیت نرخ، TOTP
  backup/                  بکاپ رمزنگاری‌شدهٔ AES-256-GCM
  config/                  مسیرهای پیش‌فرض و متغیرهای محیطی
  model/                   مدل‌های داده (Settings, Node, Tunnel, ...)
  nodeclient/              کلاینت ارتباط پنل با عامل نودها
  notify/                  اعلان تلگرام و وب‌هوک
  panel/                   سرور HTTP، API، قالب‌ها و فایل‌های استاتیک پنل (RTL)
    static/                app.js، page-*.js، app.css، auth.css، favicon.svg
    templates/             app.html، login.html، setup.html
  probe/                   تست TCP/تأخیر مسیر
  randutil/                تولید شناسه/توکن/رمز تصادفی
  store/                   ذخیره‌سازی JSON اتمیک (state.json)
  system/                  اجرای دستورات سیستمی و متریک‌ها (Linux /proc)
  tlsutil/                 ساخت گواهی self-signed برای عامل
  tunnel/                  موتورهای gre-frp، backhaul، xray، gre-link و مدیر فرایندها/رله‌ها
  validate/                اعتبارسنجی ورودی‌ها
  version/                 نسخه، نام محصول و آدرس‌های مخزن
scripts/
  install.sh               نصب‌کننده/به‌روزرسان/حذف‌کننده (hub, agent, update, uninstall)
  uninstall.sh             حذف‌کنندهٔ مستقل
docs/                      مستندات تفصیلی فارسی
Makefile                   ساخت، تست و انتشار
```

---

## مستندات بیشتر

- [docs/INSTALL.md](docs/INSTALL.md) — راهنمای کامل نصب، به‌روزرسانی، حذف و نصب دستی
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — معماری، جریان ترافیک، ذخیره‌سازی و چرخهٔ حیات تونل
- [docs/ENGINES.md](docs/ENGINES.md) — موتورهای تونل، کانفیگ‌ها و نکات هرکدام
- [docs/CLI.md](docs/CLI.md) — دستورهای CLI، متغیرها و مرجع API HTTP پنل
- [docs/SECURITY.md](docs/SECURITY.md) — مدل امنیتی و توصیه‌های سخت‌سازی
- [docs/FAQ.md](docs/FAQ.md) — پرسش‌های متداول و عیب‌یابی

---

## مشارکت و لایسنس

- Issue و Pull Request روی [behnammasoomi/speedvpntunell](https://github.com/behnammasoomi/speedvpntunell) خوش‌آمد است.
- پیش از ارسال تغییر، `gofmt -w .`، `go vet ./...` و `go test ./...` را اجرا کنید و برای قابلیت‌های جدید تست بنویسید.
- این پروژه کد مستقل و بازنویسی‌شده است و تحت **لایسنس MIT** منتشر می‌شود؛ فایل [LICENSE](LICENSE) را ببینید.

</div>
