package task

import (
	"net/url"

	"magnet-player/server/internal/magnet"
)

func (s *Service) mergeTrackers(e *entry, m *magnet.Magnet) error {
	if len(m.Trackers) == 0 {
		return nil
	}
	existing, err := magnet.Parse(e.task.Magnet)
	if err != nil {
		return err
	}
	raw := existing.Raw
	for _, tr := range m.Trackers {
		extra := "&tr=" + url.QueryEscape(tr)
		if len(raw)+len(extra) <= 16384 {
			raw += extra
		}
	}
	merged, err := magnet.Parse(raw)
	if err != nil {
		return err
	}
	if len(merged.Trackers) <= len(existing.Trackers) {
		return nil
	}
	t := clone(e.task)
	t.Magnet = merged.Raw
	if err = s.commitLocked(e, t); err != nil {
		return err
	}
	if handle, ok := e.handle.(interface{ AddTrackers([]string) }); ok {
		handle.AddTrackers(merged.Trackers[len(existing.Trackers):])
	}
	return nil
}
