package task

import (
	"log/slog"
	"magnet-player/server/internal/engine"
	"time"
)

type transferLog struct {
	lastLog      time.Time
	lastProgress time.Time
	lastBytes    int64
	active       bool
}

func (s *Service) logTransfer(e *entry, t *Task, stats engine.Stats, now time.Time) {
	d := &e.transferLog
	if t.Status != Downloading && t.Status != Streaming {
		d.active = false
		return
	}
	if !d.active || stats.ReadBytes > d.lastBytes {
		d.lastProgress = now
	}
	d.active, d.lastBytes = true, stats.ReadBytes
	if !d.lastLog.IsZero() && now.Sub(d.lastLog) < 30*time.Second {
		return
	}
	d.lastLog = now
	level := slog.LevelInfo
	if now.Sub(d.lastProgress) >= 90*time.Second {
		level = slog.LevelWarn
	}
	slog.Log(s.ctx, level, "task_transfer_snapshot", "task_id", t.ID, "status", t.Status,
		"active_connections", stats.Peers, "seeders", stats.Seeders,
		"payload_bytes", stats.ReadBytes, "down_bytes_per_second", t.DownSpeed,
		"no_payload_seconds", int(now.Sub(d.lastProgress).Seconds()))
}

func logEngineDiagnostics(e *entry, reason string) {
	if diagnostics, ok := e.handle.(interface{ LogDiagnostics(string) }); ok {
		diagnostics.LogDiagnostics(reason)
	}
}

func logMetadataTimeout(e *entry) {
	stats := e.handle.Stats()
	slog.Warn("task_metadata_timeout", "task_id", e.task.ID,
		"elapsed_ms", time.Since(e.discoveryStarted).Milliseconds(),
		"active_connections", stats.Peers, "seeders", stats.Seeders,
		"payload_bytes", stats.ReadBytes)
	logEngineDiagnostics(e, "metadata_timeout")
}
