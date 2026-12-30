package stream

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/torrserver"
)

type backup struct {
	tasks        *task.Service
	client       *torrserver.Client
	id, key      string
	file         task.File
	offset, end  int64
	delay, limit time.Duration
	active       *secondary
}

type secondary struct {
	body   io.ReadCloser
	cancel context.CancelFunc
	first  [1]byte
	err    error
}

func (h *Handler) withFallback(r *http.Request, rd *timedReader, id string, file *task.File) {
	if h.torr == nil || file.MediaType != "video" || file.Size == 0 || r.Method != http.MethodGet {
		return
	}
	key := id + "/" + strconv.Itoa(file.Index)
	end := file.Size - 1
	if r.Header.Get("Range") == "bytes=0-0" && chi.URLParam(r, "action") != "transcode" {
		end = 0
	}
	rd.backup = &backup{client: h.torr, tasks: h.Tasks, id: id, key: key, file: *file, end: end,
		delay: h.torr.Delay(key, h.Config.FallbackAfter), limit: h.Config.FallbackTimeout}
}

func (r *timedReader) releaseBackup() {
	if r.backup != nil && r.backup.active != nil {
		r.backup.active.close()
		r.backup.active = nil
	}
}

// Seek preserves the logical offset even when the primary stopped reading earlier.
func (r *timedReader) Seek(offset int64, whence int) (int64, error) {
	b := r.backup
	if b != nil && whence == io.SeekCurrent {
		offset += b.offset
		whence = io.SeekStart
	}
	r.releaseBackup()
	pos, err := r.FileReader.Seek(offset, whence)
	if err == nil && b != nil {
		b.offset = pos
	}
	return pos, err
}

func (r *timedReader) readData(p []byte) (int, error) {
	b := r.backup
	if b == nil || len(p) == 0 {
		ctx, cancel := context.WithTimeout(r.ctx, r.timeout)
		defer cancel()
		return primaryRead(ctx, r.FileReader, p)
	}
	if b.offset > b.end {
		return 0, io.EOF
	}
	if b.active != nil {
		n, err := b.active.read(p, r.timeout)
		b.offset += int64(n)
		if err == nil || b.offset > b.end || r.ctx.Err() != nil {
			return n, err
		}
		r.logger.Warn("fallback_interrupted", "offset", b.offset, "error_kind", readErrorKind(err))
		if _, seekErr := r.Seek(b.offset, io.SeekStart); seekErr != nil {
			return n, seekErr
		}
		if n > 0 {
			return n, nil
		}
	}
	n, err := r.race(p)
	b.offset += int64(n)
	return n, err
}

func primaryRead(ctx context.Context, reader engine.FileReader, p []byte) (int, error) {
	reader.SetContext(ctx)
	return reader.Read(p)
}

// race keeps the primary alive while the sidecar waits for its first verified byte.
// Only the primary touches p. Join the delayed operation before advancing the offset.
func (r *timedReader) race(p []byte) (int, error) {
	b := r.backup
	primary, stop := context.WithTimeout(r.ctx, b.limit)
	defer stop()
	side, cancel := context.WithCancel(r.ctx)
	ready := make(chan *secondary, 1)
	timer := time.AfterFunc(b.delay, func() {
		r.logger.Info("fallback_started", "offset", b.offset, "engine", "torrserver")
		s := b.start(side, cancel)
		if s.err == nil {
			stop()
		}
		ready <- s
	})
	start := time.Now()
	initial, finish := context.WithTimeout(primary, r.timeout)
	n, err := primaryRead(initial, r.FileReader, p)
	finish()
	if timer.Stop() {
		cancel()
		return n, err
	}
	if n == 0 && errors.Is(err, context.DeadlineExceeded) && primary.Err() == nil {
		if r.extend(primary) {
			r.logger.Info("stream_wait_extended", "offset", b.offset, "max_wait_seconds", b.limit.Seconds())
			n, err = primaryRead(primary, r.FileReader, p)
		} else {
			r.logger.Info("stream_no_data_source", "offset", b.offset, "elapsed_ms", time.Since(start).Milliseconds())
			cancel()
		}
	}
	if n > 0 || err == nil || err == io.EOF {
		cancel()
	}
	s := <-ready
	if n > 0 || err == nil || err == io.EOF || r.ctx.Err() != nil {
		s.close()
		return n, err
	}
	if s.err != nil {
		s.close()
		r.logger.Warn("fallback_failed", "offset", b.offset, "err", s.err)
		if errors.Is(s.err, context.DeadlineExceeded) {
			return 0, context.DeadlineExceeded
		}
		return n, err
	}
	b.active = s
	b.client.Remember(b.key)
	r.logger.Info("fallback_selected", "offset", b.offset, "engine", "torrserver",
		"elapsed_ms", time.Since(r.started).Milliseconds())
	p[0] = s.first[0]
	return 1, nil
}

func (r *timedReader) extend(ctx context.Context) bool {
	b := r.backup
	if b.tasks != nil {
		t, err := b.tasks.Get(b.id)
		if err != nil || t.Status == task.Paused || t.Status == task.Failed {
			return false
		}
		if t.Seeders > 0 || t.DownSpeed > 0 {
			return true
		}
	}
	ok, err := b.client.HasSource(ctx, b.id)
	if err != nil && ctx.Err() == nil {
		r.logger.Warn("fallback_status_unavailable", "err", err)
	}
	return ok
}

func (b *backup) start(ctx context.Context, cancel context.CancelFunc) *secondary {
	s := &secondary{cancel: cancel}
	timer := time.AfterFunc(b.limit-b.delay, cancel)
	s.body, s.err = b.client.Open(ctx, b.id, b.file.Path, b.file.Size, b.offset, b.end)
	if s.err == nil {
		_, s.err = io.ReadFull(s.body, s.first[:])
	}
	if !timer.Stop() {
		s.err = context.DeadlineExceeded
	}
	return s
}

func (s *secondary) read(p []byte, timeout time.Duration) (int, error) {
	timer := time.AfterFunc(timeout, s.cancel)
	n, err := s.body.Read(p)
	if !timer.Stop() {
		return n, context.DeadlineExceeded
	}
	return n, err
}

func (s *secondary) close() {
	s.cancel()
	if s.body != nil {
		s.body.Close()
	}
}
