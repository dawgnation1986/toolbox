#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  printf '请使用 root 权限运行: sudo sh uninstall.sh\n' >&2
  exit 1
fi

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl disable --now toolbox.service >/dev/null 2>&1 || true
  rm -f /etc/systemd/system/toolbox.service
  systemctl daemon-reload >/dev/null 2>&1 || true
fi

rm -f /usr/local/bin/toolbox /usr/local/bin/tb
if [ "${TOOLBOX_PURGE:-0}" = "1" ]; then
  rm -rf /etc/toolbox
  echo "Miyuku Toolbox 已卸载，配置已清除。"
else
  echo "Miyuku Toolbox 已卸载，配置保留在 /etc/toolbox（如需清除: sudo TOOLBOX_PURGE=1 sh uninstall.sh）。"
fi