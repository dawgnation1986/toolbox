package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/firewall"
	"github.com/dawgnation1986/toolbox/internal/ops"
	"github.com/dawgnation1986/toolbox/internal/update"
)

func (s *Server) routesOps() {
	s.mux.HandleFunc("GET /api/firewall", s.authed(s.handleFirewallInspect))
	s.mux.HandleFunc("POST /api/firewall/open", s.authed(s.handleFirewallOpen))
	s.mux.HandleFunc("GET /api/checkup", s.authed(s.handleCheckup))
	s.mux.HandleFunc("GET /api/disk", s.authed(s.handleDisk))
	s.mux.HandleFunc("GET /api/largefiles", s.authed(s.handleLargeFiles))
	s.mux.HandleFunc("GET /api/services", s.authed(s.handleServices))
	s.mux.HandleFunc("POST /api/services/action", s.authed(s.handleServiceAction))
	s.mux.HandleFunc("GET /api/logs", s.authed(s.handleLogs))
	s.mux.HandleFunc("GET /api/sshaudit", s.authed(s.handleSSHAudit))
	s.mux.HandleFunc("GET /api/siteenv", s.authed(s.handleSiteEnv))
	s.mux.HandleFunc("GET /api/packages", s.authed(s.handlePackages))
	s.mux.HandleFunc("GET /api/init/status", s.authed(s.handleInitStatus))
	s.mux.HandleFunc("POST /api/init/action", s.authed(s.handleInitAction))
	s.mux.HandleFunc("GET /api/backups", s.authed(s.handleBackups))
	s.mux.HandleFunc("POST /api/backups", s.authed(s.handleBackupCreate))
	s.mux.HandleFunc("POST /api/backups/restore", s.authed(s.handleBackupRestore))
	s.mux.HandleFunc("POST /api/tools/speed", s.authed(s.handleSpeed))
	s.mux.HandleFunc("GET /api/update", s.authed(s.handleUpdateStatus))
	s.mux.HandleFunc("POST /api/update/apply", s.authed(s.handleUpdateApply))
	s.mux.HandleFunc("POST /api/autoupdate", s.authed(s.handleAutoUpdate))
}

func parsePortQuery(r *http.Request, def int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("port"))
	if raw == "" {
		return def, nil
	}
	p, err := strconv.Atoi(raw)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("端口必须在 1-65535 之间")
	}
	return p, nil
}

func (s *Server) handleFirewallInspect(w http.ResponseWriter, r *http.Request, token string, sess session) {
	port, err := parsePortQuery(r, s.cfg.Panel.Port)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, firewall.Inspect(port))
}

func (s *Server) handleFirewallOpen(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Port int `json:"port"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Port < 1 || req.Port > 65535 {
		writeErr(w, http.StatusBadRequest, "端口必须在 1-65535 之间")
		return
	}
	writeJSON(w, http.StatusOK, firewall.Open(req.Port))
}

func (s *Server) handleCheckup(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, ops.Checkup())
}

func (s *Server) handleDisk(w http.ResponseWriter, r *http.Request, token string, sess session) {
	q := r.URL.Query()
	path := strings.TrimSpace(q.Get("path"))
	if path == "" {
		path = "/"
	}
	top, _ := strconv.Atoi(q.Get("top"))
	if top <= 0 {
		top = 20
	}
	res, err := ops.DiskUsage(path, top)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleLargeFiles(w http.ResponseWriter, r *http.Request, token string, sess session) {
	q := r.URL.Query()
	path := strings.TrimSpace(q.Get("path"))
	if path == "" {
		path = "/"
	}
	minMB, err := strconv.Atoi(q.Get("min_mb"))
	if err != nil || minMB < 0 {
		minMB = 50
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	res, err := ops.LargeFiles(path, int64(minMB)*1024*1024, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleServices(w http.ResponseWriter, r *http.Request, token string, sess session) {
	list, err := ops.Services()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false, "message": err.Error(), "services": []ops.ServiceInfo{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"available": true, "services": list, "total": len(list)})
}

func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Name   string `json:"name"`
		Action string `json:"action"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	switch req.Action {
	case "start", "stop", "restart", "reload", "enable", "disable":
	default:
		writeErr(w, http.StatusBadRequest, "不支持的服务操作")
		return
	}
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "请填写服务名称")
		return
	}
	out, err := ops.ServiceAction(req.Name, req.Action)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": req.Name, "action": req.Action, "output": out})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request, token string, sess session) {
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 80
	}
	writeJSON(w, http.StatusOK, ops.SystemLogs(lines))
}

func (s *Server) handleSSHAudit(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, ops.SSHAudit())
}

func (s *Server) handleSiteEnv(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, ops.SiteEnv())
}

func (s *Server) handlePackages(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, ops.PackageUpdates())
}

func (s *Server) handleInitStatus(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, ops.GetInitStatus())
}

func (s *Server) handleInitAction(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Action string `json:"action"`
		Value  string `json:"value"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var msg string
	var err error
	switch req.Action {
	case "timezone":
		msg, err = ops.SetTimezone(req.Value)
	case "ntp":
		msg, err = ops.EnableNTP()
	case "bbr":
		msg, err = ops.EnableBBR()
	case "swappiness":
		n, convErr := strconv.Atoi(strings.TrimSpace(req.Value))
		if convErr != nil {
			writeErr(w, http.StatusBadRequest, "swappiness 必须是 0-100 的数字")
			return
		}
		msg, err = ops.SetSwappiness(n)
	default:
		writeErr(w, http.StatusBadRequest, "不支持的操作")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": msg, "status": ops.GetInitStatus()})
}

func (s *Server) handleBackups(w http.ResponseWriter, r *http.Request, token string, sess session) {
	list := ops.ListBackups()
	writeJSON(w, http.StatusOK, map[string]any{"dir": ops.BackupDir(), "backups": list})
}

func (s *Server) handleBackupCreate(w http.ResponseWriter, r *http.Request, token string, sess session) {
	f, err := ops.CreateBackup(config.Path(), s.version)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, "/\\") {
		writeErr(w, http.StatusBadRequest, "备份文件名不合法")
		return
	}
	target := filepath.Join(ops.BackupDir(), name)
	if _, err := os.Stat(target); err != nil {
		writeErr(w, http.StatusNotFound, "备份文件不存在")
		return
	}
	restored, err := ops.RestoreBackup(target, config.Path())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restored": restored, "message": "配置已恢复；如面板服务由 systemd 管理，请执行 sudo systemctl restart toolbox 使配置生效"})
}

func (s *Server) handleSpeed(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		SizeMB int `json:"size_mb"`
	}
	if r.ContentLength != 0 {
		if err := decodeBody(w, r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.SizeMB <= 0 {
		req.SizeMB = 10
	}
	if req.SizeMB > 50 {
		req.SizeMB = 50
	}
	writeJSON(w, http.StatusOK, ops.SpeedTest(req.SizeMB))
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request, token string, sess session) {
	auto := update.AutoUpdateStatus()
	resp := map[string]any{
		"current": s.version,
		"auto":    auto,
	}
	chk, err := update.Check(s.version)
	if err != nil {
		resp["check_ok"] = false
		resp["check_error"] = err.Error()
	} else {
		resp["check_ok"] = true
		resp["latest"] = chk.Latest
		resp["has_update"] = chk.HasUpdate
		resp["notes"] = chk.Notes
		resp["release_url"] = chk.ReleaseURL
		resp["published_at"] = chk.PublishedAt
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Force bool `json:"force"`
	}
	if r.ContentLength != 0 {
		if err := decodeBody(w, r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if update.IsDevVersion(s.version) {
		writeErr(w, http.StatusBadRequest, "当前是开发版本（dev），不支持在线更新；请使用正式安装版")
		return
	}
	res, err := update.ApplyNoRestart(s.version, req.Force)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "result": res, "scheduled_restart": true,
		"message": "二进制已更新；若面板由 systemd 托管，将在 1 秒后自动重启服务",
	})
	go func() {
		time.Sleep(1200 * time.Millisecond)
		update.RestartServiceIfActive()
	}()
}

func (s *Server) handleAutoUpdate(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Enable bool `json:"enable"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Enable {
		exe, err := os.Executable()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if err := update.EnableAutoUpdate(exe); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		if err := update.DisableAutoUpdate(); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "auto": update.AutoUpdateStatus()})
}
