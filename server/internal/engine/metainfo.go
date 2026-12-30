package engine

import (
	"bytes"
	"fmt"
	"io"
	"magnet-player/server/internal/torrentfile"
	"os"
	"path/filepath"
)

func (e *Anacrolix) metadataPath(id string) string {
	return filepath.Join(filepath.Dir(e.streamDir), "metainfo", id+".torrent")
}

// ImportMetadata caches verified metadata and supplies it to an existing discovery task.
func (e *Anacrolix) ImportMetadata(file *torrentfile.File) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.writeMetadata(file); err != nil {
		return err
	}
	if h := e.handles[file.Magnet.InfoHash]; h != nil {
		if err := h.t.SetInfoBytes(file.Meta.InfoBytes); err != nil {
			return err
		}
		h.t.AddTrackers(file.Meta.AnnounceList)
	}
	return nil
}

// SaveMetadata retains discovered file information for offline task restoration.
func (e *Anacrolix) SaveMetadata(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	h := e.handles[id]
	if h == nil || h.t.Info() == nil {
		return fmt.Errorf("metadata not ready")
	}
	var buf bytes.Buffer
	meta := h.t.Metainfo()
	if err := meta.Write(&buf); err != nil {
		return err
	}
	file, err := torrentfile.Parse(buf.Bytes())
	if err != nil {
		return err
	}
	return e.writeMetadata(file)
}

// ForgetMetadata removes the task's cached torrent when the task is deleted.
func (e *Anacrolix) ForgetMetadata(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := os.Remove(e.metadataPath(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (e *Anacrolix) writeMetadata(file *torrentfile.File) error {
	target := e.metadataPath(file.Magnet.InfoHash)
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".metainfo-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	writeErr := file.Meta.Write(tmp)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), target)
}

func (e *Anacrolix) loadMetadata(id string) (*torrentfile.File, error) {
	f, err := os.Open(e.metadataPath(id))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var buf bytes.Buffer
	if _, err = buf.ReadFrom(io.LimitReader(f, torrentfile.MaxSize+1)); err != nil {
		return nil, err
	}
	file, err := torrentfile.Parse(buf.Bytes())
	if err != nil {
		return nil, err
	}
	if file.Magnet.InfoHash != id {
		return nil, fmt.Errorf("cached metadata hash mismatch")
	}
	return file, nil
}
