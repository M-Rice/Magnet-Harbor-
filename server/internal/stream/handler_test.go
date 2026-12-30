package stream

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

type blockedReader struct{ ctx context.Context }

func (b *blockedReader) SetContext(c context.Context)   { b.ctx = c }
func (b *blockedReader) SetReadahead(int64)             {}
func (b *blockedReader) Read([]byte) (int, error)       { <-b.ctx.Done(); return 0, b.ctx.Err() }
func (b *blockedReader) Seek(int64, int) (int64, error) { return 0, nil }
func (b *blockedReader) Close() error                   { return nil }
func TestReadTimeoutAndCancellation(t *testing.T) {
	b := &blockedReader{}
	r := timedReader{FileReader: b, ctx: context.Background(), timeout: 15 * time.Millisecond}
	start := time.Now()
	_, e := r.Read(make([]byte, 4))
	if !errors.Is(e, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Fatalf("read timeout failed: %v", e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.ctx = ctx
	_, e = r.Read(make([]byte, 4))
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	var _ io.ReadSeeker = &r
}
func TestMIME(t *testing.T) {
	for name, want := range map[string]string{"clip.MP4": "video/mp4", "clip.webm": "video/webm", "captions.vtt": "text/vtt; charset=utf-8"} {
		if got := MIME(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}
