package ops

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type PackageInfo struct {
	Manager     string   `json:"manager"`
	Available   bool     `json:"available"`
	UpdateCount int      `json:"update_count"`
	Updates     []string `json:"updates"`
	Checked     bool     `json:"checked"`
	Message     string   `json:"message,omitempty"`
}

// PackageManager 检测系统包管理器：apt / dnf / yum。
func PackageManager() string {
	for _, m := range []string{"apt-get", "dnf", "yum"} {
		if commandExists(m) {
			return m
		}
	}
	return ""
}

// PackageUpdates 检查可更新的软件包数量（只读，不修改系统）。
func PackageUpdates() PackageInfo {
	m := PackageManager()
	info := PackageInfo{Manager: m, Updates: []string{}}
	if m == "" {
		info.Message = "未检测到 apt / dnf / yum 包管理器"
		return info
	}
	info.Available = true
	switch m {
	case "apt-get":
		out, err := runTimeout(20*time.Second, "apt", "list", "--upgradable")
		if err != nil && out == "" {
			info.Message = "读取可更新列表失败（可能尚未执行 apt update）：" + err.Error()
			return info
		}
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "Listing") || strings.Contains(line, "upgradable from:") {
				continue
			}
			if idx := strings.Index(line, "/"); idx > 0 {
				rest := line[idx+1:]
				name := strings.Fields(rest)[0]
				info.Updates = append(info.Updates, name)
			}
		}
		info.Checked = true
		info.UpdateCount = len(info.Updates)
		if info.UpdateCount == 0 {
			info.Message = "软件源缓存中没有可更新包（可先执行更新软件源缓存）"
		}
	case "dnf", "yum":
		out, err := runTimeout(25*time.Second, m, "-q", "check-update")
		exitCode := 0
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		}
		if err != nil && exitCode != 100 {
			info.Message = "检查更新失败：" + strings.TrimSpace(out+" "+err.Error())
			return info
		}
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 3 && strings.Contains(fields[1], ".") && !strings.HasPrefix(line, " ") {
				info.Updates = append(info.Updates, fields[0])
			}
		}
		info.Checked = true
		info.UpdateCount = len(info.Updates)
	}
	if len(info.Updates) > 300 {
		info.Updates = info.Updates[:300]
	}
	return info
}

var pkgNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._:@-]*$`)

// RunPackageAction 执行软件包操作：update / upgrade / install / remove / autoremove / clean。
func RunPackageAction(action, pkg string) (string, error) {
	m := PackageManager()
	if m == "" {
		return "", errors.New("未检测到 apt / dnf / yum 包管理器")
	}
	pkg = strings.TrimSpace(pkg)
	if pkg != "" && !pkgNameRe.MatchString(pkg) {
		return "", errors.New("软件包名称不合法")
	}
	var cmd string
	var args []string
	switch m {
	case "apt-get":
		env := append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
		switch action {
		case "update":
			cmd, args = "apt-get", []string{"update", "-y"}
		case "upgrade":
			cmd, args = "apt-get", []string{"upgrade", "-y"}
		case "install":
			if pkg == "" {
				return "", errors.New("请填写要安装的软件包名称")
			}
			cmd, args = "apt-get", []string{"install", "-y", pkg}
		case "remove":
			if pkg == "" {
				return "", errors.New("请填写要卸载的软件包名称")
			}
			cmd, args = "apt-get", []string{"remove", "-y", pkg}
		case "autoremove":
			cmd, args = "apt-get", []string{"autoremove", "-y"}
		case "clean":
			out1, err := runTimeout(120*time.Second, "apt-get", "clean")
			if err != nil {
				return out1, err
			}
			out2, err := runTimeout(120*time.Second, "apt-get", "autoclean", "-y")
			return strings.TrimSpace(out1 + "\n" + out2), err
		default:
			return "", errors.New("不支持的操作：" + action)
		}
		return runPkgEnv(600*time.Second, env, cmd, args...)
	case "dnf", "yum":
		switch action {
		case "update":
			cmd, args = m, []string{"makecache"}
		case "upgrade":
			cmd, args = m, []string{"-y", "upgrade"}
		case "install":
			if pkg == "" {
				return "", errors.New("请填写要安装的软件包名称")
			}
			cmd, args = m, []string{"-y", "install", pkg}
		case "remove":
			if pkg == "" {
				return "", errors.New("请填写要卸载的软件包名称")
			}
			cmd, args = m, []string{"-y", "remove", pkg}
		case "autoremove":
			cmd, args = m, []string{"-y", "autoremove"}
		case "clean":
			cmd, args = m, []string{"clean", "all"}
		default:
			return "", errors.New("不支持的操作：" + action)
		}
		return runPkgEnv(600*time.Second, nil, cmd, args...)
	}
	return "", errors.New("未知的包管理器")
}

func runPkgEnv(timeout time.Duration, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if len(env) > 0 {
		cmd.Env = env
	}
	out, err := cmd.CombinedOutput()
	text := string(out)
	// 只保留尾部，避免返回过大
	if len(text) > 12000 {
		text = "…(前面的输出已省略)…\n" + text[len(text)-12000:]
	}
	if err != nil {
		if strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text), errors.New(err.Error())
		}
		return "", err
	}
	return strings.TrimSpace(text), nil
}
