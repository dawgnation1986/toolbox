package ops

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
)

type ServiceInfo struct {
	Name        string `json:"name"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Description string `json:"description"`
}

// SystemdAvailable 判断当前系统是否由 systemd 管理。
func SystemdAvailable() bool {
	return systemdRunning()
}

// Services 列出所有 systemd 服务（失败 / 运行中优先）。
func Services() ([]ServiceInfo, error) {
	if !systemdRunning() {
		return nil, errors.New("未检测到 systemd（当前环境可能使用了其它 init 或被容器限制）")
	}
	out, err := runTimeout(8*time.Second, "systemctl", "list-units", "--type=service", "--all", "--no-pager", "--no-legend", "--plain")
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, errors.New("读取服务列表失败：" + err.Error())
	}
	var list []ServiceInfo
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimLeft(raw, "●* \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 || !strings.HasSuffix(fields[0], ".service") {
			continue
		}
		desc := ""
		// 描述可能包含空格，取字段后剩余部分
		rest := strings.TrimSpace(line)
		for i := 0; i < 4; i++ {
			if idx := strings.IndexAny(rest, " \t"); idx >= 0 {
				rest = strings.TrimLeft(rest[idx:], " \t")
			}
		}
		desc = rest
		list = append(list, ServiceInfo{Name: fields[0], Load: fields[1], Active: fields[2], Sub: fields[3], Description: desc})
	}
	rank := func(s ServiceInfo) int {
		switch {
		case s.Active == "failed":
			return 0
		case s.Active == "active" && s.Sub == "running":
			return 1
		case s.Active == "active":
			return 2
		case s.Active == "activating":
			return 3
		case s.Active == "inactive":
			return 4
		default:
			return 5
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		ri, rj := rank(list[i]), rank(list[j])
		if ri != rj {
			return ri < rj
		}
		return list[i].Name < list[j].Name
	})
	return list, nil
}

var serviceNameRe = regexp.MustCompile(`^[A-Za-z0-9_.@:-]+$`)

var serviceActions = map[string]bool{
	"start": true, "stop": true, "restart": true, "reload": true,
	"enable": true, "disable": true, "enable-now": true,
}

// ServiceAction 对指定服务执行 start/stop/restart/reload/enable/disable。
func ServiceAction(name, action string) (string, error) {
	if !systemdRunning() {
		return "", errors.New("未检测到 systemd，无法管理服务")
	}
	name = strings.TrimSpace(name)
	if !strings.HasSuffix(name, ".service") {
		name += ".service"
	}
	if !serviceNameRe.MatchString(name) {
		return "", errors.New("服务名称不合法")
	}
	if !serviceActions[action] {
		return "", errors.New("不支持的操作：" + action)
	}
	args := []string{action, name}
	if action == "enable-now" {
		args = []string{"enable", "--now", name}
	}
	out, err := runTimeout(45*time.Second, "systemctl", args...)
	if err != nil {
		if out != "" {
			return "", errors.New(strings.TrimSpace(out))
		}
		return "", err
	}
	return strings.TrimSpace(out), nil
}
