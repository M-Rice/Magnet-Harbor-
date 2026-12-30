package task

import (
	"context"
	"log/slog"
	"path/filepath"
	"time"

	"magnet-player/server/internal/torrentfile"
)

func (s *Service) lookupMetadata(ctx context.Context, e *entry, id string) {
	defer s.wg.Done()
	delay := time.NewTimer(150 * time.Millisecond)
	defer delay.Stop()
	select {
	case <-ctx.Done():
		return
	case <-e.handle.MetadataReady():
		return
	case <-delay.C:
	}
	select {
	case <-ctx.Done():
		return
	case <-e.handle.MetadataReady():
		return
	case s.metadataLookups <- struct{}{}:
		defer func() { <-s.metadataLookups }()
	}
	select {
	case <-e.handle.MetadataReady():
		return
	default:
	}
	sources := s.cfg.BT.MetadataSources
	if !s.cfg.BT.PublicMetadataCache {
		sources = nil
	}
	dir := filepath.Join(s.cfg.Storage.DataDir, "metadata-mirror")
	file, source, err := torrentfile.Lookup(ctx, id, dir, sources)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		slog.Info("task_metadata_cache_unavailable", "task_id", id, "err", err)
		return
	}
	if file == nil {
		slog.Info("task_metadata_cache_miss", "task_id", id)
		return
	}
	s.applyCachedMetadata(ctx, e, file, source)
}

func (s *Service) applyCachedMetadata(ctx context.Context, e *entry, file *torrentfile.File, source string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := file.Magnet.InfoHash
	if ctx.Err() != nil || s.tasks[id] != e || e.metadata || e.task.Status != Metadata {
		return
	}
	select {
	case <-e.handle.MetadataReady():
		return
	default:
	}
	if err := s.engine.ImportMetadata(file); err != nil {
		slog.Warn("task_metadata_cache_import_failed", "task_id", id, "err", err)
		return
	}
	slog.Info("task_metadata_cache_hit", "task_id", id, "source", source)
}
