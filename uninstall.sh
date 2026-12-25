#!/bin/sh
set -eu

if [ "$(id -u)" -ne 0 ]; then
  printf '请使用 root 权限运行: sudo sh uninstall.sh\n' >&2
  exit 1
fi

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl disable --now toolbox-update.timer >/dev/null 2>&1 || true
  systemctl disable --now toolbox-update.service >/dev/null 2>&1 || true
  systemctl disable --now toolbox.service >/dev/null 2>&1 || true
  rm -f /etc/systemd/system/toolbox-update.timer /etc/systemd/system/toolbox-update.service /etc/systemd/system/toolbox.service
  systemctl daemon-reload >/dev/null 2>&1 || true
  systemctl reset-failed toolbox.service toolbox-update.service toolbox-update.timer >/dev/null 2>&1 || true
else
  rm -f /etc/systemd/system/toolbox-update.timer /etc/systemd/system/toolbox-update.service /etc/systemd/system/toolbox.service
fi

rm -f /usr/local/bin/toolbox /usr/local/bin/tb
if [ "${TOOLBOX_PURGE:-0}" = "1" ]; then
  rm -rf /etc/toolbox /var/backups/toolbox
  rm -f /etc/sysctl.d/99-toolbox-bbr.conf /etc/sysctl.d/99-toolbox-swap.conf
  echo "Miyuku Toolbox 已卸载，配置、备份与 sysctl 配置已清除。"
else
  echo "Miyuku Toolbox 已卸载，配置保留在 /etc/toolbox（如需清除: sudo env TOOLBOX_PURGE=1 sh uninstall.sh）。"
fi