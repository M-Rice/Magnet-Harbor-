package stream

import (
	"crypto/rand"
	"github.com/go-chi/chi/v5"
	"log/slog"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/library"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/torrserver"
	"mime"
	"net/http"
	"net/url"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Handler struct {
	Library    *library.Library
	Tasks      *task.Service
	Config     config.StreamConfig
	Error      func(http.ResponseWriter, error)
	mu         sync.Mutex
	active     map[string]int
	ffmpeg     string
	transcodes chan struct{}
	torr       *torrserver.Client
}

// New constructs a file stream handler with bounded per-file readers.
func New(t *task.Service, cfg config.Config, onError func(http.ResponseWriter, error)) *Handler {
	c := cfg.Stream
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		ffmpeg = ""
	}
	return &Handler{
		Tasks: t, Config: c, Error: onError, active: map[string]int{},
		torr:   torrserver.New(c.TorrServerPort, cfg.Storage.DataDir, c.MaxConnections),
		ffmpeg: ffmpeg, transcodes: make(chan struct{}, min(c.MaxConnections, 2)),
	}
}

// ServeHTTP serves verified bytes and lets ServeContent implement RFC Range semantics.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	index, e := strconv.Atoi(chi.URLParam(r, "index"))
	if e != nil || index < 0 {
		h.Error(w, task.ErrFileNotFound)
		return
	}
	action := chi.URLParam(r, "action")
	logger := slog.Default().With("task_id", id, "file_index", index, "method", r.Method, "action", action, "stream_id", rand.Text())
	if !h.acquire(id, index) {
		logger.Warn("stream_connection_limit")
		http.Error(w, "此文件连接过多，请稍后重试", http.StatusTooManyRequests)
		return
	}
	defer h.release(id, index)
	reader, file, independent, e := h.open(r.Context(), id, index)
	if e != nil {
		logger.Warn("stream_open_failed", "error_kind", readErrorKind(e))
		h.Error(w, e)
		return
	}
	defer func() {
		if err := reader.Close(); err != nil {
			logger.Warn("stream_close_failed", "error_kind", readErrorKind(err))
		}
	}()
	w.Header().Set("Content-Type", MIME(file.Path))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if action == "download" {
		w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(path.Base(file.Path)))
	}
	ctx, cancel := h.playContext(r.Context(), id, independent)
	defer cancel()
	rd := &timedReader{FileReader: reader, ctx: ctx, timeout: h.Config.ReadTimeout,
		logger: logger, started: time.Now()}
	if action == "stream" && !independent {
		h.withFallback(r, rd, id, file)
		defer rd.releaseBackup()
	}
	response := &streamResponse{ResponseWriter: w, deferHeader: true}
	logger.Info("stream_started", "range", boundedRange(r.Header.Get("Range")), "file_size", file.Size)
	http.ServeContent(response, r, path.Base(file.Path), time.Time{}, rd)
	abort := response.finish(r.Context(), rd.errorKind)
	logger.Info("stream_finished", "status", response.status, "sent_bytes", response.bytes,
		"elapsed_ms", time.Since(rd.started).Milliseconds(), "client_cancelled", r.Context().Err() != nil,
		"read_error_kind", rd.errorKind)
	if abort {
		panic(http.ErrAbortHandler)
	}
}

func (h *Handler) acquire(id string, index int) bool {
	key := id + ":" + strconv.Itoa(index)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active[key] >= h.Config.MaxConnections {
		return false
	}
	h.active[key]++
	return true
}

func (h *Handler) release(id string, index int) {
	key := id + ":" + strconv.Itoa(index)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.active[key]--
	if h.active[key] == 0 {
		delete(h.active, key)
	}
}

// MIME provides deterministic mappings independent of host MIME databases.
func MIME(name string) string {
	types := map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mkv": "video/x-matroska", ".mov": "video/quicktime", ".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".flac": "audio/flac", ".vtt": "text/vtt; charset=utf-8", ".srt": "text/plain; charset=utf-8"}
	if t := types[strings.ToLower(path.Ext(name))]; t != "" {
		return t
	}
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		return t
	}
	return "application/octet-stream"
}
