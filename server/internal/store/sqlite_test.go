package store

import (
	"database/sql"
	"magnet-player/server/internal/task"
	"path/filepath"
	"testing"
	"time"
)

func TestTaskRoundTripAndCascade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	item := &task.Task{ID: "fixture", Magnet: "magnet:?xt=fixture", Name: "测试资源", Status: task.Completed, Mode: task.PlayOnlyMode, CreatedAt: now, UpdatedAt: now, CompletedAt: &now, Files: []task.File{{Index: 0, Path: "movie.mp4", Size: 42, Selected: true}}}
	if err = db.Save(item); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items, err := db.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Mode != task.PlayOnlyMode || !items[0].Files[0].Selected || items[0].CompletedAt == nil || !items[0].CompletedAt.Equal(now) {
		t.Fatalf("bad round trip %#v", items)
	}
	if err = db.Delete("fixture"); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err = db.DB.QueryRow("SELECT COUNT(*) FROM task_files").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("cascade failed %d %v", rows, err)
	}
}

func TestLegacyDatabaseMigratesTaskMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := migrations.ReadFile("migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec("INSERT INTO tasks(id,magnet,name,status,created_at,updated_at) VALUES('legacy','magnet:?xt=legacy','Legacy','waiting',1,1)")
	if err != nil {
		t.Fatal(err)
	}
	if err = legacy.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items, err := db.Load()
	if err != nil || len(items) != 1 || items[0].Mode != task.DownloadMode {
		t.Fatalf("legacy task did not default to download mode: %#v %v", items, err)
	}
}
