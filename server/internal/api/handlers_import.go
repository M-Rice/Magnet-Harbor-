package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/torrentfile"
	"net/http"
)

func (s *Server) importTorrent(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Data   []byte    `json:"data"`
		Mode   task.Mode `json:"mode"`
		TaskID string    `json:"taskId"`
	}
	const maxImportBody = ((torrentfile.MaxSize+2)/3)*4 + 1024
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxImportBody))
	d.DisallowUnknownFields()
	err := d.Decode(&body)
	var maxBytes *http.MaxBytesError
	if errors.As(err, &maxBytes) {
		problem(w, 413, "torrent_too_large", fmt.Sprintf("种子文件不能超过 %d MiB", torrentfile.MaxSizeMiB))
		return
	}
	if err != nil || d.Decode(&struct{}{}) != io.EOF {
		problem(w, 400, "bad_request", "种子上传格式无效，请重新选择 .torrent 文件")
		return
	}
	t, existed, err := s.Tasks.ImportTorrent(r.Context(), body.Data, body.Mode, body.TaskID)
	if err != nil {
		writeError(w, err)
		return
	}
	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}
	respond(w, status, map[string]any{"task": t, "existed": existed})
}
