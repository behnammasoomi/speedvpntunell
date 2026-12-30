<div dir="rtl" align="right">

# معماری SpeedVPN Tunnel Panel

## ۱. نمای کلی

این پروژه از دو نقش تشکیل شده که هر دو با یک باینری واحد (`speedvpntunell`) اجرا می‌شوند:

- **Hub (سرور ایران):** پنل وب، API، ذخیره‌سازی وضعیت، تخصیص منابع (GRE/پورت/کنترل)، اجرای سمت ایرانِ موتورها (frps، Backhaul server، رلهٔ TCP)، پایش و اعلان‌ها.
- **Node / Agent (سرور خارجی):** سرویس سبک `speedvpntunell agent` که روی TLS با توکن Bearer به پنل سرویس می‌دهد و سمت خارجِ موتورها را اجرا می‌کند (frpc، Backhaul client، Xray server).

```
                    ┌───────────────────────── سرور ایران (Hub) ─────────────────────────┐
کاربر ──► پورت عمومی │  speedvpntunell serve (پنل + API + مدیر تونل‌ها + رله‌ها)        │
                    │    ├─ frps (bind روی IP GRE)         ── تونل GRE ──┐              │
                    │    ├─ backhaul server (روی IP GRE)   ── تونل GRE ──┼──► سرور خارجی │
                    │    └─ relay TCP (xray / gre-link)    ── تونل GRE ──┘              │
                    └────────────────────────────────────────────────────────────────────┘
                                                                               │
                    ┌──────────────── سرور خارجی (Node / Agent) ────────────────▼──────────┐
                    │  speedvpntunell agent (TLS :8443 + Bearer)                          │
                    │    ├─ frpc ─► 127.0.0.1 یا هدف مشخص                                 │
                    │    ├─ backhaul client ─► هدف مشخص                                   │
                    │    ├─ xray (VLESS Reality روی IP GRE؛ یا XHTTP روی 0.0.0.0 برای دانلود مستقیم) │
                    │    └─ GRE interface (ip_gre)                                        │
                    └─────────────────────────────────────────────────────────────────────┘
```

جریان داده برای همهٔ موتورها به‌طور پیش‌فرض یکسان است: کاربر فقط به **IP عمومی سرور ایران** وصل می‌شود؛ سرور ایران ترافیک را داخل **تونل GRE** (یا در `gre-link` مستقیماً روی GRE) به سرور خارجی می‌فرستد و سمت خارجی آن را به سرویس مقصد می‌رساند. استثنا، Xray با گزینهٔ **دانلود مستقیم** (`direct_download`) است: آپلود کاربر از ایران و روی تونل GRE می‌رود، اما دانلود کاربر مستقیم از **IP عمومی سرور خارج** روی پورت Xray (`target_port`) می‌آید و از ایران عبور نمی‌کند.

## ۲. اجزای کد

| بسته | مسئولیت |
|---|---|
| `cmd/speedvpntunell` | CLI: `serve`, `init`, `agent`, `backup`, `status`, `reset-password`, `show-panel-url`, `version` |
| `internal/panel` | سرور HTTP پنل، API REST، CSP و هدرهای امنیتی، قالب‌ها و فایل‌های استاتیک (SPA) |
| `internal/agent` | HTTP API عامل نود (`/agent/v1/...`) با احراز هویت Bearer و TLS |
| `internal/nodeclient` | کلاینت پنل برای تماس با عامل نودها (TLS بدون تأیید CA، timeout 20s) |
| `internal/tunnel` | رابط `Engine`، مدیر تونل‌ها (`Manager`)، مدیر فرایندها (`ProcessManager`)، مدیر رله‌های TCP (`RelayManager`)، موتورهای `gre-frp`, `backhaul`, `xray`, `gre-link`، ابزار GRE و TLS |
| `internal/store` | ذخیره‌سازی اتمیک `state.json` (نوشتن فایل موقت + rename) با قفل و بازگشت از نسخهٔ پشتیبان |
| `internal/model` | ساختار داده‌ها: `Settings`, `Node`, `Tunnel`, `Metrics`, `AuditEntry`, `ApplyRequest/Result` و ... |
| `internal/auth` | PBKDF2، نشست امضاشده HMAC، ابطال، محدودیت نرخ، TOTP |
| `internal/backup` | رمزنگاری/رمزگشایی AES-256-GCM + PBKDF2 و خواندن/نوشتن فایل `.svpnbk` |
| `internal/validate` | اعتبارسنجی نام، هاست، IPv4، پورت، نام اینترفیس، مسیر پنل، URL، hex و ... |
| `internal/system` | اجرای دستورات (`ExecRunner` با حالت dry-run)، جمع‌آوری متریک‌ها از `/proc` و `syscall.Statfs` |
| `internal/probe` | تست TCP (چند نمونه، محاسبهٔ min/avg/max/jitter/loss) |
| `internal/notify` | ارسال اعلان تلگرام و وب‌هوک |
| `internal/tlsutil` | تولید گواهی self-signed برای عامل |
| `internal/config`, `internal/randutil`, `internal/version` | مسیر داده، تولید تصادفی امن، نسخه/آدرس مخزن |

## ۳. مدل داده

`state.json` (در پوشهٔ داده با دسترسی `0600`) شامل:

- `version`: نسخهٔ ساختار state
- `settings`: نقش (`hub`/`node`)، پورت/مسیر/شنود پنل، آی‌پی عمومی، حساب مدیر (نام و هش PBKDF2)، `session_secret`، TOTP، مسیر باینری موتورها، تنظیمات عامل (توکن، شنود، آدرس هاب)، اعلان‌ها و `dry_run`
- `nodes`: فهرست سرورهای خارجی (شناسه `node_*`, نام، IP، آدرس عامل، توکن، وضعیت آنلاین، آخرین خطا، متریک‌ها)
- `tunnels`: فهرست تونل‌ها (`tun_*`) با فیلدهای عمومی (پورت عمومی، پورت مقصد، میزبان مقصد، پورت کنترل، آدرس‌های GRE، رمز) و `engine_config`
- `applied_tunnels`: فقط در سمت عامل؛ تونل‌هایی که برای بازیابی پس از ری‌استارت ذخیره می‌شوند
- `audit`: حداکثر ۵۰۰ رویداد آخر (ورود، CRUD، اعمال/توقف، تنظیمات، بکاپ و ...)

## ۴. چرخهٔ حیات یک تونل

1. **ساخت (`POST /api/tunnels`):** ورودی اعتبارسنجی می‌شود. اگر GRE مشخص نشده باشد یک `/30` آزاد از `10.210.x.y` تخصیص می‌یابد (`.1` ایران، `.2` خارج)؛ پورت کنترل برای `gre-frp`/`backhaul` از `7100` به بعد انتخاب می‌شود؛ رمز تصادفی در صورت نبود ساخته می‌شود؛ برای Xray کلیدهای X25519، UUID، Short ID و پیش‌فرض‌ها (`server_name=www.cloudflare.com`, `flow=xtls-rprx-vision`, `dest=<sni>:443`, `target_port=10443`) تولید می‌شوند. در حالت دانلود مستقیم، `path` تصادفی برای XHTTP ساخته می‌شود و Xray سمت خارج روی `0.0.0.0:<target_port>` با `network=xhttp`، `security=reality` و `mode=stream-up` گوش می‌دهد؛ پورت باید در فایروال سرور خارج باز باشد (عامل در صورت وجود `ufw`/`firewalld` خودکار باز می‌کند). لینک اصلی شامل `extra` با `downloadSettings` (آدرس/پورت عمومی سرور خارج) و لینک یدک (عبور کامل از ایران) ساخته می‌شود.
2. **اعتبارسنجی:** پورت‌ها معتبر و بدون تداخل با پورت پنل/عامل و سایر تونل‌ها (عمومی یا کنترل)؛ GRE معتبر و یکتای `/30`؛ سازگاری پروتکل/موتور (Xray و gre-link فقط TCP؛ Backhaul با ترنسپورت `udp` نیازمند پروتکل `udp`).
3. **ذخیره:** تونل با وضعیت `stopped` ذخیره می‌شود. اگر `auto_start` فعال باشد بلافاصله اعمال می‌شود.
4. **اعمال (`apply`):**
   - سمت هاب: موتور با `ApplyInput` (IP عمومی هاب، IP نود، آدرس‌های GRE) اجرا می‌شود: ساخت تونل GRE (`ip link add ... type gre ...` + آدرس‌دهی + `ip link set up`)، نوشتن کانفیگ در `configs/<tunnel-id>/` و اجرای فرایند (`frps`/Backhaul server) یا ثبت رلهٔ TCP.
   - سمت نود: پنل از طریق `nodeclient` درخواست `POST /agent/v1/tunnels/apply` می‌فرستد؛ عامل همان موتور را با نقش `node` اجرا می‌کند (`frpc`/Backhaul client/Xray server) و تونل را در `applied_tunnels` ذخیره می‌کند.
   - نتیجه ترکیب می‌شود: اگر هر دو سمت موفق باشند `running`؛ اگر یک سمت خطا بدهد `degraded`؛ اگر هیچ‌کدام `error`/`stopped`.
5. **پایش:** حلقهٔ پس‌زمینهٔ پنل (هر ۲۰ ثانیه، `healthPass`) وضعیت موتورها و نودها را بررسی می‌کند و در صورت فعال بودن `auto_restart` تونل‌های خراب را (با فاصلهٔ خنک‌سازی ۴۵ ثانیه) دوباره اعمال می‌کند. هنگام شروع پنل، تونل‌های `enabled` با `auto_start` به‌صورت خودکار راه‌اندازی می‌شوند.
6. **توقف (`stop`):** فرایند/رله و اینترفیس GRE در هر دو سمت متوقف و حذف می‌شود؛ وضعیت `stopped`.
7. **حذف (`DELETE`):** ابتدا توقف، سپس حذف از state. حذف نودی که تونل دارد با `409 Conflict` رد می‌شود.

## ۵. ارتباط پنل و عامل

- عامل روی `agent_listen` (پیش‌فرض `0.0.0.0:8443`) با گواهی self-signed (`agent-tls.crt/key` در پوشه داده) گوش می‌دهد.
- همهٔ درخواست‌های `/agent/v1/*` به‌جز `GET /agent/v1/health` نیازمند هدر `Authorization: Bearer <agent_token>` هستند (مقایسه با `subtle.ConstantTimeCompare`).
- مسیرهای عامل:
  - `GET /agent/v1/health` — بدون احراز هویت
  - `GET /agent/v1/status` — وضعیت نود، متریک‌ها و وضعیت تونل‌های اعمال‌شده
  - `POST /agent/v1/tunnels/apply` — اعمال `ApplyRequest` (شامل تونل و آدرس‌های GRE/IP)
  - `DELETE /agent/v1/tunnels/{id}` — توقف/حذف تونل اعمال‌شده (پنل هنگام `stop` همین مسیر را صدا می‌زند)
  - `POST /agent/v1/path-test` — تست TCP از سمت نود
- کلاینت پنل (`nodeclient`) گواهی self-signed را تأیید نمی‌کند (`InsecureSkipVerify`) چون گواهی به‌صورت محلی تولید می‌شود؛ امنیت کانال از طریق توکن Bearer و رمزنگاری TLS تأمین می‌شود. توصیه می‌شود پورت عامل فقط به IP هاب محدود شود.

## ۶. ذخیره‌سازی و بازیابی

- همهٔ تغییرات از طریق `store.mutate` با قفل انجام و `state.json` به‌صورت اتمیک (temp file + rename) ذخیره می‌شود؛ در صورت خرابی JSON، `Open` خطای `state.json is corrupted` می‌دهد.
- `Restore` پس از اعتبارسنجی حداقلی (وجود نام کاربری و هش مدیر) وضعیت را جایگزین می‌کند، اما `audit` محلی را حفظ می‌کند و `SessionSecret` فعلی سرور نیز در لایهٔ API حفظ می‌شود.
- پیش از بازیابی از طریق API/CLI، فایل ایمنی `backups/pre-restore-<timestamp>.svpnbk` با همان رمز ساخته می‌شود.

## ۷. حالت dry-run

با `--dry-run` (یا `DryRun` در تنظیمات):
- `ExecRunner` دستورات سیستمی را اجرا نمی‌کند و فقط رشتهٔ `[dry-run] ...` برمی‌گرداند.
- `ProcessManager` به‌جای اجرای فرایند واقعی، یک ورودی در حال اجرا با فایل لاگ می‌سازد.
- `RelayManager` رلهٔ واقعی گوش نمی‌دهد و فقط ثبت می‌کند.
- `LinkExists` همیشه `true` است و موتورها باینری واقعی لازم ندارند.
- این حالت برای اجرای پنل روی Windows/macOS و تست UI/API بدون دسترسی root استفاده می‌شود.

## ۸. پنل وب

- SPA بدون فریم‌ورک و بدون CDN: `templates/app.html` + `static/app.js` (هسته، روتر هش‌محور، API client با CSRF، مودال/توست) + `page-*.js` برای هر صفحه.
- CSP سخت‌گیرانه: `default-src 'self'; script-src 'self'; ...` (بدون اسکریپت inline؛ استایل inline مجاز است).
- صفحات: داشبورد، تونل‌ها، سرورهای خارجی، تست مسیر، بکاپ و بازیابی، گزارش‌ها و لاگ‌ها، تنظیمات، حساب کاربری، عیب‌یابی سیستم، راهنما.
- صفحه‌های احراز هویت: `login.html` و `setup.html` با `login.js`/`setup.js`.

</div>
