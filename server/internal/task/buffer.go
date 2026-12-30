package task

import (
	"time"

	"magnet-player/server/internal/engine"
)

const initialWindow int64 = 1 << 20

type adaptiveReader struct {
	engine.FileReader
	limit, window      int64
	position, consumed int64
	sampled            time.Time
}

func adaptive(reader engine.FileReader, limit int64) *adaptiveReader {
	r := &adaptiveReader{FileReader: reader, limit: limit}
	r.reset(0)
	return r
}

func (r *adaptiveReader) reset(position int64) {
	r.position = position
	r.sampled = time.Time{}
	r.consumed = 0
	r.resize(initialWindow)
}

func (r *adaptiveReader) resize(size int64) {
	size = min(r.limit, max(initialWindow, size))
	if r.window != size {
		r.SetReadahead(size)
		r.window = size
	}
}

// Seek discards sequential read history after a jump to a different offset.
func (r *adaptiveReader) Seek(offset int64, whence int) (int64, error) {
	pos, err := r.FileReader.Seek(offset, whence)
	if err == nil && pos != r.position {
		r.reset(pos)
	}
	return pos, err
}

// Read starts small for probes and grows towards eight seconds of sequential reads.
func (r *adaptiveReader) Read(p []byte) (int, error) {
	n, err := r.FileReader.Read(p)
	if n > 0 {
		r.observe(int64(n), time.Now())
	}
	return n, err
}

func (r *adaptiveReader) observe(n int64, now time.Time) {
	r.position += n
	if r.sampled.IsZero() {
		r.sampled = now
	}
	r.consumed += n
	elapsed := now.Sub(r.sampled)
	if r.consumed < 256<<10 && elapsed < time.Second {
		return
	}
	target := int64(float64(r.consumed) * 8 / max(elapsed.Seconds(), 0.125))
	r.resize(max(r.window/2, min(2*r.window, target)))
	r.sampled = now
	r.consumed = 0
}
