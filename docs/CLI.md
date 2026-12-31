<div dir="rtl" align="right">

# مرجع CLI و API

## ۱. دستورهای خط فرمان

همهٔ دستورها پوشهٔ داده را از `--data-dir` می‌گیرند؛ در نبود آن از متغیر محیطی `SPEEDVPNTUNELL_DATA` و در نبود آن مقدار پیش‌فرض سیستم (`/etc/speedvpntunell` روی لینوکس، `./data` روی ویندوز) استفاده می‌شود. با `--help` هر دستور می‌توانید فهرست کامل گزینه‌ها را ببینید.

> خروجی ترمینال همهٔ دستورهای CLI و اسکریپت‌های نصب/حذف (`install.sh` و `uninstall.sh`) کاملاً انگلیسی است تا در هر ترمینالی (حتی بدون پشتیبانی RTL) خوانا بماند؛ تنها رابط وب پنل فارسی و راست‌به‌چپ است.

### `serve` — اجرای پنل (Hub)

```bash
sudo speedvpntunell serve --data-dir /etc/speedvpntunell
```

| گزینه | پیش‌فرض | توضیح |
|---|---|---|
| `--data-dir DIR` | مسیر پیش‌فرض | پوشه داده |
| `--listen ADDR` | از تنظیمات (`0.0.0.0:8080`) | بازنویسی آدرس شنود، مثلاً `127.0.0.1:8080` |
| `--tls-cert FILE` / `--tls-key FILE` | — | اجرای پنل روی HTTPS با گواهی دلخواه |
| `--dry-run` | خاموش | حالت آزمایشی (بدون اجرای واقعی دستورات و موتورها) |
| `--no-autostart` | خاموش | راه‌اندازی خودکار تونل‌های `auto_start` را انجام نده |

هنگام شروع، پنل تونل‌های `auto_start` را راه‌اندازی می‌کند و حلقهٔ سلامت پس‌زمینه (هر ۲۰ ثانیه) را آغاز می‌کند. روی سیگنال `SIGINT`/`SIGTERM` همهٔ فرایندها و رله‌ها را متوقف می‌کند.

### `init` — راه‌اندازی اولیه و ساخت حساب مدیر

```bash
sudo speedvpntunell init --data-dir /etc/speedvpntunell --public-ip 203.0.113.10 \
  --panel-port 8080 --panel-path panel --agent-port 8443 --admin-user admin --random-password
```

| گزینه | پیش‌فرض | توضیح |
|---|---|---|
| `--data-dir DIR` | مسیر پیش‌فرض | پوشه داده |
| `--panel-port PORT` | `8080` | پورت پنل |
| `--panel-path PATH` | `panel` | مسیر URL پنل (`[a-z0-9_-]{4,32}`) |
| `--listen ADDR` | `0.0.0.0` | آدرس شنود پنل |
| `--agent-port PORT` | `8443` | پورت پیش‌فرض عامل |
| `--public-ip IP` | — | IP عمومی سرور ایران |
| `--admin-user USER` | `admin` | نام کاربری مدیر |
| `--password PASS` | — | رمز عبور (حداقل ۱۰ کاراکتر) |
| `--random-password` | — | ساخت رمز تصادفی قوی |
| `--dry-run` | خاموش | ذخیرهٔ حالت آزمایشی |

خروجی: نام کاربری/رمز (در صورت تصادفی بودن در `<dataDir>/initial-credentials.txt` نیز ذخیره می‌شود) و آدرس پنل. اگر حساب مدیر از قبل وجود داشته باشد، `init` خطا می‌دهد.

### `agent` — عامل سرور خارجی (Node)

```bash
# ذخیره تنظیمات (برای نصب‌کننده و systemd)
sudo speedvpntunell agent --save-only --data-dir /etc/speedvpntunell \
  --token 'AGENT_TOKEN' --node-id 'NODE_ID' --node-name 'Germany 1' \
  --public-ip 198.51.100.20 --listen :8443 --hub-url 'http://203.0.113.10:8080/panel/'

# اجرای واقعی (بدون فلگ‌ها؛ مقادیر از state.json خوانده می‌شود)
sudo speedvpntunell agent --data-dir /etc/speedvpntunell
```

| گزینه | توضیح |
|---|---|
| `--data-dir DIR` | پوشه داده عامل |
| `--token TOKEN` | توکن عامل از پنل (الزامی در اولین اجرا؛ حداقل ۱۶ کاراکتر) |
| `--node-id ID` | شناسه نود از پنل |
| `--node-name NAME` | نام نمایشی نود |
| `--public-ip IP` | IP عمومی سرور خارج |
| `--listen ADDR:PORT` | آدرس شنود عامل (پیش‌فرض `:8443`؛ مقدار `:8443` به `0.0.0.0:8443` نرمال می‌شود) |
| `--hub-url URL` | آدرس پنل مرکزی (برای بررسی دسترس‌پذیری) |
| `--dry-run` | حالت آزمایشی |
| `--save-only` | فقط ذخیرهٔ تنظیمات و خروج با کد ۰ (برای نصب‌کننده) |

نکته: اگر نقش پوشه داده `hub` باشد، دستور `agent` خطا می‌دهد (و برعکس). در اولین اجرا گواهی self-signed در `<dataDir>/agent-tls.crt` و `agent-tls.key` ساخته می‌شود. تونل‌های اعمال‌شده در `state.json` (بخش `applied_tunnels`) ذخیره و در شروع مجدد به‌صورت خودکار اعمال می‌شوند.

### `backup export` / `backup import`

```bash
sudo speedvpntunell backup export --data-dir /etc/speedvpntunell --out /root/panel.svpnbk --password 'BackupPass123!'
sudo speedvpntunell backup import --data-dir /etc/speedvpntunell --in /root/panel.svpnbk --password 'BackupPass123!'
```

| دستور | گزینه‌ها |
|---|---|
| `backup export` | `--data-dir`، `--out` (مسیر فایل خروجی)، `--password` (حداقل ۱۰ کاراکتر) |
| `backup import` | `--data-dir`، `--in` (فایل ورودی)، `--password` |

هنگام `import`:
- فایل باید بکاپ معتبر همین نرم‌افزار با همان رمز باشد؛ در غیر این صورت خطا می‌دهد.
- بکاپ نقش `node` روی پنل `hub` پذیرفته نمی‌شود.
- ابتدا یک بکاپ ایمنی از وضعیت فعلی در `<dataDir>/backups/pre-restore-<timestamp>.svpnbk` (با همان رمز) نوشته می‌شود.
- پس از موفقیت، سرویس پنل در حال اجرا را ری‌استارت کنید تا وضعیت جدید بارگذاری شود.

### `status`

```bash
sudo speedvpntunell status --data-dir /etc/speedvpntunell
sudo speedvpntunell status --data-dir /etc/speedvpntunell --json
```

نمایش نقش، وضعیت راه‌اندازی، پوشه داده، آدرس پنل، مدیر/IP عمومی، تعداد نودها و تونل‌ها و خلاصهٔ هر تونل (یا خروجی کامل JSON برای اسکریپت‌ها).

### `reset-password`

```bash
sudo speedvpntunell reset-password --data-dir /etc/speedvpntunell --random-password
sudo speedvpntunell reset-password --data-dir /etc/speedvpntunell --password 'NewStrongPass123!'
```

رمز مدیر را تغییر می‌دهد (حداقل ۱۰ کاراکتر) و رمز جدید را در `initial-credentials.txt` می‌نویسد. سرویس پنل را ری‌استارت کنید تا نسخهٔ جدید `state.json` بارگذاری شود. رمز قبلی دیگر کار نمی‌کند؛ نشست‌های مرورگرِ در حال اجرا تا زمان انقضا معتبر می‌مانند. برای ابطال فوری همهٔ نشست‌ها، مقدار `session_secret` را در `state.json` تغییر دهید و سرویس را ری‌استارت کنید.

### `show-panel-url`

```bash
sudo speedvpntunell show-panel-url --data-dir /etc/speedvpntunell
```

آدرس کامل پنل را چاپ می‌کند؛ اگر پنل هنوز راه‌اندازی نشده باشد آدرس `/setup` و کد راه‌اندازی اولیه (در صورت وجود) را نمایش می‌دهد.

### `version`

نسخه، commit، زمان ساخت و آدرس مخزن را نمایش می‌دهد.

---

## ۲. مرجع API پنل

همهٔ مسیرها زیر `<base>/api` هستند (پیش‌فرض `/panel/api`). قالب خطا: `{"error":"..."}`. همهٔ متدهای غیر از `GET`/`HEAD`/`OPTIONS` نیازمند هدر `X-CSRF-Token` هستند (مقدار `csrf` از پاسخ ورود یا `GET /api/me`). پاسخ‌های `401` یعنی نشست نامعتبر است و UI کاربر را به `/login` می‌برد. درخواست‌های JSON باید هدر `Content-Type: application/json` داشته باشند.

### عمومی

| متد | مسیر | بدنه/پاسخ |
|---|---|---|
| `GET` | `/api/setup/status` | `{initialized, version}` |
| `POST` | `/api/setup` | بدنه `{setup_code, username, password}` → نشست + `{user, csrf, base, version}`. خطاها: `403` کد اشتباه، `400` ورودی نامعتبر، `409` قبلاً راه‌اندازی شده |
| `POST` | `/api/login` | بدنه `{username, password, totp?}` → `{user, csrf, base, version}` + کوکی `svp_session` (`Path=<base>`، `HttpOnly`، `SameSite=Lax`). `401` مدارک اشتباه یا نیاز به TOTP، `429` محدودیت نرخ |

### نیازمند نشست

| متد | مسیر | توضیح |
|---|---|---|
| `GET` | `/api/me` | `{user, csrf, base, version, product, role, dry_run, totp_enabled}` |
| `POST` | `/api/logout` | ابطال نشست؛ کوکی پاک می‌شود |
| `POST` | `/api/account/password` | `{current, new}` → `{ok, csrf}` (نشست قدیمی باطل و نشست جدید صادر می‌شود؛ `csrf` جدید را به‌کار ببرید). خطای رمز فعلی/رمز نامعتبر `400` |
| `GET` | `/api/account/totp` | `{enabled:true}` یا `{enabled:false, secret, account, issuer, uri}` |
| `POST` | `/api/account/totp/enable` | `{secret, code}` → `{ok, enabled:true}` |
| `POST` | `/api/account/totp/disable` | `{password, code}` → `{ok, enabled:false}` (خطای رمز `400`) |
| `GET` | `/api/overview` | `{version, commit, product, dry_run, role, metrics, engines, nodes, tunnels, counts:{nodes, online_nodes, tunnels, running_tunnels}, panel:{base, port, path, public_ip, admin_user, started_at, uptime_sec}, server_time}` |
| `GET` | `/api/metrics` | `{metrics}` |
| `GET` | `/api/engines` | `{engines:[{name, label, description, requires_gre, binary, protocols, ready, ready_note}]}` |
| `GET` | `/api/diagnostics` | `{checks:[{name, ok, level, detail}], dry_run, version, time}` |
| `GET` | `/api/nodes` | `{nodes}` |
| `POST` | `/api/nodes` | بدنه `{name, public_ip, region?, provider?, agent_url?, agent_token?}` → `201 {node, bundle}`. توکن در صورت نبود ساخته می‌شود. `409` تکراری، `400` نامعتبر |
| `PUT` | `/api/nodes/{id}` | همان فیلدها؛ توکن موجود حفظ می‌شود (در صورت ارسال `agent_token` معتبر جایگزین می‌شود) → `{node, bundle, note}` |
| `DELETE` | `/api/nodes/{id}` | `{ok}`؛ اگر تونلی به نود وابسته باشد `409` |
| `POST` | `/api/nodes/{id}/check` | بررسی سلامت عامل → `200 {online, node}` (خطای اتصال در `node.last_error` ثبت می‌شود) |
| `GET` | `/api/nodes/{id}/bundle` | `{bundle}` شامل `{command, local_command, config, steps, agent_url, agent_token, hub_url, hub_public_ip, install_url}` |
| `GET` | `/api/tunnels` | `{tunnels}` (هر آیتم شامل `node_name` و برای Xray شامل `client_link`؛ در حالت دانلود مستقیم علاوه بر آن `direct_link` و `spare_link`) |
| `POST` | `/api/tunnels` | بدنهٔ `tunnelInput` → `201 {tunnel, apply}`؛ `apply` در صورت `auto_start` یا `null` |
| `GET` | `/api/tunnels/{id}` | `{tunnel}` |
| `PUT` | `/api/tunnels/{id}` | `{tunnel, apply, warnings}`؛ در صورت تغییر و فعال بودن تونل، دوباره اعمال می‌شود |
| `DELETE` | `/api/tunnels/{id}` | `{ok, warnings}` (ابتدا متوقف می‌شود) |
| `POST` | `/api/tunnels/{id}/apply` | راه‌اندازی/اعمال مجدد → `{apply, tunnel}`؛ تونل غیرفعال `409` |
| `POST` | `/api/tunnels/{id}/stop` | توقف → `{ok, warnings, tunnel}` |
| `POST` | `/api/tunnels/{id}/restart` | توقف + اعمال → `{apply, tunnel}` |
| `POST` | `/api/tunnels/{id}/status` | بررسی وضعیت بدون تغییر → `{apply, tunnel}` |
| `POST` | `/api/path-test` | `{node_id, target, port, count?}` → `{target, port, count, hub, node?, node_name, node_error}` |
| `POST` | `/api/backup/export` | `{password}` (حداقل ۱۰ کاراکتر) → بدنهٔ باینری `application/octet-stream` با `Content-Disposition: attachment; filename="speedvpntunell-backup-....svpnbk"` |
| `POST` | `/api/backup/import` | `{password, data}` که `data` رشتهٔ Base64 فایل بکاپ است → `{ok, note, pre_restore_backup, nodes, tunnels}` |
| `GET` | `/api/settings` | `{settings:{...}, info:{version, repo, install_url, data_dir, base, platform}}` |
| `PUT` | `/api/settings` | کلیدهای قابل تغییر: `public_ip, frps_binary, frpc_binary, backhaul_binary, xray_binary, telegram_token, telegram_chat, webhook_url` → `{ok, note}` |
| `POST` | `/api/notify/test` | ارسال پیام آزمایشی اعلان → `{ok}` |
| `GET` | `/api/logs?limit=200` | رویدادهای Audit جدیدترین‌اول → `{logs}` |
| `GET` | `/api/logs/files` | `{files:[{name, size, mod_time}], dir}` |
| `GET` | `/api/logs/file?name=...` | `{name, content, truncated, size}`؛ نام فایل فقط از فایل‌های مجاز داخل پوشهٔ لاگ (بدون مسیر) |

### بدنهٔ تونل (`tunnelInput`)

```json
{
  "name": "SSH Tunnel",
  "node_id": "node_xxxxxxxx",
  "engine": "gre-frp",
  "protocol": "tcp",
  "enabled": true,
  "auto_start": true,
  "auto_restart": true,
  "public_port": 2022,
  "target_host": "",
  "target_port": 22,
  "control_port": 0,
  "hub_iface": "",
  "gre_local_ip": "",
  "gre_remote_ip": "",
  "gre_key": 0,
  "secret": "",
  "engine_config": {}
}
```

- `engine`: یکی از `gre-frp`، `backhaul`، `xray`، `gre-link`.
- `control_port: 0` یا خالی ⇒ تخصیص خودکار از `7100` (برای `gre-frp`/`backhaul`).
- `gre_local_ip`/`gre_remote_ip` خالی ⇒ تخصیص خودکار `/30` از `10.210.x.y`.
- `engine_config` برای Xray: `{server_name?, flow?, direct_download?, path?}` (مقدار `flow: "none"` یعنی بدون flow؛ در حالت `direct_download: true` ترنسپورت XHTTP + REALITY با حالت `auto` می‌شود و `flow` در کانفیگ/لینک نوشته نمی‌شود؛ `path` اختیاری است و در صورت خالی بودن `/` است و تونل‌های قبلی مسیر ذخیره‌شدهٔ خود را نگه می‌دارند)؛ برای Backhaul: `{transport?}`. سایر کلیدها نادیده گرفته می‌شوند و کلیدهای حساس Xray فقط توسط سرور تولید/حفظ می‌شوند.

### پاسخ `apply`

```json
{
  "ok": true,
  "error": "",
  "message": "…",
  "hub": { "active": true, "state": "running", "message": "…", "latency_ms": 0, "rx_bytes": 0, "tx_bytes": 0, "checked_at": "…" },
  "node": { "id": "tun_…", "engine": "gre-frp", "active": true, "status": "running", "message": "…", "updated_at": "…" },
  "node_error": "",
  "warnings": []
}
```

فیلدهای `error`، `message`، `node_error` و `warnings` در صورت خالی بودن حذف می‌شوند. `node` فقط وقتی حاضر است که ارتباط با عامل برقرار شده باشد.

### عامل نود (پورت `8443` روی سرور خارجی)

همهٔ مسیرها زیر `/agent/v1` هستند؛ به‌جز `health` نیازمند `Authorization: Bearer <agent_token>`.

| متد | مسیر | پاسخ/بدنه |
|---|---|---|
| `GET` | `/agent/v1/health` | `{ok, service, version}` |
| `GET` | `/agent/v1/status` | `{node_id, node_name, version, time, metrics, tunnels:{id: AgentTunnelStatus}, hub_reachable, hub_latency_ms}` |
| `POST` | `/agent/v1/tunnels/apply` | بدنهٔ `ApplyRequest` (`{tunnel, hub_public_ip, hub_gre_ip, node_public_ip, node_gre_ip}`) → `{status}` |
| `DELETE` | `/agent/v1/tunnels/{id}` | توقف و حذف تونل اعمال‌شده → `{ok}` (idempotent) |
| `POST` | `/agent/v1/path-test` | `{target, port, count?}` → نتیجهٔ تست TCP |

</div>
