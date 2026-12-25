package ops

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dawgnation1986/toolbox/internal/firewall"
	"github.com/dawgnation1986/toolbox/internal/system"
)

type SiteService struct {
	Name      string   `json:"name"`
	Running   bool     `json:"running"`
	Ports     []int    `json:"ports"`
	Processes []string `json:"processes"`
	Note      string   `json:"note,omitempty"`
}

type SiteEnvResult struct {
	Panel     string        `json:"panel"`
	PanelPort int           `json:"panel_port,omitempty"`
	Services  []SiteService `json:"services"`
	SiteDirs  []string      `json:"site_dirs"`
	Summary   string        `json:"summary"`
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func uniqueInts(in []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, n := range in {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

// SiteEnv 检测宝塔 / 1Panel 等面板、常见建站服务（Nginx、Apache、MySQL、PHP、Redis 等）与站点目录。
func SiteEnv() SiteEnvResult {
	panel, panelPort := firewall.DetectPanel()
	res := SiteEnvResult{Panel: panel, PanelPort: panelPort, Services: []SiteService{}, SiteDirs: []string{}}

	type svcDef struct {
		name     string
		matchers []string
		paths    []string
	}
	defs := []svcDef{
		{"Nginx", []string{"nginx"}, []string{"/www/server/nginx", "/etc/nginx"}},
		{"Apache", []string{"apache2", "httpd"}, []string{"/etc/apache2", "/etc/httpd"}},
		{"MySQL / MariaDB", []string{"mysqld", "mariadbd"}, []string{"/www/server/mysql", "/var/lib/mysql"}},
		{"PHP-FPM", []string{"php-fpm"}, []string{"/www/server/php"}},
		{"Redis", []string{"redis-server", "redis"}, []string{"/www/server/redis"}},
		{"PostgreSQL", []string{"postgres"}, []string{"/var/lib/postgresql"}},
		{"Docker", []string{"dockerd", "containerd"}, []string{}},
		{"MongoDB", []string{"mongod"}, []string{"/www/server/mongodb"}},
		{"Memcached", []string{"memcached"}, []string{}},
	}

	listen := system.ListeningPorts()
	for _, def := range defs {
		s := SiteService{Name: def.name, Ports: []int{}, Processes: []string{}}
		for _, p := range listen {
			proc := strings.ToLower(p.Process)
			for _, m := range def.matchers {
				if strings.Contains(proc, m) {
					s.Running = true
					s.Ports = uniqueInts(append(s.Ports, p.Port))
					s.Processes = uniqueStrings(append(s.Processes, p.Process))
					break
				}
			}
		}
		if !s.Running {
			for _, path := range def.paths {
				if st, err := os.Stat(path); err == nil && st.IsDir() {
					s.Running = false
					s.Note = "已安装（未检测到监听端口）"
					break
				}
			}
		}
		if s.Running || s.Note != "" {
			res.Services = append(res.Services, s)
		}
	}

	seenDirs := map[string]bool{}
	for _, parent := range []string{"/www/wwwroot", "/var/www", "/www/wwwroot/default"} {
		st, err := os.Stat(parent)
		if err != nil || !st.IsDir() {
			continue
		}
		if parent == "/www/wwwroot/default" {
			continue
		}
		entries, err := os.ReadDir(parent)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			full := filepath.Join(parent, e.Name())
			if !seenDirs[full] {
				seenDirs[full] = true
				res.SiteDirs = append(res.SiteDirs, full)
			}
		}
	}
	sort.Strings(res.SiteDirs)
	if len(res.SiteDirs) > 30 {
		res.SiteDirs = res.SiteDirs[:30]
	}

	var running []string
	for _, s := range res.Services {
		if s.Running {
			running = append(running, s.Name)
		}
	}
	if len(running) > 0 {
		res.Summary = "检测到运行中的建站服务：" + strings.Join(running, "、")
	} else {
		res.Summary = "未检测到运行中的 Nginx / Apache / MySQL / PHP 等建站服务"
	}
	if panel != "" {
		res.Summary += "；服务器面板：" + panel
	}
	return res
}
