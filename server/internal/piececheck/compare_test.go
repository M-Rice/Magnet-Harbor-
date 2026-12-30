package piececheck

import (
	"bytes"
	"crypto/sha1"
	"os"
	"path/filepath"
	"testing"

	"github.com/anacrolix/torrent/metainfo"
	"magnet-player/server/internal/magnet"
	"magnet-player/server/internal/torrentfile"
)

func fixture() *torrentfile.File {
	info := metainfo.Info{PieceLength: 4, Files: []metainfo.FileInfo{
		{Length: 1, Path: []string{"before"}},
		{Length: 8, Path: []string{"target"}},
		{Length: 2, Path: []string{"after"}},
	}}
	for _, chunk := range []string{"a123", "4567", "8bc"} {
		sum := sha1.Sum([]byte(chunk))
		info.Pieces = append(info.Pieces, sum[:]...)
	}
	return &torrentfile.File{Info: info, Magnet: &magnet.Magnet{}}
}

func TestCandidateCoverage(t *testing.T) {
	dir := t.TempDir()
	for name, value := range map[string]string{"before": "a", "after": "bc"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, tc := range []struct {
		content           string
		neighbors         *os.Root
		verified, unknown int64
		status            string
	}{
		{"12345678", nil, 4, 4, "need_adjacent_data"},
		{"12345678", root, 8, 0, "fully_verified"},
		{"123x5678", root, 4, 0, "mismatched_pieces"},
		{"1234567", nil, 0, 0, "size_mismatch"},
	} {
		result, err := Compare(fixture(), 1, bytes.NewReader([]byte(tc.content)), int64(len(tc.content)), tc.neighbors)
		if err != nil || result.Verified != tc.verified || result.NeedAdjacent != tc.unknown || result.Status != tc.status {
			t.Fatalf("%+v: %v", result, err)
		}
	}
}

func TestSmallFileSpanningOnePiece(t *testing.T) {
	f := fixture()
	f.Info.PieceLength = 12
	sum := sha1.Sum([]byte("a12345678bc"))
	f.Info.Pieces = sum[:]
	result, err := Compare(f, 1, bytes.NewReader([]byte("12345678")), 8, nil)
	if err != nil || result.NeedAdjacent != 8 || result.Verified != 0 {
		t.Fatal(result, err)
	}
	if _, err := Compare(f, 3, nil, 0, nil); err == nil {
		t.Fatal("invalid file index accepted")
	}
}
