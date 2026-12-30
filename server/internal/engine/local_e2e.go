//go:build e2e

package engine

import (
	"github.com/anacrolix/torrent"
	"magnet-player/server/internal/config"
)

// NewLocalTest permits only local connections and disables public discovery for browser tests.
func NewLocalTest(c config.BTConfig, dir, streamDir string) (*Anacrolix, error) {
	return newClient(c, dir, streamDir, false)
}

// AttachLocalPeer connects a test task directly to its local seeder.
func (e *Anacrolix) AttachLocalPeer(id string, client *torrent.Client) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if h := e.handles[id]; h != nil {
		h.t.AddClientPeer(client)
	}
}
