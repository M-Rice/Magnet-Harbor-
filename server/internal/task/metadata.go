package task

import (
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"time"
)

func (s *Service) awaitMetadata(ctx context.Context, e *entry, id string, discovering bool) {
	defer s.wg.Done()
	if discovering {
		lookupCtx, cancelLookup := context.WithCancel(ctx)
		defer cancelLookup()
		s.wg.Add(1)
		go s.lookupMetadata(lookupCtx, e, id)
	}
	timer := time.NewTimer(s.cfg.BT.MetadataTimeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.tasks[e.task.ID] == e {
			logMetadataTimeout(e)
			s.failLocked(e, metadataTimeoutMessage(e.task))
			s.scheduleLocked()
		}
		return
	case <-e.handle.MetadataReady():
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tasks[e.task.ID] != e || ctx.Err() != nil {
		return
	}
	t, err := s.metadataSnapshot(e)
	if err != nil {
		s.failLocked(e, err.Error())
		return
	}
	e.metadata = true
	slog.Info("task_metadata_ready", "task_id", e.task.ID, "files", len(t.Files),
		"elapsed_ms", time.Since(e.discoveryStarted).Milliseconds(), "mode", t.Mode)
	logEngineDiagnostics(e, "metadata_ready")
	if err = s.engine.SaveMetadata(e.task.ID); err != nil {
		slog.Error("cache torrent metadata", "task_id", e.task.ID, "err", err)
		t.Error = "已取得文件信息，但无法缓存元数据；重启后可能需要重新查找节点。请检查存储目录权限或磁盘空间。"
	}
	if err = e.handle.SetFileSelection(selection(t)); err != nil {
		s.failLocked(e, "设置文件选择失败")
		return
	}
	if err = s.commitLocked(e, t); err != nil {
		slog.Error("metadata persistence", "err", err)
		e.handle.Pause()
		return
	}
	s.scheduleLocked()
}

func metadataTimeoutMessage(t *Task) string {
	if t.Peers == 0 && t.Seeders == 0 {
		return "获取资源信息超时，当前未连接到节点。请核对磁力链接是否完整，并检查本机网络或 DHT/Tracker 连接；也可以稍后重试，或更换有在线来源的链接。"
	}
	return "已连接节点但仍未取得资源信息。请稍后重试，或检查该资源的来源节点是否可用。"
}

func (s *Service) metadataSnapshot(e *entry) (*Task, error) {
	t := clone(e.task)
	oldStatus := t.Status
	saved := map[int]bool{}
	for _, f := range t.Files {
		saved[f.Index] = f.Selected
	}
	t.Files = []File{}
	t.Name = e.handle.Name()
	for _, f := range e.handle.Files() {
		clean := filepath.Clean(filepath.FromSlash(f.Path))
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return nil, errUnsafeMetadata
		}
		kind, playable := Classify(f.Path)
		t.Files = append(t.Files, File{Index: f.Index, Path: f.Path, Size: f.Length, Completed: f.BytesCompleted, Selected: saved[f.Index], MediaType: kind, Playable: playable})
	}
	if oldStatus == Metadata {
		t.Status = Waiting
	}
	if oldStatus == Downloading || oldStatus == Queued {
		t.Status = Queued
	}
	recalculate(t)
	if t.TotalSize > 0 {
		if err := s.quotaLocked(t); err != nil {
			for i := range t.Files {
				t.Files[i].Selected = false
			}
			t.Status = Paused
			if oldStatus == Metadata || oldStatus == Waiting {
				t.Status = Waiting
			}
			t.Error = "空间不足，请减少选择或清理磁盘"
			recalculate(t)
		}
	}
	if t.Status == Completed && t.Completed < t.TotalSize {
		t.Status = Queued
		t.CompletedAt = nil
	}
	return t, nil
}
func selection(t *Task) []int {
	out := []int{}
	for _, f := range t.Files {
		if f.Selected {
			out = append(out, f.Index)
		}
	}
	return out
}
func recalculate(t *Task) {
	t.TotalSize = 0
	t.Completed = 0
	t.Progress = 0
	t.ETA = nil
	for _, f := range t.Files {
		if f.Selected {
			t.TotalSize += f.Size
			t.Completed += f.Completed
		}
	}
	if t.TotalSize > 0 {
		t.Progress = float64(t.Completed) / float64(t.TotalSize)
		if t.Progress > 1 {
			t.Progress = 1
		}
	}
	if t.DownSpeed > 0 && t.TotalSize > t.Completed {
		eta := (t.TotalSize - t.Completed) / t.DownSpeed
		t.ETA = &eta
	}
}
