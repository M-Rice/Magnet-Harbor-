// Package piececheck verifies a candidate file without trusting its name or apparent length.
package piececheck

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"io"
	"magnet-player/server/internal/torrentfile"
	"os"
)

// Result reports coverage and any unverifiable cross-file boundaries.
type Result struct {
	ID           string `json:"info_hash"`
	Index        int    `json:"index"`
	Expected     int64  `json:"expected_bytes"`
	Actual       int64  `json:"actual_bytes"`
	PieceLength  int64  `json:"piece_bytes"`
	Verified     int64  `json:"verified_bytes"`
	Matched      int    `json:"matched_pieces"`
	Mismatched   int    `json:"mismatched_pieces"`
	NeedAdjacent int64  `json:"unverifiable_boundary_bytes"`
	Status       string `json:"status"`
}

// Compare hashes each complete torrent piece intersecting the selected file.
func Compare(f *torrentfile.File, index int, src io.ReaderAt, size int64, root *os.Root) (Result, error) {
	return CompareWithNeighbors(f, index, src, size, fromRoot(root))
}

// CompareWithNeighbors verifies each shared boundary only when every contributing file is available.
func CompareWithNeighbors(f *torrentfile.File, index int, src io.ReaderAt, size int64, open OpenNeighbor) (Result, error) {
	files := f.Info.UpvertedFiles()
	if index < 0 || index >= len(files) {
		return Result{}, errors.New("invalid file index")
	}
	var start, total int64
	for i, file := range files {
		if i < index {
			start += file.Length
		}
		total += file.Length
	}
	n := f.Info.PieceLength
	length := files[index].Length
	a := Result{ID: f.Magnet.InfoHash, Index: index, Expected: length, Actual: size, PieceLength: n}
	if length != size {
		a.Status = "size_mismatch"
		return a, nil
	}
	if length == 0 {
		a.Status = "empty"
		return a, nil
	}
	end := start + length
	buf := make([]byte, min(n, 256<<10))
	for i := start / n; i <= (end-1)/n; i++ {
		left := i * n
		right := left + min(n, total-left)
		digest := sha1.New()
		count := min(right, end) - max(left, start)
		var err error
		if left < start || right > end {
			err = hashBoundary(digest, open, files, index, src, left, right, buf)
			if errors.Is(err, os.ErrNotExist) {
				a.NeedAdjacent += count
				continue
			}
		} else {
			err = hashSection(digest, src, left-start, count, buf)
		}
		if err != nil {
			return Result{}, err
		}
		if bytes.Equal(digest.Sum(nil), f.Info.Pieces[i*sha1.Size:(i+1)*sha1.Size]) {
			a.Verified += count
			a.Matched++
		} else {
			a.Mismatched++
		}
	}
	a.classify()
	return a, nil
}

func (a *Result) classify() {
	switch {
	case a.Mismatched != 0:
		a.Status = "mismatched_pieces"
	case a.NeedAdjacent != 0:
		a.Status = "need_adjacent_data"
	default:
		a.Status = "fully_verified"
	}
}
