package task

import (
	"log/slog"
	"magnet-player/server/internal/events"
	"sort"
	"time"
)

func eventDeleted(id string) events.Event {
	return events.Event{Type: "task.deleted", Data: map[string]string{"id": id}}
}
func (s *Service) scheduleLocked() {
	active := 0
	queue := []*entry{}
	for _, e := range s.tasks {
		if e.task.Status == Downloading {
			active++
		}
		if e.task.Status == Queued && e.metadata {
			queue = append(queue, e)
		}
	}
	sort.Slice(queue, func(i, j int) bool { return queue[i].task.CreatedAt.Before(queue[j].task.CreatedAt) })
	for _, e := range queue {
		if active >= s.cfg.BT.MaxActiveTasks {
			break
		}
		t := clone(e.task)
		if len(selection(t)) == 0 {
			continue
		}
		if t.Completed == t.TotalSize {
			t.Status = Completed
			t.CompletedAt = completionTime()
		} else {
			t.Status = Downloading
		}
		if err := s.commitLocked(e, t); err != nil {
			slog.Error("schedule persistence", "err", err)
			continue
		}
		if t.Status == Downloading {
			if err := e.handle.Resume(); err != nil {
				s.failLocked(e, "启动传输失败")
				continue
			}
			active++
		} else if !s.cfg.BT.Seed {
			e.handle.Pause()
		}
	}
}
func (s *Service) monitor() {
	defer s.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	tick := 0
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-ticker.C:
			tick++
			s.mu.Lock()
			for _, e := range s.tasks {
				s.sampleLocked(e, now, tick%10 == 0)
			}
			s.scheduleLocked()
			s.mu.Unlock()
		}
	}
}
func (s *Service) sampleLocked(e *entry, now time.Time, persist bool) {
	if e.handle == nil || e.task.Status == Failed {
		return
	}
	if !e.metadata {
		s.sampleDiscoveryLocked(e)
		return
	}
	t := clone(e.task)
	stats := e.handle.Stats()
	t.Peers = stats.Peers
	t.Seeders = stats.Seeders
	elapsed := now.Sub(e.sampleTime).Seconds()
	if !e.sampleTime.IsZero() && elapsed > 0 {
		down := max(int64(0), int64(float64(stats.ReadBytes-e.sample.ReadBytes)/elapsed))
		up := max(int64(0), int64(float64(stats.WrittenBytes-e.sample.WrittenBytes)/elapsed))
		t.DownSpeed = (t.DownSpeed*2 + down) / 3
		t.UpSpeed = (t.UpSpeed*2 + up) / 3
	}
	e.sample = stats
	e.sampleTime = now
	s.logTransfer(e, t, stats, now)
	if t.Status == Paused || t.Status == Queued || t.Status == Waiting || t.Status == Completed && !s.cfg.BT.Seed {
		t.DownSpeed = 0
		t.UpSpeed = 0
	}
	for _, f := range e.handle.Files() {
		if f.Index < len(t.Files) {
			t.Files[f.Index].Completed = f.BytesCompleted
		}
	}
	recalculate(t)
	if t.Status == Downloading && t.Completed == t.TotalSize && len(selection(t)) > 0 {
		t.Status = Completed
		t.CompletedAt = completionTime()
		if !s.cfg.BT.Seed {
			e.handle.Pause()
		}
		persist = true
	}
	if t.Status != e.task.Status {
		if err := s.commitLocked(e, t); err != nil {
			slog.Error("save completion", "err", err)
		}
		return
	}
	changed := t.Completed != e.task.Completed || t.DownSpeed != e.task.DownSpeed || t.UpSpeed != e.task.UpSpeed || t.Peers != e.task.Peers || t.Seeders != e.task.Seeders
	e.task = t
	if changed {
		s.publish("task.progress", t)
	}
	if persist {
		if err := s.store.Save(t); err != nil {
			slog.Error("save progress", "task_id", t.ID, "err", err)
		}
	}
}

func (s *Service) sampleDiscoveryLocked(e *entry) {
	stats := e.handle.Stats()
	if e.task.Peers == stats.Peers && e.task.Seeders == stats.Seeders {
		return
	}
	t := clone(e.task)
	t.Peers = stats.Peers
	t.Seeders = stats.Seeders
	e.task = t
	s.publish("task.progress", t)
}
