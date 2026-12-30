package testutil

import (
	"bytes"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"testing"
)

// TorrentBytes builds bounded v1 metadata for deterministic import tests.
func TorrentBytes(t *testing.T, folder bool) []byte {
	t.Helper()
	info := metainfo.Info{Name: "video.webm", Length: 1024, PieceLength: 16384, Pieces: make([]byte, 20)}
	if folder {
		info.Name, info.Length = "series", 0
		info.Files = []metainfo.FileInfo{{Length: 512, Path: []string{"season-01", "episode.webm"}}, {Length: 512, Path: []string{"readme.txt"}}}
	}
	data, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	meta := metainfo.MetaInfo{InfoBytes: data}
	if err = meta.Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
