package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/sysd"
)

func systemdUnavailableReason() string {
	if os.Geteuid() != 0 {
		return "当前不是 root 用户（请使用 sudo toolbox 运行）"
	}
	if os.Getenv("TOOLBOX_CONFIG") != "" {
		return "设置了 TOOLBOX_CONFIG 环境变量，Toolbox 不会操作 systemd（执行 unset TOOLBOX_CONFIG 后再运行 sudo toolbox）"
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return "系统未安装 systemctl（Debian/Ubuntu：sudo apt install -y systemd systemd-sysv）"
	}
	if st, err := os.Stat("/run/systemd/system"); err != nil || !st.IsDir() {
		return "系统不是由 systemd 启动（PID 1 不是 systemd，常见于容器 / OpenVZ / chroot），容器内无法开启 systemd"
	}
	return ""
}

func panelAddr(cfg config.Config) string {
	return net.JoinHostPort(cfg.Panel.Listen, strconv.Itoa(cfg.Panel.Port))
}

func panelListening(cfg config.Config) bool {
	host := cfg.Panel.Listen
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(cfg.Panel.Port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func panelSystemdFixCommand(cfg config.Config) string {
	return fmt.Sprintf("sudo toolbox panel enable --listen %s --port %d", cfg.Panel.Listen, cfg.Panel.Port)
}

func panelSystemdHint(cfg config.Config) string {
	if !cfg.Panel.Enabled {
		return ""
	}
	if useSystemd() && !sysd.WriterExists() {
		return "已检测到 systemd，但还没写入工具箱服务；执行 " + panelSystemdFixCommand(cfg) + " 即可写入并启动 systemd 服务"
	}
	if useSystemd() && sysd.WriterExists() {
		if !panelListening(cfg) {
			return "systemd 服务未运行：执行 sudo systemctl start toolbox.service，或 " + panelSystemdFixCommand(cfg)
		}
		return ""
	}
	reason := systemdUnavailableReason()
	if reason != "" {
		return reason
	}
	return "当前未启用 systemd 托管；执行 " + panelSystemdFixCommand(cfg) + " 可重新写入并启动 systemd 服务"
}
