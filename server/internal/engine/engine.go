package engine

import (
	"context"
	"io"
	"magnet-player/server/internal/magnet"
	"magnet-player/server/internal/torrentfile"
)

type Engine interface {
	Add(context.Context, *magnet.Magnet, bool) (Handle, error)
	Remove(string, bool) error
	Detach(string) error
	Close() error
	ImportMetadata(*torrentfile.File) error
	SaveMetadata(string) error
	ForgetMetadata(string) error
}
type Handle interface {
	MetadataReady() <-chan struct{}
	Name() string
	Files() []FileInfo
	SetFileSelection([]int) error
	Pause() error
	Resume() error
	Stats() Stats
	NewFileReader(int) (FileReader, error)
}
type FileInfo struct {
	Index          int
	Path           string
	Length         int64
	BytesCompleted int64
}
type Stats struct {
	ReadBytes    int64
	WrittenBytes int64
	Peers        int
	Seeders      int
}
type FileReader interface {
	io.ReadSeekCloser
	SetContext(context.Context)
	SetReadahead(int64)
}
