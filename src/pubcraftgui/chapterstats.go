package main

import (
	"container/list"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Cache derived data, never chapter text or editable Book instances. Revalidate
// containment in the caller and file identity/metadata on every lookup. The TTL
// also bounds staleness for external edits that deliberately preserve metadata.
const chapterStatsTTL = 5 * time.Second

type chapterStats struct {
	words   int
	summary string
	status  string
}

type chapterStatsEntry struct {
	path     string
	info     os.FileInfo
	stats    chapterStats
	loadedAt time.Time
}

type chapterStatsCache struct {
	mu       sync.Mutex
	entries  map[string]*list.Element
	order    list.List
	capacity int
	ttl      time.Duration
	epoch    uint64
	readFile func(string) ([]byte, error)
}

func newChapterStatsCache(capacity int, ttl time.Duration, readFile func(string) ([]byte, error)) *chapterStatsCache {
	return &chapterStatsCache{entries: make(map[string]*list.Element), capacity: capacity, ttl: ttl, readFile: readFile}
}

var chapterStatsMemo = newChapterStatsCache(4096, chapterStatsTTL, os.ReadFile)

func sameStatsFile(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && a.Mode() == b.Mode()
}

func (c *chapterStatsCache) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	c.entries = make(map[string]*list.Element)
	c.order.Init()
}

func (c *chapterStatsCache) forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el := c.entries[path]; el != nil {
		delete(c.entries, path)
		c.order.Remove(el)
	}
}

func (c *chapterStatsCache) load(path string) (chapterStats, error) {
	info, err := os.Stat(path)
	if err != nil {
		c.forget(path)
		return chapterStats{}, err
	}
	if !info.Mode().IsRegular() {
		c.forget(path)
		return chapterStats{}, fmt.Errorf("capitolo non regolare")
	}
	now := time.Now()
	c.mu.Lock()
	epoch := c.epoch
	if el := c.entries[path]; el != nil {
		entry := el.Value.(chapterStatsEntry)
		if sameStatsFile(info, entry.info) && now.Sub(entry.loadedAt) < c.ttl {
			c.order.MoveToFront(el)
			c.mu.Unlock()
			return entry.stats, nil
		}
		delete(c.entries, path)
		c.order.Remove(el)
	}
	c.mu.Unlock()

	data, err := c.readFile(path)
	if err != nil {
		return chapterStats{}, err
	}
	words, summary, status := parseChapterWordsAndSummary(data)
	// The parser returns substrings of the source. Clone these small fields so
	// a synopsis does not keep an entire manuscript buffer alive in the LRU.
	stats := chapterStats{words: words, summary: strings.Clone(summary), status: strings.Clone(status)}
	// A replacement/write during the read must not cache data under the new
	// file's metadata. Return the snapshot, but re-read on the next request.
	after, err := os.Stat(path)
	if err != nil || !sameStatsFile(info, after) {
		return stats, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if epoch != c.epoch || c.capacity <= 0 {
		return stats, nil
	}
	if el := c.entries[path]; el != nil {
		c.order.Remove(el)
	}
	c.entries[path] = c.order.PushFront(chapterStatsEntry{path: path, info: after, stats: stats, loadedAt: now})
	for len(c.entries) > c.capacity {
		old := c.order.Back()
		delete(c.entries, old.Value.(chapterStatsEntry).path)
		c.order.Remove(old)
	}
	return stats, nil
}
