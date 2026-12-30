package library

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"magnet-player/server/internal/magnet"
)

func originClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{DialContext: magnet.PublicDial, DisableCompression: true,
			MaxConnsPerHost: 4, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 12 * time.Second},
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (l *Library) allow(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") || magnet.ValidateTracker(raw) != nil {
		return nil, ErrHost
	}
	for _, host := range l.cfg.HTTPHosts {
		if strings.EqualFold(u.Host, strings.TrimSpace(host)) {
			return u, nil
		}
	}
	return nil, ErrHost
}

func validator(h http.Header) string {
	tag := h.Get("ETag")
	if len(tag) >= 2 && len(tag) <= 1024 && strings.HasPrefix(tag, "\"") && strings.HasSuffix(tag, "\"") {
		return tag
	}
	modified := h.Get("Last-Modified")
	if _, err := http.ParseTime(modified); err == nil {
		return modified
	}
	return ""
}

// Register checks a small bounded Range before saving a versioned HTTP video source.
func (l *Library) Register(ctx context.Context, raw, name string) (Video, error) {
	u, err := l.allow(raw)
	if err != nil {
		return Video{}, err
	}
	if name == "" {
		name = path.Base(u.Path)
	}
	if !validName(name) {
		return Video{}, ErrFormat
	}
	item := record{Video: Video{Name: name, Source: "http", Created: time.Now().UTC()}, URL: raw}
	if _, err = l.fetch(ctx, &item, 0, 512); err != nil {
		return Video{}, err
	}
	item.ID = "media-" + digest([]byte(fmt.Sprintf("http-v1\x00%s\x00%s\x00%d", raw, item.Version, item.Size)))
	return l.commit(item, "")
}

func (l *Library) fetch(ctx context.Context, item *record, start, length int64) ([]byte, error) {
	if _, err := l.allow(item.URL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, item.URL, nil)
	if err != nil {
		return nil, ErrHost
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+length-1))
	req.Header.Set("Accept-Encoding", "identity")
	if item.Version != "" {
		req.Header.Set("If-Range", item.Version)
	}
	resp, err := l.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrRange
	}
	defer resp.Body.Close()
	if resp.StatusCode != 206 || resp.Header.Get("Content-Encoding") != "" {
		return nil, ErrRange
	}
	cr := resp.Header.Get("Content-Range")
	_, total, ok := strings.Cut(cr, "/")
	n, err := strconv.ParseInt(total, 10, 64)
	if !ok || err != nil || n <= start || n > 1<<40 {
		return nil, ErrRange
	}
	length = min(length, n-start)
	if cr != fmt.Sprintf("bytes %d-%d/%d", start, start+length-1, n) || (resp.ContentLength >= 0 && resp.ContentLength != length) {
		return nil, ErrRange
	}
	version := validator(resp.Header)
	if version == "" || item.Size != 0 && (n != item.Size || item.Version != version) {
		return nil, ErrRange
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, length+1))
	if err != nil || int64(len(b)) != length {
		return nil, ErrRange
	}
	if item.Size == 0 {
		if !videoHeader(b) {
			return nil, ErrFormat
		}
		item.Size = n
		item.Version = version
	}
	return b, nil
}
