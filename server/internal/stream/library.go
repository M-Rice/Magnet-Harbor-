package stream

import (
	"context"
	"strings"

	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/task"
)

func (h *Handler) lookup(id string) (*task.Task, error) {
	if strings.HasPrefix(id, "media-") && h.Library != nil {
		return h.Library.Task(id)
	}
	return h.Tasks.Get(id)
}

func (h *Handler) open(ctx context.Context, id string, index int) (engine.FileReader, *task.File, bool, error) {
	if h.Library != nil {
		r, f, err := h.Library.Open(ctx, id, index)
		if err != nil {
			return nil, nil, false, err
		}
		if r != nil {
			if !strings.HasPrefix(id, "media-") {
				t, err := h.Tasks.Get(id)
				if err != nil || index < 0 || index >= len(t.Files) || t.Files[index].Size != f.Size {
					r.Close()
					return nil, nil, false, task.ErrFileNotFound
				}
				f.Path = t.Files[index].Path
			}
			return r, f, true, nil
		}
	}
	r, f, err := h.Tasks.OpenFile(ctx, id, index)
	return r, f, false, err
}

func (h *Handler) playContext(ctx context.Context, id string, independent bool) (context.Context, context.CancelFunc) {
	if independent {
		return context.WithCancel(ctx)
	}
	return h.Tasks.StreamContext(ctx, id)
}
