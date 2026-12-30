package engine

import (
	"strings"
	"testing"
)

func TestTrackerRefreshFilteringAndLimit(t *testing.T) {
	good := "udp://tracker.example:80/announce"
	data := []string{good, good, "http://127.0.0.1/announce", "udp://10.0.0.1:123/announce",
		"udp://tracker.local:80/announce", "wss://tracker.example/announce", "https://test.example/announce?pass=secret",
		"udp://tracker.example/announce", "<html>", "https://test.example/announce"}
	parsed := parseTrackers(strings.Join(data, "\n"))
	if len(parsed) != 2 || parsed[0] != good || len(trackerTiers([]string{good}, parsed)) != 2 {
		t.Fatal(parsed)
	}
	for i := range 25 {
		data = append(data, "https://"+string(rune('a'+i))+".example/announce")
	}
	if len(parseTrackers(strings.Join(data, "\n"))) != 16 {
		t.Fatal("unbounded refresh")
	}
}
