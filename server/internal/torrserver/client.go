// Package torrserver connects only to a dedicated loopback playback engine.
package torrserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"magnet-player/server/internal/torrentfile"
)

// Client keeps credentials, public tracker URLs and media responses off the browser.
type Client struct {
	base, dir string
	http      *http.Client
	slots     chan struct{}
	mu        sync.Mutex
	recent    map[string]time.Time
}

type remoteFile struct {
	ID     int    `json:"id"`
	Path   string `json:"path"`
	Length int64  `json:"length"`
}

type catalog struct {
	Hash  string       `json:"hash"`
	Files []remoteFile `json:"file_stats"`
}

// New disables the integration for port zero. No sidecar requests are made at startup.
func New(port int, dataDir string, limit int) *Client {
	if port == 0 {
		return nil
	}
	return &Client{
		base: "http://127.0.0.1:" + strconv.Itoa(port), dir: filepath.Join(dataDir, "metainfo"),
		http: &http.Client{Transport: &http.Transport{IdleConnTimeout: 30 * time.Second, DisableCompression: true},
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }},
		slots: make(chan struct{}, min(4, limit)), recent: make(map[string]time.Time),
	}
}

// Delay reuses a successful preflight for subsequent requests for the same file.
func (c *Client) Delay(key string, normal time.Duration) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.recent[key]) {
		return min(150*time.Millisecond, normal)
	}
	return normal
}

// Remember marks a file warm only after real data has arrived.
func (c *Client) Remember(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, expiry := range c.recent {
		if now.After(expiry) {
			delete(c.recent, k)
		}
	}
	c.recent[key] = now.Add(25 * time.Second)
}

type lease struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (l *lease) Close() error {
	l.once.Do(l.release)
	return l.ReadCloser.Close()
}

// Open registers verified metainfo and requires the exact requested range and file.
func (c *Client) Open(ctx context.Context, id, name string, size, offset, end int64) (io.ReadCloser, error) {
	if offset < 0 || offset > end || end >= size {
		return nil, errors.New("invalid fallback range")
	}
	select {
	case c.slots <- struct{}{}:
	default:
		return nil, errors.New("fallback busy")
	}
	release := func() { <-c.slots }
	body, err := c.open(ctx, id, name, size, offset, end)
	if err != nil {
		release()
		return nil, err
	}
	return &lease{ReadCloser: body, release: release}, nil
}

func (c *Client) open(ctx context.Context, id, name string, size, offset, end int64) (io.ReadCloser, error) {
	index, err := c.resolve(ctx, id, name, size)
	if err != nil {
		return nil, err
	}
	q := url.Values{"link": {id}, "index": {strconv.Itoa(index)}, "play": {""}}
	target := c.base + "/stream/" + url.PathEscape(path.Base(name)) + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, end))
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	want := fmt.Sprintf("bytes %d-%d/%d", offset, end, size)
	if resp.StatusCode != http.StatusPartialContent || resp.Header.Get("Content-Range") != want ||
		resp.ContentLength != end-offset+1 || resp.Header.Get("Content-Encoding") != "" {
		resp.Body.Close()
		return nil, fmt.Errorf("invalid fallback range response (HTTP %d)", resp.StatusCode)
	}
	return resp.Body, nil
}

func (c *Client) resolve(parent context.Context, id, name string, size int64) (int, error) {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	file, _, err := torrentfile.Lookup(ctx, id, c.dir, nil)
	if err != nil || file == nil || (file.Info.Private != nil && *file.Info.Private) {
		return 0, errors.New("no verified public metainfo")
	}
	var settings struct{ ResponsiveMode, UseDisk *bool }
	if err = c.post(ctx, "/settings", "application/json", strings.NewReader(`{"action":"get"}`), &settings); err != nil {
		return 0, err
	}
	if settings.ResponsiveMode == nil || *settings.ResponsiveMode || settings.UseDisk == nil || *settings.UseDisk {
		return 0, errors.New("fallback must use verified pieces and RAM only")
	}
	status, err := c.upload(ctx, file)
	for err == nil && len(status.Files) == 0 && strings.EqualFold(status.Hash, id) {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		payload, _ := json.Marshal(map[string]string{"action": "get", "hash": id})
		status = catalog{}
		err = c.post(ctx, "/torrents", "application/json", bytes.NewReader(payload), &status)
	}
	if err != nil {
		return 0, err
	}
	return status.match(id, name, size)
}

func (s catalog) match(id, name string, size int64) (int, error) {
	if !strings.EqualFold(s.Hash, id) {
		return 0, errors.New("fallback hash mismatch")
	}
	index := 0
	for _, f := range s.Files {
		if f.Path != name || f.Length != size {
			continue
		}
		if index != 0 || f.ID <= 0 {
			return 0, errors.New("ambiguous fallback file")
		}
		index = f.ID
	}
	if index == 0 {
		return 0, errors.New("fallback file not found")
	}
	return index, nil
}

func (c *Client) upload(ctx context.Context, file *torrentfile.File) (catalog, error) {
	var buf bytes.Buffer
	var result catalog
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", file.Magnet.InfoHash+".torrent")
	if err != nil {
		return result, err
	}
	// The sidecar owns its tracker list. Never forward arbitrary announce or webseed URLs.
	file.Meta.AnnounceList = nil
	if err = file.Meta.Write(part); err != nil {
		return result, err
	}
	if err = form.Close(); err != nil {
		return result, err
	}
	err = c.post(ctx, "/torrent/upload", form.FormDataContentType(), &buf, &result)
	return result, err
}

func (c *Client) post(ctx context.Context, route, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+route, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fallback %s HTTP %d", route, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out)
}
