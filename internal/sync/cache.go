package sync

import (
	"fmt"
	"sync"
	"time"

	"windiag/internal/api"
)

type memEntry struct {
	text       string
	lastAccess int64
}

// ChapterCache is a strictly in-memory (RAM-only) LRU cache for segments and catalogs.
// Zero bytes are ever written to disk; all data disappears when the process exits.
type ChapterCache struct {
	maxEntries int
	mu         sync.Mutex
	chapters   map[string]memEntry
	catalogs   map[string][]api.Chapter
}

// NewChapterCache initializes a RAM-only cache with LRU eviction.
func NewChapterCache(maxEntries int) *ChapterCache {
	if maxEntries <= 0 {
		maxEntries = 80
	}
	return &ChapterCache{
		maxEntries: maxEntries,
		chapters:   make(map[string]memEntry, maxEntries),
		catalogs:   make(map[string][]api.Chapter),
	}
}

func chapKey(bookURL string, index int) string {
	return fmt.Sprintf("%s#%d", bookURL, index)
}

// GetChapter returns cached segment text from RAM if present.
func (c *ChapterCache) GetChapter(bookURL string, index int) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := chapKey(bookURL, index)
	e, ok := c.chapters[k]
	if !ok {
		return "", false
	}
	e.lastAccess = time.Now().UnixNano()
	c.chapters[k] = e
	return e.text, true
}

// PutChapter stores segment text in RAM and enforces LRU capacity.
func (c *ChapterCache) PutChapter(bookURL string, index int, text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if text == "" {
		return
	}
	c.chapters[chapKey(bookURL, index)] = memEntry{
		text:       text,
		lastAccess: time.Now().UnixNano(),
	}
	for len(c.chapters) > c.maxEntries {
		var oldestKey string
		var oldestTS int64
		first := true
		for k, v := range c.chapters {
			if first || v.lastAccess < oldestTS {
				oldestKey = k
				oldestTS = v.lastAccess
				first = false
			}
		}
		delete(c.chapters, oldestKey)
	}
}

// GetCatalog returns a cached index list from RAM if present.
func (c *ChapterCache) GetCatalog(bookURL string) ([]api.Chapter, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.catalogs[bookURL]
	return ch, ok
}

// PutCatalog stores an index list in RAM only.
func (c *ChapterCache) PutCatalog(bookURL string, chapters []api.Chapter) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(chapters) == 0 {
		return
	}
	cp := make([]api.Chapter, len(chapters))
	copy(cp, chapters)
	c.catalogs[bookURL] = cp
}
