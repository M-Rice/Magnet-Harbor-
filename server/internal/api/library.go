package api

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func (s *Server) libraryRoutes(r chi.Router) {
	r.Get("/library", func(w http.ResponseWriter, r *http.Request) { respond(w, 200, s.Library.List()) })
	r.Post("/library/upload", s.uploadVideo)
	r.Post("/library/http", s.addURL)
	r.Delete("/library/{video}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Library.Delete(chi.URLParam(r, "video")); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	r.Post("/tasks/{id}/files/{index}/source", s.matchVideo)
	r.Delete("/tasks/{id}/files/{index}/source", s.matchVideo)
}

func (s *Server) uploadVideo(w http.ResponseWriter, r *http.Request) {
	name, err := url.PathUnescape(r.Header.Get("X-Video-Name"))
	if err != nil || r.Header.Get("Content-Type") != "application/octet-stream" || r.ContentLength <= 0 {
		problem(w, 400, "invalid_video", "请提供完整视频文件、文件名及长度")
		return
	}
	video, err := s.Library.Upload(r.Context(), name, r.ContentLength, r.Body)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, 201, video)
}

func (s *Server) addURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL  string `json:"url"`
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}
	v, err := s.Library.Register(r.Context(), body.URL, body.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, 201, v)
}

func (s *Server) matchVideo(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	i, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil || i < 0 {
		problem(w, 400, "bad_index", "文件索引无效")
		return
	}
	if r.Method == http.MethodDelete {
		if err = s.Library.Unbind(id, i); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var body struct {
		VideoID string `json:"videoId"`
	}
	if !decode(w, r, &body) {
		return
	}
	t, err := s.Tasks.Get(id)
	if err != nil {
		writeError(w, err)
		return
	}
	match, err := s.Library.Match(r.Context(), t, i, body.VideoID)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, 200, match)
}
