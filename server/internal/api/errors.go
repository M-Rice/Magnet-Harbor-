package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"magnet-player/server/internal/library"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/torrentfile"
	"net/http"
)

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if status != 204 {
		json.NewEncoder(w).Encode(data)
	}
}
func problem(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func writeError(w http.ResponseWriter, err error) {
	status, code, message := 500, "internal_error", "操作失败，请检查服务日志后重试"
	switch {
	case errors.Is(err, library.ErrHost), errors.Is(err, library.ErrFormat), errors.Is(err, library.ErrMismatch):
		status, code, message = 400, "invalid_video", err.Error()
	case errors.Is(err, library.ErrBusy), errors.Is(err, library.ErrMissing):
		status, code, message = 409, "video_not_ready", err.Error()
	case errors.Is(err, library.ErrRange):
		status, code, message = 502, "origin_unavailable", err.Error()
	case errors.Is(err, torrentfile.ErrInvalid), errors.Is(err, task.ErrTorrentMismatch):
		status, code, message = 400, "invalid_torrent", err.Error()
	case errors.Is(err, task.ErrNotFound):
		status, code, message = 404, "task_not_found", err.Error()
	case errors.Is(err, task.ErrFileNotFound):
		status, code, message = 404, "file_not_found", err.Error()
	case errors.Is(err, task.ErrMetadataNotReady):
		status, code, message = 409, "metadata_not_ready", err.Error()
	case errors.Is(err, task.ErrInvalidTransition):
		status, code, message = 409, "invalid_state", err.Error()
	case errors.Is(err, task.ErrQuota):
		status, code, message = 507, "quota_exceeded", err.Error()
	case errors.Is(err, task.ErrTooMany):
		status, code, message = 429, "too_many_tasks", err.Error()
	case errors.Is(err, task.ErrInvalidSelection):
		status, code, message = 400, "bad_request", err.Error()
	case errors.Is(err, task.ErrInvalidMode):
		status, code, message = 400, "bad_request", err.Error()
	default:
		slog.Error("request operation failed", "err", err)
	}
	problem(w, status, code, message)
}
func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	return decodeBounded(w, r, out, 32768)
}

func decodeBounded(w http.ResponseWriter, r *http.Request, out any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil || dec.Decode(&struct{}{}) != io.EOF {
		problem(w, 400, "bad_request", "请求参数错误")
		return false
	}
	return true
}
