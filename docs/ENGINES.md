<div dir="rtl" align="right">

# موتورهای تونل

هر تونل یک موتور، یک پروتکل (`tcp` یا `udp`) و یک پورت عمومی روی سرور ایران دارد. همهٔ موتورها روی یک تونل GRE بین دو سرور کار می‌کنند؛ تفاوت در نحوهٔ انتقال/انتشار ترافیک روی آن تونل است.

## مشترکات همهٔ موتورها

- **تونل GRE:** اینترفیس GRE روی هر دو سرور با نام خودکار `svp` + بخش حرف‌وعدد شناسهٔ تونل (حداکثر ۱۵ کاراکتر، قابل بازنویسی با `hub_iface` در فرم تونل). دستور معادل: `ip tunnel add <iface> mode gre remote <ip عمومی طرف مقابل> local <ip عمومی خودی> ttl 255 key <gre_key>`، سپس `ip addr add <gre ip>/30 dev <iface>` و `ip link set dev <iface> mtu <greMTU> up`.
- **آدرس‌دهی خودکار GRE:** اگر آدرس GRE را خالی بگذارید، پنل یک `/30` آزاد از `10.210.x.y` تخصیص می‌دهد (`10.210.x.1` سرور ایران، `10.210.x.2` سرور خارج). آدرس‌های دستی باید هر دو وارد شوند، در یک `/30` باشند و هاست‌های `.1` و `.2` متفاوت داشته باشند (و با تونل دیگری تکراری نباشند).
- **پورت کنترل خودکار:** برای `gre-frp` و `backhaul` از `7100` به بعد اولین پورت آزاد انتخاب می‌شود. پورت عمومی، پورت کنترل و پورت مقصد نباید با پورت پنل، پورت عامل یا پورت‌های تونل‌های دیگر تداخل داشته باشند.
- **رمز تونل:** در صورت خالی بودن، یک رمز تصادفی ۳۲ بایتی (هگز) ساخته می‌شود؛ حداقل ۸ کاراکتر.
- **میزبان مقصد (`target_host`):** اگر خالی باشد، هر موتور پیش‌فرض خود را دارد (در ادامه). می‌توانید IP یا نام دامنهٔ معتبر وارد کنید؛ مثلاً `10.210.x.2` برای سرویسی که روی IP GRE سرور خارج گوش می‌دهد.
- **پیکربندی‌ها** در `<dataDir>/configs/<tunnel-id>/` با دسترسی `0600` نوشته می‌شوند و لاگ فرایندها در `<dataDir>/logs/` است.

---

## ۱. GRE + FRP (`gre-frp`)

مناسب‌ترین گزینه برای انتشار سرویس‌های TCP/UDP سرور خارج (SSH، پنل‌ها، بازی، DNS و ...) روی پورت عمومی سرور ایران.

- **سمت ایران (Hub):** `frps -c configs/<id>/frps.toml`
  ```toml
  bindAddr = "<hub GRE IP>"        # مثلاً 10.210.0.1
  bindPort = <control_port>         # مثلاً 7100
  proxyBindAddr = "0.0.0.0"         # پورت عمومی روی IP عمومی ایران گوش می‌دهد
  auth.method = "token"
  auth.token = "<secret>"
  allowPorts = [{ start = <public_port>, end = <public_port> }]
  ```
- **سمت خارج (Node):** `frpc -c configs/<id>/frpc.toml`
  ```toml
  serverAddr = "<hub GRE IP>"
  serverPort = <control_port>
  auth.method = "token"
  auth.token = "<secret>"
  [[proxies]]
  name = "<tunnel-id>"
  type = "tcp"                       # یا "udp"
  localIP = "<target_host یا 127.0.0.1>"
  localPort = <target_port>
  remotePort = <public_port>
  ```
- **جریان:** کاربر → `IP ایران : public_port` → `frps` روی هاب → تونل GRE/FRP → `frpc` روی خارج → `localIP:localPort`.
- **نکته:** برای سرویسی که روی خود سرور خارج و روی `127.0.0.1` گوش می‌دهد، `target_host` را خالی بگذارید (پیش‌فرض `127.0.0.1`). اگر سرویس روی IP GRE سرور خارج (`10.210.x.2`) گوش می‌دهد، همان را وارد کنید.
- **پیش‌نیاز باینری:** `frps` روی هاب، `frpc` روی نود (نصب‌کننده هر دو را از بستهٔ رسمی FRP نصب می‌کند).

---

## ۲. Backhaul (`backhaul`)

تونل سریع و چندترنسپورتی روی GRE؛ مناسب وقتی می‌خواهید ترنسپورت را متناسب با شبکه انتخاب کنید (مثلاً `wss`/`wsmux` برای عبور از فیلترهای سخت‌گیرانه یا `udp` برای DNS/بازی).

- **ترنسپورت‌ها:** `tcp`، `tcpmux`، `udp`، `ws`، `wss`، `wsmux`، `wssmux` (پیش‌فرض `tcp`).
  - ترنسپورت `udp` فقط با پروتکل تونل `udp` مجاز است.
  - برای `wss`/`wssmux` پنل یک گواهی self-signed در `configs/<id>/backhaul.crt` و کلید `backhaul.key` می‌سازد.
- **سمت ایران (Hub، سرور):** `backhaul -c configs/<id>/backhaul-hub.toml`
  ```toml
  [server]
  bind_addr = "<hub GRE IP>:<control_port>"
  transport = "<transport>"
  accept_udp = <true اگر protocol=udp>
  token = "<secret>"
  ports = ["<public_port>=<target_host یا node GRE IP>:<target_port>"]
  ```
- **سمت خارج (Node، کلاینت):** `backhaul -c configs/<id>/backhaul-node.toml`
  ```toml
  [client]
  remote_addr = "<hub GRE IP>:<control_port>"
  transport = "<transport>"
  token = "<secret>"
  ```
- **جریان:** کاربر → `IP ایران : public_port` → سرور Backhaul روی هاب → تونل → کلاینت روی خارج → مقصد. برخلاف FRP، در Backhaul نگاشت پورت روی سرور (سمت هاب) تعریف می‌شود؛ به همین دلیل پیش‌فرض `target_host` در صورت خالی بودن، IP GRE سرور خارج (`10.210.x.2`) است.
- **پیش‌نیاز باینری:** `backhaul` روی هر دو سرور.

---

## ۳. Xray — VLESS Reality (`xray`)

برای اتصال کلاینت‌های V2Ray/Xray/sing-box (v2rayN، Hiddify، Streisand، NekoBox و ...). کاربر فقط با IP ایران و پورت عمومی تونل صحبت می‌کند؛ سرور ایران یک رلهٔ TCP داخلی است که ترافیک را از روی GRE به VLESS Reality روی سرور خارج می‌رساند.

- **پروتکل:** فقط `tcp`.
- **پورت مقصد (`target_port`):** پورت شنود Xray روی IP GRE سرور خارج؛ پیش‌فرض `10443`.
- **`engine_config` (تولید خودکار در ساخت تونل):**
  | کلید | پیش‌فرض | توضیح |
  |---|---|---|
  | `uuid` | UUID نسخهٔ ۴ | شناسهٔ کاربر VLESS |
  | `private_key` / `public_key` | جفت کلید X25519 | کلیدهای Reality (base64url بدون padding) |
  | `short_id` | هگز تصادفی | Short ID برای Reality |
  | `server_name` | `www.cloudflare.com` | SNI جعلی/دامنهٔ پوششی (قابل تغییر؛ باید هاست معتبر باشد) |
  | `dest` | `<server_name>:443` | مقصد Reality؛ با تغییر `server_name` به‌روز می‌شود |
  | `flow` | `xtls-rprx-vision` | Flow؛ مقدار `none` یا خالی آن را غیرفعال می‌کند |

  در فرم ویرایش فقط `server_name` و `flow` از ورودی پذیرفته می‌شوند؛ کلیدها و UUID همیشه توسط سرور ساخته/حفظ می‌شوند.
- **سمت خارج (Node):** `xray run -config configs/<id>/xray.json`
  - Inbound: `vless` روی `listen=<node GRE IP>`، `port=<target_port>`، `network=tcp`، `security=reality` با `dest`، `serverNames`، `privateKey`، `shortIds` و کلاینت با `id` و در صورت وجود `flow`؛ `decryption=none`؛ outbound `freedom`.
- **سمت ایران (Hub):** رلهٔ TCP داخلی پنل روی `0.0.0.0:<public_port>` → `node GRE IP:<target_port>` (فرایند جداگانه‌ای اجرا نمی‌شود؛ رله داخل خود پنل است).
- **لینک کلاینت:** در پاسخ API فیلد `client_link` و در UI دکمهٔ کپی لینک نمایش داده می‌شود:
  ```text
  vless://<uuid>@<hub public ip>:<public_port>?encryption=none&security=reality&sni=<server_name>&fp=chrome&pbk=<public_key>&sid=<short_id>&type=tcp&flow=<flow>#<name>
  ```
  (در صورت غیرفعال بودن flow پارامتر `flow` حذف می‌شود.) اگر `public_ip` در تنظیمات پنل ست شده باشد، IP هاب در لینک استفاده می‌شود؛ وگرنه IP ثبت‌شده روی تونل.
- **پیش‌نیاز باینری:** `xray` روی سرور خارج (`xray_binary` در تنظیمات). روی هاب باینری Xray لازم نیست.
- **نکته:** بعضی شبکه‌ها ترافیک UDP/443 به دامنهٔ پوششی را محدود می‌کنند؛ در صورت مشکل `server_name` را به دامنه‌ای تغییر دهید که از شبکهٔ کاربر قابل دسترسی است.

---

## ۴. GRE Link (`gre-link`)

تونل خالص GRE به‌همراه رلهٔ TCP داخلی پنل روی سرور ایران؛ بدون نیاز به هیچ باینری موتور اضافه (فقط `ip`/ماژول GRE در کرنل).

- **پروتکل:** فقط `tcp`.
- **سمت ایران (Hub):** رلهٔ TCP روی `0.0.0.0:<public_port>` → `<target_host یا node GRE IP>:<target_port>`.
- **سمت خارج (Node):** فقط اینترفیس GRE بالا می‌آید (سرویس مقصد باید خودش روی آدرس GRE خارج یا مقصد دلخواه در دسترس باشد).
- **پیش‌نیاز باینری:** ندارد.
- **کاربرد:** سبک‌ترین حالت برای وقتی که سرویس مقصد مستقیماً روی IP GRE سرور خارج گوش می‌دهد، یا برای تست سریع سلامت GRE بدون FRP/Backhaul.

---

## انتخاب موتور

| نیاز | موتور پیشنهادی |
|---|---|
| انتشار سرویس TCP/UDP سرور خارج روی پورت ایران (SSH، پنل، بازی، DNS) | `gre-frp` |
| کنترل بیشتر روی ترنسپورت، عبور از فیلتر سخت‌گیرانه، mux و wss | `backhaul` |
| دادن کانفیگ به کلاینت‌های VLESS/Xray با IP ایران | `xray` |
| بدون نصب هیچ باینری اضافه / سرویس روی IP GRE | `gre-link` |

## وضعیت‌ها و سلامت

- `running`: هر دو سمت فعال و در دسترس.
- `degraded`: یک سمت فعال است ولی سمت دیگر خطا داده یا کنترل‌پورت/مقصد از روی GRE در دسترس نیست (`status_message` علت را نشان می‌دهد).
- `error`: اعمال با خطا مواجه شده (مثلاً باینری پیدا نشد یا اعتبارسنجی/اجرای GRE شکست خورد).
- `stopped`: متوقف یا هرگز راه‌اندازی نشده است.

پنل هر ۲۰ ثانیه تونل‌های در حال اجرا را بررسی می‌کند و تونل‌هایی که `auto_restart` دارند را پس از خطا (با فاصلهٔ حداقل ۴۵ ثانیه) دوباره راه‌اندازی می‌کند. تنظیم `auto_start` باعث راه‌اندازی خودکار تونل هنگام شروع سرویس پنل می‌شود.

</div>
