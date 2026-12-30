package testutil

import (
	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/torrentfile"
	"strings"
)

// ImportMetadata makes validated metainfo available to current and restored test tasks.
func (e *Engine) ImportMetadata(file *torrentfile.File) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Metadata == nil {
		e.Metadata = map[string]*torrentfile.File{}
	}
	e.Metadata[file.Magnet.InfoHash] = file
	if h := e.Handles[file.Magnet.InfoHash]; h != nil {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.applyMetadata(file)
		select {
		case <-h.Ready:
		default:
			close(h.Ready)
		}
	}
	return nil
}

// SaveMetadata is a no-op for in-memory fixtures.
func (e *Engine) SaveMetadata(string) error { return nil }

// ForgetMetadata clears imported metainfo when the fixture task is deleted.
func (e *Engine) ForgetMetadata(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.Metadata, id)
	return nil
}

func (h *Handle) applyMetadata(file *torrentfile.File) {
	h.DisplayName = file.Info.BestName()
	h.Info = nil
	if len(file.Info.Files) == 0 {
		h.Info = []engine.FileInfo{{Index: 0, Path: h.DisplayName, Length: file.Info.Length}}
		return
	}
	for i, f := range file.Info.Files {
		h.Info = append(h.Info, engine.FileInfo{Index: i, Path: h.DisplayName + "/" + strings.Join(f.BestPath(), "/"), Length: f.Length})
	}
}
