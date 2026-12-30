package piececheck

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/anacrolix/torrent/metainfo"
)

// Neighbor is a bounded random-access handle owned by the verifier.
type Neighbor interface {
	io.ReaderAt
	io.Closer
}

// OpenNeighbor returns os.ErrNotExist when no unique candidate can supply a boundary.
type OpenNeighbor func(metainfo.FileInfo) (Neighbor, error)

// Only a full torrent piece can be verified. Count the target's share once.
func hashBoundary(w io.Writer, open OpenNeighbor, files []metainfo.FileInfo, target int, src io.ReaderAt, left, right int64, buf []byte) error {
	if open == nil {
		return os.ErrNotExist
	}
	var pos int64
	for i, file := range files {
		next := pos + file.Length
		start, end := max(left, pos), min(right, next)
		if start < end {
			var err error
			if i == target {
				err = hashSection(w, src, start-pos, end-start, buf)
			} else {
				err = hashNeighbor(w, open, file, start-pos, end-start, buf)
			}
			if err != nil {
				return err
			}
		}
		pos = next
		if pos >= right {
			return nil
		}
	}
	return io.ErrUnexpectedEOF
}

func hashNeighbor(w io.Writer, open OpenNeighbor, f metainfo.FileInfo, start, n int64, buf []byte) error {
	file, err := open(f)
	if err != nil {
		return err
	}
	defer file.Close()
	return hashSection(w, file, start, n, buf)
}

func fromRoot(root *os.Root) OpenNeighbor {
	if root == nil {
		return nil
	}
	return func(f metainfo.FileInfo) (Neighbor, error) {
		file, err := root.Open(filepath.Join(f.BestPath()...))
		if err != nil {
			return nil, err
		}
		stat, err := file.Stat()
		if err != nil {
			file.Close()
			return nil, err
		}
		if !stat.Mode().IsRegular() || stat.Size() != f.Length {
			file.Close()
			return nil, fmt.Errorf("neighbor file has unexpected type or length: %s", stat.Name())
		}
		return file, nil
	}
}

func hashSection(w io.Writer, r io.ReaderAt, start, n int64, buf []byte) error {
	written, err := io.CopyBuffer(w, io.NewSectionReader(r, start, n), buf)
	if err != nil {
		return err
	}
	if written != n {
		return io.ErrUnexpectedEOF
	}
	return nil
}
