package server

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"time"

	"github.com/creack/pty"
	"github.com/gorilla/websocket"
)

const maxSSHSessions = 8

func sshShellPath() string {
	for _, p := range []string{"/bin/bash", "/usr/bin/bash", "/bin/sh"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0111 != 0 {
			return p
		}
	}
	return ""
}

func sshCurrentUser() (string, int) {
	uid := os.Getuid()
	if u, err := user.Current(); err == nil && u.Username != "" {
		if v, err := strconv.Atoi(u.Uid); err == nil {
			uid = v
		}
		return u.Username, uid
	}
	if name := os.Getenv("USER"); name != "" {
		return name, uid
	}
	if uid == 0 {
		return "root", 0
	}
	return strconv.Itoa(uid), uid
}

func sshShellEnv() []string {
	env := make([]string, 0, len(os.Environ())+4)
	hasPath := false
	hasLang := false
	for _, kv := range os.Environ() {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		switch key {
		case "TERM", "COLORTERM":
			continue
		case "PATH":
			hasPath = true
		case "LANG", "LC_ALL", "LC_CTYPE":
			hasLang = true
		}
		env = append(env, kv)
	}
	env = append(env, "TERM=xterm-256color", "COLORTERM=truecolor")
	if !hasPath {
		env = append(env, "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	}
	if !hasLang {
		env = append(env, "LANG=C.UTF-8")
	}
	return env
}

func sshOriginAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func clampSSHDims(cols, rows int) (int, int) {
	if cols <= 0 {
		cols = 100
	}
	if rows <= 0 {
		rows = 30
	}
	if cols < 20 {
		cols = 20
	}
	if cols > 320 {
		cols = 320
	}
	if rows < 5 {
		rows = 5
	}
	if rows > 120 {
		rows = 120
	}
	return cols, rows
}

func parseSSHDims(r *http.Request) (int, int) {
	q := r.URL.Query()
	cols, _ := strconv.Atoi(q.Get("cols"))
	rows, _ := strconv.Atoi(q.Get("rows"))
	return clampSSHDims(cols, rows)
}

func (s *Server) sshActiveCount() int {
	s.sshMu.Lock()
	defer s.sshMu.Unlock()
	return s.sshActive
}

func (s *Server) acquireSSHSession() bool {
	s.sshMu.Lock()
	defer s.sshMu.Unlock()
	if s.sshActive >= maxSSHSessions {
		return false
	}
	s.sshActive++
	return true
}

func (s *Server) releaseSSHSession() {
	s.sshMu.Lock()
	if s.sshActive > 0 {
		s.sshActive--
	}
	s.sshMu.Unlock()
}

func (s *Server) handleSSHInfo(w http.ResponseWriter, r *http.Request, token string, sess session) {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "localhost"
	}
	username, uid := sshCurrentUser()
	shell := sshShellPath()
	writeJSON(w, http.StatusOK, map[string]any{
		"hostname":        host,
		"user":            username,
		"uid":             uid,
		"shell":           shell,
		"tls":             isHTTPS(r),
		"active_sessions": s.sshActiveCount(),
		"max_sessions":    maxSSHSessions,
	})
}

func (s *Server) handleSSHWS(w http.ResponseWriter, r *http.Request, token string, sess session) {
	csrf := r.URL.Query().Get("csrf")
	if subtle.ConstantTimeCompare([]byte(csrf), []byte(sess.csrf)) != 1 {
		writeErr(w, http.StatusForbidden, "CSRF 校验失败，请刷新页面重试")
		return
	}
	if !sshOriginAllowed(r) {
		writeErr(w, http.StatusForbidden, "来源校验失败")
		return
	}
	shell := sshShellPath()
	if shell == "" {
		writeErr(w, http.StatusInternalServerError, "系统未找到可用的 shell（bash / sh）")
		return
	}
	if !s.acquireSSHSession() {
		writeErr(w, http.StatusTooManyRequests, "SSH 终端会话数已达上限，请先关闭其他终端")
		return
	}
	defer s.releaseSSHSession()

	cols, rows := parseSSHDims(r)
	upgrader := websocket.Upgrader{
		HandshakeTimeout: 8 * time.Second,
		ReadBufferSize:   4096,
		WriteBufferSize:  4096,
		CheckOrigin:      sshOriginAllowed,
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	cmd := exec.Command(shell)
	cmd.Env = sshShellEnv()
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if st, err := os.Stat(home); err == nil && st.IsDir() {
			cmd.Dir = home
		}
	}
	if cmd.Dir == "" {
		cmd.Dir = "/"
	}
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})
	if err != nil {
		_ = conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseInternalServerErr, "无法启动终端会话"),
			time.Now().Add(2*time.Second))
		return
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				if werr := conn.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				break
			}
		}
		_ = conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "终端会话已结束"),
			time.Now().Add(2*time.Second))
		_ = conn.Close()
	}()

	conn.SetReadLimit(128 << 10)
readLoop:
	for {
		var msg struct {
			Type string `json:"type"`
			Data string `json:"data"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}
		switch msg.Type {
		case "input":
			if msg.Data == "" || len(msg.Data) > 64*1024 {
				continue
			}
			if _, err := ptmx.Write([]byte(msg.Data)); err != nil {
				break readLoop
			}
		case "resize":
			if msg.Cols <= 0 || msg.Rows <= 0 {
				continue
			}
			c, rw := clampSSHDims(msg.Cols, msg.Rows)
			_ = pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(c), Rows: uint16(rw)})
		}
	}

	_ = ptmx.Close()
	select {
	case <-waitCh:
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		select {
		case <-waitCh:
		case <-time.After(time.Second):
		}
	}
	_ = conn.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}
