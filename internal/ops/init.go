package ops

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type InitStatus struct {
	Timezone   string `json:"timezone"`
	NTP        string `json:"ntp"`
	BBREnabled bool   `json:"bbr_enabled"`
	Congestion string `json:"congestion"`
	Qdisc      string `json:"qdisc"`
	Swappiness string `json:"swappiness"`
	BBRConfig  bool   `json:"bbr_config_file"`
	SwapConfig bool   `json:"swap_config_file"`
}

const (
	bbrConfigPath  = "/etc/sysctl.d/99-toolbox-bbr.conf"
	swapConfigPath = "/etc/sysctl.d/99-toolbox-swap.conf"
)

func readFirst(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// GetInitStatus 读取时区、NTP、BBR、swappiness 等系统初始化状态。
func GetInitStatus() InitStatus {
	st := InitStatus{
		Timezone:   readFirst("/etc/timezone"),
		Congestion: readFirst("/proc/sys/net/ipv4/tcp_congestion_control"),
		Qdisc:      readFirst("/proc/sys/net/core/default_qdisc"),
		Swappiness: readFirst("/proc/sys/vm/swappiness"),
	}
	if st.Timezone == "" {
		if out, err := runTimeout(3*time.Second, "timedatectl", "show", "-p", "Timezone", "--value"); err == nil {
			st.Timezone = strings.TrimSpace(out)
		} else if target, err := os.Readlink("/etc/localtime"); err == nil {
			if idx := strings.Index(target, "zoneinfo/"); idx >= 0 {
				st.Timezone = target[idx+len("zoneinfo/"):]
			}
		}
	}
	if out, err := runTimeout(3*time.Second, "timedatectl", "show", "-p", "NTP", "--value"); err == nil {
		st.NTP = strings.TrimSpace(out)
	} else {
		st.NTP = "未知"
	}
	st.BBREnabled = st.Congestion == "bbr"
	if _, err := os.Stat(bbrConfigPath); err == nil {
		st.BBRConfig = true
	}
	if _, err := os.Stat(swapConfigPath); err == nil {
		st.SwapConfig = true
	}
	return st
}

var tzRe = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+)*$`)

// SetTimezone 设置系统时区（例如 Asia/Shanghai）。
func SetTimezone(tz string) (string, error) {
	tz = strings.TrimSpace(tz)
	if !tzRe.MatchString(tz) {
		return "", errors.New("时区格式不合法，例如 Asia/Shanghai")
	}
	if _, err := os.Stat(filepath.Join("/usr/share/zoneinfo", tz)); err != nil {
		return "", fmt.Errorf("系统没有该时区数据：%s", tz)
	}
	if commandExists("timedatectl") {
		if out, err := runTimeout(5*time.Second, "timedatectl", "set-timezone", tz); err != nil {
			return "", fmt.Errorf("设置时区失败：%s", strings.TrimSpace(out+" "+err.Error()))
		}
		return "时区已设置为 " + tz, nil
	}
	if err := exec.Command("ln", "-sf", filepath.Join("/usr/share/zoneinfo", tz), "/etc/localtime").Run(); err != nil {
		return "", fmt.Errorf("设置时区失败：%w", err)
	}
	_ = os.WriteFile("/etc/timezone", []byte(tz+"\n"), 0o644)
	return "时区已设置为 " + tz, nil
}

// EnableNTP 开启 systemd 时间同步。
func EnableNTP() (string, error) {
	if !commandExists("timedatectl") {
		return "", errors.New("未检测到 timedatectl（可能未使用 systemd）")
	}
	if out, err := runTimeout(10*time.Second, "timedatectl", "set-ntp", "true"); err != nil {
		return "", fmt.Errorf("开启 NTP 失败：%s", strings.TrimSpace(out+" "+err.Error()))
	}
	return "NTP 时间同步已开启", nil
}

// EnableBBR 写入 sysctl 配置并启用 BBR 拥塞控制。
func EnableBBR() (string, error) {
	if _, err := os.Stat("/proc/sys/net/ipv4/tcp_congestion_control"); err != nil {
		return "", errors.New("当前内核不支持通过 sysctl 配置拥塞控制")
	}
	if commandExists("modprobe") {
		_, _ = runTimeout(5*time.Second, "modprobe", "tcp_bbr")
	}
	content := "# Created by Miyuku Toolbox\nnet.core.default_qdisc=fq\nnet.ipv4.tcp_congestion_control=bbr\n"
	if err := os.WriteFile(bbrConfigPath, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("写入 %s 失败：%w", bbrConfigPath, err)
	}
	if commandExists("sysctl") {
		if out, err := runTimeout(10*time.Second, "sysctl", "--system"); err != nil {
			return "", fmt.Errorf("应用 sysctl 配置失败：%s", strings.TrimSpace(out+" "+err.Error()))
		}
	} else {
		_ = os.WriteFile("/proc/sys/net/core/default_qdisc", []byte("fq\n"), 0o644)
		_ = os.WriteFile("/proc/sys/net/ipv4/tcp_congestion_control", []byte("bbr\n"), 0o644)
	}
	now := readFirst("/proc/sys/net/ipv4/tcp_congestion_control")
	if now != "bbr" {
		return "", fmt.Errorf("配置已写入，但内核当前拥塞控制为 %q（可能内核不支持 BBR）", now)
	}
	return "BBR 已开启（拥塞控制 bbr，队列 fq）", nil
}

// SetSwappiness 永久设置 vm.swappiness（0-100）。
func SetSwappiness(n int) (string, error) {
	if n < 0 || n > 100 {
		return "", errors.New("swappiness 范围是 0-100")
	}
	if err := os.WriteFile(swapConfigPath, []byte(fmt.Sprintf("# Created by Miyuku Toolbox\nvm.swappiness=%d\n", n)), 0o644); err != nil {
		return "", fmt.Errorf("写入配置失败：%w", err)
	}
	if commandExists("sysctl") {
		if out, err := runTimeout(5*time.Second, "sysctl", "-w", "vm.swappiness="+strconv.Itoa(n)); err != nil {
			return "", fmt.Errorf("应用失败：%s", strings.TrimSpace(out+" "+err.Error()))
		}
	} else {
		_ = os.WriteFile("/proc/sys/vm/swappiness", []byte(strconv.Itoa(n)+"\n"), 0o644)
	}
	return fmt.Sprintf("vm.swappiness 已设置为 %d（已写入 %s）", n, swapConfigPath), nil
}
