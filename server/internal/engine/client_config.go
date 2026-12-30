package engine

import (
	"github.com/anacrolix/torrent"
	"magnet-player/server/internal/config"
)

func clientConfig(c config.BTConfig, dir string, filter bool) *torrent.ClientConfig {
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir, cfg.ListenPort, cfg.Seed = dir, c.ListenPort, c.Seed
	cfg.EstablishedConnsPerTorrent = c.MaxConnectionsPerTorrent
	cfg.NoDefaultPortForwarding = true
	cfg.DisableWebseeds, cfg.DisableWebtorrent = true, true
	if filter {
		cfg.IPBlocklist = publicOnly{}
		cfg.HTTPDialContext = publicDial
		cfg.TrackerDialContext = publicDial
		cfg.TrackerListenPacket = trackerListen
	} else {
		cfg.NoDHT, cfg.DisableTrackers = true, true
		cfg.DisableIPv6, cfg.DisableUTP = true, true
		cfg.ListenHost = func(string) string { return "127.0.0.1" }
	}
	return cfg
}
