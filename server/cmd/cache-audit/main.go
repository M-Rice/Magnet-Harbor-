// Command cache-audit checks a local candidate file against one v1 torrent without
// contacting peers, registering a task or changing any cache state.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"magnet-player/server/internal/piececheck"
	"os"
	"strings"

	"magnet-player/server/internal/torrentfile"
)

func main() {
	id := flag.String("hash", "", "expected 40-character v1 info hash")
	meta := flag.String("torrent", "", "path to the v1 .torrent file")
	index := flag.Int("index", -1, "zero-based file index in torrent order")
	candidate := flag.String("file", "", "local video or .part file, read only")
	neighbors := flag.String("neighbors", "", "optional torrent content directory for files sharing boundary pieces")
	flag.Parse()
	result, err := inspect(*id, *meta, *index, *candidate, *neighbors)
	if err == nil {
		err = json.NewEncoder(os.Stdout).Encode(result)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func inspect(id, meta string, index int, candidate, neighbors string) (piececheck.Result, error) {
	var result piececheck.Result
	if len(id) != 40 || meta == "" || index < 0 || candidate == "" {
		return result, errors.New("required: -hash BTIH -torrent PATH -index N -file PATH")
	}
	data, err := readMetadata(meta)
	if err != nil {
		return result, err
	}
	f, err := torrentfile.Parse(data)
	if err != nil {
		return result, err
	}
	if !strings.EqualFold(id, f.Magnet.InfoHash) {
		return result, errors.New("info hash mismatch")
	}
	src, err := os.Open(candidate)
	if err != nil {
		return result, err
	}
	defer src.Close()
	before, err := src.Stat()
	if err != nil {
		return result, err
	}
	if !before.Mode().IsRegular() {
		return result, errors.New("expected a regular candidate file")
	}
	var root *os.Root
	if neighbors != "" {
		root, err = os.OpenRoot(neighbors)
		if err != nil {
			return result, err
		}
		defer root.Close()
	}
	result, err = piececheck.Compare(f, index, src, before.Size(), root)
	if err != nil {
		return result, err
	}
	after, err := src.Stat()
	if err != nil {
		return result, err
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return piececheck.Result{}, errors.New("candidate changed during audit")
	}
	return result, nil
}

func readMetadata(path string) ([]byte, error) {
	src, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	return io.ReadAll(io.LimitReader(src, torrentfile.MaxSize+1))
}
