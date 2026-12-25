package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/dawgnation1986/toolbox/internal/ops"
)

func (s *Server) handleProcessKill(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		PID    int    `json:"pid"`
		Signal string `json:"signal"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ops.KillProcess(req.PID, req.Signal)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleProcessStart(w http.ResponseWriter, r *http.Request, token string, sess session) {
	var req struct {
		Command string `json:"command"`
		Workdir string `json:"workdir"`
	}
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := ops.StartProcess(req.Command, req.Workdir)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleProcessLog(w http.ResponseWriter, r *http.Request, token string, sess session) {
	lines, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("lines")))
	if lines <= 0 {
		lines = 120
	}
	writeJSON(w, http.StatusOK, ops.ProcessLogs(lines))
}
