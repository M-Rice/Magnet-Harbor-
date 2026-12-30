package torrserver

import "testing"

func TestMatchNeverUsesListPositionOrFilenameAlone(t *testing.T) {
	const name = "folder/episode.mkv"
	s := catalog{Hash: "expected", Files: []remoteFile{{ID: 1, Path: "other/episode.mkv", Length: 42}, {ID: 12, Path: name, Length: 42}}}
	if i, err := s.match("expected", name, 42); i != 12 || err != nil {
		t.Fatal(i, err)
	}
	if _, err := s.match("different", name, 42); err == nil {
		t.Fatal("wrong hash")
	}
	if _, err := s.match("expected", name, 34); err == nil {
		t.Fatal("wrong size")
	}
	if _, err := s.match("expected", "episode.mkv", 42); err == nil {
		t.Fatal("ambiguous basename")
	}
	s.Files = append(s.Files, s.Files[1])
	if _, err := s.match("expected", name, 42); err == nil {
		t.Fatal("duplicate file")
	}
}
