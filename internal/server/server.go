package server

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dawgnation1986/toolbox/internal/auth"
	"github.com/dawgnation1986/toolbox/internal/config"
	"github.com/dawgnation1986/toolbox/internal/nettools"
	"github.com/dawgnation1986/toolbox/internal/system"
	"github.com/dawgnation1986/toolbox/web"
)

const (
	sessionCookieName = "tb_session"
	sessionTTL        = 12 * time.Hour
	maxLoginFailures  = 8
	loginWindow       = time.Minute
)

type session struct {
	username string
	csrf     string
	expires  time.Time
}

type loginAttempt struct {
	fails       int
	windowStart time.Time
	blockedTill time.Time
}

type Server struct {
	cfg     config.Config
	version string
	started time.Time
	mux     *http.ServeMux
	static  fs.FS

	mu       sync.Mutex
	sessions map[string]session
	attempts map[string]*loginAttempt

	sshMu     sync.Mutex
	sshActive int
}

func New(cfg config.Config, version string) *Server {
	s := &Server{
		cfg:      cfg,
		version:  version,
		started:  time.Now(),
		mux:      http.NewServeMux(),
		static:   web.Assets,
		sessions: make(map[string]session),
		attempts: make(map[string]*loginAttempt),
	}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /", s.handleStatic)
	s.mux.HandleFunc("POST /api/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/logout", s.authed(s.handleLogout))
	s.mux.HandleFunc("GET /api/session", s.handleSession)
	s.mux.HandleFunc("GET /api/overview", s.authed(s.handleOverview))
	s.mux.HandleFunc("GET /api/system", s.authed(s.handleSystem))
	s.mux.HandleFunc("GET /api/ports", s.authed(s.handlePorts))
	s.mux.HandleFunc("GET /api/processes", s.authed(s.handleProcesses))
	s.mux.HandleFunc("POST /api/processes/kill", s.authed(s.handleProcessKill))
	s.mux.HandleFunc("POST /api/processes/start", s.authed(s.handleProcessStart))
	s.mux.HandleFunc("GET /api/processes/log", s.authed(s.handleProcessLog))
	s.mux.HandleFunc("GET /api/ssh/info", s.authed(s.handleSSHInfo))
	s.mux.HandleFunc("GET /api/ssh/ws", s.authed(s.handleSSHWS))
	s.mux.HandleFunc("POST /api/tools/dns", s.authed(s.handleDNS))
	s.mux.HandleFunc("POST /api/tools/tcp", s.authed(s.handleTCP))
	s.mux.HandleFunc("POST /api/tools/http", s.authed(s.handleHTTP))
	s.routesOps()
	s.routesAdvanced()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; font-src 'self' data:; worker-src 'self' blob:; child-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if isHTTPS(r) {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	s.mux.ServeHTTP(w, r)
}

func monacoContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".js"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".json"), strings.HasSuffix(name, ".map"):
		return "application/json; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(name, ".ttf"):
		return "font/ttf"
	case strings.HasSuffix(name, ".wasm"):
		return "application/wasm"
	default:
		return "application/octet-stream"
	}
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if strings.HasPrefix(name, "monaco/vs/") && !strings.Contains(name, "..") {
		b, err := fs.ReadFile(s.static, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", monacoContentType(name))
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(b)
		}
		return
	}
	var contentType string
	switch name {
	case "index.html":
		contentType = "text/html; charset=utf-8"
	case "app.js", "xterm.js", "addon-fit.js":
		contentType = "text/javascript; charset=utf-8"
	case "style.css", "xterm.css":
		contentType = "text/css; charset=utf-8"
	case "favicon.svg":
		contentType = "image/svg+xml"
	default:
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(s.static, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	if name == "index.html" {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(b)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeBodyMax(w, r, dst, 1<<20)
}

func decodeBodyMax(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("请求必须使用 application/json")
	}
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return errors.New("请求内容格式不正确或超过大小限制")
	}
	return nil
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) loginAllowed(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.attempts[ip]
	if !ok {
		return true
	}
	now := time.Now()
	if now.Before(a.blockedTill) {
		return false
	}
	if now.Sub(a.windowStart) > loginWindow {
		delete(s.attempts, ip)
	}
	return true
}

func (s *Server) recordLoginFailure(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	a, ok := s.attempts[ip]
	if !ok || now.Sub(a.windowStart) > loginWindow {
		a = &loginAttempt{windowStart: now}
		s.attempts[ip] = a
	}
	a.fails++
	if a.fails >= maxLoginFailures {
		a.blockedTill = now.Add(loginWindow)
		a.fails = 0
		a.windowStart = now
	}
}

func (s *Server) clearLoginFailures(ip string) {
	s.mu.Lock()
	delete(s.attempts, ip)
	s.mu.Unlock()
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.loginAllowed(ip) {
		writeErr(w, http.StatusTooManyRequests, "尝试次数过多，请 1 分钟后再试")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Password == "" {
		writeErr(w, http.StatusBadRequest, "请输入密码")
		return
	}
	if !auth.VerifyPassword(req.Password, s.cfg.Panel.PasswordHash) {
		s.recordLoginFailure(ip)
		time.Sleep(300 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "密码错误")
		return
	}
	s.clearLoginFailures(ip)

	tokenBytes, err := auth.RandomBytes(32)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成会话失败")
		return
	}
	csrf, err := auth.RandomHex(24)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成会话失败")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	now := time.Now()
	s.mu.Lock()
	for k, v := range s.sessions {
		if now.After(v.expires) {
			delete(s.sessions, k)
		}
	}
	s.sessions[token] = session{username: s.cfg.Panel.Username, csrf: csrf, expires: now.Add(sessionTTL)}
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": s.cfg.Panel.Username, "csrf": csrf})
}

func (s *Server) getSession(r *http.Request) (string, session, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return "", session{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[c.Value]
	if !ok {
		return "", session{}, false
	}
	if time.Now().After(sess.expires) {
		delete(s.sessions, c.Value)
		return "", session{}, false
	}
	return c.Value, sess, true
}

func (s *Server) authed(next func(http.ResponseWriter, *http.Request, string, session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, sess, ok := s.getSession(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "未登录或登录已过期")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			got := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(sess.csrf)) != 1 {
				writeErr(w, http.StatusForbidden, "CSRF 校验失败，请刷新页面重试")
				return
			}
		}
		next(w, r, token, sess)
	}
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, token string, sess session) {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	_, sess, ok := s.getSession(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true, "username": sess.username, "csrf": sess.csrf,
	})
}

type overviewResponse struct {
	system.Overview
	Panel panelView `json:"panel"`
}

type panelView struct {
	Version   string `json:"version"`
	Port      int    `json:"port"`
	Listen    string `json:"listen"`
	TLS       bool   `json:"tls"`
	StartedAt string `json:"started_at"`
}

func (s *Server) overview() overviewResponse {
	ov := system.Collect()
	return overviewResponse{
		Overview: ov,
		Panel: panelView{
			Version:   s.version,
			Port:      s.cfg.Panel.Port,
			Listen:    s.cfg.Panel.Listen,
			TLS:       s.cfg.Panel.TLSCert != "",
			StartedAt: s.started.Format(time.RFC3339),
		},
	}
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, s.overview())
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, s.overview())
}

func (s *Server) handlePorts(w http.ResponseWriter, r *http.Request, token string, sess session) {
	ports := system.ListeningPorts()
	if ports == nil {
		ports = []system.PortInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ports": ports, "total": len(ports)})
}

func (s *Server) handleProcesses(w http.ResponseWriter, r *http.Request, token string, sess session) {
	procs, total := system.Processes(300)
	if procs == nil {
		procs = []system.ProcessInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"processes": procs, "total": total, "sampled_ms": 250, "panel_pid": os.Getpid()})
}

func (s *Server) handleDNS(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Host string `json:"host"`
		Type string `json:"type"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Host = strings.TrimSpace(req.Host)
	req.Type = strings.ToUpper(strings.TrimSpace(req.Type))
	if req.Type == "" {
		req.Type = "A"
	}
	if req.Host == "" {
		writeErr(w, http.StatusBadRequest, "请输入要查询的域名")
		return
	}
	if len(req.Host) > 253 || strings.ContainsAny(req.Host, " \t\r\n/\\@") {
		writeErr(w, http.StatusBadRequest, "域名格式不正确")
		return
	}
	switch req.Type {
	case "A", "AAAA", "CNAME", "MX", "TXT", "NS":
	default:
		writeErr(w, http.StatusBadRequest, "不支持的记录类型，可选 A / AAAA / CNAME / MX / TXT / NS")
		return
	}
	res, err := nettools.Lookup(req.Host, req.Type)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": false, "host": req.Host, "type": req.Type, "records": []string{},
			"duration_ms": res.DurationMS, "error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "host": res.Host, "type": res.Type, "records": res.Records, "duration_ms": res.DurationMS,
	})
}

func (s *Server) handleTCP(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Host      string `json:"host"`
		Port      int    `json:"port"`
		TimeoutMS int    `json:"timeout_ms"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Host = strings.TrimSpace(req.Host)
	if req.Host == "" {
		writeErr(w, http.StatusBadRequest, "请输入主机地址")
		return
	}
	if req.Port < 1 || req.Port > 65535 {
		writeErr(w, http.StatusBadRequest, "端口必须在 1-65535 之间")
		return
	}
	timeout := 3 * time.Second
	if req.TimeoutMS > 0 {
		if req.TimeoutMS < 500 {
			req.TimeoutMS = 500
		}
		if req.TimeoutMS > 10000 {
			req.TimeoutMS = 10000
		}
		timeout = time.Duration(req.TimeoutMS) * time.Millisecond
	}
	res := nettools.TCPCheck(req.Host, req.Port, timeout)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleHTTP(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		URL string `json:"url"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req.URL = strings.TrimSpace(req.URL)
	if req.URL == "" {
		writeErr(w, http.StatusBadRequest, "请输入要检测的 URL")
		return
	}
	res := nettools.CheckHTTP(req.URL)
	writeJSON(w, http.StatusOK, res)
}

func Run(handler http.Handler, addr, certFile, keyFile string) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	errCh := make(chan error, 1)
	go func() {
		var err error
		if certFile != "" && keyFile != "" {
			err = srv.ListenAndServeTLS(certFile, keyFile)
		} else {
			err = srv.ListenAndServe()
		}
		errCh <- err
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("监听失败: %w", err)
		}
		return nil
	case <-sigCh:
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(ctx)
	}
}
