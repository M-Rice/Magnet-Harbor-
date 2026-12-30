package task

import (
	"magnet-player/server/internal/engine"
	"magnet-player/server/internal/events"
	"testing"
	"time"
)

type discoveryHandle struct{ engine.Handle }

// Stats exposes connected peers before torrent metadata becomes available.
func (discoveryHandle) Stats() engine.Stats { return engine.Stats{Peers: 5, Seeders: 2} }

func TestDiscoveryPeerStatsUpdateBeforeMetadata(t *testing.T) {
	s := &Service{bus: events.New()}
	e := &entry{task: &Task{Status: Metadata}, handle: discoveryHandle{}}
	s.sampleLocked(e, time.Now(), false)
	if e.task.Peers != 5 || e.task.Seeders != 2 || e.task.Status != Metadata || len(e.task.Files) != 0 {
		t.Fatalf("discovery stats were not updated independently of files: %#v", e.task)
	}
}
