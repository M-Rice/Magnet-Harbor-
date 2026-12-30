package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"golang.org/x/time/rate"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/magnet"
)

type logBuffer struct {
	mu sync.Mutex
	bytes.Buffer
}

func (b *logBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Buffer.Write(data)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Buffer.String()
}

func captureEngineLogs(t *testing.T) *logBuffer {
	t.Helper()
	var out logBuffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &out
}

func TestTrackerLogsRemoveCredentialsAndErrorURLs(t *testing.T) {
	out := captureEngineLogs(t)
	secretURL := "https://alice:password@tracker.example/private/passkey/announce?token=secret"
	line := fmt.Sprintf("%q next ann: anytime, last ann: Get %q: context deadline exceeded", secretURL, secretURL)
	logTrackerLine(strings.Repeat("a", 40), line, slog.LevelInfo)
	var record map[string]any
	if err := json.Unmarshal([]byte(out.String()), &record); err != nil {
		t.Fatal(err)
	}
	if record["tracker"] != "https://tracker.example" || record["result"] != "timeout" {
		t.Fatalf("unexpected sanitized record: %s", out.String())
	}
	for _, secret := range []string{"alice", "password", "passkey", "token", "secret"} {
		if strings.Contains(out.String(), secret) {
			t.Fatalf("tracker log leaked %q", secret)
		}
	}
}

func TestProtocolCountersRemainAccurateWhenLogsAreLimited(t *testing.T) {
	out := captureEngineLogs(t)
	logs := newEngineLog()
	logs.limiter = rate.NewLimiter(0, 1)
	logs.register("task")
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			logs.record("task", func(c *discoveryCounters) bool {
				c.handshakes++
				return true
			}, "bt_peer_handshake")
		})
	}
	wg.Wait()
	counters, ok := logs.snapshot("task")
	if !ok || counters.handshakes != 20 || counters.suppressed != 19 {
		t.Fatalf("lost protocol counts: %+v", counters)
	}
	if strings.Count(out.String(), "bt_peer_handshake") != 1 {
		t.Fatalf("event burst was not bounded: %s", out.String())
	}
	logs.forget("task")
	if _, ok := logs.snapshot("task"); ok {
		t.Fatal("removed task counters retained")
	}
}

func TestProtocolLogsObserveActualLocalMetadataExchange(t *testing.T) {
	out := captureEngineLogs(t)
	seed, meta := seeder(t, bytes.Repeat([]byte("test"), 4096))
	c := config.Default().BT
	c.ListenPort = 0
	dir := t.TempDir()
	client, err := newClient(c, dir, t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := magnet.Parse("magnet:?xt=urn:btih:" + meta.HashInfoBytes().HexString())
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	h, err := client.Add(context.Background(), m, true)
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	h.(*handle).t.AddClientPeer(seed)
	awaitInfo(t, h)
	h.(*handle).LogDiagnostics("test_complete")
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	for _, event := range []string{"bt_peer_handshake", "bt_peer_capabilities", "bt_metadata_message", "bt_task_snapshot"} {
		if !strings.Contains(out.String(), `"msg":"`+event+`"`) {
			t.Fatalf("missing real protocol event %s: %s", event, out.String())
		}
	}
	if !strings.Contains(out.String(), `"metadata_ready":true`) || !strings.Contains(out.String(), `"payload_bytes":0`) {
		t.Fatalf("metadata-only exchange was not represented correctly: %s", out.String())
	}
}
