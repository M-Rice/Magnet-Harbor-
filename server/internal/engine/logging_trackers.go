package engine

import (
	"bytes"
	"context"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
)

// trackerEndpoint excludes user info, paths, query passkeys and fragments.
func trackerEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "invalid_tracker"
	}
	return u.Scheme + "://" + u.Host
}

func trackerResult(result string) string {
	text := strings.ToLower(result)
	switch {
	case strings.HasSuffix(text, " peers"):
		if _, err := strconv.Atoi(strings.TrimSuffix(text, " peers")); err == nil {
			return "peers_returned"
		}
	case strings.Contains(text, "no such host"):
		return "dns_not_found"
	case strings.Contains(text, "network is unreachable"):
		return "network_unreachable"
	case strings.Contains(text, "403 forbidden"):
		return "http_forbidden"
	case strings.Contains(text, "deadline exceeded"), strings.Contains(text, "timeout"):
		return "timeout"
	case strings.Contains(text, "blocked"):
		return "destination_blocked"
	case strings.Contains(text, "refused"):
		return "connection_refused"
	case strings.Contains(text, "tls"), strings.Contains(text, "certificate"):
		return "tls_error"
	case strings.Contains(text, "never") || text == "":
		return "not_announced"
	}
	return "other_error"
}

func (e *Anacrolix) logTrackerStatus(onlyID string) {
	var status bytes.Buffer
	e.client.WriteStatus(&status)
	id := ""
	for _, line := range strings.Split(status.String(), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Infohash: ") {
			id = strings.TrimPrefix(line, "Infohash: ")
			continue
		}
		if (onlyID != "" && id != onlyID) || !strings.HasPrefix(line, "\"") {
			continue
		}
		if _, ok := e.logs.snapshot(id); !ok {
			continue
		}
		level := slog.LevelDebug
		e.mu.Lock()
		h := e.handles[id]
		e.mu.Unlock()
		if onlyID != "" || h != nil && h.t.Info() == nil {
			level = slog.LevelInfo
		}
		logTrackerLine(id, line, level)
	}
}

func logTrackerLine(id, line string, level slog.Level) {
	end := strings.Index(line[1:], "\"")
	marker := strings.Index(line, "last ann: ")
	if end < 0 || marker < 0 {
		return
	}
	raw, err := strconv.Unquote(line[:end+2])
	if err != nil {
		return
	}
	result := strings.TrimSpace(line[marker+len("last ann: "):])
	kind := trackerResult(result)
	attrs := []any{"component", "bt", "task_id", id, "tracker", trackerEndpoint(raw), "result", kind}
	if kind == "peers_returned" {
		count, _ := strconv.Atoi(strings.TrimSuffix(result, " peers"))
		attrs = append(attrs, "returned_peers", count)
	}
	slog.Log(context.Background(), level, "bt_tracker_snapshot", attrs...)
}
