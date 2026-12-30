package library

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"magnet-player/server/internal/task"
)

func importClip(t *testing.T, l *Library, name string, data []byte) Video {
	t.Helper()
	v, err := l.Upload(t.Context(), name, int64(len(data)), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func testTask(t *testing.T, dir string, first, second []byte) *task.Task {
	t.Helper()
	info := metainfo.Info{Name: "set", PieceLength: 16384, Files: []metainfo.FileInfo{
		{Length: int64(len(first)), Path: []string{"first.mp4"}},
		{Length: int64(len(second)), Path: []string{"next.mp4"}},
	}}
	combined := bytes.Join([][]byte{first, second}, nil)
	for len(combined) > 0 {
		n := min(len(combined), 16384)
		h := sha1.Sum(combined[:n])
		info.Pieces = append(info.Pieces, h[:]...)
		combined = combined[n:]
	}
	raw, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	m := metainfo.MetaInfo{InfoBytes: raw}
	id := m.HashInfoBytes().HexString()
	var buf bytes.Buffer
	if err = m.Write(&buf); err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(dir, "metainfo"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "metainfo", id+".torrent"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return &task.Task{ID: id, Files: []task.File{{Index: 0, MediaType: "video", Size: int64(len(first))}}}
}

func TestAdjacentAndWrongCopy(t *testing.T) {
	dir := t.TempDir()
	l := newTestLibrary(t, dir)
	first, second := clip(20000), clip(30000)
	target := testTask(t, dir, first, second)
	v := importClip(t, l, "copy.mp4", first)
	if d := importClip(t, l, "renamed.mp4", first); d.ID != v.ID || l.List().Used != 20000 {
		t.Fatal("dedup failed")
	}
	bad := bytes.Clone(first)
	bad[20]++
	wrong := importClip(t, l, "other.mp4", bad)
	if _, err := l.Match(t.Context(), target, 0, wrong.ID); !errors.Is(err, ErrMismatch) {
		t.Fatal(err)
	}
	b, err := l.Match(t.Context(), target, 0, v.ID)
	if err != nil || b.Verified != 16384 || b.Boundary != 3616 || len(l.List().Matches) != 0 {
		t.Fatal(b, err)
	}
	importClip(t, l, "next.mp4", second)
	b, err = l.Match(t.Context(), target, 0, v.ID)
	if err != nil || b.Verified != 20000 || b.Boundary != 0 {
		t.Fatal(b, err)
	}
	l = newTestLibrary(t, dir)
	got, err := testRead(l, target.ID, 0, 20000)
	if err != nil || !bytes.Equal(got, first) {
		t.Fatal("bound bytes", err)
	}
	r, _, err := l.Open(t.Context(), v.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.Delete(v.ID); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if err = r.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(l.dir, v.ID+".video"), bad, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = testRead(l, target.ID, 0, 1); !errors.Is(err, ErrMismatch) {
		t.Fatal("corruption not detected", err)
	}
	if err = l.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	if len(newTestLibrary(t, dir).List().Matches) != 0 {
		t.Fatal("dangling match")
	}
}

func TestInvalidUpload(t *testing.T) {
	l := newTestLibrary(t, t.TempDir())
	for _, tc := range []struct {
		name string
		size int64
		data []byte
	}{
		{"../a.mp4", 100, clip(100)}, {"test.mp4.part", 100, clip(100)}, {"test.mp4", 200, clip(100)}, {"test.mp4", 30, make([]byte, 30)},
	} {
		if _, err := l.Upload(t.Context(), tc.name, tc.size, bytes.NewReader(tc.data)); !errors.Is(err, ErrFormat) {
			t.Fatal(tc.name, err)
		}
	}
	if _, err := l.Upload(t.Context(), "test.mp4", (l.cfg.LibraryGB+1)<<30, bytes.NewReader(nil)); !errors.Is(err, task.ErrQuota) {
		t.Fatal(err)
	}
	if len(l.List().Videos) != 0 {
		t.Fatal("partial upload saved")
	}
}
