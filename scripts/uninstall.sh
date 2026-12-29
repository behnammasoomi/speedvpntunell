#!/usr/bin/env bash
# SpeedVPN Tunnel Panel — uninstaller for Linux (systemd).
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/behnammasoomi/speedvpntunell/main/scripts/uninstall.sh | sudo bash
#   curl -fsSL .../uninstall.sh | sudo bash -s -- --purge
#
# Options:
#   --data-dir DIR   data directory (default: /etc/speedvpntunell)
#   --purge          also delete the data directory, sysctl/module files and engine binaries
#   -h, --help       show this help

set -euo pipefail

BIN_NAME="speedvpntunell"
INSTALL_BIN="/usr/local/bin/${BIN_NAME}"
DATA_DIR="${SPEEDVPNTUNELL_DATA:-/etc/speedvpntunell}"
PURGE=0
SERVICES="speedvpntunell-agent speedvpntunell"

say() { printf '\n\033[1;36m==> %s\033[0m\n' "$*"; }
info() { printf '    %s\n' "$*"; }
die() { printf '\033[1;31m[خطا] %s\033[0m\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
حذف SpeedVPN Tunnel Panel

استفاده:
  uninstall.sh [--data-dir DIR] [--purge]

گزینه‌ها:
  --data-dir DIR   پوشه داده (پیش‌فرض: /etc/speedvpntunell)
  --purge          حذف کامل پوشه داده، فایل‌های sysctl/modules و باینری‌های موتورها
  -h, --help       نمایش همین راهنما

بدون --purge پوشه داده (شامل نودها، تونل‌ها و تنظیمات) حفظ می‌شود تا بعداً قابل بازیابی باشد.
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --data-dir)
      [ "$#" -ge 2 ] || die "گزینه --data-dir به یک مقدار نیاز دارد"
      DATA_DIR="$2"; shift 2
      ;;
    --data-dir=*) DATA_DIR="${1#*=}"; shift ;;
    --purge) PURGE=1; shift ;;
    -h|--help|help) usage; exit 0 ;;
    *) die "گزینه ناشناخته: $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "این اسکریپت باید با کاربر root (یا sudo) اجرا شود."
command -v systemctl >/dev/null 2>&1 || info "systemctl پیدا نشد؛ فقط فایل‌ها حذف می‌شوند."

say "توقف و حذف سرویس‌ها"
for svc in $SERVICES; do
  if command -v systemctl >/dev/null 2>&1; then
    systemctl stop "$svc" >/dev/null 2>&1 || true
    systemctl disable "$svc" >/dev/null 2>&1 || true
  fi
  rm -f "/etc/systemd/system/${svc}.service"
  info "سرویس ${svc} حذف شد."
done
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload >/dev/null 2>&1 || true
  systemctl reset-failed >/dev/null 2>&1 || true
fi

rm -f "$INSTALL_BIN"
info "باینری ${INSTALL_BIN} حذف شد."

if [ "$PURGE" = 1 ]; then
  rm -rf "$DATA_DIR"
  rm -f /etc/sysctl.d/99-speedvpntunell.conf /etc/modules-load.d/speedvpntunell.conf
  for b in frps frpc backhaul xray; do
    rm -f "/usr/local/bin/${b}"
  done
  info "پوشه داده ${DATA_DIR}، فایل‌های sysctl/modules و باینری‌های موتورها حذف شدند."
else
  info "پوشه داده ${DATA_DIR} حفظ شد (برای حذف کامل: --purge)."
fi

say "حذف کامل شد"
info "نصب‌های systemd (frps/frpc/backhaul/xray) و قواعد فایروال دستی باقی می‌مانند و در صورت نیاز باید جداگانه پاک شوند."
