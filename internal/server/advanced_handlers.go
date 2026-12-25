package server

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dawgnation1986/toolbox/internal/ops"
)

func (s *Server) routesAdvanced() {
	s.mux.HandleFunc("GET /api/monitor", s.authed(s.handleMonitorSnapshot))
	s.mux.HandleFunc("GET /api/monitor/stream", s.authed(s.handleMonitorStream))

	s.mux.HandleFunc("GET /api/files", s.authed(s.handleFileList))
	s.mux.HandleFunc("GET /api/files/read", s.authed(s.handleFileRead))
	s.mux.HandleFunc("GET /api/files/download", s.authed(s.handleFileDownload))
	s.mux.HandleFunc("POST /api/files/write", s.authed(s.handleFileWrite))
	s.mux.HandleFunc("POST /api/files/mkdir", s.authed(s.handleFileMkdir))
	s.mux.HandleFunc("POST /api/files/create", s.authed(s.handleFileCreate))
	s.mux.HandleFunc("POST /api/files/rename", s.authed(s.handleFileRename))
	s.mux.HandleFunc("POST /api/files/delete", s.authed(s.handleFileDelete))
	s.mux.HandleFunc("POST /api/files/chmod", s.authed(s.handleFileChmod))
	s.mux.HandleFunc("POST /api/files/upload", s.authed(s.handleFileUpload))

	s.mux.HandleFunc("GET /api/docker", s.authed(s.handleDockerOverview))
	s.mux.HandleFunc("POST /api/docker/action", s.authed(s.handleDockerAction))
	s.mux.HandleFunc("GET /api/docker/logs", s.authed(s.handleDockerLogs))
	s.mux.HandleFunc("POST /api/docker/pull", s.authed(s.handleDockerPull))
	s.mux.HandleFunc("POST /api/docker/prune", s.authed(s.handleDockerPrune))

	s.mux.HandleFunc("GET /api/tasks", s.authed(s.handleTaskList))
	s.mux.HandleFunc("POST /api/tasks/save", s.authed(s.handleTaskSave))
	s.mux.HandleFunc("POST /api/tasks/delete", s.authed(s.handleTaskDelete))
	s.mux.HandleFunc("POST /api/tasks/toggle", s.authed(s.handleTaskToggle))
	s.mux.HandleFunc("POST /api/tasks/run", s.authed(s.handleTaskRun))
	s.mux.HandleFunc("GET /api/tasks/log", s.authed(s.handleTaskLog))
}

/* ---------- 实时监控 ---------- */

func (s *Server) handleMonitorSnapshot(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, ops.MonitorSample())
}

func (s *Server) handleMonitorStream(w http.ResponseWriter, r *http.Request, token string, sess session) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "当前服务器不支持流式响应")
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func() bool {
		b, err := json.Marshal(ops.MonitorSample())
		if err != nil {
			return false
		}
		if _, err := fmt.Fprintf(w, "event: metrics\ndata: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send() {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !send() {
				return
			}
		}
	}
}

/* ---------- 文件管理 ---------- */

func (s *Server) handleFileList(w http.ResponseWriter, r *http.Request, token string, sess session) {
	q := r.URL.Query()
	path := strings.TrimSpace(q.Get("path"))
	if path == "" {
		path = "/"
	}
	hidden := q.Get("hidden") == "1" || q.Get("hidden") == "true"
	limit, _ := strconv.Atoi(q.Get("limit"))
	res, err := ops.ListFiles(path, hidden, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleFileRead(w http.ResponseWriter, r *http.Request, token string, sess session) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeErr(w, http.StatusBadRequest, "缺少文件路径")
		return
	}
	res, err := ops.ReadTextFile(path, ops.MaxEditableFileSize)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleFileWrite(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decodeBodyMax(w, r, &req, 3<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ops.WriteTextFile(req.Path, req.Content)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entry": res, "message": "文件已保存"})
}

func (s *Server) handleFileMkdir(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ops.MakeDir(req.Path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entry": res})
}

func (s *Server) handleFileCreate(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ops.CreateFile(req.Path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entry": res})
}

func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Path string `json:"path"`
		New  string `json:"new_path"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.New) == "" {
		writeErr(w, http.StatusBadRequest, "请输入新路径")
		return
	}
	res, err := ops.RenamePath(req.Path, req.New)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entry": res, "message": "重命名成功"})
}

func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Path      string `json:"path"`
		Recursive bool   `json:"recursive"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ops.DeletePath(req.Path, req.Recursive); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "已删除"})
}

func (s *Server) handleFileChmod(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Path string `json:"path"`
		Mode string `json:"mode"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ops.ChmodPath(req.Path, req.Mode)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entry": res, "message": "权限已修改为 " + req.Mode})
}

const maxUploadBytes = 200 << 20

func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request, token string, sess session) {
	dir := strings.TrimSpace(r.URL.Query().Get("dir"))
	if dir == "" {
		writeErr(w, http.StatusBadRequest, "缺少上传目录")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "上传请求格式不正确，请使用 multipart/form-data")
		return
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			if err == io.EOF {
				break
			}
			writeErr(w, http.StatusBadRequest, "读取上传数据失败，可能超过大小限制")
			return
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		res, saveErr := ops.SaveUpload(dir, part.FileName(), part, maxUploadBytes)
		_ = part.Close()
		if saveErr != nil {
			msg := saveErr.Error()
			if strings.Contains(msg, "request body too large") {
				msg = "文件超过上传上限 200 MiB"
			}
			writeErr(w, http.StatusBadRequest, msg)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entry": res, "message": "文件已上传"})
		return
	}
	writeErr(w, http.StatusBadRequest, "未找到上传文件字段 file")
}

func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request, token string, sess session) {
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeErr(w, http.StatusBadRequest, "缺少文件路径")
		return
	}
	abs, st, err := ops.ResolveDownloadFile(path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "打开文件失败："+err.Error())
		return
	}
	defer f.Close()
	name := filepath.Base(abs)
	if cd := mime.FormatMediaType("attachment", map[string]string{"filename": name}); cd != "" {
		w.Header().Set("Content-Disposition", cd)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, name, st.ModTime(), f)
}

/* ---------- Docker ---------- */

func (s *Server) handleDockerOverview(w http.ResponseWriter, r *http.Request, token string, sess session) {
	writeJSON(w, http.StatusOK, ops.DockerOverview())
}

func (s *Server) handleDockerAction(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := ops.DockerAction(req.ID, req.Action)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": out, "action": req.Action})
}

func (s *Server) handleDockerLogs(w http.ResponseWriter, r *http.Request, token string, sess session) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	lines, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("lines")))
	res, err := ops.DockerLogs(id, lines)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDockerPull(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Image string `json:"image"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := ops.DockerPull(req.Image)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "镜像拉取完成", "output": out})
}

func (s *Server) handleDockerPrune(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Kind string `json:"kind"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := ops.DockerPrune(req.Kind)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "清理完成", "output": out})
}

/* ---------- 计划任务 ---------- */

func (s *Server) handleTaskList(w http.ResponseWriter, r *http.Request, token string, sess session) {
	tasks, err := ops.ListTasks()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ops.SortTasksByCreated(tasks)
	writeJSON(w, http.StatusOK, map[string]any{
		"tasks": tasks,
		"cron":  ops.CronServiceStatus(),
	})
}

func (s *Server) handleTaskSave(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req ops.CronTask
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	saved, err := ops.SaveTask(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": saved, "message": "计划任务已保存"})
}

func (s *Server) handleTaskDelete(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ops.DeleteTask(req.ID); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "计划任务已删除"})
}

func (s *Server) handleTaskToggle(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		ID      string `json:"id"`
		Enabled bool   `json:"enabled"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := ops.SetTaskEnabled(req.ID, req.Enabled)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	msg := "任务已禁用"
	if req.Enabled {
		msg = "任务已启用"
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "task": task, "message": msg})
}

func (s *Server) handleTaskRun(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ops.RunTask(req.ID, 60*time.Second)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTaskLog(w http.ResponseWriter, r *http.Request, token string, sess session) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	lines, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("lines")))
	res, err := ops.TaskLog(id, lines)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
