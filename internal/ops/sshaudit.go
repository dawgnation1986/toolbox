package ops

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/dawgnation1986/toolbox/internal/system"
)

type SSHAuditResult struct {
	ConfigPath             string   `json:"config_path"`
	Ports                  []string `json:"ports"`
	ListenPorts            []int    `json:"listen_ports"`
	PermitRootLogin        string   `json:"permit_root_login"`
	PasswordAuthentication string   `json:"password_authentication"`
	PubkeyAuthentication   string   `json:"pubkey_authentication"`
	MaxAuthTries           string   `json:"max_auth_tries"`
	Issues                 []Issue  `json:"issues"`
}

const defaultSSHConfig = "/etc/ssh/sshd_config"

func parseSSHConfig(path string, depth int, values map[string]string, ports map[string]bool) {
	if depth > 4 {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, raw := range strings.Split(string(b), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// 去掉行内注释（sshd_config 值通常不含 #；简单处理）
		if idx := strings.Index(line, " #"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		val := strings.Trim(fields[1], `"`)
		if key == "include" {
			pattern := fields[1]
			if !filepath.IsAbs(pattern) {
				pattern = filepath.Join("/etc/ssh", pattern)
			}
			matches, _ := filepath.Glob(pattern)
			sort.Strings(matches)
			for _, m := range matches {
				parseSSHConfig(m, depth+1, values, ports)
			}
			continue
		}
		// OpenSSH 语义：同一配置项以第一次出现的值为准
		if key == "port" {
			ports[val] = true
			if _, ok := values["port"]; !ok {
				values["port"] = val
			}
			continue
		}
		if _, ok := values[key]; !ok {
			values[key] = val
		}
	}
}

// SSHAudit 检查 sshd 配置与监听端口，给出安全建议。
func SSHAudit() SSHAuditResult {
	values := map[string]string{}
	ports := map[string]bool{}
	parseSSHConfig(defaultSSHConfig, 0, values, ports)
	if len(ports) == 0 {
		ports["22"] = true
	}
	var portList []string
	for p := range ports {
		portList = append(portList, p)
	}
	sort.Strings(portList)

	get := func(key, def string) string {
		if v, ok := values[key]; ok && v != "" {
			return v
		}
		return def
	}
	res := SSHAuditResult{
		ConfigPath:             defaultSSHConfig,
		Ports:                  portList,
		PermitRootLogin:        get("permitrootlogin", "prohibit-password（默认）"),
		PasswordAuthentication: get("passwordauthentication", "yes（默认）"),
		PubkeyAuthentication:   get("pubkeyauthentication", "yes（默认）"),
		MaxAuthTries:           get("maxauthtries", "6（默认）"),
	}

	seen := map[int]bool{}
	for _, p := range system.ListeningPorts() {
		proc := strings.ToLower(p.Process)
		if strings.Contains(proc, "sshd") || strings.Contains(proc, "ssh") {
			if !seen[p.Port] {
				seen[p.Port] = true
				res.ListenPorts = append(res.ListenPorts, p.Port)
			}
		}
	}
	sort.Ints(res.ListenPorts)

	base := func(v string) string {
		v = strings.ToLower(strings.TrimSpace(v))
		if i := strings.IndexAny(v, "（("); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		return v
	}
	if prl := base(res.PermitRootLogin); prl == "yes" {
		res.Issues = append(res.Issues, Issue{Level: "warn", Title: "SSH 允许 root 直接登录", Detail: "PermitRootLogin yes 会放大被暴力破解的风险，建议改为 prohibit-password 或 no。"})
	}
	if pwa := base(res.PasswordAuthentication); pwa == "yes" {
		res.Issues = append(res.Issues, Issue{Level: "warn", Title: "SSH 开启了密码登录", Detail: "建议配置 SSH 公钥并设置 PasswordAuthentication no，仅保留密钥登录。"})
	}
	if pka := base(res.PubkeyAuthentication); pka == "no" {
		res.Issues = append(res.Issues, Issue{Level: "warn", Title: "SSH 公钥登录被关闭", Detail: "建议设置 PubkeyAuthentication yes，使用密钥登录更安全。"})
	}
	for _, p := range portList {
		if p == "22" {
			res.Issues = append(res.Issues, Issue{Level: "info", Title: "SSH 使用默认 22 端口", Detail: "默认端口容易被扫描，可考虑修改为高位端口并同步更新安全组。"})
		}
	}
	if tries, err := strconv.Atoi(base(res.MaxAuthTries)); err == nil && tries > 6 {
		res.Issues = append(res.Issues, Issue{Level: "info", Title: "MaxAuthTries 偏大", Detail: "建议设置为 3-6，减少单次连接的密码尝试次数。"})
	}
	if len(res.Issues) == 0 {
		res.Issues = append(res.Issues, Issue{Level: "ok", Title: "SSH 配置未发现明显风险", Detail: "未发现弱登录配置；仍建议保持 sshd 与系统及时更新。"})
	}
	return res
}
