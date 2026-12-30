package task

import (
	"context"
	"fmt"
	"magnet-player/server/internal/engine"
	"time"
)

// SelectFiles validates a complete selection before changing engine priorities.
func (s *Service) SelectFiles(id string, indexes []int) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.tasks[id]
	if e == nil {
		return nil, ErrNotFound
	}
	if !e.metadata {
		return nil, ErrMetadataNotReady
	}
	if e.task.Mode == PlayOnlyMode {
		return nil, ErrInvalidTransition
	}
	if e.task.Status == Failed {
		return nil, ErrInvalidTransition
	}
	selected := map[int]bool{}
	for _, i := range indexes {
		if i < 0 || i >= len(e.task.Files) {
			return nil, ErrInvalidSelection
		}
		selected[i] = true
	}
	t := clone(e.task)
	for i := range t.Files {
		t.Files[i].Selected = selected[t.Files[i].Index]
	}
	t.Error = ""
	t.CompletedAt = nil
	t.Status = Queued
	if len(selected) == 0 {
		t.Status = Paused
	}
	recalculate(t)
	if err := s.quotaLocked(t); err != nil {
		return nil, err
	}
	if err := s.commitLocked(e, t); err != nil {
		return nil, err
	}
	if err := e.handle.Pause(); err != nil {
		return nil, err
	}
	if err := e.handle.SetFileSelection(indexes); err != nil {
		s.failLocked(e, "无法选择文件")
		return nil, err
	}
	s.scheduleLocked()
	return clone(e.task), nil
}

// Pause stops data transfer and releases the active download slot.
func (s *Service) Pause(id string) (*Task, error) { return s.action(id, Paused) }

// Resume queues a paused task without bypassing concurrency limits.
func (s *Service) Resume(id string) (*Task, error) { return s.action(id, Queued) }
func (s *Service) action(id string, target Status) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.tasks[id]
	if e == nil {
		return nil, ErrNotFound
	}
	current := e.task.Status
	if target == Paused && (current != Queued && current != Downloading && current != Streaming && current != Paused) {
		return nil, ErrInvalidTransition
	}
	if target == Queued && (current != Paused || (e.task.Mode != PlayOnlyMode && len(selection(e.task)) == 0)) {
		return nil, ErrInvalidTransition
	}
	t := clone(e.task)
	t.Status = target
	t.DownSpeed = 0
	t.UpSpeed = 0
	t.ETA = nil
	if target == Queued {
		if e.task.Mode == PlayOnlyMode {
			t.Status = Waiting
			t.DownSpeed = 0
			t.UpSpeed = 0
			if err := s.commitLocked(e, t); err != nil {
				return nil, err
			}
			if e.handle != nil {
				if err := e.handle.Pause(); err != nil {
					return nil, err
				}
			}
			return clone(e.task), nil
		}
		if err := s.quotaLocked(t); err != nil {
			return nil, err
		}
	}
	if err := s.commitLocked(e, t); err != nil {
		return nil, err
	}
	if e.handle != nil && target == Paused {
		e.handle.Pause()
	}
	s.scheduleLocked()
	return clone(e.task), nil
}

// Retry replaces a failed engine handle and restarts metadata discovery.
func (s *Service) Retry(id string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.tasks[id]
	if old == nil {
		return nil, ErrNotFound
	}
	if old.task.Status != Failed {
		return nil, ErrInvalidTransition
	}
	return s.restartMetadataLocked(old)
}

func (s *Service) restartMetadataLocked(old *entry) (*Task, error) {
	id := old.task.ID
	if old.cancel != nil {
		old.cancel()
	}
	if old.stopStreams != nil {
		old.stopStreams()
	}
	if err := s.engine.Detach(id); err != nil {
		return nil, err
	}
	t := clone(old.task)
	if t.Status == Failed {
		t.Status = Metadata
	}
	t.Error = ""
	t.CompletedAt = nil
	t.MetadataStartedAt = nil
	e := &entry{task: t}
	if err := s.commitLocked(e, t); err != nil {
		return nil, err
	}
	s.tasks[id] = e
	if err := s.attachLocked(e); err != nil {
		s.failLocked(e, "重试启动失败")
		return nil, err
	}
	return clone(e.task), nil
}

// Delete cancels pending metadata work, removes the engine and then durable state.
func (s *Service) Delete(id string, deleteFiles bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.tasks[id]
	if e == nil {
		return ErrNotFound
	}
	if e.cancel != nil {
		e.cancel()
	}
	if e.stopStreams != nil {
		e.stopStreams()
	}
	if err := s.engine.Remove(id, deleteFiles); err != nil {
		return err
	}
	if err := s.engine.ForgetMetadata(id); err != nil {
		return err
	}
	if err := s.store.Delete(id); err != nil {
		return err
	}
	delete(s.tasks, id)
	s.bus.Publish(eventDeleted(id))
	s.scheduleLocked()
	return nil
}

// OpenFile obtains an independent verified reader, selecting the file if needed.
func (s *Service) OpenFile(ctx context.Context, id string, index int) (engine.FileReader, *File, error) {
	t, err := s.Get(id)
	if err != nil {
		return nil, nil, err
	}
	if index < 0 || index >= len(t.Files) {
		return nil, nil, ErrFileNotFound
	}
	if t.Status == Failed || t.Status == Metadata {
		return nil, nil, ErrInvalidTransition
	}
	if t.Mode == PlayOnlyMode {
		return s.openPlayOnly(ctx, id, index)
	}
	if !t.Files[index].Selected {
		indexes := selection(t)
		indexes = append(indexes, index)
		if t, err = s.SelectFiles(id, indexes); err != nil {
			return nil, nil, err
		}
	}
	if t.Status == Paused && s.cfg.Stream.AutoResume {
		if t, err = s.Resume(id); err != nil {
			return nil, nil, err
		}
	}
	if t.Status == Queued {
		return nil, nil, fmt.Errorf("%w：任务正在排队", ErrInvalidTransition)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.tasks[id]
	if e == nil {
		return nil, nil, ErrNotFound
	}
	if !e.metadata {
		return nil, nil, ErrMetadataNotReady
	}
	reader, err := e.handle.NewFileReader(index)
	if err != nil {
		return nil, nil, err
	}
	reader.SetContext(ctx)
	reader = adaptive(reader, s.cfg.Stream.ReadaheadMB<<20)
	f := e.task.Files[index]
	return reader, &f, nil
}
func completionTime() *time.Time { t := time.Now().UTC(); return &t }
