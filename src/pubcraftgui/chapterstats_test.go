package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChapterStatsCacheIncrementalAndReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "one.md")
	original := []byte("---\nsummary: Synopsis\nstatus: draft\n---\n\none two\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	reads := 0
	cache := newChapterStatsCache(4, time.Minute, func(p string) ([]byte, error) { reads++; return os.ReadFile(p) })
	for i := 0; i < 3; i++ {
		got, err := cache.load(path)
		if err != nil || got.words != 2 || got.summary != "Synopsis" || got.status != "draft" {
			t.Fatalf("stats=%+v error=%v", got, err)
		}
	}
	if reads != 1 {
		t.Fatalf("unchanged chapter read %d times", reads)
	}
	old, _ := os.Stat(path)
	// Same length and mtime, but a new inode: metadata-only size/mtime keys
	// would incorrectly return the previous two-word result.
	replacement := []byte(strings.Replace(string(original), "one two", "one-two", 1))
	if err := atomicWriteFile(path, replacement, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	got, err := cache.load(path)
	if err != nil || got.words != 1 || reads != 2 {
		t.Fatalf("replacement stats=%+v reads=%d error=%v", got, reads, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.load(path); !os.IsNotExist(err) {
		t.Fatalf("deleted file: %v", err)
	}
	if len(cache.entries) != 0 {
		t.Fatal("deleted entry retained")
	}
}

func TestChapterStatsCacheExpiryAndBound(t *testing.T) {
	dir := t.TempDir()
	reads := 0
	cache := newChapterStatsCache(2, time.Minute, func(p string) ([]byte, error) { reads++; return os.ReadFile(p) })
	paths := []string{filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md"), filepath.Join(dir, "c.md")}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("one two"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range paths {
		if _, err := cache.load(p); err != nil {
			t.Fatal(err)
		}
	}
	if len(cache.entries) != 2 || cache.entries[paths[0]] != nil {
		t.Fatal("LRU capacity not enforced")
	}
	p := paths[2]
	before, _ := os.Stat(p)
	if err := os.WriteFile(p, []byte("one-two"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	// Expire without a timing-sensitive sleep. Even a deliberately preserved
	// size/mtime cannot leave stale statistics cached indefinitely.
	cache.mu.Lock()
	el := cache.entries[p]
	entry := el.Value.(chapterStatsEntry)
	entry.loadedAt = time.Now().Add(-2 * time.Minute)
	el.Value = entry
	cache.mu.Unlock()
	got, err := cache.load(p)
	if err != nil || got.words != 1 || reads != 4 {
		t.Fatalf("expired=%+v reads=%d error=%v", got, reads, err)
	}
	cache.reset()
	if len(cache.entries) != 0 {
		t.Fatal("reset retained entries")
	}
}

func TestChapterStatsCacheErrorsAndResetDuringRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.md")
	if err := os.WriteFile(path, []byte("one two"), 0600); err != nil {
		t.Fatal(err)
	}
	fail := true
	cache := newChapterStatsCache(2, time.Minute, func(p string) ([]byte, error) {
		if fail {
			return nil, errors.New("synthetic read failure")
		}
		return os.ReadFile(p)
	})
	if _, err := cache.load(path); err == nil {
		t.Fatal("read error hidden")
	}
	fail = false
	if got, err := cache.load(path); err != nil || got.words != 2 {
		t.Fatalf("error cached: %+v %v", got, err)
	}
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	cache = newChapterStatsCache(2, time.Minute, func(p string) ([]byte, error) { close(started); <-release; return os.ReadFile(p) })
	go func() { defer close(done); _, _ = cache.load(path) }()
	<-started
	cache.reset()
	close(release)
	<-done
	if len(cache.entries) != 0 {
		t.Fatal("in-flight result repopulated a reset cache")
	}
}

func TestChapterStatsCacheConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.md")
	if err := os.WriteFile(path, []byte("one two"), 0600); err != nil {
		t.Fatal(err)
	}
	var reads atomic.Int32
	cache := newChapterStatsCache(2, time.Minute, func(p string) ([]byte, error) { reads.Add(1); return os.ReadFile(p) })
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if got, err := cache.load(path); err != nil || got.words != 2 {
					t.Errorf("stats=%+v err=%v", got, err)
				}
			}
		}()
	}
	wg.Wait()
	if reads.Load() > 8 {
		t.Fatalf("cache never became warm: %d reads", reads.Load())
	}
}

func TestPopulateChapterStatsRevalidatesContainment(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	path := filepath.Join(dir, "one.md")
	if err := os.WriteFile(path, []byte("one two"), 0600); err != nil {
		t.Fatal(err)
	}
	book := &Book{Chapters: []Chapter{{File: "one.md"}}}
	populateChapterStats(book, dir)
	if book.TotalWords != 2 {
		t.Fatalf("words=%d", book.TotalWords)
	}
	secret := filepath.Join(outside, "private.md")
	if err := os.WriteFile(secret, []byte("never read outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	populateChapterStats(book, dir)
	if book.TotalWords != 0 || !book.Chapters[0].Missing {
		t.Fatalf("cached data bypassed containment: %+v", book)
	}
}

func BenchmarkChapterStats(b *testing.B) {
	path := filepath.Join(b.TempDir(), "chapter.md")
	if err := os.WriteFile(path, []byte(strings.Repeat("synthetic prose ", 10000)), 0600); err != nil {
		b.Fatal(err)
	}
	b.Run("uncached", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			data, err := os.ReadFile(path)
			if err != nil {
				b.Fatal(err)
			}
			parseChapterWordsAndSummary(data)
		}
	})
	b.Run("cached", func(b *testing.B) {
		cache := newChapterStatsCache(2, time.Hour, os.ReadFile)
		if _, err := cache.load(path); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := cache.load(path); err != nil {
				b.Fatal(err)
			}
		}
	})
}
