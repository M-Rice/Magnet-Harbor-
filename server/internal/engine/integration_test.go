package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"io"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/magnet"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func seeder(t *testing.T, data []byte) (*torrent.Client, *metainfo.MetaInfo) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "fixture.bin")
	if e := os.WriteFile(file, data, 0600); e != nil {
		t.Fatal(e)
	}
	info := metainfo.Info{PieceLength: 128 << 10}
	if e := info.BuildFromFilePath(file); e != nil {
		t.Fatal(e)
	}
	b, e := bencode.Marshal(info)
	if e != nil {
		t.Fatal(e)
	}
	mi := &metainfo.MetaInfo{InfoBytes: b}
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = dir
	cfg.Seed = true
	cfg.ListenPort = 0
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisableIPv6 = true
	cfg.DisableUTP = true
	cfg.NoDefaultPortForwarding = true
	cfg.ListenHost = func(string) string { return "127.0.0.1" }
	client, e := torrent.NewClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { client.Close() })
	tr, e := client.AddTorrent(mi)
	if e != nil {
		t.Fatal(e)
	}
	until := time.Now().Add(10 * time.Second)
	for tr.BytesCompleted() != int64(len(data)) && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	if tr.BytesCompleted() != int64(len(data)) {
		t.Fatal("seed not verified")
	}
	return client, mi
}
func awaitInfo(t *testing.T, h Handle) {
	t.Helper()
	select {
	case <-h.MetadataReady():
	case <-time.After(10 * time.Second):
		t.Fatal("local metadata timed out")
	}
}
func TestLocalTorrentRangeDownloadAndRestore(t *testing.T) {
	data := make([]byte, 20<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	seed, mi := seeder(t, data)
	c := config.Default().BT
	c.ListenPort = 0
	c.DownloadRateLimitKBPS = 8192
	dir := t.TempDir()
	client, err := newClient(c, dir, filepath.Join(t.TempDir(), "stream-cache"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if client != nil {
			client.Close()
		}
	}()
	m, _ := magnet.Parse(fmt.Sprintf("magnet:?xt=urn:btih:%s", mi.HashInfoBytes().HexString()))
	h := connectFixture(t, client, seed, m)
	h.Resume()
	assertPartialRange(t, h, data)
	finishAndHash(t, h, dir, m.InfoHash, data)
	if err = client.Close(); err != nil {
		t.Fatal(err)
	}
	client = nil
	client, err = newClient(c, dir, filepath.Join(t.TempDir(), "stream-cache"), false)
	if err != nil {
		t.Fatal(err)
	}
	h = connectFixture(t, client, seed, m)
	until := time.Now().Add(5 * time.Second)
	for h.Files()[0].BytesCompleted != int64(len(data)) && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	if h.Files()[0].BytesCompleted != int64(len(data)) {
		t.Fatal("verified state not restored")
	}
	t.Log("all hashes match; process-level engine restart restored verified content")
}
func connectFixture(t *testing.T, e *Anacrolix, seed *torrent.Client, m *magnet.Magnet) Handle {
	t.Helper()
	h, err := e.Add(context.Background(), m, false)
	if err != nil {
		t.Fatal(err)
	}
	h.(*handle).t.AddClientPeer(seed)
	awaitInfo(t, h)
	if len(h.Files()) != 1 {
		t.Fatal("missing files")
	}
	return h
}

func TestPlayOnlyUsesTemporaryStorageAndReaderPriorities(t *testing.T) {
	data := make([]byte, 12<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	seed, mi := seeder(t, data)
	c := config.Default().BT
	c.ListenPort = 0
	downloadDir := filepath.Join(t.TempDir(), "downloads")
	streamDir := filepath.Join(t.TempDir(), "stream-cache")
	client, err := newClient(c, downloadDir, streamDir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	m, _ := magnet.Parse(fmt.Sprintf("magnet:?xt=urn:btih:%s", mi.HashInfoBytes().HexString()))
	h, err := client.Add(context.Background(), m, true)
	if err != nil {
		t.Fatal(err)
	}
	h.(*handle).t.AddClientPeer(seed)
	awaitInfo(t, h)
	if err = h.SetFileSelection(nil); err != nil {
		t.Fatal(err)
	}
	if err = h.Resume(); err != nil {
		t.Fatal(err)
	}
	assertPartialRange(t, h, data)
	if err = h.Pause(); err != nil {
		t.Fatal(err)
	}
	if h.Files()[0].BytesCompleted >= int64(len(data)) {
		t.Fatal("play-only mode downloaded the complete video")
	}
	if _, err = os.Stat(filepath.Join(downloadDir, m.InfoHash, "fixture.bin")); !os.IsNotExist(err) {
		t.Fatalf("play-only file appeared in download directory: %v", err)
	}
	cacheFiles := 0
	if err = filepath.WalkDir(streamDir, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr == nil && !entry.IsDir() {
			cacheFiles++
		}
		return walkErr
	}); err != nil || cacheFiles == 0 {
		t.Fatalf("temporary playback cache missing: files=%d err=%v", cacheFiles, err)
	}
	if err = client.Remove(m.InfoHash, false); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(streamDir, m.InfoHash)); !os.IsNotExist(err) {
		t.Fatalf("playback cache remained after task removal: %v", err)
	}
}
func assertPartialRange(t *testing.T, h Handle, data []byte) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reader, err := h.NewFileReader(0)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer reader.Close()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		reader.SetContext(ctx)
		reader.SetReadahead(64 << 10)
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "fixture.bin", time.Time{}, reader)
	}))
	defer server.Close()
	req, _ := http.NewRequest("GET", server.URL, nil)
	start := 10 << 20
	end := start + (64 << 10)
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
	response, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || response.StatusCode != 206 || !bytes.Equal(got, data[start:end]) {
		t.Fatalf("range failed: %d %v", response.StatusCode, err)
	}
	partial := h.Files()[0].BytesCompleted
	if partial >= int64(len(data)) {
		t.Fatal("range only worked after full download")
	}
	t.Logf("mid-file Range verified while %d/%d bytes complete", partial, len(data))
}
func finishAndHash(t *testing.T, h Handle, dir, id string, data []byte) {
	t.Helper()
	if err := h.SetFileSelection([]int{0}); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(20 * time.Second)
	for h.Files()[0].BytesCompleted != int64(len(data)) && time.Now().Before(until) {
		time.Sleep(20 * time.Millisecond)
	}
	if h.Files()[0].BytesCompleted != int64(len(data)) {
		t.Fatal("download did not complete")
	}
	expected := filepath.Join(dir, id, "fixture.bin")
	until = time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		if _, err := os.Stat(expected); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	actual, err := os.ReadFile(expected)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(actual) != sha256.Sum256(data) {
		t.Fatal("download hash mismatch")
	}
}
