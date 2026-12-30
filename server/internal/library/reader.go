package library

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/task"
)

type reader struct {
	library    *Library
	item       record
	ctx        context.Context
	file       *os.File
	pos, index int64
	chunk      []byte
	capture    []string
	once       sync.Once
}

func key(id string, index int) string { return fmt.Sprintf("%s/%d", id, index) }

func itemFile(v Video) task.File {
	kind, playable := task.Classify(v.Name)
	return task.File{Index: 0, Path: v.Name, Size: v.Size, Completed: v.Cached, MediaType: kind, Playable: playable}
}

// Task exposes the single-file player model without creating a torrent or contacting peers.
func (l *Library) Task(id string) (*task.Task, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	item, ok := l.Items[id]
	if !ok {
		return nil, task.ErrNotFound
	}
	v := item.Video
	if v.Source == "local" {
		v.Cached = v.Size
	} else {
		v.Cached = l.cache.coverage()[v.ID]
	}
	return &task.Task{ID: id, Mode: task.PlayOnlyMode, Name: v.Name, Status: task.Waiting, CreatedAt: v.Created, UpdatedAt: v.Created, Files: []task.File{itemFile(v)}}, nil
}

// Open resolves a standalone video or an exact persisted binding. A nil reader means BT owns the request.
func (l *Library) Open(ctx context.Context, id string, index int) (engine.FileReader, *task.File, error) {
	mediaID := id
	if !strings.HasPrefix(id, "media-") {
		l.mu.Lock()
		match, ok := l.Matches[key(id, index)]
		l.mu.Unlock()
		if !ok || match.Boundary != 0 {
			return nil, nil, nil
		}
		mediaID = match.VideoID
	} else if index != 0 {
		return nil, nil, task.ErrFileNotFound
	}
	r, err := l.open(ctx, mediaID)
	if err != nil {
		return nil, nil, err
	}
	f := itemFile(r.item.Video)
	f.Index = index
	return r, &f, nil
}

func (l *Library) open(ctx context.Context, id string) (*reader, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	item, ok := l.Items[id]
	if !ok {
		return nil, task.ErrFileNotFound
	}
	r := &reader{library: l, item: item, ctx: ctx, index: -1}
	if item.Source == "local" {
		f, err := os.Open(filepath.Join(l.dir, id+".video"))
		if err != nil {
			return nil, err
		}
		r.file = f
	} else if _, err := l.allow(item.URL); err != nil {
		return nil, err
	}
	l.active[id]++
	return r, nil
}

func (r *reader) Close() error {
	var err error
	r.once.Do(func() {
		if r.file != nil {
			err = r.file.Close()
		}
		r.library.mu.Lock()
		defer r.library.mu.Unlock()
		r.library.active[r.item.ID]--
	})
	return err
}

func (r *reader) SetContext(ctx context.Context) { r.ctx = ctx }
func (r *reader) SetReadahead(int64)             {}
func (r *reader) Seek(off int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = r.pos
	case io.SeekEnd:
		base = r.item.Size
	default:
		return 0, os.ErrInvalid
	}
	if off < -base || off > r.item.Size-base {
		return 0, os.ErrInvalid
	}
	r.pos = base + off
	return r.pos, nil
}

func (r *reader) Read(p []byte) (int, error) {
	size := r.item.blockSize()
	n, err := r.ReadAt(p[:min(int64(len(p)), size-r.pos%size)], r.pos)
	r.pos += int64(n)
	return n, err
}

func (r *reader) ReadAt(p []byte, offset int64) (int, error) {
	var n int
	if offset < 0 {
		return 0, os.ErrInvalid
	}
	for len(p) > 0 {
		if err := r.ctx.Err(); err != nil {
			return n, err
		}
		if offset >= r.item.Size {
			return n, io.EOF
		}
		index := offset / r.item.blockSize()
		if r.index != index {
			chunk, err := r.load(index)
			if err != nil {
				return n, err
			}
			r.chunk, r.index = chunk, index
		}
		copied := copy(p, r.chunk[offset%r.item.blockSize():])
		p = p[copied:]
		n += copied
		offset += int64(copied)
	}
	return n, nil
}

func (r *reader) load(index int64) ([]byte, error) {
	start := index * r.item.blockSize()
	size := min(r.item.blockSize(), r.item.Size-start)
	var data []byte
	var err error
	if r.file != nil {
		data = make([]byte, size)
		_, err = r.file.ReadAt(data, start)
	} else {
		data, err = r.library.cache.read(r.item.ID, index, size, func() ([]byte, error) {
			data, err := r.library.fetch(r.ctx, &r.item, start, size)
			if err == nil && len(r.item.Digests) > 0 && (index >= int64(len(r.item.Digests)) || digest(data) != r.item.Digests[index]) {
				return nil, ErrMismatch
			}
			return data, err
		})
	}
	if err != nil {
		return nil, err
	}
	if r.capture != nil {
		r.capture[index] = digest(data)
	}
	if r.file != nil || len(r.item.Digests) > 0 {
		if index >= int64(len(r.item.Digests)) || digest(data) != r.item.Digests[index] {
			return nil, ErrMismatch
		}
	}
	return data, nil
}
