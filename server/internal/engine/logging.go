package engine

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"golang.org/x/time/rate"
)

type discoveryCounters struct {
	started          time.Time
	handshakes       int
	extended         int
	metadataOffers   int
	metadataData     int
	metadataRequests int
	metadataRejects  int
	malformed        int
	closed           int
	suppressed       int
}

type engineLog struct {
	mu       sync.Mutex
	tasks    map[string]*discoveryCounters
	limiter  *rate.Limiter
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
}

func newEngineLog() *engineLog {
	return &engineLog{tasks: map[string]*discoveryCounters{},
		limiter: rate.NewLimiter(5, 30), stop: make(chan struct{}), done: make(chan struct{})}
}

func (l *engineLog) register(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.tasks[id] = &discoveryCounters{started: time.Now()}
}

func (l *engineLog) forget(id string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.tasks, id)
}

func (l *engineLog) snapshot(id string) (discoveryCounters, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.tasks[id]
	if !ok {
		return discoveryCounters{}, false
	}
	return *c, true
}

// record updates counters even when detailed event output is limited.
func (l *engineLog) record(id string, update func(*discoveryCounters) bool, event string, attrs ...any) {
	l.mu.Lock()
	c := l.tasks[id]
	if c == nil {
		l.mu.Unlock()
		return
	}
	detail := update(c)
	if detail && !l.limiter.Allow() {
		c.suppressed++
		detail = false
	}
	l.mu.Unlock()
	if detail {
		slog.Info(event, append([]any{"component", "bt", "task_id", id}, attrs...)...)
	}
}

func (l *engineLog) start(e *Anacrolix) {
	go func() {
		defer close(l.done)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-l.stop:
				return
			case <-ticker.C:
				e.logSnapshots()
			}
		}
	}()
}

func (l *engineLog) close() {
	l.stopOnce.Do(func() { close(l.stop) })
	<-l.done
}

func (e *Anacrolix) logSnapshots() {
	e.mu.Lock()
	handles := make([]*handle, 0, len(e.handles))
	for _, h := range e.handles {
		handles = append(handles, h)
	}
	e.mu.Unlock()
	for _, h := range handles {
		h.LogDiagnostics("periodic")
	}
	if len(handles) > 0 {
		e.logDHT()
		e.logTrackerStatus("")
	}
}

func (e *Anacrolix) logDHT() {
	for i, dht := range e.client.DhtServers() {
		slog.Info("bt_dht_snapshot", "component", "bt", "server_index", i,
			"listen_addr", dht.Addr().String(), "stats", dht.Stats())
	}
}

// LogDiagnostics records a task's transport and metadata state without changing priorities.
func (h *handle) LogDiagnostics(reason string) {
	c, ok := h.owner.logs.snapshot(h.id)
	if !ok {
		return
	}
	s := h.t.Stats()
	ready := h.t.Info() != nil
	level := slog.LevelInfo
	if ready && reason == "periodic" {
		level = slog.LevelDebug
	}
	slog.Log(context.Background(), level, "bt_task_snapshot", "component", "bt", "task_id", h.id,
		"reason", reason, "elapsed_seconds", int(time.Since(c.started).Seconds()),
		"metadata_ready", ready, "known_peers", s.TotalPeers, "active_connections", s.ActivePeers,
		"half_open", s.HalfOpenPeers, "seeders", s.ConnectedSeeders,
		"wire_bytes", s.BytesRead.Int64(), "payload_bytes", s.BytesReadData.Int64(),
		"metadata_chunks", s.MetadataChunksRead.Int64(), "verified_pieces", s.PiecesComplete,
		"handshakes", c.handshakes, "extended_handshakes", c.extended,
		"metadata_offers", c.metadataOffers, "metadata_data_messages", c.metadataData,
		"metadata_request_messages", c.metadataRequests, "metadata_reject_messages", c.metadataRejects,
		"malformed_metadata_messages", c.malformed, "closed_connections", c.closed,
		"suppressed_detail_events", c.suppressed)
	if reason != "periodic" {
		h.owner.logTrackerStatus(h.id)
		h.owner.logDHT()
	}
}

func peerLogAttrs(pc *torrent.PeerConn) []any {
	return []any{"remote", pc.RemoteAddr.String(), "source", peerSource(pc.Discovery), "network", pc.Network}
}

func peerSource(source torrent.PeerSource) string {
	switch source {
	case torrent.PeerSourceTracker:
		return "tracker"
	case torrent.PeerSourceDhtGetPeers:
		return "dht_get_peers"
	case torrent.PeerSourceDhtAnnouncePeer:
		return "dht_announce"
	case torrent.PeerSourcePex:
		return "pex"
	case torrent.PeerSourceIncoming:
		return "incoming"
	case torrent.PeerSourceDirect:
		return "direct"
	default:
		return string(source)
	}
}
