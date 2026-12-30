package task

import (
	"context"
	"log/slog"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/magnet"
	"sort"
	"sync"
	"time"
)

type Store interface {
	Save(*Task) error
	Delete(string) error
	Load() ([]*Task, error)
}
type entry struct {
	task             *Task
	handle           engine.Handle
	cancel           context.CancelFunc
	sample           engine.Stats
	sampleTime       time.Time
	metadata         bool
	streamReaders    int
	streamCtx        context.Context
	stopStreams      context.CancelFunc
	discoveryStarted time.Time
	transferLog      transferLog
}
type Service struct {
	mu              sync.Mutex
	engine          engine.Engine
	store           Store
	bus             *events.Bus
	cfg             config.Config
	ctx             context.Context
	cancel          context.CancelFunc
	tasks           map[string]*entry
	wg              sync.WaitGroup
	metadataLookups chan struct{}
}

// New starts the task monitor; callers must Close before closing storage and engine.
func New(ctx context.Context, e engine.Engine, st Store, b *events.Bus, c config.Config) *Service {
	ctx, cancel := context.WithCancel(ctx)
	s := &Service{
		engine: e, store: st, bus: b, cfg: c, ctx: ctx, cancel: cancel,
		tasks: map[string]*entry{}, metadataLookups: make(chan struct{}, 4),
	}
	s.wg.Add(1)
	go s.monitor()
	return s
}

// Close stops watchers and persists the latest snapshots.
func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.tasks {
		if err := s.store.Save(e.task); err != nil {
			slog.Error("save on shutdown", "task_id", e.task.ID, "err", err)
		}
	}
}

// Create validates, deduplicates and durably registers a task independent of HTTP lifetime.
func (s *Service) Create(ctx context.Context, raw string, mode Mode) (*Task, bool, error) {
	m, err := magnet.Parse(raw)
	if err != nil {
		return nil, false, err
	}
	if mode == "" {
		mode = DownloadMode
	}
	if mode != DownloadMode && mode != PlayOnlyMode {
		return nil, false, ErrInvalidMode
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createLocked(m, mode)
}

func (s *Service) createLocked(m *magnet.Magnet, mode Mode) (*Task, bool, error) {
	if e := s.tasks[m.InfoHash]; e != nil {
		if err := s.mergeTrackers(e, m); err != nil {
			return nil, true, err
		}
		if e.task.Status == Failed && len(e.task.Files) == 0 {
			t, err := s.restartMetadataLocked(e)
			return t, true, err
		}
		return clone(e.task), true, nil
	}
	if len(s.tasks) >= s.cfg.BT.MaxTasks {
		return nil, false, ErrTooMany
	}
	now := time.Now().UTC()
	name := m.DisplayName
	if name == "" {
		name = m.InfoHash[:8]
	}
	t := &Task{ID: m.InfoHash, Magnet: m.Raw, Name: name, Status: Metadata, Mode: mode, CreatedAt: now, UpdatedAt: now, Files: []File{}}
	if err := s.store.Save(t); err != nil {
		return nil, false, err
	}
	e := &entry{task: t}
	s.tasks[t.ID] = e
	if err := s.attachLocked(e); err != nil {
		s.failLocked(e, "无法启动下载引擎")
	}
	s.publish("task.created", t)
	return clone(t), false, nil
}

// List returns snapshots in newest-first order.
func (s *Service) List() []*Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []*Task{}
	for _, e := range s.tasks {
		t := clone(e.task)
		t.Files = nil
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// Get returns an independent task snapshot.
func (s *Service) Get(id string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.tasks[id]
	if e == nil {
		return nil, ErrNotFound
	}
	return clone(e.task), nil
}

// Restore loads persisted state and starts metadata watchers for recoverable tasks.
func (s *Service) Restore(ctx context.Context) error {
	list, err := s.store.Load()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range list {
		if t.Mode == "" {
			t.Mode = DownloadMode
		}
		if t.Status == Streaming {
			t.Status = Waiting
			if err = s.store.Save(t); err != nil {
				return err
			}
		}
		e := &entry{task: t}
		s.tasks[t.ID] = e
		if t.Status == Failed {
			continue
		}
		if err = s.attachLocked(e); err != nil {
			s.failLocked(e, "恢复任务失败")
		}
	}
	return nil
}
func (s *Service) attachLocked(e *entry) error {
	m, err := magnet.Parse(e.task.Magnet)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	h, err := s.engine.Add(ctx, m, e.task.Mode == PlayOnlyMode)
	if err != nil {
		cancel()
		return err
	}
	e.handle = h
	e.streamCtx, e.stopStreams = context.WithCancel(ctx)
	e.cancel = cancel
	e.discoveryStarted = time.Now().UTC()
	e.task.MetadataStartedAt = &e.discoveryStarted
	slog.Info("task_metadata_started", "task_id", e.task.ID, "mode", e.task.Mode,
		"timeout_seconds", s.cfg.BT.MetadataTimeout.Seconds())
	s.wg.Add(1)
	go s.awaitMetadata(ctx, e, e.task.ID, e.task.Status == Metadata)
	return nil
}
func (s *Service) commitLocked(e *entry, t *Task) error {
	if !CanTransition(e.task.Status, t.Status) {
		return ErrInvalidTransition
	}
	t.UpdatedAt = time.Now().UTC()
	if err := s.store.Save(t); err != nil {
		return err
	}
	previous := e.task.Status
	e.task = t
	if (t.Status == Paused || t.Status == Failed) && e.stopStreams != nil {
		e.stopStreams()
	}
	if previous != t.Status {
		slog.Info("task_state_changed", "task_id", t.ID, "from", previous, "to", t.Status, "mode", t.Mode)
	}
	s.publish("task.updated", t)
	return nil
}
func (s *Service) publish(kind string, t *Task) {
	s.bus.Publish(events.Event{Type: kind, Data: clone(t)})
}
func (s *Service) failLocked(e *entry, message string) {
	slog.Warn("task_failed", "task_id", e.task.ID, "status", e.task.Status, "reason", message)
	t := clone(e.task)
	t.Status = Failed
	t.Error = message
	t.DownSpeed = 0
	t.UpSpeed = 0
	if e.handle != nil {
		e.handle.Pause()
	}
	if err := s.commitLocked(e, t); err != nil {
		slog.Error("persist failure state", "task_id", t.ID, "err", err)
	}
}
