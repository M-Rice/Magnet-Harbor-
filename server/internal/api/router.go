package api

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"log/slog"
	"magnet-player/server/internal/auth"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/library"
	"magnet-player/server/internal/stream"
	"magnet-player/server/internal/task"
	"net/http"
	"time"
)

type Server struct {
	Library *library.Library
	Tasks   *task.Service
	Auth    *auth.Auth
	Bus     *events.Bus
	Config  config.Config
}

// Router wires authenticated REST, SSE, media and embedded static application routes.
func (s *Server) Router(static http.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.Recoverer, requestLog, securityHeaders)
	r.Route("/api", func(r chi.Router) {
		r.Use(auth.JSONOnly)
		r.Post("/auth/login", s.Auth.Login)
		r.Group(func(r chi.Router) {
			r.Use(s.Auth.Require)
			r.Get("/auth/me", s.Auth.Me)
			r.Post("/auth/logout", s.Auth.Logout)
			r.Post("/magnet/parse", s.parse)
			r.Post("/tasks", s.create)
			r.Post("/tasks/import", s.importTorrent)
			r.Get("/tasks", s.list)
			r.Get("/tasks/{id}", s.get)
			r.Put("/tasks/{id}/files", s.selectFiles)
			r.Delete("/tasks/{id}", s.delete)
			r.Post("/tasks/{id}/{action:pause|resume|retry}", s.action)
			media := stream.New(s.Tasks, s.Config, writeError)
			media.Library = s.Library
			if s.Library != nil {
				s.libraryRoutes(r)
			}
			r.Method("GET", "/tasks/{id}/files/{index}/{action:stream|download}", media)
			r.Method("HEAD", "/tasks/{id}/files/{index}/{action:stream|download}", media)
			r.Get("/tasks/{id}/files/{index}/{action:transcode}", media.ServeTranscode)
			r.Get("/events", s.Bus.ServeHTTP)
			r.Get("/system/status", s.systemStatus(media.CanTranscode()))
		})
		r.NotFound(func(w http.ResponseWriter, r *http.Request) { problem(w, 404, "not_found", "接口不存在") })
	})
	r.Handle("/*", static)
	return r
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; media-src 'self' blob:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}
func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		level := slog.LevelInfo
		if r.URL.Path == "/api/events" || len(r.URL.Path) > 45 {
			level = slog.LevelDebug
		}
		slog.Log(r.Context(), level, "http request", "method", r.Method, "path", r.URL.Path, "status", ww.Status(), "duration", time.Since(start))
	})
}
