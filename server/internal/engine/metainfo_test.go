package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/torrentfile"
	"os"
	"path/filepath"
	"testing"
)

func TestImportedMetadataOfflineRestoreAndRange(t *testing.T) {
	data := make([]byte, 12<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	seed, mi := seeder(t, data)
	var raw bytes.Buffer
	if err := mi.Write(&raw); err != nil {
		t.Fatal(err)
	}
	file, err := torrentfile.Parse(raw.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	client := metadataClient(t, root)
	defer func() {
		if client != nil {
			client.Close()
		}
	}()
	h, err := client.Add(context.Background(), file.Magnet, true)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = client.ImportMetadata(file); err != nil {
			t.Fatal(err)
		}
	}
	awaitInfo(t, h)
	if len(h.Files()) != 1 || h.Files()[0].BytesCompleted != 0 || h.Stats().ReadBytes != 0 {
		t.Fatal("metadata import transferred data")
	}
	if err = client.SaveMetadata(file.Magnet.InfoHash); err != nil {
		t.Fatal(err)
	}
	if err = client.Close(); err != nil {
		t.Fatal(err)
	}
	client = nil
	client = metadataClient(t, root)
	h, err = client.Add(context.Background(), file.Magnet, true)
	if err != nil {
		t.Fatal(err)
	}
	awaitInfo(t, h)
	if h.Stats().Peers != 0 || len(h.Files()) != 1 {
		t.Fatal("offline restoration failed")
	}
	h.(*handle).t.AddClientPeer(seed)
	if err = h.Resume(); err != nil {
		t.Fatal(err)
	}
	assertPartialRange(t, h, data)
	assertMetadataRemoved(t, client, file, root)
}

func assertMetadataRemoved(t *testing.T, client *Anacrolix, file *torrentfile.File, root string) {
	t.Helper()
	var err error
	if err = client.Remove(file.Magnet.InfoHash, false); err != nil {
		t.Fatal(err)
	}
	if err = client.ForgetMetadata(file.Magnet.InfoHash); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(client.metadataPath(file.Magnet.InfoHash)); !os.IsNotExist(err) {
		t.Fatal("metadata cache not deleted")
	}
	if _, err = os.Stat(filepath.Join(root, "downloads", file.Magnet.InfoHash, "fixture.bin")); !os.IsNotExist(err) {
		t.Fatal("play-only saved a download")
	}
}

func metadataClient(t *testing.T, root string) *Anacrolix {
	t.Helper()
	c := config.Default().BT
	c.ListenPort = 0
	client, err := newClient(c, filepath.Join(root, "downloads"), filepath.Join(root, "data", "stream-cache"), false)
	if err != nil {
		t.Fatal(err)
	}
	return client
}
