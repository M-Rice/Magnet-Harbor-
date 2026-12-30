package task_test

import (
	"context"
	"magnet-player/server/internal/events"
	"magnet-player/server/internal/task"
	"magnet-player/server/internal/testutil"
	"testing"
	"time"
)

func TestRestoreCompletedTaskWithMissingContent(t *testing.T) {
	s, _, st, c := setup(t, true, time.Second)
	a := add(t, s, "a")
	wait(t, s, a.ID, task.Waiting)
	s.Close()
	completed, err := s.Get(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	completed.Status = task.Completed
	completed.CompletedAt = &now
	completed.Files[0].Selected = true
	completed.Files[0].Completed = completed.Files[0].Size
	completed.TotalSize = completed.Files[0].Size
	completed.Completed = completed.TotalSize
	completed.Progress = 1
	if err = st.Save(completed); err != nil {
		t.Fatal(err)
	}
	// The new engine reports zero verified bytes, simulating removed data.
	restored := task.New(context.Background(), testutil.NewEngine(true), st, events.New(), c)
	defer restored.Close()
	if err = restored.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	wait(t, restored, a.ID, task.Downloading)
	current, err := restored.Get(a.ID)
	if err != nil || current.Completed != 0 || current.CompletedAt != nil || !current.Files[0].Selected {
		t.Fatalf("missing content was not scheduled again: %#v %v", current, err)
	}
}
