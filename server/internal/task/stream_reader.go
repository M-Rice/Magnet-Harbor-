package task

import (
	"context"
	"log/slog"
	"magnet-player/server/internal/engine"
	"sync"
)

type managedReader struct {
	engine.FileReader
	onClose func()
	once    sync.Once
}

func (r *managedReader) Close() error {
	err := r.FileReader.Close()
	r.once.Do(r.onClose)
	return err
}

func (s *Service) openPlayOnly(ctx context.Context, id string, index int) (engine.FileReader, *File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.tasks[id]
	if e == nil {
		return nil, nil, ErrNotFound
	}
	if !e.metadata {
		return nil, nil, ErrMetadataNotReady
	}
	if index < 0 || index >= len(e.task.Files) {
		return nil, nil, ErrFileNotFound
	}
	if e.task.Status == Failed || e.task.Status == Completed {
		return nil, nil, ErrInvalidTransition
	}
	reader, err := e.handle.NewFileReader(index)
	if err != nil {
		return nil, nil, err
	}
	if e.task.Status != Streaming {
		t := clone(e.task)
		t.Status = Streaming
		t.Error = ""
		if err = s.commitLocked(e, t); err != nil {
			reader.Close()
			return nil, nil, err
		}
		if err = e.handle.Resume(); err != nil {
			e.handle.Pause()
			t.Status = Waiting
			if saveErr := s.commitLocked(e, t); saveErr != nil {
				slog.Error("persist stopped playback", "task_id", id, "err", saveErr)
			}
			reader.Close()
			return nil, nil, err
		}
	}
	e.streamReaders++
	reader.SetContext(ctx)
	reader = adaptive(reader, s.cfg.Stream.ReadaheadMB<<20)
	file := e.task.Files[index]
	return &managedReader{FileReader: reader, onClose: func() { s.closePlayOnlyReader(id, e) }}, &file, nil
}

func (s *Service) closePlayOnlyReader(id string, owner *entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.tasks[id]
	if e == nil || e != owner || e.streamReaders == 0 {
		return
	}
	e.streamReaders--
	if e.streamReaders != 0 || e.task.Status != Streaming {
		return
	}
	if err := e.handle.Pause(); err != nil {
		slog.Warn("stop play-only transfer", "task_id", id, "err", err)
	}
	t := clone(e.task)
	t.Status = Waiting
	t.DownSpeed = 0
	t.UpSpeed = 0
	if err := s.commitLocked(e, t); err != nil {
		slog.Error("persist playback stop", "task_id", id, "err", err)
	}
}

// StreamContext stops both playback engines on pause, deletion or request cancellation.
func (s *Service) StreamContext(parent context.Context, id string) (context.Context, context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithCancel(parent)
	e := s.tasks[id]
	if e == nil || e.task.Status == Paused || e.task.Status == Failed {
		cancel()
		return ctx, cancel
	}
	if e.streamCtx == nil || e.streamCtx.Err() != nil {
		e.streamCtx, e.stopStreams = context.WithCancel(s.ctx)
	}
	stop := context.AfterFunc(e.streamCtx, cancel)
	return ctx, func() { stop(); cancel() }
}
