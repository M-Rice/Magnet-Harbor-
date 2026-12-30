package torrentfile

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func sample(t *testing.T, name string) ([]byte, string) {
	t.Helper()
	info, err := bencode.Marshal(metainfo.Info{Name: name, Length: 4, PieceLength: 4, Pieces: make([]byte, 20)})
	if err != nil {
		t.Fatal(err)
	}
	mi := metainfo.MetaInfo{InfoBytes: info}
	var buf bytes.Buffer
	if err = mi.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), mi.HashInfoBytes().HexString()
}

func TestMirrorOnlyAndHashMismatch(t *testing.T) {
	data, id := sample(t, "first.mp4")
	wrong, _ := sample(t, "second.mp4")
	dir := t.TempDir()
	name := filepath.Join(dir, strings.ToUpper(id)+".torrent")
	if err := os.WriteFile(name, wrong, 0600); err != nil {
		t.Fatal(err)
	}
	if file, _, _ := Lookup(t.Context(), id, dir, nil); file != nil {
		t.Fatal("trusted mismatched hash")
	}
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, source, err := Lookup(t.Context(), id, dir, nil)
	if err != nil || f == nil || source != "local_mirror" {
		t.Fatal(source, err)
	}
	if _, _, err := Lookup(t.Context(), "../../other", dir, nil); err == nil {
		t.Fatal("invalid hash accepted")
	}
}

func TestSourceRaceCancelsSlowAndRejectsFalseHits(t *testing.T) {
	data, id := sample(t, "first.mp4")
	wrong, _ := sample(t, "other.mp4")
	old := cacheClient.Transport
	defer func() { cacheClient.Transport = old }()
	waiting, canceled := make(chan struct{}), make(chan struct{})
	cacheClient.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		resp := &http.Response{StatusCode: 200, Header: http.Header{}}
		body := data
		switch r.URL.Host {
		case "slow.example":
			close(waiting)
			<-r.Context().Done()
			close(canceled)
			return nil, r.Context().Err()
		case "bad.example":
			body = wrong
		case "html.example":
			resp.Header.Set("Content-Type", "text/html")
		case "good.example":
			<-waiting
			if r.URL.Path != "/"+strings.ToUpper(id) {
				return nil, errors.New("bad substitution")
			}
		}
		resp.Body = io.NopCloser(bytes.NewReader(body))
		return resp, nil
	})
	sources := []string{"https://bad.example/{hash}", "https://html.example/{HASH}"}
	if file, _, err := Lookup(t.Context(), id, "", sources); file != nil || err == nil {
		t.Fatal("invalid hit")
	}
	sources = append(sources, "https://slow.example/{hash}", "https://good.example/{HASH}")
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	file, source, err := Lookup(ctx, id, "", sources)
	if err != nil || file == nil || source != "good.example" {
		t.Fatal(source, err)
	}
	select {
	case <-canceled:
	case <-ctx.Done():
		t.Fatal("loser not canceled")
	}
}
