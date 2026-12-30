package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"magnet-player/server/internal/disk"
)

type block struct {
	size int64
	read time.Time
}
type blockCache struct {
	dir          string
	limit, total int64
	mu           sync.Mutex
	entries      map[string]block
	locks        [64]sync.Mutex
}

const headerSize = sha256.Size

var validBlock = regexp.MustCompile(`^media-[0-9a-f]{64}\.[0-9]+\.blk$`)

func newBlockCache(dir string, limit int64) (*blockCache, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	c := &blockCache{dir: dir, limit: limit, entries: map[string]block{}}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if !file.Type().IsRegular() || !validBlock.MatchString(file.Name()) {
			continue
		}
		stat, err := file.Info()
		if err != nil {
			return nil, err
		}
		size := stat.Size() - headerSize
		if size <= 0 || size > chunkSize {
			continue
		}
		c.entries[file.Name()] = block{size, stat.ModTime()}
		c.total += size
	}
	if err = c.trim(0); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *blockCache) coverage() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	sums := map[string]int64{}
	for key, b := range c.entries {
		sums[key[:70]] += b.size
	}
	return sums
}

func (c *blockCache) trim(incoming int64) error {
	for c.total+incoming > c.limit {
		oldest := ""
		for k, b := range c.entries {
			if oldest == "" || b.read.Before(c.entries[oldest].read) {
				oldest = k
			}
		}
		if oldest == "" {
			return errors.New("缓存上限不足")
		}
		if err := c.remove(oldest); err != nil {
			return err
		}
	}
	return nil
}

func (c *blockCache) remove(key string) error {
	if err := os.Remove(filepath.Join(c.dir, key)); err != nil && !os.IsNotExist(err) {
		return err
	}
	c.total -= c.entries[key].size
	delete(c.entries, key)
	return nil
}

func (c *blockCache) purge(id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if k[:70] == id {
			if err := c.remove(k); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *blockCache) get(key string, size int64) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.entries[key]
	if !ok {
		return nil
	}
	path := filepath.Join(c.dir, key)
	data, err := os.ReadFile(path)
	if err == nil && int64(len(data)) == size+headerSize {
		sum := sha256.Sum256(data[headerSize:])
		if bytes.Equal(sum[:], data[:headerSize]) {
			b.read = time.Now()
			c.entries[key] = b
			return data[headerSize:]
		}
	}
	slog.Warn("media_cache_invalid", "key", key, "err", err)
	if err = c.remove(key); err != nil {
		slog.Warn("media_cache_remove", "err", err)
	}
	return nil
}

func (c *blockCache) put(key string, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	size := int64(len(data))
	if err := c.trim(size); err != nil {
		return err
	}
	free, err := disk.Free(c.dir)
	if err != nil {
		return err
	}
	if free < uint64(size)+reserve {
		return errors.New("视频缓存空间不足")
	}
	sum := sha256.Sum256(data)
	if err = atomicWrite(c.dir, key, append(sum[:], data...)); err != nil {
		return err
	}
	c.total += size - c.entries[key].size
	c.entries[key] = block{size, time.Now()}
	return nil
}

// Coalesce concurrent requests for the same segment, including browser preflights.
func (c *blockCache) read(id string, index, size int64, fetch func() ([]byte, error)) ([]byte, error) {
	key := fmt.Sprintf("%s.%d.blk", id, index)
	hash := sha256.Sum256([]byte(key))
	lock := &c.locks[binary.BigEndian.Uint16(hash[:2])%64]
	lock.Lock()
	defer lock.Unlock()
	if data := c.get(key, size); data != nil {
		return data, nil
	}
	data, err := fetch()
	if err != nil {
		return nil, err
	}
	if err = c.put(key, data); err != nil {
		slog.Warn("media_cache_write", "err", err)
	}
	return data, nil
}
