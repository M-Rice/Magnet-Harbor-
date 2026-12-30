package task

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"
)

type windowReader struct {
	*bytes.Reader
	window int64
}

func (r *windowReader) SetReadahead(n int64)       { r.window = n }
func (r *windowReader) SetContext(context.Context) {}
func (r *windowReader) Close() error               { return nil }

func TestAdaptiveWindow(t *testing.T) {
	base := &windowReader{Reader: bytes.NewReader(make([]byte, 32))}
	r := adaptive(base, 16<<20)
	now := time.Now()
	r.observe(1, now)
	if base.window != 1<<20 {
		t.Fatal("one-byte probe expanded the read window")
	}
	for i := range 8 {
		r.observe(512<<10, now.Add(time.Duration(i+1)*time.Millisecond*100))
	}
	if base.window != 16<<20 {
		t.Fatalf("cap not applied: %d", base.window)
	}
	r.observe(32, now.Add(8*time.Second))
	if base.window != 8<<20 {
		t.Fatal("slow demand did not reduce prefetch")
	}
	if _, err := r.Seek(4, io.SeekStart); err != nil || base.window != 1<<20 {
		t.Fatalf("seek did not reset window: %v", err)
	}
}
