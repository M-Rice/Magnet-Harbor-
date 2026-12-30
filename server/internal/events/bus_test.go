package events

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSSEFramesAndBoundedSubscribers(t *testing.T) {
	b := New()
	ch, cancel := b.Subscribe()
	for i := 0; i < 200; i++ {
		b.Publish(Event{Type: "task.updated", Data: i})
	}
	if len(ch) > 128 {
		t.Fatal("unbounded subscriber")
	}
	cancel()
	cancel()
	server := httptest.NewServer(b)
	defer server.Close()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	request, _ := http.NewRequestWithContext(ctx, "GET", server.URL, nil)
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.Header.Get("Content-Type") != "text/event-stream" || response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("invalid SSE headers")
	}
	reader := bufio.NewReader(response.Body)
	reader.ReadString('\n')
	reader.ReadString('\n')
	b.Publish(Event{Type: "task.deleted", Data: map[string]string{"id": "fixture"}})
	line, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(line, "event: task.deleted") {
		t.Fatalf("event frame: %s %v", line, err)
	}
	line, err = reader.ReadString('\n')
	if err != nil || !strings.Contains(line, `"id":"fixture"`) {
		t.Fatalf("payload: %s %v", line, err)
	}
}
