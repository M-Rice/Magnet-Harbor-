package torrentfile

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"magnet-player/server/internal/magnet"
)

var cacheClient = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     &http.Transport{DialContext: magnet.PublicDial, IdleConnTimeout: 30 * time.Second},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}

type result struct {
	file   *File
	source string
	err    error
}

// Lookup checks the operator's read-only mirror first, then races trusted HTTPS sources.
func Lookup(ctx context.Context, id, mirror string, sources []string) (*File, string, error) {
	hash, err := hex.DecodeString(id)
	if err != nil || len(hash) != 20 {
		return nil, "", fmt.Errorf("invalid torrent cache lookup hash")
	}
	id = strings.ToLower(id)
	if mirror != "" {
		file, err := localCopy(mirror, id)
		if file != nil {
			return file, "local_mirror", nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("metadata_mirror_invalid", "task_id", id, "err", err)
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan result, len(sources))
	for _, source := range sources {
		go func() { results <- fetch(ctx, id, source) }()
	}
	var errs []error
	for range sources {
		select {
		case <-ctx.Done():
			return nil, "", ctx.Err()
		case r := <-results:
			if r.file != nil {
				return r.file, r.source, nil
			}
			if r.err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", r.source, r.err))
			}
			slog.Info("metadata_source_miss", "task_id", id, "source", r.source, "err", r.err)
		}
	}
	return nil, "", errors.Join(errs...)
}

func localCopy(dir, id string) (*File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := id + ".torrent"
	st, err := root.Stat(name)
	if errors.Is(err, os.ErrNotExist) {
		name = strings.ToUpper(id) + ".torrent"
		st, err = root.Stat(name)
	}
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > MaxSize {
		return nil, errors.New("invalid mirror file")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return verified(f, id)
}

func fetch(ctx context.Context, id, template string) result {
	target := strings.NewReplacer("{HASH}", strings.ToUpper(id), "{hash}", id).Replace(template)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return result{err: errors.New("invalid metadata endpoint")}
	}
	r := result{source: req.URL.Hostname()}
	resp, err := getWithRetry(ctx, req)
	if err != nil {
		r.err = errors.New("HTTPS request failed")
		return r
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
	case resp.StatusCode != http.StatusOK:
		r.err = fmt.Errorf("HTTP %d", resp.StatusCode)
	case resp.ContentLength > MaxSize || strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html"):
		r.err = errors.New("unexpected response type or size")
	default:
		r.file, r.err = verified(resp.Body, id)
	}
	return r
}

func getWithRetry(ctx context.Context, req *http.Request) (*http.Response, error) {
	resp, err := cacheClient.Do(req)
	if err == nil && resp.StatusCode < 500 {
		return resp, nil
	}
	if resp != nil {
		resp.Body.Close()
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Second):
		return cacheClient.Do(req.Clone(ctx))
	}
}

func verified(body io.Reader, id string) (*File, error) {
	data, err := io.ReadAll(io.LimitReader(body, MaxSize+1))
	if err != nil {
		return nil, err
	}
	file, err := Parse(data)
	if err != nil {
		return nil, err
	}
	if file.Magnet.InfoHash != id {
		return nil, errors.New("torrent cache hash mismatch")
	}
	return file, nil
}
