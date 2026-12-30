package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/anacrolix/torrent/metainfo"

	"magnet-player/server/internal/piececheck"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/torrentfile"
)

// Match checks every available full v1 piece. Partial results are never served as verified task bytes.
func (l *Library) Match(ctx context.Context, t *task.Task, index int, videoID string) (Binding, error) {
	if index < 0 || index >= len(t.Files) || t.Files[index].MediaType != "video" {
		return Binding{}, task.ErrFileNotFound
	}
	select {
	case l.busy <- struct{}{}:
		defer func() { <-l.busy }()
	default:
		return Binding{}, ErrBusy
	}
	meta, _, err := torrentfile.Lookup(ctx, t.ID, filepath.Join(l.cfg.DataDir, "metainfo"), nil)
	if err != nil || meta == nil {
		return Binding{}, ErrMissing
	}
	r, err := l.open(ctx, videoID)
	if err != nil {
		return Binding{}, err
	}
	defer r.Close()
	if r.item.Size != t.Files[index].Size {
		return Binding{}, ErrMismatch
	}
	if r.item.Source == "http" {
		if r.item.Size > l.cfg.LibraryGB<<30 {
			return Binding{}, task.ErrQuota
		}
		r.capture = make([]string, (r.item.Size+httpBlockSize-1)/httpBlockSize)
	}
	result, err := piececheck.CompareWithNeighbors(meta, index, r, r.item.Size, l.neighbors(ctx, videoID))
	if err != nil {
		return Binding{}, err
	}
	if result.Mismatched != 0 || result.Verified+result.NeedAdjacent != r.item.Size {
		return Binding{}, ErrMismatch
	}
	if err = ctx.Err(); err != nil {
		return Binding{}, err
	}
	b := Binding{TaskID: t.ID, Index: index, VideoID: videoID, Verified: result.Verified, Boundary: result.NeedAdjacent}
	if b.Boundary > 0 {
		return b, nil
	}
	return b, l.bind(b, r.capture)
}

// Only unique local copies can supply adjacent bytes. Never fetch unselected remote videos.
func (l *Library) neighbors(ctx context.Context, target string) piececheck.OpenNeighbor {
	type identity struct {
		name string
		size int64
	}
	index := map[identity]string{}
	l.mu.Lock()
	for id, v := range l.Items {
		if v.Source != "local" || id == target {
			continue
		}
		k := identity{strings.ToLower(v.Name), v.Size}
		if _, duplicate := index[k]; duplicate {
			index[k] = ""
		} else {
			index[k] = id
		}
	}
	l.mu.Unlock()
	return func(f metainfo.FileInfo) (piececheck.Neighbor, error) {
		names := f.BestPath()
		id := index[identity{strings.ToLower(names[len(names)-1]), f.Length}]
		if id == "" {
			return nil, os.ErrNotExist
		}
		return l.open(ctx, id)
	}
}

func (l *Library) bind(b Binding, hashes []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := key(b.TaskID, b.Index)
	old, exists := l.Matches[k]
	item := l.Items[b.VideoID]
	if hashes != nil {
		for _, hash := range hashes {
			if hash == "" {
				return ErrMismatch
			}
		}
		updated := item
		updated.Digests = hashes
		l.Items[b.VideoID] = updated
	}
	l.Matches[k] = b
	if err := l.saveLocked(); err != nil {
		if exists {
			l.Matches[k] = old
		} else {
			delete(l.Matches, k)
		}
		l.Items[b.VideoID] = item
		return err
	}
	return nil
}

// Unbind returns task playback to the normal BT path without removing the video.
func (l *Library) Unbind(id string, index int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := key(id, index)
	b, ok := l.Matches[k]
	if !ok {
		return nil
	}
	delete(l.Matches, k)
	if err := l.saveLocked(); err != nil {
		l.Matches[k] = b
		return err
	}
	return nil
}
