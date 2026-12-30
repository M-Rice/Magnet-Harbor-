//go:build e2e

// This harness is compiled only with -tags=e2e and never ships in the app binary.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/crypto/bcrypt"
	"log"
	"magnet-player/server/internal/api"
	"magnet-player/server/internal/auth"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/magnet"
	"magnet-player/server/internal/store"
	"magnet-player/server/internal/task"
	"magnet-player/server/web"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type localEngine struct {
	*engine.Anacrolix
	seed *torrent.Client
}

func (e localEngine) Add(ctx context.Context, m *magnet.Magnet, playOnly bool) (engine.Handle, error) {
	h, err := e.Anacrolix.Add(ctx, m, playOnly)
	if err == nil && e.seed != nil {
		e.AttachLocalPeer(m.InfoHash, e.seed)
	}
	return h, err
}
func main() {
	fixture := flag.String("fixture", "", "path to generated WebM")
	dir := flag.String("dir", "", "isolated test data")
	listen := flag.String("listen", "127.0.0.1:18080", "local test HTTP address")
	noPeer := flag.Bool("no-peer", false, "do not connect fixture peers")
	flag.Parse()
	if *fixture == "" || *dir == "" {
		log.Fatal("fixture and dir required")
	}
	seed, raw := seedFixture(*fixture, *dir)
	defer seed.Close()
	c := config.Default()
	c.Server.Listen = *listen
	c.Storage.DownloadDir = filepath.Join(*dir, "downloads")
	c.Storage.DataDir = filepath.Join(*dir, "data")
	c.BT.ListenPort = 0
	c.BT.DownloadRateLimitKBPS = 32
	c.Stream.ReadaheadMB = 1
	c.BT.MetadataTimeout = 2 * time.Second
	c.BT.PublicMetadataCache = false
	hashed, _ := bcrypt.GenerateFromPassword([]byte("browser-fixture-only"), bcrypt.MinCost)
	c.Auth.AdminPasswordHash = string(hashed)
	if err := os.MkdirAll(c.Storage.DownloadDir, 0700); err != nil {
		log.Fatal(err)
	}
	db, err := store.Open(filepath.Join(*dir, "app.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	bt, err := engine.NewLocalTest(c.BT, c.Storage.DownloadDir, filepath.Join(c.Storage.DataDir, "stream-cache"))
	if err != nil {
		log.Fatal(err)
	}
	defer bt.Close()
	bus := events.New()
	var peer *torrent.Client
	if !*noPeer {
		peer = seed
	}
	tasks := task.New(context.Background(), localEngine{bt, peer}, db, bus, c)
	defer tasks.Close()
	if err = tasks.Restore(context.Background()); err != nil {
		log.Fatal(err)
	}
	info, _ := json.Marshal(map[string]string{"magnet": raw})
	if err = os.WriteFile(filepath.Join(*dir, "fixture.json"), info, 0600); err != nil {
		log.Fatal(err)
	}
	fmt.Println("E2E local server ready", c.Server.Listen)
	handler := (&api.Server{Tasks: tasks, Auth: auth.New(c.Auth, db), Bus: bus, Config: c}).Router(web.Handler())
	log.Fatal(http.ListenAndServe(c.Server.Listen, handler))
}
func seedFixture(file, output string) (*torrent.Client, string) {
	info := metainfo.Info{PieceLength: 16 << 10}
	if err := info.BuildFromFilePath(file); err != nil {
		log.Fatal(err)
	}
	b, err := bencode.Marshal(info)
	if err != nil {
		log.Fatal(err)
	}
	mi := &metainfo.MetaInfo{InfoBytes: b}
	out, err := os.Create(filepath.Join(output, "fixture.torrent"))
	if err != nil {
		log.Fatal(err)
	}
	writeErr := mi.Write(out)
	closeErr := out.Close()
	if writeErr != nil {
		log.Fatal(writeErr)
	}
	if closeErr != nil {
		log.Fatal(closeErr)
	}
	c := torrent.NewDefaultClientConfig()
	c.DataDir = filepath.Dir(file)
	c.Seed = true
	c.ListenPort = 0
	c.NoDHT = true
	c.DisableTrackers = true
	c.DisableIPv6 = true
	c.DisableUTP = true
	c.NoDefaultPortForwarding = true
	c.ListenHost = func(string) string { return "127.0.0.1" }
	client, err := torrent.NewClient(c)
	if err != nil {
		log.Fatal(err)
	}
	t, err := client.AddTorrent(mi)
	if err != nil {
		log.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for t.BytesCompleted() != info.TotalLength() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if t.BytesCompleted() != info.TotalLength() {
		log.Fatal("seed not ready")
	}
	return client, "magnet:?xt=urn:btih:" + mi.HashInfoBytes().HexString()
}
