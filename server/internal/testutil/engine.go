// Package testutil supplies deterministic in-memory torrents for business and HTTP tests.
package testutil

import (
	"bytes"
	"context"
	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/magnet"
	"magnet-player/server/internal/torrentfile"
	"sync"
)

type Engine struct {
	mu            sync.Mutex
	Handles       map[string]*Handle
	AutoReady     bool
	Content       []byte
	FileSize      int64
	PlayOnlyTasks map[string]bool
	Metadata      map[string]*torrentfile.File
}
type Handle struct {
	mu          sync.Mutex
	Ready       chan struct{}
	Info        []engine.FileInfo
	Paused      bool
	Content     []byte
	DisplayName string
}

// NewEngine creates a controllable engine without any network traffic.
func NewEngine(auto bool) *Engine {
	return &Engine{Handles: map[string]*Handle{}, AutoReady: auto, Content: bytes.Repeat([]byte("verified test content "), 4096), PlayOnlyTasks: map[string]bool{}}
}
func (e *Engine) Add(ctx context.Context, m *magnet.Magnet, playOnly bool) (engine.Handle, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if h := e.Handles[m.InfoHash]; h != nil {
		return h, nil
	}
	h := &Handle{Ready: make(chan struct{}), Paused: true, Content: e.Content, Info: []engine.FileInfo{{Index: 0, Path: "Demo/movie.mp4", Length: max(e.FileSize, int64(len(e.Content)))}}}
	e.Handles[m.InfoHash] = h
	e.PlayOnlyTasks[m.InfoHash] = playOnly
	if file := e.Metadata[m.InfoHash]; file != nil {
		h.applyMetadata(file)
	}
	if e.AutoReady || e.Metadata[m.InfoHash] != nil {
		close(h.Ready)
	}
	return h, nil
}

// Detach drops the test handle for a retry.
func (e *Engine) Detach(id string) error { return e.Remove(id, false) }

func (e *Engine) Remove(id string, files bool) error {
	e.mu.Lock()
	delete(e.Handles, id)
	e.mu.Unlock()
	return nil
}
func (e *Engine) Close() error             { return nil }
func (e *Engine) Handle(id string) *Handle { e.mu.Lock(); defer e.mu.Unlock(); return e.Handles[id] }
func (e *Engine) IsPlayOnly(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.PlayOnlyTasks[id]
}
func (h *Handle) MetadataReady() <-chan struct{} { return h.Ready }
func (h *Handle) Name() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.DisplayName != "" {
		return h.DisplayName
	}
	return "本地测试资源"
}
func (h *Handle) Files() []engine.FileInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]engine.FileInfo{}, h.Info...)
}
func (h *Handle) SetFileSelection(indexes []int) error { return nil }
func (h *Handle) Pause() error                         { h.mu.Lock(); h.Paused = true; h.mu.Unlock(); return nil }
func (h *Handle) Resume() error                        { h.mu.Lock(); h.Paused = false; h.mu.Unlock(); return nil }
func (h *Handle) IsPaused() bool                       { h.mu.Lock(); defer h.mu.Unlock(); return h.Paused }
func (h *Handle) Stats() engine.Stats                  { return engine.Stats{} }
func (h *Handle) NewFileReader(i int) (engine.FileReader, error) {
	return &Reader{Reader: bytes.NewReader(h.Content)}, nil
}

// Complete simulates verified file completion.
func (h *Handle) Complete() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range h.Info {
		h.Info[i].BytesCompleted = h.Info[i].Length
	}
}

type Reader struct{ *bytes.Reader }

func (r *Reader) Close() error               { return nil }
func (r *Reader) SetContext(context.Context) {}
func (r *Reader) SetReadahead(int64)         {}
