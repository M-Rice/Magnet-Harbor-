// Package library owns independent video copies, verified task bindings and HTTP range caches.
package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"magnet-player/server/internal/config"
	"magnet-player/server/internal/disk"
	"magnet-player/server/internal/task"
)

var (
	ErrFormat   = errors.New("请选择可识别的视频原文件，不支持未完成下载或网页")
	ErrHost     = errors.New("只允许管理员配置的公网 HTTP 或 HTTPS 视频源")
	ErrRange    = errors.New("视频源无法按范围读取，或文件版本已变化，请检查直链")
	ErrBusy     = errors.New("该视频正在使用，或已有导入操作进行中，请稍后重试")
	ErrMismatch = errors.New("文件长度或分片校验与磁力文件不符")
	ErrMissing  = errors.New("没有可供校验的种子信息，请先导入对应种子")
)

// Keep first-byte probes inexpensive on slow HTTP origins. Local copies use larger blocks.
const chunkSize int64 = 1 << 20
const httpBlockSize int64 = 128 << 10
const reserve = 256 << 20

type Video struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Source   string    `json:"source"`
	Created  time.Time `json:"created"`
	Cached   int64     `json:"cached"`
	Playable string    `json:"playable"`
}

type record struct {
	Video
	URL     string
	Version string
	Digests []string
}

func (r record) blockSize() int64 {
	if r.Source == "http" {
		return httpBlockSize
	}
	return chunkSize
}

type Binding struct {
	TaskID   string `json:"taskId"`
	Index    int    `json:"index"`
	VideoID  string `json:"videoId"`
	Verified int64  `json:"verified"`
	Boundary int64  `json:"boundary"`
}
type catalog struct {
	Items   map[string]record
	Matches map[string]Binding
}
type Listing struct {
	Videos     []Video   `json:"videos"`
	Matches    []Binding `json:"matches"`
	Hosts      []string  `json:"hosts"`
	Limit      int64     `json:"limit"`
	Used       int64     `json:"used"`
	CacheLimit int64     `json:"cacheLimit"`
}
type Library struct {
	mu  sync.Mutex
	dir string
	cfg config.StorageConfig
	catalog
	active map[string]int
	busy   chan struct{}
	client *http.Client
	cache  *blockCache
}

// New loads a private catalog. Paths, remote URLs and validators never leave the server.
func New(cfg config.StorageConfig) (*Library, error) {
	dir := filepath.Join(cfg.DataDir, "library")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	l := &Library{dir: dir, cfg: cfg, active: map[string]int{}, busy: make(chan struct{}, 1), client: originClient()}
	if err := l.load(); err != nil {
		return nil, err
	}
	cache, err := newBlockCache(filepath.Join(dir, "blocks"), cfg.MediaCacheMB<<20)
	if err != nil {
		return nil, err
	}
	l.cache = cache
	return l, nil
}
func (l *Library) load() error {
	l.catalog = catalog{Items: map[string]record{}, Matches: map[string]Binding{}}
	raw, err := os.ReadFile(filepath.Join(l.dir, "catalog.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &l.catalog); err != nil {
		return err
	}
	if l.Items == nil || l.Matches == nil {
		return errors.New("视频库索引无效")
	}
	for key, r := range l.Items {
		_, err := hex.DecodeString(strings.TrimPrefix(key, "media-"))
		if err != nil || !strings.HasPrefix(key, "media-") || len(key) != 70 || key != r.ID || r.Size <= 0 || !validName(r.Name) {
			return errors.New("视频库记录无效")
		}
		if r.Source != "local" && (r.Source != "http" || r.Version == "" || r.URL == "") {
			return errors.New("视频来源无效")
		}
		if (r.Source == "local" || len(r.Digests) > 0) && int64(len(r.Digests)) != (r.Size-1)/r.blockSize()+1 {
			return errors.New("视频分块摘要不完整")
		}
	}
	for k, b := range l.Matches {
		r, ok := l.Items[b.VideoID]
		if !ok || k != key(b.TaskID, b.Index) || b.Boundary != 0 || b.Verified != r.Size || len(r.Digests) == 0 {
			return errors.New("视频匹配记录无效")
		}
	}
	return nil
}

func atomicWrite(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".writing-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

func (l *Library) saveLocked() error {
	raw, err := json.Marshal(l.catalog)
	if err != nil {
		return err
	}
	return atomicWrite(l.dir, "catalog.json", raw)
}

// List reports managed data and cache coverage without exposing secret URL parameters.
func (l *Library) List() Listing {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := Listing{Videos: []Video{}, Matches: []Binding{}, Hosts: append([]string{}, l.cfg.HTTPHosts...), Limit: l.cfg.LibraryGB << 30, CacheLimit: l.cfg.MediaCacheMB << 20}
	sizes := l.cache.coverage()
	for _, item := range l.Items {
		v := item.Video
		_, v.Playable = task.Classify(v.Name)
		if v.Source == "local" {
			v.Cached = v.Size
			result.Used += v.Size
		} else {
			v.Cached = sizes[v.ID]
		}
		result.Videos = append(result.Videos, v)
	}
	sort.Slice(result.Videos, func(i, j int) bool { return result.Videos[i].Created.After(result.Videos[j].Created) })
	for _, binding := range l.Matches {
		result.Matches = append(result.Matches, binding)
	}
	return result
}

func (l *Library) commit(item record, temp string) (Video, error) {
	_, item.Playable = task.Classify(item.Name)
	l.mu.Lock()
	defer l.mu.Unlock()
	if old, ok := l.Items[item.ID]; ok {
		return old.Video, nil
	}
	if len(l.Items) >= 1000 {
		return Video{}, task.ErrTooMany
	}
	path := filepath.Join(l.dir, item.ID+".video")
	if temp != "" {
		if err := os.Rename(temp, path); err != nil {
			return Video{}, err
		}
	}
	l.Items[item.ID] = item
	if err := l.saveLocked(); err != nil {
		delete(l.Items, item.ID)
		if temp != "" {
			if cleanup := os.Remove(path); cleanup != nil {
				return Video{}, errors.Join(err, cleanup)
			}
		}
		return Video{}, err
	}
	return item.Video, nil
}

// Delete removes only library-owned data and releases associated task bindings.
func (l *Library) Delete(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	item, ok := l.Items[id]
	if !ok {
		return task.ErrFileNotFound
	}
	if l.active[id] > 0 {
		return ErrBusy
	}
	removed := map[string]Binding{}
	for k, b := range l.Matches {
		if b.VideoID == id {
			removed[k] = b
			delete(l.Matches, k)
		}
	}
	delete(l.Items, id)
	delete(l.active, id)
	if err := l.saveLocked(); err != nil {
		for k, b := range removed {
			l.Matches[k] = b
		}
		l.Items[id] = item
		return err
	}
	if item.Source == "local" {
		if err := os.Remove(filepath.Join(l.dir, id+".video")); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return l.cache.purge(id)
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func validName(name string) bool {
	kind, _ := task.Classify(name)
	return kind == "video" && len(name) <= 255 && !strings.ContainsAny(name, "/\\\x00\r\n")
}

// Upload streams an explicit user upload into managed storage. Original files are never modified.
func (l *Library) Upload(ctx context.Context, name string, size int64, body io.Reader) (Video, error) {
	if !validName(name) || size <= 0 {
		return Video{}, ErrFormat
	}
	select {
	case l.busy <- struct{}{}:
		defer func() { <-l.busy }()
	default:
		return Video{}, ErrBusy
	}
	listing := l.List()
	free, err := disk.Free(l.dir)
	if err != nil {
		return Video{}, err
	}
	if size > listing.Limit-listing.Used || uint64(size)+reserve > free {
		return Video{}, task.ErrQuota
	}
	f, err := os.CreateTemp(l.dir, ".import-")
	if err != nil {
		return Video{}, err
	}
	defer os.Remove(f.Name())
	item, err := ingest(ctx, f, name, size, body)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Video{}, err
	}
	return l.commit(item, f.Name())
}

func ingest(ctx context.Context, f *os.File, name string, size int64, body io.Reader) (record, error) {
	item := record{Video: Video{Name: name, Size: size, Source: "local", Created: time.Now().UTC()}}
	sum := sha256.New()
	buf := make([]byte, chunkSize)
	for pos := int64(0); pos < size; pos += chunkSize {
		if err := ctx.Err(); err != nil {
			return item, err
		}
		chunk := buf[:min(size-pos, chunkSize)]
		if _, err := io.ReadFull(body, chunk); err != nil {
			return item, ErrFormat
		}
		if pos == 0 && !videoHeader(chunk) {
			return item, ErrFormat
		}
		if _, err := f.Write(chunk); err != nil {
			return item, err
		}
		sum.Write(chunk)
		item.Digests = append(item.Digests, digest(chunk))
	}
	item.ID = "media-" + hex.EncodeToString(sum.Sum(nil))
	return item, ctx.Err()
}

func videoHeader(b []byte) bool {
	if len(b) < 12 {
		return false
	}
	switch string(b[4:8]) {
	case "ftyp", "moov", "mdat", "wide", "free":
		return true
	}
	switch string(b[:4]) {
	case "\x1a\x45\xdf\xa3", ".RMF", "RIFF", "\x30\x26\xb2\x75":
		return true
	}
	return string(b[:3]) == "FLV" || (len(b) > 188 && b[0] == 0x47 && b[188] == 0x47)
}
