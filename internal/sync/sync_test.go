package sync

import (
	"testing"

	"windiag/internal/api"
)

func TestRAMOnlyChapterCacheLRU(t *testing.T) {
	cache := NewChapterCache(2)

	cache.PutChapter("u1", 0, "seg-0")
	cache.PutChapter("u1", 1, "seg-1")
	if got, ok := cache.GetChapter("u1", 0); !ok || got != "seg-0" {
		t.Fatalf("expected seg-0 from RAM cache, got ok=%v %q", ok, got)
	}
	// Adding a 3rd entry evicts the least-recently-used entry (u1#1)
	cache.PutChapter("u1", 2, "seg-2")
	if _, ok := cache.GetChapter("u1", 2); !ok {
		t.Fatalf("expected seg-2 present in RAM cache")
	}
	if len(cache.chapters) != 2 {
		t.Fatalf("expected LRU capacity 2, got %d", len(cache.chapters))
	}
}

func TestRAMOnlyProgressResolve(t *testing.T) {
	pm := NewProgressManager()

	book := api.Book{
		BookURL:         "https://example/item/1",
		DurChapterIndex: 10,
		DurChapterPos:   0,
		DurChapterTime:  1000,
	}

	idx, pos, src := pm.ResolvePosition(book)
	if idx != 10 || pos != 0 || src != "cloud" {
		t.Fatalf("expected cloud pos (10,0), got (%d,%d,%s)", idx, pos, src)
	}

	pm.UpdateLocal(book.BookURL, 12, 345, "seg-13")
	idx, pos, src = pm.ResolvePosition(book)
	if idx != 12 || pos != 345 || src != "session" {
		t.Fatalf("expected session pos (12,345), got (%d,%d,%s)", idx, pos, src)
	}
}
