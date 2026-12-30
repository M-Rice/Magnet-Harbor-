package task_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"magnet-player/server/internal/task"
)

func TestRepasteFailedDiscovery(t *testing.T) {
	svc, bt, _, _ := setup(t, false, 100*time.Millisecond)
	first := addMode(t, svc, "c", task.PlayOnlyMode)
	wait(t, svc, first.ID, task.Failed)
	retried, exists, err := svc.Create(context.Background(), first.Magnet, task.PlayOnlyMode)
	if err != nil || !exists || retried.Status != task.Metadata || retried.Error != "" {
		t.Fatal(retried, err)
	}
	close(bt.Handle(first.ID).Ready)
	wait(t, svc, first.ID, task.Waiting)
	if len(svc.List()) != 1 || !bt.Handle(first.ID).IsPaused() {
		t.Fatal("automatic download or duplicate")
	}
}

func TestRepasteKeepsReaderAndPauseCancelsFallback(t *testing.T) {
	s, bt, _, _ := setup(t, true, time.Second)
	first := addMode(t, s, "b", task.PlayOnlyMode)
	wait(t, s, first.ID, task.Waiting)
	original := bt.Handle(first.ID)
	reader, _, err := s.OpenFile(t.Context(), first.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	ctx, cancel := s.StreamContext(t.Context(), first.ID)
	defer cancel()
	item, exists, err := s.Create(t.Context(), first.Magnet+"&tr=udp://tracker.example:123/announce", task.PlayOnlyMode)
	if err != nil || !exists || !strings.Contains(item.Magnet, "tracker.example") || bt.Handle(first.ID) != original {
		t.Fatal(item, err)
	}
	if _, err = s.Pause(first.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("play continued after pause")
	}
}
