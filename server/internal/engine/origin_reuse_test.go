package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"github.com/anacrolix/torrent/storage"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/torrentfile"
)

// TestOriginCacheSurvivesRestart exercises a BEP 19 source in an isolated client.
// The second client uses the normal playback storage with no seed, tracker or DHT.
func TestOriginCacheSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	file, data := originFixture(t)
	fillFromOneOrigin(t, root, file, data)
	client := metadataClient(t, root)
	defer client.Close()
	if err := client.ImportMetadata(file); err != nil {
		t.Fatal(err)
	}
	h, err := client.Add(t.Context(), file.Magnet, true)
	if err != nil {
		t.Fatal(err)
	}
	awaitInfo(t, h)
	if err = h.Resume(); err != nil {
		t.Fatal(err)
	}
	assertOriginBytes(t, h, data)
	if stats := h.Stats(); stats.ReadBytes != 0 || stats.Peers != 0 {
		t.Fatalf("unexpected network traffic: %+v", stats)
	}
	clip := h.Files()[1]
	if clip.BytesCompleted <= 0 || clip.BytesCompleted >= clip.Length {
		t.Fatalf("expected a partially cached file, found %d bytes", clip.BytesCompleted)
	}
	t.Logf("restart: verified=%d of %d, peer bytes=0", clip.BytesCompleted, clip.Length)
	if err = client.Detach(file.Magnet.InfoHash); err != nil {
		t.Fatal(err)
	}
	h, err = client.Add(t.Context(), file.Magnet, true)
	if err != nil {
		t.Fatal(err)
	}
	awaitInfo(t, h)
	if err = h.Resume(); err != nil {
		t.Fatal(err)
	}
	assertOriginBytes(t, h, data)
	reader, err := h.NewFileReader(1)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	reader.SetContext(ctx)
	if _, err = reader.Seek(clip.Length-1, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if n, err := reader.Read(make([]byte, 1)); n != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("uncached byte was not a miss: n=%d err=%v", n, err)
	}
	t.Log("offline seek to missing tail returned zero bytes")
}

func originFixture(t *testing.T) (*torrentfile.File, []byte) {
	t.Helper()
	const piece = 128 << 10
	data := make([]byte, (8<<20)+7)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	info := metainfo.Info{Name: "demo", PieceLength: piece, Files: []metainfo.FileInfo{
		{Path: []string{"header.txt"}, Length: 7},
		{Path: []string{"clip.mp4"}, Length: int64(len(data) - 7)},
	}}
	for pos := 0; pos < len(data); pos += piece {
		digest := sha1.Sum(data[pos:min(pos+piece, len(data))])
		info.Pieces = append(info.Pieces, digest[:]...)
	}
	b, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	mi := metainfo.MetaInfo{InfoBytes: b}
	var raw bytes.Buffer
	if err = mi.Write(&raw); err != nil {
		t.Fatal(err)
	}
	file, err := torrentfile.Parse(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return file, data
}

func fillFromOneOrigin(t *testing.T, root string, file *torrentfile.File, data []byte) {
	t.Helper()
	var requests, headers atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var content []byte
		switch r.URL.Path {
		case "/demo/header.txt":
			content = data[:7]
			headers.Add(1)
		case "/demo/clip.mp4":
			content = data[7:]
		default:
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, r.URL.Path, time.Time{}, bytes.NewReader(content))
	}))
	defer srv.Close()
	dir := filepath.Join(root, "data", "stream-cache")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	store := storage.NewFileByInfoHash(dir)
	defer store.Close()
	cfg := clientConfig(config.Default().BT, dir, false)
	cfg.DisableWebseeds = false
	cfg.ListenPort = 0
	cfg.DefaultStorage = store
	cl, err := torrent.NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	tor, err := cl.AddTorrent(&file.Meta)
	if err != nil {
		t.Fatal(err)
	}
	tor.DisallowDataDownload()
	h := &handle{t: tor, playOnly: true}
	awaitInfo(t, h)
	if requests.Load() != 0 || tor.BytesCompleted() != 0 {
		t.Fatal("directory discovery fetched payload")
	}
	tor.AddWebSeeds([]string{srv.URL + "/"})
	if err = h.Resume(); err != nil {
		t.Fatal(err)
	}
	assertOriginBytes(t, h, data)
	if err = h.Pause(); err != nil {
		t.Fatal(err)
	}
	if headers.Load() == 0 || requests.Load() < 2 {
		t.Fatal("cross-file piece was not fetched")
	}
	t.Logf("single HTTP origin: requests=%d, header requests=%d, verified sample=65536", requests.Load(), headers.Load())
}

func assertOriginBytes(t *testing.T, h Handle, data []byte) {
	t.Helper()
	r, err := h.NewFileReader(1)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	r.SetContext(ctx)
	// Keep the sample and its lookahead inside the one piece under test.
	r.SetReadahead(32 << 10)
	got := make([]byte, 64<<10)
	if _, err = io.ReadFull(r, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data[7:7+len(got)]) {
		t.Fatal("wrong verified file range")
	}
}
