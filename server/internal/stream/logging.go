package stream

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/task"
)

type timedReader struct {
	engine.FileReader
	backup    *backup
	ctx       context.Context
	timeout   time.Duration
	logger    *slog.Logger
	started   time.Time
	firstRead bool
	errorKind string
}

func (r *timedReader) Read(p []byte) (int, error) {
	if r.started.IsZero() {
		r.started = time.Now()
	}
	n, err := r.readData(p)
	logger := r.logger
	if logger == nil {
		logger = slog.Default()
	}
	if n > 0 && !r.firstRead {
		r.firstRead = true
		logger.Info("stream_first_read", "elapsed_ms", time.Since(r.started).Milliseconds())
	}
	if err != nil && err != io.EOF {
		r.errorKind = readErrorKind(err)
		if r.ctx.Err() == nil {
			logger.Warn("stream_read_interrupted", "error_kind", r.errorKind,
				"read_timeout_seconds", r.timeout.Seconds(), "elapsed_ms", time.Since(r.started).Milliseconds())
		}
	}
	return n, err
}

type streamResponse struct {
	http.ResponseWriter
	status      int
	bytes       int64
	deferHeader bool
	committed   bool
}

// WriteHeader records the status selected by ServeContent.
func (w *streamResponse) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	if !w.deferHeader || status >= 400 {
		w.commit()
	}
}

// Write counts bytes accepted by the underlying HTTP response.
func (w *streamResponse) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	w.commit()
	n, err := w.ResponseWriter.Write(data)
	w.bytes += int64(n)
	return n, err
}

func (w *streamResponse) commit() {
	if !w.committed && w.status != 0 {
		w.ResponseWriter.WriteHeader(w.status)
		w.committed = true
	}
}

func (w *streamResponse) finish(ctx context.Context, errorKind string) (abort bool) {
	if ctx.Err() != nil {
		return false
	}
	if errorKind == "" {
		w.commit()
		return false
	}
	if w.committed {
		return true
	}
	for _, header := range []string{"Content-Disposition", "Content-Length", "Content-Range", "Accept-Ranges", "Content-Type"} {
		w.Header().Del(header)
	}
	if errorKind == "timeout" {
		w.status = http.StatusGatewayTimeout
		http.Error(w.ResponseWriter, "等待节点提供文件数据超时，请稍后重试", w.status)
	} else {
		w.status = http.StatusBadGateway
		http.Error(w.ResponseWriter, "读取文件数据失败，请稍后重试", w.status)
	}
	w.committed = true
	return false
}

// Unwrap preserves access to the underlying connection through ResponseController.
func (w *streamResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func readErrorKind(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, task.ErrMetadataNotReady):
		return "metadata_not_ready"
	case errors.Is(err, task.ErrInvalidTransition):
		return "task_not_ready"
	case errors.Is(err, task.ErrNotFound), errors.Is(err, task.ErrFileNotFound):
		return "not_found"
	default:
		return "read_failed"
	}
}

func boundedRange(value string) string {
	if len(value) > 160 {
		return "oversized_range"
	}
	if strings.IndexFunc(value, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
		return "invalid_range"
	}
	return value
}
