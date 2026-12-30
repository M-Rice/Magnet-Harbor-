package library

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"magnet-player/server/internal/config"
)

func newTestLibrary(t *testing.T, dir string) *Library {
	t.Helper()
	cfg := config.Default().Storage
	cfg.DataDir = dir
	cfg.HTTPHosts = []string{"example.org", "127.0.0.1"}
	cfg.MediaCacheMB = 1
	l, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func clip(n int64) []byte {
	data := bytes.Repeat([]byte{17}, int(n))
	copy(data[4:], "ftyp")
	return data
}

func routeTo(l *Library, s *httptest.Server) {
	l.client.Transport = &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, s.Listener.Addr().String())
	}}
}

func testRead(l *Library, id string, pos, n int64) ([]byte, error) {
	r, _, err := l.Open(context.Background(), id, 0)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if _, err = r.Seek(pos, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(r, n))
}

func TestHTTPRestartWithOriginOffline(t *testing.T) {
	dir := t.TempDir()
	l := newTestLibrary(t, dir)
	data := clip(2 * httpBlockSize)
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) > 1 && r.Header.Get("If-Range") != "\"v1\"" {
			t.Error("missing version check")
		}
		w.Header().Set("ETag", "\"v1\"")
		http.ServeContent(w, r, "clip.mp4", time.Time{}, bytes.NewReader(data))
	}))
	defer s.Close()
	routeTo(l, s)
	v, err := l.Register(t.Context(), "http://example.org/clip.mp4?token=private", "")
	if err != nil || hits.Load() != 1 || l.List().Videos[0].Cached != 0 {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			got, err := testRead(l, v.ID, 7, 100)
			if err != nil || !bytes.Equal(got, data[7:107]) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if hits.Load() != 2 {
		t.Fatalf("duplicate GETs: %d", hits.Load())
	}
	s.Close()
	l = newTestLibrary(t, dir)
	routeTo(l, s)
	got, err := testRead(l, v.ID, 0, httpBlockSize)
	if err != nil || !bytes.Equal(got, data[:httpBlockSize]) {
		t.Fatal("offline cache miss", err)
	}
	if _, err = testRead(l, v.ID, httpBlockSize, 1); !errors.Is(err, ErrRange) {
		t.Fatal("uncached tail accepted", err)
	}
	if err = os.WriteFile(filepath.Join(dir, "library", "blocks", v.ID+".0.blk"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = testRead(l, v.ID, 0, 1); !errors.Is(err, ErrRange) {
		t.Fatal("corrupt cache accepted", err)
	}
	if l.List().Videos[0].Cached != 0 {
		t.Fatal("stale cache accounting")
	}
}

func TestRejectUntrustedHTTP(t *testing.T) {
	l := newTestLibrary(t, t.TempDir())
	for _, url := range []string{"file:///video.mp4", "http://127.0.0.1/clip.mp4", "https://x.example.org/test.mp4", "https://example.org@evil.test/test.mp4"} {
		if _, err := l.Register(t.Context(), url, ""); !errors.Is(err, ErrHost) {
			t.Fatal(url, err)
		}
	}
	var version atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect.mp4":
			http.Redirect(w, r, "/clip.mp4", 302)
		case "/no-range.mp4":
			w.WriteHeader(200)
		case "/bad.mp4":
			w.Header().Set("Content-Range", "bytes 3-514/512")
			w.WriteHeader(206)
		default:
			if version.Add(1) == 1 {
				w.Header().Set("ETag", "\"v1\"")
			} else {
				w.Header().Set("ETag", "\"v2\"")
			}
			http.ServeContent(w, r, "clip.mp4", time.Time{}, bytes.NewReader(clip(1024)))
		}
	}))
	defer s.Close()
	routeTo(l, s)
	for _, p := range []string{"redirect", "no-range", "bad"} {
		if _, err := l.Register(t.Context(), "http://example.org/"+p+".mp4", ""); !errors.Is(err, ErrRange) {
			t.Fatal(p, err)
		}
	}
	v, err := l.Register(t.Context(), "http://example.org/clip.mp4", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = testRead(l, v.ID, 0, 1); !errors.Is(err, ErrRange) {
		t.Fatal("version change accepted", err)
	}
}

func TestLeastRecentlyUsed(t *testing.T) {
	c, err := newBlockCache(t.TempDir(), 2*httpBlockSize)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b", "a", "c"} {
		if _, err := c.read("media-"+digest([]byte(id)), 0, httpBlockSize, func() ([]byte, error) { return clip(httpBlockSize), nil }); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if len(c.entries) != 2 || c.coverage()["media-"+digest([]byte("b"))] != 0 {
		t.Fatal(c.entries)
	}
}
