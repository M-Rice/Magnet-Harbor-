package engine

import (
	"context"
	"errors"
	"fmt"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/iplist"
	"github.com/anacrolix/torrent/storage"
	"golang.org/x/time/rate"
	"log/slog"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/magnet"
	"net"
	"os"
	"path/filepath"
	"sync"
)

type Anacrolix struct {
	client        *torrent.Client
	storage       storage.ClientImplCloser
	streamStorage storage.ClientImplCloser
	dir           string
	streamDir     string
	trackers      []string
	fresh         []string
	stopRefresh   context.CancelFunc
	refreshWG     sync.WaitGroup
	mu            sync.Mutex
	handles       map[string]*handle
	logs          *engineLog
}
type handle struct {
	t        *torrent.Torrent
	playOnly bool
	id       string
	owner    *Anacrolix
	seen     map[string]bool
	added    int
}
type publicOnly struct{}

func (publicOnly) NumRanges() int                        { return 1 }
func (publicOnly) Lookup(ip net.IP) (iplist.Range, bool) { return iplist.Range{}, !magnet.PublicIP(ip) }

// New initializes a pure-Go torrent client with isolated hash-based storage.
func New(c config.BTConfig, dir, streamDir string) (*Anacrolix, error) {
	return newClient(c, dir, streamDir, true)
}
func newClient(c config.BTConfig, dir, streamDir string, filter bool) (*Anacrolix, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(streamDir, 0700); err != nil {
		return nil, err
	}
	logs := newEngineLog()
	cfg := clientConfig(c, dir, filter)
	cfg.Callbacks = logs.callbacks()
	st := storage.NewFileByInfoHash(dir)
	streamSt := storage.NewFileByInfoHash(streamDir)
	cfg.DefaultStorage = st
	if c.UploadRateLimitKBPS > 0 {
		cfg.UploadRateLimiter = rate.NewLimiter(rate.Limit(c.UploadRateLimitKBPS*1024), 256*1024)
	}
	if c.DownloadRateLimitKBPS > 0 {
		cfg.DownloadRateLimiter = rate.NewLimiter(rate.Limit(c.DownloadRateLimitKBPS*1024), 256*1024)
	}
	client, e := torrent.NewClient(cfg)
	if e != nil {
		st.Close()
		streamSt.Close()
		return nil, e
	}
	bt := &Anacrolix{client: client, storage: st, streamStorage: streamSt, dir: dir, streamDir: streamDir,
		trackers: c.ExtraTrackers, handles: map[string]*handle{}, logs: logs}
	logs.start(bt)
	if filter && c.RefreshTrackers {
		bt.startRefresh()
	}
	slog.Info("bt_engine_started", "component", "bt", "listen_port", client.LocalPort(),
		"dht_enabled", !cfg.NoDHT, "pex_enabled", !cfg.DisablePEX,
		"public_filter", filter, "webseeds_enabled", !cfg.DisableWebseeds,
		"webtorrent_enabled", !cfg.DisableWebtorrent, "tracker_count", len(c.ExtraTrackers))
	return bt, nil
}

var publicDial = magnet.PublicDial

// Add registers a magnet without selecting any file data.
func (e *Anacrolix) Add(ctx context.Context, m *magnet.Magnet, playOnly bool) (Handle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if h := e.handles[m.InfoHash]; h != nil {
		return h, nil
	}
	spec, err := torrent.TorrentSpecFromMagnetUri(m.Raw)
	if err != nil {
		return nil, err
	}
	meta, err := e.loadMetadata(m.InfoHash)
	if err != nil {
		slog.Warn("bt_invalid_local_cache", "task_id", m.InfoHash, "err", err)
	}
	var cached []string
	if meta != nil {
		spec.InfoBytes = meta.Meta.InfoBytes
		cached = meta.Magnet.Trackers
	}
	spec.Trackers = trackerTiers(m.Trackers, e.trackers, cached)
	e.logs.register(m.InfoHash)
	if playOnly {
		spec.AddTorrentOpts.Storage = e.streamStorage
	}
	t, _, err := e.client.AddTorrentSpec(spec)
	if err != nil {
		e.logs.forget(m.InfoHash)
		return nil, err
	}
	t.DisallowDataDownload()
	h := &handle{t: t, playOnly: playOnly, id: m.InfoHash, owner: e, seen: map[string]bool{}}
	for _, tier := range spec.Trackers {
		h.seen[tier[0]] = true
	}
	h.addFresh(e.fresh)
	e.handles[m.InfoHash] = h
	slog.Info("bt_task_added", "component", "bt", "task_id", m.InfoHash,
		"play_only", playOnly, "cached_metadata", meta != nil, "tracker_tiers", len(spec.Trackers))
	return h, nil
}

func (h *handle) IsPlayOnly() bool { return h.playOnly }

// Remove drops the torrent and optionally removes only its hash directory.
func (e *Anacrolix) Remove(id string, deleteFiles bool) error {
	return e.release(id, deleteFiles, true)
}

// Detach closes an old handle for task retry without clearing its verified playback pieces.
func (e *Anacrolix) Detach(id string) error {
	return e.release(id, false, false)
}

func (e *Anacrolix) release(id string, deleteFiles, clearStream bool) error {
	if len(id) != 40 {
		return fmt.Errorf("invalid task id")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if h := e.handles[id]; h != nil {
		h.t.Drop()
		delete(e.handles, id)
		e.logs.forget(id)
		if h.playOnly && clearStream {
			target := filepath.Join(e.streamDir, id)
			rel, err := filepath.Rel(e.streamDir, target)
			if err != nil || rel != id {
				return fmt.Errorf("unsafe stream cache path")
			}
			if err := os.RemoveAll(target); err != nil {
				return err
			}
		}
	}
	if deleteFiles {
		target := filepath.Join(e.dir, id)
		rel, err := filepath.Rel(e.dir, target)
		if err != nil || rel != id {
			return fmt.Errorf("unsafe data path")
		}
		return os.RemoveAll(target)
	}
	return nil
}

// Close stops all torrent operations then closes the owned storage database.
func (e *Anacrolix) Close() error {
	if e.stopRefresh != nil {
		e.stopRefresh()
		e.refreshWG.Wait()
	}
	e.logs.close()
	e.client.Close()
	return errors.Join(e.storage.Close(), e.streamStorage.Close())
}
func (h *handle) MetadataReady() <-chan struct{} { return h.t.GotInfo() }
func (h *handle) Name() string                   { return h.t.Name() }
func (h *handle) Files() []FileInfo {
	if h.t.Info() == nil {
		return nil
	}
	out := []FileInfo{}
	for i, f := range h.t.Files() {
		out = append(out, FileInfo{i, f.Path(), f.Length(), f.BytesCompleted()})
	}
	return out
}
func (h *handle) SetFileSelection(indexes []int) error {
	selected := map[int]bool{}
	for _, i := range indexes {
		if i < 0 || i >= len(h.t.Files()) {
			return fmt.Errorf("invalid file index")
		}
		selected[i] = true
	}
	for i, f := range h.t.Files() {
		p := torrent.PiecePriorityNone
		if selected[i] {
			p = torrent.PiecePriorityNormal
		}
		f.SetPriority(p)
	}
	return nil
}
func (h *handle) Pause() error  { h.t.DisallowDataDownload(); h.t.DisallowDataUpload(); return nil }
func (h *handle) Resume() error { h.t.AllowDataDownload(); h.t.AllowDataUpload(); return nil }
func (h *handle) Stats() Stats {
	s := h.t.Stats()
	return Stats{s.BytesReadData.Int64(), s.BytesWrittenData.Int64(), s.ActivePeers, s.ConnectedSeeders}
}
func (h *handle) NewFileReader(i int) (FileReader, error) {
	if h.t.Info() == nil {
		return nil, fmt.Errorf("metadata not ready")
	}
	files := h.t.Files()
	if i < 0 || i >= len(files) {
		return nil, fmt.Errorf("invalid file index")
	}
	return files[i].NewReader(), nil
}
