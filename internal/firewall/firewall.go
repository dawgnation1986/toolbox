package firewall

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Report 描述某个 TCP 端口的放行现状与操作指引。
type Report struct {
	Port          int      `json:"port"`
	Backend       string   `json:"backend"`
	BackendActive bool     `json:"backend_active"`
	AllowsPort    bool     `json:"allows_port"`
	Panel         string   `json:"panel"`
	PanelPort     int      `json:"panel_port,omitempty"`
	Provider      string   `json:"provider"`
	AutoAllowed   bool     `json:"auto_allowed"`
	AllowedBy     []string `json:"allowed_by,omitempty"`
	AutoMessage   string   `json:"auto_message"`
	Steps         []string `json:"steps"`
}

func run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// DetectProviderFrom 根据 DMI 厂商 / 产品名识别云厂商。
func DetectProviderFrom(vendor, product string) string {
	s := strings.ToLower(vendor + " " + product)
	switch {
	case containsAny(s, "alibaba", "aliyun"):
		return "阿里云"
	case containsAny(s, "tencent"):
		return "腾讯云"
	case containsAny(s, "huawei"):
		return "华为云"
	case containsAny(s, "volcengine", "volces", "bytedance", "vefaas"):
		return "火山引擎"
	case containsAny(s, "amazon", "aws"):
		return "AWS"
	case containsAny(s, "google"):
		return "Google Cloud"
	case containsAny(s, "microsoft", "azure"):
		return "Azure"
	case containsAny(s, "oracle"):
		return "Oracle Cloud"
	case containsAny(s, "digitalocean"):
		return "DigitalOcean"
	case containsAny(s, "vultr"):
		return "Vultr"
	case containsAny(s, "baidu"):
		return "百度智能云"
	case containsAny(s, "ucloud"):
		return "UCloud"
	case containsAny(s, "jdcloud", "jcloud", "jd.com"):
		return "京东云"
	case containsAny(s, "qingcloud"):
		return "青云"
	case containsAny(s, "linode", "akamai"):
		return "Akamai / Linode"
	case containsAny(s, "hetzner"):
		return "Hetzner"
	case containsAny(s, "vmware"):
		return "VMware 虚拟机"
	case containsAny(s, "qemu", "kvm"):
		return "KVM 虚拟机"
	case containsAny(s, "xen"):
		return "Xen 虚拟机"
	case containsAny(s, "openstack"):
		return "OpenStack"
	default:
		return ""
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func DetectProvider() string {
	vendor := readTrim("/sys/class/dmi/id/sys_vendor")
	product := readTrim("/sys/class/dmi/id/product_name")
	board := readTrim("/sys/class/dmi/id/board_vendor")
	if p := DetectProviderFrom(vendor, product+" "+board); p != "" {
		return p
	}
	return "未识别的云厂商（独立服务器或普通虚拟机）"
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// DetectPanel 检测常见的服务器管理面板。
func DetectPanel() (string, int) {
	if dirExists("/www/server/panel") || commandExists("bt") {
		port := 8888
		if b, err := os.ReadFile("/www/server/panel/data/port.pl"); err == nil {
			if p, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && p > 0 && p < 65536 {
				port = p
			}
		}
		return "宝塔 / aaPanel 面板", port
	}
	if dirExists("/opt/1panel") || commandExists("1pctl") {
		port := 0
		if commandExists("1pctl") {
			if out, err := run("1pctl", "user-info"); err == nil {
				if m := regexp.MustCompile(`:(\d{2,5})`).FindStringSubmatch(out); len(m) == 2 {
					if p, err := strconv.Atoi(m[1]); err == nil && p > 0 && p < 65536 {
						port = p
					}
				}
			}
		}
		return "1Panel", port
	}
	return "", 0
}

// ufwActive 解析 ufw status 输出（兼容中文环境）。
func ufwActive(out string) bool {
	low := strings.ToLower(out)
	if strings.Contains(low, "status: active") || strings.Contains(out, "状态：活动") || strings.Contains(out, "状态: 活动") {
		return true
	}
	return false
}

// ufwAllows 判断 ufw status 输出中是否有端口放行规则。
func ufwAllows(out string, port int) bool {
	portStr := strconv.Itoa(port)
	for _, line := range strings.Split(out, "\n") {
		low := strings.ToLower(line)
		if !strings.Contains(low, "allow") && !strings.Contains(line, "允许") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		first := fields[0]
		if first == portStr || first == portStr+"/tcp" || strings.HasSuffix(first, ":"+portStr) {
			return true
		}
		if strings.HasPrefix(first, portStr+"/") {
			return true
		}
	}
	return false
}

// iptablesFiltering 判断 iptables INPUT 链是否存在实际过滤规则。
func iptablesFiltering(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "-P INPUT") {
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[2] != "ACCEPT" {
				return true
			}
		}
		if strings.HasPrefix(line, "-A INPUT") {
			return true
		}
	}
	return false
}

func iptablesAllows(out string, port int) bool {
	policyAccept := false
	portRule := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "-P INPUT") {
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[2] == "ACCEPT" {
				policyAccept = true
			}
		}
		if strings.HasPrefix(line, "-A INPUT") && strings.Contains(line, "--dport "+strconv.Itoa(port)) && strings.Contains(line, "-j ACCEPT") {
			portRule = true
		}
	}
	return policyAccept || portRule
}

func nftAllows(out string, port int) bool {
	portStr := strconv.Itoa(port)
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "dport") && strings.Contains(line, portStr) && strings.Contains(line, "accept") {
			return true
		}
	}
	return false
}

func detectFirewall(port int) (backend string, active bool, allows bool) {
	if commandExists("ufw") {
		if out, err := run("ufw", "status"); err == nil && len(out) > 0 {
			a := ufwActive(out)
			return "ufw", a, !a || ufwAllows(out, port)
		}
	}
	if commandExists("firewall-cmd") {
		if out, err := run("firewall-cmd", "--state"); err == nil || strings.Contains(strings.ToLower(out), "running") {
			a := strings.Contains(strings.ToLower(out), "running")
			allows := !a
			if a {
				if _, qerr := run("firewall-cmd", "--query-port", fmt.Sprintf("%d/tcp", port)); qerr == nil {
					allows = true
				}
			}
			return "firewalld", a, allows
		}
	}
	if commandExists("nft") {
		if out, err := run("nft", "list", "ruleset"); err == nil && strings.TrimSpace(out) != "" {
			return "nftables", true, nftAllows(out, port)
		}
	}
	if commandExists("iptables") {
		if out, err := run("iptables", "-S", "INPUT"); err == nil {
			if iptablesFiltering(out) {
				return "iptables", true, iptablesAllows(out, port)
			}
			return "iptables（未配置过滤规则）", false, true
		}
	}
	return "未检测到本机防火墙", false, true
}

func panelStep(panel string, panelPort, port int) string {
	switch {
	case strings.Contains(panel, "宝塔"):
		portHint := ""
		if panelPort > 0 {
			portHint = fmt.Sprintf("（面板端口 %d）", panelPort)
		}
		return fmt.Sprintf("服务器面板：已检测到宝塔 / aaPanel%s → 宝塔面板左侧「安全」→ 防火墙 → 放行端口 → 填 %d → 备注 toolbox → 确定；aaPanel 进入 Security → Firewall → Add port %d/TCP。", portHint, port, port)
	case panel == "1Panel":
		portHint := ""
		if panelPort > 0 {
			portHint = fmt.Sprintf("（面板端口 %d）", panelPort)
		}
		return fmt.Sprintf("服务器面板：已检测到 1Panel%s → 左侧「主机」→「防火墙」→ 创建规则 → 协议 TCP、端口 %d、策略放行。", portHint, port)
	default:
		return fmt.Sprintf("服务器面板：未检测到宝塔 / 1Panel；如使用其他面板，请在其「安全 / 防火墙」菜单放行 TCP %d。", port)
	}
}

func providerStep(provider string, port int) string {
	switch provider {
	case "阿里云":
		return fmt.Sprintf("云安全组：阿里云控制台 → 云服务器 ECS（或轻量应用服务器）→ 找到实例 → 安全组 / 防火墙 → 入方向 → 添加规则：协议 TCP、端口 %d、授权对象 0.0.0.0/0。", port)
	case "腾讯云":
		return fmt.Sprintf("云安全组：腾讯云控制台 → 云服务器 CVM → 安全组 → 入站规则；如果是轻量应用服务器 → 防火墙 → 添加规则 → 放行 TCP %d。", port)
	case "华为云":
		return fmt.Sprintf("云安全组：华为云控制台 → 弹性云服务器 → 安全组 → 入方向规则 → 添加规则：协议 TCP、端口 %d、源地址 0.0.0.0/0。", port)
	case "火山引擎":
		return fmt.Sprintf("云安全组：火山引擎控制台 → 云服务器 → 实例 → 安全组 → 入方向 → 添加规则：协议 TCP、端口 %d、源地址 0.0.0.0/0。", port)
	case "AWS":
		return fmt.Sprintf("云安全组：AWS 控制台 → EC2 → Security Groups → 选择实例安全组 → Inbound rules → Edit inbound rules → Add rule：Custom TCP、Port %d、Source 0.0.0.0/0。", port)
	case "Google Cloud":
		return fmt.Sprintf("云防火墙：Google Cloud 控制台 → VPC network → Firewall → Create firewall rule → Ingress，Targets 选全部或该实例，TCP 端口 %d，Source 0.0.0.0/0。", port)
	case "Azure":
		return fmt.Sprintf("云安全组：Azure 门户 → 虚拟机 → 网络 → 入站端口规则 → 添加规则：TCP、端口 %d、源 Any。", port)
	case "Oracle Cloud":
		return fmt.Sprintf("云安全组：Oracle Cloud 控制台 → VCN → Security Lists 或 NSG → Add Ingress Rules：TCP、Destination Port %d、Source CIDR 0.0.0.0/0。", port)
	case "DigitalOcean":
		return fmt.Sprintf("云防火墙：DigitalOcean 控制台 → Networking → Firewalls → Inbound Rules → 添加 TCP %d，来源 Anywhere。", port)
	case "Vultr":
		return fmt.Sprintf("云防火墙：Vultr 控制台 → Products → Network → Firewall → Add Rule → TCP、端口 %d、来源 Anywhere。", port)
	case "百度智能云":
		return fmt.Sprintf("云安全组：百度智能云控制台 → 云服务器 BCC → 安全组 → 入方向 → 添加规则放行 TCP %d。", port)
	case "UCloud":
		return fmt.Sprintf("云安全组：UCloud 控制台 → 云主机 → 安全组 → 入站规则 → 添加规则放行 TCP %d。", port)
	case "京东云":
		return fmt.Sprintf("云安全组：京东云控制台 → 云主机 → 安全组 → 入方向规则 → 添加规则放行 TCP %d。", port)
	case "Hetzner":
		return fmt.Sprintf("云防火墙：Hetzner Cloud 控制台 → Firewalls → Inbound → 添加 TCP 端口 %d，来源 Anywhere。", port)
	default:
		return fmt.Sprintf("云安全组：登录服务器提供商控制台 → 找到本实例的「安全组」或「防火墙」→ 添加入方向规则：协议 TCP、端口 %d、来源 0.0.0.0/0（只允许自己访问时可填自己的 IP）。", port)
	}
}

func localStep(backend string, active bool, port int) string {
	switch backend {
	case "ufw":
		if active {
			return fmt.Sprintf("服务器本机防火墙：ufw 已启用 → 放行命令 ufw allow %d/tcp（本工具会先尝试自动执行）。", port)
		}
		return "服务器本机防火墙：检测到 ufw 但未启用，无需在服务器内放行。"
	case "firewalld":
		if active {
			return fmt.Sprintf("服务器本机防火墙：firewalld 已启用 → 放行命令 firewall-cmd --permanent --add-port=%d/tcp && firewall-cmd --reload（本工具会先尝试自动执行）。", port)
		}
		return "服务器本机防火墙：检测到 firewalld 但未运行，无需在服务器内放行。"
	case "iptables":
		if active {
			return fmt.Sprintf("服务器本机防火墙：iptables 存在过滤规则 → 放行命令 iptables -I INPUT -p tcp --dport %d -j ACCEPT（本工具会先尝试自动执行；重启后可能失效）。", port)
		}
		return "服务器本机防火墙：iptables 未配置过滤规则（默认 ACCEPT），无需在服务器内放行。"
	case "nftables":
		return fmt.Sprintf("服务器本机防火墙：nftables 存在规则 → 需手动放行，例如 nft add rule inet filter input tcp dport %d accept（表 / 链名称以 nft list ruleset 为准）。", port)
	default:
		return "服务器本机防火墙：未检测到已启用的 ufw / firewalld / iptables 规则，服务器内部一般无需额外放行。"
	}
}

func buildSteps(port int, backend string, active bool, panel string, panelPort int, provider string) []string {
	return []string{
		localStep(backend, active, port),
		panelStep(panel, panelPort, port),
		providerStep(provider, port),
		fmt.Sprintf("验证：放行后从外部访问 http://<服务器IP>:%d/；也可以用 toolbox tcp <服务器IP> %d 检测端口连通性。", port, port),
	}
}

// Inspect 只检测，不修改防火墙。
func Inspect(port int) Report {
	backend, active, allows := detectFirewall(port)
	panel, panelPort := DetectPanel()
	provider := DetectProvider()
	r := Report{
		Port:          port,
		Backend:       backend,
		BackendActive: active,
		AllowsPort:    allows,
		Panel:         panel,
		PanelPort:     panelPort,
		Provider:      provider,
		AllowedBy:     []string{},
	}
	if allows {
		r.AutoMessage = "本机防火墙已放行该端口，或未启用本机防火墙过滤，无需在服务器内重复放行。"
	} else {
		r.AutoMessage = "本机防火墙尚未放行该端口，可自动尝试放行。"
	}
	r.Steps = buildSteps(port, backend, active, panel, panelPort, provider)
	return r
}

// Open 尝试自动放行本机防火墙端口，并返回放行结果和面板 / 云厂商指引。
func Open(port int) Report {
	r := Inspect(port)
	if r.AllowsPort {
		return r
	}

	var added []string
	var failures []string
	switch r.Backend {
	case "ufw":
		if out, err := run("ufw", "allow", fmt.Sprintf("%d/tcp", port)); err != nil {
			failures = append(failures, fmt.Sprintf("ufw 放行失败: %s", firstLine(out, err)))
		} else {
			added = append(added, "ufw")
		}
	case "firewalld":
		if out, err := run("firewall-cmd", "--permanent", fmt.Sprintf("--add-port=%d/tcp", port)); err != nil {
			failures = append(failures, fmt.Sprintf("firewalld 添加规则失败: %s", firstLine(out, err)))
			break
		}
		if out, err := run("firewall-cmd", "--reload"); err != nil {
			failures = append(failures, fmt.Sprintf("firewalld 重载失败: %s", firstLine(out, err)))
			break
		}
		added = append(added, "firewalld")
	case "iptables":
		if _, err := run("iptables", "-C", "INPUT", "-p", "tcp", "--dport", strconv.Itoa(port), "-j", "ACCEPT"); err != nil {
			if out, err := run("iptables", "-I", "INPUT", "1", "-p", "tcp", "--dport", strconv.Itoa(port), "-j", "ACCEPT"); err != nil {
				failures = append(failures, fmt.Sprintf("iptables 添加规则失败: %s", firstLine(out, err)))
			} else {
				added = append(added, "iptables（重启后可能失效）")
			}
		}
	case "nftables":
		failures = append(failures, "检测到 nftables 自定义规则，自动放行可能因表/链名称不同而失败，请手动放行")
	default:
		return r
	}

	// 重新检测防火墙状态
	backend, active, allows := detectFirewall(port)
	r.Backend, r.BackendActive, r.AllowsPort = backend, active, allows
	r.AllowedBy = added
	r.AutoAllowed = len(added) > 0
	if len(added) > 0 {
		r.AutoMessage = fmt.Sprintf("已自动放行本机防火墙：%s（TCP %d）。", strings.Join(added, "、"), port)
	} else if len(failures) > 0 {
		r.AutoMessage = "自动放行未成功：" + strings.Join(failures, "；") + "。请按下面的指引手动放行。"
	}
	r.Steps = buildSteps(port, r.Backend, r.BackendActive, r.Panel, r.PanelPort, r.Provider)
	return r
}

func firstLine(out string, err error) string {
	if out != "" {
		if i := strings.IndexByte(out, '\n'); i >= 0 {
			out = out[:i]
		}
		return fmt.Sprintf("%s (%v)", strings.TrimSpace(out), err)
	}
	return err.Error()
}
