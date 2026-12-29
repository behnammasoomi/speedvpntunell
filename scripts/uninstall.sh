#!/usr/bin/env bash
# SpeedVPN Tunnel Panel - uninstaller for Linux (systemd).
# All terminal output is English so it stays readable in any terminal.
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
die() { printf '\033[1;31m[error] %s\033[0m\n' "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
SpeedVPN Tunnel Panel uninstaller

Usage:
  uninstall.sh [--data-dir DIR] [--purge]

Options:
  --data-dir DIR   data directory (default: /etc/speedvpntunell)
  --purge          also delete the data directory, sysctl/module files and engine binaries
  -h, --help       show this help

Without --purge the data directory (nodes, tunnels and settings) is kept so it
can be restored later.
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --data-dir)
      [ "$#" -ge 2 ] || die "Option --data-dir requires a value"
      DATA_DIR="$2"; shift 2
      ;;
    --data-dir=*) DATA_DIR="${1#*=}"; shift ;;
    --purge) PURGE=1; shift ;;
    -h|--help|help) usage; exit 0 ;;
    *) die "Unknown option: $1" ;;
  esac
done

[ "$(id -u)" -eq 0 ] || die "This script must be run as root (or with sudo)."
command -v systemctl >/dev/null 2>&1 || info "systemctl was not found; only files will be removed."

say "Stopping and removing services"
for svc in $SERVICES; do
  if command -v systemctl >/dev/null 2>&1; then
    systemctl stop "$svc" >/dev/null 2>&1 || true
    systemctl disable "$svc" >/dev/null 2>&1 || true
  fi
  rm -f "/etc/systemd/system/${svc}.service"
  info "Removed service ${svc}."
done
if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload >/dev/null 2>&1 || true
  systemctl reset-failed >/dev/null 2>&1 || true
fi

rm -f "$INSTALL_BIN"
info "Removed binary ${INSTALL_BIN}."

if [ "$PURGE" = 1 ]; then
  rm -rf "$DATA_DIR"
  rm -f /etc/sysctl.d/99-speedvpntunell.conf /etc/modules-load.d/speedvpntunell.conf
  for b in frps frpc backhaul xray; do
    rm -f "/usr/local/bin/${b}"
  done
  info "Removed data directory ${DATA_DIR}, sysctl/module files and engine binaries."
else
  info "Kept data directory ${DATA_DIR} (use --purge to remove everything)."
fi

say "Uninstall complete"
info "Manually installed systemd services (frps/frpc/backhaul/xray) and firewall rules remain and must be removed separately if needed."
