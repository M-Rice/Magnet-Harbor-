package task

import (
	"magnet-player/server/internal/disk"
	"os"
	"path/filepath"
)

func (s *Service) quotaLocked(proposed *Task) error {
	var reserved, additional int64
	account := func(t *Task) {
		if t.Mode == PlayOnlyMode {
			return
		}
		for _, f := range t.Files {
			if f.Selected {
				reserved += f.Size
			} else {
				reserved += f.Completed
			}
		}
	}
	for id, e := range s.tasks {
		if id != proposed.ID {
			account(e.task)
		}
	}
	account(proposed)
	if s.cfg.Storage.DiskQuotaGB > 0 && reserved > s.cfg.Storage.DiskQuotaGB<<30 {
		return ErrQuota
	}
	for _, f := range proposed.Files {
		if f.Selected {
			additional += max(int64(0), f.Size-f.Completed)
		}
	}
	free, err := disk.Free(s.cfg.Storage.DownloadDir)
	if err != nil {
		return err
	}
	if uint64(additional) > free {
		return ErrQuota
	}
	return nil
}

// StorageStatus returns logical download size and real filesystem free space.
func (s *Service) StorageStatus() (uint64, int64, error) {
	free, err := disk.Free(s.cfg.Storage.DownloadDir)
	if err != nil {
		return 0, 0, err
	}
	var used int64
	err = filepath.WalkDir(s.cfg.Storage.DownloadDir, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			i, e := d.Info()
			if e != nil {
				return e
			}
			used += i.Size()
		}
		return nil
	})
	return free, used, err
}
