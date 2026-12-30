package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"magnet-player/server/internal/config"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/testutil"
	"magnet-player/server/internal/torrentfile"
	"magnet-player/server/internal/torrserver"
)

type sideFixture struct {
	id                     string
	file                   task.File
	payload                []byte
	calls                  atomic.Int32
	wrongRange, responsive bool
	delay                  time.Duration
	seeders                int
}

type stuckReader struct{ blockedReader }

func (b *stuckReader) Seek(pos int64, _ int) (int64, error) { return pos, nil }

func newSideFixture(t *testing.T) (*sideFixture, *timedReader) {
	t.Helper()
	data := testutil.TorrentBytes(t, true)
	meta, err := torrentfile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	f := &sideFixture{id: meta.Magnet.InfoHash, payload: bytes.Repeat([]byte("01234567"), 64),
		file: task.File{Path: "series/season-01/episode.webm", Size: 512, MediaType: "video"}}
	root := t.TempDir()
	dir := filepath.Join(root, "metainfo")
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, f.id+".torrent"), data, 0600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	c := config.Default().Stream
	c.FallbackAfter = 5 * time.Millisecond
	c.FallbackTimeout = 2 * time.Second
	h := Handler{Config: c, torr: torrserver.New(srv.Listener.Addr().(*net.TCPAddr).Port, root, 1)}
	r := &timedReader{FileReader: &stuckReader{}, ctx: t.Context(), timeout: 100 * time.Millisecond, logger: slog.Default()}
	h.withFallback(httptest.NewRequest("GET", "/stream", nil), r, f.id, &f.file)
	t.Cleanup(r.releaseBackup)
	return f, r
}

func (f *sideFixture) serve(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	if r.Header.Get("Cookie") != "" {
		http.Error(w, "cookie", 400)
		return
	}
	switch r.URL.Path {
	case "/torrents":
		fmt.Fprintf(w, `{"hash":"%s","connected_seeders":%d}`, f.id, f.seeders)
	case "/settings":
		fmt.Fprintf(w, `{"ResponsiveMode":%t,"UseDisk":false}`, f.responsive)
	case "/torrent/upload":
		src, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing file", 400)
			return
		}
		src.Close()
		json.NewEncoder(w).Encode(map[string]any{"hash": f.id, "file_stats": []any{
			map[string]any{"id": 1, "length": 512, "path": "series/readme.txt"},
			map[string]any{"id": 9, "length": 512, "path": f.file.Path},
		}})
	case "/stream/episode.webm":
		select {
		case <-time.After(f.delay):
		case <-r.Context().Done():
			return
		}
		if r.URL.Query().Get("index") != "9" || r.URL.Query().Has("preload") {
			http.Error(w, "index", 400)
			return
		}
		if f.wrongRange {
			w.Header().Set("Content-Range", "bytes 0-511/800")
			w.WriteHeader(206)
			w.Write(f.payload)
			return
		}
		http.ServeContent(w, r, "episode.webm", time.Time{}, bytes.NewReader(f.payload))
	default:
		http.NotFound(w, r)
	}
}

func TestFallbackSuppliesVerifiedRangeAndReleasesOnSeek(t *testing.T) {
	f, r := newSideFixture(t)
	r.timeout = time.Second
	for _, pos := range []int64{0, 31, 500} {
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, f.payload[pos:]) {
			t.Fatalf("seek=%d bytes=%d err=%v", pos, len(got), err)
		}
	}
}

func TestRefuseUnsafeOrIncorrectFallback(t *testing.T) {
	for _, responsive := range []bool{true, false} {
		f, r := newSideFixture(t)
		f.responsive = responsive
		f.wrongRange = !responsive
		if n, err := r.Read(make([]byte, 1)); n != 0 || err != context.DeadlineExceeded {
			t.Fatal(n, err)
		}
	}
}

func TestFastPrimaryDoesNotStartSidecar(t *testing.T) {
	f, r := newSideFixture(t)
	r.FileReader = &testutil.Reader{Reader: bytes.NewReader(f.payload)}
	if n, err := r.Read(make([]byte, 1)); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	time.Sleep(20 * time.Millisecond)
	if f.calls.Load() != 0 {
		t.Fatal("started a second engine for a cache hit")
	}
}

func TestExtraWaitNeedsEvidence(t *testing.T) {
	for _, seeders := range []int{0, 1} {
		f, r := newSideFixture(t)
		f.seeders = seeders
		f.delay = 250 * time.Millisecond
		n, err := r.Read(make([]byte, 1))
		if seeders == 0 && (n != 0 || err != context.DeadlineExceeded) {
			t.Fatalf("unexpected extension %d %v", n, err)
		}
		if seeders == 1 && (n != 1 || err != nil) {
			t.Fatalf("lost a slow seeder %d %v", n, err)
		}
	}
}

func TestCancellationWhileBothEnginesWait(t *testing.T) {
	f, r := newSideFixture(t)
	f.delay = 5 * time.Second
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r.ctx = ctx
	time.AfterFunc(40*time.Millisecond, cancel)
	start := time.Now()
	n, err := r.Read(make([]byte, 8))
	if n != 0 || err != context.Canceled || time.Since(start) > time.Second {
		t.Fatal(n, err)
	}
}
