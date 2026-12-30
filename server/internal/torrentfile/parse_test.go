package torrentfile_test

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"magnet-player/server/internal/testutil"
	"magnet-player/server/internal/torrentfile"
	"strings"
	"testing"
)

func encode(t *testing.T, info metainfo.Info) []byte {
	t.Helper()
	b, err := bencode.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	mi := metainfo.MetaInfo{InfoBytes: b, Announce: "http://127.0.0.1/private", AnnounceList: [][]string{{"https://tracker.example/announce", "http://127.0.0.1/private"}}, UrlList: metainfo.UrlList{"http://127.0.0.1/video"}}
	if err = mi.Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestParsePreservesHashAndStripsUnsafeMetadata(t *testing.T) {
	for _, folder := range []bool{false, true} {
		data := testutil.TorrentBytes(t, folder)
		file, err := torrentfile.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		var original metainfo.MetaInfo
		if err = bencode.Unmarshal(data, &original); err != nil {
			t.Fatal(err)
		}
		if file.Magnet.InfoHash != original.HashInfoBytes().HexString() || !bytes.Equal(file.Meta.InfoBytes, original.InfoBytes) {
			t.Fatal("info hash changed")
		}
	}
	info := metainfo.Info{Name: "video.webm", Length: 1, PieceLength: 16384, Pieces: make([]byte, 20)}
	file, err := torrentfile.Parse(encode(t, info))
	if err != nil {
		t.Fatal(err)
	}
	if file.Meta.Announce != "" || len(file.Meta.UrlList) != 0 || len(file.Magnet.Trackers) != 1 || strings.Contains(file.Magnet.Raw, "127.0.0.1") {
		t.Fatal("untrusted URLs retained")
	}
}

func TestRejectsInvalidMetainfo(t *testing.T) {
	base := metainfo.Info{Name: "video.webm", Length: 1, PieceLength: 16384, Pieces: make([]byte, 20)}
	cases := map[string]func(*metainfo.Info){
		"v2":              func(i *metainfo.Info) { i.MetaVersion = 2 },
		"piece length":    func(i *metainfo.Info) { i.PieceLength = 0 },
		"piece count":     func(i *metainfo.Info) { i.Pieces = []byte{1} },
		"negative length": func(i *metainfo.Info) { i.Length = -1 },
		"unsafe name":     func(i *metainfo.Info) { i.Name = "../video.webm" },
		"reserved name":   func(i *metainfo.Info) { i.Name = "CON.webm" },
		"symlink":         func(i *metainfo.Info) { i.Attr = "l" },
		"traversal": func(i *metainfo.Info) {
			i.Length = 0
			i.Files = []metainfo.FileInfo{{Length: 1, Path: []string{"..", "video.webm"}}}
		},
		"duplicate": func(i *metainfo.Info) {
			i.Length = 0
			i.Files = []metainfo.FileInfo{{Length: 1, Path: []string{"A"}}, {Path: []string{"a"}}}
		},
		"prefix conflict": func(i *metainfo.Info) {
			i.Length = 0
			i.Files = []metainfo.FileInfo{{Length: 1, Path: []string{"a"}}, {Path: []string{"a-b"}}, {Path: []string{"a", "b"}}}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			info := base
			change(&info)
			if _, err := torrentfile.Parse(encode(t, info)); !errors.Is(err, torrentfile.ErrInvalid) {
				t.Fatal(err)
			}
		})
	}
	for _, data := range [][]byte{nil, []byte("not torrent"), append(testutil.TorrentBytes(t, false), 'e'), bytes.Repeat([]byte{'x'}, torrentfile.MaxSize+1), []byte(strings.Repeat("l", 40) + strings.Repeat("e", 40))} {
		if _, err := torrentfile.Parse(data); !errors.Is(err, torrentfile.ErrInvalid) {
			t.Fatal("invalid input accepted")
		}
	}
}

func TestLargeCatalogFileCount(t *testing.T) {
	info := metainfo.Info{Name: "Large catalog", PieceLength: 16384}
	for i := range torrentfile.MaxFiles + 1 {
		info.Files = append(info.Files, metainfo.FileInfo{Path: []string{fmt.Sprintf("file-%05d.mp4", i)}})
	}
	tooMany := encode(t, info)
	info.Files = info.Files[:torrentfile.MaxFiles]
	result, err := torrentfile.Parse(encode(t, info))
	if err != nil || len(result.Info.Files) != torrentfile.MaxFiles {
		t.Fatalf("maximum catalog rejected: %v", err)
	}
	if _, err = torrentfile.Parse(tooMany); !errors.Is(err, torrentfile.ErrInvalid) {
		t.Fatalf("oversized catalog accepted: %v", err)
	}
}
