package task

import (
	"context"
	"errors"
	"magnet-player/server/internal/torrentfile"
)

var ErrTorrentMismatch = errors.New("种子与当前任务的磁力哈希不一致，请选择同一资源的种子")

// ImportTorrent creates or enriches a task using bounded, validated local metainfo.
func (s *Service) ImportTorrent(ctx context.Context, data []byte, mode Mode, expectedID string) (*Task, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if mode == "" {
		mode = DownloadMode
	}
	if mode != DownloadMode && mode != PlayOnlyMode {
		return nil, false, ErrInvalidMode
	}
	file, err := torrentfile.Parse(data)
	if err != nil {
		return nil, false, err
	}
	if expectedID != "" && expectedID != file.Magnet.InfoHash {
		return nil, false, ErrTorrentMismatch
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.tasks[file.Magnet.InfoHash]
	if expectedID != "" && old == nil {
		return nil, false, ErrNotFound
	}
	if old == nil && len(s.tasks) >= s.cfg.BT.MaxTasks {
		return nil, false, ErrTooMany
	}
	if err = s.engine.ImportMetadata(file); err != nil {
		return nil, false, err
	}
	if old != nil && (!old.metadata || old.task.Status == Failed) {
		t, err := s.restartMetadataLocked(old)
		return t, true, err
	}
	return s.createLocked(file.Magnet, mode)
}
