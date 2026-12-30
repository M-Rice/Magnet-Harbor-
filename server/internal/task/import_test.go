package task_test

import (
	"context"
	"errors"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/testutil"
	"magnet-player/server/internal/torrentfile"
	"strings"
	"testing"
	"time"
)

func TestImportCreatesDeduplicatesAndKeepsMode(t *testing.T) {
	s, bt, _, _ := setup(t, false, time.Second)
	data := testutil.TorrentBytes(t, true)
	item, existed, err := s.ImportTorrent(context.Background(), data, task.PlayOnlyMode, "")
	if err != nil || existed {
		t.Fatalf("import: %v %v", existed, err)
	}
	wait(t, s, item.ID, task.Waiting)
	got, _ := s.Get(item.ID)
	if len(got.Files) != 2 || got.Files[0].Selected || got.Mode != task.PlayOnlyMode {
		t.Fatalf("unexpected files: %#v", got)
	}
	got, existed, err = s.ImportTorrent(context.Background(), data, task.DownloadMode, "")
	if err != nil || !existed || got.Mode != task.PlayOnlyMode || len(s.List()) != 1 {
		t.Fatal("dedup changed original mode")
	}
	reader, _, err := s.OpenFile(context.Background(), item.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pause(item.ID); err != nil {
		t.Fatal(err)
	}
	reader.Close()
	if _, _, err = s.ImportTorrent(context.Background(), data, task.DownloadMode, item.ID); err != nil {
		t.Fatal(err)
	}
	wait(t, s, item.ID, task.Paused)
	if err = s.Delete(item.ID, false); err != nil {
		t.Fatal(err)
	}
	if len(bt.Metadata) != 0 {
		t.Fatal("deleted metadata remained")
	}
}

func TestImportKeepsRestoredPausedTaskPaused(t *testing.T) {
	s, _, st, c := setup(t, false, time.Second)
	s.Close()
	data := testutil.TorrentBytes(t, false)
	file, err := torrentfile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	stored := &task.Task{ID: file.Magnet.InfoHash, Magnet: file.Magnet.Raw, Status: task.Paused, Mode: task.DownloadMode}
	if err = st.Save(stored); err != nil {
		t.Fatal(err)
	}
	restored := task.New(context.Background(), testutil.NewEngine(false), st, events.New(), c)
	defer restored.Close()
	if err = restored.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, _, err = restored.ImportTorrent(context.Background(), data, task.PlayOnlyMode, stored.ID); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Second)
	for time.Now().Before(until) {
		current, getErr := restored.Get(stored.ID)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if len(current.Files) == 1 {
			if current.Status != task.Paused || current.Mode != task.DownloadMode || current.Files[0].Selected {
				t.Fatal("paused task resumed during import")
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("restored metadata not applied")
}

func TestImportRecoversFailedMagnetAndRejectsMismatch(t *testing.T) {
	s, _, _, _ := setup(t, false, 35*time.Millisecond)
	data := testutil.TorrentBytes(t, false)
	file, err := torrentfile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	item, _, err := s.Create(context.Background(), file.Magnet.Raw, task.PlayOnlyMode)
	if err != nil {
		t.Fatal(err)
	}
	wait(t, s, item.ID, task.Failed)
	_, _, err = s.ImportTorrent(context.Background(), data, task.DownloadMode, strings.Repeat("a", 40))
	if !errors.Is(err, task.ErrTorrentMismatch) {
		t.Fatal(err)
	}
	got, existed, err := s.ImportTorrent(context.Background(), data, task.DownloadMode, item.ID)
	if err != nil || !existed || got.Mode != task.PlayOnlyMode {
		t.Fatalf("recovery: %v", err)
	}
	wait(t, s, item.ID, task.Waiting)
	got, _ = s.Get(item.ID)
	if len(got.Files) != 1 || got.Error != "" || got.Files[0].Selected {
		t.Fatalf("failed recovery: %#v", got)
	}
}
