package gdrive

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// inUse: how long after its last use a cached file is never evicted.
var inUse = 10 * time.Minute

// Cache: originals downloaded for viewing and the later jobs (speech, quality), at most Limit bytes;
// the least recently used go first. Files fetched only for the scan live in Dir/scan and are removed after.
type Cache struct {
	Dir   string
	Limit int64

	mu   sync.Mutex
	busy map[string]*sync.Mutex // one download per file at a time
}

func (c *Cache) lock(id string) func() {
	c.mu.Lock()
	if c.busy == nil {
		c.busy = map[string]*sync.Mutex{}
	}
	m := c.busy[id]
	if m == nil {
		m = &sync.Mutex{}
		c.busy[id] = m
	}
	c.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// SetLimit changes the size cap; the cache shrinks right away if needed.
func (c *Cache) SetLimit(n int64) {
	c.mu.Lock()
	c.Limit = n
	c.mu.Unlock()
	c.evict("")
}

// get: the cached copy of a file, downloaded if missing.
func (c *Cache) get(ctx context.Context, d *Drive, id, ext string) (string, error) {
	defer c.lock(id)()
	p := filepath.Join(c.Dir, id+ext)
	if _, err := os.Stat(p); err == nil {
		now := time.Now()
		_ = os.Chtimes(p, now, now) // the modification time is the "last used" mark
		return p, nil
	}
	if err := download(ctx, d, id, p); err != nil {
		return "", err
	}
	c.evict(p)
	return p, nil
}

// temp: a file for one scan step: the cached copy when there is one (kept), else a download removed by done.
func (c *Cache) temp(ctx context.Context, d *Drive, id, ext string) (string, func(), error) {
	p := filepath.Join(c.Dir, id+ext)
	scan := filepath.Join(c.Dir, "scan", id+ext)
	if _, err := os.Stat(p); err == nil {
		now := time.Now()
		_ = os.Chtimes(p, now, now) // in use: evict leaves it alone for a while
		// a hard link keeps the file for a long analysis (a video in eco mode) even if evict drops it
		if os.MkdirAll(filepath.Dir(scan), 0o755) == nil && os.Link(p, scan) == nil {
			return scan, func() { _ = os.Remove(scan) }, nil
		}
		return p, func() {}, nil
	}
	p = scan
	if err := download(ctx, d, id, p); err != nil {
		return "", nil, err
	}
	return p, func() { _ = os.Remove(p) }, nil
}

func download(ctx context.Context, d *Drive, id, p string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = d.Download(ctx, id, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p)
}

// evict removes the least recently used files until the cache fits its limit; keep stays.
func (c *Cache) evict(keep string) {
	ents, err := os.ReadDir(c.Dir)
	if err != nil {
		return
	}
	type f struct {
		path string
		size int64
		used time.Time
	}
	var files []f
	var total int64
	for _, e := range ents {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".part") {
			continue
		}
		if info, err := e.Info(); err == nil {
			files = append(files, f{filepath.Join(c.Dir, e.Name()), info.Size(), info.ModTime()})
			total += info.Size()
		}
	}
	sort.Slice(files, func(a, b int) bool { return files[a].used.Before(files[b].used) })
	c.mu.Lock()
	limit := c.Limit
	c.mu.Unlock()
	for _, x := range files {
		if total <= limit {
			return
		}
		// a file used in the last minutes may be open (served, analyzed): the cache may overshoot briefly
		if x.path != keep && time.Since(x.used) > inUse && os.Remove(x.path) == nil {
			total -= x.size
		}
	}
}
