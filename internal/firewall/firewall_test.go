package firewall

import (
	"strings"
	"testing"
)

func TestUFWParsing(t *testing.T) {
	enabled := "Status: active\n\nTo                         Action      From\n--                         ------      ----\n22/tcp                     ALLOW       Anywhere\n8848/tcp                   ALLOW       Anywhere\n"
	if !ufwActive(enabled) {
		t.Fatal("expected active")
	}
	if !ufwAllows(enabled, 8848) || !ufwAllows(enabled, 22) {
		t.Fatal("expected 8848 and 22 allowed")
	}
	if ufwAllows(enabled, 9000) {
		t.Fatal("9000 should not be allowed")
	}
	zh := "状态：活动\n22/tcp                     允许                     任何位置\n"
	if !ufwActive(zh) || !ufwAllows(zh, 22) {
		t.Fatal("chinese ufw status not parsed")
	}
	if ufwActive("Status: inactive") {
		t.Fatal("inactive should be false")
	}
}

func TestIptablesParsing(t *testing.T) {
	empty := "-P INPUT ACCEPT\n-P FORWARD ACCEPT\n-P OUTPUT ACCEPT\n"
	if iptablesFiltering(empty) {
		t.Fatal("default policies should not count as filtering")
	}
	if !iptablesAllows(empty, 8848) {
		t.Fatal("policy ACCEPT should allow")
	}
	drop := "-P INPUT DROP\n-A INPUT -p tcp --dport 22 -j ACCEPT\n"
	if !iptablesFiltering(drop) {
		t.Fatal("DROP policy should count as filtering")
	}
	if iptablesAllows(drop, 8848) {
		t.Fatal("8848 should not be allowed")
	}
	if !iptablesAllows(drop, 22) {
		t.Fatal("22 should be allowed")
	}
}

func TestDetectProviderFrom(t *testing.T) {
	cases := [][3]string{
		{"Alibaba Cloud", "ECS", "阿里云"},
		{"Tencent Cloud", "CVM", "腾讯云"},
		{"Huawei", "KVM", "华为云"},
		{"Amazon EC2", "t3.micro", "AWS"},
		{"Google", "Google Compute Engine", "Google Cloud"},
		{"Oracle Corporation", "Standard PC", "Oracle Cloud"},
		{"VMware, Inc.", "VMware Virtual Platform", "VMware 虚拟机"},
	}
	for _, c := range cases {
		if got := DetectProviderFrom(c[0], c[1]); got != c[2] {
			t.Errorf("DetectProviderFrom(%q,%q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
	if got := DetectProviderFrom("Unknown Vendor", "Unknown Product"); got != "" {
		t.Errorf("unknown provider = %q", got)
	}
}

func TestBuildSteps(t *testing.T) {
	steps := buildSteps(8848, "ufw", true, "宝塔 / aaPanel 面板", 8888, "阿里云")
	joined := strings.Join(steps, "\n")
	for _, want := range []string{"ufw allow 8848/tcp", "宝塔面板左侧「安全」", "阿里云控制台", "toolbox tcp"} {
		if !strings.Contains(joined, want) {
			t.Errorf("steps missing %q:\n%s", want, joined)
		}
	}
	steps1 := strings.Join(buildSteps(8848, "未检测到本机防火墙", false, "1Panel", 8090, "腾讯云"), "\n")
	for _, want := range []string{"1Panel", "主机", "腾讯云", "轻量应用服务器"} {
		if !strings.Contains(steps1, want) {
			t.Errorf("1panel/tencent steps missing %q:\n%s", want, steps1)
		}
	}
}

func TestInspect(t *testing.T) {
	r := Inspect(18848)
	if r.Port != 18848 {
		t.Fatalf("port = %d", r.Port)
	}
	if len(r.Steps) < 4 || r.Provider == "" || r.Backend == "" {
		t.Fatalf("incomplete report: %+v", r)
	}
}
