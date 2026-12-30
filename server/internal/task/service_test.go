package task_test

import (
	"context"
	"errors"
	"magnet-player/server/internal/config"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/store"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/testutil"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T, auto bool, timeout time.Duration) (*task.Service, *testutil.Engine, *store.SQLite, config.Config) {
	t.Helper()
	dir := t.TempDir()
	c := config.Default()
	c.Storage.DownloadDir = filepath.Join(dir, "downloads")
	os.MkdirAll(c.Storage.DownloadDir, 0700)
	c.BT.MaxActiveTasks = 1
	c.BT.MetadataTimeout = timeout
	st, e := store.Open(filepath.Join(dir, "app.db"))
	if e != nil {
		t.Fatal(e)
	}
	bt := testutil.NewEngine(auto)
	s := task.New(context.Background(), bt, st, events.New(), c)
	t.Cleanup(func() { s.Close(); st.Close() })
	return s, bt, st, c
}
func add(t *testing.T, s *task.Service, n string) *task.Task {
	t.Helper()
	item, _, e := s.Create(context.Background(), "magnet:?xt=urn:btih:"+strings.Repeat(n, 40), task.DownloadMode)
	if e != nil {
		t.Fatal(e)
	}
	return item
}
func addMode(t *testing.T, s *task.Service, n string, mode task.Mode) *task.Task {
	t.Helper()
	item, _, err := s.Create(context.Background(), "magnet:?xt=urn:btih:"+strings.Repeat(n, 40), mode)
	if err != nil {
		t.Fatal(err)
	}
	return item
}
func wait(t *testing.T, s *task.Service, id string, status task.Status) {
	t.Helper()
	until := time.Now().Add(4 * time.Second)
	for time.Now().Before(until) {
		v, e := s.Get(id)
		if e == nil && v.Status == status {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	v, _ := s.Get(id)
	t.Fatalf("wanted %s got %#v", status, v)
}
func TestSelectionSchedulingAndDedup(t *testing.T) {
	s, _, _, _ := setup(t, true, time.Second)
	a := add(t, s, "a")
	wait(t, s, a.ID, task.Waiting)
	_, exists, e := s.Create(context.Background(), a.Magnet, task.DownloadMode)
	if e != nil || !exists || len(s.List()) != 1 {
		t.Fatal("dedup failed")
	}
	if _, e = s.SelectFiles(a.ID, []int{99}); !errors.Is(e, task.ErrInvalidSelection) {
		t.Fatal(e)
	}
	if _, e = s.SelectFiles(a.ID, []int{0}); e != nil {
		t.Fatal(e)
	}
	wait(t, s, a.ID, task.Downloading)
	b := add(t, s, "b")
	wait(t, s, b.ID, task.Waiting)
	s.SelectFiles(b.ID, []int{0})
	wait(t, s, b.ID, task.Queued)
	if _, e = s.Pause(a.ID); e != nil {
		t.Fatal(e)
	}
	wait(t, s, b.ID, task.Downloading)
	if _, e = s.Resume(a.ID); e != nil {
		t.Fatal(e)
	}
	wait(t, s, a.ID, task.Queued)
	if e = s.Delete(b.ID, false); e != nil {
		t.Fatal(e)
	}
	wait(t, s, a.ID, task.Downloading)
}
func TestTimeoutRetryAndDeleteRace(t *testing.T) {
	s, bt, _, _ := setup(t, false, 35*time.Millisecond)
	a := add(t, s, "a")
	wait(t, s, a.ID, task.Failed)
	failed, err := s.Get(a.ID)
	if err != nil || !strings.Contains(failed.Error, "当前未连接到节点") || !strings.Contains(failed.Error, "核对磁力链接") {
		t.Fatalf("timeout did not provide zero-node guidance: %#v %v", failed, err)
	}
	retry, e := s.Retry(a.ID)
	if e != nil {
		t.Fatal(e)
	}
	if a.MetadataStartedAt == nil || retry.MetadataStartedAt == nil || !retry.MetadataStartedAt.After(*a.MetadataStartedAt) || !retry.CreatedAt.Equal(a.CreatedAt) {
		t.Fatalf("retry used the original discovery time: before=%v after=%v", a.MetadataStartedAt, retry.MetadataStartedAt)
	}
	h := bt.Handle(a.ID)
	close(h.Ready)
	wait(t, s, a.ID, task.Waiting)
	b := add(t, s, "b")
	h = bt.Handle(b.ID)
	if e := s.Delete(b.ID, false); e != nil {
		t.Fatal(e)
	}
	close(h.Ready)
	time.Sleep(60 * time.Millisecond)
	if _, e := s.Get(b.ID); !errors.Is(e, task.ErrNotFound) {
		t.Fatal("deleted metadata watcher resurrected task")
	}
}
func TestRestorePausedSelection(t *testing.T) {
	s, _, st, c := setup(t, true, time.Second)
	a := add(t, s, "a")
	wait(t, s, a.ID, task.Waiting)
	s.SelectFiles(a.ID, []int{0})
	s.Pause(a.ID)
	restored := task.New(context.Background(), testutil.NewEngine(true), st, events.New(), c)
	defer restored.Close()
	if e := restored.Restore(context.Background()); e != nil {
		t.Fatal(e)
	}
	time.Sleep(30 * time.Millisecond)
	v, e := restored.Get(a.ID)
	if e != nil || v.Status != task.Paused || !v.Files[0].Selected {
		t.Fatalf("bad restore: %#v %v", v, e)
	}
}
func TestEmptySelection(t *testing.T) {
	s, _, _, _ := setup(t, true, time.Second)
	a := add(t, s, "a")
	wait(t, s, a.ID, task.Waiting)
	if _, err := s.SelectFiles(a.ID, []int{}); err != nil {
		t.Fatal(err)
	}
	wait(t, s, a.ID, task.Paused)
	if _, err := s.Resume(a.ID); !errors.Is(err, task.ErrInvalidTransition) {
		t.Fatalf("empty selection resumed: %v", err)
	}
}

func TestPlayOnlyUsesReadersWithoutDownloadSelection(t *testing.T) {
	s, engine, _, _ := setup(t, true, time.Second)
	item := addMode(t, s, "c", task.PlayOnlyMode)
	wait(t, s, item.ID, task.Waiting)
	current, err := s.Get(item.ID)
	if err != nil || current.Mode != task.PlayOnlyMode || current.Files[0].Selected {
		t.Fatalf("play-only task selected a download: %#v %v", current, err)
	}
	if !engine.IsPlayOnly(item.ID) {
		t.Fatal("engine did not use play-only storage")
	}
	first, _, err := s.OpenFile(context.Background(), item.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := s.OpenFile(context.Background(), item.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	wait(t, s, item.ID, task.Streaming)
	first.Close()
	if engine.Handle(item.ID).IsPaused() {
		t.Fatal("first closed reader stopped the concurrent playback")
	}
	second.Close()
	wait(t, s, item.ID, task.Waiting)
	if !engine.Handle(item.ID).IsPaused() {
		t.Fatal("last closed reader left transfer active")
	}
	if _, err = s.SelectFiles(item.ID, []int{0}); !errors.Is(err, task.ErrInvalidTransition) {
		t.Fatalf("play-only task accepted a download selection: %v", err)
	}
}
func TestQuotaRejectsBeforeStarting(t *testing.T) {
	s, bt, _, _ := setup(t, true, time.Second)
	bt.FileSize = 300 << 30
	a := add(t, s, "a")
	wait(t, s, a.ID, task.Waiting)
	if _, err := s.SelectFiles(a.ID, []int{0}); !errors.Is(err, task.ErrQuota) {
		t.Fatalf("over-quota selection accepted: %v", err)
	}
	current, _ := s.Get(a.ID)
	if current.Status != task.Waiting || current.Files[0].Selected {
		t.Fatal("rejected selection changed durable state")
	}
}
