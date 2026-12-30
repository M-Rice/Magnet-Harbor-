package store

import (
	"context"
	"database/sql"
	"embed"
	"magnet-player/server/internal/task"
	_ "modernc.org/sqlite"
	"time"
)

//go:embed migrations/*.sql
var migrations embed.FS

type SQLite struct{ DB *sql.DB }

// Open initializes SQLite and its versioned schema.
func Open(path string) (*SQLite, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=5000"} {
		if _, e = db.Exec(q); e != nil {
			db.Close()
			return nil, e
		}
	}
	b, e := migrations.ReadFile("migrations/001_init.sql")
	if e == nil {
		_, e = db.Exec(string(b))
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	var version int
	if e = db.QueryRow("SELECT MAX(version) FROM schema_version").Scan(&version); e != nil {
		db.Close()
		return nil, e
	}
	if version < 2 {
		migration, readErr := migrations.ReadFile("migrations/002_task_mode.sql")
		if readErr != nil {
			db.Close()
			return nil, readErr
		}
		tx, txErr := db.Begin()
		if txErr == nil {
			_, txErr = tx.Exec(string(migration))
		}
		if txErr == nil {
			txErr = tx.Commit()
		} else if tx != nil {
			_ = tx.Rollback()
		}
		if txErr != nil {
			db.Close()
			return nil, txErr
		}
	}
	return &SQLite{DB: db}, nil
}

// Close releases the database connection.
func (s *SQLite) Close() error { return s.DB.Close() }

// Save atomically persists task metadata and file selections.
func (s *SQLite) Save(t *task.Task) error {
	mode := t.Mode
	if mode == "" {
		mode = task.DownloadMode
	}
	tx, e := s.DB.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	_, e = tx.Exec(`INSERT INTO tasks(id,magnet,name,status,mode,error,total_size,completed,created_at,updated_at,completed_at)
	 VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET magnet=excluded.magnet,name=excluded.name,status=excluded.status,mode=excluded.mode,error=excluded.error,total_size=excluded.total_size,completed=excluded.completed,updated_at=excluded.updated_at,completed_at=excluded.completed_at`, t.ID, t.Magnet, t.Name, t.Status, mode, t.Error, t.TotalSize, t.Completed, t.CreatedAt.UnixMilli(), t.UpdatedAt.UnixMilli(), t.CompletedAt)
	if e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM task_files WHERE task_id=?", t.ID); e != nil {
		return e
	}
	for _, f := range t.Files {
		_, e = tx.Exec("INSERT INTO task_files(task_id,idx,path,size,selected) VALUES(?,?,?,?,?)", t.ID, f.Index, f.Path, f.Size, f.Selected)
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}

// Delete removes a task and its selections through a cascading foreign key.
func (s *SQLite) Delete(id string) error {
	_, e := s.DB.Exec("DELETE FROM tasks WHERE id=?", id)
	return e
}

// Load returns durable task state; byte completion is refreshed from the engine.
func (s *SQLite) Load() ([]*task.Task, error) {
	rows, e := s.DB.Query("SELECT id,magnet,name,status,mode,error,total_size,completed,created_at,updated_at,completed_at FROM tasks ORDER BY created_at")
	if e != nil {
		return nil, e
	}
	out := []*task.Task{}
	for rows.Next() {
		t := &task.Task{Files: []task.File{}}
		var created, updated int64
		var completed sql.NullTime
		if e = rows.Scan(&t.ID, &t.Magnet, &t.Name, &t.Status, &t.Mode, &t.Error, &t.TotalSize, &t.Completed, &created, &updated, &completed); e != nil {
			rows.Close()
			return nil, e
		}
		t.CreatedAt = time.UnixMilli(created).UTC()
		t.UpdatedAt = time.UnixMilli(updated).UTC()
		if completed.Valid {
			t.CompletedAt = &completed.Time
		}
		out = append(out, t)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	for _, t := range out {
		if e = s.loadFiles(t); e != nil {
			return nil, e
		}
	}
	return out, nil
}
func (s *SQLite) loadFiles(t *task.Task) error {
	rows, e := s.DB.Query("SELECT idx,path,size,selected FROM task_files WHERE task_id=? ORDER BY idx", t.ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var f task.File
		if e = rows.Scan(&f.Index, &f.Path, &f.Size, &f.Selected); e != nil {
			return e
		}
		f.MediaType, f.Playable = task.Classify(f.Path)
		t.Files = append(t.Files, f)
	}
	return rows.Err()
}

// PutSession stores only a hash of the browser token.
func (s *SQLite) PutSession(hash string, expires time.Time) error {
	_, e := s.DB.Exec("INSERT INTO sessions(token_hash,expires_at) VALUES(?,?)", hash, expires.Unix())
	return e
}

// SessionValid checks expiry and prunes old session rows.
func (s *SQLite) SessionValid(hash string) bool {
	var expiry int64
	e := s.DB.QueryRowContext(context.Background(), "SELECT expires_at FROM sessions WHERE token_hash=?", hash).Scan(&expiry)
	return e == nil && expiry > time.Now().Unix()
}

// DeleteSession invalidates a single session.
func (s *SQLite) DeleteSession(hash string) error {
	_, e := s.DB.Exec("DELETE FROM sessions WHERE token_hash=?", hash)
	return e
}

// PruneSessions removes expired sessions.
func (s *SQLite) PruneSessions() error {
	_, e := s.DB.Exec("DELETE FROM sessions WHERE expires_at<=?", time.Now().Unix())
	return e
}
