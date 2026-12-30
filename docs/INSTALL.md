<div dir="rtl" align="right">

# راهنمای نصب SpeedVPN Tunnel Panel

این سند نصب، به‌روزرسانی، حذف و نصب دستی را به‌صورت گام‌به‌گام توضیح می‌دهد.

> همهٔ پیام‌ها و پرسش‌های ترمینالی اسکریپت نصب/حذف و دستورهای CLI انگلیسی است تا در هر ترمینالی یکدست و خوانا باشد؛ رابط وب پنل فارسی و راست‌به‌چپ می‌ماند.

## فهرست

- [پیش‌نیازها](#پیشنیازها)
- [نصب سریع سرور ایران (Hub)](#نصب-سریع-سرور-ایران-hub)
- [نصب سرور خارجی (Agent)](#نصب-سرور-خارجی-agent)
- [فعال‌سازی اولیه بدون init (کد راه‌اندازی)](#فعالسازی-اولیه-بدون-init-کد-راهاندازی)
- [به‌روزرسانی](#بهروزرسانی)
- [حذف](#حذف)
- [نصب دستی (بدون اسکریپت)](#نصب-دستی-بدون-اسکریپت)
- [سرویس‌های systemd و مسیرها](#سرویسهای-systemd-و-مسیرها)
- [فایروال و شبکه](#فایروال-و-شبکه)
- [HTTPS برای پنل](#https-برای-پنل)
- [عیب‌یابی نصب](#عیبیابی-نصب)

---

## پیش‌نیازها

- **سرور ایران (Hub):** لینوکس با systemd، دسترسی root، IP عمومی، معماری `amd64` یا `arm64`.
- **سرور خارجی (Node):** لینوکس با systemd، دسترسی root، IP عمومی، معماری `amd64` یا `arm64`.
- **GRE (IP Protocol 47)** بین IP دو سرور باید در فایروال هر دو طرف و فایروال ابری مجاز باشد.
- ابزارهای پایه: `curl`، `tar`، `unzip`، `bash` (اسکریپت نصب این‌ها را در صورت نبود تلاش به نصب می‌کند).
- دسترسی خروجی به GitHub برای دانلود باینری و موتورها (یا آینهٔ داخلی).

توزیع‌های پیشنهادی: Ubuntu 22.04/24.04، Debian 12، Rocky/Alma 9. (اسکریپت از `apt`، `dnf`، `yum` و `apk` پشتیبانی می‌کند.)

---

## نصب سریع سرور ایران (Hub)

روی سرور ایران (IP عمومی خودکار تشخیص داده می‌شود و در ترمینال برای تأیید پرسیده می‌شود؛ نیازی به ویرایش دستور نیست):

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh \
  | sudo bash -s -- hub --panel-port 8080 --random-password
```

نصب‌کننده IP عمومی را با `api.ipify.org` (و در صورت خطا `ifconfig.me` و سپس `icanhazip.com`) تشخیص می‌دهد و نمایش می‌دهد؛ با زدن **Enter** همان IP ثبت می‌شود و اگر IP دیگری مدنظر دارید آن را تایپ می‌کنید. در اجرای غیرتعاملی (بدون ترمینال) همان IP شناسایی‌شده بدون پرسش استفاده می‌شود و اگر تشخیص ممکن نباشد، نصب با پیام روشن متوقف می‌شود.

اگر می‌خواهید از ابتدا IP مشخص باشد، `--public-ip` را اضافه کنید (در این حالت هیچ پرسشی پرسیده نمی‌شود؛ فقط خود IP را بنویسید و هرگز `<>` تایپ نکنید چون در Bash به معنی تغییر مسیر ورودی است):

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh \
  | sudo bash -s -- hub --public-ip 203.0.113.10 --panel-port 8080 --random-password
```

> اگر سرور پشت NAT است و IP خروجی با IP عمومی آن تفاوت دارد، در پرسش نصب IP عمومی واقعی را تایپ کنید. این مقدار بعداً از بخش «تنظیمات» پنل هم قابل تغییر است.

اسکریپت این کارها را انجام می‌دهد:

1. تشخیص معماری (`amd64`/`arm64`) و نصب `speedvpntunell` از آخرین GitHub Release در `/usr/local/bin/speedvpntunell` (پس از بررسی ELF بودن فایل).
2. نصب موتورها در `/usr/local/bin`:
   - `frps` (و `frpc`) از مخزن رسمی fatedier/frp نسخهٔ `0.72.1` یا آخرین نسخه
   - `backhaul` از مخزن musixal/backhaul
   - `xray` از مخزن XTLS/Xray-core (برای Xray Reality فقط در سمت نود لازم است و روی هاب نصب نمی‌شود)
3. آماده‌سازی شبکه: `/etc/sysctl.d/99-speedvpntunell.conf` با `net.ipv4.ip_forward = 1` و `/etc/modules-load.d/speedvpntunell.conf` با `ip_gre` و `gre`.
4. راه‌اندازی اولیه با `speedvpntunell init --data-dir /etc/speedvpntunell --panel-port 8080 --agent-port 8443 --random-password` (اگر کاربر `--password` نداده باشد). خروجی شامل نام کاربری مدیر و رمز تصادفی است که در `/etc/speedvpntunell/initial-credentials.txt` هم ذخیره می‌شود.
5. ساخت و فعال‌سازی سرویس `speedvpntunell.service` با دستور `speedvpntunell serve --data-dir /etc/speedvpntunell`.
6. باز کردن پورت پنل روی `ufw` یا `firewalld` و باز کردن پروتکل GRE روی firewalld (در صورت وجود).
7. نمایش آدرس پنل و مسیر فایل اطلاعات ورود.

سپس:

```bash
sudo speedvpntunell show-panel-url
sudo cat /etc/speedvpntunell/initial-credentials.txt
```

### گزینه‌های حالت hub

| گزینه | پیش‌فرض | توضیح |
|---|---|---|
| `--public-ip IP` | تشخیص خودکار + پرسش تأیید | IP عمومی سرور ایران؛ در صورت نبود، خودکار تشخیص داده می‌شود و در ترمینال پرسیده می‌شود |
| `--panel-port PORT` | `8080` | پورت شنود پنل |
| `--panel-path PATH` | `panel` | مسیر URL پنل (`[a-z0-9_-]{4,32}`) |
| `--listen ADDR` | `0.0.0.0` | آدرس شنود پنل (در فایل `state.json` ذخیره می‌شود) |
| `--agent-port PORT` | `8443` | پورت پیش‌فرض پیشنهادی برای عامل نودها |
| `--admin-user USER` | `admin` | نام کاربری مدیر (`[A-Za-z0-9][A-Za-z0-9_.-]{2,31}`) |
| `--password PASS` | — | رمز عبور مدیر (حداقل ۱۰ کاراکتر) |
| `--random-password` | پیش‌فرض | ساخت رمز عبور قوی تصادفی |
| `--data-dir DIR` | `/etc/speedvpntunell` | پوشهٔ داده |
| `--no-init` | خاموش | اجرای `init` را رد می‌کند (از صفحهٔ `/setup` استفاده کنید) |
| `--no-engines` | خاموش | نصب موتورها را رد می‌کند |
| `--force-engines` | خاموش | دانلود مجدد موتورها |
| `--dry-run` | خاموش | ذخیرهٔ `dry_run` در تنظیمات و اجرای آزمایشی |

### گزینه‌های محیطی اسکریپت

| متغیر | توضیح |
|---|---|
| `SVP_VERSION` | نسخهٔ باینری پنل (پیش‌فرض `latest`) |
| `SVP_BINARY_URL` | آدرس مستقیم دانلود باینری (برای آینه/فورک) |
| `SVP_REPO_SLUG` | مخزن جایگزین به شکل `owner/repo` |
| `FRP_VERSION` | نسخهٔ ثابت FRP (پیش‌فرض تشخیص خودکار، fallback `0.72.1`) |
| `SVP_UPGRADE_ENGINES=1` | دانلود مجدد موتورها |
| `SPEEDVPNTUNELL_DATA` | پوشهٔ دادهٔ پیش‌فرض |

---

## نصب سرور خارجی (Agent)

**روش تعاملی (بدون ویرایش دستور):** روی سرور خارجی فقط این را اجرا کنید؛ نصب‌کننده توکن عامل را می‌پرسد، شناسه/نام نود و آدرس پنل مرکزی را به‌صورت اختیاری می‌پرسد، IP عمومی را خودکار تشخیص می‌دهد و برای تأیید نمایش می‌دهد:

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh \
  | sudo bash -s -- agent
```

توکن عامل را از پنل (بخش **سرورهای خارجی** → افزودن سرور → «دستور نصب عامل») کپی کنید. IP شناسایی‌شده باید IP عمومی سرور خارجی باشد؛ با Enter تأیید کنید یا IP درست را تایپ کنید.

**روش توصیه‌شده (دستور تولیدشده توسط پنل):** در پنل به **سرورهای خارجی** بروید، سرور را اضافه کنید و دکمهٔ **«دستور نصب عامل»** را کپی کنید. پنل همهٔ مقادیر را داخل دستور قرار می‌دهد، پس هیچ سؤالی پرسیده نمی‌شود. نمونهٔ دستور تولیدشده توسط پنل:

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh \
  | sudo bash -s -- agent \
      --token 'AGENT_TOKEN' \
      --node-id 'NODE_ID' \
      --node-name 'NODE_NAME' \
      --public-ip FOREIGN_IP \
      --listen :8443 \
      --hub-url 'http://IRAN_IP:8080/panel/'
```

> در این نمونه `AGENT_TOKEN`، `NODE_ID`، `NODE_NAME`، `FOREIGN_IP` و `IRAN_IP` جای‌نگهدار هستند (بدون `<>`)؛ دکمهٔ «دستور نصب عامل» در پنل همین دستور را با مقادیر واقعی می‌سازد.

اسکریپت:

1. باینری پنل/عامل را نصب می‌کند.
2. موتورهای سمت نود را نصب می‌کند: `frpc`، `backhaul`، `xray`.
3. `sysctl` و ماژول GRE را آماده می‌کند.
4. تنظیمات عامل را با `speedvpntunell agent --save-only --data-dir /etc/speedvpntunell --token ... --listen :8443 ...` ذخیره می‌کند. در این حالت نقش `node` در `state.json` ثبت می‌شود.
5. سرویس `speedvpntunell-agent.service` را می‌سازد و اجرا می‌کند. دستور اجرای سرویس فقط `speedvpntunell agent --data-dir /etc/speedvpntunell` است و تنظیمات از `state.json` خوانده می‌شود.
6. پورت شنود عامل (مثلاً `8443/tcp`) را روی فایروال محلی باز می‌کند.

> پورت عامل را در فایروال ابری فقط برای IP سرور ایران باز بگذارید. عامل با TLS self-signed (تولید خودکار در اولین اجرا) و توکن Bearer کار می‌کند.

> در صورت تمایل می‌توانید روی سرور خارجی پورت دیگری بدهید: `--listen :9443`؛ سپس در پنل آدرس عامل را `https://FOREIGN_IP:9443` وارد کنید.

---

## فعال‌سازی اولیه بدون init (کد راه‌اندازی)

اگر نصب را با `--no-init` انجام دادید یا باینری را دستی اجرا کردید:

1. سرویس را اجرا کنید: `sudo systemctl start speedvpntunell`
2. کد راه‌اندازی اولیه در `/etc/speedvpntunell/setup-code.txt` و در لاگ سرویس (`journalctl -u speedvpntunell -n 50`) نوشته شده است.
3. مرورگر را باز کنید: `http://IRAN_IP:8080/panel/` → به‌صورت خودکار به `/panel/setup` هدایت می‌شوید.
4. کد راه‌اندازی، نام کاربری مدیر و رمز عبور قوی (حداقل ۱۰ کاراکتر) را وارد کنید.
5. پس از ساخت حساب، فایل `setup-code.txt` حذف می‌شود و وارد پنل می‌شوید.

یا از CLI:

```bash
sudo speedvpntunell init --data-dir /etc/speedvpntunell --public-ip IRAN_IP --panel-port 8080 --random-password
```

---

## به‌روزرسانی

```bash
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh \
  | sudo bash -s -- update
```

- باینری جدید در `/usr/local/bin/speedvpntunell` جایگزین می‌شود (اگر سرویس در حال اجرا باشد، ابتدا متوقف می‌شود).
- موتورها در صورت نبود یا با `--force-engines` به‌روزرسانی می‌شوند.
- سرویس‌های `speedvpntunell` و/یا `speedvpntunell-agent` که روی سیستم موجود باشند، ری‌استارت می‌شوند.
- داده‌های `/etc/speedvpntunell` دست‌نخورده می‌مانند.
- برای نصب نسخهٔ خاص: `curl ... | sudo env SVP_VERSION=v0.2.0 bash -s -- update`.
- در نسخه‌های دارای دکمهٔ «بروزرسانی پنل» (از `v0.1.4` به بعد)، پنل روی سرور ایران می‌تواند خودش آخرین انتشار GitHub را دانلود، هش SHA-256 را بررسی و سرویس را ری‌استارت کند؛ این دکمه سرور خارج (عامل) را به‌روزرسانی نمی‌کند، بنابراین روی سرور خارج هم دستور `update` بالا را اجرا کنید. برای به‌روزرسانی اجباری موتورها (مثلاً Xray-core جدید برای XHTTP + REALITY) از `update --force-engines` استفاده کنید.

---

## حذف

```bash
# حذف سرویس‌ها و باینری؛ داده‌ها حفظ می‌شوند
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh \
  | sudo bash -s -- uninstall

# حذف کامل: داده‌ها، فایل‌های sysctl/modules و موتورها
curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/install.sh \
  | sudo bash -s -- uninstall --purge
```

اسکریپت `scripts/uninstall.sh` نیز مستقل در مخزن موجود است و همان کار را انجام می‌دهد.

---

## نصب دستی (بدون اسکریپت)

اگر نمی‌خواهید از اسکریپت استفاده کنید:

```bash
# 1) باینری
sudo curl -fL -o /usr/local/bin/speedvpntunell \
  https://github.com/behnammasoomi/speedvpntunell/releases/latest/download/speedvpntunell-linux-amd64
sudo chmod +x /usr/local/bin/speedvpntunell

# 2) موتورها (نمونه برای amd64؛ arm64 نام فایل‌ها فرق دارد)
#    frp: https://github.com/fatedier/frp/releases  (frps و frpc)
#    backhaul: https://github.com/musixal/backhaul/releases
#    xray: https://github.com/XTLS/Xray-core/releases
#    فایل‌ها را در /usr/local/bin قرار دهید (frps, frpc, backhaul, xray) یا مسیرشان را در تنظیمات پنل وارد کنید.

# 3) sysctl و ماژول GRE
echo 'net.ipv4.ip_forward = 1' | sudo tee /etc/sysctl.d/99-speedvpntunell.conf
printf 'ip_gre\ngre\n' | sudo tee /etc/modules-load.d/speedvpntunell.conf
sudo sysctl --system
sudo modprobe ip_gre || true
sudo modprobe gre || true

# 4) راه‌اندازی پنل روی هاب
sudo speedvpntunell init --data-dir /etc/speedvpntunell --public-ip IRAN_IP --panel-port 8080 --random-password

# 5) سرویس systemd (نمونه در ادامه)
sudo systemctl daemon-reload
sudo systemctl enable --now speedvpntunell
```

نمونهٔ unit هاب (`/etc/systemd/system/speedvpntunell.service`):

```ini
[Unit]
Description=SpeedVPN Tunnel Panel (hub)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/speedvpntunell serve --data-dir /etc/speedvpntunell
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
```

نمونهٔ unit عامل (`/etc/systemd/system/speedvpntunell-agent.service`) — ابتدا تنظیمات را با `agent --save-only` ذخیره کنید:

```ini
[Unit]
Description=SpeedVPN Tunnel Panel agent (foreign node)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/speedvpntunell agent --data-dir /etc/speedvpntunell
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
```

---

## سرویس‌های systemd و مسیرها

| مورد | مسیر |
|---|---|
| باینری | `/usr/local/bin/speedvpntunell` |
| موتورها | `/usr/local/bin/frps`، `/usr/local/bin/frpc`، `/usr/local/bin/backhaul`، `/usr/local/bin/xray` |
| پوشه داده | `/etc/speedvpntunell` (قابل تغییر با `--data-dir`) |
| وضعیت و تنظیمات | `/etc/speedvpntunell/state.json` (دسترسی `0600`) |
| پیکربندی موتورها | `/etc/speedvpntunell/configs/<tunnel-id>/` |
| لاگ‌ها | `/etc/speedvpntunell/logs/` |
| بکاپ‌ها | `/etc/speedvpntunell/backups/` |
| گواهی TLS عامل | `/etc/speedvpntunell/agent-tls.crt` و `agent-tls.key` (تولید خودکار در اولین اجرای عامل) |
| اطلاعات ورود اولیه | `/etc/speedvpntunell/initial-credentials.txt` (پنل) |
| کد راه‌اندازی اولیه | `/etc/speedvpntunell/setup-code.txt` (تا قبل از setup) |
| unit هاب | `/etc/systemd/system/speedvpntunell.service` |
| unit عامل | `/etc/systemd/system/speedvpntunell-agent.service` |
| sysctl | `/etc/sysctl.d/99-speedvpntunell.conf` |
| ماژول‌ها | `/etc/modules-load.d/speedvpntunell.conf` |

دستورهای مدیریت سرویس:

```bash
sudo systemctl status speedvpntunell
sudo systemctl restart speedvpntunell
sudo journalctl -u speedvpntunell -f
```

---

## فایروال و شبکه

- **هاب:** پورت پنل (`8080/tcp` یا مقدار دلخواه)، پروتکل GRE (47) به سمت IP هر نود، و پورت‌های عمومی تونل‌ها (`public_port` هر تونل، TCP یا UDP).
- **نود:** پورت عامل (`8443/tcp` یا مقدار دلخواه — بهتر است فقط از IP هاب باز باشد)، پروتکل GRE (47) به سمت IP هاب.
- **Xray روی نود:** در حالت عادی پورت داخلی `10443/tcp` روی آدرس GRE (`10.210.x.2`) گوش می‌دهد و نیازی به باز بودن آن روی IP عمومی نیست؛ کاربران به پورت عمومی Xray روی هاب وصل می‌شوند. در حالت **دانلود مستقیم Xray**، Xray روی `0.0.0.0:<target_port>` (پیش‌فرض `10443/tcp`) گوش می‌دهد و این پورت باید در فایروال محلی و ابری سرور خارج از اینترنت باز باشد (عامل در صورت وجود `ufw`/`firewalld` فعال آن را خودکار باز می‌کند).

نمونه ufw روی هاب:

```bash
sudo ufw allow 8080/tcp
sudo ufw allow 2022/tcp          # پورت عمومی تونل SSH
sudo ufw allow proto gre from NODE_IP
```

نمونه firewalld روی نود:

```bash
sudo firewall-cmd --permanent --add-port=8443/tcp
sudo firewall-cmd --permanent --add-protocol=gre
sudo firewall-cmd --reload
```

---

## HTTPS برای پنل

دو روش:

1. **پروکسی معکوس (توصیه‌شده):** Nginx/Caddy را روی دامنه با Let's Encrypt راه‌اندازی کنید و به `http://127.0.0.1:8080` پروکسی کنید. در این حالت هدر `X-Forwarded-Proto: https` را تنظیم کنید تا کوکی نشست با پرچم `Secure` ارسال شود.
2. **TLS مستقیم:** به سرویس پنل گزینه‌های `--tls-cert /path/fullchain.pem --tls-key /path/privkey.pem` را بدهید (در unit systemd اضافه کنید).

برای محدود کردن شنود پنل به لوکال (وقتی پشت پروکسی معکوس است): `--listen 127.0.0.1` در زمان `init` یا `serve --listen 127.0.0.1:8080`.

---

## عیب‌یابی نصب

- **`curl: command not found` یا خطای دانلود:** اتصال خروجی سرور به GitHub را بررسی کنید؛ در صورت نیاز از `SVP_BINARY_URL` یا آینه استفاده کنید.
- **`systemd/systemctl پیدا نشد` یا خطای نبود `/run/systemd/system`:** اسکریپت به systemd واقعی نیاز دارد؛ اگر روی کانتینر/محیط بدون systemd هستید، نصب‌کننده با پیام انگلیسی و پیش از تغییر فایل‌ها متوقف می‌شود. در این حالت از نصب دستی/اجرای مستقیم `speedvpntunell serve` استفاده کنید.
- **سرویس فعال نمی‌شود:** نصب‌کننده تا ۱۰ ثانیه منتظر `active` شدن سرویس می‌ماند و در صورت شکست، خروجی `systemctl status` و ۴۰ خط آخر `journalctl` را مستقیم در ترمینال نشان می‌دهد. برای بررسی دستی: `systemctl status speedvpntunell-agent --no-pager -l` و `journalctl -u speedvpntunell-agent -n 80 --no-pager`. شایع‌ترین علت، اشغال بودن پورت است: نصب‌کننده پیش از نصب با `ss` پورت‌های `8080`/`8443` را بررسی می‌کند و در حالت تعاملی پورت آزاد پیشنهاد می‌دهد/می‌پرسد؛ برای بررسی دستی: `ss -ltnp | grep -E ':(8443|8080)\b'`. اگر پورت اشغال است، پردازش را متوقف کنید یا با `--listen :9443` (عامل) / `--panel-port 8081` (هاب) نصب کنید و در پنل آدرس عامل را `https://FOREIGN_IP:9443` بگذارید.
- **پنل از بیرون باز نمی‌شود ولی از خود سرور (`curl -I http://127.0.0.1:8080/panel/`) باز می‌شود:** فایروال ابری/محیطی پورت را باز نکرده است.
- **پوشه داده اشتباه:** اگر روی یک سرور هم هاب و هم عامل را آزمایشی اجرا می‌کنید، برای هر کدام `--data-dir` جدا بدهید؛ اسکریپت اگر نقش `state.json` با حالت فعلی نخواند خطا می‌دهد.
- **خطای `binary not found`:** موتور مربوطه نصب نیست یا مسیر آن در «تنظیمات» پنل اشتباه است؛ با `sudo bash scripts/install.sh --force-engines ...` یا دستی نصب کنید.
- **نسخهٔ frp:** اسکریپت نسخهٔ آخر را از GitHub تشخیص می‌دهد و در صورت خطا از `0.72.1` استفاده می‌کند. برای نسخهٔ خاص: `FRP_VERSION=0.72.1`.

</div>
