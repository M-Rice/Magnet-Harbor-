package api

import (
	"github.com/go-chi/chi/v5"
	"magnet-player/server/internal/magnet"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/torrentfile"
	"net/http"
	"strings"
)

func (s *Server) parse(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Magnet string `json:"magnet"`
	}
	if !decode(w, r, &body) {
		return
	}
	m, e := magnet.Parse(body.Magnet)
	if e != nil {
		problem(w, 400, "invalid_magnet", e.Error())
		return
	}
	respond(w, 200, m)
}
func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Magnet string    `json:"magnet"`
		Mode   task.Mode `json:"mode"`
	}
	if !decode(w, r, &body) {
		return
	}
	if _, e := magnet.Parse(body.Magnet); e != nil {
		problem(w, 400, "invalid_magnet", e.Error())
		return
	}
	t, exists, e := s.Tasks.Create(r.Context(), body.Magnet, body.Mode)
	if e != nil {
		writeError(w, e)
		return
	}
	status := 201
	if exists {
		status = 200
	}
	respond(w, status, map[string]any{"task": t, "existed": exists})
}
func (s *Server) list(w http.ResponseWriter, r *http.Request) { respond(w, 200, s.Tasks.List()) }
func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var t *task.Task
	var e error
	if strings.HasPrefix(id, "media-") && s.Library != nil {
		t, e = s.Library.Task(id)
	} else {
		t, e = s.Tasks.Get(id)
	}
	if e != nil {
		writeError(w, e)
		return
	}
	respond(w, 200, t)
}
func (s *Server) selectFiles(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Selected []int `json:"selected"`
	}
	const maxSelectionBody = 8*torrentfile.MaxFiles + 1024
	if !decodeBounded(w, r, &body, maxSelectionBody) {
		return
	}
	if body.Selected == nil {
		problem(w, 400, "bad_request", "selected 必须为索引数组")
		return
	}
	t, e := s.Tasks.SelectFiles(chi.URLParam(r, "id"), body.Selected)
	if e != nil {
		writeError(w, e)
		return
	}
	respond(w, 200, t)
}
func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var t *task.Task
	var e error
	switch chi.URLParam(r, "action") {
	case "pause":
		t, e = s.Tasks.Pause(id)
	case "resume":
		t, e = s.Tasks.Resume(id)
	case "retry":
		t, e = s.Tasks.Retry(id)
	}
	if e != nil {
		writeError(w, e)
		return
	}
	respond(w, 200, t)
}
func (s *Server) delete(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("deleteFiles")
	if raw != "" && raw != "true" && raw != "false" {
		problem(w, 400, "bad_request", "deleteFiles 必须为布尔值")
		return
	}
	if e := s.Tasks.Delete(chi.URLParam(r, "id"), raw == "true"); e != nil {
		writeError(w, e)
		return
	}
	w.WriteHeader(204)
}
func (s *Server) systemStatus(rmvbPlayback bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		free, used, e := s.Tasks.StorageStatus()
		if e != nil {
			writeError(w, e)
			return
		}
		respond(w, 200, map[string]any{
			"version": "0.1.0", "diskFree": free, "diskUsed": used,
			"diskQuota": s.Config.Storage.DiskQuotaGB << 30, "btPort": s.Config.BT.ListenPort,
			"portReachability": "unknown", "maxActiveTasks": s.Config.BT.MaxActiveTasks,
			"rmvbPlayback": rmvbPlayback,
		})
	}
}
